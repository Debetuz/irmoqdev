package api

import (
	"net/http"
	"path/filepath"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

// /metadata `ui` (2026-12-06): app.yaml `ui:` standartlari va ro'yxatlar.
func TestSQLite_MetadataUI(t *testing.T) {
	ts := testServerSQLiteSavdo(t)
	_, b := rbacCall(t, "GET", ts.URL+"/api/v1/metadata", "", nil)
	ui, _ := b["ui"].(map[string]any)
	if ui == nil || ui["theme"] != "default" || ui["form_actions"] != "bottom" {
		t.Fatalf("standart ui = %v", b["ui"])
	}
	if th, _ := ui["themes"].([]any); len(th) != len(metadata.AppThemes) {
		t.Errorf("themes = %v", ui["themes"])
	}
	// Sonlar (2026-12-07): standart - til namunasi, nol kasr yashirin.
	if ui["number_group"] != "" || ui["number_decimal"] != "" || ui["number_zeros"] != "hide" {
		t.Errorf("sonlar standarti = %v", ui)
	}
	if g, _ := ui["number_groups"].([]any); len(g) != len(metadata.AppNumberGroups) {
		t.Errorf("number_groups = %v", ui["number_groups"])
	}

	// app.yaml `ui:` bo'lsa - shu qiymatlar.
	ts = testServerSQLiteSavdoWith(t, func(s *Server) {
		reg := *s.Reg
		app := *reg.App
		app.UI = metadata.AppUIDef{Theme: "1c-taxi", FormActions: "both"}
		reg.App = &app
		s.Reg = &reg
	})
	_, b = rbacCall(t, "GET", ts.URL+"/api/v1/metadata", "", nil)
	if ui, _ := b["ui"].(map[string]any); ui["theme"] != "1c-taxi" || ui["form_actions"] != "both" {
		t.Errorf("app.yaml ui = %v", b["ui"])
	}
}

// settings/{user,shared}/ui/* : foydalanuvchi o'zinikini, administrator hamma uchun yozadi.
func TestSQLite_UISettings(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	ts := testServerSQLiteSavdoWith(t, func(s *Server) { s.AuthPath = authPath })
	base := ts.URL
	const pw = "correct-horse-1"
	rbacCall(t, "POST", base+"/api/v1/users", "", map[string]any{"name": "boss", "password": pw})
	admin := rbacLogin(t, base, "boss", pw)
	rbacCall(t, "POST", base+"/api/v1/users", admin, map[string]any{"name": "seller", "password": pw, "roles": []string{"Seller"}})
	seller := rbacLogin(t, base, "seller", pw)

	// Foydalanuvchi sozlamasi - har kim o'zi uchun.
	if code, b := rbacCall(t, "PUT", base+"/api/v1/settings/user/ui/theme", seller, map[string]any{"theme": "emerald"}); code != http.StatusOK && code != http.StatusNoContent {
		t.Fatalf("seller theme: %d %v", code, b)
	}
	if code, b := rbacCall(t, "PUT", base+"/api/v1/settings/user/ui/form_actions", seller, map[string]any{"form_actions": "top"}); code != http.StatusOK && code != http.StatusNoContent {
		t.Fatalf("seller form_actions: %d %v", code, b)
	}
	if _, b := rbacCall(t, "GET", base+"/api/v1/settings/user/ui/theme", seller, nil); b["theme"] != "emerald" {
		t.Errorf("seller theme o'qish: %v", b)
	}
	if _, b := rbacCall(t, "GET", base+"/api/v1/settings/user/ui/theme", admin, nil); len(b) != 0 {
		t.Errorf("admin boshqaning mavzusini ko'rdi: %v", b)
	}

	// Umumiy sozlama - yozish faqat admin, o'qish hamma.
	if code, _ := rbacCall(t, "PUT", base+"/api/v1/settings/shared/ui/theme", seller, map[string]any{"theme": "graphite"}); code != http.StatusForbidden {
		t.Errorf("sotuvchi umumiy mavzuni yozdi: %d", code)
	}
	if code, b := rbacCall(t, "PUT", base+"/api/v1/settings/shared/ui/theme", admin, map[string]any{"theme": "graphite"}); code != http.StatusOK && code != http.StatusNoContent {
		t.Fatalf("admin umumiy mavzu: %d %v", code, b)
	}
	if code, b := rbacCall(t, "GET", base+"/api/v1/settings/shared/ui/theme", seller, nil); code != http.StatusOK || b["theme"] != "graphite" {
		t.Errorf("sotuvchi umumiy mavzuni o'qiy olmadi: %d %v", code, b)
	}
}
