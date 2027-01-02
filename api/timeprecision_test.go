package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Hujjat va maʼlumotnomadagi vaqt mikrosekundgaça saqlanadi (O24), registr kaliti esa qanday yozilgan bölsa şunday topiladi.
func TestSQLite_TimePrecision(t *testing.T) {
	const nano, micro = "2026-05-01T00:00:00.1234567Z", "2026-05-01T00:00:00.123457Z"
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/items.yaml": rvFile("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: at, type: timestamp}\n"),
		"registers/stock.yaml": rvFile("kind: register\nname: Stock\ntype: balance\nlock_order: [at]\ndimensions:\n  - {name: at, type: timestamp}\n" +
			"resources:\n  - {name: quantity, type: decimal, precision: 12, scale: 3}\n"),
		"information_registers/prices.yaml": rvFile("kind: information_register\nname: Prices\ndimensions:\n  - {name: at, type: timestamp}\n" +
			"fields:\n  - {name: price, type: decimal, precision: 12, scale: 2}\n"),
		"documents/receipt.yaml": rvFile("kind: document\nname: Receipt\nheader:\n  - {name: at, type: timestamp}\n  - {name: set_at, type: timestamp, optional: true}\n" +
			"tabular_sections:\n  rows:\n    - {name: at, type: timestamp}\npost_registers: [Stock]\nbefore_write: |\n  set({set_at: \"" + nano + "\"})\n" +
			"script_inline: |\n  movements.Stock.add({movement_kind: \"receipt\", at: \"" + nano + "\", quantity: decimal(\"7\")})\n"),
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	ts := testServerSQLiteReg(t, reg, fixedNow, nil)
	base := ts.URL + "/api/v1/"
	ok := func(method, path string, body any) map[string]any {
		t.Helper()
		resp, d := doJSON(t, method, base+path, body)
		if resp.StatusCode >= 300 {
			t.Fatalf("%s: %d %v", path, resp.StatusCode, d)
		}
		return d
	}

	item := ok(http.MethodPost, "catalogs/Items", map[string]any{"title": "A", "at": nano})
	if got := ok(http.MethodGet, fmt.Sprintf("catalogs/Items/%v", item["id"]), nil); got["at"] != micro {
		t.Errorf("maʼlumotnoma: %v", got["at"])
	}
	id := ok(http.MethodPost, "documents/Receipt", map[string]any{"header": map[string]any{"at": nano}, "sections": map[string]any{"rows": []any{map[string]any{"at": nano}}}})["id"]
	d := ok(http.MethodGet, fmt.Sprintf("documents/Receipt/%v", id), nil)
	head, _ := d["header"].(map[string]any)
	if head["at"] != micro || head["set_at"] != micro {
		t.Errorf("sarlavha: %v", head)
	}
	if rows := fmt.Sprint(d["sections"]); rows == "" || !strings.Contains(rows, "at:"+micro) {
		t.Errorf("qator: %s", rows)
	}

	ok(http.MethodPost, fmt.Sprintf("documents/Receipt/%v/post", id), map[string]any{"period": "2026-07-05T09:00:00Z"})
	keys := map[string]any{"keys": []any{map[string]any{"at": nano}}}
	_, got := doJSONArray(t, http.MethodPost, base+"registers/Stock/balances", map[string]any{"keys": keys["keys"], "resources": []any{"quantity"}})
	if !strings.Contains(fmt.Sprint(got), "7.000") {
		t.Errorf("qoldiq kaliti topilmadi: %v", got)
	}
	ok(http.MethodPost, "info-registers/Prices", map[string]any{"at": nano, "period": "2026-05-01T00:00:00Z", "price": "5.00"})
	_, got = doJSONArray(t, http.MethodPost, base+"info-registers/Prices/slice-last", keys)
	if !strings.Contains(fmt.Sprint(got), "5.00") {
		t.Errorf("maʼlumotlar registri kaliti topilmadi: %v", got)
	}
}
