package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

const onecSaleDoc = `kind: document
name: Sale
header:
  - {name: customer, type: string, length: 100}
  - {name: onec_id, type: string, length: 36, optional: true}
tabular_sections:
  rows:
    - {name: item, type: ref, ref: Catalog.Items}
based_on:
  - onec: buh
    object: Document_РеализацияТоваровУслуг
    filter: Posted eq true
    expand: Контрагент
    list: {number: Number, counterparty: Контрагент/Description, amount: СуммаДокумента}
    key: onec_id
    missing: auto
    script_inline: |
      for r in source.Товары { fill.rows.add({item: onec_ref("Items", r.Номенклатура_Key)}) }
`

func onecDocFS(doc string) fstest.MapFS {
	fs := onecFS(onecItems, onecUnits)
	fs["documents/sale.yaml"] = &fstest.MapFile{Data: []byte(doc)}
	return fs
}

func TestLoad_OneCBasedOn(t *testing.T) {
	reg, err := LoadFS(onecDocFS(onecSaleDoc), ".")
	if err != nil {
		t.Fatal(err)
	}
	d := reg.Documents["Sale"]
	b, script := d.OneCBasedOnFor("BUH", "document_реализациятоваровуслуг")
	if b == nil || script == "" || b.Missing != OneCMissingAuto || b.Key != "onec_id" || b.Expand != "Контрагент" || len(b.List) != 3 ||
		b.List[1] != (OneCListColumn{Name: "counterparty", Path: "Контрагент/Description"}) {
		t.Fatalf("e'lon: %+v", b)
	}
	// Standart: missing ask, ro'yxat - raqam va sana.
	min := strings.NewReplacer("    missing: auto\n", "", "    list: {number: Number, counterparty: Контрагент/Description, amount: СуммаДокумента}\n", "").Replace(onecSaleDoc)
	reg, err = LoadFS(onecDocFS(min), ".")
	if err != nil {
		t.Fatal(err)
	}
	b, _ = reg.Documents["Sale"].OneCBasedOnFor("buh", "Document_РеализацияТоваровУслуг")
	if b.Missing != OneCMissingAsk || len(b.List) != 2 || b.List[0].Path != "Number" {
		t.Errorf("standart: %+v", b)
	}
}

func TestLoad_OneCBasedOn_Errors(t *testing.T) {
	cases := map[string]struct{ old, new, want string }{
		"manba yo'q":        {"onec: buh", "onec: zup", "onec_sources da e'lon qilinmagan"},
		"hujjat emas":       {"object: Document_РеализацияТоваровУслуг", "object: Catalog_Номенклатура", "OData obyekti"},
		"missing noto'g'ri": {"missing: auto", "missing: never", "auto, ask yoki sync"},
		"kalit yo'q":        {"key: onec_id", "key: guid", "bunday maydon yo'q"},
		"kalit qisqa":       {"{name: onec_id, type: string, length: 36, optional: true}", "{name: onec_id, type: string, length: 20, optional: true}", "uzunligi >= 36"},
		"source bilan":      {"  - onec: buh\n", "  - onec: buh\n    source: Sale\n", "birga berilmaydi"},
		"yo'l noto'g'ri":    {"counterparty: Контрагент/Description", "counterparty: Контрагент/Desc ription", "list.counterparty"},
		"skript yo'q":       {"    script_inline: |\n      for r in source.Товары { fill.rows.add({item: onec_ref(\"Items\", r.Номенклатура_Key)}) }\n", "", "skripti"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			doc := strings.Replace(onecSaleDoc, c.old, c.new, 1)
			if doc == onecSaleDoc {
				t.Fatalf("almashtirish ishlamadi: %q", c.old)
			}
			_, err := LoadFS(onecDocFS(doc), ".")
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("xato kutilgan (%q), olindi: %v", c.want, err)
			}
		})
	}
}
