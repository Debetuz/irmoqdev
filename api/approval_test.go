package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Kelishuv (согласование): qadamlar, rollar, `when` sharti, require_for_post, tahrirda bekor bo'lishi. Ikkala backend.

const approvalDocYAML = `kind: document
name: Purchase
header:
  - {name: title, type: string, length: 50}
  - {name: amount, type: decimal, precision: 15, scale: 2}
approval:
  require_for_post: true
  steps:
    - {name: head, role: Manager, synonyms: {ru: Руководитель}}
    - {name: finance, role: Finance, when: [{field: amount, gte: "1000"}]}
script_inline: |
  x := 1
`

func approvalSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"documents/purchase.yaml": &fstest.MapFile{Data: []byte(approvalDocYAML)},
		"roles/manager.yaml":      &fstest.MapFile{Data: []byte("kind: role\nname: Manager\npermissions:\n  documents: {\"*\": [read]}\n")},
		"roles/finance.yaml":      &fstest.MapFile{Data: []byte("kind: role\nname: Finance\npermissions:\n  documents: {\"*\": [read]}\n")},
		"roles/clerk.yaml":        &fstest.MapFile{Data: []byte("kind: role\nname: Clerk\npermissions:\n  documents: {\"*\": [read, write, post]}\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_Approval(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	runApproval(t, testServerSQLiteReg(t, approvalSchema(t), nil, func(s *Server) { s.AuthPath = authPath }))
}

func TestIntegration_Approval(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	runApproval(t, testServerPostgresReg(t, approvalSchema(t), nil, func(s *Server) { s.AuthPath = authPath }))
}

func runApproval(t *testing.T, ts *httptest.Server) {
	base := ts.URL
	const pw = "correct-horse-1"
	if code, b := rbacCall(t, "POST", base+"/api/v1/users", "", map[string]any{"name": "boss", "password": pw}); code != http.StatusCreated {
		t.Fatalf("admin: %d %v", code, b)
	}
	admin := rbacLogin(t, base, "boss", pw)
	for _, u := range []map[string]any{
		{"name": "clerk", "password": pw, "roles": []string{"Clerk"}},
		{"name": "mgr", "password": pw, "roles": []string{"Manager"}},
		{"name": "fin", "password": pw, "roles": []string{"Finance"}},
	} {
		if code, b := rbacCall(t, "POST", base+"/api/v1/users", admin, u); code != http.StatusCreated {
			t.Fatalf("user: %d %v", code, b)
		}
	}
	clerk, mgr, fin := rbacLogin(t, base, "clerk", pw), rbacLogin(t, base, "mgr", pw), rbacLogin(t, base, "fin", pw)

	mk := func(amount string) string {
		t.Helper()
		code, d := rbacCall(t, "POST", base+"/api/v1/documents/Purchase", clerk, map[string]any{"header": map[string]any{"title": "x", "amount": amount}, "sections": map[string]any{}})
		if code != http.StatusCreated {
			t.Fatalf("create: %d %v", code, d)
		}
		return d["id"].(string)
	}
	url := func(id, tail string) string { return base + "/api/v1/documents/Purchase/" + id + tail }
	post := func(tok, id string) (int, map[string]any) {
		return rbacCall(t, "POST", url(id, "/post"), tok, map[string]any{})
	}

	// metadata: approval tavsifi
	_, meta := rbacCall(t, "GET", base+"/api/v1/metadata", clerk, nil)
	var found bool
	for _, d := range meta["documents"].([]any) {
		dm := d.(map[string]any)
		if dm["name"] == "Purchase" {
			ap, _ := dm["approval"].(map[string]any)
			if ap == nil || ap["require_for_post"] != true || len(ap["steps"].([]any)) != 2 {
				t.Fatalf("metadata approval: %v", dm["approval"])
			}
			found = true
		}
	}
	if !found {
		t.Fatal("metadata: Purchase yo'q")
	}

	// 1) Katta summa: ikki qadam.
	big := mk("1500.00")
	if code, b := post(clerk, big); code != http.StatusConflict || b["code"] != "approval_required" {
		t.Fatalf("kelishilmagan post: %d %v", code, b)
	}
	code, st := rbacCall(t, "GET", url(big, "/approval"), clerk, nil)
	if code != http.StatusOK || st["status"] != "" || st["can_submit"] != true || st["can_decide"] != false {
		t.Fatalf("boshlang'ich holat: %d %v", code, st)
	}
	if code, b := rbacCall(t, "POST", url(big, "/approval/submit"), mgr, map[string]any{}); code != http.StatusForbidden {
		t.Fatalf("yozish huquqisiz yuborish: %d %v", code, b)
	}
	code, st = rbacCall(t, "POST", url(big, "/approval/submit"), clerk, map[string]any{})
	if code != http.StatusOK || st["status"] != "pending" {
		t.Fatalf("submit: %d %v", code, st)
	}
	steps := st["steps"].([]any)
	if steps[0].(map[string]any)["state"] != "waiting" || steps[1].(map[string]any)["state"] != "waiting" {
		t.Fatalf("qadamlar: %v", steps)
	}
	if code, b := rbacCall(t, "POST", url(big, "/approval/submit"), clerk, map[string]any{}); code != http.StatusConflict || b["code"] != "approval_state" {
		t.Fatalf("takroriy submit: %d %v", code, b)
	}
	// Menga kelganlar: mgr ko'radi, fin hali ko'rmaydi.
	_, lst := rbacCallList(t, base+"/api/v1/approvals", mgr)
	if len(lst) != 1 || lst[0]["id"] != big || lst[0]["step"] != "head" {
		t.Fatalf("mgr ro'yxati: %v", lst)
	}
	if _, l := rbacCallList(t, base+"/api/v1/approvals", fin); len(l) != 0 {
		t.Fatalf("fin ro'yxati bo'sh bo'lishi kerak: %v", l)
	}
	// Noto'g'ri rol.
	if code, b := rbacCall(t, "POST", url(big, "/approval/decide"), fin, map[string]any{"decision": "approve"}); code != http.StatusForbidden || b["code"] != "forbidden" {
		t.Fatalf("fin head qadamini: %d %v", code, b)
	}
	if code, b := rbacCall(t, "POST", url(big, "/approval/decide"), mgr, map[string]any{"decision": "maybe"}); code != http.StatusBadRequest {
		t.Fatalf("noto'g'ri qaror: %d %v", code, b)
	}
	code, st = rbacCall(t, "POST", url(big, "/approval/decide"), mgr, map[string]any{"decision": "approve", "comment": "ok"})
	if code != http.StatusOK || st["status"] != "pending" || st["steps"].([]any)[0].(map[string]any)["user"] != "mgr" {
		t.Fatalf("head approve: %d %v", code, st)
	}
	if code, b := post(clerk, big); code != http.StatusConflict {
		t.Fatalf("bir qadam qolganda post: %d %v", code, b)
	}
	code, st = rbacCall(t, "POST", url(big, "/approval/decide"), fin, map[string]any{"decision": "approve"})
	if code != http.StatusOK || st["status"] != "approved" {
		t.Fatalf("finance approve: %d %v", code, st)
	}
	if code, b := rbacCall(t, "POST", url(big, "/approval/decide"), fin, map[string]any{"decision": "approve"}); code != http.StatusConflict {
		t.Fatalf("tugagan kelishuvda qaror: %d %v", code, b)
	}

	// 2) O'zgarishsiz saqlash kelishuvni saqlaydi, mazmun o'zgarsa bekor qiladi.
	if code, b := rbacCall(t, "PUT", url(big, ""), clerk, map[string]any{"header": map[string]any{"title": "x"}}); code != http.StatusNoContent {
		t.Fatalf("o'zgarishsiz saqlash: %d %v", code, b)
	}
	if _, st = rbacCall(t, "GET", url(big, "/approval"), clerk, nil); st["status"] != "approved" {
		t.Fatalf("o'zgarishsiz saqlashdan keyin: %v", st)
	}
	if code, b := rbacCall(t, "PUT", url(big, ""), clerk, map[string]any{"header": map[string]any{"title": "y"}}); code != http.StatusOK && code != http.StatusNoContent {
		t.Fatalf("tahrir: %d %v", code, b)
	}
	if _, st = rbacCall(t, "GET", url(big, "/approval"), clerk, nil); st["status"] != "" {
		t.Fatalf("tahrirdan keyin: %v", st)
	}
	if code, b := post(clerk, big); code != http.StatusConflict {
		t.Fatalf("tahrirdan keyin post: %d %v", code, b)
	}
	rbacCall(t, "POST", url(big, "/approval/submit"), clerk, map[string]any{})
	rbacCall(t, "POST", url(big, "/approval/decide"), mgr, map[string]any{"decision": "approve"})
	rbacCall(t, "POST", url(big, "/approval/decide"), fin, map[string]any{"decision": "approve"})
	if code, b := post(clerk, big); code != http.StatusOK {
		t.Fatalf("kelishilgan post: %d %v", code, b)
	}
	if code, b := rbacCall(t, "POST", url(big, "/approval/submit"), clerk, map[string]any{}); code != http.StatusConflict {
		t.Fatalf("o'tkazilgan hujjatni yuborish: %d %v", code, b)
	}

	// 3) Kichik summa: finance qadami o'tkazib yuboriladi; rad etish va qayta yuborish.
	small := mk("100.00")
	code, st = rbacCall(t, "POST", url(small, "/approval/submit"), clerk, map[string]any{})
	if code != http.StatusOK || st["steps"].([]any)[1].(map[string]any)["state"] != "skipped" {
		t.Fatalf("kichik submit: %d %v", code, st)
	}
	code, st = rbacCall(t, "POST", url(small, "/approval/decide"), mgr, map[string]any{"decision": "reject", "comment": "yo'q"})
	if code != http.StatusOK || st["status"] != "rejected" || st["can_submit"] != false {
		t.Fatalf("reject (mgr yozolmaydi): %d %v", code, st)
	}
	if _, st = rbacCall(t, "GET", url(small, "/approval"), clerk, nil); st["can_submit"] != true {
		t.Fatalf("rad etilgandan keyin qayta yuborish mumkin: %v", st)
	}
	code, st = rbacCall(t, "POST", url(small, "/approval/submit"), clerk, map[string]any{})
	if code != http.StatusOK || st["round"] != float64(2) || st["status"] != "pending" {
		t.Fatalf("qayta submit: %d %v", code, st)
	}
	rbacCall(t, "POST", url(small, "/approval/decide"), admin, map[string]any{"decision": "approve"})
	if code, b := post(clerk, small); code != http.StatusOK {
		t.Fatalf("kichik post: %d %v", code, b)
	}

	// Tarixda kelishuv amallari.
	_, hist := rbacCallList(t, base+"/api/v1/history/document/Purchase/"+small, admin)
	acts := map[string]int{}
	for _, h := range hist {
		acts[h["action"].(string)]++
	}
	if acts["approval_submit"] != 2 || acts["approval_reject"] != 1 || acts["approval_approve"] != 1 {
		t.Fatalf("tarix: %v", acts)
	}
}

// rbacCallList — massiv qaytaradigan GET.
func rbacCallList(t *testing.T, url, token string) (int, []map[string]any) {
	t.Helper()
	req, _ := http.NewRequest("GET", url, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out []map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func TestApprovalValidation(t *testing.T) {
	cases := map[string]string{
		"noma'lum rol":        "approval:\n  steps:\n    - {name: a, role: Ghost}\n",
		"qadamsiz":            "approval:\n  steps: []\n",
		"takroriy qadam":      "approval:\n  steps:\n    - {name: a, role: Manager}\n    - {name: a, role: Manager}\n",
		"noma'lum maydon":     "approval:\n  steps:\n    - {name: a, role: Manager, when: [{field: nope, equals: x}]}\n",
		"gte sonsiz maydonda": "approval:\n  steps:\n    - {name: a, role: Manager, when: [{field: title, gte: \"5\"}]}\n",
		"gte son emas":        "approval:\n  steps:\n    - {name: a, role: Manager, when: [{field: amount, gte: abc}]}\n",
	}
	for name, ap := range cases {
		doc := "kind: document\nname: D\nheader:\n  - {name: title, type: string, length: 10}\n  - {name: amount, type: decimal, precision: 15, scale: 2}\n" + ap
		_, err := metadata.LoadFS(fstest.MapFS{
			"documents/d.yaml":   &fstest.MapFile{Data: []byte(doc)},
			"roles/manager.yaml": &fstest.MapFile{Data: []byte("kind: role\nname: Manager\npermissions:\n  documents: {\"*\": [read]}\n")},
		}, ".")
		if err == nil {
			t.Errorf("%s: xato kutilgan edi", name)
		}
	}
}
