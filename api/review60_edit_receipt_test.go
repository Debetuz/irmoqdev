package api

import (
	"fmt"
	"testing"

	"github.com/Debetuz/irmoqdev/storage"
)

func rvBody(date string, rows ...map[string]any) map[string]any {
	rs := make([]any, len(rows))
	for i, r := range rows {
		rs[i] = r
	}
	return map[string]any{"header": map[string]any{"date": date}, "sections": map[string]any{"rows": rs}}
}

func rvBal(t *testing.T, srv *Server, reg, wh, item string) string {
	m, err := srv.Store.BatchGetBalances(t.Context(), storage.BalanceQuery{Register: reg, Resources: []string{"qty", "amount"}, Keys: []storage.BalanceKey{{Dims: map[string]any{"wh": wh, "item": item}}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range m {
		return fmt.Sprintf("%s/%s", b.Resources["qty"], b.Resources["amount"])
	}
	return "none"
}

// B4: decreasing a posted receipt through /repost must respect non_negative
func TestReview_EditReceiptBelowSold(t *testing.T) {
	for _, b := range rvBackends() {
		t.Run(b.name, func(t *testing.T) {
			var srv *Server
			ts := b.open(t, rvLoad(t, rvMoveFS(", non_negative: true")), func(s *Server) { srv = s })
			e := &repostEnv{t: t, ts: ts, srv: srv}
			rec := e.create("documents/Move", rvBody("2026-03-01T10:00:00Z", rvRow("receipt", "A", "x", "10", "100")))
			sale := e.create("documents/Move", rvBody("2026-03-02T10:00:00Z", rvRow("expense", "A", "x", "8", "80")))
			for _, id := range []string{rec, sale} {
				if c, r := e.call("POST", "documents/Move/"+id+"/post", map[string]any{}); c != 200 {
					t.Fatal(c, r)
				}
			}
			t.Logf("after receipt 10, sale 8: %s", rvBal(t, srv, "Stock", "A", "x"))
			c, r := e.call("POST", "documents/Move/"+rec+"/unpost", nil)
			t.Logf("control - unpost receipt: %d %v", c, r["code"])
			c, r = e.call("POST", "documents/Move/"+rec+"/repost", rvBody("2026-03-01T10:00:00Z", rvRow("receipt", "A", "x", "5", "50")))
			t.Logf("edit posted receipt 10 -> 5: %d %v", c, r)
			bal := rvBal(t, srv, "Stock", "A", "x")
			t.Logf("balance now %s", bal)
			if c == 200 {
				t.Errorf("non_negative violated through /repost: balance %s", bal)
			}
			// moving the receipt to another warehouse
			c, r = e.call("POST", "documents/Move/"+rec+"/repost", rvBody("2026-03-01T10:00:00Z", rvRow("receipt", "B", "x", "10", "100")))
			t.Logf("edit posted receipt: warehouse A -> B: %d %v; A=%s B=%s", c, r, rvBal(t, srv, "Stock", "A", "x"), rvBal(t, srv, "Stock", "B", "x"))
			if c == 200 {
				t.Errorf("non_negative violated (key moved)")
			}
			// deleting the row
			c, r = e.call("POST", "documents/Move/"+rec+"/repost", rvBody("2026-03-01T10:00:00Z"))
			t.Logf("edit posted receipt: no rows: %d %v; A=%s", c, r, rvBal(t, srv, "Stock", "A", "x"))
			if c == 200 {
				t.Errorf("non_negative violated (row removed)")
			}
		})
	}
}
