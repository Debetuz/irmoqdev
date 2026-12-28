package api

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Poyga testlari uçun umumiy yordamçilar: ikkala baza, haqiqiy *sql.DB va PostgreSQL'dagi kutişni aniq payqaş.

// storeDB - serverning bazasi va u PostgreSQL'mi.
func storeDB(srv *Server) (*sql.DB, bool) {
	switch e := srv.Store.(type) {
	case *postgres.Engine:
		return e.DB(), true
	case *sqlite.Engine:
		return e.DB(), false
	}
	panic("nomaʼlum baza")
}

// eachStore - test ikkala bazada: SQLite har doim, PostgreSQL IRMOQ_TEST_DATABASE_URL bölsa.
func eachStore(t *testing.T, reg func(*testing.T) *metadata.SchemaRegistry, run func(t *testing.T, e *repostEnv, pg bool)) {
	for _, b := range rvBackends() {
		t.Run(b.name, func(t *testing.T) {
			var srv *Server
			ts := b.open(t, reg(t), func(s *Server) { srv = s })
			run(t, &repostEnv{t: t, ts: ts, srv: srv}, b.name == "postgres")
		})
	}
}

// pgOnly - PostgreSQL bölmasa test ötkazib yuboriladi.
func pgOnly(t *testing.T) {
	t.Helper()
	if os.Getenv("IRMOQ_TEST_DATABASE_URL") == "" {
		t.Skip("IRMOQ_TEST_DATABASE_URL yöq")
	}
}

// waitBlocked - şu bazada n ta ulaniş qulf kutayotgan paytgaça kutadi (uxlab turmasdan aniq töxtaş nuqtasi).
func waitBlocked(t *testing.T, db *sql.DB, n int) {
	t.Helper()
	for until := time.Now().Add(10 * time.Second); time.Now().Before(until); time.Sleep(10 * time.Millisecond) {
		var got int
		if err := db.QueryRowContext(context.Background(), "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'").Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got >= n {
			return
		}
	}
	t.Fatalf("%d ta qulf kutiş körinmadi", n)
}

// callCtx - ctx bilan sörov; javob kelmasa kod -1. Boşqa gorutinadan ham çaqiriladi: testni özi töxtatmaydi.
func callCtx(ctx context.Context, method, url string, body any) (int, map[string]any) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return -1, map[string]any{"error": err.Error()}
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, rd)
	if err != nil {
		return -1, map[string]any{"error": err.Error()}
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return -1, map[string]any{"error": err.Error()}
	}
	defer resp.Body.Close()
	var m map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&m)
	return resp.StatusCode, m
}
