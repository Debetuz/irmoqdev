package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// Dizaynerlar eskirgan nusxani saqlamaydi: boşqa oynada shu qism özgargan bölsa 409, boşqa qism xalaqit bermaydi (O114).
func TestConfigurator_StaleDesigners(t *testing.T) {
	call, get, edit, write, dir := revHelpers(t)
	// Rol: uç qism alohida.
	write("roles/seller.yaml", "kind: role\nname: Seller\npermissions:\n  documents:\n    Sale: [read]\n")
	perms := func(acts ...any) map[string]any {
		return map[string]any{"documents": map[string]any{"Sale": acts}}
	}
	rev := get("roles/Seller")["rev"]
	r := call("rol", http.MethodPut, "roles/Seller", 200, map[string]any{"permissions": perms("read", "create"), "rev": rev})
	call("rol, eskirgan", http.MethodPut, "roles/Seller", 409, map[string]any{"permissions": perms("read"), "rev": rev})
	edit("roles/seller.yaml", "name: Seller\n", "name: Seller\nhidden_fields:\n  documents:\n    Sale: [customer]\n")
	r = call("faqat ruxsatlar: yaşirin maydonlar özgargani xalaqit bermaydi", http.MethodPut, "roles/Seller", 200, map[string]any{"permissions": perms("read"), "rev": r["rev"]})
	call("rol, asossiz (eski mijoz)", http.MethodPut, "roles/Seller", 200, map[string]any{"permissions": perms("read")})
	call("yaşirin maydonlar eskirgan", http.MethodPut, "roles/Seller", 409, map[string]any{"hidden_fields": map[string]any{}, "rev": rev})

	// Maydonlar.
	f := get("fields/document/Sale")
	r = call("maydonlar", http.MethodPut, "fields/document/Sale", 200, map[string]any{"fields": f["fields"], "rev": f["rev"]})
	fields := f["fields"].([]any)
	more := append(append([]any{}, fields...), map[string]any{"name": "izoh_2", "type": "string", "length": 50})
	r = call("ketma-ket", http.MethodPut, "fields/document/Sale", 200, map[string]any{"fields": more, "rev": r["rev"]})
	call("maydonlar, eskirgan", http.MethodPut, "fields/document/Sale", 409, map[string]any{"fields": fields, "rev": f["rev"]})
	call("bor qismni yangidan yaratiş", http.MethodPut, "fields/document/Sale?section=rows", 409, map[string]any{"fields": fields[:1], "rev": map[string]any{"fields": ""}})

	// Forma: HTML blok dizaynerniki emas, oraliq alohida.
	fm := get("documents/Sale/form")
	name := fields[0].(map[string]any)["name"]
	layout := func(title string) []any {
		return []any{map[string]any{"kind": "label", "text": title}, map[string]any{"kind": "field", "name": name}}
	}
	r = call("forma", http.MethodPut, "documents/Sale/form", 200, map[string]any{"layout": layout("A"), "rev": fm["rev"]})
	call("forma, eskirgan", http.MethodPut, "documents/Sale/form", 409, map[string]any{"layout": layout("B"), "rev": fm["rev"]})
	call("tozalaş, eskirgan", http.MethodDelete, "documents/Sale/form", 409, map[string]any{"rev": fm["rev"]})
	edit("documents/sale.yaml", "label: A", "label: C")
	g := call("faqat oraliq", http.MethodPut, "documents/Sale/form", 200, map[string]any{"gap": 6, "rev": r["rev"]})
	call("oraliq, eskirgan", http.MethodPut, "documents/Sale/form", 409, map[string]any{"gap": 10, "rev": r["rev"]})
	call("tozalaş: oraliq javobi tuzilma belgisini yangilamaydi", http.MethodDelete, "documents/Sale/form", 409, map[string]any{"rev": g["rev"]})
	call("tozalaş", http.MethodDelete, "documents/Sale/form", 200, map[string]any{"rev": get("documents/Sale/form")["rev"]})
	call("tozalaş, tanasiz", http.MethodDelete, "documents/Sale/form", 200, nil)

	// Hisobot: fayl töliq qayta yoziladi.
	src := get("reports/Yangi")
	if src["report"] != nil {
		t.Fatalf("hisobot bor: %v", src["report"])
	}
	rep := func(title string, rev any) map[string]any {
		return map[string]any{"title": title, "query": "SELECT s.number AS n FROM Document.Sale AS s", "rev": rev}
	}
	r = call("yangi hisobot", http.MethodPut, "reports/Yangi", 201, rep("A", src["rev"]))
	call("boşqa oyna ham yaratdi", http.MethodPut, "reports/Yangi", 409, rep("B", src["rev"]))
	r2 := call("hisobot", http.MethodPut, "reports/Yangi", 200, rep("C", r["rev"]))
	call("öçiriş, eskirgan", http.MethodDelete, "reports/Yangi", 409, map[string]any{"rev": r["rev"]})
	if b, _ := os.ReadFile(filepath.Join(dir, "reports", "Yangi.yaml")); strings.Contains(string(b), "rev") || !strings.Contains(string(b), "title: C") {
		t.Errorf("hisobot fayli:\n%s", b)
	}
	if got := get("reports/Yangi")["rev"]; got.(map[string]any)["report"] != r2["rev"].(map[string]any)["report"] {
		t.Errorf("saqlaş javobidagi belgi öqilganiga teng emas: %v %v", got, r2["rev"])
	}
	call("öçirilgan hisobot qayta yaratilmaydi", http.MethodDelete, "reports/Yangi", 204, map[string]any{"rev": r2["rev"]})
	call("öçirilgan hisobot", http.MethodPut, "reports/Yangi", 409, rep("D", r2["rev"]))

	// Sinonim va yordam matni.
	o := get("object/document/Sale")
	syn := func(v string) map[string]any { return map[string]any{"ru": v} }
	call("sinonim", http.MethodPut, "object/document/Sale", 200, map[string]any{"synonyms": syn("Б"), "old": map[string]any{"synonyms": o["synonyms"]}})
	call("sinonim, eskirgan", http.MethodPut, "object/document/Sale", 409, map[string]any{"synonyms": syn("В"), "old": map[string]any{"synonyms": o["synonyms"]}})
	help := "help?key=documents/Sale"
	call("yordam", http.MethodPut, help, 200, map[string]any{"texts": map[string]any{"ru": "bir"}, "old": map[string]any{"ru": ""}})
	call("yordam, ketma-ket", http.MethodPut, help, 200, map[string]any{"texts": map[string]any{"ru": "ikki"}, "old": map[string]any{"ru": "bir"}})
	call("yordam, eskirgan", http.MethodPut, help, 409, map[string]any{"texts": map[string]any{"en": "x", "ru": "uç"}, "old": map[string]any{"en": "", "ru": "bir"}})
	if got := get(help)["texts"].(map[string]any); got["en"] != nil || got["ru"] != "ikki\n" {
		t.Errorf("yordam yarim yozildi: %v", got)
	}
}

// Saqlaş javobi faqat yozilgan qismning belgisini beradi: tegilmagan qism boşqa oynada özgargan bölsa, keyingi saqlaş uni
// öçirmaydi. Teginilmagan qism yuborilmasa saqlanadi (Codex, O114).
func TestConfigurator_PartialSaveKeepsOldRev(t *testing.T) {
	call, get, edit, write, dir := revHelpers(t)
	read := func(rel string) string {
		b, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		return string(b)
	}
	keys := func(what string, b map[string]any, want ...string) {
		t.Helper()
		rev, _ := b["rev"].(map[string]any)
		if len(rev) != len(want) {
			t.Errorf("%s: belgilar %v, kutilgani %v", what, rev, want)
		}
		for _, k := range want {
			if _, ok := rev[k]; !ok {
				t.Errorf("%s: %s belgisi yöq: %v", what, k, rev)
			}
		}
	}

	write("roles/seller.yaml", "kind: role\nname: Seller\npermissions:\n  documents:\n    Sale: [read]\n")
	rev := get("roles/Seller")["rev"]
	keys("ruxsat", call("ruxsat", http.MethodPut, "roles/Seller", 200, map[string]any{"permissions": map[string]any{"documents": map[string]any{"Sale": []any{"read", "create"}}}, "rev": rev}), "permissions")
	keys("yaşirin", call("faqat yaşirin maydon", http.MethodPut, "roles/Seller", 200, map[string]any{"hidden_fields": map[string]any{"documents": map[string]any{"Sale": []any{"customer"}}}, "rev": rev}), "hidden_fields")
	if got := read("roles/seller.yaml"); !strings.Contains(got, "- create") || !strings.Contains(got, "- customer") {
		t.Errorf("yuborilmagan ruxsatlar yöqoldi:\n%s", got)
	}

	// Forma: tuzilma saqlansa oraliq qoladi, oraliq saqlansa tuzilma belgisi berilmaydi.
	fm := get("documents/Sale/form")
	name := get("fields/document/Sale")["fields"].([]any)[0].(map[string]any)["name"]
	layout := []any{map[string]any{"kind": "label", "text": "A"}, map[string]any{"kind": "field", "name": name}}
	keys("oraliq", call("oraliq", http.MethodPut, "documents/Sale/form", 200, map[string]any{"gap": 6, "rev": fm["rev"]}), "gap")
	keys("tuzilma", call("tuzilma", http.MethodPut, "documents/Sale/form", 200, map[string]any{"layout": layout, "keep_gap": true, "rev": fm["rev"]}), "form")
	if got := read("documents/sale.yaml"); !strings.Contains(got, "gap: 6") || !strings.Contains(got, "label: A") {
		t.Errorf("oraliq yöqoldi:\n%s", got)
	}
	call("eski mijoz: gap siz tuzilma oraliqni oladi", http.MethodPut, "documents/Sale/form", 200, map[string]any{"layout": layout})
	if strings.Contains(read("documents/sale.yaml"), "gap: 6") {
		t.Error("yuborilmagan oraliq qolib ketdi")
	}

	// Maydonlar: faqat sinonim; nomi almaşgan maydon id va boşqa sozlamalarini saqlaydi.
	f := get("fields/document/Sale")
	keys("sinonim", call("faqat sinonim", http.MethodPut, "fields/document/Sale", 200, map[string]any{"synonyms": map[string]any{"ru": "П"}, "rev": f["rev"]}), "synonyms")
	if n := len(get("fields/document/Sale")["fields"].([]any)); n != len(f["fields"].([]any)) {
		t.Errorf("maydonlar yöqoldi: %d", n)
	}
	write("catalogs/things.yaml", "kind: catalog\nname: Things\nattributes:\n  - name: title\n    type: string\n    length: 20\n  - {name: note, id: n1, type: string, length: 30, synonyms: {ru: Заметка}} # izoh\n")
	tf := get("fields/catalog/Things")
	list := tf["fields"].([]any)
	note := list[1].(map[string]any)
	note["was"], note["name"] = "note", "remark"
	keys("nom", call("maydon nomi", http.MethodPut, "fields/catalog/Things", 200, map[string]any{"fields": list, "rev": tf["rev"]}), "fields")
	if got := read("catalogs/things.yaml"); !strings.Contains(got, "name: remark") || !strings.Contains(got, "id: n1") || !strings.Contains(got, "Заметка") || strings.Contains(got, "name: note") {
		t.Errorf("maydon nomi almaşganda id yoki sinonim yöqoldi:\n%s", got)
	}

	// Meros (`<<`) bilan kelgan qiymat ham belgiga kiradi.
	write("roles/heir.yaml", "<<:\n  permissions:\n    documents:\n      Sale: [read]\nkind: role\nname: Heir\n")
	h := get("roles/Heir")["rev"]
	edit("roles/heir.yaml", "[read]", "[read, create]")
	call("meros eskirgan", http.MethodPut, "roles/Heir", 409, map[string]any{"permissions": map[string]any{"documents": map[string]any{"Sale": []any{"read"}}}, "rev": h})
}

// Hisobot konstruktori fayldagi özi bilmaydigan kalit va izohlarni saqlaydi, faqat harfi boşqa nom esa ustidan yozmaydi.
func TestConfigurator_ReportKeepsRest(t *testing.T) {
	call, get, _, write, dir := revHelpers(t)
	write("reports/Sales.yaml", "kind: report\nname: Sales\n# izoh\ntitle: A\nquery: SELECT s.number AS n FROM Document.Sale AS s WHERE s.number = &No\nparam_synonyms:\n  No: {ru: Номер}\n")
	g := get("reports/Sales")
	rep := g["report"].(map[string]any)
	rep["title"], rep["rev"] = "B", g["rev"]
	call("sarlavha", http.MethodPut, "reports/Sales", 200, rep)
	b, _ := os.ReadFile(filepath.Join(dir, "reports", "Sales.yaml"))
	if got := string(b); !strings.Contains(got, "title: B") || !strings.Contains(got, "Номер") || !strings.Contains(got, "# izoh") {
		t.Errorf("hisobot fayli:\n%s", got)
	}
	call("boşqa harfli nom, oçiş", http.MethodGet, "reports/sales", 400, nil)
	call("boşqa harfli nom, yoziş", http.MethodPut, "reports/sales", 400, rep)
	if now, _ := os.ReadFile(filepath.Join(dir, "reports", "Sales.yaml")); string(now) != string(b) {
		t.Errorf("Sales ustidan yozildi:\n%s", now)
	}
}

// Daraxtdan öçiriş va umumiy interfeys sozlamalari ham eskirgan holatni yozmaydi.
func TestConfigurator_StaleDeleteAndAppUI(t *testing.T) {
	call, get, edit, write, _ := revHelpers(t)
	write("reports/Sales.yaml", "kind: report\nname: Sales\ntitle: A\nquery: SELECT s.number AS n FROM Document.Sale AS s\n")
	rev := get("objects/report/Sales/usages")["rev"]
	edit("reports/Sales.yaml", "title: A", "title: B")
	call("öçiriş, eskirgan", http.MethodDelete, "objects/report/Sales", 409, map[string]any{"rev": rev})
	call("öçiriş", http.MethodDelete, "objects/report/Sales", 204, map[string]any{"rev": get("objects/report/Sales/usages")["rev"]})

	call("sozlama", http.MethodPut, "app-ui", 200, map[string]any{"form_gap": "6", "old": map[string]any{"form_gap": ""}})
	call("sozlama, eskirgan", http.MethodPut, "app-ui", 409, map[string]any{"form_gap": "10", "old": map[string]any{"form_gap": ""}})
	call("sozlama, ketma-ket", http.MethodPut, "app-ui", 200, map[string]any{"form_gap": "10", "old": map[string]any{"form_gap": "6"}})
	call("sozlama, eski mijoz", http.MethodPut, "app-ui", 200, map[string]any{"form_gap": "6"})
}

type revCall func(what, method, url string, want int, body map[string]any) map[string]any

// revHelpers - Konfigurator serveri va sxema papkasi bilan işlaydigan yordamçilar.
func revHelpers(t *testing.T) (call revCall, get func(url string) map[string]any, edit func(rel, from, to string), write func(rel, text string), dir string) {
	ts, dir := testConfiguratorServer(t)
	base := ts.URL + "/api/v1/configurator/"
	call = func(what, method, url string, want int, body map[string]any) map[string]any {
		t.Helper()
		resp, b := doJSON(t, method, base+url, body)
		if resp.StatusCode != want {
			t.Fatalf("%s: %d (kutilgan %d) %v", what, resp.StatusCode, want, b)
		}
		if want == http.StatusConflict && b["code"] != "stale_state" {
			t.Errorf("%s: kod %v", what, b["code"])
		}
		return b
	}
	get = func(url string) map[string]any { t.Helper(); return call(url, http.MethodGet, url, http.StatusOK, nil) }
	edit = func(rel, from, to string) {
		t.Helper()
		file := filepath.Join(dir, filepath.FromSlash(rel))
		b, err := os.ReadFile(file)
		if err != nil || !strings.Contains(string(b), from) {
			t.Fatalf("%s da %q yöq (%v)", rel, from, err)
		}
		if err := os.WriteFile(file, []byte(strings.Replace(string(b), from, to, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write = func(rel, text string) {
		t.Helper()
		file := filepath.Join(dir, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(file), 0o755)
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return call, get, edit, write, dir
}

// Langar yoki `<<` orqali kelgan qism ham haqiqatan öçadi, özgarganda esa qolgan kalitlari va unga ulangan joylar qoladi.
func TestConfigurator_InheritedParts(t *testing.T) {
	call, get, _, write, dir := revHelpers(t)
	read := func(rel string) string {
		b, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		return string(b)
	}
	has := func(what, text string, want, no []string) {
		t.Helper()
		for _, s := range want {
			if !strings.Contains(text, s) {
				t.Errorf("%s: %q yöq:\n%s", what, s, text)
			}
		}
		for _, s := range no {
			if strings.Contains(text, s) {
				t.Errorf("%s: %q qolib ketdi:\n%s", what, s, text)
			}
		}
	}

	write("roles/heir.yaml", "<<:\n  permissions:\n    documents:\n      Sale: [read]\n  name: Heir\nkind: role\n")
	call("rol", http.MethodPut, "roles/Heir", 200, map[string]any{"permissions": map[string]any{}, "rev": get("roles/Heir")["rev"]})
	has("huquq", read("roles/heir.yaml"), []string{"name: Heir"}, []string{"read", "permissions"})

	write("reports/Sales.yaml", "<<: {title: Meros}\nkind: report\nname: Sales\ntitle: A\nquery: SELECT s.number AS n FROM Document.Sale AS s\n")
	g := get("reports/Sales")
	rep := g["report"].(map[string]any)
	rep["rev"] = g["rev"]
	delete(rep, "title")
	call("hisobot", http.MethodPut, "reports/Sales", 200, rep)
	has("sarlavha", read("reports/Sales.yaml"), nil, []string{"title"})

	const ui = "{theme: blue, density: compact}"
	for _, src := range []string{"kind: app\n<<: {ui: " + ui + "}\n", "kind: app\nui: {<<: " + ui + "}\n"} {
		write("app.yaml", src)
		call("sozlama", http.MethodPut, "app-ui", 200, map[string]any{"theme": "", "old": map[string]any{"theme": "blue"}})
		if v := get("app-ui")["values"].(map[string]any); v["density"] != "compact" || v["theme"] != nil && v["theme"] != "" {
			t.Errorf("app ui: %v\n%s", v, read("app.yaml"))
		}
		call("oxirgi sozlama", http.MethodPut, "app-ui", 200, map[string]any{"density": "", "old": map[string]any{"density": "compact"}})
		has("böş app ui", read("app.yaml"), nil, []string{"compact", "ui:"})
	}

	const head = "kind: document\nname: Things\nheader:\n  - {name: title, type: string, length: 20}\n"
	const form = "{gap: 6, html: [{name: b, template: \"<b>x</b>\"}], groups: [{title: G, fields: [title]}]}"
	shape := func() string { // amaldagi forma: `<<` oçilgan, mahalliy kalit ustun
		var v map[string]any
		_ = yaml.Unmarshal([]byte(read("documents/things.yaml")), &v)
		b, _ := yaml.Marshal(v["form"])
		return string(b)
	}
	for _, src := range []string{head + "<<: {form: " + form + "}\n", head + "form:\n  <<: " + form + "\n"} {
		write("documents/things.yaml", src)
		rev := get("documents/Things/form")["rev"]
		call("oraliq", http.MethodPut, "documents/Things/form", 200, map[string]any{"gap": 10, "rev": rev})
		has("oraliq", shape(), []string{"gap: 10", "title: G", "<b>x</b>"}, nil)
		call("tozalaş", http.MethodDelete, "documents/Things/form", 200, nil)
		has("tozalangan forma", shape(), []string{"<b>x</b>"}, []string{"title: G", "gap"})
	}
	// Özini öz içiga olgan langar serverni aylantirib qöymaydi.
	write("catalogs/loop.yaml", "kind: catalog\nname: Loop\nattributes: &a [*a]\n")
	call("aylanma langar", http.MethodPut, "catalogs/Loop/form", 400, map[string]any{"gap": 10})
}

// Sörovdan parametr olib taşlansa, uning sinonimi ham ketadi; qolganiniki qoladi. Buzuq fayl esa ustidan yozilmaydi.
func TestConfigurator_ReportParams(t *testing.T) {
	call, get, _, write, dir := revHelpers(t)
	write("reports/Sales.yaml", "kind: report\nname: Sales\nquery: SELECT s.number AS n FROM Document.Sale AS s WHERE s.number = &No OR s.number = &Two\nparam_synonyms:\n  No: {ru: Номер}\n  Two: {ru: Второй}\n")
	save := func(query string) string {
		t.Helper()
		g := get("reports/Sales")
		rep := g["report"].(map[string]any)
		rep["query"], rep["rev"] = query, g["rev"]
		call(query, http.MethodPut, "reports/Sales", 200, rep)
		b, _ := os.ReadFile(filepath.Join(dir, "reports", "Sales.yaml"))
		return string(b)
	}
	if got := save("SELECT s.number AS n FROM Document.Sale AS s WHERE s.number = &No"); !strings.Contains(got, "Номер") || strings.Contains(got, "Второй") {
		t.Errorf("bitta parametr:\n%s", got)
	}
	if got := save("SELECT s.number AS n FROM Document.Sale AS s"); strings.Contains(got, "param_synonyms") {
		t.Errorf("parametrsiz sörov:\n%s", got)
	}
	// Kalit havola: amaldagi parametrning sinonimi qoladi.
	write("reports/Sales.yaml", "kind: report\nname: Sales\ntitle: &p Code\nquery: SELECT s.number AS n FROM Document.Sale AS s WHERE s.number = &Code\nparam_synonyms:\n  *p : {ru: Номер}\n")
	if got := save("SELECT s.number AS n, s.id AS i FROM Document.Sale AS s WHERE s.number = &Code"); !strings.Contains(got, "Номер") {
		t.Errorf("kaliti havola bölgan sinonim:\n%s", got)
	}
	const bad = "kind: report\nname: [\n# muhim matn\n"
	write("reports/Bad.yaml", bad)
	call("buzuq fayl", http.MethodPut, "reports/Bad", 400, map[string]any{"query": "SELECT s.number AS n FROM Document.Sale AS s"})
	if b, _ := os.ReadFile(filepath.Join(dir, "reports", "Bad.yaml")); string(b) != bad {
		t.Errorf("buzuq fayl almaşdi:\n%s", b)
	}
}

// Yangi maydon fayldagi şu nomli eski maydonning sozlamalarini olmaydi, bitta tugun ikki maydonga berilmaydi.
func TestConfigurator_NewFieldIsNew(t *testing.T) {
	call, get, _, write, dir := revHelpers(t)
	const src = "kind: catalog\nname: Things\nattributes:\n  - {name: title, type: string, length: 20}\n  - {name: note, id: n1, type: string, length: 30, synonyms: {ru: Заметка}}\n"
	for _, c := range []struct {
		name string
		was  any
	}{{"yangi", ""}, {"eski mijoz", nil}} {
		write("catalogs/things.yaml", src)
		g := get("fields/catalog/Things")
		list := g["fields"].([]any)
		old := list[1].(map[string]any)
		old["was"], old["name"] = "note", "remark"
		fresh := map[string]any{"name": "note", "type": "string", "length": 30}
		if c.was != nil {
			fresh["was"] = c.was
		}
		call(c.name, http.MethodPut, "fields/catalog/Things", 200, map[string]any{"fields": append(list, fresh), "rev": g["rev"]})
		b, _ := os.ReadFile(filepath.Join(dir, "catalogs", "things.yaml"))
		if got := string(b); strings.Count(got, "id: n1") != 1 || strings.Count(got, "Заметка") != 1 || !strings.Contains(got, "name: note") {
			t.Errorf("%s:\n%s", c.name, got)
		}
	}
	// Maydon öçirilib, örniga şu nomli yangisi qöşildi.
	write("catalogs/things.yaml", src)
	list := get("fields/catalog/Things")["fields"].([]any)
	list[1].(map[string]any)["was"] = ""
	call("qayta qöşilgan", http.MethodPut, "fields/catalog/Things", 200, map[string]any{"fields": list})
	if b, _ := os.ReadFile(filepath.Join(dir, "catalogs", "things.yaml")); strings.Contains(string(b), "n1") {
		t.Errorf("öçirilgan maydon sozlamasi qaytdi:\n%s", b)
	}
	call("maydonsiz yangi tabel qismi", http.MethodPut, "fields/document/Sale?section=extra", 400, map[string]any{"fields": []any{}})
}
