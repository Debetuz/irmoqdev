package businesslogic

import (
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

func TestRunPrint(t *testing.T) {
	l := &metadata.LayoutDef{Areas: []metadata.LayoutArea{{Name: "Head"}, {Name: "row"}}}
	run := func(src string) ([]PrintPut, error) {
		l.Script = src
		return RunPrint(nil, PrintContext{Layout: l, Header: map[string]interface{}{"title": "X"},
			Sections: map[string][]map[string]interface{}{"rows": {{"qty": "2.500"}, {"qty": "1"}}}})
	}
	puts, err := run(`sheet.put(layout.area("head", {title: header.title, n: 5, ok: true, none: undefined}))
a := layout.area("row")
for r in rows { a.params.qty = decimal(r.qty) * 2; sheet.put(a) }
sheet.new_page()`)
	if err != nil {
		t.Fatal(err)
	}
	if len(puts) != 4 || puts[0].Area != "Head" || puts[0].Params["title"] != "X" || puts[0].Params["n"] != "5" || puts[0].Params["ok"] != "✓" ||
		puts[0].Params["none"] != "" || puts[1].Params["qty"] != "5" || puts[2].Params["qty"] != "2" || !puts[3].NewPage {
		t.Fatalf("puts = %+v", puts)
	}
	for src, want := range map[string]string{
		`layout.area("nope")`:                     "maketda yo'q",
		`sheet.put({area: "row"})`:                "",
		`sheet.put(layout.area("row", {x: 1.5}))`: "float",
		`sheet.put(layout.area("row", {x: [1]}))`: "matnga",
		`sheet.put("row")`:                        "layout.area",
	} {
		_, err := run(src)
		if want == "" {
			continue // map ko'rinishidagi soha ham qabul qilinadi
		}
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v (%q kutilgandi)", src, err, want)
		}
	}
}
