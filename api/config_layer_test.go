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
	if err := os.MkdirAll(filepath.Join(base, "templates"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "templates", "v.xlsx"), []byte("PK"), 0o644); err != nil {
		t.Fatal(err)
	}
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
	// Yetkazuvçining blanki ham berilmaydi: özi ham, undan yasalgan maket ham.
	if resp, b := doJSON(t, http.MethodGet, cfg+"/assets?path=templates/v.xlsx", nil); resp.StatusCode != http.StatusConflict || b["code"] != "config_protected" {
		t.Fatalf("yopiq asos blanki: %d %v", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodPost, cfg+"/print-layout/catalog/Units", map[string]any{"template": "templates/v.xlsx"}); resp.StatusCode != http.StatusConflict {
		t.Fatalf("yopiq asos blankidan maket: %d %v", resp.StatusCode, b)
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

// B64d: yetkazuvchi yangilanishidagi ziddiyatlar - asos o'zgardi / fayl qo'shdi / olib tashladi.
func TestSQLite_ConfigLayerConflicts(t *testing.T) {
	base := copySchemaToTemp(t)
	writeBase(t, base, "catalogs/extra.yaml", "kind: catalog\nname: Extra\nattributes:\n  - name: title\n    type: string\n    length: 20\n")
	var store storage.Engine
	ts := testServerSQLiteReg(t, mustLoad(t, base), nil, func(s *Server) { s.LayerBase = os.DirFS(base); store = s.Store })
	runConfigLayerConflicts(t, ts, base, &store)
}

func TestIntegration_ConfigLayerConflicts(t *testing.T) {
	base := copySchemaToTemp(t)
	writeBase(t, base, "catalogs/extra.yaml", "kind: catalog\nname: Extra\nattributes:\n  - name: title\n    type: string\n    length: 20\n")
	var store storage.Engine
	ts := testServerPostgresReg(t, mustLoad(t, base), nil, func(s *Server) { s.LayerBase = os.DirFS(base); store = s.Store })
	runConfigLayerConflicts(t, ts, base, &store)
}

func writeBase(t *testing.T, base, rel, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(base, filepath.FromSlash(rel)), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func runConfigLayerConflicts(t *testing.T, ts *httptest.Server, base string, store *storage.Engine) {
	cfg := ts.URL + "/api/v1/configurator"
	put := func(rel, content string) {
		t.Helper()
		if resp, b := doJSON(t, http.MethodPut, cfg+"/file?path="+rel, map[string]any{"content": content}); resp.StatusCode != http.StatusOK {
			t.Fatalf("PUT %s: %d %v", rel, resp.StatusCode, b)
		}
	}
	statuses := func() map[string]string {
		t.Helper()
		_, b := doJSON(t, http.MethodGet, cfg+"/layer", nil)
		out := map[string]string{}
		for _, f := range b["files"].([]any) {
			m := f.(map[string]any)
			out[m["path"].(string)] = m["status"].(string) + "/" + func() string { r, _ := m["reason"].(string); return r }()
		}
		return out
	}
	units, _ := os.ReadFile(filepath.Join(base, "catalogs", "units.yaml"))
	extra, _ := os.ReadFile(filepath.Join(base, "catalogs", "extra.yaml"))
	mineUnits := string(units) + "  - name: short\n    type: string\n    length: 10\n"
	put("catalogs/units.yaml", mineUnits)
	put("catalogs/extra.yaml", string(extra)+"  - name: note\n    type: string\n    length: 30\n")
	if resp, _ := doJSON(t, http.MethodPost, cfg+"/catalogs", map[string]any{"name": "Brands"}); resp.StatusCode != http.StatusCreated {
		t.Fatal("yangi Catalog")
	}
	if got := statuses(); got["catalogs/units.yaml"] != "changed/" || got["catalogs/Brands.yaml"] != "new/" || got["catalogs/extra.yaml"] != "changed/" {
		t.Fatalf("ziddiyatsiz holat: %v", got)
	}

	// Yetkazuvchining yangi asosi: units o'zgardi, Brands qo'shildi, extra olib tashlandi.
	writeBase(t, base, "catalogs/units.yaml", string(units)+"  - name: code\n    type: string\n    length: 5\n")
	writeBase(t, base, "catalogs/Brands.yaml", "kind: catalog\nname: Brands\nattributes:\n  - name: title\n    type: string\n    length: 99\n")
	if err := os.Remove(filepath.Join(base, "catalogs", "extra.yaml")); err != nil {
		t.Fatal(err)
	}
	got := statuses()
	if got["catalogs/units.yaml"] != "conflict/vendor_changed" || got["catalogs/Brands.yaml"] != "conflict/vendor_added" || got["catalogs/extra.yaml"] != "conflict/vendor_removed" {
		t.Fatalf("ziddiyatlar: %v", got)
	}
	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	if n := meta["config_layer"].(map[string]any)["conflicts"]; n != float64(3) {
		t.Fatalf("/metadata ziddiyatlar soni: %v", n)
	}
	_, d := doJSON(t, http.MethodGet, cfg+"/layer/diff?path=catalogs/units.yaml", nil)
	if diff, _ := d["diff"].(string); !strings.Contains(diff, "short") || !strings.Contains(diff, "code") {
		t.Fatalf("farq (asos -> qatlam): %v", d)
	}

	resolve := func(rel, keep string, want int) map[string]any {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, cfg+"/layer/resolve", map[string]any{"path": rel, "keep": keep})
		if resp.StatusCode != want {
			t.Fatalf("resolve %s %s: %d %v", rel, keep, resp.StatusCode, b)
		}
		return b
	}
	// "meniki": nusxa qoladi, ziddiyat yopiladi.
	resolve("catalogs/units.yaml", "mine", http.StatusOK)
	// "yetkazuvchiniki": nusxa o'chadi, asos fayli ishlaydi.
	resolve("catalogs/Brands.yaml", "vendor", http.StatusOK)
	// Olib tashlangan asos: "meniki" - fayl qatlamning o'z fayliga aylanadi.
	if b := resolve("catalogs/extra.yaml", "mine", http.StatusOK); b["status"] != "new" {
		t.Fatalf("olib tashlangan asos + meniki: %v", b)
	}
	got = statuses()
	if got["catalogs/units.yaml"] != "changed/" || got["catalogs/extra.yaml"] != "new/" {
		t.Fatalf("yopilgandan keyin: %v", got)
	}
	if _, ok := got["catalogs/Brands.yaml"]; ok {
		t.Fatal("yetkazuvchi varianti tanlangan fayl qatlamda qolmasligi kerak")
	}
	if f := layerRows(t, *store)["catalogs/units.yaml"]; string(f.Content) != mineUnits {
		t.Fatal("meniki: mijoz nusxasi o'zgarmasligi kerak")
	}
	resolve("catalogs/units.yaml", "both", http.StatusBadRequest)
	resolve("catalogs/yoq.yaml", "mine", http.StatusNotFound)
	if resp, b := doJSON(t, http.MethodPost, cfg+"/reload", nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("reload: %d %v", resp.StatusCode, b)
	}
}
