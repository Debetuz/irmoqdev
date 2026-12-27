package api

import (
	"testing"
)

// B15: offsets against the backdate right, the sliding role lock and /repost under the lock; deletion mark in a closed period
func TestReview_BackdateOffset(t *testing.T) {
	for _, pg := range []bool{false, true} {
		t.Run(map[bool]string{false: "sqlite", true: "postgres"}[pg], func(t *testing.T) {
			e := postRightsServer(t, pg)
			control := e.draft(rightsToday)
			e.as("Cashier", "control period yesterday", control+"/post", map[string]any{"period": rightsYest}, "backdate")
			id := e.draft(rightsToday)
			code, b := rbacCall(t, "POST", e.base+"/api/v1/documents/Sale/"+id+"/post", e.tokens["Cashier"], map[string]any{"period": "2026-03-20T00:30:00+14:00"})
			_, d := rbacCall(t, "GET", e.base+"/api/v1/documents/Sale/"+id, e.tokens["boss"], nil)
			h, _ := d["header"].(map[string]any)
			t.Logf("cashier without backdate, period 2026-03-20T00:30+14:00: %d %v; document date now %v", code, b, h["date"])
			if code < 300 {
				t.Errorf("BACKDATE RIGHT BYPASSED")
			}
		})
	}
}

func TestReview_LockRepost(t *testing.T) {
	for _, b := range rvBackends() {
		t.Run(b.name, func(t *testing.T) {
			var srv *Server
			ts := b.open(t, rvLoad(t, rvMoveFS("")), func(s *Server) { srv = s })
			e := &repostEnv{t: t, ts: ts, srv: srv}
			row := rvRow("receipt", "A", "x", "10", "100")
			mk := func(d string) string {
				id := e.create("documents/Move", rvBody(d, row))
				if c, r := e.call("POST", "documents/Move/"+id+"/post", map[string]any{}); c != 200 {
					t.Fatal(c, r)
				}
				return id
			}
			jan, feb := mk("2026-01-15T10:00:00Z"), mk("2026-02-10T10:00:00Z")
			janD := e.create("documents/Move", rvBody("2026-01-16T10:00:00Z", row))
			if c, r := e.call("PUT", "settings/lock-date", map[string]any{"date": "2026-01-31"}); c >= 300 {
				t.Fatal(c, r)
			}
			show := func(n string, c int, r map[string]any, bad bool) {
				t.Logf("%-40s %d %v %v | %v", n, c, r["code"], r["error"], rvPeriods(t, srv))
				if bad {
					t.Errorf("ALLOWED %s", n)
				}
			}
			c, r := e.call("POST", "documents/Move/"+jan+"/deletion-mark", map[string]any{"deleted": true})
			show("mark posted jan", c, r, c < 300)
			c, r = e.call("PUT", "documents/Move/"+janD, rvBody("2026-01-17T10:00:00Z", row))
			show("PUT jan draft (info)", c, r, false)
			c, r = e.call("POST", "documents/Move/"+feb+"/repost", rvBody("2026-02-01T01:00:00+05:00", row))
			show("/repost feb -> 2026-02-01T01:00+05:00", c, r, c < 300)
			_, d := e.call("GET", "documents/Move/"+feb, nil)
			t.Logf("feb document now %v", d["header"])
		})
	}
}
