package businesslogic

import (
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/shopspring/decimal"
)

type fakeOneC struct {
	lastOpts OneCListOptions
}

func (f *fakeOneC) Sources() []string { return []string{"buh"} }

func (f *fakeOneC) List(source, entity string, o OneCListOptions) ([]map[string]interface{}, error) {
	f.lastOpts = o
	return []map[string]interface{}{
		{"Code": "001", "Description": "Daftar", "Цена": decimal.RequireFromString("12345678901234.56")},
		{"Code": "002", "Description": "Ruchka", "Цена": decimal.RequireFromString("0.10")},
	}, nil
}

func (f *fakeOneC) Get(source, entity, key, expand string) (map[string]interface{}, error) {
	if key != "0a0b0c0d-1111-2222-3333-444455556666" {
		return nil, nil
	}
	return map[string]interface{}{
		"Number": "0000-000123", "Posted": true, "Comment": nil,
		"Товары": []interface{}{
			map[string]interface{}{"Количество": decimal.RequireFromString("2.000"), "Сумма": decimal.RequireFromString("100.50")},
			map[string]interface{}{"Количество": decimal.RequireFromString("1"), "Сумма": decimal.RequireFromString("0.25")},
		},
	}, nil
}

func processorDef(script string) *metadata.ProcessorDef {
	return &metadata.ProcessorDef{Name: "Sinov", TengoScript: script}
}

// onec global'i: ro'yxat, parametrlar, bitta element, sonlar Decimal (2026-12-06).
func TestProcessor_OneC(t *testing.T) {
	reg := &metadata.SchemaRegistry{}
	f := &fakeOneC{}
	res, err := RunProcessor(reg, ProcessorContext{Processor: processorDef(`
rows := onec.buh.list("Catalog_Номенклатура", {filter: "DeletionMark eq false", select: "Code,Description,Цена", top: 10, all: true})
total := decimal("0")
for r in rows { total = total + r.Цена }
log(len(rows), total.round(2))
d := onec.BUH.get("Document_РеализацияТоваровУслуг", "0a0b0c0d-1111-2222-3333-444455556666")
s := decimal("0")
for r in d.Товары { s = s + r.Сумма }
log(d.Number, d.Posted, d.Comment == undefined, s)
log(onec.buh.get("Document_РеализацияТоваровУслуг", "11111111-2222-3333-4444-555555555555") == undefined)
`), OneC: f})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"2 12345678901234.66", "0000-000123 true true 100.75", "true"}
	if strings.Join(res.Log, "|") != strings.Join(want, "|") {
		t.Errorf("log = %q", res.Log)
	}
	if f.lastOpts != (OneCListOptions{Filter: "DeletionMark eq false", Select: "Code,Description,Цена", Top: 10, All: true}) {
		t.Errorf("opts = %+v", f.lastOpts)
	}
}

func TestProcessor_OneC_Errors(t *testing.T) {
	reg := &metadata.SchemaRegistry{}
	cases := map[string]string{
		`onec.zup.list("Catalog_X")`:                     "e'lon qilinmagan",
		`onec.buh.put("Catalog_X", {})`:                  "noma'lum metod",
		`onec.buh.list("Catalog_X", {limit: 5})`:         "noma'lum parametr",
		`onec.buh.list("Catalog_X", {top: -1})`:          "manfiy",
		`onec.buh.list("Catalog_X", {all: "ha"})`:        "true/false",
		`onec.buh.get("Catalog_X")`:                      "2 yoki 3",
		`x := onec.buh.list("Catalog_X"); x[0].Цена = 1`: "",
	}
	for src, want := range cases {
		_, err := RunProcessor(reg, ProcessorContext{Processor: processorDef(src), OneC: &fakeOneC{}})
		if want == "" {
			if err == nil {
				t.Errorf("%s: o'zgartirilmaydigan qatorga yozish o'tdi", src)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: xato = %v, kutilgan %q", src, err, want)
		}
	}
	// OneC berilmagan skript (masalan HTTP servis yoki test) - aniq xato.
	_, err := RunProcessor(reg, ProcessorContext{Processor: processorDef(`onec.buh.list("Catalog_X")`)})
	if err == nil || !strings.Contains(err.Error(), "1C'dan o'qish imkoni yo'q") {
		t.Errorf("OneC'siz: %v", err)
	}
}
