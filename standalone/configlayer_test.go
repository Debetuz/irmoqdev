package standalone

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

func doReq(t *testing.T, method, url, body string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(method, url, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	return resp.StatusCode, m
}

// B64: Savdo.exe (standalone) - Konfigurator bazadagi qatlamga yozadi; qayta ishga tushganda sxema =
// asos + qatlam; qatlam buzilsa dastur asos bilan ochiladi va xato administratorga ko'rinadi.
func TestRun_ConfigLayer(t *testing.T) {
	dir := testutil.TempDir(t)
	dbPath := filepath.Join(dir, "app.db")
	base, stop := startApp(t, itemsSchema(false), dbPath)

	layered := "kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 100\n  - name: code\n    id: items-code\n    type: string\n    length: 20\n"
	body, _ := json.Marshal(map[string]string{"content": layered})
	if code, m := doReq(t, http.MethodPut, base+"/api/v1/configurator/file?path=catalogs/items.yaml", string(body)); code != http.StatusOK {
		t.Fatalf("faylni yozish: %d %v", code, m)
	}
	code, m := doReq(t, http.MethodPost, base+"/api/v1/configurator/reload", "")
	if code != http.StatusOK || m["changed"] != true {
		t.Fatalf("reload: %d %v", code, m)
	}
	version := m["version"].(string)
	if code, m := doReq(t, http.MethodPost, base+"/api/v1/catalogs/Items", `{"title":"Noutbuk","code":"N1"}`); code != http.StatusCreated {
		t.Fatalf("yangi maydon bilan yozish: %d %v", code, m)
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	if got := getMeta(t, dbPath, metaSchemaVersion); got != version {
		t.Fatalf("bazadagi sxema versiyasi %q, kutilgan %q (qatlamli)", got, version)
	}

	// Qayta ishga tushish: asos o'zgarmagan, qatlam o'qiladi; versiya mos - yangilash zaxirasi olinmaydi.
	base, stop = startApp(t, itemsSchema(false), dbPath)
	resp, err := http.Get(base + "/api/v1/catalogs/Items")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(raw), `"code":"N1"`) {
		t.Fatalf("qatlamdagi maydon qayta ishga tushgach yo'q: %s", raw)
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	if matches, _ := filepath.Glob(filepath.Join(dir, "*before-update*")); len(matches) != 0 {
		t.Fatalf("versiya mos edi - zaxira kerak emas: %v", matches)
	}

	// Qatlam buzildi (masalan yetkazuvchi yangilanishidan keyin): dastur asos bilan ochiladi.
	eng, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := eng.PutConfigLayerFile(context.Background(), storage.ConfigLayerFile{Path: "catalogs/items.yaml", Content: []byte("kind: catalog\nname: Items\nattributes: [{name: x, type: nonsense}]\n")}); err != nil {
		t.Fatal(err)
	}
	_ = eng.Close()
	// Har oçişda versiya farq qiladi (qatlam yuklanmagan) - lekin töliq zaxira faqat bir marta olinadi (tekşiruv M10,
	// 2026-12-20): avval har işga tuşişda yangi nusxa yozilib, disk töldirilardi.
	for i := 0; i < 2; i++ {
		_, stop = startApp(t, itemsSchema(false), dbPath)
		if err := stop(); err != nil {
			t.Fatal(err)
		}
	}
	if matches, _ := filepath.Glob(filepath.Join(dir, "*before-update*")); len(matches) != 1 {
		t.Fatalf("bir ötiş uçun bitta zaxira kutilgan edi: %v", matches)
	}
	base, stop = startApp(t, itemsSchema(false), dbPath)
	defer func() { _ = stop() }()
	if code, m := doReq(t, http.MethodGet, base+"/api/v1/metadata", ""); code != http.StatusOK || m["config_layer"].(map[string]any)["error"] == "" {
		t.Fatalf("qatlam xatosi /metadata'da ko'rinishi kerak: %d %v", code, m["config_layer"])
	}
	if code, m := doReq(t, http.MethodPost, base+"/api/v1/catalogs/Items", `{"title":"Sichqoncha"}`); code != http.StatusCreated {
		t.Fatalf("asos bilan ishlashi kerak: %d %v", code, m)
	}
}
