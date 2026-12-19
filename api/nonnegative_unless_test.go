package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// `non_negative: {unless: <bool konstanta>}`: dastur sozlamasi yoqilgan bölsa qoldiq manfiy bölişi mumkin
// (masalan "Разрешить отрицательные остатки" kabi). Sozlama öçiq - odatdagi non_negative.
func nonNegativeUnlessFS(def string) fstest.MapFS {
	fs := nonNegativeFS(", non_negative: {unless: allow_negative}")
	fs["constants/main.yaml"] = &fstest.MapFile{Data: []byte("kind: constants\nconstants:\n  - {name: allow_negative, type: bool" + def + "}\n")}
	return fs
}

func TestSQLite_NonNegativeUnless(t *testing.T) {
	for _, def := range []string{"", ", default: true"} {
		reg, err := metadata.LoadFS(nonNegativeUnlessFS(def), ".")
		if err != nil {
			t.Fatal(err)
		}
		runNonNegativeUnless(t, testServerSQLiteReg(t, reg, nil, nil), def != "")
	}
}

func TestIntegration_NonNegativeUnless(t *testing.T) {
	for _, def := range []string{"", ", default: true"} {
		reg, err := metadata.LoadFS(nonNegativeUnlessFS(def), ".")
		if err != nil {
			t.Fatal(err)
		}
		runNonNegativeUnless(t, testServerPostgresReg(t, reg, nil, nil), def != "")
	}
}

func runNonNegativeUnless(t *testing.T, ts *httptest.Server, allowedByDefault bool) {
	api := ts.URL + "/api/v1/"
	resp, b := doJSON(t, http.MethodPost, api+"catalogs/Items", map[string]any{"title": "Daftar"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("item: %d %v", resp.StatusCode, b)
	}
	item := b["id"].(string)
	sell := func(qty, period string) (int, map[string]any) {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, api+"documents/Sale", map[string]any{
			"header": map[string]any{}, "sections": map[string]any{"rows": []map[string]any{{"item": item, "quantity": qty}}},
		})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("Sale: %d %v", resp.StatusCode, b)
		}
		resp, b = doJSON(t, http.MethodPost, api+"documents/Sale/"+b["id"].(string)+"/post", map[string]any{"period": period})
		return resp.StatusCode, b
	}

	if allowedByDefault {
		// Konstanta standart qiymati true, bazada qiymat yozilmagan - tekşiruv öçiq.
		if code, b := sell("3", "2026-03-01T10:00:00Z"); code != http.StatusOK {
			t.Fatalf("standart true: manfiy qoldiqqa sotuv ötişi kerak: %d %v", code, b)
		}
		return
	}
	if code, b := sell("3", "2026-03-01T10:00:00Z"); code != http.StatusUnprocessableEntity || b["code"] != "insufficient_stock" {
		t.Fatalf("sozlama öçiq: sotuv rad etilişi kerak: %d %v", code, b)
	}
	resp, b = doJSON(t, http.MethodGet, api+"constants", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("constants: %d %v", resp.StatusCode, b)
	}
	resp, b = doJSON(t, http.MethodPut, api+"constants", map[string]any{"values": map[string]any{"allow_negative": true}, "version": b["version"]})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("constants PUT: %d %v", resp.StatusCode, b)
	}
	if code, b := sell("3", "2026-03-02T10:00:00Z"); code != http.StatusOK {
		t.Fatalf("sozlama yoqiq: sotuv ötişi kerak: %d %v", code, b)
	}
	resp, b = doJSON(t, http.MethodGet, api+"constants", nil)
	resp, b = doJSON(t, http.MethodPut, api+"constants", map[string]any{"values": map[string]any{"allow_negative": false}, "version": b["version"]})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("constants PUT false: %d %v", resp.StatusCode, b)
	}
	if code, b := sell("1", "2026-03-03T10:00:00Z"); code != http.StatusUnprocessableEntity {
		t.Fatalf("sozlama qayta öçirildi: sotuv rad etilişi kerak: %d %v", code, b)
	}
}
