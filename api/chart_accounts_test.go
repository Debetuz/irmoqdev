package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Hisoblar rejasi — 1C modeli (2026-09-18): oldindan belgilangan hisoblar
// sxemadan, buxgalter dasturda qo'shgan hisoblar bazadan; skript ularga
// hujjat maydoni (`ref: ChartOfAccounts.Main`) yoki kod orqali yozadi.

func chartAccountsSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	files := map[string]string{
		"catalogs/partners.yaml":       "kind: catalog\nname: Partners\nattributes:\n  - name: title\n    type: string\n    length: 100\n",
		"subconto_types/partners.yaml": "kind: subconto_type\nname: Partners\nallowed_refs: [Catalog.Partners]\n",
		"charts/main.yaml": "kind: chart_of_accounts\nname: Main\naccounts:\n" +
			"  - name: acc_50\n    code: \"5010\"\n    title: \"Kassa\"\n" +
			"  - name: acc_60\n    code: \"6000\"\n    title: \"Hisob-kitoblar\"\n    is_group: true\n" +
			"  - name: acc_94\n    code: \"9400\"\n    title: \"Davr xarajatlari\"\n    is_group: true\n",
		"accounting_registers/journal.yaml": "kind: accounting_register\nname: Journal\nchart: Main\n" +
			"resources:\n  - name: amount\n    type: decimal\n    precision: 18\n    scale: 2\n",
		// Hisob hujjatda tanlanadi (1C'dagi "СчетУчета" maydoni).
		"documents/payment.yaml": "kind: document\nname: Payment\nheader:\n" +
			"  - name: account\n    type: ref\n    ref: ChartOfAccounts.Main\n" +
			"  - name: amount\n    type: decimal\n    precision: 18\n    scale: 2\n" +
			"post_ledgers: [Journal]\n" +
			"script_inline: |\n  entries.Journal.add({debit: header.account, credit: \"acc_50\", amount: decimal(header.amount)})\n",
		// Skript dasturda qo'shilgan hisobga KOD bilan yozadi.
		"documents/fee.yaml": "kind: document\nname: Fee\nheader:\n" +
			"  - name: amount\n    type: decimal\n    precision: 18\n    scale: 2\n" +
			"post_ledgers: [Journal]\n" +
			"script_inline: |\n  entries.Journal.add({debit: \"9410\", credit: \"acc_50\", amount: decimal(header.amount)})\n",
	}
	fs := fstest.MapFS{}
	for k, v := range files {
		fs[k] = &fstest.MapFile{Data: []byte(v)}
	}
	reg, err := metadata.LoadFS(fs, ".")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	return reg
}

func TestSQLite_ChartAccounts(t *testing.T) {
	reg := chartAccountsSchema(t)
	eng, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "irmoq.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	t.Cleanup(func() { _ = eng.Close() })
	ddl, err := sqlite.GenerateDDL(reg)
	if err != nil {
		t.Fatalf("GenerateDDL: %v", err)
	}
	ctx := context.Background()
	if err := sqlite.ApplyDDL(ctx, eng.DB(), ddl.Statements()); err != nil {
		t.Fatalf("ApplyDDL: %v", err)
	}
	if err := sqlite.SeedAllChartsOfAccounts(ctx, eng.DB(), reg); err != nil {
		t.Fatalf("seed: %v", err)
	}
	ts := httptest.NewServer(NewServer(reg, eng).Routes())
	t.Cleanup(ts.Close)
	runChartAccounts(t, ts)
}

func TestIntegration_ChartAccounts(t *testing.T) {
	db := testDB(t)
	reg := chartAccountsSchema(t)
	freshSchema(t, db, reg)
	ts := httptest.NewServer(NewServer(reg, postgres.NewEngine(db)).Routes())
	t.Cleanup(ts.Close)
	runChartAccounts(t, ts)
}

func runChartAccounts(t *testing.T, ts *httptest.Server) {
	createAcc := func(body map[string]any) (int, map[string]any) {
		t.Helper()
		resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/charts/Main", body)
		return resp.StatusCode, got
	}

	// ---- Hisob qo'shish ----
	code, sub := createAcc(map[string]any{"code": "6010", "title": "Ta'minotchilar", "parent": "acc_60", "required_subconto": []string{"Partners"}})
	if code != http.StatusCreated || sub["predefined"] != false || sub["name"] != "" || sub["parent_code"] != "6000" {
		t.Fatalf("subschyot qo'shish: %d %v", code, sub)
	}
	code, exp := createAcc(map[string]any{"code": "9410", "title": "Bank xizmatlari", "parent": "9400"})
	if code != http.StatusCreated {
		t.Fatalf("xarajat subschyoti: %d %v", code, exp)
	}
	expID := exp["id"].(string)

	for _, c := range []struct {
		name string
		body map[string]any
		want int
		msg  string
	}{
		{"barg ostiga", map[string]any{"code": "5011", "title": "X", "parent": "acc_50"}, http.StatusBadRequest, "guruh emas"},
		{"takroriy kod", map[string]any{"code": "5010", "title": "X"}, http.StatusConflict, "allaqachon bor"},
		{"noma'lum subkonto", map[string]any{"code": "7000", "title": "X", "required_subconto": []string{"Yoq"}}, http.StatusBadRequest, "noma'lum subkonto"},
		{"bo'sh kod", map[string]any{"code": " ", "title": "X"}, http.StatusBadRequest, "kodi"},
		{"noma'lum ota", map[string]any{"code": "7001", "title": "X", "parent": "9999"}, http.StatusBadRequest, "topilmadi"},
	} {
		code, got := createAcc(c.body)
		if msg, _ := got["error"].(string); code != c.want || !strings.Contains(msg, c.msg) {
			t.Errorf("%s: %d %q kutilgandi, olingani %d %v", c.name, c.want, c.msg, code, got)
		}
	}

	// ---- Ro'yxat: ikki tur hisob birga ----
	resp, list := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/charts/Main", nil)
	if resp.StatusCode != http.StatusOK || len(list) != 5 {
		t.Fatalf("ro'yxat: %d %v", resp.StatusCode, list)
	}
	predef := map[string]bool{}
	for _, a := range list {
		predef[a["code"].(string)] = a["predefined"] == true
	}
	if !predef["5010"] || !predef["6000"] || predef["6010"] || predef["9410"] {
		t.Errorf("predefined bayroqlari: %v", predef)
	}
	if resp, got := doJSON(t, http.MethodGet, ts.URL+"/api/v1/charts/Main/9410", nil); resp.StatusCode != http.StatusOK || got["id"] != expID {
		t.Errorf("kod bo'yicha olish: %d %v", resp.StatusCode, got)
	}

	// ---- Hujjat maydoni orqali: buxgalter hisobni formada tanlaydi ----
	resp, doc := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Payment", map[string]any{
		"header": map[string]any{"account": expID, "amount": "150.00"},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("Payment: %d %v", resp.StatusCode, doc)
	}
	payID := doc["id"].(string)
	post := func(docName, id string) (int, map[string]any) {
		t.Helper()
		resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+docName+"/"+id+"/post", map[string]any{"period": "2026-09-01T10:00:00Z"})
		return resp.StatusCode, body
	}
	if code, body := post("Payment", payID); code != http.StatusOK {
		t.Fatalf("Payment post: %d %v", code, body)
	}
	resp, entries := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/ledgers/Journal?recorder_id="+payID, nil)
	if resp.StatusCode != http.StatusOK || len(entries) != 1 || !strings.EqualFold(entries[0]["debit_account"].(string), expID) {
		t.Fatalf("provodka dasturda qo'shilgan hisobga yozilishi kerak edi: %d %v", resp.StatusCode, entries)
	}

	// ---- Skript kod bilan ----
	resp, fee := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Fee", map[string]any{"header": map[string]any{"amount": "10.00"}})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("Fee: %d %v", resp.StatusCode, fee)
	}
	if code, body := post("Fee", fee["id"].(string)); code != http.StatusOK {
		t.Fatalf("Fee post (kod bilan): %d %v", code, body)
	}

	// ---- Balans kod bilan so'raladi ----
	resp, bal := doJSONArray(t, http.MethodPost, ts.URL+"/api/v1/ledgers/Journal/balances", map[string]any{
		"resources": []string{"amount"}, "accounts": []string{"9410", "acc_50"},
	})
	if resp.StatusCode != http.StatusOK || len(bal) != 2 {
		t.Fatalf("balans: %d %v", resp.StatusCode, bal)
	}
	net := func(i int) string {
		n, _ := bal[i]["net"].(map[string]any)
		s, _ := n["amount"].(string)
		return trimDec(s)
	}
	if net(0) != "160" || net(1) != "-160" {
		t.Errorf("9410 net=%s (160 kutilgandi), acc_50 net=%s (-160 kutilgandi)", net(0), net(1))
	}

	// ---- Guruh hisobga yozib bo'lmaydi (hujjat maydonida guruh tanlansa) ----
	resp, grp := doJSON(t, http.MethodGet, ts.URL+"/api/v1/charts/Main/acc_94", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("acc_94: %d %v", resp.StatusCode, grp)
	}
	resp, doc = doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Payment", map[string]any{
		"header": map[string]any{"account": grp["id"], "amount": "1.00"},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("Payment (guruh): %d %v", resp.StatusCode, doc)
	}
	if code, body := post("Payment", doc["id"].(string)); code != http.StatusBadRequest || !strings.Contains(body["error"].(string), "GURUH") {
		t.Errorf("guruh hisobga provodka: 400 kutilgandi, %d %v", code, body)
	}

	// ---- Tahrirlash: oldindan belgilangan — 409; dasturda qo'shilgan — ha ----
	if resp, got := doJSON(t, http.MethodPut, ts.URL+"/api/v1/charts/Main/acc_50", map[string]any{"title": "X", "version": 1}); resp.StatusCode != http.StatusConflict {
		t.Errorf("oldindan belgilangan hisobni tahrirlash: 409 kutilgandi, %d %v", resp.StatusCode, got)
	}
	resp, upd := doJSON(t, http.MethodPut, ts.URL+"/api/v1/charts/Main/9410", map[string]any{"title": "Bank komissiyasi", "is_active": false, "version": 1})
	if resp.StatusCode != http.StatusOK || upd["title"] != "Bank komissiyasi" || upd["is_active"] != false {
		t.Fatalf("tahrirlash: %d %v", resp.StatusCode, upd)
	}
	if resp, got := doJSON(t, http.MethodPut, ts.URL+"/api/v1/charts/Main/9410", map[string]any{"title": "Y", "version": 1}); resp.StatusCode != http.StatusConflict {
		t.Errorf("eskirgan version: 409 kutilgandi, %d %v", resp.StatusCode, got)
	}
	// Nofaol hisobga yangi provodka yozilmaydi.
	resp, fee2 := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Fee", map[string]any{"header": map[string]any{"amount": "5.00"}})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("Fee2: %d %v", resp.StatusCode, fee2)
	}
	if code, body := post("Fee", fee2["id"].(string)); code != http.StatusBadRequest || !strings.Contains(body["error"].(string), "nofaol") {
		t.Errorf("nofaol hisob: 400 kutilgandi, %d %v", code, body)
	}

	// ---- Unpost dasturda qo'shilgan hisob bilan ham ishlaydi ----
	// Fee shu hisobga bir xil vaqtda, Payment'dan KEYIN o'tkazilgan - u avval bekor qilinadi (2026-12-19:
	// bir xil vaqtdagi keyingi hujjat bekor qilishni to'sadi).
	if resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Fee/"+fee["id"].(string)+"/unpost", nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("Fee unpost: %d %v", resp.StatusCode, body)
	}
	if resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Payment/"+payID+"/unpost", nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("unpost: %d %v", resp.StatusCode, body)
	}

	// ---- Mavjud bo'lmagan hisob ID'si hujjatga yozilmaydi (FK) ----
	resp, bad := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Payment", map[string]any{
		"header": map[string]any{"account": "00000000-0000-4000-8000-000000000000", "amount": "1.00"},
	})
	if resp.StatusCode == http.StatusCreated {
		t.Errorf("mavjud bo'lmagan hisob bilan hujjat yaratilmasligi kerak edi: %v", bad)
	}
}
