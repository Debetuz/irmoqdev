package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/llm"
	"github.com/Debetuz/irmoqdev/query"
)

// scriptedAI - soxta SI mijozi: berilgan asbob chaqiruvlarini bajaradi va natijalarini javob matniga yozadi.
type scriptedAI struct {
	calls [][2]string // {asbob, argumentlar JSON}
	last  *llm.Request
}

func (f *scriptedAI) Run(ctx context.Context, req llm.Request) (*llm.Result, error) {
	f.last = &req
	res := &llm.Result{InputTokens: 100, OutputTokens: 20}
	var parts []string
	for _, c := range f.calls {
		step := llm.Step{Tool: c[0], Input: json.RawMessage(c[1])}
		found := false
		for _, tool := range req.Tools {
			if tool.Name == c[0] {
				found = true
				out, err := tool.Run(ctx, json.RawMessage(c[1]))
				if err != nil {
					step.Error = err.Error()
					parts = append(parts, "XATO: "+err.Error())
				} else {
					step.Output = out
					parts = append(parts, out)
				}
			}
		}
		if !found {
			step.Error = "asbob berilmagan"
			parts = append(parts, "ASBOB YO'Q")
		}
		res.Steps = append(res.Steps, step)
	}
	res.Text = strings.Join(parts, "\n")
	return res, nil
}

func aiTestServer(t *testing.T, postgres bool, fake *scriptedAI, authPath string) *httptest.Server {
	mod := func(s *Server) {
		s.AIClient = func(llm.Config) (llm.Client, error) { return fake, nil }
		s.AuthPath = authPath
	}
	if postgres {
		return testServerPostgresDemoWith(t, fixedNow, mod)
	}
	return testServerSQLiteDemoWith(t, fixedNow, mod)
}

func TestSQLite_AIChat(t *testing.T)      { runAIChat(t, false) }
func TestIntegration_AIChat(t *testing.T) { runAIChat(t, true) }

func runAIChat(t *testing.T, postgres bool) {
	fake := &scriptedAI{}
	authPath := filepath.Join(t.TempDir(), "auth.json")
	ts := aiTestServer(t, postgres, fake, authPath)
	base := ts.URL + "/api/v1"
	ask := func(token string) (int, map[string]any) {
		t.Helper()
		return rbacCall(t, "POST", base+"/ai/chat", token, map[string]any{"lang": "ru", "messages": []map[string]any{{"role": "user", "text": "Остатки?"}}})
	}

	// Ma'lumot: tovar, kirim 10 dona.
	_, unit := doJSON(t, http.MethodPost, base+"/catalogs/Units", map[string]any{"title": "dona"})
	_, item := doJSON(t, http.MethodPost, base+"/catalogs/Items", map[string]any{"title": "Daftar", "unit": unit["id"], "price": "5000.00"})
	cp := demoCounterparty(t, ts, "Kontragent")
	_, doc := doJSON(t, http.MethodPost, base+"/documents/Receipt", map[string]any{"header": map[string]any{"supplier": cp},
		"sections": map[string]any{"rows": []map[string]any{{"item": item["id"], "quantity": "10", "price": "1500.50"}}}})
	if resp, b := doJSON(t, http.MethodPost, base+"/documents/Receipt/"+doc["id"].(string)+"/post", map[string]any{"period": "2026-09-01T10:00:00Z"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("post: %v", b)
	}

	// 1) Standart holda SI o'chiq: chat 409, /metadata me.ai = false.
	if code, b := ask(""); code != http.StatusConflict || b["code"] != "ai_disabled" {
		t.Fatalf("o'chiq holat: %d %v", code, b)
	}
	if _, meta := doJSON(t, http.MethodGet, base+"/metadata", nil); meta["me"].(map[string]any)["ai"] != false {
		t.Fatalf("me.ai o'chiq bo'lishi kerak: %v", meta["me"])
	}

	// 2) Sozlama: noto'g'ri protokol rad, kalitsiz anthropic rad; saqlangach kalit qaytarilmaydi.
	if code, _ := rbacCall(t, "PUT", base+"/ai/settings", "", map[string]any{"enabled": true, "protocol": "x", "model": "m"}); code != http.StatusBadRequest {
		t.Fatalf("noto'g'ri protokol: %d", code)
	}
	if code, _ := rbacCall(t, "PUT", base+"/ai/settings", "", map[string]any{"enabled": true, "protocol": "anthropic", "model": "claude-opus-5-5"}); code != http.StatusBadRequest {
		t.Fatalf("kalitsiz anthropic: %d", code)
	}
	code, set := rbacCall(t, "PUT", base+"/ai/settings", "", map[string]any{"enabled": true, "protocol": "anthropic", "model": "claude-opus-5-5", "api_key": "sk-maxfiy"})
	if code != http.StatusOK || set["has_key"] != true || set["api_key"] != nil {
		t.Fatalf("sozlama: %d %v", code, set)
	}
	_, got := rbacCall(t, "GET", base+"/ai/settings", "", nil)
	if raw, _ := json.Marshal(got); strings.Contains(string(raw), "sk-maxfiy") || got["has_key"] != true || got["model"] != "claude-opus-5-5" {
		t.Fatalf("GET kalitni qaytarmasligi kerak: %s", raw)
	}
	// Kalitsiz PUT mavjud kalitni saqlaydi.
	if _, set := rbacCall(t, "PUT", base+"/ai/settings", "", map[string]any{"enabled": true, "protocol": "anthropic", "model": "claude-opus-5-5"}); set["has_key"] != true {
		t.Fatalf("kalit saqlanmadi: %v", set)
	}
	if code, tr := rbacCall(t, "POST", base+"/ai/settings/test", "", nil); code != http.StatusOK || tr["ok"] != true {
		t.Fatalf("sinov: %d %v", code, tr)
	}
	if _, meta := doJSON(t, http.MethodGet, base+"/metadata", nil); meta["me"].(map[string]any)["ai"] != true {
		t.Fatalf("me.ai yoqilishi kerak: %v", meta["me"])
	}

	// 3) Ochiq rejim (admin huquqi): manbalar ro'yxati, ustunlar, qoldiq so'rovi (parametr bilan).
	fake.calls = [][2]string{
		{"describe_data", `{}`},
		{"describe_data", `{"sources":["Catalog.Items"]}`},
		{"run_query", `{"query":"SELECT i.title AS title, b.quantity_balance AS qty FROM Register.Stock.Balance(&AsOf) AS b JOIN Catalog.Items AS i ON i.id = b.item","params":{"AsOf":"2026-12-01T00:00:00Z"}}`},
		{"run_query", `{"query":"SELECT * FROM Catalog.Nope"}`},
		{"run_query", `{"query":"DELETE FROM Catalog.Items"}`},
	}
	code, out := ask("")
	if code != http.StatusOK {
		t.Fatalf("chat: %d %v", code, out)
	}
	text := out["text"].(string)
	for _, want := range []string{`"Catalog.Items"`, `"Register.Stock"`, `"title":"Товары"`, `"name":"price"`, `"rows":[["Daftar","10.000"]]`, `"row_count":1`} {
		if !strings.Contains(text, want) {
			t.Errorf("javobda %s yo'q:\n%s", want, text)
		}
	}
	steps := out["steps"].([]any)
	if len(steps) != 5 || steps[2].(map[string]any)["summary"] != "1" || steps[3].(map[string]any)["error"] == nil || steps[4].(map[string]any)["error"] == nil {
		t.Fatalf("qadamlar: %v", steps)
	}
	if out["data_access"] != true || out["usage"].(map[string]any)["input_tokens"] != float64(100) {
		t.Fatalf("javob: %v", out)
	}
	// Tizim ko'rsatmasi: til, sana, so'rov tili ma'lumotnomasi; kalit yoki foydalanuvchi ma'lumoti yo'q.
	sys := fake.last.System
	if !strings.Contains(sys, "Answer in Russian") || !strings.Contains(sys, "2026-09-16") || !strings.Contains(sys, "Register.<Name>.Balance") || strings.Contains(sys, "sk-maxfiy") {
		t.Fatalf("tizim ko'rsatmasi:\n%s", sys)
	}

	// 4) Xabarlar tekshiruvi.
	for _, bad := range []any{
		[]map[string]any{}, []map[string]any{{"role": "system", "text": "x"}}, []map[string]any{{"role": "assistant", "text": "x"}},
		[]map[string]any{{"role": "user", "text": strings.Repeat("a", aiMaxMessageLen+1)}},
	} {
		if code, _ := rbacCall(t, "POST", base+"/ai/chat", "", map[string]any{"messages": bad}); code != http.StatusBadRequest {
			t.Errorf("noto'g'ri xabarlar qabul qilindi: %v", bad)
		}
	}

	// 5) Rollar: Storekeeper (ai, Items/Stock o'qiydi), Accountant (ai yo'q), RegionalSeller (ai, lekin qator cheklovi).
	const pw = "correct-horse-1"
	rbacCall(t, "POST", base+"/users", "", map[string]any{"name": "boss", "password": pw, "roles": []string{"admin"}})
	admin := rbacLogin(t, ts.URL, "boss", pw)
	for _, u := range []map[string]any{
		{"name": "keeper", "password": pw, "roles": []string{"Storekeeper"}},
		{"name": "acc", "password": pw, "roles": []string{"Accountant"}},
		{"name": "seller", "password": pw, "roles": []string{"RegionalSeller"}, "attrs": map[string]string{"customer": cp, "item": item["id"].(string)}},
	} {
		if code, b := rbacCall(t, "POST", base+"/users", admin, u); code != http.StatusCreated {
			t.Fatalf("foydalanuvchi %v: %d %v", u["name"], code, b)
		}
	}
	keeper, acc, seller := rbacLogin(t, ts.URL, "keeper", pw), rbacLogin(t, ts.URL, "acc", pw), rbacLogin(t, ts.URL, "seller", pw)

	// Storekeeper: o'ziga ruxsat etilgan manbalar ko'rinadi; ruxsatsiz manba (Sale, provodkalar) - rad,
	// havola bo'ylab o'tish va ichki so'rov orqali ham.
	fake.calls = [][2]string{
		{"describe_data", `{}`},
		{"run_query", `{"query":"SELECT b.item.title AS t, b.quantity_balance AS q FROM Register.Stock.Balance(NULL) AS b"}`},
		{"run_query", `{"query":"SELECT s.id FROM Document.Sale AS s"}`},
		{"run_query", `{"query":"SELECT i.title FROM Catalog.Items AS i WHERE i.id IN (SELECT r.item FROM Document.Sale.rows AS r)"}`},
		{"run_query", `{"query":"SELECT l.amount FROM Ledger.Journal AS l"}`},
		{"describe_data", `{"sources":["Document.Sale"]}`},
	}
	code, out = ask(keeper)
	if code != http.StatusOK {
		t.Fatalf("keeper chat: %d %v", code, out)
	}
	text = out["text"].(string)
	if !strings.Contains(text, `"name":"Register.Stock"`) || strings.Contains(text, `"name":"Document.Sale"`) || strings.Contains(text, `"name":"Ledger.Journal"`) {
		t.Errorf("keeper manbalari:\n%s", text)
	}
	if !strings.Contains(text, `"rows":[["Daftar","10.000"]]`) {
		t.Errorf("keeper qoldiq so'rovi:\n%s", text)
	}
	steps = out["steps"].([]any)
	for _, i := range []int{2, 3, 4, 5} {
		if e, _ := steps[i].(map[string]any)["error"].(string); e == "" {
			t.Errorf("keeper %d-qadam rad etilishi kerak edi: %v", i, steps[i])
		}
	}
	// Accountant: `ai` ruxsati yo'q - 403; /metadata me.ai = false.
	if code, b := ask(acc); code != http.StatusForbidden {
		t.Fatalf("ai ruxsatisiz: %d %v", code, b)
	}
	if _, meta := rbacCall(t, "GET", base+"/metadata", acc, nil); meta["me"].(map[string]any)["ai"] != false {
		t.Fatalf("acc me.ai: %v", meta["me"])
	}
	// RegionalSeller: qator cheklovi bor - ma'lumot asboblari berilmaydi, chat ishlaydi.
	fake.calls = [][2]string{{"run_query", `{"query":"SELECT i.title FROM Catalog.Items AS i"}`}}
	code, out = ask(seller)
	if code != http.StatusOK || out["data_access"] != false || len(fake.last.Tools) != 0 || !strings.Contains(out["text"].(string), "ASBOB YO'Q") {
		t.Fatalf("cheklangan foydalanuvchi: %d %v", code, out)
	}
	if !strings.Contains(fake.last.System, "NO access to the database") {
		t.Errorf("cheklangan foydalanuvchi ko'rsatmasi:\n%s", fake.last.System)
	}
	// Sozlama - faqat admin.
	if code, _ := rbacCall(t, "GET", base+"/ai/settings", keeper, nil); code != http.StatusForbidden {
		t.Fatalf("sozlama admin bo'lmaganga: %d", code)
	}
	// O'chirilsa - chat yana 409.
	rbacCall(t, "PUT", base+"/ai/settings", admin, map[string]any{"enabled": false, "protocol": "anthropic", "model": "claude-opus-5-5"})
	if code, b := ask(keeper); code != http.StatusConflict {
		t.Fatalf("o'chirilgach: %d %v", code, b)
	}
}

// Tizim ko'rsatmasidagi misol so'rovlar demo sxemada tahlildan o'tadi (ma'lumotnoma til bilan ajralib ketmasin).
func TestAI_GuideExamplesParse(t *testing.T) {
	reg := demoSchema(t)
	i := strings.Index(aiQueryGuide, "Examples")
	block := aiQueryGuide[i:]
	block = block[strings.Index(block, "\n")+1:]
	var queries []string
	for _, line := range strings.Split(strings.TrimRight(block, "\n"), "\n") {
		if strings.HasPrefix(line, "  SELECT") {
			queries = append(queries, strings.TrimSpace(line))
		} else if len(queries) > 0 {
			queries[len(queries)-1] += " " + strings.TrimSpace(line)
		}
	}
	if len(queries) < 2 {
		t.Fatalf("misollar topilmadi: %q", block)
	}
	for _, q := range queries {
		if _, err := query.Prepare(q, reg); err != nil {
			t.Errorf("misol tahlildan o'tmadi: %v\n%s", err, q)
		}
	}
}
