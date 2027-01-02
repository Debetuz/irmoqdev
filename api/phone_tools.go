package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/internal/llm"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/query"
	"github.com/Debetuz/irmoqdev/storage"
)

// Telefon roboti asboblari (O148). Skriptga tuşgan narsa SI orqali notaniş odamga aytilişi mumkin, şuning uçun bu yerda
// odatdagi "skript - işonçli kod" qoidasi işlamaydi (AGENTS 89):
//
//   - sörov faqat liniya roli öqiy oladigan manbalardan, qator çeklovi bilan; query.privileged ham şunday;
//   - yozadigan yagona joy - needs_offer asbobi: faqat yangi qoralama, rol yoza oladigan obyektda. Ötkaziş, özgartiriş,
//     Telegram, taşqi sörov yöq;
//   - SI bazadagi id ni körmaydi: qisqa raqam oladi, faqat şu suhbatda berilgani qabul qilinadi.

// phoneRun - telefon işlovining bajarilişi, runProcessor ga ctx orqali boradi.
type phoneRun struct {
	call  *businesslogic.PhoneCall
	tool  *metadata.PhoneToolDef // nil - qönğiroq boşi yoki oxiri (handler)
	limit time.Duration          // yoziş çegarasi (phoneTimes.write)
	wrote bool                   // COMMIT boşlangan: xato bölsa yozilgan-yozilmagani nomaʼlum
}

// phoneNoReply - baza javob bermadi yoki muddat tugadi: sababi skriptda emas.
func phoneNoReply(err error) bool {
	return noReply(err) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)
}

// phoneReplyErr - javob SI aytib ulguradigan hajmdami. Yozadigan asbobda yozişdan OLDIN tekşiriladi: aks holda hujjat saqlanib,
// mijozga "saqlanmadi" deyilardi.
func phoneReplyErr(call *businesslogic.PhoneCall) error {
	if b, err := json.Marshal(call.Reply); err != nil || len(b) > phoneMaxReply {
		return errors.Join(err, fmt.Errorf("call.reply juda katta (%d bayt, çegara %d): SI uni aytib ulgurmaydi", len(b), phoneMaxReply))
	}
	return nil
}

type phoneRunKey struct{}

func phoneRunFrom(ctx context.Context) *phoneRun {
	r, _ := ctx.Value(phoneRunKey{}).(*phoneRun)
	return r
}

// phonePrincipal - robot liniya roli nomidan işlaydi: odam emas, hisobi va paroli yöq.
func phonePrincipal(reg *metadata.SchemaRegistry, l *metadata.PhoneLineDef) *principal {
	p := &principal{Name: "phone:" + l.Name, Roles: []string{l.Role}}
	if d, ok := reg.Roles[l.Role]; ok {
		p.defs = []*metadata.RoleDef{d}
	}
	return p
}

// phoneContext - işlov kontekstini telefon uçun toraytiradi.
func (s *Server) phoneContext(ctx context.Context, run *phoneRun, pc *businesslogic.ProcessorContext) {
	q := s.scriptQueryScoped(ctx, s.phoneScopes(ctx))
	pc.Query, pc.QueryPrivileged = q, q
	pc.OneC, pc.Endpoints, pc.Mail, pc.AI, pc.Telegram, pc.Print = nil, nil, nil, nil, nil, nil
	pc.Call, pc.Ctx = run.call, ctx
}

// phoneScopes - rol öqiy olmaydigan manba xato beradi (odatdagi skriptda u jim öqiladi), qolganiga qator çeklovi qöyiladi.
func (s *Server) phoneScopes(ctx context.Context) regScope {
	p, rows := principalFrom(ctx), s.rowScopes(ctx)
	return func(reg *metadata.SchemaRegistry, src storage.SourceRef) (*query.RowScope, error) {
		group, ok := scopeGroups[src.Kind]
		if src.Kind == "chart" {
			group, ok = metadata.PermCharts, true
		}
		if p == nil || !ok || !p.can(group, src.Name, metadata.ActionRead) {
			return nil, fmt.Errorf("telefon liniyasi roli %s (%s) ni öqiy olmaydi: rolga read bering yoki sörovdan olib taşlang", src.Name, src.Kind)
		}
		if rows == nil {
			return nil, nil
		}
		return rows(reg, src)
	}
}

// phoneWrites - skript yozmoqçi bölgan narsa telefonga ruxsat etilganmi. Heç narsa yozilmasdan OLDIN çaqiriladi.
func (s *Server) phoneWrites(ctx context.Context, run *phoneRun, res *businesslogic.ProcessorResult, docs []scriptDoc) error {
	if len(res.Updates)+len(res.Telegram)+len(res.Broadcasts)+len(res.Datasets) > 0 {
		return errors.New("telefon işlovi mavjud yozuvni özgartira olmaydi, Telegram va dataset ham yöq: faqat yangi yozuv qöşadi")
	}
	if len(res.Creates)+len(docs) > 0 && (run.tool == nil || !run.tool.NeedsOffer) {
		return errors.New("bu telefon işlovi yoza olmaydi: faqat needs_offer asbobi, mijoz taklifga rozi bölgaç yozadi")
	}
	if err := phoneReplyErr(run.call); err != nil {
		return err
	}
	p := principalFrom(ctx)
	allowed := func(group, object string, fields map[string]any) error {
		if p == nil || !p.can(group, object, metadata.ActionWrite) || !p.scope(group, object, metadata.ActionWrite).matches(fields) {
			return fmt.Errorf("telefon liniyasi roli %s ga bu yozuvni qöşa olmaydi", object)
		}
		return nil
	}
	for _, c := range res.Creates {
		if err := allowed(metadata.PermCatalogs, c.Catalog, c.Fields); err != nil {
			return err
		}
	}
	for _, d := range docs {
		if d.post {
			return fmt.Errorf("%s: telefon roboti hujjatni ötkazmaydi, qoralamani xodim tekşirib ötkazadi (post: true ni oling)", d.doc.Name)
		}
		if err := allowed(metadata.PermDocuments, d.doc.Name, d.header); err != nil {
			return err
		}
	}
	return nil
}

// ---- SI köradigan qisqa raqamlar ----

const phoneFirstRef = 101 // miqdor bilan adaşmasin: "2 ta" va "2-tovar"

type phoneRefs struct {
	mu   sync.Mutex
	nums map[[2]string]int64
	list [][2]string
}

// add - element raqami; bir element suhbat davomida bitta raqamda qoladi.
func (r *phoneRefs) add(catalog, id string) int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := [2]string{strings.ToLower(catalog), strings.ToLower(id)}
	if n, ok := r.nums[k]; ok {
		return n
	}
	if r.nums == nil {
		r.nums = map[[2]string]int64{}
	}
	r.list = append(r.list, k)
	n := int64(phoneFirstRef + len(r.list) - 1)
	r.nums[k] = n
	return n
}

// id - şu suhbatda berilgan raqam ortidagi element.
func (r *phoneRefs) id(catalog string, n int64) (string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	i := n - phoneFirstRef
	if i < 0 || i >= int64(len(r.list)) || r.list[i][0] != strings.ToLower(catalog) {
		return "", false
	}
	return r.list[i][1], true
}

// ---- asbob tavsifi va argumentlari ----

const phoneMaxRows = 50

// phoneTools - SI ga beriladigan asboblar röyxati. Platforma matnlari inglizça: ularni model öqiydi, mijoz eşitmaydi.
func phoneTools(reg *metadata.SchemaRegistry, l *metadata.PhoneLineDef) []llm.Tool {
	lang := ""
	if len(l.Languages) > 0 {
		lang = l.Languages[0]
	}
	var out []llm.Tool
	for _, t := range l.Tools {
		p, ok := reg.Processor(t.Processor)
		if !ok {
			continue
		}
		schema := phoneSchema(p.Params, lang)
		if len(t.Rows) > 0 {
			schema["properties"].(map[string]any)["rows"] = map[string]any{"type": "array", "items": phoneSchema(t.Rows, lang)}
			req, _ := schema["required"].([]string)
			schema["required"] = append(req, "rows")
		}
		desc := t.Description
		if t.NeedsOffer {
			desc += " Call it only after the customer has heard the whole offer and agreed."
		}
		out = append(out, llm.Tool{Name: p.Name, Description: desc, Schema: schema})
	}
	return append(out, llm.Tool{Name: metadata.PhoneEndCall, Description: "Ends the phone call. Call it after you have said goodbye.", Schema: phoneSchema(nil, "")})
}

func phoneSchema(fields []metadata.FieldDef, lang string) map[string]any {
	props, req := map[string]any{}, []string{}
	for _, f := range fields {
		d := aiFieldSchema(f, lang)
		delete(d, "maxLength") // jonli suhbat xizmati qabul qilmaydi; uzunlikni processorParams tekşiradi
		if f.Type == metadata.TypeRef {
			d["type"] = "integer"
			d["description"] = strings.TrimSpace(f.Synonyms.Get(lang) + " Its number from another function's result.")
		}
		props[f.Name] = d
		if !f.Optional {
			req = append(req, f.Name)
		}
	}
	out := map[string]any{"type": "object", "properties": props}
	if len(req) > 0 {
		out["required"] = req
	}
	return out
}

// phoneArgs - SI bergan argumentlar: oddiylari params, qatorlisi call.rows. Xato matni SI ga qaytadi, u tuzatib qayta çaqiradi.
func phoneArgs(p *metadata.ProcessorDef, t *metadata.PhoneToolDef, refs *phoneRefs, in json.RawMessage) (map[string]any, []any, error) {
	args, err := decodeToolArgs(in)
	if err != nil {
		return nil, nil, err
	}
	var rows []any
	if len(t.Rows) > 0 {
		list, ok := args["rows"].([]any)
		if delete(args, "rows"); !ok || len(list) == 0 || len(list) > phoneMaxRows {
			return nil, nil, fmt.Errorf("rows must have from 1 to %d rows", phoneMaxRows)
		}
		def := &metadata.ProcessorDef{Name: p.Name, Params: t.Rows}
		for i, e := range list {
			m, ok := e.(map[string]any)
			if !ok {
				return nil, nil, fmt.Errorf("rows[%d] must be an object", i)
			}
			row, err := phoneValues(def, refs, m)
			if err != nil {
				return nil, nil, fmt.Errorf("rows[%d]: %w", i, err)
			}
			rows = append(rows, row)
		}
	}
	params, err := phoneValues(p, refs, args)
	return params, rows, err
}

func phoneValues(p *metadata.ProcessorDef, refs *phoneRefs, m map[string]any) (map[string]any, error) {
	known := fieldMap(p.Params)
	for k, v := range m {
		f, ok := known[k]
		if !ok {
			continue // nomaʼlum maydonni processorParams rad etadi
		}
		if v == nil || v == "" && f.Optional {
			delete(m, k)
			continue
		}
		n, isNum := v.(json.Number)
		if isNum && f.Type == metadata.TypeDecimal && strings.ContainsAny(n.String(), "eE") { // 5e1
			if d, err := decimal.NewFromString(n.String()); err == nil && d.Exponent() > -30 && d.Exponent() < 30 {
				m[k] = json.Number(d.String())
			}
		}
		if f.Type == metadata.TypeRef {
			num, err := strconv.ParseInt(strings.TrimSpace(fmt.Sprint(v)), 10, 64)
			cat := strings.TrimPrefix(f.RefTarget, "Catalog.")
			id, ok := refs.id(cat, num)
			if err != nil || !ok {
				return nil, fmt.Errorf("%s: number %v was not given in this call, take it from a function result", k, v)
			}
			m[k] = id
		}
	}
	aiNormalize(known, m)
	return processorParams(p, m)
}

// ---- rozilik tartibi ----

// Taklif holatlari: 0 yöq -> tayyor -> mijozga töliq aytildi -> mijoz javob berdi. Yoziş faqat oxirgisida (AGENTS 89): robot
// summani aytmasdan yoki gapi bölinganda buyurtma yoza olmaydi, SI nima desa ham.
const (
	offerNone = iota
	offerReady
	offerSaid
	offerAnswered
)

const (
	phoneMinSaid = 8000 // 1 s: taklifdan keyingi "ha, mana" degan qisqa gap taklifni aytgan hisoblanmaydi
	phoneCutOK   = 6400 // 0.8 s: gapning oxirgi bözini bölinsa ham taklif aytilgan
)

type phoneOffer struct {
	state  int
	data   map[string]any // skript bergani (id bilan) - faqat needs_offer asbobiga qaytadi
	voiced int64          // taklifdan keyin kelgan robot ovozi
	mark   int64          // taklif gapi navbatning şu joyida tugaydi; -1 - gap hali tugamagan
	cut    bool           // mijoz gapni bölgan
	answer string
}

func (o *phoneOffer) set(data map[string]any) {
	*o = phoneOffer{state: offerReady, data: data, mark: -1}
}
func (o *phoneOffer) clear() { *o = phoneOffer{mark: -1} }

// audio - robotning navbatga qöyilgan ovozi.
func (o *phoneOffer) audio(n int) {
	if o.state == offerReady {
		o.voiced += int64(n)
	}
}

// finished - robot gapi tugadi, ovozi navbatning end joyigaça.
func (o *phoneOffer) finished(end int64) {
	if o.state == offerReady && o.mark < 0 && o.voiced >= phoneMinSaid {
		o.mark = end
	}
}

// played - telefonga ketgan ovoz: gap tugagani yetmaydi, mijoz uni eşitgan bölişi kerak.
func (o *phoneOffer) played(n int64) {
	if o.state == offerReady && o.mark >= 0 && n >= o.mark {
		o.state = offerSaid
	}
}

// interrupted - mijoz gapni böldi, left - aytilmay qolgan ovoz.
func (o *phoneOffer) interrupted(left int) {
	if o.state != offerReady {
		return
	}
	if o.mark >= 0 && left <= phoneCutOK {
		o.state = offerSaid
		return
	}
	o.mark, o.voiced, o.cut = -1, 0, true
}

// heard - mijozning gapi (şu gapning hozirgaça yiğilgani).
func (o *phoneOffer) heard(text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	if o.state == offerSaid {
		o.state = offerAnswered
	}
	if o.state == offerAnswered {
		o.answer = cutRunes(text, 500)
	}
}

func cutRunes(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > n {
		r = r[len(r)-n:]
	}
	return string(r)
}
