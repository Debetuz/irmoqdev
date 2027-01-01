package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

func relatedSchema(catRelated, docExtra string) fstest.MapFS {
	return fstest.MapFS{
		"catalogs/c.yaml":  &fstest.MapFile{Data: []byte("kind: catalog\nname: Counterparties\nattributes:\n  - {name: title, type: string, length: 100}\n  - {name: region, type: string, length: 20}\n" + catRelated)},
		"documents/s.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: Sale\nheader:\n  - {name: customer, type: ref, ref: Catalog.Counterparties}\n" + docExtra)},
		"registers/b.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: Debt\ntype: balance\nlock_order: [customer]\ndimensions:\n  - {name: customer, type: ref, ref: Catalog.Counterparties}\nresources:\n  - {name: amount, type: decimal, precision: 15, scale: 2}\n")},
		"reports/t.yaml":   &fstest.MapFile{Data: []byte("kind: report\nname: Turn\nsource: RegisterTurnover.Debt\nperiod: month\ncolumns: [customer, amount_receipt]\n")},
		"reports/r.yaml":   &fstest.MapFile{Data: []byte("kind: report\nname: SalesByCustomer\nsource: Document.Sale\ncolumns: [customer]\n")},
	}
}

func TestRelated_OK(t *testing.T) {
	reg, err := LoadFS(relatedSchema(`related:
  - name: sales
    synonyms: {ru: "Продажи"}
    open: Document.Sale
    filter: {customer: $id, posted: "true", date__from: "2026-01-01T00:00:00Z"}
  - {name: report, open: Report.SalesByCustomer, filter: {customer: $id}}
  - {name: others, open: Report.SalesByCustomer, filter: {customer__ne: $id, "customer:filled": "true"}}
  - {name: turn, open: Report.Turn, filter: {customer__eq: $id}}
  - {name: same_region, open: Catalog.Counterparties, filter: {region: $region}}
command_panel:
  order: [related:sales]
`, `related:
  - {name: customer_sales, open: Document.Sale, filter: {customer: $customer}}
`), ".")
	if err != nil {
		t.Fatal(err)
	}
	c := reg.Catalogs["Counterparties"]
	if len(c.Related) != 5 || c.Related[0].Kind != "document" || c.Related[0].Object != "Sale" || c.Related[4].Filter["region"] != "$region" {
		t.Fatalf("related: %+v", c.Related)
	}
	if d := reg.Documents["Sale"]; len(d.Related) != 1 || d.Related[0].Kind != "document" {
		t.Fatalf("doc related: %+v", d.Related)
	}
}

func TestRelated_Errors(t *testing.T) {
	cases := map[string]string{
		// maydon şarti (O127) faqat manbali hisobotda va faqat tanlanadigan maydonda
		"related:\n  - {name: x, open: Document.Sale, filter: {customer__ne: $id}}\n":                                                          `"customer__ne" filtri yo'q`,
		"related:\n  - {name: x, open: Report.SalesByCustomer, filter: {customer__zz: $id}}\n":                                                 `"customer__zz" filtri yo'q`,
		"related:\n  - {name: x, open: Report.SalesByCustomer, filter: {customer__ne__from: $id}}\n":                                           `"customer__ne__from" filtri yo'q`,
		"related:\n  - {name: x, open: Report.Turn, filter: {amount_receipt__gt: \"1\"}}\n":                                                    `"amount_receipt__gt" filtri yo'q`,
		"related:\n  - {name: x, open: Document.Nope, filter: {a: $id}}\n":                                                                     "Document.Nope topilmadi",
		"related:\n  - {name: x, open: Document.Sale, filter: {nope: $id}}\n":                                                                  `"nope" filtri yo'q`,
		"related:\n  - {name: x, open: Document.Sale, filter: {customer: $nope}}\n":                                                            `"nope" maydoni yo'q`,
		"related:\n  - {name: x, open: Sale, filter: {customer: $id}}\n":                                                                       "Catalog.X, Document.X",
		"related:\n  - {name: x, open: Document.Sale}\n":                                                                                       "filter bo'sh",
		"related:\n  - {name: \"1x\", open: Document.Sale, filter: {customer: $id}}\n":                                                         "identifikator",
		"related:\n  - {name: x, open: Report.SalesByCustomer, filter: {nope: $id}}\n":                                                         `"nope" filtri yo'q`,
		"command_panel:\n  order: [related:nope]\n":                                                                                            "related'da bunday tugma yo'q",
		"related:\n  - {name: x, open: Document.Sale, filter: {customer: $id}}\n  - {name: X, open: Document.Sale, filter: {customer: $id}}\n": "takrorlanmoqda",
	}
	for src, want := range cases {
		_, err := LoadFS(relatedSchema(src, ""), ".")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", src, err)
		}
	}
}
