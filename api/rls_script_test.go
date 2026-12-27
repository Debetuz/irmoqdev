package api

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

// Qator çeklovi skript içidagi sörovda ham işlaydi (A1, 2026-12-27): RegionalSeller forma buyruği orqali
// begona tovar qoldig'ini körmaydi.

func TestSQLite_RLS_FormCommand(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	runRLSFormCommand(t, testServerSQLiteDemoWith(t, nil, func(s *Server) { s.AuthPath = authPath }))
}

func TestIntegration_RLS_FormCommand(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	runRLSFormCommand(t, testServerPostgresDemoWith(t, nil, func(s *Server) { s.AuthPath = authPath }))
}

func runRLSFormCommand(t *testing.T, ts *httptest.Server) {
	base := ts.URL
	const pw = "correct-horse-1"
	rbacCall(t, "POST", base+"/api/v1/users", "", map[string]any{"name": "boss", "password": pw})
	admin := rbacLogin(t, base, "boss", pw)
	_, unit := rbacCall(t, "POST", base+"/api/v1/catalogs/Units", admin, map[string]any{"title": "dona"})
	item := func(title string) string {
		_, it := rbacCall(t, "POST", base+"/api/v1/catalogs/Items", admin, map[string]any{"title": title, "unit": unit["id"], "price": "10.00"})
		return it["id"].(string)
	}
	itemA, itemB := item("A"), item("B")
	cp := mkCounterparty(t, base, admin, "K")
	_, rc := rbacCall(t, "POST", base+"/api/v1/documents/Receipt", admin, map[string]any{
		"header": map[string]any{"supplier": cp},
		"sections": map[string]any{"rows": []map[string]any{
			{"item": itemA, "quantity": "5", "price": "1.00"}, {"item": itemB, "quantity": "7", "price": "1.00"}}},
	})
	if code, b := rbacCall(t, "POST", base+"/api/v1/documents/Receipt/"+rc["id"].(string)+"/post", admin, map[string]any{"period": "2026-01-05T09:00:00Z"}); code != http.StatusOK {
		t.Fatalf("post: %d %v", code, b)
	}
	for name, attrs := range map[string]map[string]string{"sellerA": {"item": itemA, "customer": cp}, "nobody": nil} {
		if code, b := rbacCall(t, "POST", base+"/api/v1/users", admin, map[string]any{"name": name, "password": pw, "roles": []string{"RegionalSeller"}, "attrs": attrs}); code != http.StatusCreated {
			t.Fatalf("user: %d %v", code, b)
		}
	}

	fill := func(token string) map[string]string {
		t.Helper()
		code, b := rbacCall(t, "POST", base+"/api/v1/documents/Sale/command", token,
			map[string]any{"command": "fill_by_stock", "header": map[string]any{"customer": cp}, "sections": map[string]any{"rows": []any{}}})
		if code != http.StatusOK {
			t.Fatalf("fill_by_stock: %d %v", code, b)
		}
		out := map[string]string{}
		secs, _ := b["sections"].(map[string]any)
		change, _ := secs["rows"].(map[string]any)
		rows, _ := change["rows"].([]any)
		for _, r := range rows {
			m := r.(map[string]any)
			out[m["item"].(string)], _ = m["quantity"].(string)
		}
		return out
	}
	if got := fill(admin); len(got) != 2 {
		t.Fatalf("admin: ikkala tovar kutilgan, olindi %v", got)
	}
	if got := fill(rbacLogin(t, base, "sellerA", pw)); len(got) != 1 || got[itemA] == "" {
		t.Errorf("sellerA faqat öz tovarini körişi kerak (%s), olindi %v", itemA, got)
	}
	if got := fill(rbacLogin(t, base, "nobody", pw)); len(got) != 0 {
		t.Errorf("atributsiz foydalanuvçi heç narsa körmasligi kerak, olindi %v", got)
	}
}
