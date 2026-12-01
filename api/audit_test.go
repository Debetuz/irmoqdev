package api

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

// Audit izi (2026-10-02): demo ItemDefaultUnit (audit_trail) — kim, qachon, nimani o'zgartirgani; faqat admin ko'radi.

func TestSQLite_AuditTrail(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	runAuditTrail(t, testServerSQLiteDemoWith(t, nil, func(s *Server) { s.AuthPath = authPath }))
}

func TestIntegration_AuditTrail(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	runAuditTrail(t, testServerPostgresDemoWith(t, nil, func(s *Server) { s.AuthPath = authPath }))
}

func runAuditTrail(t *testing.T, ts *httptest.Server) {
	base := ts.URL
	const pw = "correct-horse-1"
	rbacCall(t, "POST", base+"/api/v1/users", "", map[string]any{"name": "boss", "password": pw})
	admin := rbacLogin(t, base, "boss", pw)
	_, u1 := rbacCall(t, "POST", base+"/api/v1/catalogs/Units", admin, map[string]any{"title": "dona"})
	_, u2 := rbacCall(t, "POST", base+"/api/v1/catalogs/Units", admin, map[string]any{"title": "kg"})
	_, item := rbacCall(t, "POST", base+"/api/v1/catalogs/Items", admin, map[string]any{"title": "A", "unit": u1["id"], "price": "1.00"})

	write := func(token string, unit any) {
		t.Helper()
		if code, b := rbacCall(t, "POST", base+"/api/v1/info-registers/ItemDefaultUnit", token, map[string]any{"item": item["id"], "unit": unit}); code != http.StatusOK {
			t.Fatalf("write: %d %v", code, b)
		}
	}
	write(admin, u1["id"])
	write(admin, u2["id"])
	write(admin, u2["id"]) // o'zgarishsiz

	req, _ := http.NewRequest("GET", base+"/api/v1/info-registers/ItemDefaultUnit/audit", nil)
	req.Header.Set("Authorization", "Bearer "+admin)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var log []map[string]any
	_ = jsonDecode(resp, &log)
	if resp.StatusCode != http.StatusOK || len(log) != 2 {
		t.Fatalf("audit: %d, %d yozuv (2 kutilgan)", resp.StatusCode, len(log))
	}
	if log[0]["action"] != "UPDATE" || log[0]["user"] != "boss" || log[1]["action"] != "INSERT" {
		t.Errorf("jurnal: %v", log)
	}
	d := log[0]["diff"].(map[string]any)["unit"].(map[string]any)
	if d["old"] != u1["id"] || d["new"] != u2["id"] {
		t.Errorf("diff: %v", d)
	}

	// Audit yoqilmagan registr / begona foydalanuvchi.
	rbacCall(t, "POST", base+"/api/v1/users", admin, map[string]any{"name": "seller", "password": pw, "roles": []string{"RegionalSeller"}})
	if code, _ := rbacCall(t, "GET", base+"/api/v1/info-registers/ItemDefaultUnit/audit", rbacLogin(t, base, "seller", pw), nil); code != http.StatusForbidden {
		t.Errorf("admin bo'lmagan: %d", code)
	}
	if code, _ := rbacCall(t, "GET", base+"/api/v1/info-registers/Yoq/audit", admin, nil); code != http.StatusNotFound {
		t.Errorf("noma'lum registr: %d", code)
	}
}
