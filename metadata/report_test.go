package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// Hisobot (2026-09-18): YAML tahlili va Link bosqichidagi validatsiya.

const reportBaseSchema = `kind: register
name: Stock
type: balance
dimensions:
  - name: item
    type: string
    length: 50
resources:
  - name: quantity
    type: decimal
    precision: 18
    scale: 3
lock_order: [item]
`

func reportSchema(t *testing.T, report string) (*SchemaRegistry, error) {
	t.Helper()
	return LoadFS(fstest.MapFS{
		"registers/stock.yaml": &fstest.MapFile{Data: []byte(reportBaseSchema)},
		"reports/r.yaml":       &fstest.MapFile{Data: []byte(report)},
	}, ".")
}

func TestLoadFS_Report_Grouped(t *testing.T) {
	reg, err := reportSchema(t, `kind: report
name: StockByItem
title: Qoldiq
source: Register.Stock
group_by: [item]
totals: [quantity]
sort:
  - field: quantity
    desc: true
format:
  - field: quantity
    op: lt
    value: "0"
    style: danger
`)
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	r := reg.Reports["StockByItem"]
	if r == nil || !r.Grouped() || r.SourceKind != "register" || r.SourceName != "Stock" {
		t.Fatalf("Report: %+v", r)
	}
	if cols := r.EffectiveColumns(); len(cols) != 2 || cols[0] != "item" || cols[1] != "quantity" {
		t.Errorf("standart ustunlar: %v", cols)
	}
	if _, ok := r.Field("period"); !ok {
		t.Error("registr manbasida implicit period bo'lishi kerak")
	}
}

func TestLoadFS_Report_PlainDefaultsToSourceOrder(t *testing.T) {
	reg, err := reportSchema(t, "kind: report\nname: All\nsource: Register.Stock\n")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	cols := reg.Reports["All"].EffectiveColumns()
	want := []string{"item", "quantity", "period", "movement_kind"} // movement_kind — registr manbasining implicit maydoni (2026-09-19)
	if strings.Join(cols, ",") != strings.Join(want, ",") {
		t.Errorf("ustunlar %v, kutilgani %v", cols, want)
	}
}

func TestLoadFS_Report_Validation(t *testing.T) {
	cases := []struct{ name, body, want string }{
		{"manba formati", "source: Stock\n", `"Tur.Nom"`},
		{"noma'lum tur", "source: Widget.X\n", "noma'lum manba turi"},
		{"manba yo'q", "source: Register.Nope\n", "Register.Nope topilmadi"},
		{"noma'lum ustun", "source: Register.Stock\ncolumns: [zzz]\n", `ustun "zzz"`},
		{"decimal group_by", "source: Register.Stock\ngroup_by: [quantity]\ntotals: [quantity]\n", "diskret"},
		{"totals son emas", "source: Register.Stock\ngroup_by: [item]\ntotals: [item]\n", "son"},
		{"group_by totals'siz", "source: Register.Stock\ngroup_by: [item]\n", "totals bo'sh"},
		{"guruhlangan ustun", "source: Register.Stock\ngroup_by: [item]\ntotals: [quantity]\ncolumns: [period]\n", "group_by yoki totals"},
		{"takror", "source: Register.Stock\ncolumns: [item, item]\n", "takrorlangan"},
		{"sort noma'lum", "source: Register.Stock\nsort:\n  - field: zzz\n", "sort maydoni"},
		{"format op", "source: Register.Stock\nformat:\n  - field: quantity\n    op: like\n    style: ok\n", "op"},
		{"format style", "source: Register.Stock\nformat:\n  - field: quantity\n    op: lt\n    style: pink\n", "style"},
		{"chart turi", "source: Register.Stock\nchart:\n  type: donut\n  label: item\n  value: quantity\n", "bar, line, area yoki pie"},
		{"chart line value son emas", "source: Register.Stock\nchart:\n  type: line\n  label: item\n  value: item\n", "son bo'lishi kerak"},
		{"chart pie label yo'q", "source: Register.Stock\nchart:\n  type: pie\n  label: zzz\n  value: quantity\n", "chart.label"},
		{"chart label yo'q", "source: Register.Stock\nchart:\n  type: bar\n  label: zzz\n  value: quantity\n", "chart.label"},
		{"chart value son emas", "source: Register.Stock\nchart:\n  type: bar\n  label: item\n  value: item\n", "son bo'lishi kerak"},
		{"chart ustunda emas", "source: Register.Stock\ngroup_by: [item]\ntotals: [quantity]\nchart:\n  type: bar\n  label: period\n  value: quantity\n", "chart.label"},
		{"davr noma'lum", "source: Register.Stock\ngroup_by: [period:week]\ntotals: [quantity]\n", "davr"},
		{"davr timestamp emas", "source: Register.Stock\ngroup_by: [item:month]\ntotals: [quantity]\n", "timestamp emas"},
		{"format matn lt", "source: Register.Stock\nformat:\n  - field: item\n    op: lt\n    value: a\n    style: ok\n", "faqat eq/ne"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := reportSchema(t, "kind: report\nname: R\n"+c.body)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("xato %q kutilgandi, olingani: %v", c.want, err)
			}
		})
	}
}

func TestLoadFS_Report_CatalogAndDocumentSources(t *testing.T) {
	fs := fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\n  - name: price\n    type: decimal\n    precision: 18\n    scale: 2\n")},
		"documents/sale.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: Sale\nheader:\n  - name: customer\n    type: string\n    length: 50\n")},
		"reports/a.yaml":      &fstest.MapFile{Data: []byte("kind: report\nname: A\nsource: Catalog.Items\ngroup_by: [title]\ntotals: [price]\n")},
		"reports/b.yaml":      &fstest.MapFile{Data: []byte("kind: report\nname: B\nsource: Document.Sale\n")},
	}
	reg, err := LoadFS(fs, ".")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	if reg.Reports["A"] == nil || reg.Reports["B"] == nil {
		t.Fatal("hisobotlar yuklanmadi")
	}
	if _, ok := reg.Reports["B"].Field("period"); ok {
		t.Error("hujjat manbasida period bo'lmasligi kerak")
	}
}

func TestLoadFS_Report_NoneDeclared(t *testing.T) {
	reg, err := LoadFS(fstest.MapFS{"registers/stock.yaml": &fstest.MapFile{Data: []byte(reportBaseSchema)}}, ".")
	if err != nil || len(reg.Reports) != 0 {
		t.Fatalf("hisobotsiz sxema: %v %v", reg.Reports, err)
	}
}

func TestLoadFS_Report_Chart(t *testing.T) {
	reg, err := reportSchema(t, "kind: report\nname: R\nsource: Register.Stock\ngroup_by: [item]\ntotals: [quantity]\nchart:\n  type: bar\n  label: item\n  value: quantity\n")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	c := reg.Reports["R"].Chart
	if c == nil || c.Type != "bar" || c.Label != "item" || c.Value != "quantity" {
		t.Errorf("Chart: %+v", c)
	}
}

// B31: line va pie turlari qabul qilinadi (bar bilan bir xil label/value qoidalari).
func TestLoadFS_Report_ChartTypes(t *testing.T) {
	for _, typ := range []string{"bar", "line", "pie"} {
		reg, err := reportSchema(t, "kind: report\nname: R\nsource: Register.Stock\ngroup_by: [item]\ntotals: [quantity]\nchart:\n  type: "+typ+"\n  label: item\n  value: quantity\n")
		if err != nil {
			t.Fatalf("%s: sxema: %v", typ, err)
		}
		if c := reg.Reports["R"].Chart; c == nil || c.Type != typ {
			t.Errorf("%s: Chart: %+v", typ, c)
		}
	}
}

func TestLoadFS_Report_PeriodBucket(t *testing.T) {
	reg, err := reportSchema(t, "kind: report\nname: M\nsource: Register.Stock\ngroup_by: [item, period:month]\ntotals: [quantity]\n")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	r := reg.Reports["M"]
	if len(r.GroupBy) != 2 || r.GroupBy[1] != "period" || r.GroupBucket["period"] != "month" {
		t.Fatalf("GroupBy/GroupBucket: %v %v", r.GroupBy, r.GroupBucket)
	}
	if raw := r.GroupByRaw(); raw[0] != "item" || raw[1] != "period:month" {
		t.Errorf("GroupByRaw: %v", raw)
	}
}

// RegisterTurnover manbasi (2026-09-19): davr bo'yicha kirim/chiqim/aylanma hisoboti.
func TestLoadFS_Report_RegisterTurnover(t *testing.T) {
	reg, err := reportSchema(t, `kind: report
name: StockTurnover
source: RegisterTurnover.Stock
period: month
group_by: [period]
totals: [quantity_receipt, quantity_expense, quantity_turnover]
chart:
  type: bar
  label: period
  value: quantity_turnover
`)
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	r := reg.Reports["StockTurnover"]
	if r == nil || r.SourceKind != "register_turnover" || r.Period != "month" || r.SourceName != "Stock" {
		t.Fatalf("Report: %+v", r)
	}
	for _, n := range []string{"period", "item", "quantity_receipt", "quantity_expense", "quantity_turnover"} {
		if _, ok := r.Field(n); !ok {
			t.Errorf("maydon %q topilmadi", n)
		}
	}
	f, _ := r.Field("quantity_receipt")
	if f.Type != TypeDecimal || f.Scale != 3 {
		t.Errorf("quantity_receipt turi/shkalasi resursdan olinishi kerak: %v scale=%d", f.Type, f.Scale)
	}
	if got := f.Synonyms.Get("ru"); got != "quantity — Приход" {
		t.Errorf("sinonim: %q", got)
	}
	if _, ok := r.Field("movement_kind"); ok {
		t.Error("RegisterTurnover manbasida movement_kind bo'lmasligi kerak")
	}
}

func TestLoadFS_Report_RegisterTurnover_Errors(t *testing.T) {
	cases := []struct{ name, yaml, want string }{
		{"period yo'q", "kind: report\nname: R\nsource: RegisterTurnover.Stock\ngroup_by: [period]\ntotals: [quantity_turnover]\n", "period majburiy"},
		{"noto'g'ri period", "kind: report\nname: R\nsource: RegisterTurnover.Stock\nperiod: soat\ngroup_by: [period]\ntotals: [quantity_turnover]\n", "period majburiy"},
		{"hujjat darajasi hisobotda yo'q", "kind: report\nname: R\nsource: RegisterTurnover.Stock\nperiod: recorder\ngroup_by: [period]\ntotals: [quantity_turnover]\n", "period majburiy"},
		{"boshqa manbada period", "kind: report\nname: R\nsource: Register.Stock\nperiod: month\n", "faqat RegisterTurnover"},
		{"noma'lum registr", "kind: report\nname: R\nsource: RegisterTurnover.Yoq\nperiod: month\n", "topilmadi"},
		{"noma'lum ustun", "kind: report\nname: R\nsource: RegisterTurnover.Stock\nperiod: month\ngroup_by: [period]\ntotals: [quantity]\n", "quantity"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := reportSchema(t, c.yaml)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("xato %q kutilgandi, olingani: %v", c.want, err)
			}
		})
	}
	// turnover turidagi registr — rad etiladi.
	_, err := LoadFS(fstest.MapFS{
		"registers/t.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: T\ntype: turnover\ndimensions:\n  - name: item\n    type: string\n    length: 50\nresources:\n  - name: amount\n    type: decimal\n    precision: 18\n    scale: 2\n")},
		"reports/r.yaml":   &fstest.MapFile{Data: []byte("kind: report\nname: R\nsource: RegisterTurnover.T\nperiod: month\ngroup_by: [period]\ntotals: [amount_turnover]\n")},
	}, ".")
	if err == nil || !strings.Contains(err.Error(), "faqat balance") {
		t.Errorf("turnover registr uchun xato kutilgandi: %v", err)
	}
}

// RegisterTurnover + balances: true (2026-09-19): opening/closing maydonlari.
func TestLoadFS_Report_RegisterTurnover_Balances(t *testing.T) {
	reg, err := reportSchema(t, "kind: report\nname: R\nsource: RegisterTurnover.Stock\nperiod: month\nbalances: true\ngroup_by: [period]\ntotals: [quantity_opening, quantity_closing]\n")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	r := reg.Reports["R"]
	if !r.Balances {
		t.Fatal("Balances o'qilmadi")
	}
	f, _ := r.Field("quantity_closing")
	if got := f.Synonyms.Get("ru"); got != "quantity — Конечный остаток" {
		t.Errorf("sinonim: %q", got)
	}
	// balances yo'q — opening maydoni yo'q; boshqa manbada balances — rad etiladi.
	if _, err := reportSchema(t, "kind: report\nname: R\nsource: RegisterTurnover.Stock\nperiod: month\ngroup_by: [period]\ntotals: [quantity_opening]\n"); err == nil {
		t.Error("balances bo'lmasa quantity_opening uchun xato kutilgandi")
	}
	if _, err := reportSchema(t, "kind: report\nname: R\nsource: Register.Stock\nbalances: true\n"); err == nil {
		t.Error("Register manbasida balances uchun xato kutilgandi")
	}
}

// opening/closing "Итого" davrlar bo'yicha yig'ilmaydi: period guruhlash kalitida bo'lishi shart.
func TestLoadFS_Report_RegisterTurnover_EdgeTotalsNeedPeriod(t *testing.T) {
	_, err := reportSchema(t, "kind: report\nname: R\nsource: RegisterTurnover.Stock\nperiod: month\nbalances: true\ngroup_by: [item]\ntotals: [quantity_opening]\n")
	if err == nil || !strings.Contains(err.Error(), "period") {
		t.Fatalf("group_by'da period bo'lmasa xato kutilgandi: %v", err)
	}
	if _, err := reportSchema(t, "kind: report\nname: R\nsource: RegisterTurnover.Stock\nperiod: month\nbalances: true\ngroup_by: [period, item]\ntotals: [quantity_opening, quantity_receipt]\n"); err != nil {
		t.Fatalf("period bilan ruxsat etilishi kerak: %v", err)
	}
}
