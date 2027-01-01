package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/internal/xlsx"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Hisobotni Excel'ga eksport (2026-12-01, B3; OneBase report-composition-v2):
//
//	GET /api/v1/reports/{name}?format=xlsx[&lang=ru][&<parametrlar>]
//
// Oddiy hisobot natijasi (JSON) olinadi va .xlsx'ga aylantiriladi: sarlavhalar tanlangan tilda,
// havolalar nom bilan, decimal — Excel soni (matndan, aniqligi o'zgarmaydi), "Jami" qatori.
// Ruxsatlar va RLS oddiy hisobot bilan bir xil (o'sha handler ishlaydi).

type xlsxReport struct {
	Name     string            `json:"name"`
	Title    string            `json:"title"`
	Synonyms map[string]string `json:"synonyms"`
	Columns  []struct {
		Name     string            `json:"name"`
		Type     string            `json:"type"`
		Scale    int               `json:"scale"`
		RefKind  string            `json:"ref_kind"`
		RefName  string            `json:"ref_name"`
		Synonyms map[string]string `json:"synonyms"`
	} `json:"columns"`
	Rows []struct {
		Cells map[string]any `json:"cells"`
	} `json:"rows"`
	Totals map[string]any `json:"totals"`
}

var xlsxTotalWord = map[string]string{"ru": "Итого", "en": "Total", "uz-Latn": "Jami", "uz-Cyrl": "Жами"}

func pickSyn(syn map[string]string, lang, fallback string) string {
	if v := syn[lang]; v != "" {
		return v
	}
	if v := syn["en"]; v != "" {
		return v
	}
	return fallback
}

func (s *Server) serveReportXLSX(w http.ResponseWriter, r *http.Request) {
	lang := r.URL.Query().Get("lang")
	if lang == "" {
		lang = s.DefaultLang
	}
	if lang == "" {
		lang = "ru"
	}
	q := r.URL.Query()
	cols := q.Get("columns") // foydalanuvchi sozlamasi: ko'rinadigan ustunlar tartibi bilan (B4)
	q.Del("format")
	q.Del("lang")
	q.Del("columns")
	r2 := r.Clone(r.Context())
	r2.URL.RawQuery = q.Encode()
	rec := httptest.NewRecorder()
	s.handleReportRun(&msgWriter{ResponseWriter: rec, viewer: viewerOf(w)}, r2)
	if rec.Code != http.StatusOK {
		for k, v := range rec.Header() {
			w.Header()[k] = v
		}
		w.WriteHeader(rec.Code)
		_, _ = w.Write(rec.Body.Bytes())
		return
	}
	var rep xlsxReport
	dec := json.NewDecoder(rec.Body)
	dec.UseNumber() // float64 da 1234567 faylga "1.234567e+06" bölib tuşardi
	if err := dec.Decode(&rep); err != nil {
		writeError(w, fmt.Errorf("hisobot natijasini o'qib bo'lmadi: %w", err))
		return
	}
	if cols != "" {
		byName := map[string]int{}
		for i, c := range rep.Columns {
			byName[c.Name] = i
		}
		picked := rep.Columns[:0:0]
		for _, n := range strings.Split(cols, ",") {
			if i, ok := byName[n]; ok {
				picked = append(picked, rep.Columns[i])
			}
		}
		if len(picked) > 0 {
			rep.Columns = picked
		}
	}
	labels := map[string]map[string]string{}
	header := make([]string, len(rep.Columns))
	for i, c := range rep.Columns {
		header[i] = pickSyn(c.Synonyms, lang, c.Name)
		if c.RefKind != "" && labels[c.RefKind+"/"+c.RefName] == nil {
			labels[c.RefKind+"/"+c.RefName] = s.refLabelMap(r.Context(), c.RefKind, c.RefName)
		}
	}
	cell := func(i int, v any, bold bool) xlsx.Cell {
		c := rep.Columns[i]
		if v == nil {
			return xlsx.Cell{Bold: bold}
		}
		switch c.Type {
		case "decimal":
			return xlsx.Cell{Text: fmt.Sprint(v), Num: true, Scale: c.Scale, Bold: bold}
		case "int":
			return xlsx.Cell{Text: fmt.Sprint(v), Num: true, Bold: bold}
		case "ref":
			if l, ok := labels[c.RefKind+"/"+c.RefName][fmt.Sprint(v)]; ok {
				return xlsx.Cell{Text: closedRefText(l, fmt.Sprint(v)), Bold: bold}
			}
		case "timestamp":
			if t, err := time.Parse(time.RFC3339Nano, fmt.Sprint(v)); err == nil {
				f := "2006-01-02 15:04"
				if t.Hour() == 0 && t.Minute() == 0 {
					f = "2006-01-02"
				}
				return xlsx.Cell{Text: t.UTC().Format(f), Bold: bold}
			}
		}
		return xlsx.Cell{Text: fmt.Sprint(v), Bold: bold}
	}
	rows := make([][]xlsx.Cell, 0, len(rep.Rows)+1)
	for _, row := range rep.Rows {
		line := make([]xlsx.Cell, len(rep.Columns))
		for i, c := range rep.Columns {
			line[i] = cell(i, row.Cells[c.Name], false)
		}
		rows = append(rows, line)
	}
	if len(rep.Totals) > 0 && len(rep.Columns) > 0 {
		line := make([]xlsx.Cell, len(rep.Columns))
		for i, c := range rep.Columns {
			if v, ok := rep.Totals[c.Name]; ok {
				line[i] = cell(i, v, true)
			}
		}
		if line[0].Text == "" {
			line[0] = xlsx.Cell{Text: xlsxTotalWord[lang], Bold: true}
		}
		rows = append(rows, line)
	}
	title := pickSyn(rep.Synonyms, lang, rep.Title)
	if title == "" {
		title = rep.Name
	}
	var buf bytes.Buffer
	if err := xlsx.Write(&buf, title, header, rows); err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.xlsx"; filename*=UTF-8''%s.xlsx`, rep.Name, url.PathEscape(title)))
	_, _ = w.Write(buf.Bytes())
}

// refLabelMap — havola qiymatlarining nomlari (çop va xlsx eksport uchun): ma'lumotnoma — nom maydoni,
// hujjat — raqam, hisob — "kod nom". Xatoda bo'sh map (qiymat id bo'lib chiqadi).
//
// Nomlar ctx'dagi foydalanuvçining huquqi bilan olinadi (Codex topilmasi, 2026-12-27): obyektni öqiy olmasa, qator uning
// doirasidan taşqarida (row_access) yoki nom maydoni yaşirin bölsa qiymat "" - çop şaklida böş, Excel jadvalida
// closedRefText. Foydalanuvçisiz işda (principal yöq) hammasi oçiq. ids berilsa - faqat şu qatorlar öqiladi.
func (s *Server) refLabelMap(ctx context.Context, kind, name string, ids ...string) map[string]string {
	out := map[string]string{}
	var where []storage.Condition
	if len(ids) > 0 {
		where = []storage.Condition{{Column: "id", Op: storage.OpIn, Value: ids}}
	}
	reg := s.reg()
	p := principalFrom(ctx)
	switch kind {
	case "catalog":
		cat, ok := reg.Catalogs[name]
		if !ok {
			return out
		}
		// UI'dagi labelField bilan bir xil: title/name/description, bo'lmasa birinchi matn maydoni.
		lf, first := "", ""
		hidden := p.hiddenSet(metadata.PermCatalogs, cat.Name)
		for _, f := range cat.Attributes {
			if f.Type != metadata.TypeString || hidden[f.Name] {
				continue
			}
			if first == "" {
				first = f.Name
			}
			if lf == "" && (f.Name == "title" || f.Name == "name" || f.Name == "description") {
				lf = f.Name
			}
		}
		if lf == "" {
			lf = first
		}
		recs, err := s.Store.Find(ctx, storage.Query{Table: postgres.CatalogTable(name), Where: where})
		if err != nil {
			return out
		}
		open := p.can(metadata.PermCatalogs, cat.Name, metadata.ActionRead) && (lf != "" || len(hidden) == 0)
		sc := p.scope(metadata.PermCatalogs, cat.Name, metadata.ActionRead)
		for _, rec := range recs {
			if !open || !sc.matches(rec.Fields) {
				out[rec.ID] = ""
			} else if v, ok := rec.Fields[lf].(string); ok && v != "" {
				out[rec.ID] = v
			}
		}
	case "document":
		recs, err := s.Store.Find(ctx, storage.Query{Table: postgres.DocumentTable(name), Where: where})
		if err != nil {
			return out
		}
		open := p.can(metadata.PermDocuments, name, metadata.ActionRead)
		open = open && !p.hiddenSet(metadata.PermDocuments, name)["number"]
		sc := p.scope(metadata.PermDocuments, name, metadata.ActionRead)
		for _, rec := range recs {
			if !open || !sc.matches(rec.Fields) {
				out[rec.ID] = ""
			} else if v, ok := rec.Fields["number"].(string); ok && v != "" {
				out[rec.ID] = v
			}
		}
	case "chart":
		recs, err := s.Store.Find(ctx, storage.Query{Table: postgres.ChartTable(name), Where: where})
		if err != nil {
			return out
		}
		open := p.can(metadata.PermCharts, name, metadata.ActionRead)
		for _, rec := range recs {
			if !open {
				out[strings.ToLower(rec.ID)] = ""
				continue
			}
			out[strings.ToLower(rec.ID)] = strings.TrimSpace(fmt.Sprint(rec.Fields["code"]) + " " + fmt.Sprint(rec.Fields["title"]))
		}
	}
	return out
}

// closedRefText - Excel jadvalidagi havola: nomi foydalanuvçiga yopiq bölsa ekrandagi kabi "…" va id'ning oxiri (qatorlar
// bir-biridan ajralib tursin).
func closedRefText(label, id string) string {
	if label != "" {
		return label
	}
	return "…" + id[max(0, len(id)-8):]
}
