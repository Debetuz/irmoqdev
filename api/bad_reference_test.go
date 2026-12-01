package api

import (
	"net/http"
	"strings"
	"testing"
)

// Mavjud bo'lmagan ma'lumotnoma yozuviga havola: 400 bad_reference, xabarda maydon va qiymat.
func TestBadReference_NamesFieldAndValue(t *testing.T) {
	ts := testServerSQLiteDemo(t, nil)
	missing := "33333333-3333-3333-3333-333333333333"
	resp, body := doJSON(t, "POST", ts.URL+"/api/v1/catalogs/Items",
		map[string]any{"title": "Olma", "unit": missing, "price": "1.00"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status=%d (kutilgan 400): %v", resp.StatusCode, body)
	}
	if body["code"] != "bad_reference" {
		t.Errorf("code=%v", body["code"])
	}
	msg, _ := body["error"].(string)
	if !strings.Contains(msg, "unit") || !strings.Contains(msg, missing) {
		t.Errorf("xabar maydon va qiymatni nomlamadi: %q", msg)
	}
}
