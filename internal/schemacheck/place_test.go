package schemacheck

import (
	"strings"
	"testing"
)

const orderHead = "kind: document\nname: Order\nheader:\n  - {name: note, type: string, length: 50}\ntabular_sections:\n  goods:\n    - {name: qty, type: int}\n"

// C-F6: har skript faqat öz turida beriladigan nomlar bilan tekşiriladi. `catalogs.X.add` ötkaziş skriptida bajarilişda
// har doim yiqiladi, `irmoq check` esa OK derdi.
func TestCheck_ScriptKind(t *testing.T) {
	sale := "kind: document\nname: Sale\nheader:\n  - {name: note, type: string, length: 50}\ntabular_sections:\n  rows:\n    - {name: qty, type: int}\n"
	proc := "kind: processor\nname: P\n"
	for _, c := range []struct {
		name, path, yaml string
		line             int    // 0 - muammo yöq
		want             string // xabarda bölişi kerak
	}{
		{"ötkazişda catalogs", "d.yaml", sale + "script_inline: |\n  x := 1\n  catalogs.Items.add({title: \"a\"})\n", 10, "catalogs"},
		{"ötkazişda öz qismi", "d.yaml", sale + "script_inline: |\n  for r in rows { x := r.qty }\n", 0, ""},
		{"ötkazişda boşqa hujjat qismi", "d.yaml", sale + "script_inline: |\n  for r in goods { x := r.qty }\n", 9, "goods"},
		{"ötkazişda doc_movements", "d.yaml", sale + "script_inline: |\n  x := doc_movements\n", 9, "document_extension"},
		{"kengaytmada doc_movements va asos qismi", "x.yaml", "kind: document_extension\nname: X\nextends: Order\nscript_inline: |\n  x := doc_movements\n  y := goods\n", 0, ""},
		{"özgaruvçi platforma nomi bilan", "d.yaml", sale + "script_inline: |\n  period := 1\n", 9, "period"},
		{"boşqa turdagi nom özgaruvçi bölişi mumkin", "d.yaml", sale + "script_inline: |\n  params := 1\n  x := params\n", 0, ""},
		{"asosida: manba qismi", "d.yaml", sale + "based_on:\n  - source: Order\n    script_inline: |\n      for r in goods { fill.rows.add({qty: r.qty}) }\n", 0, ""},
		{"asosida: öz qismi emas", "d.yaml", sale + "based_on:\n  - source: Order\n    script_inline: |\n      for r in rows { x := r }\n", 11, "rows"},
		{"asosida: movements", "d.yaml", sale + "based_on:\n  - source: Order\n    script_inline: |\n      x := movements\n", 11, "movements"},
		{"on_change: tabel qismi", "d.yaml", sale + "on_change:\n  note: |\n    x := rows\n", 10, "section_rows"},
		{"on_change: özinikilar", "d.yaml", sale + "on_change:\n  note: |\n    set_header({note: header.note})\n    x := section_rows(\"rows\")\n", 0, ""},
		{"forma buyruği", "d.yaml", sale + "form_commands:\n  - name: Fill\n    script: |\n      set_rows(\"rows\", [])\n      x := fill\n", 12, "fill"},
		{"before_write: ask", "d.yaml", sale + "before_write: |\n  if object.note == \"\" { ask(\"?\") }\n", 9, "ask"},
		{"post_question: set", "d.yaml", sale + "post_question: |\n  ask(\"?\")\n  set({note: \"\"})\n", 10, "set"},
		{"before_delete: set", "d.yaml", sale + "before_delete: |\n  set({note: \"\"})\n", 9, "set"},
		{"before_unpost: ask", "d.yaml", sale + "before_unpost: |\n  ask(\"?\")\n", 9, "ask"},
		{"before_unpost: movements", "d.yaml", sale + "before_unpost: |\n  x := movements\n", 9, "movements"},
		{"before_unpost: özinikilar", "d.yaml", sale + "before_unpost: |\n  for r in rows { if r.qty == 1 { reject(object.note + id + user) } }\n", 0, ""},
		{"on_open: tabel qismi", "d.yaml", sale + "on_open: |\n  x := rows\n", 9, "section_rows"},
		{"on_open: row", "d.yaml", sale + "on_open: |\n  x := row\n", 9, "row"},
		{"on_open: set_row", "d.yaml", sale + "on_open: |\n  set_row({qty: 1})\n", 9, "set_row"},
		{"on_open: özinikilar", "d.yaml", sale + "on_open: |\n  if is_new { add_row(\"rows\", {qty: 1}) } else { user_message(id + user) }\n", 0, ""},
		{"element before_delete", "c.yaml", "kind: catalog\nname: C\nattributes:\n  - {name: title, type: string, length: 100}\nbefore_delete: |\n  set({title: \"\"})\n", 6, "set"},
		{"element before_write", "c.yaml", "kind: catalog\nname: C\nattributes:\n  - {name: title, type: string, length: 100}\nbefore_write: |\n  x := header\n", 6, "header"},
		{"işlovda header", "p.yaml", proc + "script_inline: |\n  x := header.note\n", 4, "header"},
		{"işlovda catalogs", "p.yaml", proc + "script_inline: |\n  catalogs.Items.add({title: \"a\"})\n  documents.Order.add({})\n", 0, ""},
		{"natijasiz işlovda preview", "p.yaml", proc + "script_inline: |\n  x := preview\n", 4, "result:"},
		{"natijali işlovda preview", "p.yaml", proc + "result:\n  - {name: a, type: string, length: 5}\nscript_inline: |\n  x := preview\n  y := selected(\"1\")\n", 0, ""},
		{"HTTP servisda http", "h.yaml", "kind: http_service\nname: H\nhandlers:\n  - method: GET\n    path: /a\n    script_inline: |\n      respond(200, {ok: true})\n      http.get(\"x\")\n", 8, "http"},
	} {
		t.Run(c.name, func(t *testing.T) {
			ps := Check(fsOf(map[string]string{"catalogs/items.yaml": itemsYAML, "documents/order.yaml": orderHead, c.path: c.yaml}))
			if c.line == 0 {
				if len(ps) != 0 {
					t.Fatalf("muammo yöq bölişi kerak: %+v", ps)
				}
				return
			}
			one(t, ps, c.path, c.line, 0, "error", c.want)
		})
	}
}

// Bot işlovçisida message va reply bor.
func TestCheck_ScriptKindBot(t *testing.T) {
	files := map[string]string{
		"catalogs/items.yaml": itemsYAML,
		"app.yaml":            "kind: app\nversion: 1.0.0\ntelegram_bots:\n  - name: staff\n    link: Catalog.Items\n    handler: Processor.P\n",
		"p.yaml":              "kind: processor\nname: P\nscript_inline: |\n  reply(message.text)\n",
	}
	if ps := Check(fsOf(files)); len(ps) != 0 {
		t.Fatalf("muammo yöq bölişi kerak: %+v", ps)
	}
}

// Telefon liniyasi işlovlarida call bor: handler va asboblarda; boşqa işlovda yöq.
func TestCheck_ScriptKindPhone(t *testing.T) {
	files := map[string]string{
		"catalogs/items.yaml": itemsYAML,
		"roles/r.yaml":        "kind: role\nname: R\npermissions:\n  catalogs: {Items: [read]}\n",
		"app.yaml":            "kind: app\nphone_lines:\n  - name: sales\n    role: R\n    languages: [ru]\n    handler: Processor.P\n    tools:\n      - {processor: T, description: d}\n",
		"p.yaml":              "kind: processor\nname: P\nscript_inline: |\n  if call.event == \"start\" { call.start({instructions: \"x\"}) }\n",
		"t.yaml":              "kind: processor\nname: T\nscript_inline: |\n  call.reply({a: call.phone})\n",
	}
	if ps := Check(fsOf(files)); len(ps) != 0 {
		t.Fatalf("muammo yöq bölişi kerak: %+v", ps)
	}
	files["q.yaml"] = "kind: processor\nname: Q\nscript_inline: |\n  x := call.phone\n"
	one(t, Check(fsOf(files)), "q.yaml", 4, 0, "error", "phone_lines")
}

// Alohida `.tengo` faylga yozilgan skript uni ulagan joy turi böyiça tekşiriladi.
func TestCheck_ScriptKindFile(t *testing.T) {
	files := map[string]string{
		"catalogs/items.yaml":  itemsYAML,
		"documents/order.yaml": orderHead + "script: scripts/order.tengo\n",
		"scripts/order.tengo":  "for r in goods { x := r.qty }\ncatalogs.Items.add({title: \"a\"})\n",
	}
	one(t, Check(fsOf(files)), "scripts/order.tengo", 2, 1, "error", "catalogs")

	files = map[string]string{
		"catalogs/items.yaml":    itemsYAML,
		"app.yaml":               "kind: app\nversion: 1.0.0\nmigrations:\n  - version: 1.0.0\n    script: migrations/a.tengo\n",
		"migrations/a.tengo":     "migrate.fill_null(\"catalog.Items\", \"title\", \"\")\nx := to_num(\"1\")\ny := query\n",
		"processors/orphan.yaml": "kind: processor\nname: P\nscript_inline: |\n  x := migrate\n",
	}
	ps := Check(fsOf(files))
	var got []string
	for _, p := range ps {
		got = append(got, p.Path+": "+p.Message)
	}
	if len(ps) != 3 || ps[0].Line != 2 || !strings.Contains(ps[0].Message, "to_num") || ps[1].Line != 3 || !strings.Contains(ps[1].Message, "query") ||
		ps[2].Path != "processors/orphan.yaml" || !strings.Contains(ps[2].Message, "migrate") {
		t.Fatalf("migratsiyada to_num va query, işlovda migrate yöq: %q", got)
	}
}

// Maʼlumotnoma maketining skriptida ham notöğri maydon aytiladi (hujjatdagidek), tizim ustunlari esa bor.
func TestCheck_CatalogLayoutFields(t *testing.T) {
	src := "kind: catalog\nname: C\nattributes:\n  - {name: title, type: string, length: 100}\nprint_forms:\n  - name: T\n    layout:\n      columns: [50]\n" +
		"      areas: [{name: a, rows: [{cells: [{text: \"{x}\"}]}]}]\n      script: |\n        sheet.put(layout.area(\"a\", {x: header.title + header.id}))\n        sheet.put(layout.area(\"a\", {x: header.titel}))\n"
	ps := Check(fsOf(map[string]string{"c.yaml": src}))
	if len(ps) != 1 || ps[0].Line != 12 || !strings.Contains(ps[0].Message, "titel") {
		t.Fatalf("bitta ogohlantiriş kutilgan: %+v", ps)
	}
}
