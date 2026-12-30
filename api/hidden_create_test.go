package api

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

// O17: yaşirin maydoni bor rol yangi element qöşa oladi, agar maydonni özi yubormasa. Töldirilgan böş qiymat bazaga tuşadi,
// javobda esa maydon yöq. Yuborilgan yaşirin maydon (böş yoki null ham) - 403 va element yaratilmaydi.
func TestCatalogCreate_HiddenField(t *testing.T) {
	const pw = "correct-horse-1"
	for _, b := range rvBackends() {
		t.Run(b.name, func(t *testing.T) {
			reg := rvLoad(t, fstest.MapFS{
				"catalogs/items.yaml": rvFile("kind: catalog\nname: Items\nhierarchical: true\nattributes:\n  - {name: title, type: string, length: 50}\n" +
					"  - {name: vendor, type: string, length: 50, optional: true}\n  - {name: cost, type: decimal, precision: 15, scale: 2, optional: true}\n"),
				"catalogs/strict.yaml": rvFile("kind: catalog\nname: Strict\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: secret, type: string, length: 50}\n"),
				"roles/clerk.yaml": rvFile("kind: role\nname: Clerk\npermissions:\n  catalogs: {\"*\": [read, write]}\nhidden_fields:\n" +
					"  catalogs:\n    Items: [vendor, cost, is_group]\n    Strict: [secret]\n"),
			})
			path := filepath.Join(testutil.TempDir(t), "auth.json")
			ts := b.open(t, reg, func(s *Server) { s.AuthPath = path })
			base := ts.URL + "/api/v1/"
			call := func(method, p, token string, body map[string]any, want int) map[string]any {
				t.Helper()
				var in any
				if body != nil {
					in = body
				}
				code, m := rbacCall(t, method, base+p, token, in)
				if code != want {
					t.Fatalf("%s %s %v: %d %v, kutilgan %d", method, p, body, code, m, want)
				}
				return m
			}
			call("POST", "users", "", map[string]any{"name": "hcboss", "password": pw}, http.StatusCreated)
			admin := rbacLogin(t, ts.URL, "hcboss", pw)
			call("POST", "users", admin, map[string]any{"name": "hcclerk", "password": pw, "roles": []string{"Clerk"}}, http.StatusCreated)
			clerk := rbacLogin(t, ts.URL, "hcclerk", pw)

			made := call("POST", "catalogs/Items", clerk, map[string]any{"title": "a"}, http.StatusCreated)
			for _, f := range []string{"vendor", "cost", "is_group"} {
				if v, ok := made[f]; ok {
					t.Errorf("yaşirin %s javobda: %v", f, v)
				}
			}
			row := call("GET", "catalogs/Items/"+made["id"].(string), admin, nil, http.StatusOK)
			if v, ok := row["cost"]; row["vendor"] != "" || !ok || v != nil || row["is_group"] != false {
				t.Errorf("bazadagi qiymatlar: %v", row)
			}
			for _, bad := range []map[string]any{{"vendor": "x"}, {"vendor": ""}, {"cost": nil}, {"cost": "5"}, {"is_group": true}} {
				bad["title"] = "b"
				call("POST", "catalogs/Items", clerk, bad, http.StatusForbidden)
			}
			if _, list := rbacCallArr(t, base+"catalogs/Items", admin); len(list) != 1 {
				t.Errorf("rad etilgan element yaratildi: %v", list)
			}

			// Majburiy yaşirin maydonni foydalanuvçi töldira olmaydi: 400, maydon nomi aytilmaydi.
			m := call("POST", "catalogs/Strict", clerk, map[string]any{"title": "a"}, http.StatusBadRequest)
			if text := fmt.Sprint(m); !strings.Contains(text, "restricted:true") || strings.Contains(text, "secret") {
				t.Errorf("majburiy yaşirin maydon: %s", text)
			}
		})
	}
}
