package businesslogic

import (
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// on_change / forma buyruqlarida tabel qismlari (2026-12-07, P2).

func TestRunOnChange_Sections(t *testing.T) {
	reg := fillRegistry(t)
	doc := reg.Documents["Sale"]
	cur := map[string][]map[string]interface{}{"rows": {
		{"item": "i1", "quantity": "2.5"},
		{"item": "i2", "quantity": "1"},
	}}
	run := func(src string) (*OnChangeResult, error) {
		return RunOnChange(reg, src, OnChangeContext{Target: doc, Header: map[string]interface{}{"note": "x"}, Sections: cur})
	}

	// section_rows: joriy qatorlar; set_header bilan jami.
	res, err := run(`
total := decimal("0")
for r in section_rows("rows") { total = total + decimal(r.quantity) }
set_header({total: total})
`)
	if err != nil {
		t.Fatal(err)
	}
	if res.Header["total"] != "3.5" || res.Sections != nil {
		t.Fatalf("total = %v, sections = %v", res.Header, res.Sections)
	}

	// set_rows almashtiradi (decimal kanonik matnga), add_row qo'shadi.
	res, err = run(`
rows := []
for r in section_rows("rows") { rows = append(rows, {item: r.item, quantity: decimal(r.quantity) * decimal("2")}) }
set_rows("rows", rows)
add_row("rows", {item: "i3", quantity: decimal("1")})
`)
	if err != nil {
		t.Fatal(err)
	}
	ch := res.Sections["rows"]
	if ch == nil || !ch.Replace || len(ch.Rows) != 3 || ch.Rows[0]["quantity"] != "5" || ch.Rows[2]["item"] != "i3" {
		t.Fatalf("set_rows/add_row: %+v", ch)
	}

	// Yarim töldirilgan qator (2026-12-27 sinovi): formada miqdor yoki tovar hali böş ("") - skript qatorlarni boricha
	// qaytarsa xato emas, böş katak böşligiça qoladi. Avval mijozni almaştiriş (narxlarni qayta hisoblaş skripti)
	// bitta böş qator bölsa "can't convert \"\" to decimal" bilan yiqilar edi.
	res, err = RunOnChange(reg, `set_rows("rows", section_rows("rows"))`, OnChangeContext{Target: doc, Header: map[string]interface{}{"note": "x"},
		Sections: map[string][]map[string]interface{}{"rows": {{"item": "i1", "quantity": ""}, {"item": "", "quantity": "2"}}}})
	if err != nil {
		t.Fatalf("yarim töldirilgan qatorlar: %v", err)
	}
	if rows := res.Sections["rows"].Rows; len(rows) != 2 || rows[0]["item"] != "i1" || rows[0]["quantity"] != nil || rows[1]["item"] != nil || rows[1]["quantity"] != "2" {
		t.Fatalf("yarim töldirilgan qatorlar: %+v", res.Sections["rows"].Rows)
	}

	// Faqat add_row - Replace false (formadagi qatorlar oxiriga).
	res, err = run(`add_row("rows", {item: "i4"})`)
	if err != nil || res.Sections["rows"].Replace || len(res.Sections["rows"].Rows) != 1 {
		t.Fatalf("add_row: %v %+v", err, res)
	}

	// user_message - xabar natijada, skript davom etadi.
	res, err = run(`user_message("diqqat")
set_header({note: "y"})`)
	if err != nil || len(res.Messages) != 1 || res.Messages[0] != "diqqat" || res.Header["note"] != "y" {
		t.Fatalf("user_message: %v %+v", err, res)
	}
	if _, err := run(`user_message("")`); err == nil {
		t.Errorf("bo'sh xabar xato bo'lishi kerak")
	}

	// clear_rows - bo'sh almashtirish.
	res, err = run(`clear_rows("rows")`)
	if err != nil || !res.Sections["rows"].Replace || len(res.Sections["rows"].Rows) != 0 {
		t.Fatalf("clear_rows: %v %+v", err, res)
	}

	// Xatolar: noma'lum qism, noma'lum ustun, float.
	for src, want := range map[string]string{
		`section_rows("lines")`:               `"lines" tabel qismi yo'q`,
		`add_row("rows", {price: "1"})`:       `"price" ustuni yo'q`,
		`set_rows("rows", [{quantity: 1.5}])`: "float",
		`set_rows("rows", {item: "i1"})`:      "massiv",
		`add_row(1, {item: "i1"})`:            "tabel qism nomi",
		`clear_rows()`:                        "1 ta argument",
	} {
		_, err := run(src)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: xato %q kutilgandi, %v", src, want, err)
		}
	}
}

func TestFormCommands_Parse(t *testing.T) {
	load := func(cmds string) error {
		_, err := metadata.LoadFS(fstest.MapFS{
			"documents/sale.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: Sale\nheader:\n  - name: note\n    type: string\n    length: 50\n" + cmds)},
		}, ".")
		return err
	}
	if err := load("form_commands:\n  - name: fill\n    synonyms: {ru: \"Заполнить\"}\n    script: |\n      set_header({note: \"x\"})\n"); err != nil {
		t.Fatal(err)
	}
	for cmds, want := range map[string]string{
		"form_commands:\n  - name: \"bad name\"\n    script: x\n":                                                "nomi",
		"form_commands:\n  - name: a\n    script: x\n  - name: A\n    script: y\n":                               "takrorlangan",
		"form_commands:\n  - name: a\n    script: \"  \"\n":                                                      "script bo'sh",
		"form_commands:\n  - {name: a, script: x, every: tez}\n":                                                 "1s dan 24h",
		"form_commands:\n  - {name: a, script: x, every: 900ms}\n":                                               "1s dan 24h",
		"form_commands:\n  - {name: a, script: x, every: 25h}\n":                                                 "1s dan 24h",
		"form_commands:\n  - {name: a, script: x, every: -10s}\n":                                                "1s dan 24h",
		"form_commands:\n  - {name: a, script: x, button: false}\n":                                              "faqat every bilan",
		"form_commands:\n  - {name: a, script: x, every: 5s, button: false}\ncommand_panel:\n  order: [cmd:a]\n": "form_commands",
	} {
		if err := load(cmds); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %q kutilgandi, %v", cmds, want, err)
		}
	}
}

// stop_timer - faqat `every` li buyruqda: on_change va oddiy tugmada u heç narsani töxtatmasdi, muallif buni bilsin.
func TestFormCommands_Timer(t *testing.T) {
	reg, err := metadata.LoadFS(fstest.MapFS{"documents/sale.yaml": &fstest.MapFile{Data: []byte(`kind: document
name: Sale
header:
  - {name: note, type: string, length: 50}
form_commands:
  - {name: tick, every: 1m30s, button: false, script: 'stop_timer()'}
  - {name: both, every: 1s, script: 'x := 1'}
`)}}, ".")
	if err != nil {
		t.Fatal(err)
	}
	doc := reg.Documents["Sale"]
	if c, _ := doc.FormCommand("tick"); c.Every != 90*time.Second || !c.NoButton {
		t.Errorf("tick: %+v", c)
	}
	if c, _ := doc.FormCommand("both"); c.Every != time.Second || c.NoButton {
		t.Errorf("both: %+v", c)
	}
	run := func(src string, timer bool) (*OnChangeResult, error) {
		return RunOnChange(reg, src, OnChangeContext{Target: doc, Timer: timer})
	}
	if res, err := run("set_header({note: \"x\"})\nstop_timer()", true); err != nil || !res.StopTimer || res.Header["note"] != "x" {
		t.Errorf("stop_timer: %v %+v", err, res)
	}
	if res, err := run(`set_header({note: "x"})`, true); err != nil || res.StopTimer {
		t.Errorf("stop_timer çaqirilmagan: %v %+v", err, res)
	}
	if _, err := run(`stop_timer()`, false); err == nil || !strings.Contains(err.Error(), "every") {
		t.Errorf("taymersiz buyruqda: %v", err)
	}
	if _, err := run(`stop_timer("tick")`, true); err == nil || !strings.Contains(err.Error(), "argumentsiz") {
		t.Errorf("argument bilan: %v", err)
	}
}

func TestListFormat_Validation(t *testing.T) {
	load := func(lf string) (*metadata.SchemaRegistry, error) {
		return metadata.LoadFS(fstest.MapFS{
			"documents/sale.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: Sale\nheader:\n  - name: memo\n    type: string\n    length: 10\n" +
				"tabular_sections:\n  rows:\n    - name: quantity\n      type: decimal\n      precision: 18\n      scale: 3\n" + lf)},
		}, ".")
	}
	reg, err := load("list_format:\n  - when: [{field: posted, equals: false}]\n    style: muted\n  - section: rows\n    field: quantity\n    when: [{field: quantity, lt: 0}]\n    style: danger\n")
	if err != nil {
		t.Fatal(err)
	}
	if lf := reg.Documents["Sale"].ListFormat; len(lf) != 2 || lf[1].Section != "rows" || lf[1].When[0].Op != "lt" {
		t.Fatalf("list_format = %+v", lf)
	}
	for lf, want := range map[string]string{
		"list_format:\n  - when: [{field: memo, empty: true}]\n    style: pink\n":                     "style",
		"list_format:\n  - style: warn\n":                                                             "majburiy",
		"list_format:\n  - when: [{field: nope, empty: true}]\n    style: warn\n":                     "maydoni yo'q",
		"list_format:\n  - when: [{field: memo, lt: 1}]\n    style: warn\n":                           "son maydon",
		"list_format:\n  - section: lines\n    when: [{field: memo, empty: true}]\n    style: warn\n": "tabel qismi yo'q",
		"list_format:\n  - field: nope\n    when: [{field: memo, empty: true}]\n    style: warn\n":    "maydoni yo'q",
		"list_format:\n  - section: rows\n    when: [{field: memo, empty: true}]\n    style: warn\n":  "maydoni yo'q",
	} {
		if _, err := load(lf); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %q kutilgandi, %v", lf, want, err)
		}
	}
}

func TestPick_Validation(t *testing.T) {
	base := "kind: document\nname: Sale\nheader:\n  - name: memo\n    type: string\n    length: 10\ntabular_sections:\n  rows:\n    - name: item\n      type: ref\n      ref: Catalog.Items\n" +
		"    - name: quantity\n      type: decimal\n      precision: 18\n      scale: 3\n    - name: note\n      type: string\n      length: 10\n"
	load := func(pick string) error {
		_, err := metadata.LoadFS(fstest.MapFS{
			"catalogs/items.yaml":  &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\n  - name: price\n    type: decimal\n    precision: 18\n    scale: 2\n")},
			"registers/stock.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: Stock\ntype: balance\ndimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\nlock_order: [item]\nresources:\n  - name: quantity\n    type: decimal\n    precision: 18\n    scale: 3\n")},
			"documents/sale.yaml":  &fstest.MapFile{Data: []byte(base + pick)},
		}, ".")
		return err
	}
	if err := load("pick:\n  - section: rows\n    item: item\n    quantity: quantity\n    balance: Stock.quantity\n"); err != nil {
		t.Fatal(err)
	}
	for pick, want := range map[string]string{
		"pick:\n  - section: lines\n    item: item\n    quantity: quantity\n":                       "tabel qismi yo'q",
		"pick:\n  - section: rows\n    item: note\n    quantity: quantity\n":                        "havola ustuni",
		"pick:\n  - section: rows\n    item: item\n    quantity: note\n":                            "son",
		"pick:\n  - section: rows\n    item: item\n    quantity: quantity\n    price_from: price\n": "faqat price bilan",
		"pick:\n  - section: rows\n    item: item\n    quantity: quantity\n    balance: Stock.x\n":  "resursi yo'q",
		"pick:\n  - section: rows\n    item: item\n":                                                "majburiy",
	} {
		if err := load(pick); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %q kutilgandi, %v", pick, want, err)
		}
	}
}
