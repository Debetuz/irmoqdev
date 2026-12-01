package standalone

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/api"
	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// B64e: qatlam papkaga chiqariladi (git uchun) va boshqa bazaga yuklanadi; keyingi ishga tushishda baza
// moslashtiriladi.
func TestLayerExportImport(t *testing.T) {
	ctx := context.Background()
	dir := testutil.TempDir(t)
	dbA := filepath.Join(dir, "a.db")
	base, stop := startApp(t, itemsSchema(false), dbA)
	layered := "kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 100\n  - name: code\n    id: items-code\n    type: string\n    length: 20\n"
	body, _ := json.Marshal(map[string]string{"content": layered})
	if code, m := doReq(t, http.MethodPut, base+"/api/v1/configurator/file?path=catalogs/items.yaml", string(body)); code != http.StatusOK {
		t.Fatalf("PUT: %d %v", code, m)
	}
	if code, m := doReq(t, http.MethodPost, base+"/api/v1/configurator/catalogs", `{"name":"Brands"}`); code != http.StatusCreated {
		t.Fatalf("yangi Catalog: %d %v", code, m)
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(dir, "layer")
	if err := os.MkdirAll(filepath.Join(out, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "README.md"), []byte("hamkor izohi"), 0o644); err != nil {
		t.Fatal(err)
	}
	n, err := layerExport(ctx, dbA, out)
	if err != nil || n != 2 {
		t.Fatalf("eksport: %d %v", n, err)
	}
	if b, _ := os.ReadFile(filepath.Join(out, "catalogs", "items.yaml")); string(b) != layered {
		t.Fatalf("eksport qilingan fayl: %q", b)
	}
	var manifest map[string]string
	mb, _ := os.ReadFile(filepath.Join(out, api.LayerManifest))
	if json.Unmarshal(mb, &manifest) != nil || manifest["catalogs/items.yaml"] == "" || manifest["catalogs/Brands.yaml"] != "" {
		t.Fatalf("manifest: %s", mb)
	}

	// Boshqa (yangi) baza: import, keyin ishga tushish - Brands jadvali va code ustuni bor.
	dbB := filepath.Join(dir, "b.db")
	_, stop = startApp(t, itemsSchema(false), dbB)
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	// README.md (hamkor izohi) qatlamga tushmaydi - faqat manifestdagi va sxema fayllari.
	if n, err := layerImport(ctx, itemsSchema(false), dbB, out, false); err != nil || n != 2 {
		t.Fatalf("import: %d %v", n, err)
	}
	base, stop = startApp(t, itemsSchema(false), dbB)
	if code, m := doReq(t, http.MethodPost, base+"/api/v1/catalogs/Items", `{"title":"Noutbuk","code":"N1"}`); code != http.StatusCreated {
		t.Fatalf("import qilingan maydon: %d %v", code, m)
	}
	resp, err := http.Get(base + "/api/v1/catalogs/Brands")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Brands: %d %s", resp.StatusCode, raw)
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}

	// Qayta eksport: qatlamdan olib tashlangan fayl papkadan ham o'chadi, .git ga tegilmaydi.
	eng, err := sqlite.Open(dbA)
	if err != nil {
		t.Fatal(err)
	}
	if err := eng.DeleteConfigLayerFile(ctx, "catalogs/Brands.yaml"); err != nil {
		t.Fatal(err)
	}
	_ = eng.Close()
	if n, err := layerExport(ctx, dbA, out); err != nil || n != 1 {
		t.Fatalf("qayta eksport: %d %v", n, err)
	}
	if _, err := os.Stat(filepath.Join(out, "catalogs", "Brands.yaml")); err == nil {
		t.Fatal("eski eksport fayli qolib ketdi")
	}
	if _, err := os.Stat(filepath.Join(out, ".git")); err != nil {
		t.Fatal(".git o'chirilmasligi kerak edi")
	}

	// Noto'g'ri sxema importi - hech narsa o'zgarmaydi.
	if err := os.WriteFile(filepath.Join(out, "catalogs", "items.yaml"), []byte("kind: catalog\nname: Items\nattributes: [{name: x, type: nonsense}]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := layerImport(ctx, itemsSchema(false), dbB, out, false); err == nil || !strings.Contains(err.Error(), "hech narsa o'zgarmadi") {
		t.Fatalf("noto'g'ri sxema rad etilishi kerak: %v", err)
	}
	if _, err := layerImport(ctx, itemsSchema(false), filepath.Join(dir, "yoq.db"), out, false); err == nil {
		t.Fatal("yo'q baza rad etilishi kerak")
	}
}
