package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// O5 (2026-12-01): optional son/sana/enum/havola maydonlari — bo'sh qiymat NULL bo'lib saqlanadi
// (ma'lumotnoma va hujjat sarlavhasi/qatori), to'ldirilgani odatdagidek.

func optionalSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/c.yaml": &fstest.MapFile{Data: []byte(`kind: catalog
name: Goods
attributes:
  - {name: title, type: string, length: 50}
  - {name: weight, type: decimal, precision: 10, scale: 3, optional: true}
  - {name: shelf, type: int, optional: true}
  - {name: expires, type: timestamp, optional: true}
  - {name: grade, type: enum, values: [a, b], optional: true}
`)},
		"documents/d.yaml": &fstest.MapFile{Data: []byte(`kind: document
name: Note
header:
  - {name: subject, type: string, length: 50}
  - {name: due, type: timestamp, optional: true}
  - {name: budget, type: decimal, precision: 12, scale: 2, optional: true}
tabular_sections:
  lines:
    - {name: good, type: ref, ref: Catalog.Goods}
    - {name: qty, type: decimal, precision: 10, scale: 3, optional: true}
`)},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_OptionalTypes(t *testing.T) {
	reg := optionalSchema(t)
	eng, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "o.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Close() })
	ddl, err := sqlite.GenerateDDL(reg)
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlite.ApplyDDL(context.Background(), eng.DB(), ddl.Statements()); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(NewServer(reg, eng).Routes())
	t.Cleanup(ts.Close)
	runOptionalTypes(t, ts)
}

func TestIntegration_OptionalTypes(t *testing.T) {
	db := testDB(t)
	reg := optionalSchema(t)
	freshSchema(t, db, reg)
	ts := httptest.NewServer(NewServer(reg, postgres.NewEngine(db)).Routes())
	t.Cleanup(ts.Close)
	runOptionalTypes(t, ts)
}

func runOptionalTypes(t *testing.T, ts *httptest.Server) {
	// Bo'sh (berilmagan va "" ) — NULL.
	resp, g := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Goods", map[string]any{"title": "A", "shelf": ""})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("bo'sh: %d %v", resp.StatusCode, g)
	}
	_, got := doJSON(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Goods/"+g["id"].(string), nil)
	for _, k := range []string{"weight", "shelf", "expires", "grade"} {
		if got[k] != nil {
			t.Errorf("%s = %v, kutilgan null", k, got[k])
		}
	}
	// To'ldirilgan.
	resp, g2 := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Goods", map[string]any{"title": "B", "weight": "1.5", "shelf": 7, "expires": "2027-01-01T00:00:00Z", "grade": "b"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("to'la: %d %v", resp.StatusCode, g2)
	}
	_, got = doJSON(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Goods/"+g2["id"].(string), nil)
	if trimDec(got["weight"].(string)) != "1.5" || got["grade"] != "b" || got["shelf"] != float64(7) {
		t.Errorf("to'la = %v", got)
	}
	// Noto'g'ri enum hamon rad etiladi.
	if resp, _ := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Goods", map[string]any{"title": "C", "grade": "z"}); resp.StatusCode == http.StatusCreated {
		t.Error("noto'g'ri enum qabul qilindi")
	}
	// Hujjat: sarlavha va qatorda bo'sh optional.
	resp, d := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Note", map[string]any{
		"header":   map[string]any{"subject": "x", "budget": ""},
		"sections": map[string]any{"lines": []any{map[string]any{"good": g["id"]}, map[string]any{"good": g2["id"], "qty": "2"}}},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("hujjat: %d %v", resp.StatusCode, d)
	}
	_, doc := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/Note/"+d["id"].(string), nil)
	h := doc["header"].(map[string]any)
	if h["due"] != nil || h["budget"] != nil {
		t.Errorf("sarlavha = %v", h)
	}
	lines := doc["sections"].(map[string]any)["lines"].([]any)
	if lines[0].(map[string]any)["qty"] != nil || trimDec(lines[1].(map[string]any)["qty"].(string)) != "2" {
		t.Errorf("qatorlar = %v", lines)
	}
}
