package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// B65 (`order_by`) va B66 (`indexes:`) - ikkala backend.

func orderSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/goods.yaml": &fstest.MapFile{Data: []byte(`kind: catalog
name: Goods
attributes:
  - {name: title, type: string, length: 50}
  - {name: sku, type: string, length: 20, optional: true}
  - {name: rank, type: int, optional: true}
  - {name: price, type: decimal, precision: 18, scale: 2}
order_by: [rank, price desc]
indexes:
  - {fields: [sku], unique: true}
  - {fields: [title, rank]}
`)},
		"documents/note.yaml": &fstest.MapFile{Data: []byte(`kind: document
name: Note
header:
  - {name: subject, type: string, length: 50}
order_by: subject desc
`)},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_OrderByAndUnique(t *testing.T) {
	runOrderByAndUnique(t, testServerSQLiteReg(t, orderSchema(t), nil, nil))
}

func TestIntegration_OrderByAndUnique(t *testing.T) {
	runOrderByAndUnique(t, testServerPostgresReg(t, orderSchema(t), nil, nil))
}

func runOrderByAndUnique(t *testing.T, ts *httptest.Server) {
	base := ts.URL + "/api/v1/catalogs/Goods"
	mk := func(title, sku string, rank any, price string) map[string]any {
		t.Helper()
		body := map[string]any{"title": title, "price": price}
		if sku != "" {
			body["sku"] = sku
		}
		if rank != nil {
			body["rank"] = rank
		}
		resp, got := doJSON(t, http.MethodPost, base, body)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", title, resp.StatusCode, got)
		}
		return got
	}
	// price "9.00" < "10.00" sonli (matn bo'yicha teskari bo'lardi); rank bo'sh - oxirida.
	mk("A", "S1", 2, "9.00")
	mk("B", "", 2, "10.00")
	mk("C", "", nil, "1.00")
	mk("D", "S4", 1, "5.00")
	titles := func(q string) string {
		t.Helper()
		resp, list := doJSONArray(t, http.MethodGet, base+q, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d", q, resp.StatusCode)
		}
		var out []string
		for _, r := range list {
			out = append(out, r["title"].(string))
		}
		return strings.Join(out, "")
	}
	if got := titles(""); got != "DBAC" {
		t.Errorf("standart tartib: %s, kutilgan DBAC", got)
	}
	if got := titles("?order=desc"); got != "ABDC" {
		t.Errorf("teskari (bo'shlar baribir oxirida): %s, kutilgan ABDC", got)
	}
	// Foydalanuvchi ustuni standart tartibdan ustun.
	if got := titles("?sort=title"); got != "ABCD" {
		t.Errorf("sort=title: %s", got)
	}
	// Sahifalash standart tartibda barqaror.
	if got := titles("?limit=2") + titles("?limit=2&offset=2"); got != "DBAC" {
		t.Errorf("sahifalar: %s", got)
	}

	// Noyoblik: bo'sh sku takrorlanishi mumkin (B va C), berilgani - yo'q.
	resp, body := doJSON(t, http.MethodPost, base, map[string]any{"title": "E", "sku": "S1", "price": "1.00"})
	if resp.StatusCode != http.StatusConflict || body["code"] != "unique_violation" {
		t.Fatalf("takror sku: %d %v", resp.StatusCode, body)
	}
	u, _ := body["unique"].(map[string]any)
	if u == nil || len(u["fields"].([]any)) != 1 || u["fields"].([]any)[0] != "sku" || !strings.Contains(u["values"].([]any)[0].(string), "S1") {
		t.Fatalf("takror tafsiloti: %v", body)
	}
	// Tahrirlashda ham.
	d := mk("F", "", nil, "2.00")
	resp, body = doJSON(t, http.MethodPut, base+"/"+d["id"].(string), map[string]any{"title": "F", "sku": "S4", "price": "2.00", "version": 1})
	if resp.StatusCode != http.StatusConflict || body["code"] != "unique_violation" {
		t.Fatalf("tahrirda takror: %d %v", resp.StatusCode, body)
	}

	// Hujjat tartibi (order_by: subject desc) - raqamsiz hujjatda ham.
	notes := ts.URL + "/api/v1/documents/Note"
	for _, s := range []string{"alfa", "Charli", "bravo"} {
		if resp, got := doJSON(t, http.MethodPost, notes, map[string]any{"header": map[string]any{"subject": s}, "sections": map[string]any{}}); resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", s, resp.StatusCode, got)
		}
	}
	_, list := doJSONArray(t, http.MethodGet, notes, nil)
	var subj []string
	for _, r := range list {
		subj = append(subj, r["subject"].(string))
	}
	if strings.Join(subj, ",") != "Charli,bravo,alfa" {
		t.Errorf("hujjat tartibi: %v", subj)
	}
	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	if !strings.Contains(jsonText(meta["documents"]), "subject") {
		t.Errorf("metadata order_by: %v", meta["documents"])
	}
}

// Konfigurator "▶": takrorlar bo'lsa noyoblik qo'shilgan sxema qabul qilinmaydi, joriy sxema ishlayveradi.
func TestSQLite_ReloadUniqueWithDuplicates(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	cfg := ts.URL + "/api/v1/configurator"
	for i := 0; i < 2; i++ {
		if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"}); resp.StatusCode != http.StatusCreated {
			t.Fatalf("%d %v", resp.StatusCode, b)
		}
	}
	path := filepath.Join(dir, "catalogs", "units.yaml")
	orig, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	changed := string(orig) + "indexes:\n  - {fields: [title], unique: true}\n"
	if resp, b := doJSON(t, http.MethodPut, cfg+"/file?path=catalogs/units.yaml", map[string]any{"content": changed}); resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT: %d %v", resp.StatusCode, b)
	}
	resp, b := doJSON(t, http.MethodPost, cfg+"/reload", nil)
	if resp.StatusCode != http.StatusConflict || !strings.Contains(b["error"].(string), "dona (2 ta)") {
		t.Fatalf("reload rad etilishi kerak: %d %v", resp.StatusCode, b)
	}
	if resp, _ := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"}); resp.StatusCode != http.StatusCreated {
		t.Fatalf("joriy sxema o'zgarmagan bo'lishi kerak: %d", resp.StatusCode)
	}
}
