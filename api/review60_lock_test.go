package api

import (
	"testing"

	"github.com/Debetuz/irmoqdev/storage"
)

func rvPeriods(t *testing.T, srv *Server) []any {
	var o []any
	for _, m := range rvDump(t, srv, "register_stock") {
		o = append(o, m["period"], m["qty"])
	}
	return o
}

// B7: every route into a closed period
func TestReview_Lock(t *testing.T) {
	for _, b := range rvBackends() {
		t.Run(b.name, func(t *testing.T) {
			var srv *Server
			ts := b.open(t, rvLoad(t, rvMoveFS("")), func(s *Server) { srv = s })
			e := &repostEnv{t: t, ts: ts, srv: srv}
			janPosted := e.create("documents/Move", rvBody("2026-01-15T10:00:00Z", rvRow("receipt", "A", "x", "10", "100")))
			if c, r := e.call("POST", "documents/Move/"+janPosted+"/post", map[string]any{}); c != 200 {
				t.Fatal(c, r)
			}
			janDraft := e.create("documents/Move", rvBody("2026-01-20T10:00:00Z", rvRow("receipt", "A", "x", "1", "1")))
			febPosted := e.create("documents/Move", rvBody("2026-02-10T10:00:00Z", rvRow("receipt", "A", "x", "5", "50")))
			e.call("POST", "documents/Move/"+febPosted+"/post", map[string]any{})
			febDraft := e.create("documents/Move", rvBody("2026-02-11T10:00:00Z", rvRow("receipt", "A", "x", "2", "2")))
			if c, r := e.call("PUT", "settings/lock-date", map[string]any{"date": "2026-01-31"}); c != 200 && c != 204 {
				t.Fatal(c, r)
			}
			before := rvPeriods(t, srv)
			try := func(name, method, path string, body any) {
				n0 := len(rvPeriods(t, srv))
				c, r := e.call(method, path, body)
				t.Logf("%-46s %d %v %v | movements %d -> %d", name, c, r["code"], r["error"], n0, len(rvPeriods(t, srv)))
				if c < 400 {
					t.Errorf("ALLOWED: %s -> %v", name, rvPeriods(t, srv))
				}
			}
			row := rvRow("receipt", "A", "x", "7", "7")
			try("post jan draft", "POST", "documents/Move/"+janDraft+"/post", map[string]any{})
			try("unpost jan", "POST", "documents/Move/"+janPosted+"/unpost", nil)
			try("mark jan posted", "POST", "documents/Move/"+janPosted+"/deletion-mark", map[string]any{"mark": true, "marked": true, "deletion_mark": true})
			try("repost edit jan", "POST", "documents/Move/"+janPosted+"/repost", rvBody("2026-01-15T10:00:00Z", row))
			try("move jan->feb", "POST", "documents/Move/"+janPosted+"/repost", rvBody("2026-02-15T10:00:00Z", row))
			try("move feb->jan", "POST", "documents/Move/"+febPosted+"/repost", rvBody("2026-01-15T10:00:00Z", row))
			try("post feb draft with period=jan", "POST", "documents/Move/"+febDraft+"/post", map[string]any{"period": "2026-01-31T23:59:59Z"})
			try("sequence repost from jan", "POST", "repost", map[string]any{"from": "2026-01-01T00:00:00Z", "all": true})
			try("dml mark", "POST", "query/exec", map[string]any{"query": "DELETE FROM Document.Move AS d WHERE d.id = &I", "params": map[string]any{"I": janPosted}})
			c, r := e.call("POST", "bulk-post", map[string]any{"from": "2026-01-01T00:00:00Z", "to": "2026-01-31T23:59:59Z", "documents": []string{"Move"}})
			t.Logf("bulk post jan: %d %v", c, r)
			if j, ok := r["job"].(string); ok {
				t.Logf("bulk result: %v", e.jobDone(j))
			}
			after := rvPeriods(t, srv)
			if len(before) != len(after) {
				t.Errorf("movements changed: %v -> %v", before, after)
			}
			// time zone offset: local 1 Feb 01:00 +05:00 == 31 Jan 20:00 UTC
			try("post period 2026-02-01T01:00+05:00 (UTC 31 Jan)", "POST", "documents/Move/"+febDraft+"/post", map[string]any{"period": "2026-02-01T01:00:00+05:00"})
			_, d := e.call("GET", "documents/Move/"+febDraft, nil)
			t.Logf("document now: %v", d["header"])
			c, r = e.call("POST", "documents/Move/"+febDraft+"/unpost", nil)
			t.Logf("unpost afterwards: %d %v", c, r["error"])
			// date with an offset in the header
			c, r = e.call("POST", "documents/Move", rvBody("2026-02-01T01:00:00+05:00", row))
			t.Logf("create with offset date: %d %v", c, r)
			if c == 201 {
				try("post doc with offset date", "POST", "documents/Move/"+r["id"].(string)+"/post", map[string]any{})
			}
			// jan draft posted with a feb period
			c, r = e.call("POST", "documents/Move/"+janDraft+"/post", map[string]any{"period": "2026-02-05T00:00:00Z"})
			_, d = e.call("GET", "documents/Move/"+janDraft, nil)
			t.Logf("jan draft posted with feb period: %d %v -> %v", c, r["error"], d["header"])
			mm, _ := srv.Store.(rvChecker).CheckTotals(t.Context())
			if len(mm) > 0 {
				t.Errorf("totals: %+v", mm)
			}
			_ = storage.Query{}
		})
	}
}
