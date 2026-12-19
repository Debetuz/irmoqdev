package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Konfigurator "▶" bilan jamlanmani YOQISH (2026-12-19): avval faqat sozlanardi - jamlanma jadvali böş qolib, keyingi
// harakatlar faqat özini qöşar va qoldiq doimiy notöğri çiqar edi (qoldiq 5, jamlanma yoqildi, kirim 2 -> qoldiq 2).
const counterRegYAML = "kind: register\nname: Counter\ntype: balance\ndimensions:\n  - {name: item, type: ref, ref: Catalog.Items}\n" +
	"lock_order: [item]\nresources:\n  - {name: qty, type: decimal, precision: 18, scale: 3}\n"

const countDocYAML = "kind: document\nname: Count\nheader:\n  - {name: item, type: ref, ref: Catalog.Items}\n  - {name: qty, type: decimal, precision: 18, scale: 3}\n" +
	"post_registers: [Counter]\nscript_inline: |\n  movements.Counter.add({movement_kind: \"receipt\", item: header.item, qty: decimal(header.qty)})\n"

func TestSQLite_ConfiguratorReload_EnableTotalsRebuilds(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	runEnableTotalsRebuilds(t, ts, dir)
}

func TestIntegration_ConfiguratorReload_EnableTotalsRebuilds(t *testing.T) {
	dir := copySchemaToTemp(t)
	reg, err := metadata.LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	db := testDB(t)
	freshSchema(t, db, reg)
	eng := postgres.NewEngine(db)
	eng.ConfigureTotals(reg)
	srv := NewServer(reg, eng)
	srv.SchemaDir = dir
	ts := httptest.NewServer(srv.Routes())
	t.Cleanup(ts.Close)
	runEnableTotalsRebuilds(t, ts, dir)
}

func runEnableTotalsRebuilds(t *testing.T, ts *httptest.Server, dir string) {
	api := ts.URL + "/api/v1/"
	write := func(rel, content string) {
		t.Helper()
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	reload := func(step string) {
		t.Helper()
		if resp, b := doJSON(t, http.MethodPost, api+"configurator/reload", nil); resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: reload %d %v", step, resp.StatusCode, b)
		}
	}
	receipt := func(item, qty, period string) {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, api+"documents/Count", map[string]any{"header": map[string]any{"item": item, "qty": qty}})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("hujjat: %d %v", resp.StatusCode, b)
		}
		if resp, b := doJSON(t, http.MethodPost, api+"documents/Count/"+b["id"].(string)+"/post", map[string]any{"period": period}); resp.StatusCode != http.StatusOK {
			t.Fatalf("o'tkazish: %d %v", resp.StatusCode, b)
		}
	}
	balance := func(step, want string) {
		t.Helper()
		resp, rows := doJSONArray(t, http.MethodGet, api+"registers/Counter/balances", nil)
		if resp.StatusCode != http.StatusOK || len(rows) != 1 {
			t.Fatalf("%s: qoldiq %d %v", step, resp.StatusCode, rows)
		}
		res, _ := rows[0]["resources"].(map[string]any)
		got, _ := res["qty"].(string)
		if got != want {
			t.Fatalf("%s: qoldiq %q, kutilgan %q (%v)", step, got, want, rows[0])
		}
	}

	// Jamlanmasiz registr va unga yozadigan hujjat.
	write("registers/counter.yaml", counterRegYAML)
	write("documents/count.yaml", countDocYAML)
	reload("yangi obyektlar")
	resp, unit := doJSON(t, http.MethodPost, api+"catalogs/Units", map[string]any{"title": "dona"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("birlik: %d %v", resp.StatusCode, unit)
	}
	resp, item := doJSON(t, http.MethodPost, api+"catalogs/Items", map[string]any{"title": "Noutbuk", "unit": unit["id"], "price": "10.00"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("tovar: %d %v", resp.StatusCode, item)
	}
	id := item["id"].(string)
	receipt(id, "5.000", "2026-09-01T10:00:00Z")
	balance("jamlanmasiz", "5.000")

	// Jamlanma yoqiladi: mavjud harakatlar jamlanmaga kirishi kerak.
	write("registers/counter.yaml", counterRegYAML+"totals:\n  enabled: true\n")
	reload("jamlanma yoqildi")
	balance("yoqilgach", "5.000")
	receipt(id, "2.000", "2026-09-02T10:00:00Z")
	balance("yoqilgach kirim", "7.000")
}
