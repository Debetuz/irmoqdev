package api

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// B3: PostgreSQL, default pool (25, the pool irmoqapi itself opens): N clients post an expense on the same stock at once,
// register declared `non_negative: {unless: const}` as configs/savdo does.
func rvRaw(ctx context.Context, method, url string, body any, hdr map[string]string) (int, map[string]any, error) {
	b, _ := json.Marshal(body)
	req, _ := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	d, _ := io.ReadAll(resp.Body)
	var m map[string]any
	_ = json.Unmarshal(d, &m)
	return resp.StatusCode, m, nil
}

func rvPoolServer(t *testing.T, nn string) (*httptest.Server, *postgres.Engine, *Server) {
	dsn := os.Getenv("IRMOQ_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip()
	}
	fs := rvMoveFS(nn)
	fs["constants/main.yaml"] = rvFile("kind: constants\nconstants:\n  - {name: allow_negative, type: bool}\n")
	reg := rvLoad(t, fs)
	db, _ := sql.Open("postgres", dsn)
	freshSchema(t, db, reg)
	db.Close()
	eng, err := postgres.Open(dsn) // product pool settings
	if err != nil {
		t.Fatal(err)
	}
	eng.ConfigureTotals(reg)
	srv := NewServer(reg, eng)
	ts := httptest.NewServer(srv.Routes())
	return ts, eng, srv
}

func TestReview_PoolDeadlock(t *testing.T) {
	for _, nn := range []string{", non_negative: true", ", non_negative: {unless: allow_negative}"} {
		for _, n := range []int{20, 40} {
			t.Run(fmt.Sprintf("%s_%d", nn, n), func(t *testing.T) {
				ts, eng, srv := rvPoolServer(t, nn)
				e := &repostEnv{t: t, ts: ts, srv: srv}
				mk := func(kind, qty string) string {
					return e.create("documents/Move", map[string]any{"header": map[string]any{"date": "2026-03-01T10:00:00Z"}, "sections": map[string]any{"rows": []any{rvRow(kind, "A", "x", qty, "1")}}})
				}
				if c, b := e.call("POST", "documents/Move/"+mk("receipt", "10")+"/post", map[string]any{}); c != 200 {
					t.Fatal(c, b)
				}
				ids := make([]string, n)
				for i := range ids {
					ids[i] = mk("expense", "1")
				}
				var wg sync.WaitGroup
				var mu sync.Mutex
				res := map[string]int{}
				start := time.Now()
				for _, id := range ids {
					wg.Add(1)
					go func() {
						defer wg.Done()
						ctx, c := context.WithTimeout(context.Background(), 20*time.Second)
						defer c()
						code, b, err := rvRaw(ctx, "POST", ts.URL+"/api/v1/documents/Move/"+id+"/post", map[string]any{}, nil)
						k := fmt.Sprint(code, " ", b["code"])
						if err != nil {
							k = "client timeout 20s"
						} else if code != 200 && code != 422 {
							k += " " + fmt.Sprint(b["error"])
						}
						mu.Lock()
						res[k]++
						mu.Unlock()
					}()
				}
				time.Sleep(3 * time.Second)
				st := eng.DB().Stats()
				t.Logf("after 3s: pool open=%d inUse=%d waiting=%d", st.OpenConnections, st.InUse, st.WaitCount)
				wg.Wait()
				t.Logf("n=%d took %s results=%v", n, time.Since(start).Round(time.Millisecond), res)
				time.Sleep(500 * time.Millisecond)
				if mm, err := eng.CheckTotals(context.Background()); err != nil || len(mm) > 0 {
					t.Errorf("totals: %v %v", mm, err)
				}
				if res["client timeout 20s"] > 0 {
					t.Errorf("DEADLOCK: %d requests hung", res["client timeout 20s"])
				}
				ts.CloseClientConnections()
				eng.Close()
			})
		}
	}
}
