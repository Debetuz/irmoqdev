package api

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// materializeSetup - bitta ötkazilgan xarajat; natija - mapping yozadigan manzil va nişon registrdagi hisob qulfi kaliti.
func materializeSetup(t *testing.T, e *repostEnv) (url string, body map[string]any, key storage.LockKey) {
	t.Helper()
	cp := demoCounterparty(t, e.ts, "K")
	_, accs := doJSONArray(t, http.MethodGet, e.ts.URL+"/api/v1/charts/Main", nil)
	acc := ""
	for _, a := range accs {
		if a["code"] == "9410" {
			acc, _ = a["id"].(string)
		}
	}
	id := e.create("documents/Expense", map[string]any{"header": map[string]any{"supplier": cp, "account": acc, "amount": "10.00", "note": "n"}, "sections": map[string]any{}})
	if c, r := e.call("POST", "documents/Expense/"+id+"/post", map[string]any{"period": "2026-01-05T09:00:00Z"}); c != http.StatusOK {
		t.Fatalf("post: %d %v", c, r)
	}
	url, body = "chart-mappings/NationalToIFRS/materialize", map[string]any{"ledger": "Journal", "into": "JournalIFRS"}
	if c, r := e.call("POST", url, body); c != http.StatusOK || r["written"] != float64(1) {
		t.Fatalf("birinçi yoziş: %d %v", c, r)
	}
	recs, err := e.srv.Store.Find(t.Context(), storage.Query{Table: postgres.LedgerTable("JournalIFRS")})
	if err != nil || len(recs) != 1 {
		t.Fatalf("nişon registr: %d %v", len(recs), err)
	}
	return url, body, storage.LockKey{Register: "ledger:JournalIFRS", Key: storage.BalanceKey{Dims: map[string]any{"account": recs[0].Fields["debit_account"]}}}
}

// Pulda bitta ulaniş: mapping öz tranzaksiyasi içida boşqa ulaniş söramaydi, aks holda özini kutib qoladi.
func TestMappingMaterialize_PoolOfOne(t *testing.T) {
	eachStore(t, demoSchema, func(t *testing.T, e *repostEnv, pg bool) {
		url, body, _ := materializeSetup(t, e)
		db, _ := storeDB(e.srv)
		db.SetMaxOpenConns(1)
		ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
		defer cancel()
		c, r := callCtx(ctx, http.MethodPost, e.ts.URL+"/api/v1/"+url, body)
		if c != http.StatusOK || r["written"] != float64(1) || r["replaced"] != float64(1) {
			t.Fatalf("bitta ulaniş bilan: %d %v", c, r)
		}
	})
}

// Qulflar tartibi: hisob kalitlari, keyin sozlamalar. Aks holda mapping sozlamalar qulfini uşlab hisobni, tahrir esa hisobni
// uşlab sozlamalarni kutadi (ketma-ketlik belgisini yozadigan tahrir).
func TestMappingMaterialize_LockOrder(t *testing.T) {
	pgOnly(t)
	var srv *Server
	ts := testServerPostgresReg(t, demoSchema(t), nil, func(s *Server) { srv = s })
	e := &repostEnv{t: t, ts: ts, srv: srv}
	url, body, key := materializeSetup(t, e)
	db, _ := storeDB(srv)
	ctx := t.Context()
	tx, err := srv.Store.BeginTx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := tx.Lock(ctx, []storage.LockKey{key}); err != nil {
		t.Fatal(err)
	}
	done := make(chan int, 1)
	go func() {
		c, _ := callCtx(ctx, http.MethodPost, ts.URL+"/api/v1/"+url, body)
		done <- c
	}()
	waitBlocked(t, db, 1)
	err = storage.GuardSettings(ctx, tx, true)
	_ = tx.Rollback(ctx)
	if c := <-done; err != nil || c != http.StatusOK {
		t.Fatalf("özaro kutiş: hisob kalitini uşlagan amal %v, mapping %d", err, c)
	}
}
