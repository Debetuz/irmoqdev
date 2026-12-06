package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

const onecApp = "kind: app\nonec_sources: [{name: buh}]\n"

const onecUnits = `kind: catalog
name: Units
attributes:
  - {name: title, type: string, length: 50}
  - {name: onec_id, type: string, length: 36, optional: true}
indexes: [{fields: [onec_id], unique: true}]
onec:
  source: buh
  object: Catalog_КлассификаторЕдиницИзмерения
  key: onec_id
  fields: {title: Description}
`

const onecItems = `kind: catalog
name: Items
hierarchical: true
attributes:
  - {name: title, type: string, length: 200}
  - {name: sku, type: string, length: 50}
  - {name: unit, type: ref, ref: Catalog.Units}
  - {name: vat_rate, type: decimal, precision: 5, scale: 2, optional: true}
  - {name: onec_id, type: string, length: 36, optional: true}
indexes: [{fields: [onec_id], unique: true}]
onec:
  source: buh
  object: Catalog_Номенклатура
  key: onec_id
  groups: true
  filter: "DeletionMark eq false"
  fields:
    title: Description
    sku: Артикул
    unit: {ref: ЕдиницаИзмерения_Key}
    vat_rate: {value: СтавкаНДС, map: {НДС12: "12", БезНДС: "0"}}
  match: [sku]
`

func onecFS(items, units string) fstest.MapFS {
	return fstest.MapFS{
		"app.yaml":            {Data: []byte(onecApp)},
		"catalogs/units.yaml": {Data: []byte(units)},
		"catalogs/items.yaml": {Data: []byte(items)},
	}
}

func TestLoad_OneCSync(t *testing.T) {
	reg, err := LoadFS(onecFS(onecItems, onecUnits), ".")
	if err != nil {
		t.Fatal(err)
	}
	it, _ := reg.Catalog("Items")
	d := it.OneC
	if d == nil || d.Source != "buh" || d.Object != "Catalog_Номенклатура" || d.Key != "onec_id" || !d.Groups || d.Filter == "" {
		t.Fatalf("onec = %+v", d)
	}
	if len(d.Fields) != 4 || d.Fields[0].Field != "title" || d.Fields[0].Prop != "Description" {
		t.Errorf("fields tartibi = %+v", d.Fields)
	}
	if u, _ := d.OneCField("unit"); !u.Ref || u.Prop != "ЕдиницаИзмерения_Key" {
		t.Errorf("unit = %+v", u)
	}
	if v, _ := d.OneCField("vat_rate"); v.Map["НДС12"] != "12" || v.Prop != "СтавкаНДС" {
		t.Errorf("vat_rate = %+v", v)
	}
	if got := strings.Join(reg.OneCSyncOrder("Items"), ","); got != "Units,Items" {
		t.Errorf("tartib = %s", got)
	}
}

func TestLoad_OneCSync_Errors(t *testing.T) {
	cases := map[string]struct{ items, units, want string }{
		"manba yo'q":           {strings.Replace(onecItems, "source: buh", "source: zup", 1), onecUnits, "e'lon qilinmagan"},
		"kalit yo'q":           {strings.Replace(onecItems, "key: onec_id", "key: guid", 1), onecUnits, "rekvizit topilmadi"},
		"noyob indeks yo'q":    {strings.Replace(onecItems, "indexes: [{fields: [onec_id], unique: true}]", "", 1), onecUnits, "noyob indeks kerak"},
		"kalit qisqa":          {strings.Replace(onecItems, "{name: onec_id, type: string, length: 36", "{name: onec_id, type: string, length: 20", 1), onecUnits, "kamida 36"},
		"kalit majburiy":       {strings.Replace(onecItems, "{name: onec_id, type: string, length: 36, optional: true}", "{name: onec_id, type: string, length: 36}", 1), onecUnits, "optional: true"},
		"nishonda onec yo'q":   {onecItems, strings.Split(onecUnits, "onec:")[0], "onec: e'lon qilinmagan"},
		"majburiy moslanmagan": {strings.Replace(onecItems, "    sku: Артикул\n", "", 1), onecUnits, "majburiy rekvizit \"sku\""},
		"noma'lum rekvizit":    {strings.Replace(onecItems, "title: Description", "title: Description\n    color: Цвет", 1), onecUnits, "\"color\" - rekvizit topilmadi"},
		"havola oddiy":         {strings.Replace(onecItems, "unit: {ref: ЕдиницаИзмерения_Key}", "unit: ЕдиницаИзмерения_Key", 1), onecUnits, "{ref: <1C xossasi>_Key}"},
		"ref matnda":           {strings.Replace(onecItems, "sku: Артикул", "sku: {ref: Артикул}", 1), onecUnits, "faqat ma'lumotnomaga havola"},
		"groups ierarxiyasiz":  {strings.Replace(onecItems, "hierarchical: true\n", "", 1), onecUnits, "hierarchical: true ma'lumotnomada"},
		"match ref":            {strings.Replace(onecItems, "match: [sku]", "match: [unit]", 1), onecUnits, "faqat string"},
		"obyekt nomi":          {strings.Replace(onecItems, "Catalog_Номенклатура", "Catalog-X", 1), onecUnits, "OData obyekti"},
		"map son emas":         {strings.Replace(onecItems, `НДС12: "12"`, `НДС12: "o'n ikki"`, 1), onecUnits, "son emas"},
		"guruh maydoni":        {strings.Replace(onecItems, "title: Description", "title: Description\n    parent: Parent_Key", 1), onecUnits, "onec.groups bilan"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := LoadFS(onecFS(c.items, c.units), ".")
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("xato kutilgan (%q), olindi: %v", c.want, err)
			}
		})
	}
}

func TestLoad_OneCSync_Cycle(t *testing.T) {
	a := `kind: catalog
name: A
attributes:
  - {name: title, type: string, length: 50}
  - {name: b, type: ref, ref: Catalog.B, optional: true}
  - {name: onec_id, type: string, length: 36, optional: true}
indexes: [{fields: [onec_id], unique: true}]
onec: {source: buh, object: Catalog_A, key: onec_id, fields: {title: Description, b: {ref: B_Key}}}
`
	b := strings.NewReplacer("name: A", "name: B", "Catalog.B", "Catalog.A", "Catalog_A", "Catalog_B", "B_Key", "A_Key", "name: b,", "name: a,", "b: {ref", "a: {ref").Replace(a)
	_, err := LoadFS(fstest.MapFS{"app.yaml": {Data: []byte(onecApp)}, "catalogs/a.yaml": {Data: []byte(a)}, "catalogs/b.yaml": {Data: []byte(b)}}, ".")
	if err == nil || !strings.Contains(err.Error(), "halqa") {
		t.Fatalf("halqa xatosi kutilgan: %v", err)
	}
}
