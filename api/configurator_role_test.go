package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Rol dizayneri (2026-10-08): permissions almashtiriladi, row_access/hidden_fields saqlanadi, xatoda eski fayl qaytadi.
func TestConfiguratorRole_GetPutRoundTrip(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	file := filepath.Join(dir, "roles", "regional_seller.yaml")
	before, err := os.ReadFile(file)
	if err != nil {
		t.Skip("demo sxemada regional_seller yo'q")
	}
	resp, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/configurator/roles/RegionalSeller", nil)
	if resp.StatusCode != http.StatusOK || body["name"] != "RegionalSeller" || len(body["groups"].([]any)) < 10 {
		t.Fatalf("GET: %d %v", resp.StatusCode, body)
	}
	// Yangi ruxsatlar: faqat hisobotlarni ishga tushirish.
	resp, body = doJSON(t, http.MethodPut, ts.URL+"/api/v1/configurator/roles/RegionalSeller", map[string]any{
		"permissions": map[string]any{"reports": map[string]any{"*": []string{"run"}}, "documents": map[string]any{"Sale": []string{"read"}}, "registers": map[string]any{"Stock": []string{"read"}}, "catalogs": map[string]any{"Items": []string{}}},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT: %d %v", resp.StatusCode, body)
	}
	after, _ := os.ReadFile(file)
	if !strings.Contains(string(after), "row_access") || strings.Contains(string(after), "Items: []") {
		t.Errorf("row_access saqlanishi va bo'sh yozuv tashlanishi kerak:\n%s", after)
	}
	_, body = doJSON(t, http.MethodGet, ts.URL+"/api/v1/configurator/roles/RegionalSeller", nil)
	for _, g := range body["groups"].([]any) {
		gm := g.(map[string]any)
		if gm["group"] == "reports" && len(gm["grants"].(map[string]any)["*"].([]any)) != 1 {
			t.Errorf("hisobotlar ruxsati: %v", gm["grants"])
		}
	}
	// Noto'g'ri amal — 400 va fayl o'zgarmaydi.
	cur, _ := os.ReadFile(file)
	resp, _ = doJSON(t, http.MethodPut, ts.URL+"/api/v1/configurator/roles/RegionalSeller", map[string]any{
		"permissions": map[string]any{"registers": map[string]any{"Stock": []string{"write"}}},
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("noto'g'ri amal: %d", resp.StatusCode)
	}
	if now, _ := os.ReadFile(file); string(now) != string(cur) {
		t.Error("xatoda fayl eski holatida qolishi kerak")
	}
	_ = before
	if resp, _ := doJSON(t, http.MethodGet, ts.URL+"/api/v1/configurator/roles/Nope", nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("noma'lum rol: %d", resp.StatusCode)
	}
}

// RLS va yashirin maydonlar rol dizaynerida (2026-10-08).
func TestConfiguratorRole_RowAccessAndHidden(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	url := ts.URL + "/api/v1/configurator/roles/RegionalSeller"
	_, body := doJSON(t, http.MethodGet, url, nil)
	ra, _ := body["row_access"].(map[string]any)
	if ra == nil || ra["documents"] == nil {
		t.Fatalf("row_access qaytishi kerak: %v", body["row_access"])
	}
	if body["fields"].(map[string]any)["documents"].(map[string]any)["Sale"] == nil {
		t.Errorf("maydon nomlari ro'yxati yo'q: %v", body["fields"])
	}
	// permissions'ni o'zgartirmasdan yashirin maydon qo'shamiz, row_access'ni almashtiramiz.
	perms := map[string]any{}
	for _, g := range body["groups"].([]any) {
		gm := g.(map[string]any)
		if gr := gm["grants"].(map[string]any); len(gr) > 0 {
			perms[gm["group"].(string)] = gr
		}
	}
	resp, out := doJSON(t, http.MethodPut, url, map[string]any{
		"permissions":   perms,
		"row_access":    map[string]any{"documents": map[string]any{"Sale": []any{map[string]any{"field": "customer", "value": "abc"}}}},
		"hidden_fields": map[string]any{"catalogs": map[string]any{"Items": []string{"title"}}},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT: %d %v", resp.StatusCode, out)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "roles", "regional_seller.yaml"))
	if !strings.Contains(string(raw), "hidden_fields") || !strings.Contains(string(raw), "value: abc") {
		t.Errorf("yozilmadi:\n%s", raw)
	}
	// row_access bo'sh obyekt bilan olib tashlanadi, hidden_fields yuborilmasa saqlanadi.
	resp, out = doJSON(t, http.MethodPut, url, map[string]any{"permissions": perms, "row_access": map[string]any{}})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT2: %d %v", resp.StatusCode, out)
	}
	raw, _ = os.ReadFile(filepath.Join(dir, "roles", "regional_seller.yaml"))
	if strings.Contains(string(raw), "row_access") || !strings.Contains(string(raw), "hidden_fields") {
		t.Errorf("row_access olib tashlanib, hidden_fields qolishi kerak:\n%s", raw)
	}
}
