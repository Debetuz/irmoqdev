package api

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// lookupCatalog — nomi bo'yicha CatalogDef'ni topadi, topilmasa
// storage.ErrNotFound bilan (HTTP 404'ga xaritalanadi — qarang statusFor).
func (s *Server) lookupCatalog(name string) (*metadata.CatalogDef, error) {
	cat, ok := s.reg().Catalog(name)
	if !ok {
		return nil, fmt.Errorf("%w: catalog %q sxemada yo'q", storage.ErrNotFound, name)
	}
	return cat, nil
}

// recordJSON — storage.Record'ni JSON javob uchun tekis xaritaga aylantiradi
// (Record.ID alohida struct maydoni — Fields ichiga emas, shuning uchun
// bu yerda birlashtiriladi).
func recordJSON(rec storage.Record) map[string]any {
	out := make(map[string]any, len(rec.Fields)+1)
	for k, v := range rec.Fields {
		out[k] = v
	}
	if rec.ID != "" {
		out["id"] = rec.ID
	}
	return out
}

// POST /api/v1/catalogs/{name} — yangi spravochnik elementi yaratadi. So'rov
// tanasi — TEKIS JSON obyekt (barcha CatalogDef.Attributes uchun aniq bitta
// qiymat, chunki ular DB darajasida NOT NULL — qarang storage/postgres/
// ddl.go, catalogDDL). ID doim server tomonidan (UUIDv7) generatsiya
// qilinadi — StorageEngine hech qachon mijozdan ID kutmaydi (storage/
// types.go, Record doc-izohi).
func (s *Server) handleCatalogCreate(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	cat, err := s.lookupCatalog(name)
	if err != nil {
		writeError(w, err)
		return
	}
	idem, ok := s.idemBegin(w, r) // B59: Idempotency-Key
	if !ok {
		return
	}

	raw, err := decodeJSONFields(r)
	if err != nil {
		writeError(w, err)
		return
	}
	known := fieldMap(cat.Attributes)
	// Foydalanuvçi yuborgan maydonlar böyiça: quyida töldiriladigan böş qiymat - uning yozişi emas (O17).
	if !s.writeHiddenOK(w, r, metadata.PermCatalogs, cat.Name, raw) {
		return
	}
	// Foydalanuvçi yoza olmaydigan majburiy maydonni before_write töldirişi mumkin: u skriptdan keyin tekşiriladi.
	later := map[string]bool{}
	if cat.BeforeWrite != "" {
		later = principalOf(r).lockedSet(metadata.PermCatalogs, cat.Name)
	}
	if err := catalogCreateDefaults(cat, raw, later); err != nil {
		writeError(w, err)
		return
	}
	fields, err := coerceFields(known, raw)
	if err != nil {
		writeError(w, document.AtObject(err, metadata.PermCatalogs, cat.Name))
		return
	}

	if !s.rowWriteOK(r, metadata.PermCatalogs, cat.Name, nil, fields) {
		writeRowForbidden(w, nil)
		return
	}

	if err := catalogRequiredWhen(cat, fields); err != nil { // 2026-12-07: shartli majburiylik
		writeError(w, err)
		return
	}
	if err := s.checkHierarchyParent(r, cat, "", fields); err != nil {
		writeError(w, err)
		return
	}
	id, err := uuid.NewV7()
	if err != nil {
		writeError(w, fmt.Errorf("UUIDv7 generatsiyasida xato: %w", err))
		return
	}
	// B67: yozishdan oldingi tekshiruv (set() qiymatlari qo'shiladi; qator ruxsati qayta tekshiriladi - applySet).
	if err := s.catalogBeforeWrite(r, cat, "", true, fields); err != nil {
		writeError(w, err)
		return
	}
	if len(later) > 0 { // skript töldirmagan bölsa
		if err := catalogCreateDefaults(cat, maps.Clone(fields), nil); err != nil {
			writeError(w, err)
			return
		}
		if err := catalogRequiredWhen(cat, fields); err != nil { // şart skript töldirgan maydonga boğliq bölişi mumkin
			writeError(w, err)
			return
		}
	}
	rec := storage.Record{Table: postgres.CatalogTable(cat.Name), ID: id.String(), Fields: fields}
	resp := maskMap(expandChars(recordJSON(rec), charFieldNames(cat.Attributes)), s.hiddenFor(r, metadata.PermCatalogs, cat.Name))
	// Element, uning tarixdagi hodisasi va (berilgan bölsa) takrorlanmaslik kaliti (B59) bitta tranzaksiyada.
	err = s.inTx(r.Context(), func(tx storage.Tx) error {
		if err := tx.BulkInsert(r.Context(), rec.Table, []storage.Record{rec}); err != nil {
			return err
		}
		if err := storage.LogAction(r.Context(), tx, catalogAction(cat, rec.ID, "create", fields)); err != nil || idem == nil {
			return err
		}
		return idem.put(r.Context(), tx, http.StatusCreated, resp)
	})
	if err != nil {
		if s.idemFail(w, r, idem, err) {
			return
		}
		writeError(w, fmt.Errorf("catalog %q: yozib bo'lmadi: %w", cat.Name, err))
		return
	}

	writeJSON(w, http.StatusCreated, resp)
}

func catalogAction(cat *metadata.CatalogDef, id, action string, row map[string]any) storage.ObjectAction {
	return storage.ObjectAction{Kind: "catalog", Object: cat.Name, ID: id, Action: action, Row: row}
}

// updateCatalogRow - element qatori va uning tarixdagi hodisasi bitta tranzaksiyada; row - özgarişdan keyingi holati.
func (s *Server) updateCatalogRow(ctx context.Context, cat *metadata.CatalogDef, id, action string, fields map[string]any, version int64, row map[string]any) error {
	return s.inTx(ctx, func(tx storage.Tx) error {
		if err := tx.Update(ctx, postgres.CatalogTable(cat.Name), id, fields, version); err != nil {
			return err
		}
		return storage.LogAction(ctx, tx, catalogAction(cat, id, action, row))
	})
}

// GET /api/v1/catalogs/{name}/{id}
func (s *Server) handleCatalogGet(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	cat, err := s.lookupCatalog(name)
	if err != nil {
		writeError(w, err)
		return
	}
	view, err := s.catalogView(r, cat, r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// catalogView - element foydalanuvçiga körinadigan holda (GET javobi, Konfigurator «Köriş»).
func (s *Server) catalogView(r *http.Request, cat *metadata.CatalogDef, id string) (map[string]any, error) {
	recs, err := s.Store.Find(r.Context(), storage.Query{
		Table: postgres.CatalogTable(cat.Name),
		Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: id}},
	})
	if err != nil {
		return nil, fmt.Errorf("catalog %q: o'qishda xato: %w", cat.Name, err)
	}
	if len(recs) == 0 {
		return nil, fmt.Errorf("%w: catalog %q, id=%s", storage.ErrNotFound, cat.Name, id)
	}
	if err := rowReadable(r, metadata.PermCatalogs, cat.Name, recs[0].Fields); err != nil {
		return nil, err
	}
	return maskMap(expandChars(recordJSON(recs[0]), charFieldNames(cat.Attributes)), s.hiddenFor(r, metadata.PermCatalogs, cat.Name)), nil
}

// GET /api/v1/catalogs/{name}?<attr>=<qiymat>&limit=N&offset=M — ro'yxat,
// ixtiyoriy tenglik filtrlari bilan (faqat CatalogDef.Attributes'da e'lon
// qilingan maydonlar bo'yicha; noma'lum query parametri — xato). O'chirishga
// belgilangan (deleted=true, qarang deletion.go) yozuvlar standart holda
// qaytarilmaydi; `include_deleted=true` — hammasi. Tartib — "id" bo'yicha
// (UUIDv7 — yaratilish tartibi, unikal), shuning uchun offset sahifalari
// barqaror.
func (s *Server) handleCatalogList(w http.ResponseWriter, r *http.Request) {
	r, lang, xl, wantCols := s.listExportRequest(r) // ?format=xlsx (B21), columns (B25)
	name := r.PathValue("name")
	cat, err := s.lookupCatalog(name)
	if err != nil {
		writeError(w, err)
		return
	}

	hidden := s.hiddenFor(r, metadata.PermCatalogs, cat.Name)
	q, err := catalogListQuery(cat, r, hidden)
	if err != nil {
		writeListError(w, err)
		return
	}
	if !s.applyRowScope(w, r, &q, metadata.PermCatalogs, cat.Name) {
		return
	}

	recs, err := s.Store.Find(r.Context(), q)
	if err != nil {
		writeError(w, fmt.Errorf("catalog %q: o'qishda xato: %w", cat.Name, err))
		return
	}
	out := make([]map[string]any, len(recs))
	for i, rec := range recs {
		out[i] = recordJSON(rec)
	}
	if xl {
		s.writeListXLSX(w, r, cat.Name, pickSyn(cat.Synonyms, lang, cat.Name), lang, pickListCols(fieldCols(cat.Attributes, hidden, lang), wantCols), maskList(out, hidden))
		return
	}
	writeJSON(w, http.StatusOK, maskList(expandCharsList(out, charFieldNames(cat.Attributes)), hidden))
}

// catalogListQuery - röyxat sörovi: filtrlar, qidiruv va tartib (foydalanuvçining qator çegarasisiz).
func catalogListQuery(cat *metadata.CatalogDef, r *http.Request, hidden map[string]bool) (storage.Query, error) {
	q := storage.Query{
		Table:     postgres.CatalogTable(cat.Name),
		Where:     []storage.Condition{{Column: "deleted", Op: storage.OpEq, Value: false}},
		OrderBy:   []string{"id"},
		OrderKeys: defaultOrder(cat.OrderBy),
	}
	if cat.Hierarchical && len(q.OrderKeys) > 0 {
		// Ierarxik ma'lumotnomada papkalar baribir birinchi (1C va OneBase odati).
		q.OrderKeys = append([]storage.OrderKey{{Column: metadata.HierarchyIsGroup, Desc: true}}, q.OrderKeys...)
	}
	known := fieldMap(cat.Attributes)
	search, err := hideListFields(&q, r, hidden, known, cat.SearchFields)
	if err != nil {
		return q, err
	}
	return q, applyListFiltersSearch(&q, r, known, cat.SearchSet, search, nil) // search_fields (2026-12-17)
}

// GET /api/v1/catalogs/{name}/count?<röyxat filtrlari> (O198) - şu şartlarga mos yozuvlar soni: {"total": N}. Röyxatning özi
// sanalmaydi, sahifa sonini UI röyxat çizilgandan keyin, faqat sahifalaş kerak bölsa söraydi.
func (s *Server) handleCatalogCount(w http.ResponseWriter, r *http.Request) {
	cat, err := s.lookupCatalog(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	qs := r.URL.Query()
	for _, k := range []string{"limit", "offset", "sort", "order", "columns", "format", "lang"} {
		qs.Del(k)
	}
	r2 := r.Clone(r.Context())
	r2.URL.RawQuery = qs.Encode()
	q, err := catalogListQuery(cat, r2, s.hiddenFor(r, metadata.PermCatalogs, cat.Name))
	if err != nil {
		writeListError(w, err)
		return
	}
	conds, deny, err := principalOf(r).scope(metadata.PermCatalogs, s.canonicalName(metadata.PermCatalogs, cat.Name), metadata.ActionRead).conditions()
	if err != nil {
		writeRowForbidden(w, err)
		return
	}
	var n int64
	if !deny {
		q.Where = append(q.Where, conds...)
		if n, err = s.Store.Count(r.Context(), q); err != nil {
			writeError(w, fmt.Errorf("catalog %q: sanaşda xato: %w", cat.Name, err))
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"total": n})
}

// PUT /api/v1/catalogs/{name}/{id} — QISMAN yangilash: tanadagi
// `"version"` maydoni MAJBURIY (optimistic concurrency — storage.Engine.
// Update expectVersion parametri; mijoz avval GET orqali joriy version'ni
// bilishi kerak). Qolgan maydonlar — faqat berilganlari o'zgaradi.
func (s *Server) handleCatalogUpdate(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	id := r.PathValue("id")
	cat, err := s.lookupCatalog(name)
	if err != nil {
		writeError(w, err)
		return
	}

	raw, err := decodeJSONFields(r)
	if err != nil {
		writeError(w, err)
		return
	}
	rawVersion, ok := raw["version"]
	if !ok {
		writeError(w, fmt.Errorf("tana maydoni \"version\" berilmagan (optimistic concurrency uchun majburiy — avval GET bilan joriy qiymatni oling)"))
		return
	}
	delete(raw, "version")
	version, err := parseVersion(rawVersion)
	if err != nil {
		writeError(w, err)
		return
	}

	fields, err := coerceFields(fieldMap(cat.Attributes), raw)
	if err != nil {
		writeError(w, document.AtObject(err, metadata.PermCatalogs, cat.Name))
		return
	}
	if len(fields) == 0 {
		writeError(w, fmt.Errorf("o'zgartiriladigan hech qanday maydon berilmadi (\"version\"dan tashqari)"))
		return
	}

	if !s.writeHiddenOK(w, r, metadata.PermCatalogs, cat.Name, fields) {
		return
	}
	before := s.existingFields(r.Context(), metadata.PermCatalogs, cat.Name, id)
	if v, ok := before["version"].(int64); ok && v != version { // doira tekşirilgan versiya bilan yoziladigani bitta bölsin
		writeError(w, fmt.Errorf("catalog %q (id=%s): yangilanmadi: %w", cat.Name, id, storage.ErrStaleState))
		return
	}
	if before != nil {
		if err := s.rowCheck(r, metadata.PermCatalogs, cat.Name)(before); err != nil {
			writeError(w, err)
			return
		}
	}
	if !s.rowWriteOK(r, metadata.PermCatalogs, cat.Name, before, fields) {
		writeRowForbidden(w, nil)
		return
	}

	if catalogHasRequiredWhen(cat) {
		merged := map[string]any{}
		for k, v := range s.existingFields(r.Context(), metadata.PermCatalogs, cat.Name, id) {
			merged[k] = v
		}
		for k, v := range fields {
			merged[k] = v
		}
		if err := catalogRequiredWhen(cat, merged); err != nil {
			writeError(w, err)
			return
		}
	}
	if err := s.checkHierarchyParent(r, cat, id, fields); err != nil {
		writeError(w, err)
		return
	}
	if err := s.catalogBeforeWrite(r, cat, id, false, fields); err != nil { // B67
		writeError(w, err)
		return
	}
	if err := s.updateCatalogRow(r.Context(), cat, id, "update", fields, version, mergeFields(before, fields)); err != nil {
		writeError(w, fmt.Errorf("catalog %q (id=%s): yangilanmadi: %w", cat.Name, id, err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// parseVersion — JSON'dan kelgan "version" qiymatini int64'ga aylantiradi
// (json.Number yoki oddiy raqamli matn ham qabul qilinadi — qulaylik uchun).
func parseVersion(v any) (int64, error) {
	switch x := v.(type) {
	case interface{ Int64() (int64, error) }: // json.Number
		return x.Int64()
	case string:
		n, err := strconv.ParseInt(x, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("\"version\" butun son emas: %q", x)
		}
		return n, nil
	default:
		return 0, fmt.Errorf("\"version\" — son bo'lishi kerak, olingan JSON turi: %s", jsonKindOf(v))
	}
}

// checkHierarchyParent — ierarxik ma'lumotnomada `parent` (2026-12-01): faqat guruh (is_group) bo'lishi, o'ziga
// va o'z avlodiga ishora qilmasligi shart (aylana bo'lmasin).
func (s *Server) checkHierarchyParent(r *http.Request, cat *metadata.CatalogDef, selfID string, fields map[string]any) error {
	if !cat.Hierarchical {
		return nil
	}
	pid, _ := fields[metadata.HierarchyParent].(string)
	if pid == "" {
		return nil
	}
	table := postgres.CatalogTable(cat.Name)
	for cur, depth := pid, 0; cur != ""; depth++ {
		if strings.EqualFold(cur, selfID) {
			return fmt.Errorf("guruh o'ziga yoki o'z ichidagi guruhga joylashtirilmaydi (aylana)")
		}
		if depth > 64 {
			return fmt.Errorf("guruhlar ierarxiyasi juda chuqur yoki aylana")
		}
		recs, err := s.Store.Find(r.Context(), storage.Query{Table: table, Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: cur}}, Limit: 1})
		if err != nil {
			return err
		}
		if len(recs) == 0 {
			return fmt.Errorf("%w: guruh %s topilmadi", storage.ErrNotFound, cur)
		}
		if depth == 0 {
			if g, _ := recs[0].Fields[metadata.HierarchyIsGroup].(bool); !g {
				return fmt.Errorf("\"%s\" — guruh emas: element faqat guruh ichiga joylashtiriladi", metadata.HierarchyParent)
			}
		}
		cur, _ = recs[0].Fields[metadata.HierarchyParent].(string)
	}
	return nil
}

func catalogHasRequiredWhen(cat *metadata.CatalogDef) bool {
	for _, f := range cat.Attributes {
		if len(f.RequiredWhen) > 0 {
			return true
		}
	}
	return false
}

// catalogRequiredWhen — `required_when` (2026-12-07): shart bajarilsa maydon bo'sh bo'lmasligi kerak. values -
// elementning to'liq qiymatlari (tahrirda joriy + o'zgarishlar).
func catalogRequiredWhen(cat *metadata.CatalogDef, values map[string]any) error {
	for _, f := range cat.Attributes {
		if len(f.RequiredWhen) == 0 || !metadata.ConditionsMet(f.RequiredWhen, values, cat.Attributes) {
			continue
		}
		if metadata.BlankValue(values[f.Name]) {
			return &document.FieldError{Group: metadata.PermCatalogs, Object: cat.Name, Field: f.Name, Reason: document.ReasonRequired, Err: fmt.Errorf("%w: %q", document.ErrRequiredWhen, f.Name)}
		}
	}
	return nil
}

// catalogCreateDefaults — yangi element maydonlari: ierarxiyada is_group, guruhda ixtiyoriy maydonlar, `optional`
// maydonlar bo'sh qiymat bilan to'ldiriladi; boshqa berilmagan maydon - xato (REST va so'rov tilidagi INSERT uchun umumiy).
func catalogCreateDefaults(cat *metadata.CatalogDef, raw map[string]any, later map[string]bool) error {
	isGroup, _ := raw[metadata.HierarchyIsGroup].(bool)
	for _, f := range cat.Attributes {
		if _, ok := raw[f.Name]; !ok && cat.Hierarchical && f.Name == metadata.HierarchyIsGroup {
			raw[f.Name] = false // ierarxik ma'lumotnoma: berilmasa — element (2026-12-01)
			continue
		}
		if v, ok := raw[f.Name]; f.GroupOptional && (!ok || metadata.BlankValue(v)) {
			if !isGroup && later[f.Name] {
				continue
			}
			if !isGroup {
				return missingField(metadata.PermCatalogs, cat.Name, f.Name)
			}
			if f.Type == metadata.TypeString {
				raw[f.Name] = "" // guruhda bo'sh (2026-12-01)
			} else {
				raw[f.Name] = nil
			}
			continue
		}
		if _, ok := raw[f.Name]; !ok && f.Optional {
			if f.Type == metadata.TypeString {
				raw[f.Name] = "" // ixtiyoriy matn maydoni (2026-12-01)
			} else {
				raw[f.Name] = nil // ixtiyoriy son/sana/havola — NULL
			}
			continue
		}
		if _, ok := raw[f.Name]; !ok && !later[f.Name] && len(charFieldNames([]metadata.FieldDef{f})) == 0 { // ПВХ maydoni ixtiyoriy
			return missingField(metadata.PermCatalogs, cat.Name, f.Name)
		}
	}
	return nil
}
