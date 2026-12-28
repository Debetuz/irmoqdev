package api

import (
	"context"
	"fmt"
	"math/rand"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func savdoStore(t *testing.T, pg bool) (*savdoEnv, *Server) {
	var srv *Server
	open := testServerSQLiteSavdoWith
	if pg {
		pgOnly(t)
		open = testServerPostgresSavdoWith
	}
	ts := open(t, func(s *Server) { srv = s })
	return newSavdoEnv(t, ts), srv
}

func (e *savdoEnv) body(name, date string, rows ...map[string]any) map[string]any {
	h := map[string]any{"warehouse": e.wh, "date": date}
	if name == "Purchase" {
		h["supplier"] = e.partner
	} else {
		h["customer"] = e.partner
	}
	return map[string]any{"header": h, "sections": map[string]any{"rows": rows}}
}

func (e *savdoEnv) row(item, qty, price string) map[string]any {
	return map[string]any{"item": item, "quantity": qty, "price": price, "amount": savdoAmount(qty, price)}
}

// Partiya hisobi (FIFO) bilan sotuv va kirim tahriri; kutilgan sonlar qölda hisoblangan. Rad etilgan tahrirdan keyin baza, demak
// harakatlar va tannarx ham, avvalgidek. Avval (0.62) rad etilgan tahrir hujjatni qayta ötkazardi va tannarx özgarib qolişi mumkin edi.
func TestEdit_FIFO(t *testing.T) {
	for _, pg := range []bool{false, true} {
		t.Run(fmt.Sprintf("pg=%v", pg), func(t *testing.T) {
			e, srv := savdoStore(t, pg)
			const d1, d2, sold = "2026-01-05T09:00:00Z", "2026-01-09T09:00:00Z", "2026-01-10T09:00:00Z"
			p1, p2, s := e.doc("Purchase", "10", "100.00"), e.doc("Purchase", "10", "120.00"), e.doc("Sale", "12", "150.00")
			e.mustPost("Purchase", p1, d1)
			e.mustPost("Purchase", p2, d2)
			e.mustPost("Sale", s, sold)
			edit := func(name, id, qty, price, date string) int {
				r, _ := doJSON(t, http.MethodPost, e.ts.URL+"/api/v1/documents/"+name+"/"+id+"/repost", e.body(name, date, e.row(e.item, qty, price)))
				return r.StatusCode
			}
			check := func(what, profit, b1, b2 string) {
				t.Helper()
				got, b := e.profit(s), e.batches()
				if len(got) != 1 || got[0] != profit || b["2026-01-05"] != b1 || b["2026-01-09"] != b2 {
					t.Errorf("%s: foyda %v (kutilgan %s), partiyalar %v (kutilgan %s, %s)", what, got, profit, b, b1, b2)
				}
			}
			refused := func(what string, code int) {
				t.Helper()
				if code != http.StatusUnprocessableEntity {
					t.Errorf("%s: %d", what, code)
				}
			}
			check("12 dona", "12/1800/1240", "", "8/960")
			for _, c := range []struct{ qty, profit, b1, b2 string }{
				{"15", "15/2250/1600", "", "5/600"}, {"5", "5/750/500", "5/500", "10/1200"}, {"20", "20/3000/2200", "", ""}, {"12", "12/1800/1240", "", "8/960"},
			} {
				if code := edit("Sale", s, c.qty, "150.00", sold); code != 200 {
					t.Fatalf("sotuv %s: %d", c.qty, code)
				}
				check("sotuv "+c.qty, c.profit, c.b1, c.b2)
			}
			before := dumpDB(t, srv)
			refused("omborda 20 dona, sotuv 21", edit("Sale", s, "21", "150.00", sold))
			refused("12 sotilgan, ikkinçi kirim 10 -> 1", edit("Purchase", p2, "1", "120.00", d2))
			if after := dumpDB(t, srv); after != before {
				t.Errorf("rad etilgan tahrir iz qoldirdi:\n%s", diffLines(before, after))
			}
			if code := edit("Purchase", p2, "2", "120.00", d2); code != 200 {
				t.Errorf("kirim 10 -> 2: %d", code)
			}
			check("kirim 2 dona", "12/1800/1240", "", "")
			if code := edit("Sale", s, "4", "150.00", "2026-01-07T09:00:00Z"); code != 200 {
				t.Errorf("sana 7-yanvar, 4 dona: %d", code)
			}
			check("sana özgardi", "4/600/400", "6/600", "2/240")
			if bad, err := srv.Store.(rvChecker).CheckTotals(t.Context()); err != nil || len(bad) > 0 {
				t.Errorf("jamlanma: %v %v", bad, err)
			}
		})
	}
}

// Bir lahzadagi ikki sotuvning birinçisi tahrirlandi. Ikkinçisi unga qolgan partiyadan olgan edi, endi esa birinçisidan oldin turadi:
// tannarxi eskirgan - ketma-ketlik şu lahzadan buzilgan. Oxirgi sotuv tahriri va rad etilgan tahrir belgi qöymaydi.
func TestEdit_SameMomentSequence(t *testing.T) {
	const at = "2026-01-10T09:00:00Z"
	onRepostBases(t, func(t *testing.T, e *repostEnv) {
		from := func() any { return e.ok("GET", "repost", nil)["sequence_from"] }
		qty := func(id, q string) int {
			code, _ := e.call("POST", "documents/Sale/"+id+"/repost", map[string]any{"header": map[string]any{"quantity": q}})
			return code
		}
		e.doc("Receipt", "5", "2026-01-05T09:00:00Z", true)
		e.doc("Receipt", "5", "2026-01-06T09:00:00Z", true)
		first, second := e.doc("Sale", "5", at, true), e.doc("Sale", "3", at, true)
		if code := qty(second, "4"); code != 200 || from() != nil {
			t.Fatalf("oxirgi sotuv tahriri: %d, belgi %v", code, from())
		}
		if code := qty(first, "50"); code != http.StatusUnprocessableEntity || from() != nil {
			t.Fatalf("rad etilgan tahrir: %d, belgi %v", code, from())
		}
		if code := qty(first, "4"); code != 200 || from() != at {
			t.Errorf("birinçi sotuv tahriri: %d, belgi %v, kutilgan %s", code, from(), at)
		}
	})
}

// Savdo: tovar qatorlari har safar boşqa, bir vaqtda tahrir, ötkaziş va bekor qiliş.
func TestEdit_SavdoConcurrent(t *testing.T) {
	for _, pg := range []bool{false, true} {
		t.Run(fmt.Sprintf("pg=%v", pg), func(t *testing.T) {
			e, srv := savdoStore(t, pg)
			_, it := doJSON(t, "GET", e.ts.URL+"/api/v1/catalogs/Items/"+e.item, nil)
			unit := it["unit"]
			if unit == nil {
				unit = it["fields"].(map[string]any)["unit"]
			}
			items := []string{e.item}
			for i := range 4 {
				_, b := doJSON(t, "POST", e.ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": fmt.Sprint("T", i), "sku": fmt.Sprint("T-", i), "unit": unit})
				items = append(items, b["id"].(string))
			}
			random := func(r *rand.Rand, kind string) map[string]any {
				var rows []map[string]any
				for range 1 + r.Intn(3) {
					rows = append(rows, e.row(items[r.Intn(5)], fmt.Sprint(1+r.Intn(9)), "100.00"))
				}
				return e.body(kind, fmt.Sprintf("2026-01-%02dT%02d:00:00Z", 1+r.Intn(20), 8+r.Intn(4)), rows...)
			}
			r0 := rand.New(rand.NewSource(9))
			type d struct{ kind, id string }
			var docs []d
			for i := range 24 {
				kind := map[bool]string{true: "Purchase", false: "Sale"}[i < 14]
				_, b := doJSON(t, "POST", e.ts.URL+"/api/v1/documents/"+kind, random(r0, kind))
				docs = append(docs, d{kind, b["id"].(string)})
				doJSON(t, "POST", e.ts.URL+"/api/v1/documents/"+kind+"/"+b["id"].(string)+"/post", map[string]any{})
			}
			db, _ := storeDB(srv)
			deadlocks := func() (n int64) {
				if pg {
					_ = db.QueryRow("SELECT deadlocks FROM pg_stat_database WHERE datname = current_database()").Scan(&n)
				}
				return
			}
			var restarts, slowest atomic.Int64
			srv.editTest.restarted = func() { restarts.Add(1) }
			was, codes, mu, wg := deadlocks(), map[string]int{}, sync.Mutex{}, sync.WaitGroup{}
			until := time.Now().Add(3 * time.Second)
			for w := range 8 {
				wg.Go(func() {
					r := rand.New(rand.NewSource(int64(w) + 100))
					for time.Now().Before(until) {
						x := docs[r.Intn(len(docs))]
						op, b := "repost", any(random(r, x.kind))
						switch r.Intn(6) {
						case 0:
							op, b = "unpost", nil
						case 1:
							op, b = "post", map[string]any{}
						}
						at := time.Now()
						c, m := callCtx(context.Background(), "POST", e.ts.URL+"/api/v1/documents/"+x.kind+"/"+x.id+"/"+op, b)
						slowest.Store(max(slowest.Load(), time.Since(at).Milliseconds()))
						mu.Lock()
						codes[fmt.Sprintf("%s %d %v", op, c, m["code"])]++
						mu.Unlock()
						if c >= 500 || c < 0 {
							t.Errorf("%s: %d %v", op, c, m)
							return
						}
					}
				})
			}
			wg.Wait()
			t.Logf("%v; qaytadan boşlaş %d, eng uzoq javob %d ms", codes, restarts.Load(), slowest.Load())
			if n := deadlocks() - was; n != 0 {
				t.Errorf("deadlock: %d", n)
			}
			if bad, err := srv.Store.(rvChecker).CheckTotals(t.Context()); err != nil || len(bad) > 0 {
				t.Errorf("jamlanma: %v %v", bad, err)
			}
			for k, v := range e.batches() {
				if v[0] == '-' {
					t.Errorf("manfiy partiya %s: %s", k, v)
				}
			}
		})
	}
}
