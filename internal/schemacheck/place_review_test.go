package schemacheck

import (
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/Debetuz/irmoqdev/businesslogic"
)

// Taşqi körik topilmalari (C-F6, 2026-12-27): işlaydigan konfiguratsiya xato deb rad etilmasligi kerak.

// YAML langari (`*nom`, `<<`) bilan yozilgan bölim ham köringan maʼnosi böyiça öqiladi.
func TestCheck_ScriptKindAliases(t *testing.T) {
	files := map[string]string{
		"catalogs/items.yaml": itemsYAML,
		"p.yaml": "kind: processor\nname: P\nparams: &cols\n  - {name: a, type: string, length: 5}\nresult: *cols\n" +
			"script_inline: |\n  x := preview\n  result.add(\"1\", {a: params.a})\n  y := selected(\"1\")\n",
		"d.yaml": "kind: document\nname: Order\nheader:\n  - {name: note, type: string, length: 50}\ntabular_sections:\n  rows: &cols\n    - {name: qty, type: int}\n  extra: *cols\n" +
			"script_inline: |\n  for r in extra { x := r.qty }\n",
	}
	if ps := Check(fsOf(files)); len(ps) != 0 {
		t.Fatalf("muammo yöq bölişi kerak: %+v", ps)
	}
	// Bitta matn ikki joyda: ikkinçi joyida ham tekşiriladi.
	files = map[string]string{"d.yaml": "kind: document\nname: Order\nheader:\n  - {name: note, type: string, length: 50}\nbefore_write: &s |\n  x := object\non_change:\n  note: *s\n"}
	one(t, Check(fsOf(files)), "d.yaml", 6, 0, "error", "object")

	// `<<`: manba nomi birlaştirilgan xaritadan keladi; özini özi körsatgan langar tekşiruvni osib qöymaydi.
	for _, src := range []string{
		"kind: document\nname: D\nbased_on:\n  - &b {source: Order, script_inline: \"x := goods\"}\n  - {<<: *b}\n",
		"kind: document\nname: D\nbased_on: &a\n  - *a\n  - {source: Order, script_inline: \"x := goods\"}\n",
	} {
		var n yaml.Node
		if err := yaml.Unmarshal([]byte(src), &n); err != nil {
			t.Fatal(err)
		}
		list := Scripts(n.Content[0], "d.yaml")
		if len(list) == 0 {
			t.Fatalf("skript topilmadi: %s", src)
		}
		for _, sc := range list {
			if sc.Where.Source != "Order" || sc.Where.Parent != "based_on" {
				t.Errorf("joyi: %+v", sc.Where)
			}
		}
	}
}

// `kind:` yozilmagan fayl turi papka nomidan aniqlanadi (metadata yuklovçisi kabi).
func TestCheck_ScriptKindFromFolder(t *testing.T) {
	order := strings.TrimPrefix(orderHead, "kind: document\n")
	files := map[string]string{
		"catalogs/items.yaml":  itemsYAML,
		"documents/order.yaml": order + "script_inline: |\n  for r in goods { x := r.qty }\n",
		"documents/sale.yaml":  "name: Sale\nheader:\n  - {name: note, type: string, length: 50}\nbased_on:\n  - source: Order\n    script_inline: |\n      for r in goods { x := r.qty }\n",
	}
	if ps := Check(fsOf(files)); len(ps) != 0 {
		t.Fatalf("muammo yöq bölişi kerak: %+v", ps)
	}
	files["documents/order.yaml"] = order + "script_inline: |\n  catalogs.Items.add({})\n"
	one(t, Check(fsOf(files)), "documents/order.yaml", 8, 0, "error", "catalogs")
}

// Eʼlondan oldin işlatilgan nom bir marta va töğri sabab bilan aytiladi (avval 60 ta "platforma nomi" xatosi çiqardi).
func TestCheck_ScriptUseBeforeDeclare(t *testing.T) {
	head := orderHead + "script_inline: |\n"
	for name, c := range map[string]struct {
		body string
		line int
		want string
	}{
		"qiymat beriş":      {"  total = 0\n  total := 1\n", 9, "total eʼlon qilinişidan oldin"},
		"öqiş":              {"  x := foo\n  foo := 1\n", 9, "foo eʼlon qilinişidan oldin"},
		"umumiy yordamçi":   {"  to_num := 1\n", 9, "to_num"},
		"tabel qismi nomi":  {"  goods := 1\n", 9, "tabel qismi"},
		"boşqa skript nomi": {"  x := catalogs\n  catalogs := 1\n", 9, "catalogs"},
	} {
		t.Run(name, func(t *testing.T) {
			one(t, Check(fsOf(map[string]string{"d.yaml": head + c.body})), "d.yaml", c.line, 0, "error", c.want)
		})
	}
}

// Testlar ham öz nomlari bilan: platformaning boşqa nomi - xato.
func TestCheck_ScriptKindTests(t *testing.T) {
	check := func(src string) []Problem {
		return Check(fsOf(map[string]string{"catalogs/items.yaml": itemsYAML, "tests/a.tengo": src}))
	}
	if ps := check("id := catalogs.Items.add({title: \"a\"})\nassert.equal(to_num(\"1\").string(), \"1\", \"son\")\nperiod := 1\nx := period\n"); len(ps) != 0 {
		t.Fatalf("muammo yöq bölişi kerak: %+v", ps)
	}
	one(t, check("x := movements\n"), "tests/a.tengo", 1, 0, "error", "posting")
	one(t, check("catalogs := 1\n"), "tests/a.tengo", 1, 0, "error", "catalogs")
	one(t, check("x := nomalum\n"), "tests/a.tengo", 1, 0, "warning", "nomalum")
}

// Fayl yöli faqat `script:` da. Boşqa kalitda `.tengo` bilan tugagan matn - skriptning özi, yolğiz yöl esa aniq xato: u
// yuklanadi, lekin har bajarilganda yiqiladi.
func TestCheck_ScriptTextIsNotFile(t *testing.T) {
	files := map[string]string{"d.yaml": orderHead + "script_inline: |\n  x := catalogs\n  // qarang: scripts/a.tengo\n"}
	one(t, Check(fsOf(files)), "d.yaml", 9, 0, "error", "catalogs")
	files = map[string]string{"d.yaml": orderHead + "on_change:\n  note: scripts/a.tengo\n", "scripts/a.tengo": "x := 1\n"}
	one(t, Check(fsOf(files)), "d.yaml", 9, 0, "error", "fayl yöli")
}

// Bot işlovçisi boşqa qatlamda ulanadi: asos yoki paket alohida tekşirilganda ogohlantiriş. Botlar bor-u, işlov ulardan
// birining ham işlovçisi bölmasa - xato.
func TestCheck_ScriptKindBotInOverlay(t *testing.T) {
	files := map[string]string{"catalogs/items.yaml": itemsYAML, "p.yaml": "kind: processor\nname: P\nscript_inline: |\n  reply(\"salom\")\n"}
	one(t, Check(fsOf(files)), "p.yaml", 4, 0, "warning", "telegram_bots")
	files["app.yaml"] = "kind: app\nversion: 1.0.0\ntelegram_bots:\n  - name: staff\n    link: Catalog.Items\n    handler: Processor.Q\n"
	files["q.yaml"] = "kind: processor\nname: Q\nscript_inline: |\n  reply(message.text)\n"
	one(t, Check(fsOf(files)), "p.yaml", 4, 0, "error", "telegram_bots")
}

// Yopişgan (`>`) yoki qoştirnoqli köp qatorli matnda qator aniq emas: fayldan taşqaridagi qator emas, skript boşi aytiladi.
func TestCheck_ScriptFoldedLine(t *testing.T) {
	for name, src := range map[string]string{
		"qoştirnoq": orderHead + "script_inline: \"a := 1\\nb := 2\\nc := 3\\nx := catalogs\"\n",
		"yopişgan":  orderHead + "script_inline: >\n  a := 1\n\n  b := 2\n\n  x := catalogs\n",
	} {
		t.Run(name, func(t *testing.T) {
			one(t, Check(fsOf(map[string]string{"d.yaml": src})), "d.yaml", 8, 0, "error", "catalogs")
		})
	}
}

// Har skript turi uçun kontekst va körinadigan tabel qismlari.
func TestPlace_Contexts(t *testing.T) {
	fsys := fsOf(map[string]string{"documents/order.yaml": orderHead, "documents/sale.yaml": strings.NewReplacer("Order", "Sale", "goods", "rows").Replace(orderHead)})
	ix := newPlaceIndex(fsys, treeReader(fsys))
	for _, c := range []struct {
		rel, yaml, ctx string
		when, sections []string
	}{
		{"m.yaml", "kind: chart_of_accounts_mapping\nname: M\nscript_inline: x\n", businesslogic.CtxMapping, nil, nil},
		{"k.yaml", "kind: chart_of_calculations\nname: K\ntypes:\n  - {name: A, script_inline: x}\n", businesslogic.CtxFormula, nil, nil},
		{"d.yaml", "kind: document\nname: Order\nprint_forms:\n  - name: F\n    layout: {script: x}\n", businesslogic.CtxPrint, nil, []string{"goods"}},
		{"e.yaml", "kind: document_extension\nname: E\nextends: Order\nprint_forms:\n  - name: F\n    layout: {script: x}\n", businesslogic.CtxPrint, nil, []string{"goods"}},
		{"d.yaml", "kind: document\nname: Order\nbased_on:\n  - {onec: Document_X, script_inline: x}\n", businesslogic.CtxFill, nil, nil},
		{"d.yaml", "kind: document\nname: Order\nbased_on:\n  - {source: Sale, script_inline: x}\n", businesslogic.CtxFill, nil, []string{"rows"}},
		{"d.yaml", "kind: document\nname: Order\npost_external: {prepare: x}\n", businesslogic.CtxExternal, []string{businesslogic.WhenPrepare}, []string{"goods"}},
		{"d.yaml", "kind: document\nname: Order\npost_external: {finish: x}\n", businesslogic.CtxExternal, []string{businesslogic.WhenFinish}, []string{"goods"}},
		{"d.yaml", "kind: document\nname: Order\nbefore_delete: x\n", businesslogic.CtxDelete, nil, []string{"goods"}},
		{"d.yaml", "kind: document\nname: Order\nbefore_unpost: x\n", businesslogic.CtxUnpost, nil, []string{"goods"}},
		{"d.yaml", "kind: document\nname: Order\non_open: x\n", businesslogic.CtxOpen, nil, nil},
		{"c.yaml", "kind: catalog\nname: C\nbefore_delete: x\n", businesslogic.CtxDelete, nil, nil},
		{"app.yaml", "kind: app\nmigrations:\n  - {version: 1.0.0, script: a.tengo}\n", businesslogic.CtxMigration, nil, nil},
		{"http_services/h.yaml", "name: H\nhandlers:\n  - {method: GET, path: /a, script_inline: x}\n", businesslogic.CtxHTTP, nil, nil},
	} {
		t.Run(c.ctx+" "+c.rel, func(t *testing.T) {
			var n yaml.Node
			if err := yaml.Unmarshal([]byte(c.yaml), &n); err != nil {
				t.Fatal(err)
			}
			list := Scripts(n.Content[0], c.rel)
			if len(list) != 1 {
				t.Fatalf("skriptlar: %+v", list)
			}
			pl, ok := ix.place(list[0].Where)
			if !ok || pl.Context != c.ctx || !slices.Equal(pl.When, c.when) || !slices.Equal(pl.Sections, c.sections) {
				t.Errorf("joyi: %+v (%v), kutilgan %s %v %v", pl, ok, c.ctx, c.when, c.sections)
			}
		})
	}
}

// Sxema ulagan skript qayerda va qanday nomda tursa ham tekşiriladi (2026-12-28, Codex topilmasi): yaşirin papkadagi migratsiya
// skripti dasturda bajarilardi, `irmoq check` esa uni körmay OK derdi. Ulanmagan yaşirin fayl avvalgidek tegilmaydi.
func TestCheck_ScriptFileInHiddenFolder(t *testing.T) {
	app := "kind: app\nversion: 1.0.0\nmigrations:\n  - {version: 1.0.0, script: %s}\n"
	proc := "kind: processor\nname: P\nscript: %s\n"
	for _, c := range []struct{ name, yaml, file, src, want string }{
		{"migratsiya", app, ".migrations/seed.tengo", "x := 1\nx = nomalum\n", "nomalum"},
		{"migratsiyada yöq nom", app, ".migrations/seed.tengo", "x := 1\ncatalogs.Items.add({})\n", "catalogs"},
		{"ost papkada", app, "a/.b/c/seed.tengo", "x := 1\nx = nomalum\n", "nomalum"},
		{"boşqa kengaytma", proc, "scripts/p.txt", "x := 1\nx = nomalum\n", "nomalum"},
		{"töğri skript", app, ".migrations/seed.tengo", "x := 1\nmigrate.fill_null(\"Catalog.Items\", \"title\", x)\n", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			ps := Check(fsOf(map[string]string{"catalogs/items.yaml": itemsYAML, "app.yaml": strings.Replace(c.yaml, "%s", c.file, 1),
				c.file: c.src, ".eski/qoralama.tengo": "x := := 1\n"}))
			if c.want == "" {
				if len(ps) != 0 {
					t.Fatalf("muammo yöq bölişi kerak: %+v", ps)
				}
				return
			}
			sev := "error"
			if c.want == "nomalum" {
				sev = "warning" // heç bir skriptda yöq nom
			}
			one(t, ps, c.file, 2, 0, sev, c.want)
		})
	}
}
