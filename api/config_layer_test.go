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
	"github.com/Debetuz/irmoqdev/storage"
)

// B64: Konfigurator bazadagi qatlam rejimida - asos (dastur ichidagi) fayllar o'zgarmaydi, o'zgarishlar
// irmoq_config_layer jadvaliga yoziladi.
func TestSQLite_ConfigLayer(t *testing.T) {
	base := copySchemaToTemp(t)
	reg := mustLoad(t, base)
	var store storage.Engine
	ts := testServerSQLiteReg(t, reg, nil, func(s *Server) { s.LayerBase = os.DirFS(base); store = s.Store })
	runConfigLayer(t, ts, base, &store)
}

func TestIntegration_ConfigLayer(t *testing.T) {
	base := copySchemaToTemp(t)
	reg := mustLoad(t, base)
	var store storage.Engine
	ts := testServerPostgresReg(t, reg, nil, func(s *Server) { s.LayerBase = os.DirFS(base); store = s.Store })
	runConfigLayer(t, ts, base, &store)
}

func mustLoad(t *testing.T, dir string) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func layerRows(t *testing.T, store storage.Engine) map[string]storage.ConfigLayerFile {
	t.Helper()
	files, err := store.(storage.ConfigLayerStore).ConfigLayerFiles(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return layerFileMap(files)
}

func runConfigLayer(t *testing.T, ts *httptest.Server, base string, store *storage.Engine) {
	cfg := ts.URL + "/api/v1/configurator"
	unitsBefore, err := os.ReadFile(filepath.Join(base, "catalogs", "units.yaml"))
	if err != nil {
		t.Fatal(err)
	}

	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	if meta["configurator"] != true || meta["config_layer"] == nil {
		t.Fatalf("qatlam rejimi /metadata'da: configurator=%v config_layer=%v", meta["configurator"], meta["config_layer"])
	}
	if resp, b := doJSON(t, http.MethodGet, cfg+"/tree", nil); resp.StatusCode != http.StatusOK || len(b["groups"].([]any)) == 0 {
		t.Fatalf("daraxt: %d %v", resp.StatusCode, b)
	}

	// 1. Yangi obyekt - qatlamning o'z fayli (base_hash bo'sh), asos papkasida fayl paydo bo'lmaydi.
	if resp, b := doJSON(t, http.MethodPost, cfg+"/catalogs", map[string]any{"name": "Brands"}); resp.StatusCode != http.StatusCreated {
		t.Fatalf("yangi Catalog: %d %v", resp.StatusCode, b)
	}
	rows := layerRows(t, *store)
	if f, ok := rows["catalogs/Brands.yaml"]; !ok || f.BaseHash != "" {
		t.Fatalf("yangi fayl qatlamda: %+v", rows)
	}
	if _, err := os.Stat(filepath.Join(base, "catalogs", "Brands.yaml")); err == nil {
		t.Fatal("asos papkasiga yozilmasligi kerak edi")
	}

	// 2. Asos faylini o'zgartirish - nusxa qatlamga, asosdagi xeshi bilan; asos o'zgarmaydi.
	changed := string(unitsBefore) + "  - name: short\n    id: units-short\n    type: string\n    length: 10\n"
	if resp, b := doJSON(t, http.MethodPut, cfg+"/file?path=catalogs/units.yaml", map[string]any{"content": changed}); resp.StatusCode != http.StatusOK {
		t.Fatalf("asos faylini o'zgartirish: %d %v", resp.StatusCode, b)
	}
	rows = layerRows(t, *store)
	if f := rows["catalogs/units.yaml"]; f.BaseHash != contentHash(unitsBefore) || string(f.Content) != changed {
		t.Fatalf("asos nusxasi: %+v", f)
	}
	if now, _ := os.ReadFile(filepath.Join(base, "catalogs", "units.yaml")); string(now) != string(unitsBefore) {
		t.Fatal("asos fayli o'zgarmasligi kerak edi")
	}
	if _, b := doJSON(t, http.MethodGet, cfg+"/file?path=catalogs/units.yaml", nil); b["content"] != changed {
		t.Fatalf("fayl qatlamdan o'qilishi kerak: %v", b["content"])
	}

	// 3. Noto'g'ri sxema - qatlam avvalgi holatda qoladi.
	if resp, _ := doJSON(t, http.MethodPut, cfg+"/file?path=catalogs/units.yaml", map[string]any{"content": "kind: catalog\nname: Units\nattributes: [{name: x, type: nonsense}]\n"}); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("noto'g'ri sxema: %d", resp.StatusCode)
	}
	if f := layerRows(t, *store)["catalogs/units.yaml"]; string(f.Content) != changed {
		t.Fatalf("xatodan keyin qatlam qaytarilishi kerak edi: %q", f.Content)
	}

	// 4. "▶": migratsiya (yangi jadval va ustun), yangi reyestr ishlaydi.
	if resp, b := doJSON(t, http.MethodPost, cfg+"/reload", nil); resp.StatusCode != http.StatusOK || b["changed"] != true {
		t.Fatalf("reload: %d %v", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona", "short": "d"}); resp.StatusCode != http.StatusCreated {
		t.Fatalf("yangi maydon bilan yozish: %d %v", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Brands", map[string]any{"title": "Acme"}); resp.StatusCode != http.StatusCreated {
		t.Fatalf("yangi Catalog: %d %v", resp.StatusCode, b)
	}

	// 5. Asos faylini o'chirish taqiqlangan (Ibrohim qarori); qatlamning o'z faylini o'chirish mumkin.
	if resp, b := doJSON(t, http.MethodDelete, cfg+"/reports/ItemPrices", nil); resp.StatusCode != http.StatusConflict || b["code"] != "config_protected" {
		t.Fatalf("asos hisobotini o'chirish: %d %v", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodPut, cfg+"/reports/MyReport", map[string]any{"title": "Mening", "source": "Catalog.Units", "columns": []string{"title"}}); resp.StatusCode != http.StatusCreated {
		t.Fatalf("yangi hisobot: %d %v", resp.StatusCode, b)
	}
	if resp, _ := doJSON(t, http.MethodDelete, cfg+"/reports/MyReport", nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("qatlam hisobotini o'chirish: %d", resp.StatusCode)
	}
	if _, ok := layerRows(t, *store)["reports/MyReport.yaml"]; ok {
		t.Fatal("qatlam hisoboti o'chirilmagan")
	}

	// 6. Asos bilan bir xil mazmun - nusxa qatlamdan olib tashlanadi (yetkazuvchi variantiga qaytish).
	if resp, b := doJSON(t, http.MethodPut, cfg+"/file?path=catalogs/units.yaml", map[string]any{"content": string(unitsBefore)}); resp.StatusCode != http.StatusOK {
		t.Fatalf("asosga qaytarish: %d %v", resp.StatusCode, b)
	}
	if _, ok := layerRows(t, *store)["catalogs/units.yaml"]; ok {
		t.Fatal("asos bilan bir xil fayl qatlamda qolmasligi kerak")
	}
	if strings.Contains(string(unitsBefore), "short") {
		t.Fatal("test shartlari buzilgan")
	}
}

// Qulflangan (pullik) nashr: asos fayllari ochilmaydi va o'zgartirilmaydi, yangi obyekt qo'shiladi.
func TestSQLite_ConfigLayerLocked(t *testing.T) {
	base := copySchemaToTemp(t)
	reg := mustLoad(t, base)
	var store storage.Engine
	ts := testServerSQLiteReg(t, reg, nil, func(s *Server) { s.LayerBase = os.DirFS(base); s.LayerLocked = true; store = s.Store })
	cfg := ts.URL + "/api/v1/configurator"
	if resp, b := doJSON(t, http.MethodGet, cfg+"/file?path=catalogs/units.yaml", nil); resp.StatusCode != http.StatusConflict || b["code"] != "config_protected" {
		t.Fatalf("yopiq asos faylini o'qish: %d %v", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodPut, cfg+"/file?path=catalogs/units.yaml", map[string]any{"content": "kind: catalog\nname: Units\n"}); resp.StatusCode != http.StatusConflict {
		t.Fatalf("yopiq asos faylini yozish: %d %v", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodPost, cfg+"/catalogs", map[string]any{"name": "Brands"}); resp.StatusCode != http.StatusCreated {
		t.Fatalf("yangi obyekt: %d %v", resp.StatusCode, b)
	}
	if _, b := doJSON(t, http.MethodGet, cfg+"/file?path=catalogs/Brands.yaml", nil); !strings.Contains(b["content"].(string), "Brands") {
		t.Fatalf("o'z fayli o'qiladi: %v", b)
	}
	if len(layerRows(t, store)) != 1 {
		t.Fatalf("qatlamda faqat yangi fayl: %v", layerRows(t, store))
	}
}

// Papka rejimida ham, qatlam rejimida ham bo'lmasa - Konfigurator yopiq.
func TestConfigLayer_DisabledWithoutBase(t *testing.T) {
	ts := testServerSQLiteReg(t, demoSchema(t), nil, nil)
	if resp, _ := doJSON(t, http.MethodGet, ts.URL+"/api/v1/configurator/tree", nil); resp.StatusCode != http.StatusNotImplemented {
		t.Fatalf("501 kutilgan: %d", resp.StatusCode)
	}
}
