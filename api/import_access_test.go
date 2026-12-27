package api

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Matndan havola topiş (import-rows, buferdan qöyiş) foydalanuvçining öz huquqi bilan işlaydi (Codex topilmasi, 2026-12-27).
// Avval butun maʼlumotnoma tekşiruvsiz öqilardi: uni öqiy olmaydigan yoki faqat öz qatorlarini köradigan odam nom, kod yoki
// yaşirin maydon qiymatini yozib, yozuv bor-yöqligini va id'sini bilib olardi.
func importAccessReg(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	role := func(name, catalogs, extra string) *fstest.MapFile {
		return f("kind: role\nname: " + name + "\npermissions:\n  documents:\n    Sale: [read, write]\n" + catalogs + extra)
	}
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/items.yaml": f("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n" +
			"  - {name: region, type: string, length: 20}\n  - {name: vendor, type: string, length: 50}\n"),
		"charts/main.yaml": f("kind: chart_of_accounts\nname: Main\naccounts:\n  - {name: cash, code: \"5010\", title: \"Kassa\"}\n"),
		"documents/sale.yaml": f("kind: document\nname: Sale\nheader:\n  - {name: note, type: string, length: 50}\ntabular_sections:\n  rows:\n" +
			"    - {name: item, type: ref, ref: Catalog.Items}\n    - {name: account, type: ref, ref: ChartOfAccounts.Main}\n    - {name: quantity, type: int64}\n"),
		"roles/noread.yaml": role("NoRead", "", ""),
		"roles/full.yaml":   role("Full", "  catalogs:\n    Items: [read]\n  charts:\n    Main: [read]\n", ""),
		"roles/rowed.yaml":  role("Rowed", "  catalogs:\n    Items: [read]\n", "row_access:\n  catalogs:\n    Items:\n      - {field: region, user_attr: region}\n"),
		"roles/masked.yaml": role("Masked", "  catalogs:\n    Items: [read]\n", "hidden_fields:\n  catalogs:\n    Items: [vendor]\n"),
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_ImportRowsAccess(t *testing.T) {
	path := filepath.Join(t.TempDir(), "auth.json")
	runImportRowsAccess(t, testServerSQLiteReg(t, importAccessReg(t), nil, func(s *Server) { s.AuthPath = path }))
}

func TestIntegration_ImportRowsAccess(t *testing.T) {
	path := filepath.Join(t.TempDir(), "auth.json")
	runImportRowsAccess(t, testServerPostgresReg(t, importAccessReg(t), nil, func(s *Server) { s.AuthPath = path }))
}

func runImportRowsAccess(t *testing.T, ts *httptest.Server) {
	base := ts.URL + "/api/v1/"
	const pw = "correct-horse-1"
	post := func(token, path string, body map[string]any) map[string]any {
		t.Helper()
		code, m := rbacCall(t, "POST", base+path, token, body)
		if code != http.StatusCreated && code != http.StatusOK {
			t.Fatalf("POST %s: %d %v", path, code, m)
		}
		return m
	}
	post("", "auth/setup", map[string]any{"username": "impboss", "password": pw})
	admin := rbacLogin(t, ts.URL, "impboss", pw)
	token := map[string]string{"admin": admin}
	for _, u := range []string{"NoRead", "Full", "Rowed", "Masked"} {
		post(admin, "users", map[string]any{"name": "imp" + u, "password": pw, "roles": []string{u}, "attrs": map[string]string{"region": "north"}})
		token[u] = rbacLogin(t, ts.URL, "imp"+u, pw)
	}
	olma := post(admin, "catalogs/Items", map[string]any{"title": "Olma", "region": "north", "vendor": "Bog"})["id"].(string)
	post(admin, "catalogs/Items", map[string]any{"title": "Nok", "region": "south", "vendor": "Dala"})
	// Nomi ikki hududda: çeklangan odam uçun noaniq emas, özinikini topadi.
	anor := post(admin, "catalogs/Items", map[string]any{"title": "Anor", "region": "north", "vendor": "Bog2"})["id"].(string)
	post(admin, "catalogs/Items", map[string]any{"title": "Anor", "region": "south", "vendor": "Dala2"})

	// find - maydon qiymati va xato kodi.
	find := func(user, field, text string) (string, string) {
		t.Helper()
		m := post(token[user], "documents/Sale/import-rows", map[string]any{"section": "rows", "partial": true,
			"rows": []map[string]string{{field: text, "quantity": "1"}}})
		val, _ := m["rows"].([]any)[0].(map[string]any)[field].(string)
		errs := m["errors"].([]any)
		if len(errs) == 0 {
			return val, ""
		}
		return val, errs[0].(map[string]any)["code"].(string)
	}
	for _, c := range []struct{ user, field, text, id, code string }{
		{"admin", "item", "Olma", olma, ""}, {"admin", "item", "Bog", olma, ""}, {"admin", "item", "Anor", "", "ambiguous"},
		{"Full", "item", "olma", olma, ""}, {"Full", "item", "Bog", olma, ""},
		{"NoRead", "item", "Olma", "", "not_found"}, {"NoRead", "item", "Anor", "", "not_found"}, {"NoRead", "item", "Yöq", "", "not_found"},
		{"Rowed", "item", "Olma", olma, ""}, {"Rowed", "item", "Nok", "", "not_found"}, {"Rowed", "item", "Anor", anor, ""},
		{"Masked", "item", "Olma", olma, ""}, {"Masked", "item", "Bog", "", "not_found"},
		{"NoRead", "account", "5010", "", "not_found"}, {"Rowed", "account", "5010", "", "not_found"},
	} {
		if id, code := find(c.user, c.field, c.text); id != c.id || code != c.code {
			t.Errorf("%s: %s = %q: id %q, xato %q; kutilgan id %q, xato %q", c.user, c.field, c.text, id, code, c.id, c.code)
		}
	}
	for _, u := range []string{"admin", "Full"} {
		if id, code := find(u, "account", "5010"); id == "" || code != "" {
			t.Errorf("%s: hisob kodi böyiça topilmadi: %q %q", u, id, code)
		}
	}
}
