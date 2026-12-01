package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Hujjat holatini o'zgartirish (2026-09-19) — demo sxemadagi Expense.states
// [draft, approved] ustida, ikkala backend'da. O'tish grafigi yo'q.

func TestSQLite_DocumentState(t *testing.T) { runDocumentState(t, testServerSQLiteDemo(t, fixedNow)) }

func TestIntegration_DocumentState(t *testing.T) {
	runDocumentState(t, testServerPostgresDemo(t, fixedNow))
}

func runDocumentState(t *testing.T, ts *httptest.Server) {
	supplier := demoCounterparty(t, ts, "Yetkazuvchi")
	resp, accounts := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/charts/Main", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("hisoblar rejasi: %d", resp.StatusCode)
	}
	var accID string
	for _, a := range accounts {
		if a["code"] == "9410" {
			accID, _ = a["id"].(string)
		}
	}
	if accID == "" {
		t.Fatal("9410 hisobi topilmadi")
	}
	resp, created := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Expense", map[string]any{
		"header":   map[string]any{"supplier": supplier, "account": accID, "amount": "100.00", "note": "n"},
		"sections": map[string]any{},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("Expense: %d %v", resp.StatusCode, created)
	}
	path := ts.URL + "/api/v1/documents/Expense/" + created["id"].(string)

	stateOf := func() string {
		t.Helper()
		_, got := doJSON(t, http.MethodGet, path, nil)
		h, _ := got["header"].(map[string]any)
		s, _ := h["state"].(string)
		return s
	}
	if s := stateOf(); s != "draft" {
		t.Fatalf("boshlang'ich holat = %q, kutilgan draft", s)
	}

	post := func(state any) (int, map[string]any) {
		t.Helper()
		body := map[string]any{}
		if state != nil {
			body["state"] = state
		}
		resp, got := doJSON(t, http.MethodPost, path+"/state", body)
		return resp.StatusCode, got
	}

	if code, got := post("approved"); code != http.StatusNoContent {
		t.Fatalf("approved: %d %v", code, got)
	}
	if s := stateOf(); s != "approved" {
		t.Errorf("holat = %q, kutilgan approved", s)
	}
	// Takroriy — xato emas; grafik yo'q — orqaga qaytish ham mumkin.
	if code, got := post("approved"); code != http.StatusNoContent {
		t.Errorf("takroriy: %d %v", code, got)
	}
	if code, got := post("draft"); code != http.StatusNoContent {
		t.Errorf("orqaga: %d %v", code, got)
	}

	// Xatolar: noma'lum holat, holat berilmagan, holatsiz hujjat, noma'lum id.
	if code, got := post("zzz"); code != http.StatusBadRequest || got["code"] != "invalid_request" {
		t.Errorf("noma'lum holat: %d %v", code, got)
	}
	if code, _ := post(nil); code != http.StatusBadRequest {
		t.Errorf("holatsiz tana: %d", code)
	}
	resp, sale := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale/00000000-0000-7000-8000-000000000000/state", map[string]any{"state": "draft"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("states'siz hujjat (Sale): %d %v", resp.StatusCode, sale)
	}
	resp, nf := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Expense/00000000-0000-7000-8000-000000000000/state", map[string]any{"state": "draft"})
	if resp.StatusCode != http.StatusNotFound || nf["code"] != "not_found" {
		t.Errorf("noma'lum id: %d %v", resp.StatusCode, nf)
	}

	// O'chirishga belgilangan hujjatning holati o'zgarmaydi (409).
	if resp, got := doJSON(t, http.MethodPost, path+"/deletion-mark", map[string]any{"deleted": true}); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("belgilash: %d %v", resp.StatusCode, got)
	}
	if code, got := post("approved"); code != http.StatusConflict || got["code"] != "marked_for_deletion" {
		t.Errorf("belgilangan hujjat: %d %v", code, got)
	}
}
