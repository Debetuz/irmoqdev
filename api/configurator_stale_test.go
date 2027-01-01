package api

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Eskirgan nusxadan saqlaş boşqa oynaning özgarişini öçirmaydi: fayl, obyekt xossasi va 1C asosi.
func TestConfigurator_StaleSave(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	file := filepath.Join(dir, "documents", "sale.yaml")
	base := ts.URL + "/api/v1/configurator/"
	url := base + "file?path=documents/sale.yaml"
	put := func(what, url string, want int, body map[string]any) map[string]any {
		t.Helper()
		resp, b := doJSON(t, http.MethodPut, url, body)
		if resp.StatusCode != want {
			t.Fatalf("%s: %d (kutilgan %d) %v", what, resp.StatusCode, want, b)
		}
		return b
	}
	_, got := doJSON(t, http.MethodGet, url, nil)
	// Brauzer muharriri BOM va CRLF'ni saqlamaydi: bu farq begona özgariş emas.
	old := strings.ReplaceAll(got["content"].(string), "\r\n", "\n")
	if err := os.WriteFile(file, []byte("\ufeff"+strings.ReplaceAll(old, "\n", "\r\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	put("öz matni", url, http.StatusOK, map[string]any{"old": old, "content": old + "# bir"})
	put("ketma-ket", url, http.StatusOK, map[string]any{"old": old + "# bir", "content": old + "# ikki\n"})
	put("eskirgan", url, http.StatusConflict, map[string]any{"old": old, "content": old + "# uç\n"})
	if b, _ := os.ReadFile(file); !strings.HasSuffix(string(b), "# ikki\n") {
		t.Errorf("boşqa oynaning matni yöqoldi: %q", b[len(b)-30:])
	}
	put("asossiz (skript, eski mijoz)", url, http.StatusOK, map[string]any{"content": old})
	put("yangi fayl", base+"file?path=modules/yangi.tengo", http.StatusOK, map[string]any{"old": "", "content": "export 1\n"})
	put("bor faylni yangidan yaratiş", base+"file?path=modules/yangi.tengo", http.StatusConflict, map[string]any{"old": "", "content": "export 2\n"})

	obj := base + "object/document/Sale"
	_, b := doJSON(t, http.MethodGet, obj, nil)
	props := b["props"].(map[string]any)
	form := func(title string) []any { return []any{map[string]any{"name": "chek", "title": title}} }
	r := put("xossa", obj, http.StatusOK, map[string]any{"set": map[string]any{"print_forms": form("A"), "indexes": nil}, "old": map[string]any{"print_forms": props["print_forms"], "indexes": props["indexes"]}})
	saved := r["props"].(map[string]any)["print_forms"]
	put("eskirgan xossa", obj, http.StatusConflict, map[string]any{"set": map[string]any{"print_forms": form("B")}, "old": map[string]any{"print_forms": props["print_forms"]}})
	put("boşqa kalit özgargani xalaqit bermaydi", obj, http.StatusOK, map[string]any{"set": map[string]any{"interactive_create": false}, "old": map[string]any{"interactive_create": true}})
	put("javobdagi asos bilan", obj, http.StatusOK, map[string]any{"set": map[string]any{"print_forms": form("B")}, "old": map[string]any{"print_forms": saved}})

	// Eski Mac qator oxiri (CR) ham muharrirda almaşadi.
	if !sameText("a\rb\r", "a\nb\n") {
		t.Error("CR begona özgariş deb sanaldi")
	}

	// Bitta 1C ulanişidan ikki hujjat: örni almaşsa skript boşqasiga yozilmaydi.
	raw, _ := os.ReadFile(file)
	entry := func(o string) string {
		return "  - onec: buh\n    object: " + o + "\n    script_inline: |\n      x := 1\n"
	}
	src := string(raw)
	if i := strings.Index(src, "\nbased_on:"); i >= 0 {
		end := i + 1 + strings.Index(src[i+1:], "\n") + 1
		for end < len(src) && (src[end] == ' ' || src[end] == '-' || src[end] == '\n') {
			end += strings.Index(src[end:], "\n") + 1
		}
		src = src[:i+1] + src[end:]
	}
	if err := os.WriteFile(file, []byte(strings.TrimRight(src, "\n")+"\nbased_on:\n"+entry("Document_A")+entry("Document_B")), 0o644); err != nil {
		t.Fatal(err)
	}
	c := change("x := 1\n", "x := 2", "based_on", "0", "script_inline")
	_, b = doJSON(t, http.MethodGet, base+"scripts/document/Sale", nil)
	title := slotOf(t, b, "based_on/1/script_inline")["title"].(string)
	if !strings.Contains(title, "buh") || !strings.Contains(title, "Document_B") {
		t.Errorf("asos nomi ikki hujjatni ajratmaydi: %q", title)
	}
	c["title"] = title
	put("joyi almaşgan asos", base+"scripts/document/Sale", http.StatusConflict, map[string]any{"changes": []any{c}})
}

// Juda katta tana - 413, umumiy "notöğri sörov" emas; sörov tili OpenAPI'da bor va misollari haqiqatan işlaydi.
func TestConfigurator_BigBodyAndQuerySpec(t *testing.T) {
	ts, _ := testConfiguratorServer(t)
	resp, b := doJSON(t, http.MethodPut, ts.URL+"/api/v1/configurator/file?path=documents/sale.yaml", map[string]any{"content": strings.Repeat("#", layerArchiveMax+2<<20)})
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("katta tana: %d %v", resp.StatusCode, b)
	}
	for _, path := range []string{"assets?path=templates/a.png"} {
		r, err := http.Post(ts.URL+"/api/v1/configurator/"+path, "application/octet-stream", bytes.NewReader(make([]byte, maxAssetSize+1)))
		if err != nil {
			t.Fatal(err)
		}
		msg, _ := io.ReadAll(r.Body)
		_ = r.Body.Close()
		if r.StatusCode != http.StatusRequestEntityTooLarge || !strings.Contains(string(msg), "5 MB") {
			t.Errorf("%s: %d %s", path, r.StatusCode, msg)
		}
	}
	_, spec := doJSON(t, http.MethodGet, ts.URL+"/api/v1/openapi.json", nil)
	op, _ := spec["paths"].(map[string]any)["/api/v1/query"].(map[string]any)
	if op == nil {
		t.Fatal("OpenAPI'da /api/v1/query yöq")
	}
	body := op["post"].(map[string]any)["requestBody"].(map[string]any)["content"].(map[string]any)["application/json"].(map[string]any)
	examples := body["examples"].(map[string]any)
	if len(examples) != 3 {
		t.Errorf("misollar: %v", examples)
	}
	for name, x := range examples {
		if strings.Contains(fmt.Sprint(x), "Catalog.") { // maʼlumotnomasiz konfiguratsiyada ham işlasin
			t.Errorf("%s misoli sxemaga boğliq: %v", name, x)
		}
		if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/query", x.(map[string]any)["value"].(map[string]any)); resp.StatusCode != http.StatusOK {
			t.Errorf("%s misoli: %d %v", name, resp.StatusCode, b)
		}
	}
}

// Modul kengaytmasi yuklagiçdagidek har qanday harfda: fayl va uning import nomi öz holida.
func TestConfiguratorScripts_ModuleExt(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	_ = os.MkdirAll(filepath.Join(dir, "modules"), 0o755)
	if err := os.WriteFile(filepath.Join(dir, "modules", "Sale.TENGO"), []byte("export 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/configurator/scripts/document/Sale", nil)
	if m := body["module"].(map[string]any); m["path"] != "modules/Sale.TENGO" || m["name"] != "Sale" || m["exists"] != true {
		t.Errorf("modul: %v", m)
	}
}

// ▶ va BI naşri ham saqlaş navbatida: yarim yozilgan fayllarni öqimaydi.
func TestConfigurator_ReloadQueue(t *testing.T) {
	var srv *Server
	ts, _ := testConfiguratorServerWith(t, func(s *Server) { srv = s })
	for path, want := range map[string]int{"/api/v1/configurator/reload": http.StatusOK, "/api/v1/bi/objects/chart/Yoq/publish": 0} {
		srv.schemaMu.Lock()
		done := make(chan int, 1)
		go func() {
			resp, _ := doJSON(t, http.MethodPost, ts.URL+path, map[string]any{})
			done <- resp.StatusCode
		}()
		select {
		case code := <-done:
			t.Errorf("%s navbatni kutmadi: %d", path, code)
			srv.schemaMu.Unlock()
			continue
		case <-time.After(300 * time.Millisecond):
		}
		srv.schemaMu.Unlock()
		if code := <-done; want != 0 && code != want {
			t.Errorf("%s: %d", path, code)
		}
	}
}
