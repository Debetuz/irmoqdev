package businesslogic

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// "Asosida kiritish" (2026-09-26): `fill.header.set` / `fill.<Qism>.add`.

func fillRegistry(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\n")},
		"documents/receipt.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: Receipt\nheader:\n  - name: note\n    type: string\n    length: 50\n" +
			"tabular_sections:\n  rows:\n    - name: item\n      type: ref\n      ref: Catalog.Items\n    - name: quantity\n      type: decimal\n      precision: 18\n      scale: 3\n")},
		"documents/sale.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: Sale\nheader:\n  - name: note\n    type: string\n    length: 50\n  - name: total\n    type: decimal\n    precision: 18\n    scale: 2\n" +
			"tabular_sections:\n  rows:\n    - name: item\n      type: ref\n      ref: Catalog.Items\n    - name: quantity\n      type: decimal\n      precision: 18\n      scale: 3\n" +
			"based_on:\n  - source: Receipt\n    script_inline: |\n      fill.header.set({note: source.note})\n")},
	}, ".")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	return reg
}

func TestRunFill_CopiesHeaderAndRows(t *testing.T) {
	reg := fillRegistry(t)
	script := `
fill.header.set({note: source.note})
total := decimal("0")
for r in rows {
    q := decimal(r.quantity)
    total = total + q
    fill.rows.add({item: r.item, quantity: q})
}
fill.header.set({total: total.round(2)})`
	res, err := RunFill(reg, script, FillContext{
		Target: reg.Documents["Sale"],
		Source: map[string]interface{}{"note": "kirim-1", "id": "doc-1", "posted": true},
		Sections: map[string][]map[string]interface{}{"rows": {
			{"item": "item-1", "quantity": "2.500"},
			{"item": "item-2", "quantity": "1.000"},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Header["note"] != "kirim-1" || res.Header["total"] != "3.5" {
		t.Errorf("sarlavha: %#v", res.Header)
	}
	rows := res.Sections["rows"]
	if len(rows) != 2 || rows[0]["item"] != "item-1" || rows[0]["quantity"] != "2.5" || rows[1]["quantity"] != "1" {
		t.Errorf("qatorlar: %#v", rows)
	}
	// Hech narsa saqlanmaydi — natija faqat ma'lumot (Movement/Entry yo'q).
	if len(res.Sections) != 1 {
		t.Errorf("faqat bitta tabel qism kutilgandi: %#v", res.Sections)
	}
}

func TestRunFill_Errors(t *testing.T) {
	reg := fillRegistry(t)
	sale := reg.Documents["Sale"]
	ctx := func() FillContext {
		return FillContext{Target: sale, Source: map[string]interface{}{"note": "x"},
			Sections: map[string][]map[string]interface{}{"rows": {{"item": "i1", "quantity": "1.000"}}}}
	}
	for _, c := range []struct{ script, want string }{
		{`fill.header.set({nomalum: 1})`, `"nomalum" sarlavha maydoni yo'q`},
		{`fill.header.set({total: 1.5})`, "decimal maydon uchun"},
		{`fill.header.set()`, "1 ta argument"},
		{`fill.header.add({})`, "noma'lum metod"},
		{`fill.qatorlar.add({})`, "bunday tabel qism yo'q"},
		{`fill.rows.add({nomalum: 1})`, `"nomalum" ustuni yo'q`},
		{`fill.rows.set({})`, "noma'lum metod"},
		{`fill.rows.add({item: "i"}, 2)`, "1 ta argument"},
		{`reject("bo'lmaydi")`, "bo'lmaydi"},
	} {
		if _, err := RunFill(reg, c.script, ctx()); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: xato %v, %q kutilgandi", c.script, err, c.want)
		}
	}

	// Registr harakati / provodka / yozuv — bu yerda UMUMAN yo'q (global'lar berilmaydi).
	for _, script := range []string{`movements.Stock.add({})`, `entries.X.add({})`, `records.X.add({})`} {
		if _, err := RunFill(reg, script, ctx()); err == nil {
			t.Errorf("%s: xato kutilgandi (fill skriptida bunday global yo'q)", script)
		}
	}

	// Nishon hujjat berilmasa — aniq xato.
	if _, err := RunFill(reg, `fill.header.set({})`, FillContext{}); err == nil || !strings.Contains(err.Error(), "nishon hujjat") {
		t.Errorf("Target'siz: %v", err)
	}
}
