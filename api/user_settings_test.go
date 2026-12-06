package api

import (
	"net/http"
	"path/filepath"
	"testing"
)

// Foydalanuvchi sozlamalari (2026-12-01, B4): har foydalanuvchi faqat o'zinikini ko'radi.
func TestSQLite_UserSettings(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	ts := testServerSQLiteSavdoWith(t, func(s *Server) { s.AuthPath = authPath })
	base := ts.URL
	const pw = "correct-horse-1"
	// Ochiq rejim — "anon".
	if code, b := rbacCall(t, "PUT", base+"/api/v1/settings/user/report/Debts", "", map[string]any{"hidden": []string{"payable"}}); code != http.StatusOK {
		t.Fatalf("anon PUT: %d %v", code, b)
	}
	if code, b := rbacCall(t, "POST", base+"/api/v1/users", "", map[string]any{"name": "boss", "password": pw}); code != http.StatusCreated {
		t.Fatalf("admin: %d %v", code, b)
	}
	admin := rbacLogin(t, base, "boss", pw)
	if code, b := rbacCall(t, "POST", base+"/api/v1/users", admin, map[string]any{"name": "sotuvchi", "password": pw, "roles": []string{"Seller"}}); code != http.StatusCreated {
		t.Fatalf("user: %d %v", code, b)
	}
	seller := rbacLogin(t, base, "sotuvchi", pw)
	if code, _ := rbacCall(t, "PUT", base+"/api/v1/settings/user/report/Debts", seller, map[string]any{"order": []string{"receivable"}, "filters": map[string]any{}}); code != http.StatusOK {
		t.Fatalf("seller PUT: %d", code)
	}
	if _, b := rbacCall(t, "GET", base+"/api/v1/settings/user/report/Debts", seller, nil); b["order"] == nil || b["hidden"] != nil {
		t.Errorf("seller GET: %v", b)
	}
	if _, b := rbacCall(t, "GET", base+"/api/v1/settings/user/report/Debts", admin, nil); len(b) != 0 {
		t.Errorf("admin boshqaning sozlamasini ko'rdi: %v", b)
	}
	if code, _ := rbacCall(t, "GET", base+"/api/v1/settings/user/report/Debts", "", nil); code != http.StatusUnauthorized {
		t.Errorf("tokensiz: %d", code)
	}
	if code, _ := rbacCall(t, "GET", base+"/api/v1/settings/user/nope/Debts", seller, nil); code != http.StatusBadRequest {
		t.Errorf("noto'g'ri scope: %d", code)
	}
}

// Umumiy hisobot variantlari (2026-12-01): o'qish — hamma, yozish — faqat admin.
func TestSQLite_SharedReportVariants(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	ts := testServerSQLiteSavdoWith(t, func(s *Server) { s.AuthPath = authPath })
	base := ts.URL
	const pw = "correct-horse-1"
	rbacCall(t, "POST", base+"/api/v1/users", "", map[string]any{"name": "boss", "password": pw})
	admin := rbacLogin(t, base, "boss", pw)
	rbacCall(t, "POST", base+"/api/v1/users", admin, map[string]any{"name": "seller", "password": pw, "roles": []string{"Seller"}})
	seller := rbacLogin(t, base, "seller", pw)
	body := map[string]any{"list": []any{map[string]any{"name": "Oylik", "st": map[string]any{"pivot": "period"}}}}
	if code, b := rbacCall(t, "PUT", base+"/api/v1/settings/shared/report_variants/SalesByMonth", seller, body); code != http.StatusForbidden {
		t.Errorf("sotuvchi umumiy variant yozdi: %d %v", code, b)
	}
	if code, b := rbacCall(t, "PUT", base+"/api/v1/settings/shared/report_variants/SalesByMonth", admin, body); code != http.StatusOK && code != http.StatusNoContent {
		t.Fatalf("admin: %d %v", code, b)
	}
	code, got := rbacCall(t, "GET", base+"/api/v1/settings/shared/report_variants/SalesByMonth", seller, nil)
	if l, _ := got["list"].([]any); code != http.StatusOK || len(l) != 1 {
		t.Errorf("sotuvchi o'qiy olmadi: %d %v", code, got)
	}
	// B81 (2026-12-06): umumiy menyu sozlamasi — yozish faqat admin, o'qish hamma.
	menu := map[string]any{"hidden": []any{"document:Sale"}, "order": []any{"Sales"}}
	if code, b := rbacCall(t, "PUT", base+"/api/v1/settings/shared/menu/main", seller, menu); code != http.StatusForbidden {
		t.Errorf("sotuvchi umumiy menyuni yozdi: %d %v", code, b)
	}
	if code, b := rbacCall(t, "PUT", base+"/api/v1/settings/shared/menu/main", admin, menu); code != http.StatusOK && code != http.StatusNoContent {
		t.Fatalf("admin menyu: %d %v", code, b)
	}
	code, got = rbacCall(t, "GET", base+"/api/v1/settings/shared/menu/main", seller, nil)
	if h, _ := got["hidden"].([]any); code != http.StatusOK || len(h) != 1 {
		t.Errorf("sotuvchi umumiy menyuni o'qiy olmadi: %d %v", code, got)
	}
	// Boshqa umumiy scope'lar hamon rad etiladi.
	if code, _ := rbacCall(t, "GET", base+"/api/v1/settings/shared/list/x", admin, nil); code != http.StatusBadRequest {
		t.Errorf("umumiy list sozlamasi: %d", code)
	}
}
