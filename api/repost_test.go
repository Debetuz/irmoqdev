package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Ketma-ketlikni tiklash (2026-12-01, Savdo S4/P6): orqa sanali kirim -> FIFO tannarx qayta hisoblanadi;
// xato holatida navbat saqlanadi, hujjat tuzatilgach davom etiladi.

func TestSQLite_Savdo_Repost(t *testing.T)      { runSavdoRepost(t, testServerSQLiteSavdo(t)) }
func TestIntegration_Savdo_Repost(t *testing.T) { runSavdoRepost(t, testServerPostgresSavdo(t)) }

func runSavdoRepost(t *testing.T, ts *httptest.Server) {
	e := newSavdoEnv(t, ts)
	status := func() map[string]any {
		t.Helper()
		resp, b := doJSON(t, http.MethodGet, ts.URL+"/api/v1/repost", nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("repost status: %d %v", resp.StatusCode, b)
		}
		return b
	}
	cost := func(docID string) string {
		t.Helper()
		p := e.profit(docID)
		if len(p) != 1 {
			t.Fatalf("GrossProfit(%s) = %v", docID, p)
		}
		return p[0]
	}

	p1 := e.doc("Purchase", "5", "100.00")
	e.mustPost("Purchase", p1, "2026-01-05T09:00:00Z")
	s1 := e.doc("Sale", "3", "150.00")
	e.mustPost("Sale", s1, "2026-01-10T09:00:00Z")
	if got := cost(s1); got != "3/450/300" {
		t.Fatalf("S1 dastlab = %s", got)
	}
	if st := status(); st["sequence_from"] != nil {
		t.Fatalf("ketma-ketlik buzilmagan bo'lishi kerak: %v", st)
	}

	// Orqa sanali kirim (2-yanvar, arzonroq) — S1 tannarxi eskirdi.
	p0 := e.doc("Purchase", "5", "80.00")
	e.mustPost("Purchase", p0, "2026-01-02T09:00:00Z")
	if st := status(); st["sequence_from"] != "2026-01-02T09:00:00Z" {
		t.Fatalf("sequence_from = %v", st["sequence_from"])
	}
	resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/repost", map[string]any{})
	if resp.StatusCode != http.StatusOK || b["done"] != true || b["reposted"] != float64(3) {
		t.Fatalf("repost: %d %v", resp.StatusCode, b)
	}
	if got := cost(s1); got != "3/450/240" { // eng eski partiya endi 80 lik
		t.Errorf("S1 qayta hisoblangach = %s (kutilgan 3/450/240)", got)
	}
	if st := status(); st["sequence_from"] != nil || st["pending"] != float64(0) {
		t.Errorf("tugagach holat = %v", st)
	}
	if b := e.batches(); b["2026-01-02"] != "2/160" || b["2026-01-05"] != "5/500" {
		t.Errorf("partiyalar = %v", b)
	}

	// Xato: orqa sanali sotuv (3-yanvar) 6 dona — o'tkazishda joriy qoldiq yetadi, lekin o'sha sanada faqat 5 bor.
	s0 := e.doc("Sale", "6", "150.00")
	e.mustPost("Sale", s0, "2026-01-03T09:00:00Z")
	resp, b = doJSON(t, http.MethodPost, ts.URL+"/api/v1/repost", map[string]any{})
	if resp.StatusCode != http.StatusOK || b["done"] != false {
		t.Fatalf("xatoli repost: %d %v", resp.StatusCode, b)
	}
	if f, _ := b["failed"].(map[string]any); f == nil || f["id"] != s0 {
		t.Fatalf("failed = %v", b["failed"])
	}
	if st := status(); st["pending"] != float64(3) {
		t.Errorf("navbat = %v", st)
	}
	// Navbat bor — yangi ishga tushirish rad etiladi, faqat davom ettirish.
	if resp, _ := doJSON(t, http.MethodPost, ts.URL+"/api/v1/repost", map[string]any{"from": "2026-01-01T00:00:00Z"}); resp.StatusCode != http.StatusConflict {
		t.Errorf("navbat ustidan yangi: %d", resp.StatusCode)
	}
	// Sotuvni tuzatish (endi o'tkazilmagan — tahrirlanadi): 5 dona.
	resp, cur := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/Sale/"+s0, nil)
	if resp.StatusCode != http.StatusOK || cur["header"].(map[string]any)["posted"] != false {
		t.Fatalf("s0: %d %v", resp.StatusCode, cur)
	}
	if resp, b := doJSON(t, http.MethodPut, ts.URL+"/api/v1/documents/Sale/"+s0, map[string]any{
		"header":   map[string]any{},
		"sections": map[string]any{"rows": []map[string]any{{"item": e.item, "quantity": "5", "price": "150.00", "amount": "750.00"}}},
		"version":  cur["header"].(map[string]any)["version"],
	}); resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		t.Fatalf("tuzatish: %d %v", resp.StatusCode, b)
	}
	resp, b = doJSON(t, http.MethodPost, ts.URL+"/api/v1/repost", map[string]any{"continue": true})
	if resp.StatusCode != http.StatusOK || b["done"] != true {
		t.Fatalf("davom: %d %v", resp.StatusCode, b)
	}
	if got := cost(s0); got != "5/750/400" {
		t.Errorf("S0 = %s", got)
	}
	if got := cost(s1); got != "3/450/300" { // 2-yanvar partiyasi S0 ga ketdi, S1 — 100 lik
		t.Errorf("S1 = %s", got)
	}
}
