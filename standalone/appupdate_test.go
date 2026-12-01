package standalone

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/api"
	"github.com/Debetuz/irmoqdev/internal/testutil"
)

// B50: konfiguratsiyaning yangi relizi (1.0.0 -> 1.1.0) - zaxira, yangilash ishlovchisi, "Что нового";
// keyin eski reliz bilan ochish rad etiladi.
func TestRun_AppUpdate(t *testing.T) {
	items := func(extra string) string {
		return "kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 40}\n" + extra
	}
	v1 := fstest.MapFS{
		"app.yaml":            {Data: []byte("kind: app\nsynonyms: {en: Shop}\nversion: \"1.0.0\"\n")},
		"catalogs/items.yaml": {Data: []byte(items(""))},
	}
	v2 := fstest.MapFS{
		"app.yaml":            {Data: []byte("kind: app\nsynonyms: {en: Shop}\nversion: \"1.1.0\"\n")},
		"catalogs/items.yaml": {Data: []byte(items("  - {name: code, type: string, length: 20, optional: true}\n"))},
		"processors/fill_codes.yaml": {Data: []byte(`kind: processor
name: FillCodes
script_inline: |
  rows := query.run("SELECT i.id AS id FROM Catalog.Items AS i WHERE i.code IS NULL", {})
  for r in rows { catalogs.Items.set(r.id, {code: "C-1"}) }
  log("to'ldirildi")
`)},
		"updates/fill_codes.yaml": {Data: []byte("kind: update_handler\nname: FillCodes\nversion: \"1.1.0\"\nprocessor: FillCodes\n")},
		"releases/1.1.0.md":       {Data: []byte("Yangi: tovar kodi")},
	}
	dir := testutil.TempDir(t)
	dbPath := filepath.Join(dir, "shop.db")

	url, stop := startApp(t, v1, dbPath)
	resp, err := http.Post(url+"/api/v1/catalogs/Items", "application/json", bytes.NewBufferString(`{"title":"Daftar"}`))
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("element: %v %v", resp, err)
	}
	resp.Body.Close()
	if err := stop(); err != nil {
		t.Fatal(err)
	}

	url, stop = startApp(t, v2, dbPath)
	get := func(path string) []byte {
		t.Helper()
		r, err := http.Get(url + path)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return b
	}
	var list []map[string]any
	if err := json.Unmarshal(get("/api/v1/catalogs/Items"), &list); err != nil || len(list) != 1 || list[0]["code"] != "C-1" {
		t.Fatalf("yangilash ishlovchisi bajarilmadi: %v %v", list, err)
	}
	var meta map[string]any
	_ = json.Unmarshal(get("/api/v1/metadata"), &meta)
	wn, _ := meta["whats_new"].([]any)
	if len(wn) != 1 || !strings.Contains(wn[0].(map[string]any)["text"].(string), "tovar kodi") {
		t.Fatalf("whats_new: %v", meta["whats_new"])
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "shop.before-update-*.db")); len(m) != 1 {
		t.Fatalf("yangilashdan oldingi zaxira: %v", m)
	}

	// Qayta ochish - ishlovchi takrorlanmaydi (bajarilgan deb belgilangan).
	url, stop = startApp(t, v2, dbPath)
	_ = stop()

	// Eski reliz (1.0.0) yangi bazani ochmaydi.
	err = Run(context.Background(), v1, Options{Addr: "127.0.0.1:0", DBPath: dbPath, Logf: func(string, ...any) {}})
	if !errors.Is(err, api.ErrAppDowngrade) && !(err != nil && strings.Contains(err.Error(), "yangiroq relizida")) {
		t.Fatalf("eski reliz: %v", err)
	}
}
