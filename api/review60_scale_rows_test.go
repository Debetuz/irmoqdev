package api

import (
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/storage"
)

// universal document: rows describe movements literally
func rvMoveFS(nn string) fstest.MapFS {
	reg := func(name, extra string) *fstest.MapFile {
		return rvFile("kind: register\nname: " + name + "\ntype: balance\ndimensions:\n  - {name: wh, type: string, length: 10}\n  - {name: item, type: string, length: 10}\n" +
			"lock_order: [wh, item]\n" + extra + "resources:\n  - {name: qty, type: decimal, precision: 18, scale: 3" + nn + "}\n  - {name: amount, type: decimal, precision: 18, scale: 2, non_negative: false}\n" +
			"attributes:\n  - {name: note, type: string, length: 20, optional: true}\n  - {name: price, type: decimal, precision: 18, scale: 2, optional: true}\n")
	}
	return fstest.MapFS{
		"registers/stock.yaml": reg("Stock", "totals: {enabled: true}\n"),
		"registers/plain.yaml": reg("Plain", ""),
		"documents/move.yaml": rvFile(`kind: document
name: Move
header:
  - {name: note, type: string, length: 20, optional: true}
tabular_sections:
  rows:
    - {name: kind, type: string, length: 10}
    - {name: wh, type: string, length: 10}
    - {name: item, type: string, length: 10}
    - {name: qty, type: decimal, precision: 24, scale: 6}
    - {name: amount, type: decimal, precision: 24, scale: 6}
    - {name: price, type: decimal, precision: 18, scale: 2, optional: true}
post_registers: [Stock, Plain]
script_inline: |
  for r in rows {
      m := {movement_kind: r.kind, wh: r.wh, item: r.item, qty: r.qty, amount: r.amount}
      if r.price != undefined && r.price != "" { m.price = r.price }
      movements.Stock.add(m)
      movements.Plain.add(m)
  }
`),
	}
}

func rvRow(kind, wh, item, qty, amount string) map[string]any {
	return map[string]any{"kind": kind, "wh": wh, "item": item, "qty": qty, "amount": amount}
}

func rvDump(t *testing.T, srv *Server, table string) []map[string]any {
	recs, err := srv.Store.Find(t.Context(), storage.Query{Table: table})
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]any
	for _, r := range recs {
		out = append(out, r.Fields)
	}
	return out
}

// B1: script writes more digits than the register scale
func TestReview_ScaleOverflow(t *testing.T) {
	for _, b := range rvBackends() {
		t.Run(b.name, func(t *testing.T) {
			var srv *Server
			ts := b.open(t, rvLoad(t, rvMoveFS("")), func(s *Server) { srv = s })
			e := &repostEnv{t: t, ts: ts, srv: srv}
			rvScale(t, e, ts)
		})
	}
}

func rvScale(t *testing.T, e *repostEnv, ts *httptest.Server) {
	id := e.create("documents/Move", map[string]any{"header": map[string]any{"date": "2026-03-01T10:00:00Z"}, "sections": map[string]any{"rows": []any{
		rvRow("receipt", "A", "x", "3.333333", "3.333333"), rvRow("receipt", "A", "x", "3.333333", "3.333333"), rvRow("receipt", "A", "x", "3.333334", "3.333334")}}})
	code, r := e.call("POST", "documents/Move/"+id+"/post", map[string]any{})
	t.Logf("post: %d %v", code, r)
	for _, m := range rvDump(t, e.srv, "register_stock") {
		t.Logf("movement qty=%v amount=%v", m["qty"], m["amount"])
	}
	_, s := e.call("GET", "registers/Stock/balances?wh=A&item=x", nil)
	_, p := e.call("GET", "registers/Plain/balances?wh=A&item=x", nil)
	t.Logf("Stock(totals)=%v\nPlain=%v", s, p)
	mm, err := e.srv.Store.(rvChecker).CheckTotals(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(mm) > 0 {
		t.Errorf("CheckTotals mismatch: %+v", mm)
	}
}

// B2: optional attribute given only on the second row
func TestReview_HeterogeneousRows(t *testing.T) {
	for _, b := range rvBackends() {
		for _, first := range []bool{false, true} {
			t.Run(b.name, func(t *testing.T) {
				var srv *Server
				ts := b.open(t, rvLoad(t, rvMoveFS("")), func(s *Server) { srv = s })
				e := &repostEnv{t: t, ts: ts, srv: srv}
				r1, r2 := rvRow("receipt", "A", "x", "1", "1"), rvRow("receipt", "A", "y", "1", "1")
				if first {
					r1["price"] = "7.50"
				} else {
					r2["price"] = "7.50"
				}
				code, id := e.call("POST", "documents/Move", map[string]any{"header": map[string]any{"date": "2026-03-01T10:00:00Z"}, "sections": map[string]any{"rows": []any{r1, r2}}})
				t.Logf("price on first=%v create: %d %v", first, code, id)
				if code != 201 {
					t.Errorf("create refused")
					return
				}
				code, r := e.call("POST", "documents/Move/"+id["id"].(string)+"/post", map[string]any{})
				if code != 200 {
					t.Errorf("post: %d %v", code, r)
				}
				n := 0
				for _, m := range rvDump(t, srv, "register_stock") {
					t.Logf("movement item=%v price=%v", m["item"], m["price"])
					if m["price"] != nil {
						n++
					}
				}
				if n != 1 {
					t.Errorf("price lost: %d rows with a price, want 1", n)
				}
			})
		}
	}
}
