package api

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"testing/fstest"
	"time"

	_ "github.com/lib/pq"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// ---------------------------------------------------------------------------
// Test sxemasi — Catalog.Items + Register.Stock + ChartOfAccounts.Main +
// AccountingRegister.JournalEntry + Document.Sale (ikkalasiga HAM yozadi:
// post_registers VA post_ledgers) — API'ning 5 ta qamrab olingan kind:
// turini BITTA hujjat orqali, uchidan-uchiga tekshirish uchun.
// ---------------------------------------------------------------------------

const saleScript = `
if header.number == "REJECT" {
    reject("test: skript ataylab rad etdi")
}
for row in rows {
    movements.Stock.add({movement_kind: "receipt", 
        item:      row.item,
        warehouse: header.warehouse,
        quantity:  decimal(row.qty).neg()
    })
}
entries.JournalEntry.add({
    debit:  "acc_cash",
    credit: "acc_expense",
    amount: decimal(header.amount)
})
`

func testAPISchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	fsys := fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte(
			"kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 100\n",
		)},
		"registers/stock.yaml": &fstest.MapFile{Data: []byte(
			"kind: register\n" +
				"name: Stock\n" +
				"type: balance\n" +
				"dimensions:\n" +
				"  - name: item\n" +
				"    type: ref\n" +
				"    ref: Catalog.Items\n" +
				"  - name: warehouse\n" +
				"    type: string\n" +
				"    length: 50\n" +
				"lock_order: [item, warehouse]\n" +
				"resources:\n" +
				"  - name: quantity\n" +
				"    type: decimal\n" +
				"    precision: 18\n" +
				"    scale: 3\n",
		)},
		"charts/main.yaml": &fstest.MapFile{Data: []byte(
			"kind: chart_of_accounts\n" +
				"name: Main\n" +
				"accounts:\n" +
				"  - name: acc_expense\n" +
				"    code: \"26\"\n" +
				"    title: \"Xarajatlar\"\n" +
				"  - name: acc_cash\n" +
				"    code: \"50\"\n" +
				"    title: \"Kassa\"\n",
		)},
		"accounting_registers/journal.yaml": &fstest.MapFile{Data: []byte(
			"kind: accounting_register\n" +
				"name: JournalEntry\n" +
				"chart: Main\n" +
				"resources:\n" +
				"  - name: amount\n" +
				"    type: decimal\n" +
				"    precision: 18\n" +
				"    scale: 2\n",
		)},
		"information_registers/prices.yaml": &fstest.MapFile{Data: []byte(
			"kind: information_register\n" +
				"name: Prices\n" +
				"dimensions:\n" +
				"  - name: item\n" +
				"    type: ref\n" +
				"    ref: Catalog.Items\n" +
				"fields:\n" +
				"  - name: price\n" +
				"    type: decimal\n" +
				"    precision: 18\n" +
				"    scale: 2\n",
		)},
		"information_registers/item_warehouse.yaml": &fstest.MapFile{Data: []byte(
			"kind: information_register\n" +
				"name: ItemWarehouse\n" +
				"periodic: false\n" +
				"dimensions:\n" +
				"  - name: item\n" +
				"    type: ref\n" +
				"    ref: Catalog.Items\n" +
				"fields:\n" +
				"  - name: warehouse\n" +
				"    type: string\n" +
				"    length: 50\n",
		)},
		"information_registers/set_prices.yaml": &fstest.MapFile{Data: []byte(
			"kind: information_register\n" +
				"name: SetPrices\n" +
				"recorder: true\n" +
				"dimensions:\n" +
				"  - name: item\n" +
				"    type: ref\n" +
				"    ref: Catalog.Items\n" +
				"fields:\n" +
				"  - name: price\n" +
				"    type: decimal\n" +
				"    precision: 18\n" +
				"    scale: 2\n",
		)},
		"documents/price_setting.yaml": &fstest.MapFile{Data: []byte(
			"kind: document\n" +
				"name: PriceSetting\n" +
				"header:\n" +
				"  - name: number\n" +
				"    type: string\n" +
				"    length: 20\n" +
				"tabular_sections:\n" +
				"  rows:\n" +
				"    - name: item\n" +
				"      type: ref\n" +
				"      ref: Catalog.Items\n" +
				"    - name: price\n" +
				"      type: decimal\n" +
				"      precision: 18\n" +
				"      scale: 2\n" +
				"post_info_registers: [SetPrices]\n" +
				"script_inline: |\n" +
				indentLines("for row in rows {\n    records.SetPrices.add({item: row.item, price: decimal(row.price)})\n}\n"),
		)},
		"documents/sale.yaml": &fstest.MapFile{Data: []byte(
			"kind: document\n" +
				"name: Sale\n" +
				"header:\n" +
				"  - name: number\n" +
				"    type: string\n" +
				"    length: 20\n" +
				"  - name: warehouse\n" +
				"    type: string\n" +
				"    length: 50\n" +
				"  - name: amount\n" +
				"    type: decimal\n" +
				"    precision: 18\n" +
				"    scale: 2\n" +
				"tabular_sections:\n" +
				"  rows:\n" +
				"    - name: item\n" +
				"      type: ref\n" +
				"      ref: Catalog.Items\n" +
				"    - name: qty\n" +
				"      type: decimal\n" +
				"      precision: 18\n" +
				"      scale: 3\n" +
				"post_registers: [Stock]\n" +
				"post_ledgers: [JournalEntry]\n" +
				"script_inline: |\n" +
				indentLines(saleScript),
		)},
	}
	reg, err := metadata.LoadFS(fsys, ".")
	if err != nil {
		t.Fatalf("test sxemasi yuklanmadi: %v", err)
	}
	return reg
}

// indentLines — document_test.go'dagi indentScript bilan bir xil maqsad:
// YAML'ning script_inline'i uchun har qatorni 4 bo'shliq bilan chekinтиradi.
func indentLines(s string) string {
	out := ""
	for _, l := range splitLines(s) {
		out += "    " + l + "\n"
	}
	return out
}

func splitLines(s string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			if i > start {
				lines = append(lines, s[start:i])
			}
			start = i + 1
		}
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("IRMOQ_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("IRMOQ_TEST_DATABASE_URL o'rnatilmagan — integratsion test skip qilindi")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("ulanib bo'lmadi: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Ping(); err != nil {
		t.Fatalf("ping muvaffaqiyatsiz: %v", err)
	}
	return db
}

func freshSchema(t *testing.T, db *sql.DB, reg *metadata.SchemaRegistry) {
	t.Helper()
	ctx := context.Background()
	if _, err := db.ExecContext(ctx, "DROP SCHEMA public CASCADE; CREATE SCHEMA public;"); err != nil {
		t.Fatalf("sxemani tozalab bo'lmadi: %v", err)
	}
	ddl, err := postgres.GenerateDDL(reg)
	if err != nil {
		t.Fatalf("GenerateDDL: %v", err)
	}
	if err := postgres.ApplyDDL(ctx, db, ddl.Statements()); err != nil {
		t.Fatalf("ApplyDDL: %v", err)
	}
	if len(reg.ChartsOfAccounts) > 0 {
		if err := postgres.SeedAllChartsOfAccounts(ctx, db, reg); err != nil {
			t.Fatalf("SeedAllChartsOfAccounts: %v", err)
		}
	}
}

// testServer — yangi httptest.Server, haqiqiy PostgreSQL'ga ulangan,
// testAPISchema() bilan tayyorlangan.
func testServer(t *testing.T) (*httptest.Server, *metadata.SchemaRegistry) {
	t.Helper()
	db := testDB(t)
	reg := testAPISchema(t)
	freshSchema(t, db, reg)
	srv := NewServer(reg, postgres.NewEngine(db))
	ts := httptest.NewServer(srv.Routes())
	t.Cleanup(ts.Close)
	return ts, reg
}

// ---------------------------------------------------------------------------
// Kichik HTTP mijoz yordamchilari
// ---------------------------------------------------------------------------

func doJSON(t *testing.T, method, url string, body any) (*http.Response, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("json.Marshal: %v", err)
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	var parsed map[string]any
	if len(data) > 0 {
		_ = json.Unmarshal(data, &parsed) // ro'yxat javoblari uchun ishlamaydi — alohida qayta o'qiladi
	}
	return resp, parsed
}

func doJSONArray(t *testing.T, method, url string, body any) (*http.Response, []map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("json.Marshal: %v", err)
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	var parsed []map[string]any
	if len(data) > 0 {
		_ = json.Unmarshal(data, &parsed)
	}
	return resp, parsed
}

// ---------------------------------------------------------------------------
// Testlar
// ---------------------------------------------------------------------------

func TestIntegration_Schema(t *testing.T) {
	ts, _ := testServer(t)
	resp, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/schema", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: %d", resp.StatusCode)
	}
	catalogs, _ := body["catalogs"].([]any)
	if len(catalogs) != 1 || catalogs[0] != "Items" {
		t.Fatalf("kutilmagan catalogs: %v", body["catalogs"])
	}
}

func TestIntegration_CatalogCRUD(t *testing.T) {
	ts, _ := testServer(t)
	runCatalogCRUD(t, ts)
}

// runCatalogCRUD — backend'dan mustaqil ssenariy (Postgres va SQLite
// testlari ikkalasi ham ishlatadi, qarang sqlite_integration_test.go).
func runCatalogCRUD(t *testing.T, ts *httptest.Server) {
	base := ts.URL + "/api/v1/catalogs/Items"

	resp, created := doJSON(t, http.MethodPost, base, map[string]any{"title": "Mahsulot-1"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create status: %d, body: %v", resp.StatusCode, created)
	}
	id, _ := created["id"].(string)
	if id == "" {
		t.Fatalf("id qaytmadi: %v", created)
	}

	resp2, got := doJSON(t, http.MethodGet, base+"/"+id, nil)
	if resp2.StatusCode != http.StatusOK || got["title"] != "Mahsulot-1" {
		t.Fatalf("get: status=%d body=%v", resp2.StatusCode, got)
	}

	resp3, list := doJSONArray(t, http.MethodGet, base+"?title=Mahsulot-1", nil)
	if resp3.StatusCode != http.StatusOK || len(list) != 1 {
		t.Fatalf("list: status=%d body=%v", resp3.StatusCode, list)
	}

	version := got["version"]
	resp4, _ := doJSON(t, http.MethodPut, base+"/"+id, map[string]any{"title": "Mahsulot-1-tahrirlangan", "version": version})
	if resp4.StatusCode != http.StatusNoContent {
		t.Fatalf("update status: %d", resp4.StatusCode)
	}

	_, got2 := doJSON(t, http.MethodGet, base+"/"+id, nil)
	if got2["title"] != "Mahsulot-1-tahrirlangan" {
		t.Fatalf("update ta'sir qilmadi: %v", got2)
	}

	// Eski version bilan qayta urinish — 409 kutiladi (optimistic concurrency).
	resp5, errBody := doJSON(t, http.MethodPut, base+"/"+id, map[string]any{"title": "yana", "version": version})
	if resp5.StatusCode != http.StatusConflict {
		t.Fatalf("eskirgan version kutilgan 409'ni bermadi: status=%d body=%v", resp5.StatusCode, errBody)
	}
}

func TestIntegration_CatalogCreate_MissingField(t *testing.T) {
	ts, _ := testServer(t)
	resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: %d, body: %v", resp.StatusCode, body)
	}
}

func TestIntegration_UnknownCatalog_404(t *testing.T) {
	ts, _ := testServer(t)
	resp, _ := doJSON(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Yoq", nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status: %d", resp.StatusCode)
	}
}

func TestIntegration_LedgerBalances_UnknownLedger_404(t *testing.T) {
	ts, _ := testServer(t)
	body := map[string]any{"resources": []string{"amount"}, "accounts": []string{"acc_cash"}}
	resp, respBody := doJSON(t, http.MethodPost, ts.URL+"/api/v1/ledgers/Yoq/balances", body)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status: %d body: %v", resp.StatusCode, respBody)
	}
}

func TestIntegration_LedgerBalances_UnknownAccount_400(t *testing.T) {
	ts, _ := testServer(t)
	body := map[string]any{"resources": []string{"amount"}, "accounts": []string{"acc_yoq"}}
	resp, respBody := doJSON(t, http.MethodPost, ts.URL+"/api/v1/ledgers/JournalEntry/balances", body)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("noma'lum hisob nomi uchun 400 kutilgandi, olingani: %d body: %v", resp.StatusCode, respBody)
	}
}

func TestIntegration_ChartOfAccounts(t *testing.T) {
	ts, _ := testServer(t)
	resp, list := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/charts/Main", nil)
	if resp.StatusCode != http.StatusOK || len(list) != 2 {
		t.Fatalf("status=%d list=%v", resp.StatusCode, list)
	}

	resp2, acc := doJSON(t, http.MethodGet, ts.URL+"/api/v1/charts/Main/acc_cash", nil)
	if resp2.StatusCode != http.StatusOK || acc["code"] != "50" {
		t.Fatalf("status=%d acc=%v", resp2.StatusCode, acc)
	}
}

// TestIntegration_DocumentFullLifecycle — Create -> Get -> Post (registr VA
// ledger'ga bir vaqtda) -> registr/ledger Find + balances -> Unpost -> Get
// (posted=false, harakatlar yo'q) — bitta hujjat orqali API'ning butun
// qamrovini uchidan-uchiga tekshiradi.
func TestIntegration_DocumentFullLifecycle(t *testing.T) {
	ts, _ := testServer(t)
	runDocumentFullLifecycle(t, ts)
}

func runDocumentFullLifecycle(t *testing.T, ts *httptest.Server) {

	// Avval bitta Items elementi kerak (Sale.rows[].item shu ID'ga ref).
	_, itemResp := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": "Noutbuk"})
	itemID, _ := itemResp["id"].(string)
	if itemID == "" {
		t.Fatalf("item yaratilmadi: %v", itemResp)
	}

	createBody := map[string]any{
		"header": map[string]any{"number": "S-0001", "warehouse": "Markaziy", "amount": "150000.00"},
		"sections": map[string]any{
			"rows": []map[string]any{
				{"item": itemID, "qty": "2.000"},
			},
		},
	}
	resp, created := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale", createBody)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create status=%d body=%v", resp.StatusCode, created)
	}
	docID, _ := created["id"].(string)
	if docID == "" {
		t.Fatalf("doc id qaytmadi: %v", created)
	}

	resp2, got := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/Sale/"+docID, nil)
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("get status=%d", resp2.StatusCode)
	}
	header, _ := got["header"].(map[string]any)
	if header["number"] != "S-0001" {
		t.Fatalf("header noto'g'ri: %v", got)
	}

	period := time.Date(2026, 9, 9, 0, 0, 0, 0, time.UTC).Format(time.RFC3339)
	postBody := map[string]any{
		"period": period,
		"prefetch": []map[string]any{
			{
				"register":  "Stock",
				"resources": []string{"quantity"},
				"keys":      []map[string]any{{"item": itemID, "warehouse": "Markaziy"}},
			},
		},
	}
	resp3, postResult := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale/"+docID+"/post", postBody)
	if resp3.StatusCode != http.StatusOK {
		t.Fatalf("post status=%d body=%v", resp3.StatusCode, postResult)
	}

	// Registr — Find orqali yozilgan harakatni tekshirish.
	resp4, movements := doJSONArray(t, http.MethodGet, fmt.Sprintf("%s/api/v1/registers/Stock?recorder_id=%s", ts.URL, docID), nil)
	if resp4.StatusCode != http.StatusOK || len(movements) != 1 {
		t.Fatalf("register find: status=%d movements=%v", resp4.StatusCode, movements)
	}
	if movements[0]["quantity"] != "-2.000" {
		t.Fatalf("kutilmagan quantity: %v", movements[0]["quantity"])
	}

	// Registr balansi.
	balBody := map[string]any{
		"resources": []string{"quantity"},
		"keys":      []map[string]any{{"item": itemID, "warehouse": "Markaziy"}},
	}
	resp5, balances := doJSONArray(t, http.MethodPost, ts.URL+"/api/v1/registers/Stock/balances", balBody)
	if resp5.StatusCode != http.StatusOK || len(balances) != 1 {
		t.Fatalf("balances: status=%d body=%v", resp5.StatusCode, balances)
	}
	if res, _ := balances[0]["resources"].(map[string]any); res["quantity"] != "-2.000" {
		t.Fatalf("kutilmagan balans: %v", balances[0])
	}

	// Ledger — Find orqali yozilgan provodkani tekshirish.
	resp6, entries := doJSONArray(t, http.MethodGet, fmt.Sprintf("%s/api/v1/ledgers/JournalEntry?recorder_id=%s", ts.URL, docID), nil)
	if resp6.StatusCode != http.StatusOK || len(entries) != 1 {
		t.Fatalf("ledger find: status=%d entries=%v", resp6.StatusCode, entries)
	}
	if entries[0]["amount"] != "150000.00" {
		t.Fatalf("kutilmagan amount: %v", entries[0]["amount"])
	}

	// Ledger balansi — acc_cash debit tomonda, acc_expense kredit tomonda
	// (saleScript: debit acc_cash, credit acc_expense).
	ledgerBalBody := map[string]any{
		"resources": []string{"amount"},
		"accounts":  []string{"acc_cash", "acc_expense"},
	}
	resp6b, ledgerBalances := doJSONArray(t, http.MethodPost, ts.URL+"/api/v1/ledgers/JournalEntry/balances", ledgerBalBody)
	if resp6b.StatusCode != http.StatusOK || len(ledgerBalances) != 2 {
		t.Fatalf("ledger balances: status=%d body=%v", resp6b.StatusCode, ledgerBalances)
	}
	cashBal := ledgerBalances[0]
	if cashBal["account"] != "acc_cash" || cashBal["found"] != true {
		t.Fatalf("kutilmagan acc_cash natijasi: %v", cashBal)
	}
	if d, _ := cashBal["debit"].(map[string]any); d["amount"] != "150000.00" {
		t.Fatalf("kutilmagan acc_cash.debit: %v", cashBal)
	}
	if n, _ := cashBal["net"].(map[string]any); n["amount"] != "150000.00" {
		t.Fatalf("kutilmagan acc_cash.net: %v", cashBal)
	}
	expenseBal := ledgerBalances[1]
	if expenseBal["account"] != "acc_expense" {
		t.Fatalf("kutilmagan acc_expense natijasi: %v", expenseBal)
	}
	if c, _ := expenseBal["credit"].(map[string]any); c["amount"] != "150000.00" {
		t.Fatalf("kutilmagan acc_expense.credit: %v", expenseBal)
	}
	if n, _ := expenseBal["net"].(map[string]any); n["amount"] != "-150000.00" {
		t.Fatalf("kutilmagan acc_expense.net: %v", expenseBal)
	}

	// Unpost.
	resp7, unpostBody := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale/"+docID+"/unpost", nil)
	if resp7.StatusCode != http.StatusNoContent {
		t.Fatalf("unpost status=%d body=%v", resp7.StatusCode, unpostBody)
	}

	_, movementsAfter := doJSONArray(t, http.MethodGet, fmt.Sprintf("%s/api/v1/registers/Stock?recorder_id=%s", ts.URL, docID), nil)
	if len(movementsAfter) != 0 {
		t.Fatalf("unpost'dan keyin ham harakat qolgan: %v", movementsAfter)
	}
	_, entriesAfter := doJSONArray(t, http.MethodGet, fmt.Sprintf("%s/api/v1/ledgers/JournalEntry?recorder_id=%s", ts.URL, docID), nil)
	if len(entriesAfter) != 0 {
		t.Fatalf("unpost'dan keyin ham provodka qolgan: %v", entriesAfter)
	}

	// Unpost'dan keyin ledger balansi ham topilmagan (Found=false) bo'lishi
	// kerak — "provodka bo'lmagan" bilan "qoldiq nolga teng"ni farqlash.
	_, ledgerBalAfter := doJSONArray(t, http.MethodPost, ts.URL+"/api/v1/ledgers/JournalEntry/balances", ledgerBalBody)
	if len(ledgerBalAfter) != 2 || ledgerBalAfter[0]["found"] != false || ledgerBalAfter[1]["found"] != false {
		t.Fatalf("unpost'dan keyin ledger balansi topilmagan (Found=false) kutilgandi: %v", ledgerBalAfter)
	}
}

// Hujjat sanasi (2026-12-06): "period" berilmasa hujjat sanasi bilan o'tkaziladi; boshqa period bilan
// o'tkazilsa, hujjat sanasi shu period'ga tenglashadi (1C kabi - harakatlar hujjat sanasi bilan).
func TestIntegration_DocumentPost_MissingPeriod(t *testing.T) {
	ts, _ := testServer(t)
	_, itemResp := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": "X"})
	itemID, _ := itemResp["id"].(string)

	resp, created := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale", map[string]any{
		"header": map[string]any{"number": "S-0002", "warehouse": "M", "amount": "1.00", "date": "2026-03-15T10:20:30Z"},
		"sections": map[string]any{
			"rows": []map[string]any{{"item": itemID, "qty": "1.000"}},
		},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create status=%d body=%v", resp.StatusCode, created)
	}
	docID, _ := created["id"].(string)

	resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale/"+docID+"/post", map[string]any{})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("post status=%d body=%v", resp.StatusCode, body)
	}
	_, moves := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/Stock?recorder_id="+docID, nil)
	if len(moves) == 0 || moves[0]["period"] != "2026-03-15T10:20:30Z" {
		t.Fatalf("harakat hujjat sanasi bilan yozilmadi: %v", moves)
	}

	// Bekor qilib, boshqa sana bilan o'tkazish - hujjat sanasi ham o'zgaradi.
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale/"+docID+"/unpost", nil); resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		t.Fatalf("unpost status=%d body=%v", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale/"+docID+"/post", map[string]any{"period": "2026-04-01T09:00:00Z"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("post status=%d body=%v", resp.StatusCode, b)
	}
	_, got := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/Sale/"+docID, nil)
	h, _ := got["header"].(map[string]any)
	if h["date"] != "2026-04-01T09:00:00Z" {
		t.Fatalf("o'tkazishdan keyin hujjat sanasi = %v, kutilgan 2026-04-01T09:00:00Z", h["date"])
	}
}
