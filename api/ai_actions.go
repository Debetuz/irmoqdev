package api

// SI asboblari va tasdiqlanadigan amallar (2026-12-08, IRMOQ 0.29).
//
// Ishlovda `ai_tool: {description, mode}` bo'lsa SI uni asbob sifatida ko'radi (foydalanuvchida ishlovga
// `processors: [run]` ruxsati bo'lsa):
//   - mode: read - SI o'zi bajaradi; natija jadvali (`result:`) bo'lsa o'qish bosqichi, aks holda oddiy ijro, lekin
//     ishlov bazaga yozmoqchi bo'lsa (element, hujjat, yangilash) natija rad etiladi - hech narsa yozilmaydi;
//   - mode: write - SI faqat AMAL tayyorlaydi (natija jadvali bo'lsa o'qish bosqichi bilan, nima bo'lishi ko'rinadi).
// `create_draft` asbobi hujjat yoki ma'lumotnoma elementi qoralamasini tayyorlaydi (yozish ruxsati bo'lsa).
//
// Amal `irmoq_settings` da (`ai_action/<id>`, 24 soat) saqlanadi va foydalanuvchi "Tasdiqlash" tugmasini bosgandagina
// odatdagi API marshruti orqali (internalCall - ruxsat, before_write, tarix bir xil) bajariladi. Amalni faqat uni
// tayyorlatgan foydalanuvchi tasdiqlaydi yoki bekor qiladi; bajarilgan amal qayta bajarilmaydi.
//
//	GET  /api/v1/ai/actions/{id}
//	POST /api/v1/ai/actions/{id}/confirm | /cancel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/internal/llm"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/posting"
	"github.com/Debetuz/irmoqdev/storage"
)

const (
	settingAIActionPrefix = "ai_action/"
	aiActionTTL           = 24 * time.Hour
	aiToolPrefix          = "proc_"
	aiPreviewRowsMax      = 50 // SI'ga beriladigan natija jadvali qatorlari
)

// SI amali holatlari.
const (
	aiActionPending  = "pending"
	aiActionDone     = "done"
	aiActionCanceled = "canceled"
	aiActionFailed   = "failed"
)

var (
	errAIActionNotFound = fmt.Errorf("%w: SI amali topilmadi yoki muddati o'tgan", storage.ErrNotFound)
	errAIActionState    = errors.New("SI amali allaqachon bajarilgan yoki bekor qilingan")
	errAIActionForeign  = errors.New("bu amalni boshqa foydalanuvchi tayyorlatgan")
	aiObjectRe          = regexp.MustCompile(`^(Document|Catalog)\.([A-Za-z][A-Za-z0-9_]*)$`)
)

// aiAction — SI tayyorlagan, foydalanuvchi tasdig'ini kutayotgan amal.
type aiAction struct {
	ID        string         `json:"id"`
	Kind      string         `json:"kind"`   // processor | create
	Object    string         `json:"object"` // "Processor.X" | "Document.X" | "Catalog.X"
	User      string         `json:"user"`
	UserID    string         `json:"user_id,omitempty"` // hisob belgisi: login boşqa odamga berilişi mumkin (O16)
	Title     string         `json:"title"`
	Summary   string         `json:"summary,omitempty"`
	Params    map[string]any `json:"params,omitempty"`
	Selected  []string       `json:"selected,omitempty"`
	External  string         `json:"external,omitempty"` // körsatilgan taşqi sörov: tasdiqdan keyin boşqasi ketmaydi (O143)
	Body      map[string]any `json:"body,omitempty"`
	Status    string         `json:"status"`
	Error     string         `json:"error,omitempty"`
	Result    map[string]any `json:"result,omitempty"`
	Link      string         `json:"link,omitempty"`
	CreatedAt time.Time      `json:"created_at"`
	DoneAt    *time.Time     `json:"done_at,omitempty"`
}

// ownedBy - qoralama şu hisobniki (p nil - oçiq rejimda tayyorlangan).
func (a *aiAction) ownedBy(p *principal) bool {
	if p == nil {
		return a.User == "" && a.UserID == ""
	}
	return p.isAccount(a.User, a.UserID)
}

func (s *Server) saveAIAction(ctx context.Context, a *aiAction) error {
	ss, ok := s.Store.(storage.SettingsStore)
	if !ok {
		return fmt.Errorf("baza sozlamalarni saqlamaydi - SI amallari mavjud emas")
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return ss.SetSetting(ctx, settingAIActionPrefix+a.ID, string(raw))
}

func (s *Server) loadAIAction(ctx context.Context, id string) (*aiAction, error) {
	ss, ok := s.Store.(storage.SettingsStore)
	if !ok {
		return nil, errAIActionNotFound
	}
	if _, err := uuid.Parse(id); err != nil {
		return nil, errAIActionNotFound
	}
	raw, found, err := ss.Setting(ctx, settingAIActionPrefix+id)
	if err != nil {
		return nil, err
	}
	if !found || raw == "" {
		return nil, errAIActionNotFound
	}
	var a aiAction
	if err := json.Unmarshal([]byte(raw), &a); err != nil {
		return nil, fmt.Errorf("SI amali noto'g'ri saqlangan: %w", err)
	}
	if a.Status == aiActionPending && s.now().Sub(a.CreatedAt) > aiActionTTL {
		return nil, errAIActionNotFound
	}
	return &a, nil
}

// purgeAIActions — muddati o'tgan amallarni sozlamalardan o'chiradi (yangi amal yozilganda, arzon).
func (s *Server) purgeAIActions(ctx context.Context) {
	ss, ok1 := s.Store.(storage.SettingsStore)
	sl, ok2 := s.Store.(storage.SettingsLister)
	if !ok1 || !ok2 {
		return
	}
	all, err := sl.AllSettings(ctx)
	if err != nil {
		return
	}
	for k, v := range all {
		if !strings.HasPrefix(k, settingAIActionPrefix) || v == "" {
			continue
		}
		var a aiAction
		if json.Unmarshal([]byte(v), &a) != nil || s.now().Sub(a.CreatedAt) > 2*aiActionTTL {
			_ = ss.SetSetting(ctx, k, "")
		}
	}
}

func aiActionJSON(a *aiAction) map[string]any {
	return map[string]any{"id": a.ID, "kind": a.Kind, "object": a.Object, "title": a.Title, "summary": a.Summary,
		"status": a.Status, "error": a.Error, "link": a.Link, "created_at": a.CreatedAt}
}

// ---- Asboblar ----

// aiProcessorTools — foydalanuvchi ishga tushira oladigan ai_tool ishlovlari.
func (a *aiSession) aiProcessorTools() []llm.Tool {
	var names []string
	for name, p := range a.reg.Processors {
		if p.AITool != nil && a.p.can(metadata.PermProcessors, name, metadata.ActionRun) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	var out []llm.Tool
	for _, name := range names {
		p := a.reg.Processors[name]
		props := map[string]any{}
		var req []string
		for _, f := range p.Params {
			props[f.Name] = aiFieldSchema(f, a.lang)
			if !f.Optional {
				req = append(req, f.Name)
			}
		}
		desc := p.AITool.Description
		if t := p.Synonyms.Get(a.lang); t != "" {
			desc = t + ". " + desc
		}
		if p.AITool.Mode == metadata.AIToolWrite {
			desc += " This tool does not change data by itself: it prepares an action, shows what will happen and the user confirms it with a button. Tell the user to confirm."
		}
		schema := map[string]any{"type": "object", "properties": props}
		if len(req) > 0 {
			schema["required"] = req
		}
		proc := p
		out = append(out, llm.Tool{Name: aiToolPrefix + name, Description: desc, Schema: schema,
			Run: func(ctx context.Context, in json.RawMessage) (string, error) {
				return a.runProcessorTool(ctx, proc, in)
			}})
	}
	return out
}

// aiFieldSchema — ishlov parametri / hujjat maydoni uchun JSON Schema (decimal - matn, aniqlik buzilmasin).
func aiFieldSchema(f metadata.FieldDef, lang string) map[string]any {
	d := map[string]any{}
	desc := f.Synonyms.Get(lang)
	switch f.Type {
	case metadata.TypeInt64:
		d["type"] = "integer"
	case metadata.TypeBool:
		d["type"] = "boolean"
	case metadata.TypeDecimal:
		d["type"] = "string"
		desc = strings.TrimSpace(desc + fmt.Sprintf(" Decimal number as a string with a dot, up to %d digits after the dot, e.g. \"1500.50\".", f.Scale))
	case metadata.TypeTimestamp:
		d["type"] = "string"
		desc = strings.TrimSpace(desc + " Date-time in RFC3339, e.g. \"2026-12-08T00:00:00Z\".")
	case metadata.TypeEnum:
		d["type"] = "string"
		d["enum"] = f.Values
	case metadata.TypeRef, metadata.TypeUUID:
		d["type"] = "string"
		desc = strings.TrimSpace(desc + " Id of " + f.RefTarget + " (find it with run_query).")
	default:
		d["type"] = "string"
		if f.Length > 0 {
			d["maxLength"] = f.Length
		}
	}
	if desc != "" {
		d["description"] = desc
	}
	return d
}

func decodeToolArgs(in json.RawMessage) (map[string]any, error) {
	args := map[string]any{}
	if len(strings.TrimSpace(string(in))) == 0 {
		return args, nil
	}
	dec := json.NewDecoder(strings.NewReader(string(in)))
	dec.UseNumber()
	if err := dec.Decode(&args); err != nil {
		return nil, fmt.Errorf("arguments are not valid JSON: %v", err)
	}
	return args, nil
}

// aiNormalize — model qiymatlarini maydon turiga yaqinlashtiradi: decimal uchun JSON son -> matn (aniqlik float
// orqali buzilmasin, coerce decimal sonni rad etadi), int uchun raqamli matn -> son. Qolgani o'zgarmaydi -
// tekshiruvni odatdagi coerce qiladi.
func aiNormalize(known map[string]metadata.FieldDef, m map[string]any) {
	for k, v := range m {
		f, ok := known[k]
		if !ok {
			continue
		}
		switch f.Type {
		case metadata.TypeDecimal:
			if n, ok := v.(json.Number); ok {
				m[k] = n.String()
			}
		case metadata.TypeInt64:
			if str, ok := v.(string); ok {
				if _, err := json.Number(strings.TrimSpace(str)).Int64(); err == nil {
					m[k] = json.Number(strings.TrimSpace(str))
				}
			}
		}
	}
}

// runProcessorTool — read: bajaradi va natijani SI'ga beradi; write: amal tayyorlaydi.
func (a *aiSession) runProcessorTool(ctx context.Context, p *metadata.ProcessorDef, in json.RawMessage) (string, error) {
	args, err := decodeToolArgs(in)
	if err != nil {
		return "", err
	}
	aiNormalize(fieldMap(p.Params), args)
	params, err := processorParams(p, args)
	if err != nil {
		return "", err
	}
	s := a.s
	consts, err := posting.LoadConstants(ctx, s.reg(), s.Store)
	if err != nil {
		return "", err
	}
	preview := len(p.Result) > 0
	mail := s.scriptMail(ctx)
	if m, ok := mail.(mailReader); ok {
		m.peek, m.readOnly = true, p.AITool.Mode != metadata.AIToolWrite
		mail = m
	}
	res, err := businesslogic.RunProcessor(s.reg(), businesslogic.ProcessorContext{Ctx: context.WithoutCancel(ctx), Processor: p, Params: params, Query: s.scriptQuery(ctx), QueryPrivileged: s.scriptQueryPrivileged(ctx),
		Constants: consts, OneC: s.scriptOneC(ctx), Endpoints: s.scriptEndpoints(ctx), Mail: mail, AI: s.scriptAI(ctx), Preview: preview, Preparing: true})
	var held *businesslogic.ExternalRequestError
	if errors.As(err, &held) {
		return a.heldTool(ctx, p, args, preview, held)
	}
	if err != nil {
		return "", err
	}
	out := map[string]any{"log": res.Log}
	if len(res.Messages) > 0 {
		out["messages"] = res.Messages
	}
	if preview {
		rows := res.Rows
		if len(rows) > aiPreviewRowsMax {
			out["rows_total"] = len(rows)
			rows = rows[:aiPreviewRowsMax]
		}
		out["rows"] = rows
	}
	if p.AITool.Mode != metadata.AIToolWrite {
		if !preview && (len(res.Creates) > 0 || len(res.Updates) > 0 || len(res.Documents) > 0) {
			return "", fmt.Errorf("Processor.%s is declared ai_tool mode: read but tried to change data; nothing was written", p.Name)
		}
		return aiJSON(out)
	}
	// write: amal tayyorlanadi; natija jadvalida standart belgilangan qatorlar (yangi, e'tibor kerak) bajariladi.
	act := &aiAction{Kind: "processor", Object: "Processor." + p.Name, Params: args, Title: firstNonEmpty(p.Synonyms.Get(a.lang), p.Name)}
	if preview {
		for _, r := range res.Rows {
			if r.Mark {
				act.Selected = append(act.Selected, r.Key)
			}
		}
		if len(act.Selected) == 0 {
			out["note"] = "Nothing to do: no row is marked for execution. No action was prepared."
			return aiJSON(out)
		}
		act.Summary = fmt.Sprintf("%d / %d", len(act.Selected), len(res.Rows))
	}
	if err := a.addAction(ctx, act); err != nil {
		return "", err
	}
	out["action_id"] = act.ID
	out["status"] = "awaiting_user_confirmation"
	return aiJSON(out)
}

// heldTool - skript taşqi tizimga yuborişdan oldin töxtatildi (O143). Natija jadvalisiz write asbobida bu oddiy holat: amal tayyorlanadi,
// qolgani foydalanuvçi tasdiqlagandan keyin bajariladi. Boşqa hollarda asbob notöğri yozilgan - sababi aytiladi.
func (a *aiSession) heldTool(ctx context.Context, p *metadata.ProcessorDef, args map[string]any, preview bool, held *businesslogic.ExternalRequestError) (string, error) {
	switch {
	case p.AITool.Mode != metadata.AIToolWrite:
		return "", fmt.Errorf("Processor.%s is declared ai_tool mode: read but tried to send %s to an external system; nothing was sent", p.Name, held.Target)
	case preview:
		return "", fmt.Errorf("Processor.%s tried to send %s to an external system while only preparing its result table; nothing was sent. The script must send it under `if !preview { ... }`", p.Name, held.Target)
	}
	act := &aiAction{Kind: "processor", Object: "Processor." + p.Name, Params: args, Title: firstNonEmpty(p.Synonyms.Get(a.lang), p.Name), Summary: held.Request, External: held.Request}
	if err := a.addAction(ctx, act); err != nil {
		return "", err
	}
	return aiJSON(map[string]any{"action_id": act.ID, "status": "awaiting_user_confirmation",
		"note": "The tool stopped before sending " + held.Target + " to an external system. Nothing was sent, and the steps after it were not checked. Tell the user that confirming will send it."})
}

func firstNonEmpty(v ...string) string {
	for _, x := range v {
		if x != "" {
			return x
		}
	}
	return ""
}

func (a *aiSession) addAction(ctx context.Context, act *aiAction) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	act.ID = id.String()
	if act.User = principalNameP(a.p); a.p != nil {
		act.UserID = a.p.id
	}
	act.Status = aiActionPending
	act.CreatedAt = a.s.now()
	if err := a.s.saveAIAction(ctx, act); err != nil {
		return err
	}
	a.s.purgeAIActions(ctx)
	a.actions = append(a.actions, act)
	return nil
}

func principalNameP(p *principal) string {
	if p == nil {
		return ""
	}
	return p.Name
}

// draftTool — `create_draft`: foydalanuvchi yoza oladigan hujjat yoki ma'lumotnoma qoralamasi (tasdiq bilan yoziladi).
func (a *aiSession) draftTool() *llm.Tool {
	var objs []string
	for _, d := range a.reg.Documents {
		if a.p.can(metadata.PermDocuments, d.Name, metadata.ActionWrite) {
			objs = append(objs, "Document."+d.Name)
		}
	}
	for _, c := range a.reg.Catalogs {
		if a.p.can(metadata.PermCatalogs, c.Name, metadata.ActionWrite) {
			objs = append(objs, "Catalog."+c.Name)
		}
	}
	if len(objs) == 0 {
		return nil
	}
	sort.Strings(objs)
	return &llm.Tool{
		Name: "create_draft",
		Description: "Prepare a new document or catalog element that the user then confirms with a button (nothing is written before that). " +
			"Call describe_data for the object's columns first. Pass every required field; references as ids found with run_query, " +
			"decimals as strings (\"1500.50\"), dates as RFC3339. Documents: `header` (fields) and `sections` ({section: [rows]}); catalogs: `fields`. " +
			"A document is created as a draft (not posted).",
		Schema: map[string]any{"type": "object", "properties": map[string]any{
			"object":   map[string]any{"type": "string", "enum": objs},
			"header":   map[string]any{"type": "object", "description": "Document header fields."},
			"sections": map[string]any{"type": "object", "description": "Document tabular sections: {name: [ {field: value} ]}."},
			"fields":   map[string]any{"type": "object", "description": "Catalog element fields."},
			"summary":  map[string]any{"type": "string", "description": "One short line for the user describing the draft."},
		}, "required": []string{"object"}},
		Run: a.createDraft,
	}
}

func (a *aiSession) createDraft(ctx context.Context, in json.RawMessage) (string, error) {
	var args struct {
		Object   string                      `json:"object"`
		Header   map[string]any              `json:"header"`
		Sections map[string][]map[string]any `json:"sections"`
		Fields   map[string]any              `json:"fields"`
		Summary  string                      `json:"summary"`
	}
	dec := json.NewDecoder(strings.NewReader(string(in)))
	dec.UseNumber()
	if err := dec.Decode(&args); err != nil {
		return "", fmt.Errorf("arguments are not valid JSON: %v", err)
	}
	m := aiObjectRe.FindStringSubmatch(strings.TrimSpace(args.Object))
	if m == nil {
		return "", fmt.Errorf("object must be Document.<Name> or Catalog.<Name>")
	}
	act := &aiAction{Kind: "create", Object: m[0], Summary: strings.TrimSpace(args.Summary)}
	if len([]rune(act.Summary)) > 300 {
		act.Summary = string([]rune(act.Summary)[:300])
	}
	switch m[1] {
	case "Document":
		doc, ok := a.reg.Document(m[2])
		if !ok || !a.p.can(metadata.PermDocuments, doc.Name, metadata.ActionWrite) {
			return "", fmt.Errorf("document %q does not exist or the user may not create it", m[2])
		}
		if args.Header == nil {
			args.Header = map[string]any{}
		}
		aiNormalize(fieldMap(doc.HeaderFields), args.Header)
		for name, rows := range args.Sections {
			if fields, ok := doc.TabularSections[name]; ok {
				for _, r := range rows {
					aiNormalize(fieldMap(fields), r)
				}
			}
		}
		header, err := coerceDocumentHeader(doc, args.Header)
		if err != nil {
			return "", err
		}
		if _, err := externalResultInput(a.p, doc, nil, header); err != nil { // tasdiqlaşda baribir rad etilardi
			return "", err
		}
		if args.Sections == nil {
			args.Sections = map[string][]map[string]any{}
		}
		if _, err := coerceDocumentSections(doc, args.Sections); err != nil {
			return "", err
		}
		act.Object = "Document." + doc.Name
		act.Title = firstNonEmpty(doc.Synonyms.Get(a.lang), doc.Name)
		act.Body = map[string]any{"header": args.Header, "sections": args.Sections}
	default:
		cat, ok := a.reg.Catalog(m[2])
		if !ok || !a.p.can(metadata.PermCatalogs, cat.Name, metadata.ActionWrite) {
			return "", fmt.Errorf("catalog %q does not exist or the user may not create it", m[2])
		}
		if args.Fields == nil {
			args.Fields = map[string]any{}
		}
		aiNormalize(fieldMap(cat.Attributes), args.Fields)
		if _, err := coerceFields(fieldMap(cat.Attributes), args.Fields); err != nil {
			return "", err
		}
		act.Object = "Catalog." + cat.Name
		act.Title = firstNonEmpty(cat.Synonyms.Get(a.lang), cat.Name)
		act.Body = args.Fields
	}
	if err := a.addAction(ctx, act); err != nil {
		return "", err
	}
	return aiJSON(map[string]any{"action_id": act.ID, "status": "awaiting_user_confirmation",
		"note": "The draft is NOT written yet. Tell the user to check it and press Confirm."})
}

// ---- Tasdiqlash API ----

func (s *Server) handleAIActionGet(w http.ResponseWriter, r *http.Request) {
	a, err := s.loadAIAction(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	if !a.ownedBy(principalOf(r)) {
		writeError(w, errAIActionNotFound)
		return
	}
	writeJSON(w, http.StatusOK, aiActionJSON(a))
}

// POST /api/v1/ai/actions/{id}/{confirm|cancel}
func (s *Server) handleAIAction(w http.ResponseWriter, r *http.Request) {
	a, code, err := s.decideAIAction(r.Context(), r.PathValue("id"), principalOf(r), r.PathValue("action"))
	if err != nil {
		writeError(w, err)
		return
	}
	_ = code
	writeJSON(w, http.StatusOK, aiActionJSON(a))
}

type approvedExternalKey struct{}

// decideAIAction — tasdiqlash yoki bekor qilish (chat va Telegram tugmasi uchun umumiy). p - so'rovchi.
func (s *Server) decideAIAction(ctx context.Context, id string, p *principal, decision string) (*aiAction, int, error) {
	user := principalNameP(p)
	s.aiActionMu.Lock()
	defer s.aiActionMu.Unlock()
	a, err := s.loadAIAction(ctx, id)
	if err != nil {
		return nil, 0, err
	}
	if !a.ownedBy(p) {
		return nil, 0, errAIActionForeign
	}
	if a.Status != aiActionPending {
		return nil, 0, errAIActionState
	}
	now := s.now()
	switch decision {
	case "cancel":
		a.Status = aiActionCanceled
		a.DoneAt = &now
		return a, 0, s.saveAIAction(ctx, a)
	case "confirm":
	default:
		return nil, 0, storage.ErrNotFound
	}
	var method, path string
	var body any
	kind, name, _ := strings.Cut(a.Object, ".")
	switch {
	case a.Kind == "processor":
		method, path = http.MethodPost, "/api/v1/processors/"+name+"/run"
		b := map[string]any{"params": a.Params}
		if len(a.Selected) > 0 {
			b["selected"] = a.Selected
		}
		body = b
	case kind == "Document":
		method, path, body = http.MethodPost, "/api/v1/documents/"+name, a.Body
	case kind == "Catalog":
		method, path, body = http.MethodPost, "/api/v1/catalogs/"+name, a.Body
	default:
		return nil, 0, fmt.Errorf("SI amali turi noma'lum: %s", a.Kind)
	}
	code, res, err := s.internalCall(context.WithValue(ctx, approvedExternalKey{}, a.External), user, method, path, body)
	if err != nil {
		return nil, 0, err
	}
	a.DoneAt = &now
	if code >= 200 && code < 300 {
		a.Status = aiActionDone
		a.Result = res
		if id, _ := res["id"].(string); id != "" {
			switch kind {
			case "Document":
				a.Link = "#/document/" + name + "/" + id
			case "Catalog":
				a.Link = "#/catalog/" + name + "/" + id
			}
		}
	} else {
		a.Status = aiActionFailed
		a.Error, _ = res["error"].(string)
		if a.Error == "" {
			a.Error = fmt.Sprintf("HTTP %d", code)
		}
	}
	slog.Info("ai action", "user", user, "id", a.ID, "object", a.Object, "status", a.Status)
	return a, code, s.saveAIAction(ctx, a)
}
