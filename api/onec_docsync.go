package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/internal/onec"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/posting"
	"github.com/Debetuz/irmoqdev/storage"
)

// 1C hujjatlarini ommaviy sinxronlash (2026-12-07, docs/onec_bux_reja_2026-12-06.md, 5-bosqich):
//
//	POST /api/v1/documents/{name}/onec-sync
//	{"onec": "buh", "object": "Document_X", "from": "2026-03-01", "to": "2026-03-31",
//	 "defaults": {"cash_account": "<id>"}, "dry_run": true, "post": false}
//
// Davrdagi 1C hujjatlari (DeletionMark=false + e'londagi filter) olinadi; e'londagi `key` maydoni bo'yicha
// avval olinganlari (o'chirilmagan) qayta yaratilmaydi. Har yangi hujjat 4-bosqichdagi to'ldirish skripti
// bilan to'ldiriladi, topilmagan ma'lumotnoma elementlari doim `missing: auto` kabi yaratiladi (ommaviy
// yo'lda tanlov so'rab bo'lmaydi). `defaults` - skript bo'sh qoldirgan sarlavha maydonlariga. Har hujjat o'z
// tranzaksiyasida (yangi elementlar bilan birga): bittasining xatosi qolganlarini to'xtatmaydi. `post` -
// yaratilgandan keyin o'tkazish (xato bo'lsa hujjat qoralama qoladi, ogohlantirish). dry_run - hech narsa
// yozilmaydi, faqat hisobot.

const (
	onecDocSyncMax     = 500  // bitta chaqiruvda yaratiladigan hujjatlar; qolgani - keyingi chaqiruvda
	onecDocSyncListMax = 5000 // davrdagi 1C hujjatlari ro'yxati chegarasi
	onecDocSyncErrMax  = 100  // javobdagi xatolar ro'yxati chegarasi
)

type onecDocSyncReq struct {
	OneC, Object, From, To string
	Defaults               map[string]any
	DryRun, Post           bool
}

type onecDocSyncErr struct {
	Key    string `json:"key"`
	Number string `json:"number"`
	Date   string `json:"date"`
	Error  string `json:"error"`
}

type onecDocSyncDoc struct {
	ID        string `json:"id"`
	Key       string `json:"key"`
	Number    string `json:"onec_number"`
	Date      string `json:"date"`
	Posted    bool   `json:"posted"`
	PostError string `json:"post_error,omitempty"`
}

// onecDocSyncPlan - bitta 1C hujjati uchun tayyorlangan (hali tekshirilmagan) tana.
type onecDocSyncPlan struct {
	body    documentBody
	missing []string // skript bo'sh qoldirgan majburiy maydonlar (defaults'dan OLDIN)
}

func (s *Server) handleDocumentOneCSync(w http.ResponseWriter, r *http.Request) {
	doc, err := s.lookupDocument(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	req, err := decodeOneCDocSyncReq(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if !req.DryRun && req.Post && s.RepostRunning() {
		writeError(w, errRepostRunning)
		return
	}
	if !req.DryRun {
		if !s.onecBulk.TryLock() {
			writeJSON(w, http.StatusConflict, map[string]string{"error": errOneCBusy.Error(), "code": "duplicate"})
			return
		}
		defer s.onecBulk.Unlock()
	}
	out, err := s.onecDocSync(r, doc, req, nil)
	if err != nil {
		s.writeOneCErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

var errOneCBusy = errors.New("1C bilan ommaviy sinxronlash allaqachon bajarilmoqda - tugashini kuting")

// onecDocSync - bitta hujjat turi va 1C manbasi bo'yicha ommaviy sinxronlash (yadro; qulf chaqiruvchida).
// progress (nil bo'lishi mumkin) - har 1C hujjati ishlangach: (ishlangan, jami yangi).
func (s *Server) onecDocSync(r *http.Request, doc *metadata.DocumentDef, req onecDocSyncReq, progress func(done, total int)) (map[string]any, error) {
	def, script, err := s.onecFillDef(r, doc, req.OneC, req.Object)
	if err != nil {
		return nil, err
	}
	if def.Key == "" {
		return nil, fmt.Errorf("Document.%s: based_on %s/%s da `key` yo'q - avval olinganlarni ajratib bo'lmaydi, ommaviy sinxronlash ochilmaydi", doc.Name, def.Source, def.Object)
	}
	p := principalOf(r)
	if p.restricted() {
		return nil, fmt.Errorf("%w: 1C bilan sinxronlash qator cheklovi bor foydalanuvchiga ochilmaydi", errForbidden1C)
	}
	if req.Post && p != nil && !p.Admin && !p.can(metadata.PermDocuments, doc.Name, metadata.ActionPost) {
		return nil, fmt.Errorf("%w: Document.%s ni o'tkazish huquqi yo'q", errForbidden1C, doc.Name)
	}
	if from, err := time.Parse("2006-01-02", req.From); err == nil && req.Post { // davr boşidan rad etiladi: yarmi ötkazilib qolmasin
		if err := s.requireBackdate(p, doc, nil, from); err != nil {
			return nil, err
		}
	}
	defaults, err := onecDocSyncDefaults(doc, def, req.Defaults)
	if err != nil {
		return nil, err
	}

	cl, err := s.oneCClient(r.Context(), def.Source)
	if err != nil {
		return nil, err
	}
	parts := []string{"DeletionMark eq false", "Date ge datetime'" + req.From + "T00:00:00'", "Date le datetime'" + req.To + "T23:59:59'"}
	if def.Filter != "" {
		parts = append(parts, "("+def.Filter+")")
	}
	list, err := cl.List(r.Context(), def.Object, onec.ListOptions{
		Filter: strings.Join(parts, " and "), Select: "Ref_Key,Number,Date", OrderBy: "Date,Ref_Key",
		All: true, MaxRows: onecDocSyncListMax,
	})
	if err != nil {
		return nil, err
	}
	guids := make([]string, 0, len(list))
	for _, row := range list {
		guids = append(guids, strings.ToLower(asString(row["Ref_Key"])))
	}
	imported := map[string][]map[string]any{}
	for i := 0; i < len(guids); i += onecGUIDChunk * 10 {
		part, err := s.onecImported(r.Context(), doc, def, guids[i:min(i+onecGUIDChunk*10, len(guids))], unrestrictedScope)
		if err != nil {
			return nil, err
		}
		for k, v := range part {
			imported[k] = v
		}
	}
	var fresh []map[string]any
	for _, row := range list {
		if len(imported[strings.ToLower(asString(row["Ref_Key"]))]) == 0 {
			fresh = append(fresh, row)
		}
	}
	remaining := 0
	if len(fresh) > onecDocSyncMax {
		remaining = len(fresh) - onecDocSyncMax
		fresh = fresh[:onecDocSyncMax]
	}
	consts, err := s.scriptConstants(r)
	if err != nil {
		return nil, err
	}

	constDefaults, err := docConstDefaults(doc, consts)
	if err != nil {
		return nil, err
	}

	out := map[string]any{
		"dry_run": req.DryRun, "read": len(list), "existing": len(list) - len(fresh) - remaining,
		"new": len(fresh) + remaining, "remaining": remaining,
	}
	var errs []onecDocSyncErr
	nErr := 0
	stopped := false // sinxronlaş bekor bölib, hujjatlar qoldi: ular xato emas, keyingi safar olinadi
	// canceled - e sinxronlaş bekor bölganidan. Bekor bölgandan keyin ham haqiqiy xato çiqadi: boşlangan hujjat oxirigaça yoziladi.
	canceled := func(e error) bool {
		ctx := r.Context()
		return ctx.Err() != nil && (errors.Is(e, ctx.Err()) || errors.Is(e, context.Cause(ctx)) || errors.Is(e, businesslogic.ErrCanceled))
	}
	addErr := func(row map[string]any, e error) {
		if canceled(e) {
			stopped = true
			return
		}
		nErr++
		if len(errs) < onecDocSyncErrMax {
			errs = append(errs, onecDocSyncErr{Key: strings.ToLower(asString(row["Ref_Key"])), Number: asString(row["Number"]),
				Date: onecWall(row["Date"]), Error: s.causeText(context.WithoutCancel(r.Context()), e)})
		}
	}
	missingFields := map[string]int{}
	prepare := func(row map[string]any, rv *onecResolver) (*onecDocSyncPlan, error) {
		guid := strings.ToLower(asString(row["Ref_Key"]))
		src, err := cl.Get(r.Context(), def.Object, guid, def.Expand)
		if err != nil {
			return nil, err
		}
		res, err := businesslogic.RunFill(s.reg(), script, businesslogic.FillContext{
			Target: doc, OneCSource: src, OneCRef: rv.ref,
			Query: s.scriptQuery(r.Context()), QueryPrivileged: s.scriptQueryPrivileged(r.Context()), Constants: consts, OneC: s.scriptOneC(r.Context()),
		})
		if err != nil {
			return nil, err
		}
		res.Header[def.Key] = guid
		if _, ok := res.Header[metadata.DocumentDateColumn]; !ok {
			if d := onecWall(src["Date"]); d != "" {
				res.Header[metadata.DocumentDateColumn] = d
			}
		}
		raw, err := jsonRoundTrip(map[string]any{"header": res.Header, "sections": res.Sections})
		if err != nil {
			return nil, err
		}
		body, err := documentBodyFromRaw(raw)
		if err != nil {
			return nil, err
		}
		plan := &onecDocSyncPlan{body: body, missing: missingRequired(doc, body.Header)}
		for _, f := range plan.missing {
			missingFields[f]++
		}
		for k, v := range defaults {
			if isEmptyRaw(body.Header[k]) {
				body.Header[k] = v
			}
		}
		for k, v := range constDefaults { // formadagi kabi `default_constant:` - foydalanuvchi bergan qiymatdan keyin
			if isEmptyRaw(body.Header[k]) {
				body.Header[k] = v
			}
		}
		return plan, nil
	}
	check := func(body documentBody) (map[string]any, map[string][]map[string]any, error) {
		if miss := missingRequired(doc, body.Header); len(miss) > 0 {
			return nil, nil, fmt.Errorf("majburiy maydonlar bo'sh: %s (1C hujjatida yo'q - \"defaults\" bilan bering)", strings.Join(miss, ", "))
		}
		header, err := coerceDocumentHeader(doc, body.Header)
		if err != nil {
			return nil, nil, err
		}
		sections, err := coerceDocumentSections(doc, body.Sections)
		if err != nil {
			return nil, nil, err
		}
		if err := s.documentBeforeWrite(r, doc, "", true, header, sections); err != nil {
			return nil, nil, err
		}
		return header, sections, nil
	}

	if req.DryRun {
		// Bitta umumiy resolver: bir xil topilmagan element bir marta sanaladi.
		rv := &onecResolver{s: s, ctx: r.Context()}
		ok := 0
		for i, row := range fresh {
			if r.Context().Err() != nil {
				stopped = true
				break
			}
			if progress != nil {
				progress(i, len(fresh))
			}
			plan, err := prepare(row, rv)
			if err == nil {
				_, _, err = check(plan.body)
			}
			if err != nil {
				addErr(row, err)
				continue
			}
			ok++
		}
		elements := map[string]int{}
		for _, pd := range rv.pending {
			elements[pd.Catalog]++
		}
		out["ready"], out["create_elements"] = ok, elements
		if len(rv.pending) > 0 {
			if _, _, err := s.onecPrepareCreate(r, rv.pending); canceled(err) {
				stopped = true
			} else if err != nil {
				out["elements_error"] = s.causeText(context.WithoutCancel(r.Context()), err)
			}
		}
	} else {
		var created []onecDocSyncDoc
		posted := 0
		touched := map[string]bool{}
		for i, row := range fresh {
			if r.Context().Err() != nil {
				stopped = true
				break
			}
			if progress != nil {
				progress(i, len(fresh))
			}
			rv := &onecResolver{s: s, ctx: r.Context()} // har hujjatga alohida: avvalgi hujjat tranzaksiyasi bekor bo'lgan bo'lishi mumkin
			plan, err := prepare(row, rv)
			if err != nil {
				addErr(row, err)
				continue
			}
			var run *onecSyncRun
			if len(rv.pending) > 0 {
				var idmap map[string]string
				if run, idmap, err = s.onecPrepareCreate(r, rv.pending); err != nil {
					addErr(row, err)
					continue
				}
				onecReplaceIDs(&plan.body, idmap)
			}
			header, sections, err := check(plan.body)
			if err != nil {
				addErr(row, err)
				continue
			}
			item, err := s.onecCreateDoc(r, doc, row, run, header, sections, req.Post)
			if err != nil {
				addErr(row, err)
				continue
			}
			if item.Posted {
				posted++
			}
			if run != nil {
				for _, rp := range run.reports {
					if rp.Created+rp.Updated > 0 {
						touched[rp.Catalog] = true
					}
				}
			}
			created = append(created, item)
		}
		client := clientOf(r)
		cats := make([]string, 0, len(touched))
		for c := range touched {
			cats = append(cats, c)
		}
		sort.Strings(cats)
		for _, c := range cats {
			s.publishChange("catalog", c, "", "onec-sync", client)
		}
		if len(created) > 0 {
			s.publishChange("document", doc.Name, "", "onec-sync", client)
		}
		if posted > 0 {
			s.publishPosting(doc, client)
		}
		out["created"], out["posted"], out["documents"] = len(created), posted, nonNilSlice(created)
	}
	if stopped {
		out["stopped"] = true
	}
	out["errors_count"], out["errors"], out["missing_fields"] = nErr, nonNilSlice(errs), missingFields
	cd := map[string]any{} // skript bo'sh qoldirgan maydonlar uchun konstantadan keladigan qiymat (dialogda oldindan)
	for f := range missingFields {
		if v, ok := constDefaults[f]; ok {
			cd[f] = v
		}
	}
	out["constant_defaults"] = cd
	return out, nil
}

// onecCreateDoc - bitta 1C hujjatini yaratadi va (post) ötkazadi. Yaratiş boşlangaç sörov uzilsa ham oxirigaça boradi: aks
// holda hujjat qoralamada qolar, keyingi sinxronlaş esa uni "avval olingan" deb ötkazmasdi.
func (s *Server) onecCreateDoc(r *http.Request, doc *metadata.DocumentDef, row map[string]any, run *onecSyncRun, header map[string]any, sections map[string][]map[string]any, post bool) (onecDocSyncDoc, error) {
	item := onecDocSyncDoc{Key: strings.ToLower(asString(row["Ref_Key"])), Number: asString(row["Number"]), Date: onecWall(row["Date"])}
	ctx := r.Context()
	if post { // qayta ötkaziş tugaşi yaratişdan OLDIN kutiladi (processors.go dagi kabi)
		gctx, release, err := s.gate.enter(ctx)
		if err != nil {
			return item, err
		}
		defer release()
		ctx = gctx
	}
	if err := ctx.Err(); err != nil {
		return item, err
	}
	ctx = context.WithoutCancel(ctx)
	err := s.inTx(ctx, func(tx storage.Tx) error {
		if run != nil {
			if werr := writeAllTx(ctx, tx, run.creates, run.updates); werr != nil {
				return fmt.Errorf("1C elementlarini yozishda xato: %w", werr)
			}
		}
		var cerr error
		item.ID, cerr = document.CreateTx(ctx, tx, doc, header, sections)
		return cerr
	})
	if err != nil {
		return item, err
	}
	event := func(action, detail string, row map[string]any) {
		if el, ok := s.Store.(storage.EventLog); ok {
			s.appendEventQuiet(ctx, el, storage.ObjectEvent{Kind: "document", Object: doc.Name, ObjectID: item.ID, Action: action, User: storage.AuditUser(ctx), Detail: detail,
				Scope: s.scopeOf(metadata.PermDocuments, doc.Name, row)})
		}
	}
	event("create", "1C: "+item.Number, header)
	if !post {
		return item, nil
	}
	ctx, acted := withActedRow(ctx)
	period, err := s.postStored(r.WithContext(ctx), doc, item.ID)
	if err != nil {
		item.PostError = s.causeText(ctx, err)
		return item, nil
	}
	item.Posted = true
	event("post", period.Format(time.RFC3339), acted.fields)
	return item, nil
}

// decodeOneCDocSyncReq - so'rov tanasi; davr majburiy (YYYY-MM-DD, from <= to).
func decodeOneCDocSyncReq(r *http.Request) (onecDocSyncReq, error) {
	raw, err := decodeJSONRawObject(r)
	if err != nil {
		return onecDocSyncReq{}, err
	}
	var req onecDocSyncReq
	for k, v := range raw {
		switch k {
		case "onec":
			req.OneC = asString(v)
		case "object":
			req.Object = asString(v)
		case "from":
			req.From = strings.TrimSpace(asString(v))
		case "to":
			req.To = strings.TrimSpace(asString(v))
		case "dry_run":
			b, ok := v.(bool)
			if !ok {
				return req, fmt.Errorf("\"dry_run\" - true/false")
			}
			req.DryRun = b
		case "post":
			b, ok := v.(bool)
			if !ok {
				return req, fmt.Errorf("\"post\" - true/false")
			}
			req.Post = b
		case "defaults":
			if v == nil {
				continue
			}
			m, ok := v.(map[string]any)
			if !ok {
				return req, fmt.Errorf("\"defaults\" - JSON obyekt bo'lishi kerak")
			}
			req.Defaults = m
		default:
			return req, fmt.Errorf("noma'lum maydon %q", k)
		}
	}
	from, err1 := time.Parse("2006-01-02", req.From)
	to, err2 := time.Parse("2006-01-02", req.To)
	switch {
	case err1 != nil || err2 != nil:
		return req, fmt.Errorf("\"from\" va \"to\" - davr, sana YYYY-MM-DD ko'rinishida (majburiy)")
	case to.Before(from):
		return req, fmt.Errorf("davr noto'g'ri: \"to\" \"from\" dan oldin")
	}
	return req, nil
}

// onecDocSyncDefaults - standart qiymatlar faqat sarlavha maydonlariga (sana va 1C kaliti emas); turi
// oldindan tekshiriladi (xato - butun so'rov 400, hech narsa boshlanmaydi).
func onecDocSyncDefaults(doc *metadata.DocumentDef, def *metadata.OneCBasedOn, raw map[string]any) (map[string]any, error) {
	out := map[string]any{}
	known := fieldMap(doc.HeaderFields)
	for k, v := range raw {
		f, ok := known[k]
		if !ok || k == def.Key {
			return nil, fmt.Errorf("defaults: %q - Document.%s sarlavha maydoni emas (yoki 1C kaliti)", k, doc.Name)
		}
		if isEmptyRaw(v) {
			continue
		}
		if doc.PostExternal != nil && slices.Contains(doc.PostExternal.ResultFields, k) {
			return nil, fmt.Errorf("defaults: %w: %q", errExternalResult, k)
		}
		if _, err := coerceValue(f, v); err != nil {
			return nil, fmt.Errorf("defaults.%s: %w", k, err)
		}
		out[k] = v
	}
	return out, nil
}

// docConstDefaults - sarlavha maydonlarining `default_constant:` qiymatlari (bo'sh konstantalar - yo'q),
// so'rov tanasi shaklida.
func docConstDefaults(doc *metadata.DocumentDef, consts map[string]any) (map[string]any, error) {
	raw := map[string]any{}
	for _, f := range doc.HeaderFields {
		if f.DefaultConstant == "" {
			continue
		}
		if v, ok := consts[f.DefaultConstant]; ok && !isEmptyRaw(v) {
			raw[f.Name] = v
		}
	}
	if len(raw) == 0 {
		return raw, nil
	}
	return jsonRoundTrip(raw)
}

// missingRequired - majburiy sarlavha maydonlaridan berilmaganlari (ixtiyoriy va ПВХ maydonlar - yo'q).
func missingRequired(doc *metadata.DocumentDef, header map[string]any) []string {
	var out []string
	for _, f := range doc.HeaderFields {
		if f.Optional {
			continue
		}
		if _, ch := f.RefChartOfCharacteristics(); ch && f.Type == metadata.TypeRef {
			continue
		}
		v, ok := header[f.Name]
		if !ok || v == nil || (f.Type == metadata.TypeRef && v == "") {
			out = append(out, f.Name)
		}
	}
	return out
}

func isEmptyRaw(v any) bool {
	return v == nil || v == ""
}

// jsonRoundTrip - skript natijasini so'rov tanasi shakliga keltiradi (raqamlar json.Number) - qo'lda
// saqlash bilan aynan bir xil tekshiruvdan o'tishi uchun.
func jsonRoundTrip(v any) (map[string]any, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var out map[string]any
	if err := dec.Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

// postStored - saqlangan hujjatni o'z sanasi bilan o'tkazish (POST .../post kabi, savolsiz - REST).
func (s *Server) postStored(r *http.Request, doc *metadata.DocumentDef, id string) (time.Time, error) {
	if err := requirePostable(doc); err != nil {
		return time.Time{}, err
	}
	return s.postStoredCtx(r.Context(), principalName(r), doc, id)
}

// postStoredCtx - postStored, so'rovsiz (ishlov, reglament ishi): user - bildirishnomalar yuboruvchisi. Ötkazilgan
// hujjat maydonlari çaqiruvçiga withActedRow orqali qaytadi.
func (s *Server) postStoredCtx(ctx context.Context, user string, doc *metadata.DocumentDef, id string) (time.Time, error) {
	ctx, release, err := s.gate.enter(ctx)
	if err != nil {
		return time.Time{}, err
	}
	defer release()
	header, sections, err := s.fetchDocument(ctx, doc, id)
	if err != nil {
		return time.Time{}, err
	}
	if err := checkExactVersion(ctx, header); err != nil {
		return time.Time{}, err
	}
	if err := checkComplete(ctx, doc, header.Fields, sections); err != nil {
		return time.Time{}, err
	}
	period, _ := header.Fields[metadata.DocumentDateColumn].(time.Time)
	if period.IsZero() {
		return time.Time{}, fmt.Errorf("hujjat sanasi yo'q")
	}
	approved, err := s.approvalGate(ctx, doc, id, header.Fields, sections, period) // kelishuv (2026-12-07)
	if err != nil {
		return time.Time{}, err
	}
	if refetch, err := s.externalBeforePost(ctx, user, doc, id, header.Fields, nil); err != nil { // K1
		return time.Time{}, err
	} else if refetch {
		if header, sections, err = s.fetchDocument(ctx, doc, id); err != nil {
			return time.Time{}, err
		}
		if period, _ = header.Fields[metadata.DocumentDateColumn].(time.Time); period.IsZero() {
			return time.Time{}, fmt.Errorf("hujjat sanasi yo'q")
		}
		if approved, err = s.approvalGate(ctx, doc, id, header.Fields, sections, period); err != nil {
			return time.Time{}, err
		}
	}
	headerVals := make(map[string]any, len(header.Fields))
	for k, v := range header.Fields {
		headerVals[k] = v
	}
	sectionVals := make(map[string][]map[string]any, len(sections))
	for k, rows := range sections {
		sectionVals[k] = rows
	}
	past, operative := pastCheckOf(ctx), isOperative(period, s.now())
	res, err := posting.PostDocument(ctx, s.reg(), s.Store, posting.Input{
		Document: doc, DocumentID: id, Period: period, Operative: operative, CheckPast: past != nil,
		Header: headerVals, Sections: sectionVals, ExpectVersion: recordVersion(header), Check: postTxCheck(ctx, approved),
	})
	if err != nil {
		return time.Time{}, err
	}
	if past != nil {
		*past = append(*past, res.PastShortages...)
	}
	noteActedRow(ctx, header.Fields)
	document.MarkSequence(ctx, s.Store, doc, id)
	s.publishNotifications(res.Notifications, user)
	if res.Outbox > 0 {
		s.wakeOutbox()
	}
	return period, nil
}
