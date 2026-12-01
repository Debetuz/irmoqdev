package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Uzluksiz raqamlash (2026-10-02, `numbering.assign: post`) — demo sxemadagi Expense:
// qoralama raqamsiz, raqam o'tkazishda beriladi, muvaffaqiyatsiz o'tkazish uni sarflamaydi,
// Unpost raqamni qaytarmaydi va qayta o'tkazishda u o'zgarmaydi.

func TestSQLite_GaplessNumbering(t *testing.T) {
	runGaplessNumbering(t, testServerSQLiteDemo(t, nil))
}

func TestIntegration_GaplessNumbering(t *testing.T) {
	runGaplessNumbering(t, testServerPostgresDemo(t, nil))
}

func runGaplessNumbering(t *testing.T, ts *httptest.Server) {
	supplier := demoCounterparty(t, ts, "Yetkazuvchi")
	_, accounts := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/charts/Main", nil)
	ids := map[string]string{}
	for _, a := range accounts {
		ids[a["code"].(string)], _ = a["id"].(string)
	}
	create := func(code string) string {
		t.Helper()
		resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Expense", map[string]any{
			"header": map[string]any{"supplier": supplier, "account": ids[code], "amount": "10.00", "note": "n"}, "sections": map[string]any{},
		})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("create: %d %v", resp.StatusCode, body)
		}
		return body["id"].(string)
	}
	base := ts.URL + "/api/v1/documents/Expense/"
	number := func(id string) any {
		_, got := doJSON(t, http.MethodGet, base+id, nil)
		return got["header"].(map[string]any)["number"]
	}
	post := func(id string) (int, map[string]any) {
		resp, body := doJSON(t, http.MethodPost, base+id+"/post", map[string]any{"period": "2026-09-10T09:00:00Z"})
		return resp.StatusCode, body
	}

	good, bad := create("9410"), create("9400") // 9400 — guruh hisob: skript rad etiladi
	if number(good) != nil || number(bad) != nil {
		t.Fatalf("qoralama raqamsiz bo'lishi kerak: %v %v", number(good), number(bad))
	}

	if code, _ := post(bad); code == http.StatusOK {
		t.Fatal("guruh hisobga provodka o'tmasligi kerak edi")
	}
	if number(bad) != nil {
		t.Fatalf("muvaffaqiyatsiz o'tkazish raqam sarflamasligi kerak: %v", number(bad))
	}

	code, body := post(good)
	if code != http.StatusOK || body["number"] != "XAR-2026-000001" {
		t.Fatalf("birinchi o'tkazish: %d %v (raqam XAR-2026-000001 kutilgandi — teshik yo'q)", code, body)
	}
	if number(good) != "XAR-2026-000001" {
		t.Errorf("hujjat raqami = %v", number(good))
	}

	// Unpost raqamni qaytarmaydi; qayta o'tkazishda u o'zgarmaydi va yangi raqam berilmaydi.
	if resp, b := doJSON(t, http.MethodPost, base+good+"/unpost", nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("unpost: %d %v", resp.StatusCode, b)
	}
	if number(good) != "XAR-2026-000001" {
		t.Errorf("Unpost raqamni o'zgartirdi: %v", number(good))
	}
	code, body = post(good)
	if code != http.StatusOK || body["number"] != "" {
		t.Fatalf("qayta o'tkazish: %d %v (yangi raqam berilmasligi kerak)", code, body)
	}
	if number(good) != "XAR-2026-000001" {
		t.Errorf("qayta o'tkazishdan keyin raqam = %v", number(good))
	}

	// Keyingi hujjat — keyingi raqam (bekor bo'lgan urinish teshik qoldirmadi).
	next := create("9420")
	if code, body := post(next); code != http.StatusOK || body["number"] != "XAR-2026-000002" {
		t.Fatalf("ikkinchi hujjat: %d %v", code, body)
	}
}
