package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Konfigurator "▶" bilan jamlanmasi yoqilgan registrga RESURS qo'shish (2026-12-19): dastur qayta ishga
// tushirilmaydi. Eski kalit va oyga hujjat o'tkazish ham, resurs qo'shilishidan oldin o'tkazilgan hujjatni bekor
// qilish ham ishlashi kerak (jamlanma jadvaliga qo'shilgan ustun mavjud qatorlarda bo'sh).
const meterRegYAML = "kind: register\nname: Meter\ntype: balance\ndimensions:\n  - {name: item, type: ref, ref: Catalog.Items}\n" +
	"lock_order: [item]\ntotals:\n  enabled: true\nresources:\n  - {name: qty, type: decimal, precision: 18, scale: 3}\n"

func meterDocYAML(extra string) string {
	return "kind: document\nname: MeterIn\nheader:\n  - {name: item, type: ref, ref: Catalog.Items}\n  - {name: qty, type: decimal, precision: 18, scale: 3}\n" +
		"post_registers: [Meter]\nscript_inline: |\n  movements.Meter.add({movement_kind: \"receipt\", item: header.item, qty: decimal(header.qty)" + extra + "})\n"
}

func TestSQLite_ConfiguratorReload_TotalsResourceAdded(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	runTotalsResourceAdded(t, ts, dir)
}

func TestIntegration_ConfiguratorReload_TotalsResourceAdded(t *testing.T) {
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
	runTotalsResourceAdded(t, ts, dir)
}

func runTotalsResourceAdded(t *testing.T, ts *httptest.Server, dir string) {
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
	receipt := func(step, item, qty, period string) string {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, api+"documents/MeterIn", map[string]any{"header": map[string]any{"item": item, "qty": qty}})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: hujjat %d %v", step, resp.StatusCode, b)
		}
		id := b["id"].(string)
		if resp, b := doJSON(t, http.MethodPost, api+"documents/MeterIn/"+id+"/post", map[string]any{"period": period}); resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: o'tkazish %d %v", step, resp.StatusCode, b)
		}
		return id
	}
	unpost := func(step, id string) {
		t.Helper()
		if resp, b := doJSON(t, http.MethodPost, api+"documents/MeterIn/"+id+"/unpost", nil); resp.StatusCode >= 300 {
			t.Fatalf("%s: bekor qilish %d %v", step, resp.StatusCode, b)
		}
	}
	rd := decimal.RequireFromString
	// balances - tovar -> {qty, amt}; amt "" bo'lsa resurs tekshirilmaydi.
	balances := func(step string, want map[string][2]string) {
		t.Helper()
		resp, rows := doJSONArray(t, http.MethodGet, api+"registers/Meter/balances", nil)
		if resp.StatusCode != http.StatusOK {
			_, body := doJSON(t, http.MethodGet, api+"registers/Meter/balances", nil)
			t.Fatalf("%s: qoldiq %d %v", step, resp.StatusCode, body)
		}
		if len(rows) != len(want) {
			t.Fatalf("%s: qoldiq %d, qatorlar %d (kutilgan %d): %v", step, resp.StatusCode, len(rows), len(want), rows)
		}
		for _, r := range rows {
			key, _ := r["key"].(map[string]any)
			res, _ := r["resources"].(map[string]any)
			id, _ := key["item"].(string)
			w, ok := want[id]
			if !ok {
				t.Fatalf("%s: kutilmagan kalit %v", step, r)
			}
			if got, _ := res["qty"].(string); got == "" || !rd(got).Equal(rd(w[0])) {
				t.Errorf("%s: qty %q, kutilgan %s", step, got, w[0])
			}
			if w[1] != "" {
				if got, _ := res["amt"].(string); got == "" || !rd(got).Equal(rd(w[1])) {
					t.Errorf("%s: amt %q, kutilgan %s", step, got, w[1])
				}
			}
		}
	}

	write("registers/meter.yaml", meterRegYAML)
	write("documents/meter_in.yaml", meterDocYAML(""))
	reload("yangi obyektlar")
	resp, unit := doJSON(t, http.MethodPost, api+"catalogs/Units", map[string]any{"title": "dona"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("birlik: %d %v", resp.StatusCode, unit)
	}
	newItem := func(title string) string {
		t.Helper()
		resp, item := doJSON(t, http.MethodPost, api+"catalogs/Items", map[string]any{"title": title, "unit": unit["id"], "price": "10.00"})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("tovar: %d %v", resp.StatusCode, item)
		}
		return item["id"].(string)
	}
	a, b := newItem("Noutbuk"), newItem("Sichqoncha")
	receipt("eski sxema A", a, "5.000", "2026-09-01T10:00:00Z")
	docB := receipt("eski sxema B", b, "3.000", "2026-09-01T11:00:00Z")
	balances("resurs qo'shilishidan oldin", map[string][2]string{a: {"5.000", ""}, b: {"3.000", ""}})

	// Registrga `amt` resursi qo'shiladi, hujjat skripti uni yozadi.
	write("registers/meter.yaml", meterRegYAML+"  - {name: amt, type: decimal, precision: 18, scale: 2}\n")
	write("documents/meter_in.yaml", meterDocYAML(", amt: \"10.00\""))
	reload("resurs qo'shildi")
	balances("resurs qo'shilgach", map[string][2]string{a: {"5.000", "0"}, b: {"3.000", "0"}})

	docA2 := receipt("eski kalitga kirim", a, "2.000", "2026-09-02T10:00:00Z")
	balances("eski kalitga kirim", map[string][2]string{a: {"7.000", "10.00"}, b: {"3.000", "0"}})
	unpost("eski hujjat", docB)
	balances("eski hujjat bekor qilingach", map[string][2]string{a: {"7.000", "10.00"}})
	unpost("yangi hujjat", docA2)
	balances("yangi hujjat bekor qilingach", map[string][2]string{a: {"5.000", "0"}})
}
