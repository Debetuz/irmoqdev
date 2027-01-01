package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/internal/onec"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// "1C'dan to'ldirish" (2026-12-07, docs/onec_bux_reja_2026-12-06.md, 4-bosqich). Hujjatning based_on
// manbasi 1C hujjati (metadata.OneCBasedOn):
//
//	GET  /api/v1/documents/{name}/onec-choices?onec=&object=&from=&to=&q=&skip=   - 1C hujjatlarini tanlash
//	POST /api/v1/documents/{name}/based-on {"onec": "buh", "object": "...", "key": "<guid>"} - qoralama
//
// Qoralama HECH NARSA SAQLAMAYDI (based_on qoidasi). Skriptdagi onec_ref(ma'lumotnoma, guid) topa olmagan
// element e'londagi `missing` bo'yicha: auto/ask - qoralamada oldindan berilgan id bilan `pending` ro'yxatiga
// tushadi va hujjat saqlanganda (POST /documents/{name}, "onec_create") 1C ma'lumoti bilan ma'lumotnomaga
// hujjat bilan BITTA tranzaksiyada yoziladi; sync - avval ma'lumotnoma sinxronlanadi (3-bosqich), keyin
// skript qayta ishlaydi, baribir topilmasa - `missing` ro'yxatida aniq sabab bilan.

const (
	onecChoicesPage  = 50
	onecMaxPending   = 500 // bitta hujjatdagi topilmagan elementlar chegarasi
	onecGUIDChunk    = 20  // `Ref_Key eq guid'...' or ...` bitta so'rovda
	onecQueryMaxLen  = 50
	onecWallLayout1C = "2006-01-02T15:04:05"
)

// onecPending - topilmagan 1C elementi: qoralamada `id` bilan turadi, saqlashda yaratiladi.
type onecPending struct {
	Catalog string `json:"catalog"`
	GUID    string `json:"guid"`
	ID      string `json:"id"`
	Title   string `json:"title,omitempty"`
}

type onecMissing struct {
	Catalog string `json:"catalog"`
	GUID    string `json:"guid"`
	Reason  string `json:"reason"`
}

// onecBasedOnJSON - /metadata: hujjatni qaysi 1C hujjatlaridan to'ldirish mumkin.
func onecBasedOnJSON(d *metadata.DocumentDef) []map[string]any {
	var out []map[string]any
	for _, b := range d.BasedOn {
		if b.OneC == nil {
			continue
		}
		cols := make([]string, len(b.OneC.List))
		for i, c := range b.OneC.List {
			cols[i] = c.Name
		}
		out = append(out, map[string]any{"onec": b.OneC.Source, "object": b.OneC.Object, "columns": cols, "missing": b.OneC.Missing, "key": b.OneC.Key})
	}
	return out
}

// onecFillDef - so'rovdagi ulanish va obyekt bo'yicha e'lon; foydalanuvchi nishon hujjatga yoza olishi shart.
func (s *Server) onecFillDef(r *http.Request, target *metadata.DocumentDef, source, object string) (*metadata.OneCBasedOn, string, error) {
	def, script := target.OneCBasedOnFor(source, object)
	if def == nil {
		return nil, "", fmt.Errorf("document %q 1C %s/%s dan to'ldirilmaydi (sxemada based_on: onec yo'q)", target.Name, source, object)
	}
	if p := principalOf(r); p != nil && !p.Admin && !p.can(metadata.PermDocuments, target.Name, metadata.ActionWrite) {
		return nil, "", errForbiddenWrite(target.Name)
	}
	return def, script, nil
}

func errForbiddenWrite(doc string) error {
	return fmt.Errorf("%w: Document.%s ga yozish huquqi yo'q", errForbidden1C, doc)
}

// errForbidden1C - 403 (classify).
var errForbidden1C = errors.New("ruxsat yo'q")

// handleDocumentOneCChoices - 1C hujjatlari ro'yxati (tanlash oynasi uchun), sahifalab.
func (s *Server) handleDocumentOneCChoices(w http.ResponseWriter, r *http.Request) {
	target, err := s.lookupDocument(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	q := r.URL.Query()
	def, _, err := s.onecFillDef(r, target, q.Get("onec"), q.Get("object"))
	if err != nil {
		s.writeOneCErr(w, err)
		return
	}
	parts := []string{"DeletionMark eq false"}
	if def.Filter != "" {
		parts = append(parts, "("+def.Filter+")")
	}
	for _, x := range []struct{ key, op, tail string }{{"from", "ge", "T00:00:00"}, {"to", "le", "T23:59:59"}} {
		v := strings.TrimSpace(q.Get(x.key))
		if v == "" {
			continue
		}
		if _, err := time.Parse("2006-01-02", v); err != nil {
			writeError(w, fmt.Errorf("%s: sana YYYY-MM-DD ko'rinishida bo'lishi kerak", x.key))
			return
		}
		parts = append(parts, "Date "+x.op+" datetime'"+v+x.tail+"'")
	}
	if v := strings.TrimSpace(q.Get("q")); v != "" {
		if len([]rune(v)) > onecQueryMaxLen {
			writeError(w, fmt.Errorf("q: %d belgidan uzun", onecQueryMaxLen))
			return
		}
		parts = append(parts, "substringof('"+strings.ReplaceAll(v, "'", "''")+"', Number)")
	}
	skip := 0
	if v := q.Get("skip"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			writeError(w, fmt.Errorf("skip: manfiy bo'lmagan butun son"))
			return
		}
		skip = n
	}
	sel := []string{"Ref_Key", "Number", "Date", "Posted"}
	expand := splitList(def.Expand)
	for _, c := range def.List {
		if !containsStr(sel, c.Path) {
			sel = append(sel, c.Path)
		}
		if i := strings.Index(c.Path, "/"); i > 0 && !containsStr(expand, c.Path[:i]) {
			expand = append(expand, c.Path[:i])
		}
	}
	cl, err := s.oneCClient(r.Context(), def.Source)
	if err != nil {
		writeError(w, err)
		return
	}
	rows, err := cl.List(r.Context(), def.Object, onec.ListOptions{
		Filter: strings.Join(parts, " and "), Select: strings.Join(sel, ","), Expand: strings.Join(expand, ","),
		OrderBy: "Date desc", Top: onecChoicesPage + 1, Skip: skip,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	more := len(rows) > onecChoicesPage
	if more {
		rows = rows[:onecChoicesPage]
	}
	guids := make([]string, 0, len(rows))
	for _, row := range rows {
		guids = append(guids, strings.ToLower(asString(row["Ref_Key"])))
	}
	imported, err := s.onecImported(r.Context(), target, def, guids, principalOf(r).scope(metadata.PermDocuments, target.Name, metadata.ActionRead))
	if err != nil {
		writeError(w, err)
		return
	}
	cols := make([]string, len(def.List))
	for i, c := range def.List {
		cols[i] = c.Name
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		guid := strings.ToLower(asString(row["Ref_Key"]))
		vals := map[string]any{}
		for _, c := range def.List {
			vals[c.Name] = onecDisplay(onecPath(row, c.Path))
		}
		item := map[string]any{"key": guid, "number": asString(row["Number"]), "date": onecWall(row["Date"]), "posted": row["Posted"] == true, "values": vals}
		if im, ok := imported[guid]; ok {
			item["imported"] = im // böş röyxat - olingan, lekin hujjat bu foydalanuvçiga yopiq
		}
		out = append(out, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"columns": cols, "rows": out, "more": more, "skip": skip})
}

// onecImported - shu 1C GUID'lar bilan avval to'ldirilgan (saqlangan, o'chirilmagan) hujjatlar. sc doirasidan taşqaridagi
// hujjat röyxatga qöşilmaydi, GUID'ning özi esa natijada qoladi: 1C hujjati olingan.
func (s *Server) onecImported(ctx context.Context, target *metadata.DocumentDef, def *metadata.OneCBasedOn, guids []string, sc rowScope) (map[string][]map[string]any, error) {
	out := map[string][]map[string]any{}
	if def.Key == "" || len(guids) == 0 {
		return out, nil
	}
	recs, err := s.Store.Find(ctx, storage.Query{Table: postgres.DocumentTable(target.Name), Where: []storage.Condition{
		{Column: def.Key, Op: storage.OpIn, Value: guids},
		{Column: "deleted", Op: storage.OpEq, Value: false},
	}})
	if err != nil {
		return nil, err
	}
	for _, rec := range recs {
		g := strings.ToLower(asString(rec.Fields[def.Key]))
		if out[g] == nil {
			out[g] = []map[string]any{}
		}
		if sc.matches(rec.Fields) {
			out[g] = append(out[g], map[string]any{"id": rec.ID, "number": rec.Fields["number"], "posted": rec.Fields["posted"]})
		}
	}
	return out, nil
}

// handleDocumentBasedOnOneC - 1C hujjatidan qoralama (handleDocumentBasedOn'dan chaqiriladi).
func (s *Server) handleDocumentBasedOnOneC(w http.ResponseWriter, r *http.Request, target *metadata.DocumentDef, req basedOnRequest) {
	def, script, err := s.onecFillDef(r, target, req.OneC, req.Object)
	if err != nil {
		s.writeOneCErr(w, err)
		return
	}
	key := strings.ToLower(strings.TrimSpace(req.Key))
	if !uuidRe.MatchString(key) {
		writeError(w, fmt.Errorf("\"key\" - 1C hujjatining GUID'i (Ref_Key)"))
		return
	}
	cl, err := s.oneCClient(r.Context(), def.Source)
	if err != nil {
		writeError(w, err)
		return
	}
	src, err := cl.Get(r.Context(), def.Object, key, def.Expand)
	if onec.IsNotFound(err) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "1C hujjati topilmadi: " + def.Object + " " + key, "code": "not_found"})
		return
	}
	if err != nil {
		writeError(w, err)
		return
	}
	consts, err := s.scriptConstants(r)
	if err != nil {
		writeError(w, err)
		return
	}
	run := func(rv *onecResolver) (*businesslogic.FillResult, error) {
		return businesslogic.RunFill(s.reg(), script, businesslogic.FillContext{
			Target: target, OneCSource: src, OneCRef: rv.ref,
			Query: s.scriptQuery(r.Context()), QueryPrivileged: s.scriptQueryPrivileged(r.Context()), Constants: consts, OneC: s.scriptOneC(r.Context()),
		})
	}
	rv := &onecResolver{s: s, ctx: r.Context()}
	res, err := run(rv)
	if err != nil {
		writeError(w, err)
		return
	}
	var synced []*onecSyncReport
	if def.Missing == metadata.OneCMissingSync && len(rv.pending) > 0 {
		var cats []string
		for _, p := range rv.pending {
			if !containsStr(cats, p.Catalog) {
				cats = append(cats, p.Catalog)
			}
		}
		if synced, err = s.onecSyncCatalogs(r, cats); err != nil {
			s.writeOneCErr(w, err)
			return
		}
		rv = &onecResolver{s: s, ctx: r.Context(), strict: true}
		if res, err = run(rv); err != nil {
			writeError(w, err)
			return
		}
	}
	if def.Key != "" {
		res.Header[def.Key] = key
	}
	if _, ok := res.Header[metadata.DocumentDateColumn]; !ok {
		if d := onecWall(src["Date"]); d != "" {
			res.Header[metadata.DocumentDateColumn] = d
		}
	}
	for i := range rv.pending {
		rv.pending[i].Title = s.onecTitle(r.Context(), rv.pending[i].Catalog, rv.pending[i].GUID)
	}
	dups, err := s.onecImported(r.Context(), target, def, []string{key}, principalOf(r).scope(metadata.PermDocuments, target.Name, metadata.ActionRead))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"header": maskMap(res.Header, s.hiddenFor(r, metadata.PermDocuments, target.Name)), "sections": res.Sections,
		"based_on":       map[string]any{"onec": def.Source, "object": def.Object, "key": key, "number": asString(src["Number"])},
		"missing_policy": def.Missing,
		"pending":        nonNilSlice(rv.pending),
		"missing":        nonNilSlice(rv.missing),
		"duplicates":     nonNilSlice(dups[key]),
		"synced":         synced,
	})
}

func nonNilSlice[T any](v []T) []T {
	if v == nil {
		return []T{}
	}
	return v
}

// onecResolver - skriptdagi onec_ref: 1C GUID -> IRMOQ id (ma'lumotnomaning onec.key maydoni bo'yicha).
type onecResolver struct {
	s       *Server
	ctx     context.Context
	strict  bool // topilmasa pending emas, missing (sync siyosatida qayta ishlaganda)
	cache   map[string]string
	pending []onecPending
	missing []onecMissing
}

func (rv *onecResolver) ref(catalog, guid string) (string, error) {
	cat, ok := rv.s.reg().Catalog(catalog)
	if !ok {
		return "", fmt.Errorf("Catalog.%s sxemada yo'q", catalog)
	}
	if cat.OneC == nil {
		return "", fmt.Errorf("Catalog.%s da onec: (1C bilan moslash) e'lon qilinmagan - onec_ref uchun kerak", cat.Name)
	}
	if !uuidRe.MatchString(guid) {
		return "", fmt.Errorf("%q - GUID emas", guid)
	}
	ck := cat.Name + "/" + guid
	if id, ok := rv.cache[ck]; ok {
		return id, nil
	}
	if rv.cache == nil {
		rv.cache = map[string]string{}
	}
	recs, err := rv.s.Store.Find(rv.ctx, storage.Query{Table: postgres.CatalogTable(cat.Name), Limit: 1,
		Where: []storage.Condition{{Column: cat.OneC.Key, Op: storage.OpEq, Value: guid}}})
	if err != nil {
		return "", err
	}
	id := ""
	switch {
	case len(recs) > 0:
		id = recs[0].ID
	case rv.strict:
		rv.missing = append(rv.missing, onecMissing{Catalog: cat.Name, GUID: guid, Reason: "sinxronlashdan keyin ham IRMOQ'da topilmadi (1C'da o'chirilgan, filtrga mos emas yoki majburiy maydoni bo'sh)"})
	default:
		if len(rv.pending) >= onecMaxPending {
			return "", fmt.Errorf("topilmagan elementlar %d tadan ko'p - avval ma'lumotnomani sinxronlang", onecMaxPending)
		}
		u, err := uuid.NewV7()
		if err != nil {
			return "", err
		}
		id = u.String()
		rv.pending = append(rv.pending, onecPending{Catalog: cat.Name, GUID: guid, ID: id})
	}
	rv.cache[ck] = id
	return id, nil
}

// onecTitle - topilmagan element nomi (formada ko'rsatish uchun); o'qib bo'lmasa bo'sh.
func (s *Server) onecTitle(ctx context.Context, catalog, guid string) string {
	cat, ok := s.reg().Catalog(catalog)
	if !ok || cat.OneC == nil {
		return ""
	}
	cl, err := s.oneCClient(ctx, cat.OneC.Source)
	if err != nil {
		return ""
	}
	row, err := cl.Get(ctx, cat.OneC.Object, guid, "")
	if err != nil {
		return ""
	}
	if m, ok := cat.OneC.OneCField(metadata.CatalogLabelField(cat.Attributes)); ok {
		if v := asString(row[m.Prop]); v != "" {
			return v
		}
	}
	return asString(row["Description"])
}

// onecSyncAllowed - 1C bilan sinxronlash (yoki elementlarni yaratish) huquqi: qator cheklovisiz va
// har bir ma'lumotnomaga yozish.
func onecSyncAllowed(p *principal, order []string, what string) error {
	if p.restricted() {
		return fmt.Errorf("%w: 1C bilan sinxronlash qator cheklovi bor foydalanuvchiga ochilmaydi", errForbidden1C)
	}
	for _, n := range order {
		if p != nil && !p.Admin && !p.can(metadata.PermCatalogs, n, metadata.ActionWrite) {
			return fmt.Errorf("%w: Catalog.%s ga yozish huquqi yo'q (%s)", errForbidden1C, n, what)
		}
	}
	return nil
}

// onecOrder - bir nechta ma'lumotnoma uchun sinxronlash tartibi (bog'liqlar avval, takrorsiz).
func (s *Server) onecOrder(cats []string) []string {
	var order []string
	for _, c := range cats {
		for _, n := range s.reg().OneCSyncOrder(c) {
			if !containsStr(order, n) {
				order = append(order, n)
			}
		}
	}
	return order
}

// onecSyncCatalogs - `missing: sync`: ma'lumotnomalar to'liq sinxronlanadi (3-bosqich) va yoziladi.
func (s *Server) onecSyncCatalogs(r *http.Request, cats []string) ([]*onecSyncReport, error) {
	order := s.onecOrder(cats)
	if err := onecSyncAllowed(principalOf(r), order, "1C'dan to'ldirishda sinxronlash"); err != nil {
		return nil, err
	}
	run := &onecSyncRun{ids: map[string]map[string]string{}}
	for _, n := range order {
		c, _ := s.reg().Catalog(n)
		if err := s.onecSyncCatalog(r.Context(), c, run); err != nil {
			return nil, err
		}
	}
	if len(run.creates) > 0 || len(run.updates) > 0 {
		if err := s.writeAllCtx(r.Context(), run.creates, run.updates); err != nil {
			return nil, fmt.Errorf("1C sinxronlash: yozishda xato (hech narsa yozilmadi): %w", err)
		}
		for _, rp := range run.reports {
			if rp.Created+rp.Updated > 0 {
				s.publishChange("catalog", rp.Catalog, "", "onec-sync", clientOf(r))
			}
		}
	}
	return run.reports, nil
}

// onecPrepareCreate - hujjat saqlanganda topilmagan elementlarni yaratish rejasi: faqat shu GUID'lar (va ular
// havola qilgan, IRMOQ'da yo'q elementlar) 1C'dan o'qiladi. idmap - qoralamadagi id -> haqiqiy id (element
// match bo'yicha mavjudiga biriktirilganda farq qiladi). Hech narsa yozilmaydi.
func (s *Server) onecPrepareCreate(r *http.Request, pend []onecPending) (*onecSyncRun, map[string]string, error) {
	ctx := r.Context()
	if len(pend) > onecMaxPending {
		return nil, nil, fmt.Errorf("onec_create: %d tadan ko'p element", onecMaxPending)
	}
	run := &onecSyncRun{ids: map[string]map[string]string{}, only: map[string]map[string]bool{},
		rows: map[string][]map[string]any{}, preset: map[string]map[string]string{}}
	var cats []string
	for i, p := range pend {
		cat, ok := s.reg().Catalog(p.Catalog)
		guid := strings.ToLower(p.GUID)
		switch {
		case !ok || cat.OneC == nil:
			return nil, nil, fmt.Errorf("onec_create[%d]: Catalog.%s da onec: e'lon qilinmagan", i, p.Catalog)
		case !uuidRe.MatchString(guid) || !uuidRe.MatchString(p.ID):
			return nil, nil, fmt.Errorf("onec_create[%d]: guid va id - GUID bo'lishi kerak", i)
		}
		if run.only[cat.Name] == nil {
			run.only[cat.Name], run.preset[cat.Name] = map[string]bool{}, map[string]string{}
			cats = append(cats, cat.Name)
		}
		run.only[cat.Name][guid] = true
		run.preset[cat.Name][guid] = strings.ToLower(p.ID)
	}
	order := s.onecOrder(cats)
	if err := onecSyncAllowed(principalOf(r), order, "1C'dan to'ldirilgan hujjatdagi yangi elementlar"); err != nil {
		return nil, nil, err
	}
	for _, n := range order {
		if run.only[n] == nil {
			run.only[n] = map[string]bool{}
		}
	}
	// Teskari tartibda (bog'liq ma'lumotnoma keyinroq): o'qilgan elementlar havola qilgan, IRMOQ'da yo'q
	// elementlar ham ro'yxatga qo'shiladi (tovar - o'lchov birligi, guruh - ota guruh).
	fetched := map[string]map[string]bool{}
	for i := len(order) - 1; i >= 0; i-- {
		cat, _ := s.reg().Catalog(order[i])
		if fetched[cat.Name] == nil {
			fetched[cat.Name] = map[string]bool{}
		}
		for {
			var need []string
			for g := range run.only[cat.Name] {
				if !fetched[cat.Name][g] {
					need = append(need, g)
					fetched[cat.Name][g] = true
				}
			}
			if len(need) == 0 {
				break
			}
			rows, err := s.onecFetchGUIDs(ctx, cat, need)
			if err != nil {
				return nil, nil, err
			}
			run.rows[cat.Name] = append(run.rows[cat.Name], rows...)
			for _, row := range rows {
				for _, m := range cat.OneC.Fields {
					if !m.Ref {
						continue
					}
					f, _ := cat.Attr(m.Field)
					tc, ok := f.RefCatalog()
					if !ok || tc.OneC == nil {
						continue
					}
					if err := s.onecNeed(ctx, run, tc, row[m.Prop]); err != nil {
						return nil, nil, err
					}
				}
				if cat.OneC.Groups {
					if err := s.onecNeed(ctx, run, cat, row["Parent_Key"]); err != nil {
						return nil, nil, err
					}
				}
			}
		}
	}
	for _, n := range order {
		c, _ := s.reg().Catalog(n)
		if err := s.onecSyncCatalog(ctx, c, run); err != nil {
			return nil, nil, err
		}
	}
	idmap := map[string]string{}
	var fails []string
	for _, p := range pend {
		cat, _ := s.reg().Catalog(p.Catalog)
		guid := strings.ToLower(p.GUID)
		id := run.ids[cat.Name][guid]
		if id == "" {
			reason := "1C'da topilmadi yoki onec.filter ga mos emas"
			for _, rp := range run.reports {
				if rp.Catalog != cat.Name {
					continue
				}
				for _, n := range rp.Skipped {
					if n.Key == guid {
						reason = n.Title + ": " + n.Reason
					}
				}
			}
			fails = append(fails, fmt.Sprintf("Catalog.%s %s - %s", cat.Name, guid, reason))
			continue
		}
		if id != strings.ToLower(p.ID) {
			idmap[strings.ToLower(p.ID)] = id
		}
	}
	if len(fails) > 0 {
		return nil, nil, fmt.Errorf("1C elementlari yaratilmadi (hujjat saqlanmadi): %s", strings.Join(fails, "; "))
	}
	return run, idmap, nil
}

// onecNeed - havola qilingan 1C elementi IRMOQ'da yo'q bo'lsa yaratish ro'yxatiga qo'shadi.
func (s *Server) onecNeed(ctx context.Context, run *onecSyncRun, cat *metadata.CatalogDef, raw any) error {
	g := strings.ToLower(asString(raw))
	if !uuidRe.MatchString(g) || g == onecEmptyGUID || run.only[cat.Name] == nil || run.only[cat.Name][g] {
		return nil
	}
	recs, err := s.Store.Find(ctx, storage.Query{Table: postgres.CatalogTable(cat.Name), Limit: 1,
		Where: []storage.Condition{{Column: cat.OneC.Key, Op: storage.OpEq, Value: g}}})
	if err != nil {
		return err
	}
	if len(recs) == 0 {
		run.only[cat.Name][g] = true
	}
	return nil
}

// onecFetchGUIDs - ma'lumotnoma elementlari GUID bo'yicha (onec.filter bilan birga).
func (s *Server) onecFetchGUIDs(ctx context.Context, cat *metadata.CatalogDef, guids []string) ([]map[string]any, error) {
	cl, err := s.oneCClient(ctx, cat.OneC.Source)
	if err != nil {
		return nil, err
	}
	var out []map[string]any
	for len(guids) > 0 {
		n := min(onecGUIDChunk, len(guids))
		ors := make([]string, n)
		for i, g := range guids[:n] {
			ors[i] = "Ref_Key eq guid'" + g + "'"
		}
		guids = guids[n:]
		f := "(" + strings.Join(ors, " or ") + ")"
		if cat.OneC.Filter != "" {
			f = "(" + cat.OneC.Filter + ") and " + f
		}
		rows, err := cl.List(ctx, cat.OneC.Object, onec.ListOptions{Filter: f, Select: strings.Join(onecSelect(cat.OneC), ","), All: true})
		if err != nil {
			return nil, fmt.Errorf("Catalog.%s: 1C'dan o'qib bo'lmadi: %w", cat.Name, err)
		}
		out = append(out, rows...)
	}
	return out, nil
}

// onecReplaceIDs - qoralamadagi id'larni haqiqiy id'larga almashtiradi (xom qiymatlar, coerce'dan oldin).
func onecReplaceIDs(body *documentBody, idmap map[string]string) {
	if len(idmap) == 0 {
		return
	}
	swap := func(m map[string]any) {
		for k, v := range m {
			if str, ok := v.(string); ok {
				if n, ok := idmap[strings.ToLower(str)]; ok {
					m[k] = n
				}
			}
		}
	}
	swap(body.Header)
	for _, rows := range body.Sections {
		for _, row := range rows {
			swap(row)
		}
	}
}

// writeOneCErr - huquq xatosi 403, qolgani odatdagidek.
func (s *Server) writeOneCErr(w http.ResponseWriter, err error) {
	if errors.Is(err, errForbidden1C) {
		writeRowForbidden(w, err)
		return
	}
	writeError(w, err)
}

// onecPath - "Xossa" yoki "Xossa/Ichki" qiymati.
func onecPath(row map[string]any, path string) any {
	var cur any = row
	for _, p := range strings.Split(path, "/") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = m[p]
	}
	return cur
}

// onecDisplay - ro'yxatda ko'rsatish: son - aniq matn, sana - devor soati.
func onecDisplay(v any) any {
	switch x := v.(type) {
	case decimal.Decimal:
		return x.String()
	case string:
		if w := onecWall(x); w != "" {
			return w
		}
		return x
	}
	return v
}

// onecWall - 1C sanasi ("2026-12-05T10:30:00") -> IRMOQ devor soati ("...Z"); bo'sh sana yoki boshqa matn - "".
func onecWall(v any) string {
	t, err := time.Parse(onecWallLayout1C, asString(v))
	if err != nil || t.Year() <= 1 {
		return ""
	}
	return t.Format("2006-01-02T15:04:05Z")
}

func splitList(s string) []string {
	var out []string
	for _, x := range strings.Split(s, ",") {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}
