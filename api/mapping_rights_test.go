package api

import (
	"bytes"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
)

func withAuthFile(t *testing.T) func(*Server) {
	t.Helper()
	path := filepath.Join(testutil.TempDir(t), "auth.json")
	return func(s *Server) { s.AuthPath = path }
}

const gapPass = "correct-horse-1"

// gapUsers - birinçi foydalanuvçi administrator, qolganlari berilgan rollar bilan; login -> token.
func gapUsers(t *testing.T, ts *httptest.Server, users map[string][]string, attrs map[string]string) map[string]string {
	t.Helper()
	rbacCall(t, "POST", ts.URL+"/api/v1/users", "", map[string]any{"name": "boss", "password": gapPass})
	out := map[string]string{"boss": rbacLogin(t, ts.URL, "boss", gapPass)}
	for name, roles := range users {
		if code, b := rbacCall(t, "POST", ts.URL+"/api/v1/users", out["boss"], map[string]any{"name": name, "password": gapPass, "roles": roles, "attrs": attrs}); code != http.StatusCreated {
			t.Fatalf("%s: %d %v", name, code, b)
		}
		out[name] = rbacLogin(t, ts.URL, name, gapPass)
	}
	return out
}

// Tarjima (`translate`) registr provodkalarini beradi: `mappings: run` yetmaydi, registrni öqiş huquqi va qator çeklovi ham
// kerak (O132).

func mappingReg(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	layer := t.TempDir()
	role := "kind: role\nname: Mapper\npermissions:\n  mappings:\n    NationalToIFRS: [run]\n"
	if err := os.WriteFile(filepath.Join(layer, "mapper.yaml"), []byte(role), 0o600); err != nil {
		t.Fatal(err)
	}
	reg, err := metadata.LoadDirs(filepath.Join("..", "cmd", "irmoqdemo", "schema"), layer)
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_MappingLedgerRights(t *testing.T) {
	runMappingLedgerRights(t, testServerSQLiteReg(t, mappingReg(t), nil, withAuthFile(t)))
}

func TestIntegration_MappingLedgerRights(t *testing.T) {
	runMappingLedgerRights(t, testServerPostgresReg(t, mappingReg(t), nil, withAuthFile(t)))
}

func runMappingLedgerRights(t *testing.T, ts *httptest.Server) {
	api := ts.URL + "/api/v1/"
	tok := gapUsers(t, ts, map[string][]string{
		"mapper":  {"Mapper"},
		"full":    {"Mapper", "Accountant"},
		"expense": {"Mapper", "ExpenseAccountant"},
		"nobody":  {"Mapper", "CounterpartyAccountant"}, // `customer` belgisi berilmagan: heç narsa körmaydi
	}, nil)
	call := func(user, method, path string, body any, want int) map[string]any {
		t.Helper()
		code, b := rbacCall(t, method, api+path, tok[user], body)
		if code != want {
			t.Fatalf("%s %s %s: %d %v, kutilgan %d", user, method, path, code, b, want)
		}
		return b
	}
	id := func(m map[string]any) string { return m["id"].(string) }
	unit := id(call("boss", "POST", "catalogs/Units", map[string]any{"title": "dona"}, 201))
	item := id(call("boss", "POST", "catalogs/Items", map[string]any{"title": "A", "unit": unit, "price": "10.00"}, 201))
	cp := id(call("boss", "POST", "catalogs/Counterparties", map[string]any{"title": "K", "tin": "123456789"}, 201))
	acc := id(call("boss", "GET", "charts/Main/9410", nil, 200))
	for doc, body := range map[string]map[string]any{
		"Receipt": {"header": map[string]any{"supplier": cp}, "sections": map[string]any{"rows": []map[string]any{{"item": item, "quantity": "2", "price": "100.00"}}}},
		"Expense": {"header": map[string]any{"supplier": cp, "account": acc, "amount": "30.00", "note": "n"}, "sections": map[string]any{}},
	} {
		call("boss", "POST", "documents/"+doc+"/"+id(call("boss", "POST", "documents/"+doc, body, 201))+"/post", map[string]any{"period": "2026-01-05T09:00:00Z"}, 200)
	}

	// Kontragent belgisi katta harf bilan berilgan: provodkada kiçik harfda (O237).
	rbacCall(t, "POST", api+"users", tok["boss"], map[string]any{"name": "upper", "password": gapPass, "roles": []string{"Mapper", "CounterpartyAccountant"},
		"attrs": map[string]string{"customer": strings.ToUpper(cp)}})
	tok["upper"] = rbacLogin(t, ts.URL, "upper", gapPass)
	if _, rows := rbacCallList(t, api+"ledgers/Journal", tok["upper"]); len(rows) != 2 {
		t.Errorf("subkonto qoidasi, röyxat: %d ta provodka, kutilgan 2", len(rows))
	}
	for _, own := range []string{cp, strings.ToUpper(cp)} {
		code, rows := turnoverAs(t, api, tok["upper"], map[string]any{"by": []string{"Counterparties"}, "subconto": map[string]string{"Counterparties": own}})
		if code != 200 || len(rows) == 0 {
			t.Errorf("subkonto qoidasi, aylanma (%s): %d, %d qator", own, code, len(rows))
		}
	}

	const translate = "chart-mappings/NationalToIFRS/translate?ledger=Journal"
	// Öqib bölmaydigan va yöq registr bir xil javob beradi: nomni taxmin qilib bilib bölmaydi.
	for _, name := range []string{"Journal", "Nomalum"} {
		b := call("mapper", "GET", "chart-mappings/NationalToIFRS/translate?ledger="+name, nil, http.StatusForbidden)
		delete(b, "incident")
		if want := map[string]any{"error": "bu amal uchun ruxsat yo'q", "code": "forbidden"}; !maps.Equal(b, want) {
			t.Errorf("%s: %v", name, b)
		}
	}
	call("boss", "GET", "chart-mappings/NationalToIFRS/translate?ledger=Nomalum", nil, http.StatusBadRequest)
	if b := call("mapper", "GET", translate, nil, http.StatusForbidden); b["code"] != "forbidden" {
		t.Errorf("registrni öqiş huquqi yöq: %v", b)
	}
	for user, want := range map[string]int{"boss": 2, "full": 2, "expense": 1, "nobody": 0, "upper": 2} {
		if n := len(call(user, "GET", translate, nil, 200)["entries"].([]any)); n != want {
			t.Errorf("%s: %d ta provodka, kutilgan %d", user, n, want)
		}
		if n := len(call(user, "GET", translate+"&aggregate=true", nil, 200)["aggregate"].([]any)); n != want {
			t.Errorf("%s: jamida %d juftlik, kutilgan %d", user, n, want)
		}
	}
}

func turnoverAs(t *testing.T, api, token string, body map[string]any) (int, []map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	req, err := http.NewRequest("POST", api+"ledgers/Journal/turnover", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var rows []map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&rows)
	return resp.StatusCode, rows
}
