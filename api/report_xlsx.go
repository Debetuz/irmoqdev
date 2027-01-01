package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/internal/xlsx"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/query"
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

type xlsxColumn struct {
	Name     string            `json:"name"`
	Type     string            `json:"type"`
	Scale    int               `json:"scale"`
	RefKind  string            `json:"ref_kind"`
	RefName  string            `json:"ref_name"`
	Synonyms map[string]string `json:"synonyms"`
}

type xlsxReport struct {
	Name     string            `json:"name"`
	Title    string            `json:"title"`
	Synonyms map[string]string `json:"synonyms"`
	Columns  []xlsxColumn      `json:"columns"`
	Rows     []struct {
		Cells map[string]any `json:"cells"`
	} `json:"rows"`
	Totals      map[string]any `json:"totals"`
	QueryTotals *xlsxTotals    `json:"query_totals"`
}

type xlsxTreeColumn struct {
	Name string `json:"name"`
}

// xlsxTotals - sörovdagi TOTALS daraxti (placedTotals ning JSON körinişi).
type xlsxTotals struct {
	Columns []xlsxTreeColumn  `json:"columns"`
	Groups  []xlsxColumn      `json:"totals_groups"` // guruh ustunlari, natijada yaşirilgani ham
	Fields  []xlsxColumn      `json:"totals_fields"` // har jamlanmaning ustuni (placeTotals)
	Source  []int             `json:"totals_source"` // u hisoblangan ustun (Columns dagi örni), COUNT(*) - -1
	Root    *query.TotalsNode `json:"root"`
}

// show - jamlanma turgan natija ustuni cols da yöq (foydalanuvçi yaşirgan), u hisoblangan boşqa ustun esa bor bölsa, jamlanma
// öşanga ötadi; u ham band bölsa öz ustuni oçiladi. Qaytadi - körinadigan ustunlar. Ekran va CSV - app.js, totalsRows.
func (t *xlsxTotals) show(cols []xlsxColumn) []xlsxColumn {
	named := func(list []xlsxColumn, name string) bool {
		return slices.ContainsFunc(list, func(c xlsxColumn) bool { return c.Name == name })
	}
	result := func(name string) bool {
		return slices.ContainsFunc(t.Columns, func(c xlsxTreeColumn) bool { return c.Name == name })
	}
	for i := range t.Fields {
		f := &t.Fields[i]
		if named(cols, f.Name) || !result(f.Name) || t.Source[i] < 0 {
			continue
		}
		src := t.Columns[t.Source[i]].Name
		if !named(cols, src) {
			continue
		}
		if !named(t.Fields, src) && !named(t.Groups, src) {
			f.Name = src
			continue
		}
		own := f.Name
		for result(own) || named(t.Fields, own) {
			own += "_total"
		}
		f.Name = own
		cols = append(cols, *f)
	}
	return cols
}

// own - jamlanmalarning natijada yöq, öz ustunlari.
func (t *xlsxTotals) own() (out []xlsxColumn) {
	for _, f := range t.Fields {
		if !slices.ContainsFunc(t.Columns, func(c xlsxTreeColumn) bool { return c.Name == f.Name }) {
			out = append(out, f)
		}
	}
	return out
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
	tree := rep.QueryTotals
	if tree != nil && tree.Root == nil {
		tree = nil
	}
	if tree != nil {
		rep.Columns = append(rep.Columns, tree.own()...)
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
	// Guruh nomi va "Jami" sözi turadigan ustun: jamlanmasi yöq birinçisi. Hammasida jamlanma bölsa oldiga nom ustuni qöşiladi.
	total, nameAt := map[string]xlsxColumn{}, 0
	if tree != nil {
		rep.Columns = tree.show(rep.Columns)
		for _, f := range tree.Fields {
			total[f.Name] = f
		}
		nameAt = slices.IndexFunc(rep.Columns, func(c xlsxColumn) bool { _, ok := total[c.Name]; return !ok })
		if nameAt < 0 {
			var titles []string
			for _, g := range tree.Groups {
				titles = append(titles, pickSyn(g.Synonyms, lang, g.Name))
			}
			nameAt = 0
			rep.Columns = append([]xlsxColumn{{Synonyms: map[string]string{lang: strings.Join(titles, " / ")}}}, rep.Columns...)
		}
	}
	labels := map[string]map[string]string{}
	header := make([]string, len(rep.Columns))
	for i, c := range rep.Columns {
		header[i] = pickSyn(c.Synonyms, lang, c.Name)
	}
	cell := func(c xlsxColumn, v any, bold bool) xlsx.Cell {
		if v == nil {
			return xlsx.Cell{Bold: bold}
		}
		switch c.Type {
		case "decimal":
			return xlsx.Cell{Text: fmt.Sprint(v), Num: true, Scale: c.Scale, Bold: bold}
		case "int":
			return xlsx.Cell{Text: fmt.Sprint(v), Num: true, Bold: bold}
		case "ref":
			key := c.RefKind + "/" + c.RefName
			if labels[key] == nil {
				labels[key] = s.refLabelMap(r.Context(), c.RefKind, c.RefName)
			}
			if l, ok := labels[key][fmt.Sprint(v)]; ok {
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
		_, num := v.(json.Number) // matn yoki havola ustunidagi COUNT
		return xlsx.Cell{Text: fmt.Sprint(v), Num: num, Bold: bold}
	}
	rows := make([][]xlsx.Cell, 0, len(rep.Rows)+1)
	add := func(cells map[string]any, bold bool) []xlsx.Cell {
		line := make([]xlsx.Cell, len(rep.Columns))
		for i, c := range rep.Columns {
			if t, ok := total[c.Name]; ok && bold {
				c = t
			}
			line[i] = cell(c, cells[c.Name], bold)
		}
		rows = append(rows, line)
		return line
	}
	totals := rep.Totals
	if tree != nil {
		totals = walkQueryTotals(tree, func(level string, key any, cells map[string]any) {
			if level == "" {
				add(cells, false)
				return
			}
			line, at := add(cells, true), nameAt
			is := func(c xlsxColumn) bool { return c.Name == level }
			if i := slices.IndexFunc(rep.Columns, is); i >= 0 {
				at = i
			}
			if i := slices.IndexFunc(tree.Groups, is); i >= 0 && at < len(line) {
				line[at] = cell(tree.Groups[i], key, true)
			}
		})
	} else {
		for _, row := range rep.Rows {
			add(row.Cells, false)
		}
	}
	if len(totals) > 0 && len(rep.Columns) > 0 {
		if line := add(totals, true); line[nameAt].Text == "" {
			line[nameAt] = xlsx.Cell{Text: xlsxTotalWord[lang], Bold: true}
		}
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

// walkQueryTotals - TOTALS daraxtining qatorlari ekrandagi tartibda (app.js, totalsRows): guruh qatori (level - ustun nomi, key -
// guruh qiymati, cells - jami), ostida ajratilgan guruhlar va batafsil qatorlar (level = ""). Natija - umumiy jami (OVERALL).
func walkQueryTotals(tree *xlsxTotals, emit func(level string, key any, cells map[string]any)) map[string]any {
	totalAt := func(n *query.TotalsNode) map[string]any {
		m := map[string]any{}
		for i, f := range tree.Fields {
			if i < len(n.Totals) {
				m[f.Name] = n.Totals[i]
			}
		}
		return m
	}
	var walk func(n *query.TotalsNode)
	walk = func(n *query.TotalsNode) {
		next := 0 // hali çiqarilmagan birinçi guruh
		groupsBefore := func(row int) {
			for ; next < len(n.Children) && n.Children[next].First < row; next++ {
				c := n.Children[next]
				emit(c.Level, c.Key, totalAt(c))
				walk(c)
			}
		}
		for i, r := range n.Rows {
			if i < len(n.RowIdx) {
				groupsBefore(n.RowIdx[i])
			}
			cells := map[string]any{}
			for j, c := range tree.Columns {
				if j < len(r) {
					cells[c.Name] = r[j]
				}
			}
			emit("", nil, cells)
		}
		groupsBefore(math.MaxInt)
	}
	walk(tree.Root)
	if tree.Root.Level != "OVERALL" {
		return nil
	}
	return totalAt(tree.Root)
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
