package api

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
)

func hiddenResponseReg(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/items.yaml": f("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: cost, type: int64}\n"),
		"roles/clerk.yaml":    f("kind: role\nname: Clerk\npermissions:\n  catalogs:\n    Items: [read, write]\nhidden_fields:\n  catalogs:\n    Items: [cost]\n"),
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_HiddenFieldsInWriteResponse(t *testing.T) {
	path := filepath.Join(testutil.TempDir(t), "auth.json")
	runHiddenWriteResponse(t, testServerSQLiteReg(t, hiddenResponseReg(t), nil, func(s *Server) { s.AuthPath = path }))
}

func TestIntegration_HiddenFieldsInWriteResponse(t *testing.T) {
	path := filepath.Join(testutil.TempDir(t), "auth.json")
	runHiddenWriteResponse(t, testServerPostgresReg(t, hiddenResponseReg(t), nil, func(s *Server) { s.AuthPath = path }))
}

// Yoziş javobi ham öqişdagidek maskalanadi (2026-12-28): öçirişga belgilaş bazadagi yozuvni qaytaradi, yaşirin maydon ham
// javobda ketardi.
func runHiddenWriteResponse(t *testing.T, ts *httptest.Server) {
	base := ts.URL + "/api/v1/"
	const pw = "correct-horse-1"
	call := func(method, p, token string, body any, want int) map[string]any {
		t.Helper()
		code, m := rbacCall(t, method, base+p, token, body)
		if code != want {
			t.Fatalf("%s %s: %d %v, kutilgan %d", method, p, code, m, want)
		}
		return m
	}
	call("POST", "users", "", map[string]any{"name": "hrboss", "password": pw}, http.StatusCreated)
	admin := rbacLogin(t, ts.URL, "hrboss", pw)
	call("POST", "users", admin, map[string]any{"name": "hrclerk", "password": pw, "roles": []string{"Clerk"}}, http.StatusCreated)
	clerk := rbacLogin(t, ts.URL, "hrclerk", pw)

	path := "catalogs/Items/" + call("POST", "catalogs/Items", admin, map[string]any{"title": "a", "cost": 777}, http.StatusCreated)["id"].(string)
	for _, u := range []struct {
		who, token string
		sees       bool
	}{{"çeklangan", clerk, false}, {"administrator", admin, true}} {
		for what, m := range map[string]map[string]any{
			"belgilaş":          call("POST", path+"/deletion-mark", u.token, map[string]any{"deleted": true}, http.StatusOK),
			"takroriy belgilaş": call("POST", path+"/deletion-mark", u.token, map[string]any{"deleted": true}, http.StatusOK),
			"öqiş":              call("GET", path, u.token, nil, http.StatusOK),
		} {
			if _, ok := m["cost"]; ok != u.sees || m["title"] != "a" {
				t.Errorf("%s, %s javobi: %v", u.who, what, m)
			}
		}
	}
}
