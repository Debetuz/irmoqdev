package api

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// search_fields (2026-12-17): qidiruv aynan e'lon qilingan maydonlar böyiça, tabel qismi qatorlari ham;
// bir neçta mos qator hujjatni bir marta beradi; `search_fields: []` - qidiruv öçiq.

func searchFieldsSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	fs := fstest.MapFS{
		"catalogs/clients.yaml": &fstest.MapFile{Data: []byte(`kind: catalog
name: Clients
attributes:
  - {name: title, type: string, length: 100}
  - {name: code, type: string, length: 20}
  - {name: note, type: string, length: 100}
search_fields: [Title, code]
`)},
		"documents/order.yaml": &fstest.MapFile{Data: []byte(`kind: document
name: Order
numbering: {prefix: "ORD-", length: 4, period: none}
header:
  - {name: client, type: string, length: 100}
  - {name: memo, type: string, length: 100}
tabular_sections:
  contacts:
    - {name: value, type: string, length: 100}
    - {name: qty, type: int}
search_fields: [client, contacts.value]
`)},
		"documents/plain.yaml": &fstest.MapFile{Data: []byte(`kind: document
name: Plain
header:
  - {name: title, type: string, length: 100}
search_fields: []
`)},
	}
	reg, err := metadata.LoadFS(fs, ".")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	return reg
}

func TestSQLite_SearchFields(t *testing.T) {
	runSearchFields(t, testServerSQLiteReg(t, searchFieldsSchema(t), fixedNow, nil))
}

func TestIntegration_SearchFields(t *testing.T) {
	runSearchFields(t, testServerPostgresReg(t, searchFieldsSchema(t), fixedNow, nil))
}

func runSearchFields(t *testing.T, ts *httptest.Server) {
	base := ts.URL + "/api/v1"
	mk := func(path string, body map[string]any) string {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, base+path, body)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", path, resp.StatusCode, b)
		}
		return b["id"].(string)
	}
	count := func(path, q string) int {
		t.Helper()
		resp, list := doJSONArray(t, http.MethodGet, base+path+"?q="+url.QueryEscape(q), nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s q=%s: %d", path, q, resp.StatusCode)
		}
		return len(list)
	}

	mk("/catalogs/Clients", map[string]any{"title": "Alfa MChJ", "code": "A-01", "note": "maxfiy izoh"})
	mk("/catalogs/Clients", map[string]any{"title": "Beta", "code": "B-02", "note": "alfa haqida"})
	for q, want := range map[string]int{"alfa": 1, "b-02": 1, "maxfiy": 0, "": 2} {
		if got := count("/catalogs/Clients", q); got != want {
			t.Errorf("Clients q=%q: %d, kutilgan %d", q, got, want)
		}
	}

	row := func(v string) map[string]any { return map[string]any{"value": v, "qty": 1} }
	mk("/documents/Order", map[string]any{"header": map[string]any{"client": "Gamma", "memo": "telefon +998901112233"},
		"sections": map[string]any{"contacts": []map[string]any{row("+998 90 111 22 33"), row("+998 90 111 22 44")}}})
	mk("/documents/Order", map[string]any{"header": map[string]any{"client": "Delta", "memo": "-"},
		"sections": map[string]any{"contacts": []map[string]any{row("info@delta.uz")}}})
	for q, want := range map[string]int{
		"90 111 22": 1, // ikki qator mos, hujjat bir marta
		"DELTA.UZ":  1, // katta-kiçik harf
		"gamma":     1, // sarlavha
		"998901112": 0, // memo qidirilmaydi
		"ORD-0002":  1, // raqam doim qöşiladi
		"yo'q matn": 0,
		"":          2,
	} {
		if got := count("/documents/Order", q); got != want {
			t.Errorf("Order q=%q: %d, kutilgan %d", q, got, want)
		}
	}
	// Sanagiçlar ham şu filtr bilan.
	_, counts := doJSON(t, http.MethodGet, base+"/documents/Order/counts?q="+url.QueryEscape("90 111 22"), nil)
	if counts["total"] != float64(1) {
		t.Errorf("counts: %v", counts)
	}

	mk("/documents/Plain", map[string]any{"header": map[string]any{"title": "x"}})
	if resp, _ := doJSONArray(t, http.MethodGet, base+"/documents/Plain?q=x", nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("search_fields: [] - q 400 kutilgan, olingan %d", resp.StatusCode)
	}
	if got := count("/documents/Plain", ""); got != 1 {
		t.Errorf("Plain bo'ş q: %d", got)
	}

	// /metadata: e'lon qilingan ro'yxat (raqam qöşilgan), e'lonsiz - null.
	_, meta := doJSON(t, http.MethodGet, base+"/metadata", nil)
	for _, d := range meta["documents"].([]any) {
		dm := d.(map[string]any)
		switch dm["name"] {
		case "Order":
			if sf, _ := dm["search_fields"].([]any); len(sf) != 3 || sf[0] != "number" || sf[2] != "contacts.value" {
				t.Errorf("Order.search_fields: %v", dm["search_fields"])
			}
		case "Plain":
			if sf, ok := dm["search_fields"].([]any); !ok || len(sf) != 0 {
				t.Errorf("Plain.search_fields: %v", dm["search_fields"])
			}
		}
	}
}
