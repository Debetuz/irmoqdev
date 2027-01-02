package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Debetuz/irmoqdev/storage"
)

// hookStore — skript hisob qoldig'ini o'qigandan KEYIN (tranzaksiyadan oldin) bir marta hook'ni ishga tushiradi:
// "boshqa hujjat o'qish bilan qulf orasida qoldiqni o'zgartirdi" holatini taqlid qiladi.
type hookStore struct {
	storage.Engine
	storage.EventPreparer
	hook func()
}

func (h *hookStore) BatchGetLedgerBalances(ctx context.Context, q storage.LedgerBalanceQuery) (map[string]storage.LedgerBalance, error) {
	res, err := h.Engine.BatchGetLedgerBalances(ctx, q)
	if fn := h.hook; fn != nil && err == nil {
		h.hook = nil
		fn()
	}
	return res, err
}

// Smart Retry (2026-10-02): skript 100.00 kreditorlik qarzini ko'rib 90.00 zachyotni o'tkazmoqchi; o'qish bilan qulf orasida boshqa
// zachyot 60.00 o'tadi -> micro-check farqni ko'radi, qayta urinishda skript 40.00 ko'radi va rad etadi (ortiqcha zachyot yozilmaydi).
func TestSQLite_LedgerBalances_SmartRetry(t *testing.T) { runLedgerSmartRetry(t, false) }

func TestIntegration_LedgerBalances_SmartRetry(t *testing.T) { runLedgerSmartRetry(t, true) }

func runLedgerSmartRetry(t *testing.T, pg bool) {
	var hs *hookStore
	mod := func(s *Server) {
		hs = &hookStore{Engine: s.Store, EventPreparer: s.Store.(storage.EventPreparer)}
		s.Store = hs
	}
	var ts *httptest.Server
	if pg {
		ts = testServerPostgresDemoWith(t, nil, mod)
	} else {
		ts = testServerSQLiteDemoWith(t, nil, mod)
	}
	cp := demoCounterparty(t, ts, "K")
	_, accs := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/charts/Main", nil)
	var acc9410 string
	for _, a := range accs {
		if a["code"] == "9410" {
			acc9410 = a["id"].(string)
		}
	}
	_, e := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Expense", map[string]any{"header": map[string]any{"supplier": cp, "account": acc9410, "amount": "100.00", "note": "n"}, "sections": map[string]any{}})
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Expense/"+e["id"].(string)+"/post", map[string]any{"period": "2026-01-05T09:00:00Z"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("expense: %d %v", resp.StatusCode, b)
	}
	newSettlement := func(amount string) string {
		_, d := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Settlement", map[string]any{"header": map[string]any{"counterparty": cp, "amount": amount}, "sections": map[string]any{}})
		return d["id"].(string)
	}
	big, small := newSettlement("90.00"), newSettlement("60.00")
	hs.hook = func() { // boshqa hujjat: 60.00 zachyot (hook bir martalik, rekursiya yo'q)
		if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Settlement/"+small+"/post", map[string]any{"period": "2026-01-06T09:00:00Z"}); resp.StatusCode != http.StatusOK {
			t.Errorf("hook zachyoti: %d %v", resp.StatusCode, b)
		}
	}
	resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Settlement/"+big+"/post", map[string]any{"period": "2026-01-06T09:00:00Z"})
	if resp.StatusCode != http.StatusUnprocessableEntity || b["code"] != "rejected" {
		t.Fatalf("qayta urinishda 90.00 rad etilishi kerak edi (qoldiq 40.00): %d %v", resp.StatusCode, b)
	}
	_, got := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/Settlement/"+big, nil)
	if got["header"].(map[string]any)["posted"] != false {
		t.Errorf("rad etilgan hujjat o'tkazilmagan bo'lishi kerak: %v", got["header"])
	}
}
