package api

import (
	"net/http"
	"testing"
)

// Jurnal 1C "Банковские выписки" kabi (2026-12-06): /metadata davr, filtrlar, hujjat turiga qarab ustunlar va
// qoldiq (summary) ni beradi; summary registri "qoldiq va aylanmalar" bilan hisoblanadi.
func TestSQLite_JournalStatementMetadata(t *testing.T) {
	ts := testServerSQLiteSavdo(t)
	resp, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("metadata: %d", resp.StatusCode)
	}
	var j map[string]any
	for _, x := range body["journals"].([]any) {
		if m := x.(map[string]any); m["name"] == "MoneyDocs" {
			j = m
		}
	}
	if j == nil {
		t.Fatal("MoneyDocs jurnali yo'q")
	}
	if j["period"] != "day" {
		t.Errorf("period = %v", j["period"])
	}
	if f, _ := j["filters"].([]any); len(f) != 1 || f[0] != "cash_account" {
		t.Errorf("filters = %v", j["filters"])
	}
	cols, _ := j["cols"].([]any)
	var income map[string]any
	for _, c := range cols {
		if m := c.(map[string]any); m["name"] == "income" {
			income = m
		}
	}
	if income == nil || income["from"].(map[string]any)["CashIn"] != "amount" {
		t.Errorf("income ustuni = %v", income)
	}
	sm, _ := j["summary"].(map[string]any)
	if sm == nil || sm["register"] != "Cash" || sm["resource"] != "amount" || sm["dimensions"].(map[string]any)["cash_account"] != "cash_account" {
		t.Errorf("summary = %v", j["summary"])
	}
	// Eski mijozlar uchun "columns" (faqat umumiy maydonlar) saqlanadi.
	if c, _ := j["columns"].([]any); len(c) != 3 || c[0] != "cash_account" {
		t.Errorf("columns = %v", j["columns"])
	}
}
