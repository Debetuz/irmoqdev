package api

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/Debetuz/irmoqdev/storage"
)

// B64e: qatlam versiyalari tarixi, qaytarish, eksport va import (ikkala baza).
func TestSQLite_ConfigLayerVersions(t *testing.T) {
	base := copySchemaToTemp(t)
	reg := mustLoad(t, base)
	var store storage.Engine
	ts := testServerSQLiteReg(t, reg, nil, func(s *Server) { s.LayerBase = os.DirFS(base); store = s.Store })
	var store2 storage.Engine
	ts2 := testServerSQLiteReg(t, reg, nil, func(s *Server) { s.LayerBase = os.DirFS(base); store2 = s.Store })
	runConfigLayerVersions(t, ts, ts2, base, &store, &store2)
}

func TestIntegration_ConfigLayerVersions(t *testing.T) {
	base := copySchemaToTemp(t)
	reg := mustLoad(t, base)
	var store storage.Engine
	ts := testServerPostgresReg(t, reg, nil, func(s *Server) { s.LayerBase = os.DirFS(base); store = s.Store })
	// Ikkinchi baza - SQLite (bitta test PostgreSQL bazasi ikkinchi serverga ulashib bo'lmaydi): eksport
	// backend'dan mustaqil format ekani ham shu bilan tekshiriladi.
	var store2 storage.Engine
	ts2 := testServerSQLiteReg(t, reg, nil, func(s *Server) { s.LayerBase = os.DirFS(base); store2 = s.Store })
	runConfigLayerVersions(t, ts, ts2, base, &store, &store2)
}

func rawCall(t *testing.T, method, url, ctype string, body []byte) (int, []byte) {
	t.Helper()
	req, _ := http.NewRequest(method, url, bytes.NewReader(body))
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, b
}

func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for p, c := range files {
		w, err := zw.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(c))
	}
	_ = zw.Close()
	return buf.Bytes()
}

func runConfigLayerVersions(t *testing.T, ts, ts2 *httptest.Server, base string, store, store2 *storage.Engine) {
	cfg := ts.URL + "/api/v1/configurator"
	versions := func() []map[string]any {
		t.Helper()
		_, list := doJSONArray(t, http.MethodGet, cfg+"/versions", nil)
		return list
	}
	units, _ := os.ReadFile(filepath.Join(base, "catalogs", "units.yaml"))
	mine := string(units) + "  - name: short\n    id: units-short\n    type: string\n    length: 10\n"
	if resp, b := doJSON(t, http.MethodPut, cfg+"/file?path=catalogs/units.yaml", map[string]any{"content": mine}); resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT: %d %v", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodPost, cfg+"/reload", nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("reload: %d %v", resp.StatusCode, b)
	}
	v := versions()
	if len(v) != 1 || v[0]["note"] != "▶" || v[0]["files"] != float64(1) {
		t.Fatalf("▶ dan keyin surat: %v", v)
	}
	v1 := v[0]["id"].(string)
	// O'zgarishsiz qo'lda surat - yangi versiya yozilmaydi.
	if resp, b := doJSON(t, http.MethodPost, cfg+"/versions", map[string]any{"note": "qo'lda"}); resp.StatusCode != http.StatusOK || b["id"] != v1 {
		t.Fatalf("o'zgarishsiz surat: %d %v", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodPut, cfg+"/reports/MyReport", map[string]any{"title": "Mening", "source": "Catalog.Units", "columns": []string{"title"}}); resp.StatusCode != http.StatusCreated {
		t.Fatalf("yangi hisobot: %d %v", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodPost, cfg+"/versions", map[string]any{"note": "hisobot"}); resp.StatusCode != http.StatusOK || b["id"] == v1 {
		t.Fatalf("yangi surat: %d %v", resp.StatusCode, b)
	}
	if len(versions()) != 2 {
		t.Fatalf("2 versiya kutilgan: %v", versions())
	}
	_, d := doJSONArray(t, http.MethodGet, cfg+"/versions/"+v1+"/diff", nil)
	if len(d) != 1 || d[0]["path"] != "reports/MyReport.yaml" || d[0]["status"] != "added" {
		t.Fatalf("farq v1 -> joriy: %v", d)
	}

	// Eksport - zip: fayllar va manifest (base_hash bilan).
	code, exported := rawCall(t, http.MethodGet, cfg+"/layer/export", "", nil)
	if code != http.StatusOK {
		t.Fatalf("eksport: %d", code)
	}
	files, manifest, err := readLayerZip(exported)
	if err != nil || len(files) != 2 || string(files["catalogs/units.yaml"]) != mine || manifest["catalogs/units.yaml"] != contentHash(units) || manifest["reports/MyReport.yaml"] != "" {
		t.Fatalf("eksport mazmuni: %v %v %v", files, manifest, err)
	}

	// Qaytarish v1 ga: hisobot yo'qoladi, units nusxasi va base_hash saqlanadi, avvalgi holat tarixda.
	if resp, b := doJSON(t, http.MethodPost, cfg+"/versions/"+v1+"/rollback", nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("rollback: %d %v", resp.StatusCode, b)
	}
	rows := layerRows(t, *store)
	if len(rows) != 1 || rows["catalogs/units.yaml"].BaseHash != contentHash(units) {
		t.Fatalf("qaytarilgan qatlam: %+v", rows)
	}
	if len(versions()) != 2 { // "qaytarishdan oldin" surati oxirgisi bilan bir xil - yangisi yozilmaydi
		t.Fatalf("versiyalar: %v", versions())
	}

	// Import: eksport qilingan arxiv - hisobot qaytadi.
	if code, b := rawCall(t, http.MethodPost, cfg+"/layer/import", "application/zip", exported); code != http.StatusOK {
		t.Fatalf("import: %d %s", code, b)
	}
	if rows := layerRows(t, *store); len(rows) != 2 {
		t.Fatalf("importdan keyin: %+v", rows)
	}
	n := len(versions())
	// Noto'g'ri sxema - hech narsa o'zgarmaydi.
	bad := zipOf(t, map[string]string{"catalogs/units.yaml": "kind: catalog\nname: Units\nattributes: [{name: x, type: nonsense}]\n"})
	if code, b := rawCall(t, http.MethodPost, cfg+"/layer/import", "application/zip", bad); code != http.StatusBadRequest {
		t.Fatalf("noto'g'ri sxema importi: %d %s", code, b)
	}
	evil := zipOf(t, map[string]string{"../evil.yaml": "x: 1\n"})
	if code, b := rawCall(t, http.MethodPost, cfg+"/layer/import", "application/zip", evil); code != http.StatusBadRequest {
		t.Fatalf("yo'l tashqariga: %d %s", code, b)
	}
	if code, _ := rawCall(t, http.MethodPost, cfg+"/layer/import", "application/zip", []byte("zip emas")); code != http.StatusBadRequest {
		t.Fatalf("zip emas: %d", code)
	}
	if rows := layerRows(t, *store); len(rows) != 2 || len(versions()) != n {
		t.Fatalf("rad etilgan import hech narsani o'zgartirmasligi kerak: %+v", rows)
	}

	// Boshqa baza: eksport arxivi bir xil qatlamni (base_hash bilan) beradi.
	if code, b := rawCall(t, http.MethodPost, ts2.URL+"/api/v1/configurator/layer/import", "application/zip", exported); code != http.StatusOK {
		t.Fatalf("ikkinchi bazaga import: %d %s", code, b)
	}
	rows2 := layerRows(t, *store2)
	if len(rows2) != 2 || rows2["catalogs/units.yaml"].BaseHash != contentHash(units) || string(rows2["reports/MyReport.yaml"].Content) != string(files["reports/MyReport.yaml"]) {
		t.Fatalf("ikkinchi baza qatlami: %+v", rows2)
	}
}

// Qulflangan nashr: importda asos fayli rad etiladi.
func TestSQLite_ConfigLayerImportLocked(t *testing.T) {
	base := copySchemaToTemp(t)
	ts := testServerSQLiteReg(t, mustLoad(t, base), nil, func(s *Server) { s.LayerBase = os.DirFS(base); s.LayerLocked = true })
	z := zipOf(t, map[string]string{"catalogs/units.yaml": "kind: catalog\nname: Units\nattributes: [{name: title, type: string, length: 9}]\n"})
	if code, b := rawCall(t, http.MethodPost, ts.URL+"/api/v1/configurator/layer/import", "application/zip", z); code != http.StatusConflict {
		t.Fatalf("qulflangan nashr importi: %d %s", code, b)
	}
}
