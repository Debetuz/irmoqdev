package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Konfigurator kod muharriri (2026-12-26): saqlamasdan tekşiriş, testlar, modullar maʼlumotnomasi, içki Monaco.

func checkServer(t *testing.T, mod func(*Server)) (string, string) {
	t.Helper()
	dir := copySchemaToTemp(t)
	for p, c := range map[string]string{
		"modules/util.tengo": "// Ikki barobar.\nexport { twice: func(a) { return a * 2 } }\n",
		"tests/first.tengo":  "x := 1\n",
	} {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	reg, err := metadata.LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(reg, nil)
	srv.SchemaDir = dir
	if mod != nil {
		mod(srv)
	}
	ts := httptest.NewServer(srv.Routes())
	t.Cleanup(ts.Close)
	return ts.URL + "/api/v1/configurator", dir
}

func TestConfigurator_Check(t *testing.T) {
	base, dir := checkServer(t, nil)
	problems := func(body map[string]any) []any {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, base+"/check", body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("check: %d %v", resp.StatusCode, b)
		}
		return b["problems"].([]any)
	}
	if p := problems(map[string]any{}); len(p) != 0 {
		t.Fatalf("butun sxema toza bölişi kerak: %v", p)
	}
	path := "documents/sale.yaml"
	raw, err := os.ReadFile(filepath.Join(dir, path))
	if err != nil {
		t.Fatal(err)
	}
	// Saqlanmagan matn: xato qatori YAML faylining özida körsatiladi, diskdagi fayl özgarmaydi.
	draft := strings.TrimRight(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") + "\nbefore_write: |\n  a := 1\n  b := no_such_name\n"
	p := problems(map[string]any{"files": []any{map[string]any{"path": path, "content": draft}}})
	if len(p) != 1 {
		t.Fatalf("bitta muammo kutilgandi: %v", p)
	}
	got := p[0].(map[string]any)
	if got["path"] != path || int(got["line"].(float64)) != strings.Count(draft, "\n") || got["name"] != "no_such_name" {
		t.Errorf("joyi notöğri: %v (qatorlar %d)", got, strings.Count(draft, "\n"))
	}
	if after, _ := os.ReadFile(filepath.Join(dir, path)); string(after) != string(raw) {
		t.Error("tekşiriş faylni özgartirdi")
	}
	if p := problems(map[string]any{"script": "a := (1"}); len(p) == 0 || p[0].(map[string]any)["severity"] != "error" {
		t.Errorf("faylsiz skript: %v", p)
	}
	if resp, b := doJSON(t, http.MethodPost, base+"/check", map[string]any{"files": []any{map[string]any{"path": "../x.yaml", "content": ""}}}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("papkadan taşqari yöl: %d %v", resp.StatusCode, b)
	}
}

// C-F6: xossalar oynasidagi skript öz joyi (where) böyiça tekşiriladi.
func TestConfigurator_CheckWhere(t *testing.T) {
	base, _ := checkServer(t, nil)
	problems := func(where map[string]any) []any {
		t.Helper()
		body := map[string]any{"script": "x := catalogs"}
		if where != nil {
			body["where"] = where
		}
		resp, b := doJSON(t, http.MethodPost, base+"/check", body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("check: %d %v", resp.StatusCode, b)
		}
		return b["problems"].([]any)
	}
	p := problems(map[string]any{"kind": "document", "name": "Sale", "key": "script_inline"})
	if len(p) != 1 {
		t.Fatalf("ötkaziş skriptida catalogs - bitta xato: %v", p)
	}
	if got := p[0].(map[string]any); got["severity"] != "error" || got["name"] != "catalogs" || len(got["contexts"].([]any)) != 2 {
		t.Errorf("%v", got)
	}
	if p := problems(map[string]any{"kind": "processor", "name": "P", "key": "script_inline"}); len(p) != 0 {
		t.Errorf("işlovda catalogs bor: %v", p)
	}
	if p := problems(nil); len(p) != 0 {
		t.Errorf("joyi aytilmagan skriptda hamma nomlar qabul qilinadi: %v", p)
	}
}

func TestConfigurator_Tests(t *testing.T) {
	base, _ := checkServer(t, nil)
	if resp, _ := doJSON(t, http.MethodGet, base+"/tests", nil); resp.StatusCode != http.StatusNotImplemented {
		t.Errorf("işga tuşiruvçisiz: 501 kutilgandi, olingani %d", resp.StatusCode)
	}
	var ran string
	base, dir := checkServer(t, func(s *Server) {
		s.RunConfigTest = func(_ context.Context, schemaDir, name string) (any, error) {
			ran = schemaDir + "|" + name
			return map[string]any{"name": name, "ok": true}, nil
		}
	})
	_, b := doJSON(t, http.MethodGet, base+"/tests", nil)
	if l := b["tests"].([]any); len(l) != 1 || l[0] != "first" {
		t.Fatalf("röyxat: %v", b)
	}
	if resp, b := doJSON(t, http.MethodPost, base+"/tests/first/run", nil); resp.StatusCode != http.StatusOK || b["ok"] != true || ran != dir+"|first" {
		t.Errorf("işga tuşiriş: %d %v %q", resp.StatusCode, b, ran)
	}
	ran = ""
	if resp, _ := doJSON(t, http.MethodPost, base+"/tests/nope/run", nil); resp.StatusCode != http.StatusNotFound || ran != "" {
		t.Errorf("yöq test: %d %q", resp.StatusCode, ran)
	}
}

func TestConfigurator_LangRefModules(t *testing.T) {
	base, _ := checkServer(t, nil)
	_, b := doJSON(t, http.MethodGet, base+"/langref", nil)
	m, _ := b["modules"].(map[string]any)["util"].(map[string]any)
	if m == nil || m["path"] != "modules/util.tengo" {
		t.Fatalf("modul: %v", b["modules"])
	}
	if f := m["exports"].([]any)[0].(map[string]any); f["name"] != "twice" || f["func"] != true {
		t.Errorf("eksport: %v", f)
	}
}

func TestUI_MonacoAsset(t *testing.T) {
	ts := httptest.NewServer(NewServer(demoSchema(t), nil).Routes())
	t.Cleanup(ts.Close)
	for p, want := range map[string]int{
		monacoVersion + "/vs/loader.js": 200, "0.0.1/vs/loader.js": 404, monacoVersion + "/vs/yoq.js": 404, monacoVersion + "/LICENSE": 404,
	} {
		resp, err := http.Get(ts.URL + "/ui/monaco/" + p)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("%s: %d, kutilgani %d", p, resp.StatusCode, want)
		}
		if want == 200 && !strings.Contains(resp.Header.Get("Cache-Control"), "immutable") {
			t.Errorf("%s: Cache-Control %q", p, resp.Header.Get("Cache-Control"))
		}
	}
	// HTML dagi manzil arxiv versiyasi bilan bir xil bölişi kerak.
	html, err := uiFiles.ReadFile("ui/configurator.html")
	if err != nil || !strings.Contains(string(html), "/ui/monaco/"+monacoVersion+"/vs/") {
		t.Errorf("configurator.html Monaco %s ni ulamaydi (%v)", monacoVersion, err)
	}
}
