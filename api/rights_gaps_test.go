package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Global tahlil (2027-01-01) topgan huquq teşiklari: X7, X19, X20 (O134).

func rightsGapsReg(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	reg, err := metadata.LoadFS(fstest.MapFS{
		"items.yaml": f("kind: catalog\nname: Items\nhistory: true\nattributes:\n  - {name: title, type: string, length: 50}\n" +
			"  - {name: purchasePrice, type: int64, optional: true}\n  - {name: cost, type: int64, optional: true}\n"),
		"secrets.yaml": f("kind: catalog\nname: Secrets\nattributes:\n  - {name: codeword, type: string, length: 50}\n"),
		"note.yaml": f("kind: document\nname: Note\nheader:\n  - {name: text, type: string, length: 50}\n  - {name: innerMemo, type: string, length: 50, optional: true}\n" +
			"  - {name: branch, type: string, length: 20, optional: true}\n"),
		"clerk.yaml": f("kind: role\nname: Clerk\npermissions:\n  catalogs: {Items: [read, write]}\n  documents: {Note: [read, write]}\n" +
			"hidden_fields:\n  catalogs: {Items: [purchasePrice, cost]}\n  documents: {Note: [innerMemo]}\n" +
			"row_access:\n  documents:\n    Note:\n      - {field: branch, user_attr: branch}\n"),
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_RightsGaps(t *testing.T) {
	runRightsGaps(t, testServerSQLiteReg(t, rightsGapsReg(t), nil, withAuthFile(t)))
}

func TestIntegration_RightsGaps(t *testing.T) {
	runRightsGaps(t, testServerPostgresReg(t, rightsGapsReg(t), nil, withAuthFile(t)))
}

func runRightsGaps(t *testing.T, ts *httptest.Server) {
	api := ts.URL + "/api/v1/"
	tok := gapUsers(t, ts, map[string][]string{"clerk": {"Clerk"}, "guest": {}}, map[string]string{"branch": "north"})
	raw := func(user, method, path string, body any, want int) string {
		t.Helper()
		var rd *strings.Reader
		if body == nil {
			rd = strings.NewReader("")
		} else {
			b, _ := json.Marshal(body)
			rd = strings.NewReader(string(b))
		}
		req, _ := http.NewRequest(method, api+path, rd)
		req.Header.Set("Authorization", "Bearer "+tok[user])
		req.Header.Set(clientHdr, "tab-"+user)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var v any
		_ = json.NewDecoder(resp.Body).Decode(&v)
		b, _ := json.Marshal(v)
		if resp.StatusCode != want {
			t.Fatalf("%s %s %s: %d %s, kutilgan %d", user, method, path, resp.StatusCode, b, want)
		}
		return string(b)
	}
	id := func(s string) string {
		var m map[string]any
		_ = json.Unmarshal([]byte(s), &m)
		return fmt.Sprint(m["id"])
	}

	t.Run("katta harfli yaşirin maydon", func(t *testing.T) {
		item := id(raw("boss", "POST", "catalogs/Items", map[string]any{"title": "a", "purchasePrice": 777001, "cost": 777002}, 201))
		note := id(raw("boss", "POST", "documents/Note", map[string]any{"header": map[string]any{"text": "t", "innerMemo": "777003", "branch": "north"}}, 201))
		for _, path := range []string{"catalogs/Items", "catalogs/Items/" + item, "history/catalog/Items/" + item + "/versions", "documents/Note", "documents/Note/" + note} {
			if s := raw("clerk", "GET", path, nil, 200); strings.Contains(s, "77700") {
				t.Errorf("%s: yaşirin qiymat körindi: %s", path, s)
			}
			if s := raw("boss", "GET", path, nil, 200); !strings.Contains(s, "77700") {
				t.Errorf("%s: administratorga körinmadi: %s", path, s)
			}
		}
	})

	t.Run("API tavsifi", func(t *testing.T) {
		for _, path := range []string{"openapi.json", "schema"} {
			if s := raw("guest", "GET", path, nil, 200); strings.Contains(s, "Items") || strings.Contains(s, "Note") || strings.Contains(s, "codeword") || strings.Contains(s, "Secrets") {
				t.Errorf("%s: rolsiz foydalanuvçi obyekt nomini kördi: %s", path, s)
			}
			s := raw("clerk", "GET", path, nil, 200)
			if !strings.Contains(s, "Items") || !strings.Contains(s, "Note") || strings.Contains(s, "Secrets") || strings.Contains(s, "purchasePrice") || strings.Contains(s, "innerMemo") {
				t.Errorf("%s: %s", path, s)
			}
			if s := raw("boss", "GET", path, nil, 200); !strings.Contains(s, "Secrets") {
				t.Errorf("%s: administratorga hammasi körinadi: %s", path, s)
			}
		}
		if s := raw("clerk", "GET", "openapi.json", nil, 200); strings.Contains(s, "/documents/Note/{id}/post") || !strings.Contains(s, `"put"`) {
			t.Errorf("ötkaziş huquqi yöq, yoziş bor: %s", s)
		}
		if s := raw("boss", "GET", "openapi.json", nil, 200); !strings.Contains(s, "purchasePrice") || !strings.Contains(s, "/documents/Note/{id}/post") {
			t.Errorf("administrator: %s", s)
		}
	})

	t.Run("katta harfli id", func(t *testing.T) {
		south := id(raw("boss", "POST", "documents/Note", map[string]any{"header": map[string]any{"text": "begona", "branch": "south"}}, 201))
		north := id(raw("boss", "POST", "documents/Note", map[string]any{"header": map[string]any{"text": "öziniki", "branch": "north"}}, 201))
		for _, doc := range []string{south, north} {
			raw("boss", "POST", "documents/Note/"+doc+"/editing", map[string]any{"state": "edit"}, 200)
		}
		for _, doc := range []string{south, strings.ToUpper(south)} {
			raw("clerk", "POST", "documents/Note/"+doc+"/editing", map[string]any{"state": "open"}, 404)
			raw("clerk", "GET", "documents/Note/"+doc, nil, 404)
		}
		for _, doc := range []string{north, strings.ToUpper(north)} {
			if s := raw("clerk", "POST", "documents/Note/"+doc+"/editing", map[string]any{"state": "open"}, 200); !strings.Contains(s, "boss") {
				t.Errorf("öz hujjatida kim tahrirlayotgani körinadi: %s", s)
			}
			raw("clerk", "GET", "documents/Note/"+doc, nil, 200)
		}
	})
}

// API tavsifi va /metadata serverda haqiqatan ruxsat etilganini beradi (O234): çaqirib bölmaydigan amal, öqib bölmaydigan havola
// nişoni va yaşirin maydon nomi ularda yöq; yoziş tanasi yoziş huquqi böyiça.
func discoveryReg(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg := rvLoad(t, fstest.MapFS{
		"vaults.yaml": rvFile("kind: catalog\nname: Vaults\nattributes:\n  - {name: title, type: string, length: 50}\n"),
		"units.yaml":  rvFile("kind: catalog\nname: Units\nattributes:\n  - {name: title, type: string, length: 50}\n"),
		"goods.yaml": rvFile("kind: catalog\nname: Goods\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: vault, type: ref, ref: Catalog.Vaults, optional: true}\n" +
			"  - {name: buyPrice, type: int64, optional: true}\n  - {name: salePrice, type: int64, optional: true}\n" +
			"  - {name: memo, type: string, length: 50, optional: true, visible_when: [{field: buyPrice, gt: 777}, {field: title, empty: false}], required_when: [{field: buyPrice, gt: 777}], readonly_when: [{field: buyPrice, lt: 777}]}\n" +
			"order_by: [buyPrice desc]\nlist_form:\n  columns: [title, buyPrice]\n" +
			"form:\n  layout:\n    - group: main\n      items:\n        - {field: title}\n        - {field: buyPrice}\n"),
		"ask.yaml":   rvFile("kind: report\nname: AskGoods\nquery: |\n  SELECT g.title AS title FROM Catalog.Goods AS g\n"),
		"cost.yaml":  rvFile("kind: report\nname: CostList\nsource: Catalog.Goods\ncolumns: [title, buyPrice]\n"),
		"names.yaml": rvFile("kind: report\nname: NameList\nsource: Catalog.Units\ncolumns: [title]\n"),
		"ping.yaml":  rvFile("kind: http_service\nname: Ping\nhandlers:\n  - {method: GET, path: \"\", script_inline: \"response.json({ok: true})\"}\n"),
		// "Goods_input" nomli maʼlumotnoma yoziş sxemasi bilan töqnaşmaydi.
		"goodsinput.yaml": rvFile("kind: catalog\nname: Goods_input\nattributes:\n  - {name: otherField, type: string, length: 50}\n"),
		"order.yaml": rvFile("kind: document\nname: Order\nheader:\n  - {name: price, type: int64, optional: true}\ntabular_sections:\n  rows:\n    - {name: price, type: int64}\n" +
			"list_format:\n  - {section: rows, field: price, style: danger, when: [{field: price, gt: 555}]}\n  - {style: warn, when: [{field: price, gt: 666}]}\nscript_inline: |\n  x := 1\n"),
		"plain.yaml": rvFile("kind: role\nname: Plain\npermissions:\n  catalogs: {Goods: [read]}\n"),
		"open.yaml":  rvFile("kind: role\nname: Open\npermissions:\n  system: [query]\n  documents: {Order: [read]}\n  catalogs: {Goods: [read, write], Units: [read]}\n  reports: {\"*\": [run]}\n  http_services: {Ping: [run]}\n"),
		"see.yaml": rvFile("kind: role\nname: See\npermissions:\n  system: [query]\n  documents: {Order: [read]}\n  catalogs: {Goods: [read], Units: [read], Goods_input: [read, write]}\n  reports: {\"*\": [run]}\n  http_services: {Ping: [run]}\n" +
			"hidden_fields:\n  catalogs: {Goods: [buyPrice]}\n  documents: {Order: [price]}\n"),
		"put.yaml": rvFile("kind: role\nname: Put\npermissions:\n  catalogs: {Goods: [write]}\nhidden_fields:\n  catalogs: {Goods: [salePrice]}\n"),
	})
	return reg
}

func TestSQLite_Discovery(t *testing.T) {
	ts := testServerSQLiteReg(t, discoveryReg(t), nil, withAuthFile(t))
	tok := gapUsers(t, ts, map[string][]string{"plain": {"Plain"}, "open": {"Open"}, "mixed": {"See", "Put"}}, nil)
	get := func(user, path string) (int, map[string]any, string) {
		t.Helper()
		code, m := rbacCall(t, "GET", ts.URL+"/api/v1/"+path, tok[user], nil)
		b, _ := json.Marshal(m)
		return code, m, string(b)
	}
	has := func(what, s string, want bool, parts ...string) {
		t.Helper()
		for _, p := range parts {
			if strings.Contains(s, p) != want {
				t.Errorf("%s: %q bor-yöqligi, kutilgan %v", what, p, want)
			}
		}
	}
	_, _, plain := get("plain", "openapi.json")
	has("faqat öqiş", plain, false, "/api/v1/query", "/api/v1/reports/", "/hs/Ping", "Vaults")
	has("faqat öqiş", plain, true, "/api/v1/catalogs/Goods", "buyPrice")
	_, _, all := get("open", "openapi.json")
	has("çeklovsiz", all, true, "/api/v1/query", "/reports/AskGoods", "/reports/CostList", "/reports/NameList", "/hs/Ping")
	has("çeklovsiz", all, false, "Goods.input", "Vaults")
	_, _, boss := get("boss", "openapi.json")
	has("administrator", boss, true, "havola: Catalog.Vaults", "/api/v1/query")

	_, spec, mixed := get("mixed", "openapi.json")
	has("yaşirin maydonli", mixed, false, "/api/v1/query", "/reports/AskGoods", "/reports/CostList", "/hs/Ping")
	has("yaşirin maydonli", mixed, true, "/reports/NameList")
	props := func(name string) string {
		c, _ := spec["components"].(map[string]any)["schemas"].(map[string]any)[name].(map[string]any)
		b, _ := json.Marshal(c["properties"])
		return string(b)
	}
	has("öqiş sxemasi", props("Catalog_Goods"), false, "buyPrice")
	has("öqiş sxemasi", props("Catalog_Goods"), true, "salePrice")
	has("yoziş sxemasi", props("Catalog_Goods.input"), true, "buyPrice")
	has("yoziş sxemasi", props("Catalog_Goods.input"), false, "salePrice")
	has("boşqa maʼlumotnoma", props("Catalog_Goods_input"), true, "otherField")

	for _, rep := range []string{"AskGoods", "CostList", "NameList"} { // tavsif va haqiqiy javob bir xil
		for user, s := range map[string]string{"open": all, "mixed": mixed} {
			if code, m, _ := get(user, "reports/"+rep); (code == http.StatusOK) != strings.Contains(s, "/reports/"+rep) {
				t.Errorf("%s, %s hisoboti: %d %v, tavsifda %v", user, rep, code, m["error"], code != http.StatusOK)
			}
		}
	}

	// Sörov yubora olmaydigan odamga jadval va ustunlar röyxati ham berilmaydi.
	for user, want := range map[string]int{"open": http.StatusOK, "mixed": http.StatusForbidden, "plain": http.StatusForbidden} {
		if code, _, _ := get(user, "query/schema"); code != want {
			t.Errorf("query/schema, %s: %d, kutilgan %d", user, code, want)
		}
	}
	memo := map[string]string{}
	for _, user := range []string{"open", "mixed"} {
		_, m, s := get(user, "metadata")
		if q := m["me"].(map[string]any)["query"]; q != (user == "open") {
			t.Errorf("%s: sörov konsoli %v", user, q)
		}
		has(user+", metadata", s, user == "open", "AskGoods", "CostList", "buyPrice", `"777"`, `"666"`, "Ping")
		has(user+", metadata", s, true, "NameList", "salePrice", `"555"`)
		for _, c := range m["catalogs"].([]any) {
			if c := c.(map[string]any); c["name"] == "Goods" {
				for _, f := range c["fields"].([]any) {
					if f := f.(map[string]any); f["name"] == "memo" {
						conds := map[string]any{}
						for _, k := range []string{"visible_when", "required_when", "readonly_when"} {
							conds[k] = f[k]
						}
						b, _ := json.Marshal(conds)
						memo[user] = string(b)
					}
				}
			}
		}
	}
	// Yaşirin maydonga qöyilgan şart natijasi özgarmaydi (qiymati formada böş), nomi va çegarasi esa berilmaydi.
	if want := `{"readonly_when":[{"field":"","op":"empty","values":["true"]}],"required_when":[{"field":"","op":"empty","values":["false"]}],` +
		`"visible_when":[{"field":"","op":"empty","values":["false"]},{"field":"title","op":"empty","values":["false"]}]}`; memo["mixed"] != want {
		t.Errorf("şartlar: %s, kutilgan %s", memo["mixed"], want)
	}
}
