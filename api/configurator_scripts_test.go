package api

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/Debetuz/irmoqdev/internal/schemacheck"
)

func slotOf(t *testing.T, body map[string]any, path string) map[string]any {
	t.Helper()
	for _, x := range body["slots"].([]any) {
		m := x.(map[string]any)
		if pathOf(m) == path {
			return m
		}
	}
	return nil
}

func pathOf(slot map[string]any) string {
	var out []string
	for _, p := range slot["path"].([]any) {
		out = append(out, p.(string))
	}
	return strings.Join(out, "/")
}

func change(old, code string, path ...string) map[string]any {
	return map[string]any{"path": path, "old": old, "code": code}
}

// Hamma skript joyi bitta röyxatda, saqlaş faqat skript qatorlariga tegadi (O104).
func TestConfiguratorScripts(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	file := filepath.Join(dir, "documents", "sale.yaml")
	orig, _ := os.ReadFile(file)
	src := regexp.MustCompile(`(?m)^(form_commands|on_change|on_open):.*\n(?:[ -].*\n|\n)*`).ReplaceAllString(strings.ReplaceAll(string(orig), "\r\n", "\n"), "")
	src = strings.TrimRight(src, "\n") + "\n\n# izoh: buyruqlar\nform_commands:\n  - name: fill   # töldiriş\n    script: |\n      set_header({comment: \"a\"})\n"
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	url := ts.URL + "/api/v1/configurator/scripts/document/Sale"
	resp, body := doJSON(t, http.MethodGet, url, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET: %d %v", resp.StatusCode, body)
	}
	for _, key := range schemacheck.Hooks("document") {
		s := slotOf(t, body, key)
		if key == "script_inline" && s == nil {
			s = slotOf(t, body, "script")
		}
		if s == nil || s["context"] == "" {
			t.Errorf("%s hodisasi röyxatda yöq yoki konteksti nomaʼlum: %v", key, s)
		}
	}
	fill := slotOf(t, body, "form_commands/0/script")
	if fill == nil || fill["title"] != "fill" || fill["context"] != "on_change" || fill["line"].(float64) < 2 {
		t.Fatalf("forma buyruği: %v", fill)
	}
	if b := slotOf(t, body, "based_on/0/script_inline"); b == nil || b["title"] != "Receipt" || b["context"] != "fill" {
		t.Errorf("asos: %v", b)
	}

	put := func(want int, changes ...any) map[string]any {
		t.Helper()
		resp, body := doJSON(t, http.MethodPut, url, map[string]any{"changes": changes})
		if resp.StatusCode != want {
			t.Fatalf("PUT: %d (kutilgan %d) %v", resp.StatusCode, want, body)
		}
		return body
	}
	read := func() string { b, _ := os.ReadFile(file); return string(b) }
	old := fill["code"].(string)
	body = put(http.StatusOK, change(old, "set_header({comment: \"b\"})\r\n", "form_commands", "0", "script"), change("", "x := 1", "on_open"),
		map[string]any{"list": "form_commands", "name": "calc", "code": "y := 2"}, change("", "z := 3", "on_change", "customer"))
	want := strings.Replace(src, "{comment: \"a\"}", "{comment: \"b\"}", 1) + "  - name: calc\n    script: |\n      y := 2\non_open: |\n  x := 1\non_change:\n  customer: |\n    z := 3\n"
	got := read()
	if got != want {
		t.Errorf("izoh va qolgan qatorlar joyida qolişi kerak:\n%s\nkutilgan:\n%s", got, want)
	}
	if c := slotOf(t, body, "form_commands/1/script"); c == nil || c["title"] != "calc" || c["code"] != "y := 2\n" {
		t.Errorf("yangi buyruq javobda: %v", c)
	}
	if c := slotOf(t, body, "on_change/customer"); c == nil || c["code"] != "z := 3\n" {
		t.Errorf("yangi on_change javobda: %v", c)
	}
	if len(body["problems"].([]any)) != 0 {
		t.Errorf("xato kutilmagan: %v", body["problems"])
	}
	// Tengo xatosi saqlaşni töxtatmaydi, lekin qatori bilan qaytadi.
	body = put(http.StatusOK, change("x := 1\n", "x := yoq_nom", "on_open"))
	if ps := body["problems"].([]any); len(ps) != 1 || ps[0].(map[string]any)["line"].(float64) < 5 {
		t.Errorf("skript xatosi: %v", body["problems"])
	}

	// Rad etiladigan holatlarda fayl özgarmaydi, bittasi ötmasa boşqasi ham yozilmaydi.
	before := read()
	put(http.StatusConflict, change("x := yoq_nom", "x := 2", "on_open"), change("eski\n", "x := 1", "before_write"))
	put(http.StatusBadRequest, change("x := yoq_nom", "x := 2", "on_open"), change("y := 2\n", "", "form_commands", "1", "script"))
	put(http.StatusBadRequest, change("Sale", "x := 1", "name"))
	put(http.StatusBadRequest, change("", "x := 1", "on_change", "yoq_maydon"))
	put(http.StatusBadRequest, map[string]any{"list": "header", "name": "x", "code": "y"})
	if read() != before {
		t.Errorf("xatoda fayl eski holida qolişi kerak:\n%s", read())
	}
	// Böş matn hodisani olib taşlaydi.
	body = put(http.StatusOK, change("x := yoq_nom\n", "  \n", "on_open"), change("z := 3\n", "", "on_change", "customer"))
	if strings.Contains(read(), "on_open") || strings.Contains(read(), "on_change") || slotOf(t, body, "on_open")["code"] != "" {
		t.Errorf("böş hodisa olib taşlanişi kerak:\n%s", read())
	}
}

// Skripti alohida faylda bölgan ötkaziş: matn körinadi, bu yerda tahrirlanmaydi.
func TestConfiguratorScripts_File(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	file := filepath.Join(dir, "documents", "sale.yaml")
	raw, _ := os.ReadFile(file)
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	i := mapKey(doc.Content[0], "script_inline")
	if i < 0 {
		t.Fatal("namuna hujjatida script_inline kutilgan edi")
	}
	code := doc.Content[0].Content[i+1].Value
	doc.Content[0].Content[i].Value, doc.Content[0].Content[i+1].Value = "script", "posting/sale.tengo"
	doc.Content[0].Content[i+1].Style = 0
	out, _ := yaml.Marshal(&doc)
	_ = os.MkdirAll(filepath.Join(dir, "posting"), 0o755)
	if os.WriteFile(filepath.Join(dir, "posting", "sale.tengo"), []byte(code), 0o644) != nil || os.WriteFile(file, out, 0o644) != nil {
		t.Fatal("fayl yozilmadi")
	}
	url := ts.URL + "/api/v1/configurator/scripts/document/Sale"
	_, body := doJSON(t, http.MethodGet, url, nil)
	s := slotOf(t, body, "script")
	if s == nil || s["file"] != "posting/sale.tengo" || s["read_only"] != true || s["code"] != code || slotOf(t, body, "script_inline") != nil {
		t.Fatalf("fayldagi skript: %v", s)
	}
	for _, c := range []any{change("", "x := 1", "script_inline"), change("posting/sale.tengo", "x := 1", "script")} {
		if resp, b := doJSON(t, http.MethodPut, url, map[string]any{"changes": []any{c}}); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("rad etilişi kerak: %d %v", resp.StatusCode, b)
		}
	}
}

// Hooks röyxati skriptlar joylaşuvi (schemacheck place) bilan mos: har kalitning konteksti bor.
func TestScriptHooksHaveContext(t *testing.T) {
	for _, kind := range []string{"document", "catalog", "processor", "document_extension"} {
		for _, k := range schemacheck.Hooks(kind) {
			if schemacheck.ScriptContext(schemacheck.Where{Kind: kind, Key: k}) == "" {
				t.Errorf("%s.%s: kontekst yöq", kind, k)
			}
		}
	}
}

// Obyekt moduli (O105): shu vkladkadan yaratiladi va tahrirlanadi, import qilingan joylari körinadi.
func TestConfiguratorScripts_Module(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	url := ts.URL + "/api/v1/configurator/scripts/document/Sale"
	_, body := doJSON(t, http.MethodGet, url, nil)
	m := body["module"].(map[string]any)
	if m["path"] != "modules/sale.tengo" || m["name"] != "sale" || m["exists"] != false || len(m["uses"].([]any)) != 0 {
		t.Fatalf("hali yöq modul: %v", m)
	}
	before, _ := os.ReadFile(filepath.Join(dir, "documents", "sale.yaml"))
	module := func(old, code string) map[string]any { return map[string]any{"module": true, "old": old, "code": code} }
	put := func(want int, changes ...any) map[string]any {
		t.Helper()
		resp, body := doJSON(t, http.MethodPut, url, map[string]any{"changes": changes})
		if resp.StatusCode != want {
			t.Fatalf("PUT: %d (kutilgan %d) %v", resp.StatusCode, want, body)
		}
		return body
	}
	body = put(http.StatusOK, module("", "export { one: func() { return 1 } }"))
	if m = body["module"].(map[string]any); m["exists"] != true || len(body["problems"].([]any)) != 0 {
		t.Fatalf("yaratilgan modul: %v %v", m, body["problems"])
	}
	if now, _ := os.ReadFile(filepath.Join(dir, "documents", "sale.yaml")); string(now) != string(before) {
		t.Error("faqat modul saqlanganda YAML özgarmaydi")
	}
	// Skript va modul birga; import joyi: izoh va satr içidagisi hisobga olinmaydi.
	body = put(http.StatusOK, module(m["code"].(string), "export { two: func() { return 2 } }\n"),
		change("", "// import(\"sale\")\ns := \"import(\\\"sale\\\")\"\nm := import(\"sale\")\nx := m.two()", "on_open"))
	uses := body["module"].(map[string]any)["uses"].([]any)
	if len(uses) != 1 || len(body["problems"].([]any)) != 0 {
		t.Fatalf("import joylari: %v %v", uses, body["problems"])
	}
	u := uses[0].(map[string]any)
	raw, _ := os.ReadFile(filepath.Join(dir, "documents", "sale.yaml"))
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	if u["path"] != "documents/sale.yaml" || u["script"] != "on_open" || !strings.Contains(lines[int(u["line"].(float64))-1], `m := import("sale")`) {
		t.Errorf("import joyi: %v", u)
	}
	// Moduldagi xato qatori bilan qaytadi; eskirgan va böş matn rad etiladi, YAML ham yozilmaydi.
	body = put(http.StatusOK, module("export { two: func() { return 2 } }", "x := yoq_nom\nexport { two: x }"))
	if ps := body["problems"].([]any); len(ps) == 0 || ps[0].(map[string]any)["path"] != "modules/sale.tengo" {
		t.Errorf("modul xatosi: %v", ps)
	}
	put(http.StatusConflict, module("eski", "export 1"), change("", "x := 1", "before_write"))
	put(http.StatusBadRequest, module("x := yoq_nom\nexport { two: x }", " "), change("", "x := 1", "before_write"))
	if now, _ := os.ReadFile(filepath.Join(dir, "documents", "sale.yaml")); string(now) != string(raw) {
		t.Error("rad etilganda YAML özgarmasligi kerak")
	}
}
