package api

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"testing"
	"time"

	"database/sql"
	"net/http/httptest"
	"os"

	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/shopspring/decimal"
)

// B9a: register with a `Document.*` dimension (configs/korxona customer/supplier settlements), default pool
func TestReview_DocStarPool(t *testing.T) {
	dsn := os.Getenv("IRMOQ_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip()
	}
	fs := rvMoveFS("")
	fs["registers/debt.yaml"] = rvFile("kind: register\nname: Debt\ntype: balance\ndimensions:\n  - {name: wh, type: string, length: 10}\n  - {name: doc, type: ref, ref: \"Document.*\"}\nlock_order: [wh, doc]\nlock_by: [wh]\nresources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n")
	fs["documents/bill.yaml"] = rvFile("kind: document\nname: Bill\nheader:\n  - {name: wh, type: string, length: 10}\n  - {name: amount, type: decimal, precision: 18, scale: 2}\npost_registers: [Debt]\nscript_inline: |\n  movements.Debt.add({movement_kind: \"receipt\", wh: header.wh, doc: \"Document.Bill:\" + document_id, amount: header.amount})\n")
	reg := rvLoad(t, fs)
	for _, n := range []int{20, 40} {
		db, _ := sql.Open("postgres", dsn)
		freshSchema(t, db, reg)
		db.Close()
		eng, err := postgres.Open(dsn)
		if err != nil {
			t.Fatal(err)
		}
		eng.ConfigureTotals(reg)
		srv := NewServer(reg, eng)
		ts := httptest.NewServer(srv.Routes())
		e := &repostEnv{t: t, ts: ts, srv: srv}
		ids := make([]string, n)
		for i := range ids {
			ids[i] = e.create("documents/Bill", map[string]any{"header": map[string]any{"date": "2026-03-01T10:00:00Z", "wh": "A", "amount": "1"}, "sections": map[string]any{}})
		}
		res := rvParallel(n, func(i int) string {
			ctx, c := context.WithTimeout(context.Background(), 15*time.Second)
			defer c()
			code, b, err := rvRaw(ctx, "POST", ts.URL+"/api/v1/documents/Bill/"+ids[i]+"/post", map[string]any{}, nil)
			if err != nil {
				return "client timeout 15s"
			}
			return fmt.Sprint(code, " ", b["code"], " ", b["error"])
		})
		st := eng.DB().Stats()
		t.Logf("n=%d results=%v; pool inUse=%d", n, res, st.InUse)
		if res["client timeout 15s"] > 0 {
			t.Errorf("DEADLOCK n=%d", n)
		}
		ts.CloseClientConnections()
		time.Sleep(time.Second)
		eng.Close()
	}
}

func rvParallel(n int, f func(i int) string) map[string]int {
	var wg sync.WaitGroup
	var mu sync.Mutex
	res := map[string]int{}
	gate := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-gate
			k := f(i)
			mu.Lock()
			res[k]++
			mu.Unlock()
		}()
	}
	close(gate)
	wg.Wait()
	return res
}

// every posted document has exactly its own rows as movements; drafts have none; numbers unique; totals equal movements
func rvInvariants(t *testing.T, srv *Server) {
	if mm, err := srv.Store.(rvChecker).CheckTotals(t.Context()); err != nil || len(mm) > 0 {
		t.Errorf("CheckTotals %v %+v", err, mm)
	}
	sig := func(m map[string]any, kind string) string {
		q, _ := decimal.NewFromString(fmt.Sprint(m["qty"]))
		a, _ := decimal.NewFromString(fmt.Sprint(m["amount"]))
		return fmt.Sprint(m[kind], m["wh"], m["item"], q, "/", a)
	}
	rows, mov := map[string][]string{}, map[string][]string{}
	for _, m := range rvDump(t, srv, "document_move_rows") {
		rows[fmt.Sprint(m["parent_id"], m["document_id"])] = append(rows[fmt.Sprint(m["parent_id"], m["document_id"])], sig(m, "kind"))
	}
	for _, m := range rvDump(t, srv, "register_stock") {
		id := fmt.Sprint(m["recorder_id"])
		mov[id] = append(mov[id], sig(m, "movement_kind"))
	}
	nums := map[string]bool{}
	posted, docs := 0, rvDump(t, srv, "document_move")
	for _, d := range docs {
		id := fmt.Sprint(d["id"])
		var rr []string
		for k, v := range rows {
			if len(k) >= 36 && (k[:36] == id || k[len(k)-36:] == id) {
				rr = v
			}
		}
		mv := mov[id]
		sort.Strings(rr)
		sort.Strings(mv)
		if d["posted"] == true {
			posted++
			if fmt.Sprint(rr) != fmt.Sprint(mv) {
				t.Errorf("posted %s: rows %v movements %v", id, rr, mv)
			}
		} else if len(mv) > 0 {
			t.Errorf("draft %s has movements %v", id, mv)
		}
		if n := fmt.Sprint(d["number"]); d["number"] != nil {
			if nums[n] {
				t.Errorf("duplicate number %s", n)
			}
			nums[n] = true
		}
	}
	t.Logf("documents %d posted %d numbers %d", len(docs), posted, len(nums))
}
