package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Konfigurator (2026-09-18) — haqiqiy DISK papkasi ustida (SQLite'ga ham,
// Postgres'ga ham muhtoj emas: bu endpoint'lar storage.Engine'ni umuman
// ishlatmaydi, faqat disk + metadata.LoadDir). Server kerak emas — HAR
// DOIM ishlaydi.

// copySchemaToTemp — cmd/irmoqdemo/schema'ning nusxasini yozib bo'ladigan
// vaqtinchalik papkaga ko'chiradi (asl demo sxemaga tegilmaydi).
func copySchemaToTemp(t *testing.T) string {
	t.Helper()
	src := filepath.Join("..", "cmd", "irmoqdemo", "schema")
	dst := testutil.TempDir(t)
	err := filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if strings.HasSuffix(p, ".md") {
			return nil // AGENTS.md — sxema qismi emas, kerak emas
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatalf("sxema nusxalanmadi: %v", err)
	}
	return dst
}

// TestConfigurator_DisabledWithoutSchemaDir — SchemaDir bo'sh (masalan
// `standalone`, go:embed FS'dan yuklangan) holatda configurator endpoint'lari
// 501 qaytaradi. Store — nil: bu handler'lar storage.Engine'ni umuman
// ishlatmaydi (metadata.LoadFS/LoadDir + disk bilan ishlaydi).
func TestConfigurator_DisabledWithoutSchemaDir(t *testing.T) {
	srv := NewServer(demoSchema(t), nil)
	ts := httptest.NewServer(srv.Routes())
	t.Cleanup(ts.Close)

	for _, path := range []string{
		"/api/v1/configurator/tree",
		"/api/v1/configurator/file?path=catalogs/items.yaml",
	} {
		resp, body := doJSON(t, http.MethodGet, ts.URL+path, nil)
		if resp.StatusCode != http.StatusNotImplemented {
			t.Errorf("GET %s: 501 kutilgandi, olingani %d %v", path, resp.StatusCode, body)
		}
	}
	if resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/catalogs", map[string]any{"name": "X"}); resp.StatusCode != http.StatusNotImplemented {
		t.Errorf("POST catalogs: 501 kutilgandi, olingani %d %v", resp.StatusCode, body)
	}
	// GET /configurator sahifasining o'zi (HTML) SchemaDir'siz ham ochiladi.
	resp, err2 := http.Get(ts.URL + "/configurator")
	if err2 != nil || resp.StatusCode != http.StatusOK {
		t.Errorf("GET /configurator: %v, status %v", err2, resp)
	}
}

// testConfiguratorServer — haqiqiy SQLite Engine bilan (2026-09-26'dan beri
// "Play" Catalog/Document DDL o'zgarsa haqiqiy migratsiyani chaqiradi, shuning
// uchun bo'sh Store bilan ishlamaydi). Boshqa configurator endpoint'lari
// (tree, file GET/PUT, forma/hisobot konstruktori) Store'ni ishlatmaydi —
// ular uchun bu haqiqiy Engine zararsiz, faqat qo'shimcha.
func testConfiguratorServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	return testConfiguratorServerWith(t, nil)
}

// testConfiguratorServerWith - mod (nil bo'lmasa) Routes() dan oldin Server'ni sozlaydi.
func testConfiguratorServerWith(t *testing.T, mod func(*Server)) (*httptest.Server, string) {
	t.Helper()
	dir := copySchemaToTemp(t)
	reg, err := metadata.LoadDir(dir)
	if err != nil {
		t.Fatalf("sxema yuklanmadi: %v", err)
	}
	ctx := context.Background()
	dbPath := filepath.Join(testutil.TempDir(t), "configurator.db")
	eng, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	t.Cleanup(func() { _ = eng.Close() })
	ddl, err := sqlite.GenerateDDL(reg)
	if err != nil {
		t.Fatalf("sqlite.GenerateDDL: %v", err)
	}
	if err := sqlite.ApplyDDL(ctx, eng.DB(), ddl.Statements()); err != nil {
		t.Fatalf("sqlite.ApplyDDL: %v", err)
	}
	if err := sqlite.SeedAllChartsOfAccounts(ctx, eng.DB(), reg); err != nil {
		t.Fatalf("sqlite.SeedAllChartsOfAccounts: %v", err)
	}
	if err := eng.ConfigureTotals(reg); err != nil {
		t.Fatalf("ConfigureTotals: %v", err)
	}
	srv := NewServer(reg, eng)
	srv.SchemaDir = dir
	srv.DBPath = dbPath
	if mod != nil {
		mod(srv)
	}
	ts := httptest.NewServer(srv.Routes())
	t.Cleanup(ts.Close)
	return ts, dir
}

func TestConfigurator_Tree(t *testing.T) {
	ts, _ := testConfiguratorServer(t)
	resp, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/configurator/tree", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("tree: %d %v", resp.StatusCode, body)
	}
	groups, _ := body["groups"].([]any)
	if len(groups) == 0 {
		t.Fatal("groups bo'sh")
	}
	found := map[string][]string{}
	for _, g := range groups {
		gm := g.(map[string]any)
		items, _ := gm["items"].([]any)
		names := make([]string, len(items))
		for i, it := range items {
			names[i] = it.(map[string]any)["name"].(string)
		}
		found[gm["kind"].(string)] = names
	}
	if !contains(found["catalog"], "Items") || !contains(found["catalog"], "Units") {
		t.Errorf("catalog guruhida Items/Units yo'q: %v", found["catalog"])
	}
	if !contains(found["document"], "Sale") || !contains(found["document"], "Receipt") {
		t.Errorf("document guruhida Sale/Receipt yo'q: %v", found["document"])
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func TestConfigurator_NewCatalogAndDocument(t *testing.T) {
	ts, dir := testConfiguratorServer(t)

	resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/catalogs", map[string]any{"name": "Suppliers"})
	if resp.StatusCode != http.StatusCreated || body["path"] != "catalogs/Suppliers.yaml" {
		t.Fatalf("catalog yaratish: %d %v", resp.StatusCode, body)
	}
	if _, err := os.Stat(filepath.Join(dir, "catalogs", "Suppliers.yaml")); err != nil {
		t.Errorf("fayl diskda yo'q: %v", err)
	}
	// Yangi sxema HAQIQATAN to'g'ri ekani — qayta LoadDir bilan tasdiqlanadi.
	reg, err := metadata.LoadDir(dir)
	if err != nil {
		t.Fatalf("yozilgan sxema noto'g'ri: %v", err)
	}
	if _, ok := reg.Catalogs["Suppliers"]; !ok {
		t.Error("Suppliers yuklanmagan sxemada yo'q")
	}

	resp, body = doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/documents", map[string]any{"name": "Return"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("document yaratish: %d %v", resp.StatusCode, body)
	}
	if reg, err = metadata.LoadDir(dir); err != nil || reg.Documents["Return"] == nil {
		t.Fatalf("Return yuklanmagan sxemada yo'q: %v", err)
	}

	// Takroriy nom — 409, ikkinchi fayl yozilmaydi/eski buzilmaydi.
	if resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/catalogs", map[string]any{"name": "Suppliers"}); resp.StatusCode != http.StatusConflict {
		t.Errorf("takroriy nom: 409 kutilgandi, olingani %d %v", resp.StatusCode, body)
	}
	for _, bad := range []string{"", "1abc", "has space", "тест"} {
		if resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/catalogs", map[string]any{"name": bad}); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("noto'g'ri nom %q: 400 kutilgandi, olingani %d %v", bad, resp.StatusCode, body)
		}
	}
}

func TestConfigurator_FileGetPutRoundtrip(t *testing.T) {
	ts, _ := testConfiguratorServer(t)

	resp, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/configurator/file?path=catalogs/items.yaml", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET file: %d %v", resp.StatusCode, body)
	}
	content, _ := body["content"].(string)
	if !strings.Contains(content, "kind: catalog") {
		t.Fatalf("kutilmagan mazmun: %q", content)
	}

	// Kichik, TO'G'RI o'zgarish — muvaffaqiyatli yoziladi.
	newContent := content + "\n"
	resp, body = doJSON(t, http.MethodPut, ts.URL+"/api/v1/configurator/file?path=catalogs/items.yaml", map[string]any{"content": newContent})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT file (to'g'ri): %d %v", resp.StatusCode, body)
	}

	// NOTO'G'RI YAML — rad etiladi, ESKI mazmun saqlanadi (bekor qilinadi).
	resp, body = doJSON(t, http.MethodPut, ts.URL+"/api/v1/configurator/file?path=catalogs/items.yaml", map[string]any{"content": "kind: catalog\nname: ]]] broken"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("noto'g'ri YAML: 400 kutilgandi, olingani %d %v", resp.StatusCode, body)
	}
	resp, body = doJSON(t, http.MethodGet, ts.URL+"/api/v1/configurator/file?path=catalogs/items.yaml", nil)
	if resp.StatusCode != http.StatusOK || body["content"] != newContent {
		t.Errorf("bekor qilingandan keyin ham eski (to'g'ri) mazmun saqlanishi kerak edi: %v", body["content"])
	}

	// Mavjud bo'lmagan fayl — 400 (aniq, "topilmadi" xabari bilan).
	if resp, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/configurator/file?path=catalogs/yoq.yaml", nil); resp.StatusCode == http.StatusOK {
		t.Errorf("yo'q fayl 200 qaytarmasligi kerak edi: %v", body)
	}
}

func TestConfigurator_PathTraversalRejected(t *testing.T) {
	ts, _ := testConfiguratorServer(t)
	for _, bad := range []string{
		"../outside.yaml",
		"catalogs/../../outside.yaml",
		"/etc/passwd",
		"catalogs/items.exe",
		"",
	} {
		resp, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/configurator/file?path="+url.QueryEscape(bad), nil)
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("path=%q: 400 kutilgandi, olingani %d %v", bad, resp.StatusCode, body)
		}
	}
}

// Yangi obyekt shablonlari (2026-10-02): task, processor, ПВХ, role — yoziladi, sxema tekshiriladi, daraxtda chiqadi.
func TestConfigurator_NewObjects(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	for _, c := range []struct{ kind, name, folder string }{
		{"task", "Todo", "tasks"}, {"processor", "Hello", "processors"},
		{"chart_of_characteristics", "Props", "charts_of_characteristics"}, {"role", "Viewer", "roles"},
	} {
		resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/objects", map[string]any{"kind": c.kind, "name": c.name})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", c.kind, resp.StatusCode, b)
		}
		if _, err := os.Stat(filepath.Join(dir, c.folder, c.name+".yaml")); err != nil {
			t.Errorf("%s: fayl yo'q: %v", c.kind, err)
		}
		// Takroriy nom — 409.
		if resp, _ := doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/objects", map[string]any{"kind": c.kind, "name": c.name}); resp.StatusCode != http.StatusConflict {
			t.Errorf("%s takroriy: %d", c.kind, resp.StatusCode)
		}
	}
	if resp, _ := doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/objects", map[string]any{"kind": "catalog", "name": "X"}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("shablonsiz kind: %d", resp.StatusCode)
	}
	if resp, _ := doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/objects", map[string]any{"kind": "task", "name": "1bad"}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("noto'g'ri nom: %d", resp.StatusCode)
	}
}

// HTTP servis shabloni va daraxt guruhi (2026-12-01).
func TestConfigurator_NewHTTPService(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/objects", map[string]any{"kind": "http_service", "name": "Ping"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("yaratish: %d %v", resp.StatusCode, b)
	}
	reg, err := metadata.LoadDir(dir)
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	if h := reg.HTTPServices["Ping"]; h == nil || len(h.Handlers) != 1 || h.Handlers[0].Path != "ping" {
		t.Errorf("servis = %+v", h)
	}
	_, tree := doJSON(t, http.MethodGet, ts.URL+"/api/v1/configurator/tree", nil)
	found := false
	for _, g := range tree["groups"].([]any) {
		if g.(map[string]any)["kind"] == "http_service" {
			found = true
		}
	}
	if !found {
		t.Errorf("daraxtda http_service guruhi yo'q: %v", tree)
	}
}
