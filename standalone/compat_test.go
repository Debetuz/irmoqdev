package standalone

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Moslik sinovi (B51d, 2026-12-01; 1C "Режим совместимости"): oldingi relizlarda yaratilgan mijoz bazalari
// (testdata/compat/*.db) har yangi platformada OCHILISHI va ishlashi shart. Har platforma relizida yangi
// namuna qo'shiladi (IRMOQ_WRITE_COMPAT_FIXTURE=1 bilan), eskilari o'chirilmaydi.
//
//	IRMOQ_WRITE_COMPAT_FIXTURE=1 go test ./standalone -run TestWriteCompatFixture

const compatFixtureName = "savdo-1.4.2-irmoq-0.38.0.db"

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
	p := c.do("POST", "/api/v1/documents/Purchase", map[string]any{"header": map[string]any{"supplier": cp, "warehouse": wh},
		"sections": map[string]any{"rows": []map[string]any{{"item": item, "quantity": "10", "price": "100.00", "amount": "1000.00", "vat_rate": "0", "vat_amount": "0.00"}}}})["id"]
	c.do("POST", fmt.Sprintf("/api/v1/documents/Purchase/%v/post", p), map[string]any{"period": "2026-11-30T10:00:00Z"})
	s := c.do("POST", "/api/v1/documents/Sale", map[string]any{"header": map[string]any{"customer": cp, "warehouse": wh},
		"sections": map[string]any{"rows": []map[string]any{{"item": item, "quantity": "4", "price": "150.00", "amount": "600.00", "vat_rate": "0", "vat_amount": "0.00"}}}})["id"]
	c.do("POST", fmt.Sprintf("/api/v1/documents/Sale/%v/post", s), map[string]any{"period": "2026-11-30T12:00:00Z"})
}

// compatLayerScenario - mijozning o'z o'zgarishi bazadagi qatlamda (B64, IRMOQ 0.12.0 dan): yangi ma'lumotnoma
// Konfigurator orqali, "▶" va yozuv. Keyingi platformalar bunday bazani ham ochishi shart.
func compatLayerScenario(c compatClient) {
	c.do("POST", "/api/v1/configurator/catalogs", map[string]any{"name": "Brands"})
	c.do("POST", "/api/v1/configurator/reload", nil)
	c.do("POST", "/api/v1/catalogs/Brands", map[string]any{"title": "Acme"})
}

func stockQty(c compatClient) string {
	rows := c.list("/api/v1/registers/Stock/balances")
	if len(rows) != 1 {
		c.t.Fatalf("Stock qoldig'i: %v", rows)
	}
	res, _ := rows[0]["resources"].(map[string]any)
	return fmt.Sprint(res["quantity"])
}

// TestWriteCompatFixture - namuna bazani yozadi (faqat qo'lda, yangi platforma relizida).
func TestWriteCompatFixture(t *testing.T) {
	if os.Getenv("IRMOQ_WRITE_COMPAT_FIXTURE") != "1" {
		t.Skip("namuna faqat IRMOQ_WRITE_COMPAT_FIXTURE=1 bilan yoziladi")
	}
	dir := testutil.TempDir(t)
	db := filepath.Join(dir, "savdo.db")
	url, stop := startApp(t, savdoFS(t), db)
	c := compatClient{t, url}
	compatScenario(c)
	compatLayerScenario(c)
	if q := stockQty(c); !strings.HasPrefix(q, "6") {
		t.Fatalf("qoldiq %s, kutilgan 6", q)
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join("testdata", "compat", compatFixtureName)
	_ = os.MkdirAll(filepath.Dir(out), 0o755)
	_ = os.Remove(out)
	if _, err := sqlite.Backup(context.Background(), db, out, timeNow()); err != nil {
		t.Fatal(err)
	}
	t.Logf("yozildi: %s", out)
}

// TestCompat_OldReleaseDatabases - har namuna bazaning nusxasi joriy platforma va joriy Savdo bilan ochiladi:
// eski ma'lumot o'qiladi, yangi hujjat o'tkaziladi, qoldiq to'g'ri.
func TestCompat_OldReleaseDatabases(t *testing.T) {
	fixtures, _ := filepath.Glob(filepath.Join("testdata", "compat", "*.db"))
	if len(fixtures) == 0 {
		t.Fatal("moslik namunalari yo'q (testdata/compat)")
	}
	for _, f := range fixtures {
		t.Run(filepath.Base(f), func(t *testing.T) {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			db := filepath.Join(testutil.TempDir(t), "savdo.db")
			if err := os.WriteFile(db, data, 0o644); err != nil {
				t.Fatal(err)
			}
			hasLayer := false
			if eng, err := sqlite.Open(db); err == nil {
				files, _ := readLayer(context.Background(), eng)
				_ = eng.Close()
				for _, f := range files {
					hasLayer = hasLayer || f.Path == "catalogs/Brands.yaml"
				}
			}
			url, stop := startApp(t, savdoFS(t), db)
			defer func() { _ = stop() }()
			c := compatClient{t, url}
			if q := stockQty(c); !strings.HasPrefix(q, "6") {
				t.Fatalf("eski qoldiq %s, kutilgan 6", q)
			}
			old := c.list("/api/v1/documents/Sale")
			if len(old) != 1 {
				t.Fatalf("eski sotuvlar: %d", len(old))
			}
			// Hujjat sanasi (format 4, 2026-12-06): eski o'tkazilgan hujjatga harakatlari sanasi yoziladi.
			if old[0]["date"] != "2026-11-30T12:00:00Z" {
				t.Fatalf("eski sotuv sanasi %v, kutilgan 2026-11-30T12:00:00Z (harakatlar sanasi)", old[0]["date"])
			}
			if hasLayer { // B64: mijoz qatlami (0.12.0 dan) yangi platformada ham yuklanadi
				if b := c.list("/api/v1/catalogs/Brands"); len(b) != 1 || b[0]["title"] != "Acme" {
					t.Fatalf("qatlamdagi ma'lumotnoma: %v", b)
				}
			}
			items := c.list("/api/v1/catalogs/Items")
			wh := c.list("/api/v1/catalogs/Warehouses")
			cp := c.list("/api/v1/catalogs/Counterparties")
			s := c.do("POST", "/api/v1/documents/Sale", map[string]any{"header": map[string]any{"customer": cp[0]["id"], "warehouse": wh[0]["id"]},
				"sections": map[string]any{"rows": []map[string]any{{"item": items[0]["id"], "quantity": "1", "price": "150.00", "amount": "150.00", "vat_rate": "0", "vat_amount": "0.00"}}}})["id"]
			c.do("POST", fmt.Sprintf("/api/v1/documents/Sale/%v/post", s), map[string]any{"period": "2026-12-01T09:00:00Z"})
			if q := stockQty(c); !strings.HasPrefix(q, "5") {
				t.Fatalf("yangi sotuvdan keyin qoldiq %s, kutilgan 5", q)
			}
		})
	}
}

func timeNow() time.Time { return time.Now() }
