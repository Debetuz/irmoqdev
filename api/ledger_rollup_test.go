package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Guruh hisoblar yig'indisi (2026-09-19): POST /ledgers/{name}/balances {"rollup": true} —
// guruh hisob uchun barcha barg avlodlari balansining aniq yig'indisi. Demo sxema, ikkala backend.

func TestSQLite_LedgerRollup(t *testing.T) { runLedgerRollup(t, testServerSQLiteDemo(t, fixedNow)) }

func TestIntegration_LedgerRollup(t *testing.T) {
	runLedgerRollup(t, testServerPostgresDemo(t, fixedNow))
}

func runLedgerRollup(t *testing.T, ts *httptest.Server) {
	supplier := demoCounterparty(t, ts, "Yetkazuvchi")
	_, accounts := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/charts/Main", nil)
	ids := map[string]string{}
	for _, a := range accounts {
		ids[a["code"].(string)], _ = a["id"].(string)
	}
	expense := func(code, amount, period string) {
		t.Helper()
		resp, doc := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Expense", map[string]any{
			"header": map[string]any{"supplier": supplier, "account": ids[code], "amount": amount, "note": "n"}, "sections": map[string]any{},
		})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("Expense %s: %d %v", code, resp.StatusCode, doc)
		}
		if resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Expense/"+doc["id"].(string)+"/post", map[string]any{"period": period}); resp.StatusCode != http.StatusOK {
			t.Fatalf("Expense post %s: %d %v", code, resp.StatusCode, body)
		}
	}
	expense("9410", "100.00", "2026-09-01T09:00:00Z")
	expense("9420", "250.50", "2026-09-10T09:00:00Z")

	get := func(body map[string]any) map[string]map[string]any {
		t.Helper()
		resp, rows := doJSONArray(t, http.MethodPost, ts.URL+"/api/v1/ledgers/Journal/balances", body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("balances: %d %v", resp.StatusCode, rows)
		}
		out := map[string]map[string]any{}
		for _, r := range rows {
			out[r["account"].(string)] = r
		}
		return out
	}
	debit := func(r map[string]any) string { return r["debit"].(map[string]any)["amount"].(string) }

	// rollup: acc_94 (guruh) = 9410 + 9420; acc_29 (guruh, provodkasiz) — topilmadi.
	got := get(map[string]any{"resources": []string{"amount"}, "accounts": []string{"acc_94", "acc_9410", "acc_9420", "acc_29"}, "rollup": true})
	if got["acc_94"]["found"] != true || debit(got["acc_94"]) != "350.50" || got["acc_94"]["net"].(map[string]any)["amount"] != "350.50" {
		t.Errorf("guruh yig'indisi: %v", got["acc_94"])
	}
	if debit(got["acc_9410"]) != "100.00" || debit(got["acc_9420"]) != "250.50" {
		t.Errorf("barg hisoblar o'zgarmasligi kerak: %v %v", got["acc_9410"], got["acc_9420"])
	}
	if got["acc_29"]["found"] != false {
		t.Errorf("provodkasiz guruh 'topilmadi' bo'lishi kerak: %v", got["acc_29"])
	}
	// rollup'siz — guruhning o'z balansi yo'q (guruhga provodka yozilmaydi).
	if got = get(map[string]any{"resources": []string{"amount"}, "accounts": []string{"acc_94"}}); got["acc_94"]["found"] != false {
		t.Errorf("rollup'siz guruh topilmasligi kerak: %v", got["acc_94"])
	}
	// Sanaga: 5-sentabrda faqat 9410 (100.00) bor.
	got = get(map[string]any{"resources": []string{"amount"}, "accounts": []string{"acc_94"}, "rollup": true, "as_of": "2026-09-05T00:00:00Z"})
	if debit(got["acc_94"]) != "100.00" {
		t.Errorf("as_of + rollup: %v", got["acc_94"])
	}
}
