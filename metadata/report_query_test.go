package metadata

import (
	"fmt"
	"strings"
	"testing"
)

// `query:` manbali hisobot (2026-09-23) — metadata darajasidagi qism: taqiqlangan
// kalitlar, hook o'rnatilmagan holat va hook bergan ustunlar ustidagi taqdimot
// tekshiruvi. So'rov matnining O'ZI bu yerda tahlil qilinmaydi (metadata `query`
// paketini import qila olmaydi — qarang query/report_test.go).

// withReportQueryHook — testga soxta hook o'rnatadi (fields nomlari va turlari),
// test tugagach eski qiymatni tiklaydi.
func withReportQueryHook(t *testing.T, fn func(string, *SchemaRegistry) (*ReportQuerySchema, error)) {
	t.Helper()
	old := ReportQueryFields
	ReportQueryFields = fn
	t.Cleanup(func() { ReportQueryFields = old })
}

func TestLoadFS_ReportQuery_Forbidden(t *testing.T) {
	withReportQueryHook(t, func(string, *SchemaRegistry) (*ReportQuerySchema, error) {
		return &ReportQuerySchema{Fields: []FieldDef{{Name: "item", Type: TypeString}, {Name: "qty", Type: TypeDecimal, Precision: 18, Scale: 3}}}, nil
	})
	for _, c := range []struct{ extra, want string }{
		{"source: Register.Stock", "query va source bir vaqtda berilmaydi"},
		{"columns: [item]", "query manbasida columns ishlatilmaydi"},
		{"group_by: [item]", "query manbasida group_by ishlatilmaydi"},
		{"totals: [qty]", "query manbasida totals ishlatilmaydi"},
		{"sort:\n  - field: qty", "query manbasida sort ishlatilmaydi"},
		{"period: month", "query manbasida period ishlatilmaydi"},
		{"balances: true", "query manbasida balances ishlatilmaydi"},
		{"fill_gaps: true", "query manbasida fill_gaps ishlatilmaydi"},
	} {
		_, err := reportSchema(t, "kind: report\nname: R\nquery: SELECT s.item AS item FROM Register.Stock AS s\n"+c.extra+"\n")
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: xato %v, %q kutilgandi", c.extra, err, c.want)
		}
	}
}

func TestLoadFS_ReportQuery_NoEngine(t *testing.T) {
	withReportQueryHook(t, nil)
	_, err := reportSchema(t, "kind: report\nname: R\nquery: SELECT s.item AS item FROM Register.Stock AS s\n")
	if err == nil || !strings.Contains(err.Error(), "so'rov tili ulanmagan") {
		t.Fatalf("hook o'rnatilmaganda aniq xato kutilgandi: %v", err)
	}
}

func TestLoadFS_ReportQuery_FieldsAndPresentation(t *testing.T) {
	fields := []FieldDef{{Name: "item", Type: TypeString}, {Name: "qty", Type: TypeDecimal, Precision: 18, Scale: 3}}
	params := []FieldDef{{Name: "From", Type: TypeTimestamp}}
	var gotSrc string
	withReportQueryHook(t, func(src string, _ *SchemaRegistry) (*ReportQuerySchema, error) {
		gotSrc = src
		return &ReportQuerySchema{Fields: fields, Params: params}, nil
	})

	reg, err := reportSchema(t, `kind: report
name: R
query: |
  SELECT s.item AS item, SUM(s.quantity) AS qty FROM Register.Stock AS s
  WHERE s.period >= &From GROUP BY s.item
format:
  - field: qty
    op: lt
    value: "0"
    style: danger
chart:
  type: bar
  label: item
  value: qty
`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(gotSrc, "SELECT s.item AS item") {
		t.Errorf("hook so'rov matnini olishi kerak: %q", gotSrc)
	}
	r := reg.Reports["R"]
	if got := r.EffectiveColumns(); len(got) != 2 || got[0] != "item" || got[1] != "qty" {
		t.Errorf("ustunlar so'rov natijasidan olinishi kerak: %v", got)
	}
	if f, ok := r.Field("qty"); !ok || f.Type != TypeDecimal || f.Scale != 3 {
		t.Errorf("maydon turi: %v %v", f, ok)
	}
	if ps := r.QueryParams(); len(ps) != 1 || ps[0].Name != "From" {
		t.Errorf("parametrlar: %v", ps)
	}
	if r.Grouped() {
		t.Errorf("query hisoboti metadata darajasida guruhlangan emas (guruhlash so'rovda)")
	}

	// Taqdimot so'rov ustunlariga qarab tekshiriladi.
	for _, c := range []struct{ tail, want string }{
		{"format:\n  - field: nomalum\n    op: eq\n    value: \"1\"\n    style: ok\n", "format maydoni \"nomalum\" manbada yo'q"},
		{"format:\n  - field: item\n    op: lt\n    value: \"1\"\n    style: ok\n", "son emas — faqat eq/ne"},
		{"chart:\n  type: bar\n  label: item\n  value: nomalum\n", "chart.value \"nomalum\" hisobot ustunlarida yo'q"},
		{"chart:\n  type: bar\n  label: qty\n  value: item\n", "chart.value \"item\" son bo'lishi kerak"},
	} {
		_, err := reportSchema(t, "kind: report\nname: R\nquery: SELECT 1 AS x FROM Register.Stock AS s\n"+c.tail)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: xato %v, %q kutilgandi", c.tail, err, c.want)
		}
	}

	// So'rov ustun qaytarmasa — xato.
	withReportQueryHook(t, func(string, *SchemaRegistry) (*ReportQuerySchema, error) { return &ReportQuerySchema{}, nil })
	if _, err := reportSchema(t, "kind: report\nname: R\nquery: SELECT s.item AS item FROM Register.Stock AS s\n"); err == nil ||
		!strings.Contains(err.Error(), "birorta ustun qaytarmaydi") {
		t.Errorf("bo'sh ustunlar: %v", err)
	}
}

func TestLoadFS_Report_ColumnSynonyms(t *testing.T) {
	withReportQueryHook(t, func(string, *SchemaRegistry) (*ReportQuerySchema, error) {
		return &ReportQuerySchema{Fields: []FieldDef{{Name: "t", Type: TypeString}, {Name: "s", Type: TypeDecimal, Precision: 18, Scale: 2}}}, nil
	})
	reg, err := reportSchema(t, `kind: report
name: R
query: SELECT i.title AS t, i.price AS s FROM Catalog.Items AS i
column_synonyms:
  t: {ru: "Название", en: "Title"}
  s: {ru: "Сумма"}
`)
	if err != nil {
		t.Fatal(err)
	}
	f, _ := reg.Reports["R"].Field("t")
	if f.Synonyms.Get("ru") != "Название" || f.Synonyms.Get("uz-Latn") != "Title" { // uz-Latn yo'q -> en
		t.Errorf("sarlavha: %v", f.Synonyms)
	}
	// Noma'lum ustun va noto'g'ri til belgisi — yuklashda rad etiladi.
	for _, c := range []struct{ tail, want string }{
		{"column_synonyms:\n  nomalum: {ru: \"X\"}\n", "bunday ustun yo'q"},
		{"column_synonyms:\n  t: {xyzq: \"X\"}\n", "til"},
	} {
		if _, err := reportSchema(t, "kind: report\nname: R\nquery: SELECT i.title AS t FROM Catalog.Items AS i\n"+c.tail); err == nil ||
			!strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: xato %v, %q kutilgandi", c.tail, err, c.want)
		}
	}
}

func TestLoadFS_Report_ParamSynonyms(t *testing.T) {
	withReportQueryHook(t, func(string, *SchemaRegistry) (*ReportQuerySchema, error) {
		return &ReportQuerySchema{Fields: []FieldDef{{Name: "t", Type: TypeString}},
			Params: []FieldDef{{Name: "Item", Type: TypeString}, {Name: "From", Type: TypeTimestamp}}}, nil
	})
	reg, err := reportSchema(t, `kind: report
name: R
query: SELECT i.title AS t FROM Catalog.Items AS i WHERE i.title = &Item
param_synonyms:
  Item: {ru: "Товар", en: "Item"}
`)
	if err != nil {
		t.Fatal(err)
	}
	ps := reg.Reports["R"].QueryParams()
	if ps[0].Synonyms.Get("ru") != "Товар" || len(ps[1].Synonyms) != 0 {
		t.Errorf("parametr nomlari: %v / %v", ps[0].Synonyms, ps[1].Synonyms)
	}
	// Noma'lum parametr va manbali hisobotda param_synonyms - yuklashda rad etiladi.
	if _, err := reportSchema(t, "kind: report\nname: R\nquery: SELECT i.title AS t FROM Catalog.Items AS i\nparam_synonyms:\n  Nomalum: {ru: \"X\"}\n"); err == nil ||
		!strings.Contains(err.Error(), "bunday &parametr yo'q") {
		t.Errorf("noma'lum parametr: %v", err)
	}
}

// ParseReportSpec (O120): saqlanmagan hisobot sxemaga qöşilmasdan tekşiriladi. Yöqolgan ustunga qöyilgan qoida - xato, lekin
// ustunlar bilan birga qaytadi; sörov xatosida ustunlar yöq.
func TestParseReportSpec(t *testing.T) {
	withReportQueryHook(t, func(src string, _ *SchemaRegistry) (*ReportQuerySchema, error) {
		if strings.Contains(src, "XATO") {
			return nil, fmt.Errorf("so'rov 2:7: kutilmagan belgi")
		}
		return &ReportQuerySchema{Fields: []FieldDef{{Name: "item", Type: TypeString}, {Name: "qty", Type: TypeInt64}}, Params: []FieldDef{{Name: "From", Type: TypeTimestamp}}}, nil
	})
	reg, err := reportSchema(t, "kind: report\nname: R\nquery: SELECT 1\n")
	if err != nil {
		t.Fatal(err)
	}
	was := reg.Reports["R"]
	parse := func(tail string) (*ReportDef, error) {
		return ParseReportSpec(reg, []byte("kind: report\nname: R\n"+tail))
	}

	r, err := parse("query: SELECT 2\ntitle: Yangi\nformat:\n  - {field: qty, op: lt, value: \"0\", style: danger}\ndrill: {column: item, open: Report.R, filter: {From: item}}\n")
	if err != nil || r == nil || r.Title != "Yangi" || len(r.QueryParams()) != 1 {
		t.Fatalf("töğri hisobot: %+v %v", r, err)
	}
	r, err = parse("query: SELECT 2\nformat:\n  - {field: eski, op: lt, value: \"0\", style: danger}\n")
	if err == nil || !strings.Contains(err.Error(), `"eski"`) || r == nil || len(r.EffectiveColumns()) != 2 {
		t.Errorf("yöqolgan ustun: %+v %v", r, err)
	}
	if r, err = parse("query: XATO\n"); r != nil || err == nil || !strings.Contains(err.Error(), "2:7") {
		t.Errorf("xato sörov: %+v %v", r, err)
	}
	if r, err = parse("source: Register.Stock\ngroup_by: [item]\ntotals: [quantity]\n"); err != nil || !r.Grouped() {
		t.Errorf("registr manbasi: %+v %v", r, err)
	}
	if r, err = parse("source: Register.Yoq\n"); r != nil || err == nil {
		t.Errorf("yöq manba: %+v %v", r, err)
	}
	if r, err = parse("nomalum: 1\n"); r != nil || err == nil {
		t.Errorf("nomaʼlum kalit: %+v %v", r, err)
	}
	if len(reg.Reports) != 1 || reg.Reports["R"] != was || was.Title != "" {
		t.Error("sxema özgardi")
	}
}
