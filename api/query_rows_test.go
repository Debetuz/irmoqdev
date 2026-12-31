package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// O101: hujjat qatorlari butunligiça sörov parametri - ötkazişda bazadan öqilgan qatorlar (böşi NULL), formada esa
// xom qatorlar (böşi "").
func TestSQLite_QueryRowsFromDocument(t *testing.T) {
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/items.yaml": {Data: []byte("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: price, type: decimal, precision: 18, scale: 2}\n")},
		"registers/sales.yaml": {Data: []byte("kind: register\nname: Sales\ntype: balance\ndimensions:\n  - {name: item, type: ref, ref: Catalog.Items}\n" +
			"resources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\nlock_order: [item]\n")},
		"documents/sale.yaml": {Data: []byte(`kind: document
name: Sale
header:
  - {name: note, type: string, length: 50, optional: true}
tabular_sections:
  rows:
      - {name: item, type: ref, ref: Catalog.Items}
      - {name: qty, type: decimal, precision: 15, scale: 3}
      - {name: pack, type: ref, ref: Catalog.Items, optional: true}
      - {name: price, type: decimal, precision: 18, scale: 2, optional: true}
post_registers: [Sales]
on_change:
  note: |
    out := []
    for r in query.run("SELECT r.item, r.qty, i.price AS price FROM &Rows(item Catalog.Items, qty decimal(15,3), line_no int, on_date timestamp) AS r LEFT JOIN Catalog.Items AS i ON i.id = r.item ORDER BY r.line_no", {Rows: section_rows("rows")}) {
      out = append(out, {item: r.item, qty: r.qty, price: r.price})
    }
    if len(query.run("SELECT i.id AS id FROM Catalog.Items AS i WHERE i.id IN (&Ids)", {Ids: [section_rows("rows")[0].item, section_rows("rows")[1].item]})) != 1 { reject("röyxat") }
    set_rows("rows", out)
script_inline: |
  for s in query.run("SELECT r.item, SUM(r.qty * i.price) AS amount FROM &Rows(item Catalog.Items, qty decimal(15,3), pack Catalog.Items) AS r JOIN Catalog.Items AS i ON i.id = r.item WHERE r.pack IS NULL GROUP BY r.item", {Rows: rows}) {
    movements.Sales.add({movement_kind: "receipt", item: s.item, amount: s.amount.round(2)})
  }
`)},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	eng, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "rows.db"))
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
	call := func(path string, body map[string]any) map[string]any {
		t.Helper()
		resp, out := doJSON(t, http.MethodPost, ts.URL+"/api/v1/"+path, body)
		if resp.StatusCode/100 != 2 {
			t.Fatalf("%s: %d %v", path, resp.StatusCode, out)
		}
		return out
	}
	a := call("catalogs/Items", map[string]any{"title": "A", "price": "2.50"})["id"].(string)
	b := call("catalogs/Items", map[string]any{"title": "B", "price": "10"})["id"].(string)

	doc := call("documents/Sale", map[string]any{"header": map[string]any{}, "sections": map[string]any{"rows": []any{
		map[string]any{"item": a, "qty": "2"}, map[string]any{"item": a, "qty": "0.5"}, map[string]any{"item": b, "qty": "3", "pack": a}}}})
	call(fmt.Sprintf("documents/Sale/%s/post", doc["id"]), map[string]any{"period": "2026-12-31T10:00:00Z"})
	res := call("query", map[string]any{"query": "SELECT s.item.title AS t, s.amount FROM Register.Sales AS s"})
	if got := fmt.Sprint(res["rows"]); got != "[[A 6.25]]" {
		t.Errorf("ötkaziş: %s", got)
	}

	form := call("documents/Sale/on-change", map[string]any{"field": "note", "header": map[string]any{"note": "x"}, "sections": map[string]any{"rows": []any{
		map[string]any{"item": b, "qty": "1.5", "pack": "", "price": "", "line_no": 1, "on_date": ""}, map[string]any{"item": "", "qty": "", "pack": "", "price": "", "line_no": "2", "on_date": ""}}}})
	if got := fmt.Sprint(form["sections"]); got != fmt.Sprintf("map[rows:map[replace:true rows:[map[item:%s price:10 qty:1.5] map[]]]]", b) {
		t.Errorf("forma: %s", got)
	}
}
