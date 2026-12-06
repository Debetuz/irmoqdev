package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/internal/xlsx"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Excel/CSV import (2026-12-01, Savdo P4; OneBase `импорт_номенклатуры`): kichik korxona ma'lumotni
// (tovarlar, kontragentlar, boshlang'ich qoldiq qatorlari) Excel'dan olib keladi.
//
//	POST /api/v1/import/parse                      fayl (xlsx yoki CSV) -> {rows: [[...]]} (matn jadvali)
//	POST /api/v1/catalogs/{name}/import            {rows: [{maydon: matn}], key?, dry_run?} — hammasi yoki hech narsa
//	POST /api/v1/documents/{name}/import-rows      {section, rows: [{maydon: matn}]} -> tayyor qatorlar (saqlanmaydi)
//
// Matndan qiymatga: decimal — "1 234,50" ham qabul qilinadi (bo'sh joy olib tashlanadi, vergul -> nuqta; hech
// qachon float emas); sana — YYYY-MM-DD, YYYY-MM-DDTHH:MM:SS yoki DD.MM.YYYY ("devor soati"); enum — qiymat yoki
// sinonimi; ma'lumotnomaga havola — id, nom maydoni yoki boshqa matn maydoni (masalan SKU, STIR) bo'yicha
// aniq (katta-kichik harfga sezgir emas) moslik; hisob — kodi bo'yicha. Topilmasa yoki noaniq bo'lsa — qator xatosi.

const (
	importMaxBytes = 10 << 20
	importMaxRows  = 20000
	importMaxErrs  = 50
)

// POST /api/v1/import/parse
func (s *Server) handleImportParse(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(io.LimitReader(r.Body, importMaxBytes+1))
	if err != nil {
		writeError(w, fmt.Errorf("faylni o'qib bo'lmadi: %w", err))
		return
	}
	if len(data) > importMaxBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, errorBody{Error: "fayl 10 MB dan katta", Code: "invalid_request"})
		return
	}
	var rows [][]string
	if bytes.HasPrefix(data, []byte("PK")) {
		rows, err = xlsx.Read(data, importMaxRows)
	} else {
		rows, err = xlsx.ReadCSV(data, importMaxRows)
	}
	if err != nil {
		writeError(w, fmt.Errorf("fayl: %w", err))
		return
	}
	if rows == nil {
		rows = [][]string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"rows": rows})
}

type importRequest struct {
	Rows   []map[string]string `json:"rows"`
	Key    string              `json:"key"`
	DryRun bool                `json:"dry_run"`
}

type importRowError struct {
	Row   int    `json:"row"` // 1'dan (ma'lumot qatori, sarlavhasiz)
	Field string `json:"field,omitempty"`
	Error string `json:"error"`
	// Code (2026-12-06): havola uchun "not_found" yoki "ambiguous" - UI xabarni o'z tilida beradi.
	Code string `json:"code,omitempty"`
}

var (
	errImportNotFound  = errors.New("topilmadi")
	errImportAmbiguous = errors.New("noaniq")
)

// importErrCode - qator xatosining barqaror kodi (havola topilmadi / noaniq), boshqa xatolarda bo'sh.
func importErrCode(err error) string {
	switch {
	case errors.Is(err, errImportNotFound):
		return "not_found"
	case errors.Is(err, errImportAmbiguous):
		return "ambiguous"
	}
	return ""
}

// POST /api/v1/catalogs/{name}/import
func (s *Server) handleCatalogImport(w http.ResponseWriter, r *http.Request) {
	cat, ok := s.reg().Catalog(r.PathValue("name"))
	if !ok {
		writeError(w, fmt.Errorf("%w: catalog %q sxemada yo'q", storage.ErrNotFound, r.PathValue("name")))
		return
	}
	var req importRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if len(req.Rows) > importMaxRows {
		writeError(w, fmt.Errorf("ko'pi bilan %d qator", importMaxRows))
		return
	}
	if p := principalOf(r); p.restricted() {
		writeRowForbidden(w, fmt.Errorf("import qator cheklovi bor foydalanuvchiga ochilmaydi"))
		return
	}
	known := fieldMap(cat.Attributes)
	var keyField metadata.FieldDef
	if req.Key != "" {
		f, ok := known[req.Key]
		if !ok || f.Type != metadata.TypeString {
			writeError(w, fmt.Errorf("\"key\" %q — ma'lumotnomaning matn maydoni bo'lishi kerak", req.Key))
			return
		}
		keyField = f
	}
	rs := newRefResolver(s, r.Context())
	existing := map[string]bool{}
	if keyField.Name != "" {
		recs, err := s.Store.Find(r.Context(), storage.Query{Table: postgres.CatalogTable(cat.Name)})
		if err != nil {
			writeError(w, err)
			return
		}
		for _, rec := range recs {
			if v, ok := rec.Fields[keyField.Name].(string); ok {
				existing[strings.ToLower(strings.TrimSpace(v))] = true
			}
		}
	}
	var errs []importRowError
	var recs []storage.Record
	skipped := 0
	seenKey := map[string]int{}
	for i, row := range req.Rows {
		n := i + 1
		raw := map[string]any{}
		bad := false
		for name, text := range row {
			f, ok := known[name]
			if !ok {
				errs = append(errs, importRowError{Row: n, Field: name, Error: "noma'lum maydon"})
				bad = true
				continue
			}
			v, err := rs.value(f, text)
			if err != nil {
				errs = append(errs, importRowError{Row: n, Field: name, Error: err.Error()})
				bad = true
				continue
			}
			if v != nil || f.Optional {
				raw[name] = v
			}
		}
		for _, f := range cat.Attributes {
			if _, ok := raw[f.Name]; ok || bad {
				continue
			}
			if cat.Hierarchical && f.Name == metadata.HierarchyIsGroup {
				raw[f.Name] = false
				continue
			}
			if g, _ := raw[metadata.HierarchyIsGroup].(bool); g && f.GroupOptional {
				raw[f.Name] = optionalEmptyAPI(f) // guruhda bo'sh (2026-12-01)
				continue
			}
			if f.Optional {
				raw[f.Name] = optionalEmptyAPI(f)
				continue
			}
			if len(charFieldNames([]metadata.FieldDef{f})) > 0 {
				continue // ПВХ xususiyatlari ixtiyoriy
			}
			errs = append(errs, importRowError{Row: n, Field: f.Name, Error: "qiymat berilmagan"})
			bad = true
		}
		if keyField.Name != "" && !bad {
			k := strings.ToLower(strings.TrimSpace(fmt.Sprint(raw[keyField.Name])))
			if existing[k] {
				skipped++
				continue
			}
			if prev, dup := seenKey[k]; dup {
				errs = append(errs, importRowError{Row: n, Field: keyField.Name, Error: fmt.Sprintf("%d-qator bilan takrorlangan", prev)})
				bad = true
			}
			seenKey[k] = n
		}
		if len(errs) >= importMaxErrs {
			break
		}
		if bad {
			continue
		}
		fields, err := coerceFields(known, raw)
		if err != nil {
			errs = append(errs, importRowError{Row: n, Error: err.Error()})
			continue
		}
		if err := s.catalogBeforeWrite(r, cat, "", true, fields); err != nil { // B67
			errs = append(errs, importRowError{Row: n, Error: hookMessage(err)})
			continue
		}
		id, err := uuid.NewV7()
		if err != nil {
			writeError(w, err)
			return
		}
		recs = append(recs, storage.Record{Table: postgres.CatalogTable(cat.Name), ID: id.String(), Fields: fields})
	}
	if len(errs) > 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": fmt.Sprintf("importda %d ta xato — hech narsa yozilmadi", len(errs)), "code": "invalid_request", "errors": errs})
		return
	}
	if !req.DryRun && len(recs) > 0 {
		if err := s.insertAll(r, recs); err != nil {
			writeError(w, fmt.Errorf("import: yozishda xato (hech narsa yozilmadi): %w", err))
			return
		}
	}
	if !req.DryRun && len(recs) > 0 {
		s.publishChange("catalog", r.PathValue("name"), "", "import", clientOf(r)) // B72
	}
	writeJSON(w, http.StatusOK, map[string]any{"created": len(recs), "skipped": skipped, "dry_run": req.DryRun})
}

func optionalEmptyAPI(f metadata.FieldDef) any {
	if f.Type == metadata.TypeString {
		return ""
	}
	return nil
}

type importRowsRequest struct {
	Section string              `json:"section"`
	Rows    []map[string]string `json:"rows"`
	// Partial (2026-12-06, buferdan qo'yish - 1C jadvalidan Ctrl+V): xato bo'lsa ham hamma qator qaytariladi
	// (xatoli maydon qiymatsiz), xatolar alohida ro'yxatda - UI qatorlarni qo'shadi va topilmaganini belgilaydi.
	Partial bool `json:"partial"`
}

// POST /api/v1/documents/{name}/import-rows — tabel qismi qatorlarini matndan tayyorlaydi (saqlanmaydi):
// UI ularni formaga qo'shadi, foydalanuvchi tekshirib saqlaydi.
func (s *Server) handleDocumentImportRows(w http.ResponseWriter, r *http.Request) {
	doc, err := s.lookupDocument(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	var req importRowsRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	fields, ok := doc.TabularSections[req.Section]
	if !ok {
		writeError(w, fmt.Errorf("Document.%s'da %q tabel qismi yo'q", doc.Name, req.Section))
		return
	}
	if len(req.Rows) > importMaxRows {
		writeError(w, fmt.Errorf("ko'pi bilan %d qator", importMaxRows))
		return
	}
	known := fieldMap(fields)
	rs := newRefResolver(s, r.Context())
	var errs []importRowError
	out := make([]map[string]any, 0, len(req.Rows))
	for i, row := range req.Rows {
		m := map[string]any{}
		for name, text := range row {
			f, ok := known[name]
			if !ok {
				errs = append(errs, importRowError{Row: i + 1, Field: name, Error: "noma'lum ustun"})
				continue
			}
			v, err := rs.value(f, text)
			if err != nil {
				errs = append(errs, importRowError{Row: i + 1, Field: name, Error: err.Error(), Code: importErrCode(err)})
				continue
			}
			if v != nil {
				if n, ok := v.(json.Number); ok {
					v = n.String() // UI uchun matn (butun son ham)
				}
				m[name] = v
			}
		}
		if len(errs) >= importMaxErrs && !req.Partial {
			break
		}
		out = append(out, m)
	}
	if req.Partial {
		if errs == nil {
			errs = []importRowError{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"rows": out, "errors": errs})
		return
	}
	if len(errs) > 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": fmt.Sprintf("%d ta xato", len(errs)), "code": "invalid_request", "errors": errs})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rows": out})
}

// refResolver — matndan maydon qiymatiga; havolalar uchun ma'lumotnoma indeksi (so'rov davomida kesh).
type refResolver struct {
	s       *Server
	ctx     context.Context
	catalog map[string]map[string][]string // katalog -> kichik harfli matn -> id'lar
	charts  map[string]map[string]string   // reja -> kod -> id
}

func newRefResolver(s *Server, ctx context.Context) *refResolver {
	return &refResolver{s: s, ctx: ctx, catalog: map[string]map[string][]string{}, charts: map[string]map[string]string{}}
}

// value — matnni FieldDef'ga mos JSON-ko'rinishdagi qiymatga aylantiradi (coerceFields kutgan shakl:
// decimal — matn, int — json.Number, sana — RFC3339, havola — id). Bo'sh matn — nil.
func (rs *refResolver) value(f metadata.FieldDef, text string) (any, error) {
	t := strings.TrimSpace(text)
	if t == "" {
		return nil, nil
	}
	switch f.Type {
	case metadata.TypeString, metadata.TypeUUID:
		return t, nil
	case metadata.TypeDecimal:
		d := normalizeNumber(t)
		if !importDecimalRe.MatchString(d) {
			return nil, fmt.Errorf("son emas: %q", t)
		}
		return d, nil // matn — aniq (float'ga aylantirilmaydi)
	case metadata.TypeInt64:
		d := normalizeNumber(t)
		if _, err := strconv.ParseInt(d, 10, 64); err != nil {
			return nil, fmt.Errorf("butun son emas: %q", t)
		}
		return json.Number(d), nil
	case metadata.TypeBool:
		switch strings.ToLower(t) {
		case "1", "true", "ha", "да", "yes", "x", "+":
			return true, nil
		case "0", "false", "yo'q", "yoq", "нет", "no", "-":
			return false, nil
		}
		return nil, fmt.Errorf("ha/yo'q emas: %q", t)
	case metadata.TypeTimestamp:
		for _, layout := range []string{"2006-01-02T15:04:05Z07:00", "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02", "02.01.2006 15:04:05", "02.01.2006 15:04", "02.01.2006"} {
			if tm, err := time.Parse(layout, t); err == nil {
				return time.Date(tm.Year(), tm.Month(), tm.Day(), tm.Hour(), tm.Minute(), tm.Second(), 0, time.UTC).Format(time.RFC3339), nil
			}
		}
		return nil, fmt.Errorf("sana emas: %q (YYYY-MM-DD yoki DD.MM.YYYY)", t)
	case metadata.TypeEnum:
		for _, v := range f.Values {
			if strings.EqualFold(v, t) {
				return v, nil
			}
			for _, syn := range f.ValueSynonyms[v] {
				if strings.EqualFold(syn, t) {
					return v, nil
				}
			}
		}
		return nil, fmt.Errorf("ruxsat etilmagan qiymat: %q", t)
	case metadata.TypeRef:
		if _, err := uuid.Parse(t); err == nil {
			return strings.ToLower(t), nil
		}
		if cat, ok := f.RefCatalog(); ok {
			return rs.catalogID(cat, t)
		}
		if ch, ok := f.RefChartOfAccounts(); ok {
			return rs.accountID(ch.Name, t)
		}
		return nil, fmt.Errorf("bu havola turi importda faqat id bilan beriladi")
	}
	return t, nil
}

var importDecimalRe = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)

func normalizeNumber(t string) string {
	d := strings.NewReplacer(" ", "", " ", "", " ", "", "'", "").Replace(t)
	if strings.Contains(d, ",") && !strings.Contains(d, ".") {
		d = strings.Replace(d, ",", ".", 1)
	} else {
		d = strings.ReplaceAll(d, ",", "") // "1,234.50" — vergul minglik ajratgich
	}
	return d
}

func (rs *refResolver) catalogID(cat *metadata.CatalogDef, text string) (any, error) {
	idx, ok := rs.catalog[cat.Name]
	if !ok {
		recs, err := rs.s.Store.Find(rs.ctx, storage.Query{Table: postgres.CatalogTable(cat.Name), Where: []storage.Condition{{Column: "deleted", Op: storage.OpEq, Value: false}}})
		if err != nil {
			return nil, err
		}
		idx = map[string][]string{}
		for _, rec := range recs {
			seen := map[string]bool{}
			for _, f := range cat.Attributes {
				if f.Type != metadata.TypeString {
					continue
				}
				if v, ok := rec.Fields[f.Name].(string); ok && v != "" {
					k := strings.ToLower(strings.TrimSpace(v))
					if !seen[k] {
						idx[k] = append(idx[k], rec.ID)
						seen[k] = true
					}
				}
			}
		}
		rs.catalog[cat.Name] = idx
	}
	ids := idx[strings.ToLower(text)]
	switch len(ids) {
	case 0:
		return nil, fmt.Errorf("%w: %s'da %q topilmadi", errImportNotFound, cat.Name, text)
	case 1:
		return ids[0], nil
	}
	return nil, fmt.Errorf("%w: %s'da %q bir nechta elementga mos (noaniq)", errImportAmbiguous, cat.Name, text)
}

func (rs *refResolver) accountID(chart, code string) (any, error) {
	idx, ok := rs.charts[chart]
	if !ok {
		recs, err := rs.s.Store.Find(rs.ctx, storage.Query{Table: postgres.ChartTable(chart)})
		if err != nil {
			return nil, err
		}
		idx = map[string]string{}
		for _, rec := range recs {
			if c, ok := rec.Fields["code"].(string); ok {
				idx[strings.ToLower(c)] = rec.ID
			}
		}
		rs.charts[chart] = idx
	}
	if id, ok := idx[strings.ToLower(code)]; ok {
		return id, nil
	}
	return nil, fmt.Errorf("%w: %s hisoblar rejasida %q kodi topilmadi", errImportNotFound, chart, code)
}

// POST /api/v1/info-registers/{name}/import {rows: [{maydon: matn}], dry_run?} — masalan narxlar ro'yxati.
// Periodik registr: barcha qatorlar BITTA tranzaksiyada qo'shiladi (hammasi yoki hech narsa; taqiqlash
// sanasi tekshiriladi). Noperiodik: avval hammasi tekshiriladi, so'ng har qator UPSERT qilinadi.
func (s *Server) handleInfoRegisterImport(w http.ResponseWriter, r *http.Request) {
	ir, err := s.lookupInfoRegister(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	if ir.Recorder {
		writeError(w, fmt.Errorf("%w: InformationRegister.%s hujjat orqali yoziladi", errRecorderOnly, ir.Name))
		return
	}
	if principalOf(r).restricted() {
		writeRowForbidden(w, fmt.Errorf("import qator cheklovi bor foydalanuvchiga ochilmaydi"))
		return
	}
	var req importRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if len(req.Rows) > importMaxRows {
		writeError(w, fmt.Errorf("ko'pi bilan %d qator", importMaxRows))
		return
	}
	known := infoKnownFields(ir)
	rs := newRefResolver(s, r.Context())
	table := postgres.InfoRegisterTable(ir.Name)
	var errs []importRowError
	var recs []storage.Record
	for i, row := range req.Rows {
		n := i + 1
		raw := map[string]any{}
		bad := false
		for name, text := range row {
			f, ok := known[name]
			if !ok {
				errs = append(errs, importRowError{Row: n, Field: name, Error: "noma'lum maydon"})
				bad = true
				continue
			}
			v, err := rs.value(f, text)
			if err != nil {
				errs = append(errs, importRowError{Row: n, Field: name, Error: err.Error()})
				bad = true
				continue
			}
			if v != nil {
				raw[name] = v
			}
		}
		for name, f := range known {
			if _, ok := raw[name]; !ok && !bad {
				if f.Optional {
					raw[name] = optionalEmptyAPI(f)
					continue
				}
				errs = append(errs, importRowError{Row: n, Field: name, Error: "qiymat berilmagan"})
				bad = true
			}
		}
		if len(errs) >= importMaxErrs {
			break
		}
		if bad {
			continue
		}
		fields, err := coerceFields(known, raw)
		if err != nil {
			errs = append(errs, importRowError{Row: n, Error: err.Error()})
			continue
		}
		if p, ok := fields["period"].(time.Time); ok && ir.Periodic {
			if lerr := storage.CheckPeriodLock(r.Context(), s.Store, p); lerr != nil {
				errs = append(errs, importRowError{Row: n, Field: "period", Error: lerr.Error()})
				continue
			}
		}
		recs = append(recs, storage.Record{Table: table, Fields: fields})
	}
	if len(errs) > 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": fmt.Sprintf("importda %d ta xato — hech narsa yozilmadi", len(errs)), "code": "invalid_request", "errors": errs})
		return
	}
	if !req.DryRun && len(recs) > 0 {
		if ir.Periodic {
			if err := s.insertAll(r, recs); err != nil {
				writeError(w, fmt.Errorf("import: yozishda xato (hech narsa yozilmadi): %w", err))
				return
			}
		} else {
			for i, rec := range recs {
				if err := s.Store.Upsert(r.Context(), rec, infoDimNames(ir)); err != nil {
					writeError(w, fmt.Errorf("import: %d-qatorda xato (oldingi %d tasi yozildi): %w", i+1, i, err))
					return
				}
			}
		}
	}
	if !req.DryRun && len(recs) > 0 {
		s.publishChange("info", r.PathValue("name"), "", "import", clientOf(r)) // B72
	}
	writeJSON(w, http.StatusOK, map[string]any{"created": len(recs), "skipped": 0, "dry_run": req.DryRun})
}
