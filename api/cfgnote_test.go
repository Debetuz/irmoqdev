package api

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// noteCodes - javobdagi (xatoda - info'dagi) xabar kodlari.
func noteCodes(b map[string]any) string {
	list, _ := b["notes"].([]any)
	if info, ok := b["info"].(map[string]any); ok {
		list, _ = info["notes"].([]any)
	}
	var out []string
	for _, x := range list {
		out = append(out, fmt.Sprint(x.(map[string]any)["code"]))
	}
	return strings.Join(out, " ")
}

// Konfigurator xabarlari va xatolari kod bilan keladi (Қ11, O156; AGENTS 63): matnni interfeys foydalanuvçi tilida tuzadi.
func TestConfiguratorNotes(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	cfg := ts.URL + "/api/v1/configurator"
	file := filepath.Join(dir, "catalogs", "zz_goods.yaml")
	if err := os.WriteFile(file, []byte("kind: catalog\nname: ZzGoods\nattributes:\n  - {name: title, type: string, length: 200}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	check := func(what, method, path string, body any, status int, code, want string) map[string]any {
		t.Helper()
		resp, b := doJSON(t, method, cfg+path, body)
		if resp.StatusCode != status || code != "" && b["code"] != code || noteCodes(b) != want {
			t.Errorf("%s: %d %v [%s], kutilgani %d %s [%s]\n%v", what, resp.StatusCode, b["code"], noteCodes(b), status, code, want, b)
		}
		return b
	}
	title := map[string]any{"name": "title", "type": "string", "length": 200}
	fields := func(f ...map[string]any) map[string]any {
		list := []any{title}
		for _, x := range f {
			list = append(list, x)
		}
		return map[string]any{"fields": list}
	}
	const url = "/fields/catalog/ZzGoods"
	check("birinçi ▶", "POST", "/reload", nil, 200, "", "db_changed db_create_table reloaded")
	b := check("kirill nom", "PUT", url, fields(map[string]any{"name": "Цвет товара", "type": "string", "length": 50}), 400, "schema_invalid", "se_name_bad")
	if args := b["info"].(map[string]any)["notes"].([]any)[0].(map[string]any)["args"].(map[string]any); args["name"] != "Цвет товара" || args["file"] != "catalogs/zz_goods.yaml" {
		t.Errorf("qiymatlar: %v", args)
	}
	check("nomsiz, turi nuqsonli", "PUT", url, fields(map[string]any{"type": "ref"}, map[string]any{"name": "x", "type": "decimal"}, map[string]any{"name": "x", "type": "enum"}),
		400, "schema_invalid", "se_name_empty se_ref_missing se_precision_missing se_name_dup se_values_missing")
	check("saqlandi", "PUT", url, fields(map[string]any{"name": "color", "type": "string", "length": 50, "optional": true}), 200, "", "saved")
	check("▶", "POST", "/reload", nil, 200, "", "db_changed db_add_column reloaded")
	check("özgarişsiz ▶", "POST", "/reload", nil, 200, "", "unchanged")
	check("yomon nom", "POST", "/catalogs", map[string]any{"name": "Янги"}, 400, "invalid_request", "bad_name")
	check("yangi", "POST", "/catalogs", map[string]any{"name": "ZzNew"}, 201, "", "created")
	check("bor nom", "POST", "/catalogs", map[string]any{"name": "ZzNew"}, 409, "duplicate", "exists")
	if resp, b := doJSON(t, "POST", ts.URL+"/api/v1/catalogs/ZzGoods", map[string]any{"title": "a"}); resp.StatusCode != http.StatusCreated {
		t.Fatalf("element: %d %v", resp.StatusCode, b)
	}
	check("yozuvi bor", "POST", "/objects/catalog/ZzGoods/rename", map[string]any{"name": "ZzOther"}, 409, "has_data", "has_rows")
}

// Har bir xabar kodi uçun 4 tilda matn bor va aksinça: katalogda işlatilmaydigan `cfg.note_*` yöq.
func TestI18n_ConfiguratorNotes(t *testing.T) {
	used := map[string]bool{}
	scan := func(glob, prefix string, re *regexp.Regexp) {
		files, _ := filepath.Glob(glob)
		for _, f := range files {
			if src, err := os.ReadFile(f); err == nil && !strings.HasSuffix(f, "_test.go") {
				for _, m := range re.FindAllStringSubmatch(string(src), -1) {
					used["cfg.note_"+prefix+m[1]] = true
				}
			}
		}
	}
	scan("*.go", "", regexp.MustCompile(`mkNote\("(\w+)"`))
	scan("*.go", "", regexp.MustCompile(`cfgFail\(.*, "([a-z_]+)"(?:, "\w+", [^"]+)*\)`))
	scan("../metadata/*.go", "se_", regexp.MustCompile(`addc\([^"]*"[^"]*", "(\w+)"`))
	scan("../metadata/*.go", "se_", regexp.MustCompile(`addc\(vp, "(\w+)"`))
	scan("../storage/sqlite/migrate.go", "db_", regexp.MustCompile(`MigrateChangeKind = "(\w+)"`))
	delete(used, "cfg.note_db_account_mark") // storage.MigrateNote: account_on va account_off
	used["cfg.note_db_account_on"], used["cfg.note_db_account_off"] = true, true
	en := loadCore(t, "en") // qolgan tillar - TestI18n_CoreCatalogsParity
	for k := range used {
		if en[k] == "" {
			t.Errorf("katalogda %q yöq", k)
		}
	}
	for k := range en {
		if strings.HasPrefix(k, "cfg.note_") && !used[k] {
			t.Errorf("%q katalogda bor, kodda yöq", k)
		}
	}
}
