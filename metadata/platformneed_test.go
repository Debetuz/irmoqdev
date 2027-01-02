package metadata

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/version"
)

func loadFiles(files map[string]string) (*SchemaRegistry, error) {
	m := fstest.MapFS{}
	for k, v := range files {
		m[k] = &fstest.MapFile{Data: []byte(v)}
	}
	return LoadFS(m, ".")
}

const futureCatalog = "kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50, kelajak: true}\n"

// Yangiroq platforma talab qilinsa - faqat şu xabar: nomaʼlum kalitlar (app.yaml'ning özida ham) sanab çiqilmaydi.
func TestLoad_NewerPlatformBeforeUnknownKeys(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"boşqa faylda":   {"app.yaml": aboutApp + "min_platform: \"99.0\"\n", "catalogs/items.yaml": futureCatalog},
		"app.yaml özida": {"app.yaml": aboutApp + "min_platform: \"99.0\"\nkelajak: {a: 1}\n"},
		"yangi kind":     {"app.yaml": aboutApp + "min_platform: \"99.0\"\n", "x.yaml": "kind: kelajak_turi\nname: X\n"},
		"nashr qatlami":  {"app.yaml": aboutApp, "app_edition.yaml": "kind: app_edition\nmin_platform: \"99.0\"\nkelajak: 1\n"},
		"qöştirnoqsiz":   {"app.yaml": aboutApp + "min_platform: 99.0\n", "catalogs/items.yaml": futureCatalog},
	} {
		_, err := loadFiles(files)
		es, ok := err.(SchemaErrors)
		if !ok || len(es) != 1 || !strings.Contains(es[0].Msg, "IRMOQ 99.0") || !strings.Contains(es[0].Msg, version.Version) {
			t.Errorf("%s: bitta aniq xabar kutilgan: %v", name, err)
		}
	}
}

// min_platform past yozilgan (GishtZavod hodisasi): xato nomaʼlum kalitni, qatorini va mumkin bölgan sababni aytadi.
func TestLoad_UnknownKeyHintsNewerPlatform(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"kalit": {"app.yaml": aboutApp + "min_platform: \"0.1\"\n", "catalogs/items.yaml": futureCatalog},
		"kind":  {"x.yaml": "kind: kelajak_turi\nname: X\n"},
	} {
		_, err := loadFiles(files)
		if err == nil || !strings.Contains(err.Error(), "platformani yangilang") || !strings.Contains(err.Error(), "IRMOQ "+version.Version) {
			t.Errorf("%s: %v", name, err)
		}
		if name == "kalit" && (!strings.Contains(err.Error(), `4-qator: noma'lum kalit "kelajak"`) || strings.Contains(err.Error(), "not found in type")) {
			t.Errorf("kalit xabari: %v", err)
		}
	}
	// Boşqa turdagi xatoda platforma haqida gap yöq.
	if _, err := loadFiles(map[string]string{"catalogs/items.yaml": "kind: catalog\nname: Items\nattributes:\n  - {name: title, type: strin}\n"}); err == nil || strings.Contains(err.Error(), "platformani yangilang") {
		t.Errorf("oddiy xato: %v", err)
	}
}

func TestLoad_NeededPlatform(t *testing.T) {
	cat := "kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n"
	reg, err := loadFiles(map[string]string{"catalogs/items.yaml": cat})
	if err != nil || reg.NeededPlatform.Version != "0.6.2" {
		t.Fatalf("asosiy kalitlar: %+v %v", reg, err)
	}
	reg, err = loadFiles(map[string]string{"catalogs/items.yaml": cat + "form:\n  layout:\n    - {group: G, items: [{field: title, view: input}]}\n"})
	if err != nil {
		t.Fatal(err)
	}
	if n := reg.NeededPlatform; n.Version != "0.55.0" || n.Key != "view" || n.File != "catalogs/items.yaml" {
		t.Errorf("view: %+v", n)
	}
}

// Kalit emas, skriptdagi yangi nom ham versiya talab qiladi: eski platformada u faqat işlayotganda yiqilardi.
func TestLoad_NeededPlatform_ScriptNames(t *testing.T) {
	cat := "kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n"
	proc := func(script string) string {
		return "kind: processor\nname: Job\nscript_inline: |\n  " + script + "\n"
	}
	for _, c := range []struct {
		name, file, body, want string
	}{
		{"skript", "processors/job.yaml", proc(`log(string(len(query.privileged.find("Catalog.Items", {}))))`), "0.61.0"},
		{"boşliq bilan", "processors/job.yaml", proc(`log(string(len(query . privileged.find("Catalog.Items", {}))))`), "0.61.0"},
		{"izohda", "processors/job.yaml", proc(`log("x") // query.privileged kerak emas`), "0.6.2"},
		{"matnda", "processors/job.yaml", proc(`log("query.privileged")`), "0.6.2"},
		{"modul", "modules/util.tengo", "export { n: func(query) { return len(query.privileged.find(\"Catalog.Items\", {})) } }\n", "0.61.0"},
	} {
		reg, err := loadFiles(map[string]string{"catalogs/items.yaml": cat, c.file: c.body})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		n := reg.NeededPlatform
		if c.want == "0.61.0" && (n.Version != c.want || n.Key != "query.privileged" || n.File != c.file) {
			t.Errorf("%s: %+v", c.name, n)
		}
		if c.want != "0.61.0" && n.Key == "query.privileged" {
			t.Errorf("%s: skriptda işlatilmagan: %+v", c.name, n)
		}
	}
}

// Bot tili nomlari (O124): eski platformada message.lang yöq va skript işlayotganda yiqiladi. message.from.language esa eski nom.
func TestLoad_NeededPlatform_BotLanguage(t *testing.T) {
	for script, want := range map[string]string{
		`reply({ru: "a"}[message.lang])`:                          "0.70.0",
		`for l in message.lang_buttons { log(l[0]) }`:             "0.70.0",
		`if len(message.languages) > 1 { log("x") }`:              "0.70.0",
		`log(message.from.language)`:                              "0.6.2",
		`reply("message.lang") // message.lang hali işlatilmagan`: "0.6.2",
		// Codex T8: indeks bilan yozilgani, `languages` siz köp tilli xabar va boşqa narsaga berilgan "message" nomi.
		`reply({ru: "a"}[message["lang"]])`:                              "0.70.0",
		`telegram.send("staff", "1", {text: {"uz-Cyrl": "а", ru: "b"}})`: "0.70.0",
		`p := {contact_button: {ru: "b"}}; reply(p)`:                     "0.70.0",
		`telegram.send("staff", "1", {text: "a"}); log("text: {")`:       "0.6.2",
		`m := {text: {ru: "a"}}; log(string(m))`:                         "0.6.2",
		`message := {lang: "ru"}; log(message.lang)`:                     "0.6.2",
		"log(`message[\"lang\"]`)":                                       "0.6.2",
	} {
		reg, err := loadFiles(map[string]string{"processors/job.yaml": "kind: processor\nname: Job\nscript_inline: |\n  " + script + "\n"})
		if err != nil {
			t.Fatalf("%s: %v", script, err)
		}
		if n := reg.NeededPlatform; (n.Version == "0.70.0") != (want == "0.70.0") {
			t.Errorf("%s: %+v, kutilgan %s", script, n, want)
		}
	}
}

// Köp tilli xabar (Q2): eski platformada reject({...}) "msg matn bölişi kerak" degan xato beradi.
func TestLoad_NeededPlatform_MessageLangs(t *testing.T) {
	for script, want := range map[string]bool{
		`reject({ru: "a", en: "b"})`:          true,
		`user_message( {ru: "a"})`:            true,
		`reject("a {b}")`:                     false,
		`log("x") // reject({ru: "a"}) keyin`: false,
	} {
		reg, err := loadFiles(map[string]string{"processors/job.yaml": "kind: processor\nname: Job\nscript_inline: |\n  " + script + "\n"})
		if err != nil {
			t.Fatalf("%s: %v", script, err)
		}
		if n := reg.NeededPlatform; (n.Version == "0.71.0") != want {
			t.Errorf("%s: %+v, kutilgan %v", script, n, want)
		}
	}
}

// Faqat skript kalitlari tekşiriladi (2026-12-28, Codex topilmasi): tarjima yoki izohdagi "query.privileged" sözi
// konfiguratsiyaga keraksiz 0.61.0 talabini qöyardi. Har skript kaliti esa avvalgidek körinadi.
func TestLoad_NeededPlatform_ScriptKeysOnly(t *testing.T) {
	const name = "query.privileged"
	call := `x := len(query.privileged.find("Catalog.Items", {}))`
	cat := "kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n"
	doc := "kind: document\nname: Sale\nheader:\n  - {name: note, type: string, length: 50}\n"
	for label, c := range map[string]struct {
		files map[string]string
		used  bool
	}{
		"tarjima":       {map[string]string{"catalogs/items.yaml": cat + "synonyms: {en: \"" + name + "\"}\n"}, false},
		"maydon nomi":   {map[string]string{"catalogs/items.yaml": strings.Replace(cat, "length: 50", "length: 50, synonyms: {en: \""+name+"\"}", 1)}, false},
		"fayl yöli":     {map[string]string{"processors/job.yaml": "kind: processor\nname: Job\nscript: scripts/" + name + ".tengo\n", "scripts/" + name + ".tengo": "log(\"x\")\n"}, false},
		"script fayli":  {map[string]string{"processors/job.yaml": "kind: processor\nname: Job\nscript: scripts/job.tengo\n", "scripts/job.tengo": call + "\n"}, true},
		"script_inline": {map[string]string{"documents/sale.yaml": doc + "script_inline: '" + call + "'\n"}, true},
		"before_write":  {map[string]string{"catalogs/items.yaml": cat + "before_write: '" + call + "'\n"}, true},
		"post_question": {map[string]string{"documents/sale.yaml": doc + "post_question: '" + call + "'\n"}, true},
		"on_change":     {map[string]string{"documents/sale.yaml": doc + "on_change: {note: '" + call + "'}\n"}, true},
		"form_commands": {map[string]string{"documents/sale.yaml": doc + "form_commands:\n  - {name: calc, script: '" + call + "'}\n"}, true},
	} {
		if c.files["catalogs/items.yaml"] == "" {
			c.files["catalogs/items.yaml"] = cat
		}
		reg, err := loadFiles(c.files)
		if err != nil {
			t.Errorf("%s: %v", label, err)
			continue
		}
		if n := reg.NeededPlatform; (n.Key == name) != c.used {
			t.Errorf("%s: işlatilgani %v kutilgan: %+v", label, c.used, n)
		}
	}
	for k := range scriptValues {
		if schemaKeys()[k] == "" {
			t.Errorf("scriptValues: %q degan kalit yöq", k)
		}
	}
	for k := range schemaKeys() { // yangi skript kaliti qöşilsa, u ham röyxatga kiradi
		_, key, _ := strings.Cut(k, ".")
		if key == "script_inline" && !scriptValues[k] {
			t.Errorf("scriptValues da yöq: %q", k)
		}
	}
}

// checkSchemaKeys - st ning yaml kalitlari; nomsiz içki struct kaliti "rawApp.backup.every" körinişida yoziladi.
func checkSchemaKeys(t *testing.T, file, owner string, st *ast.StructType) {
	t.Helper()
	for _, fl := range st.Fields.List {
		if fl.Tag == nil {
			continue
		}
		tag, _ := strconv.Unquote(fl.Tag.Value)
		key, _, _ := strings.Cut(reflect.StructTag(tag).Get("yaml"), ",")
		if key == "" || key == "-" {
			continue
		}
		k := owner + "." + key
		if v := schemaKeys()[k]; v == "" {
			t.Errorf("metadata/schema_keys.txt da yöq: qöşing \"%s <kalit çiqadigan IRMOQ versiyasi>\" (%s)", k, file)
		} else if !appVersionRe.MatchString(v) {
			t.Errorf("%s: notöğri versiya %q", k, v)
		}
		inner := fl.Type
		for {
			switch x := inner.(type) {
			case *ast.StarExpr:
				inner = x.X
				continue
			case *ast.ArrayType:
				inner = x.Elt
				continue
			case *ast.MapType:
				inner = x.Value
				continue
			}
			break
		}
		if in, ok := inner.(*ast.StructType); ok {
			checkSchemaKeys(t, file, k, in)
		}
	}
}

// Har xom struct kaliti schema_keys.txt da bölişi şart: yangi kalit qöşgan dasturçi versiyasini yozadi.
func TestSchemaKeys_Complete(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		af, err := parser.ParseFile(token.NewFileSet(), f, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range af.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, sp := range gd.Specs {
				ts, ok := sp.(*ast.TypeSpec)
				if !ok {
					continue
				}
				if st, ok := ts.Type.(*ast.StructType); ok {
					checkSchemaKeys(t, f, ts.Name.Name, st)
				}
			}
		}
	}
}

// Kalit eski, qiymati yangi: 0.59 dagi rol amallarini 0.58 "amali noma'lum" deb rad etadi - maslahat şuni ham köradi.
// Nomsiz içki guruhlar va turli köriniş (matn yoki xarita) dagi kalitlar ham hisobga olinadi.
func TestLoad_NeededPlatformValuesAndNested(t *testing.T) {
	cat := "kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n"
	doc := "kind: document\nname: Sale\nheader:\n  - {name: note, type: string, length: 50}\n"
	role := func(acts string) string {
		return "kind: role\nname: Seller\npermissions:\n  documents: {Sale: [" + acts + "]}\n"
	}
	for name, c := range map[string]struct{ file, body, ver, key string }{
		"post":          {"roles/r.yaml", role("read, write, post"), "0.6.2", ""},
		"create":        {"roles/r.yaml", role("read, create"), "0.45.0", "create"},
		"post_only":     {"roles/r.yaml", role("read, post_only"), "0.59.0", "post_only"},
		"unpost":        {"roles/r.yaml", role("read, unpost"), "0.59.0", "unpost"},
		"edit_posted":   {"roles/r.yaml", role("read, write, edit_posted"), "0.59.0", "edit_posted"},
		"backdate":      {"roles/r.yaml", role("read, backdate"), "0.59.0", "backdate"},
		"system: ai":    {"roles/r.yaml", "kind: role\nname: Seller\npermissions:\n  system: [ai]\n", "0.9.0", "ai"},
		"jurnal ustuni": {"journals/j.yaml", "kind: journal\nname: J\ndocuments: [Sale]\ncolumns:\n  - {name: note, from: {Sale: note}}\n", "0.16.0", "name"},
	} {
		reg, err := loadFiles(map[string]string{"catalogs/items.yaml": cat, "documents/sale.yaml": doc, c.file: c.body})
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if n := reg.NeededPlatform; n.Version != c.ver || (c.key != "" && n.Key != c.key) {
			t.Errorf("%s: %+v, kutilgan %s %s", name, n, c.ver, c.key)
		}
	}
	for k := range nodeShapes {
		if schemaKeys()[k] == "" {
			t.Errorf("nodeShapes: %q degan kalit yöq", k)
		}
	}
}

// `<<` bilan qöşilgan kalit ham işlatilgan kalit (O60): aks holda eski platforma yetarli deb hisoblanardi. Oçiq yozilgan qiymat
// langardagisidan ustun: eskisi almaştirgan yangi qiymat versiya talab qilmaydi.
func TestLoad_NeededPlatform_MergeKeys(t *testing.T) {
	cat := "kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: code, type: string, length: 50}\n"
	doc := "kind: document\nname: Sale\nheader:\n  - {name: note, type: string, length: 50}\n"
	form := func(items string) string { return cat + "form:\n  layout:\n    - group: G\n      items:\n" + items }
	for name, c := range map[string]struct{ file, body, ver, key string }{
		"oçiq":           {"catalogs/items.yaml", form("        - {field: title, view: input}\n"), "0.55.0", "view"},
		"bitta xarita":   {"catalogs/items.yaml", form("        - {field: title, <<: {view: input}}\n"), "0.55.0", "view"},
		"langar":         {"catalogs/items.yaml", form("        - {field: title, <<: &a {view: input}}\n        - {<<: *a, field: code}\n"), "0.55.0", "view"},
		"röyxat":         {"catalogs/items.yaml", form("        - {field: title, <<: [{width: 50}, {view: input}]}\n"), "0.55.0", "view"},
		"içma-iç":        {"catalogs/items.yaml", form("        - {field: title, <<: {<<: {view: input}}}\n"), "0.55.0", "view"},
		"rol xaritasi":   {"roles/r.yaml", "kind: role\nname: Seller\npermissions:\n  documents: {<<: {Sale: [read, post_only]}}\n", "0.59.0", "post_only"},
		"qiymat ustun":   {"roles/r.yaml", "kind: role\nname: Seller\npermissions:\n  documents: {Sale: [read], <<: {Sale: [read, post_only]}}\n", "0.6.2", ""},
		"kalit langar":   {"catalogs/items.yaml", form("        - {field: code, synonyms: {en: &k view}}\n        - {field: title, *k : input}\n"), "0.55.0", "view"},
		"xossa xaritasi": {"reports/r.yaml", "kind: report\nname: R\nsource: Catalog.Items\n<<: {filter_form: {columns: 2}}\n", "0.35.0", ""},
	} {
		files := map[string]string{"catalogs/items.yaml": cat, "documents/sale.yaml": doc}
		files[c.file] = c.body
		reg, err := loadFiles(files)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if n := reg.NeededPlatform; n.Version != c.ver || (c.key != "" && n.Key != c.key) {
			t.Errorf("%s: %+v, kutilgan %s %s", name, n, c.ver, c.key)
		}
	}
	// Özini özi qöşgan langar: xato qaytadi, dastur osilib qolmaydi.
	for _, body := range []string{
		"kind: journal\nname: J\ndocuments: [Sale]\ncolumns:\n  - &a {<<: *a, name: note, from: {Sale: note}}\n",
		"kind: dataset\nname: D\nsource: Document.Sale\nmeasures:\n  n: &a {<<: *a, agg: count}\n",
		"kind: dataset\nname: D\nsource: Document.Sale\nmeasures: &a {<<: *a, n: {agg: count}}\n",
		"kind: dataset\nname: D\nsource: Document.Sale\nmeasures: &a {<<: [*a], n: {agg: count}}\n",
		"kind: report\nname: R\nsource: Document.Sale\ndrill: &a {<<: *a, column: note, open: Report.R}\n",
		"kind: document\nname: S2\nheader:\n  - &a {<<: *a, name: note, type: string, length: 50}\n",
	} {
		if _, err := loadFiles(map[string]string{"documents/sale.yaml": doc, "x/x.yaml": body}); err == nil {
			t.Errorf("aylana langar qabul qilindi:\n%s", body)
		} else {
			t.Log(err)
		}
	}
}

// Rolga yangi amal qöşgan dasturçi uning versiyasini ham yozadi.
func TestSchemaKeys_RoleActions(t *testing.T) {
	for group, acts := range roleActions {
		for _, a := range acts {
			if schemaKeys()["rawRolePerms."+group+"="+a] == "" {
				t.Errorf("metadata/schema_keys.txt da yöq: qöşing \"rawRolePerms.%s=%s <versiya>\"", group, a)
			}
		}
	}
	for _, a := range []string{SystemQuery, SystemAI, SystemBIAuthor, SystemPhoneCalls} {
		if schemaKeys()["rawRolePerms.system="+a] == "" {
			t.Errorf("metadata/schema_keys.txt da yöq: rawRolePerms.system=%s", a)
		}
	}
}

// O171: hujjat indeksidagi sana va jadval qismi maydoni 0.71 ni talab qiladi, maʼlumotnomaning öz `date` rekviziti - yöq.
func TestLoad_NeededPlatform_DocumentIndexes(t *testing.T) {
	cat := "kind: catalog\nname: Items\nattributes:\n  - {name: date, type: timestamp}\nindexes:\n  - {fields: [date]}\n"
	for yml, want := range map[string]bool{
		cat: false,
		indexDoc + "indexes:\n  - {fields: [buyer]}\n":       false,
		indexDoc + "indexes:\n  - {fields: [buyer, date]}\n": true,
		indexDoc + "indexes:\n  - {fields: [rows.item]}\n":   true,
	} {
		reg, err := LoadFS(fstest.MapFS{"x.yaml": &fstest.MapFile{Data: []byte(yml)}}, ".")
		if err != nil {
			t.Fatal(err)
		}
		if n := reg.NeededPlatform; (n.Version == "0.71.0") != want {
			t.Errorf("%s: %+v", yml, n)
		}
	}
}
