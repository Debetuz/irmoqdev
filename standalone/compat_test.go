package standalone

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
)

func savdoSchema(t *testing.T) string {
	return filepath.Join("..", "configs", "savdo")
}

// savdoFS - Savdo sxemasi paketlari bilan (0.39: packages: [kassa]) - irmoq pack yiğgan dastur ichidagidek.
func savdoFS(t *testing.T) fs.FS {
	t.Helper()
	all, _, err := metadata.ExpandLayers([]string{savdoSchema(t)})
	if err != nil {
		t.Fatal(err)
	}
	layers := make([]fs.FS, len(all))
	for i, d := range all {
		layers[i] = os.DirFS(d)
	}
	return metadata.NewOverlayFS(layers...)
}

type compatClient struct {
	t   *testing.T
	url string
}

func (c compatClient) do(method, path string, body any) map[string]any {
	c.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.url+path, rd)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		c.t.Fatalf("%s %s: %d %s", method, path, resp.StatusCode, data)
	}
	out := map[string]any{}
	_ = json.Unmarshal(data, &out)
	return out
}

func (c compatClient) list(path string) []map[string]any {
	c.t.Helper()
	resp, err := http.Get(c.url + path)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	var out []map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return out
}

// compatScenario - kirim 10 ta (100.00), sotuv 4 ta: qoldiq 6.
func compatScenario(c compatClient) {
	unit := c.do("POST", "/api/v1/catalogs/Units", map[string]any{"title": "dona"})["id"]
	item := c.do("POST", "/api/v1/catalogs/Items", map[string]any{"title": "Daftar", "sku": "D1", "unit": unit})["id"]
	wh := c.do("POST", "/api/v1/catalogs/Warehouses", map[string]any{"title": "Asosiy"})["id"]
	cp := c.do("POST", "/api/v1/catalogs/Counterparties", map[string]any{"title": "Hamkor", "tin": "100000001"})["id"]
	reg := c.do("POST", "/api/v1/documents/TaxRegimeSetup", map[string]any{"header": map[string]any{"regime": "turnover"}})["id"]
	c.do("POST", fmt.Sprintf("/api/v1/documents/TaxRegimeSetup/%v/post", reg), map[string]any{"period": "2026-01-01T00:00:00Z"})
	p := c.do("POST", "/api/v1/documents/Purchase", map[string]any{"header": map[string]any{"supplier": cp, "warehouse": wh},
		"sections": map[string]any{"rows": []map[string]any{{"item": item, "quantity": "10", "price": "100.00", "amount": "1000.00", "vat_rate": "0", "vat_amount": "0.00"}}}})["id"]
	c.do("POST", fmt.Sprintf("/api/v1/documents/Purchase/%v/post", p), map[string]any{"period": "2026-11-30T10:00:00Z"})
	s := c.do("POST", "/api/v1/documents/Sale", map[string]any{"header": map[string]any{"customer": cp, "warehouse": wh},
		"sections": map[string]any{"rows": []map[string]any{{"item": item, "quantity": "4", "price": "150.00", "amount": "600.00", "vat_rate": "0", "vat_amount": "0.00"}}}})["id"]
	c.do("POST", fmt.Sprintf("/api/v1/documents/Sale/%v/post", s), map[string]any{"period": "2026-11-30T12:00:00Z"})
}

func stockQty(c compatClient) string {
	rows := c.list("/api/v1/registers/Stock/balances")
	if len(rows) != 1 {
		c.t.Fatalf("Stock qoldig'i: %v", rows)
	}
	res, _ := rows[0]["resources"].(map[string]any)
	return fmt.Sprint(res["quantity"])
}

// TestSavdo_NewDatabase - yangi Savdo bazasi: boşlang'iç yozuvlar (asosiy taşkilot, narx turi) tayyor, hujjat ötadi,
// qayta oçilganda ular takrorlanmaydi.
func TestSavdo_NewDatabase(t *testing.T) {
	db := filepath.Join(testutil.TempDir(t), "savdo.db")
	url, stop := startApp(t, savdoFS(t), db)
	compatScenario(compatClient{t, url})
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	url, stop = startApp(t, savdoFS(t), db)
	defer func() { _ = stop() }()
	c := compatClient{t, url}
	if q := stockQty(c); !strings.HasPrefix(q, "6") {
		t.Fatalf("qoldiq %s, kutilgan 6", q)
	}
	values, _ := c.do("GET", "/api/v1/constants", nil)["values"].(map[string]any)
	for constant, catalog := range map[string]string{"main_organization": "Organizations", "main_price_type": "PriceTypes"} {
		if rows := c.list("/api/v1/catalogs/" + catalog); len(rows) != 1 || rows[0]["id"] != values[constant] {
			t.Errorf("%s: %v, konstanta %v", catalog, rows, values[constant])
		}
	}
}
