package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Dizaynerlar eskirgan nusxani saqlamaydi: boşqa oynada shu qism özgargan bölsa 409, boşqa qism xalaqit bermaydi (O114).
func TestConfigurator_StaleDesigners(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	base := ts.URL + "/api/v1/configurator/"
	call := func(what, method, url string, want int, body map[string]any) map[string]any {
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
	get := func(url string) map[string]any { t.Helper(); return call(url, http.MethodGet, url, http.StatusOK, nil) }
	edit := func(rel, from, to string) {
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
	write := func(rel, text string) {
		t.Helper()
		file := filepath.Join(dir, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(file), 0o755)
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}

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
	edit("roles/seller.yaml", "hidden_fields:\n  documents:\n    Sale: [customer]\n", "")
	call("yaşirin maydonlar eskirgan", http.MethodPut, "roles/Seller", 409, map[string]any{"permissions": perms("read"), "hidden_fields": map[string]any{}, "rev": r["rev"]})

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
	call("tozalaş", http.MethodDelete, "documents/Sale/form", 200, map[string]any{"rev": g["rev"]})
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
