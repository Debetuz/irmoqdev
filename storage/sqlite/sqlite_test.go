package sqlite

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// SQLite Engine/Tx testlari (Bosqich C, 2026-09-14). ROADMAP.md §2.3
// tayyorlik mezoni — "bir xil test ssenariysi, boshqa backend":
// storage/postgres/postgres_test.go'dagi kontrakt ssenariylari shu yerda
// takrorlangan (bir xil testdata sxemasi, bir xil kutilgan qiymatlar), keyin
// SQLite'ga xos tur tizimi himoyalari alohida. Postgres testlaridan farqli —
// tashqi server/muhit o'zgaruvchisi kerak emas: har test o'z vaqtinchalik
// faylida, testlar HAR DOIM ishlaydi.

func testEngine(t *testing.T) (*Engine, *metadata.SchemaRegistry) {
	t.Helper()
	reg := mustLoadDDLTestdata(t)
	e, err := Open(filepath.Join(testutil.TempDir(t), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = e.Close() })
	ddl, err := GenerateDDL(reg)
	if err != nil {
		t.Fatalf("GenerateDDL: %v", err)
	}
	if err := ApplyDDL(context.Background(), e.DB(), ddl.Statements()); err != nil {
		t.Fatalf("ApplyDDL: %v\nDDL:\n%s", err, strings.Join(ddl.Statements(), "\n"))
	}
	return e, reg
}

func newUUID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func seedCatalogRow(t *testing.T, ctx context.Context, e *Engine, catalog, id string, fields map[string]any) {
	t.Helper()
	if err := e.Insert(ctx, storage.Record{Table: CatalogTable(catalog), ID: id, Fields: fields}); err != nil {
		t.Fatalf("seed %s: %v", catalog, err)
	}
}

func seedWarehouseAndItem(t *testing.T, ctx context.Context, e *Engine) (string, string) {
	t.Helper()
	whID, prodID := newUUID(), newUUID()
	seedCatalogRow(t, ctx, e, "Warehouses", whID, map[string]any{"code": "WH1", "title": "Ombor"})
	seedCatalogRow(t, ctx, e, "Items", prodID, map[string]any{"code": "P1", "title": "Mahsulot"})
	return whID, prodID
}

func stockRow(recorder string, lineNo int64, period time.Time, whID, prodID, qty, amount string) storage.Record {
	return storage.Record{Table: RegisterTable("Stock"), ID: newUUID(), Fields: map[string]any{
		"recorder_id": recorder, "recorder_type": "GoodsReceipt", "line_no": lineNo,
		"period": period, "warehouse": whID, "product": prodID,
		"movement_kind": "receipt", "quantity": qty, "amount": amount,
	}}
}

// expenseRow — chiqim harakati (movement_kind=expense); qiymatlar MUSBAT yoziladi.
func expenseRow(recorder string, lineNo int64, period time.Time, whID, prodID, qty, amount string) storage.Record {
	r := stockRow(recorder, lineNo, period, whID, prodID, qty, amount)
	r.Fields["movement_kind"] = "expense"
	return r
}

func ledgerRow(recorder string, period time.Time, debit, credit, amount string) storage.Record {
	return storage.Record{Table: LedgerTable("JournalEntry"), ID: newUUID(), Fields: map[string]any{
		"recorder_id": recorder, "recorder_type": "GoodsReceipt", "line_no": int64(1),
		"period": period, "debit_account": debit, "credit_account": credit,
		"subconto_dt": `{}`, "subconto_ct": `{}`, "amount": amount,
	}}
}

func bulkInsertCommit(t *testing.T, ctx context.Context, e *Engine, table string, recs []storage.Record) {
	t.Helper()
	tx, err := e.BeginTx(ctx)
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	if err := tx.BulkInsert(ctx, table, recs); err != nil {
		_ = tx.Rollback(ctx)
		t.Fatalf("BulkInsert: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("Commit: %v", err)
	}
}

func seedGoodsReceiptHeader(t *testing.T, ctx context.Context, e *Engine, whID string) string {
	t.Helper()
	id := newUUID()
	if err := e.Insert(ctx, storage.Record{
		Table: DocumentTable("GoodsReceipt"), ID: id,
		Fields: map[string]any{"number": "KIR-1", "doc_date": time.Now(), "warehouse": whID, "quality": "New"},
	}); err != nil {
		t.Fatalf("GoodsReceipt sarlavhasi Insert: %v", err)
	}
	return id
}

// ---------------------------------------------------------------------------
// Kontrakt ssenariylari (storage/postgres bilan bir xil)
// ---------------------------------------------------------------------------

func TestSQLite_ApplyDDL(t *testing.T) {
	e, _ := testEngine(t)
	for _, tbl := range []string{
		"catalog_items", "catalog_warehouses", "catalog_counterparties",
		"register_stock", "document_goodsreceipt", "document_goodsreceipt_items",
		"chart_main", "ledger_journalentry",
	} {
		var n int
		if err := e.DB().QueryRow("SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?", tbl).Scan(&n); err != nil || n != 1 {
			t.Errorf("jadval yaratilmagan: %s (n=%d, err=%v)", tbl, n, err)
		}
	}
	var fk int
	if err := e.DB().QueryRow("PRAGMA foreign_keys").Scan(&fk); err != nil || fk != 1 {
		t.Errorf("PRAGMA foreign_keys = %d (err=%v), kutilgan 1", fk, err)
	}
}

func TestSQLite_CatalogCRUD(t *testing.T) {
	e, _ := testEngine(t)
	ctx := context.Background()
	table := CatalogTable("Warehouses")

	whID := newUUID()
	seedCatalogRow(t, ctx, e, "Warehouses", whID, map[string]any{"code": "WH1", "title": "Markaziy ombor"})

	err := e.Insert(ctx, storage.Record{Table: table, ID: whID, Fields: map[string]any{"code": "WH1-DUP", "title": "Dublikat"}})
	if !errors.Is(err, storage.ErrDuplicate) {
		t.Errorf("ErrDuplicate kutilgandi, olingani: %v", err)
	}

	recs, err := e.Find(ctx, storage.Query{Table: table, Where: []storage.Condition{{Column: "code", Op: storage.OpEq, Value: "WH1"}}})
	if err != nil || len(recs) != 1 || recs[0].ID != whID {
		t.Fatalf("Find: recs=%+v err=%v", recs, err)
	}
	if recs[0].Fields["title"] != "Markaziy ombor" {
		t.Errorf("title = %v", recs[0].Fields["title"])
	}
	if _, ok := recs[0].Fields["created_at"].(time.Time); !ok {
		t.Errorf("created_at time.Time bo'lishi kerak, olingan: %T", recs[0].Fields["created_at"])
	}
	if recs[0].Fields["deleted"] != false {
		t.Errorf("deleted = %#v, kutilgan bool false", recs[0].Fields["deleted"])
	}

	if err := e.Update(ctx, table, whID, map[string]any{"title": "Yangilangan ombor"}, 1); err != nil {
		t.Fatalf("Update (to'g'ri version): %v", err)
	}
	if err := e.Update(ctx, table, whID, map[string]any{"title": "Yana"}, 1); !errors.Is(err, storage.ErrStaleState) {
		t.Errorf("ErrStaleState kutilgandi, olingani: %v", err)
	}
	if err := e.Update(ctx, table, newUUID(), map[string]any{"title": "Yo'q"}, 1); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("ErrNotFound kutilgandi, olingani: %v", err)
	}

	recs, err = e.Find(ctx, storage.Query{Table: table})
	if err != nil || len(recs) != 1 {
		t.Fatalf("Find: %v %+v", err, recs)
	}
	if recs[0].Fields["title"] != "Yangilangan ombor" {
		t.Errorf("Update natijasi: %v", recs[0].Fields["title"])
	}
	if v, ok := recs[0].Fields["version"].(int64); !ok || v != 2 {
		t.Errorf("version = %v (%T), kutilgan int64(2)", recs[0].Fields["version"], recs[0].Fields["version"])
	}
}

func TestSQLite_ForeignKeyViolation(t *testing.T) {
	e, _ := testEngine(t)
	ctx := context.Background()
	seedCatalogRow(t, ctx, e, "Items", newUUID(), map[string]any{"code": "X", "title": "X"})

	err := e.Insert(ctx, stockRow(newUUID(), 1, time.Now(), newUUID(), newUUID(), "10.000", "100.00"))
	if !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("FK buzilishida ErrNotFound kutilgandi, olingani: %v", err)
	}
	var re *storage.RefError
	if !errors.As(err, &re) || re.Column == "" || re.Value == "" {
		t.Errorf("FK xatosi maydon va qiymatni nomlashi kerak: %#v", err)
	}
	if !errors.Is(err, storage.ErrBadReference) {
		t.Errorf("ErrBadReference kutilgandi: %v", err)
	}
}

func TestSQLite_AppendOnly_RejectsUpdate(t *testing.T) {
	e, _ := testEngine(t)
	ctx := context.Background()
	if err := e.Update(ctx, RegisterTable("Stock"), newUUID(), map[string]any{"quantity": "1"}, -1); !errors.Is(err, storage.ErrAppendOnly) {
		t.Errorf("ErrAppendOnly kutilgandi, olingani: %v", err)
	}
	if err := e.Update(ctx, LedgerTable("JournalEntry"), newUUID(), map[string]any{"amount": "1"}, -1); !errors.Is(err, storage.ErrAppendOnly) {
		t.Errorf("ErrAppendOnly kutilgandi (ledger), olingani: %v", err)
	}
}

func TestSQLite_RegisterBulkInsertAndBalance(t *testing.T) {
	e, _ := testEngine(t)
	ctx := context.Background()
	whID, prodID := seedWarehouseAndItem(t, ctx, e)
	docID := newUUID()
	now := time.Now().UTC().Truncate(time.Second)

	bulkInsertCommit(t, ctx, e, RegisterTable("Stock"), []storage.Record{
		stockRow(docID, 1, now, whID, prodID, "100.000", "1000.00"),
		expenseRow(docID, 2, now.Add(time.Hour), whID, prodID, "30.000", "300.00"),
	})

	key := storage.BalanceKey{Dims: map[string]any{"warehouse": whID, "product": prodID}}
	balances, err := e.BatchGetBalances(ctx, storage.BalanceQuery{Register: "Stock", Resources: []string{"quantity", "amount"}, Keys: []storage.BalanceKey{key}})
	if err != nil {
		t.Fatalf("BatchGetBalances: %v", err)
	}
	bal, ok := balances[key.Hash()]
	if !ok {
		t.Fatalf("kalit topilmadi: %v", balances)
	}
	if bal.Resources["quantity"] != "70.000" || bal.Resources["amount"] != "700.00" {
		t.Errorf("balans = %v, kutilgan quantity=70.000 amount=700.00", bal.Resources)
	}

	otherKey := storage.BalanceKey{Dims: map[string]any{"warehouse": newUUID(), "product": prodID}}
	balances2, err := e.BatchGetBalances(ctx, storage.BalanceQuery{Register: "Stock", Resources: []string{"quantity"}, Keys: []storage.BalanceKey{otherKey}})
	if err != nil {
		t.Fatalf("BatchGetBalances: %v", err)
	}
	if _, ok := balances2[otherKey.Hash()]; ok {
		t.Error("harakat bo'lmagan kalit natijada bo'lmasligi kerak edi")
	}

	asOf := now.Add(30 * time.Minute)
	pit, err := e.BatchGetBalances(ctx, storage.BalanceQuery{Register: "Stock", Resources: []string{"quantity"}, Keys: []storage.BalanceKey{key}, AsOf: &asOf})
	if err != nil {
		t.Fatalf("BatchGetBalances (AsOf): %v", err)
	}
	if pit[key.Hash()].Resources["quantity"] != "100.000" {
		t.Errorf("Point-in-Time quantity = %s, kutilgan 100.000", pit[key.Hash()].Resources["quantity"])
	}
}

func TestSQLite_TxBatchGetBalances_SeesOwnUncommittedWrites(t *testing.T) {
	e, _ := testEngine(t)
	ctx := context.Background()
	whID, prodID := seedWarehouseAndItem(t, ctx, e)
	key := storage.BalanceKey{Dims: map[string]any{"warehouse": whID, "product": prodID}}
	q := storage.BalanceQuery{Register: "Stock", Resources: []string{"quantity"}, Keys: []storage.BalanceKey{key}}

	tx, err := e.BeginTx(ctx)
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := tx.Lock(ctx, []storage.LockKey{{Register: "Stock", Key: key}}); err != nil {
		t.Fatalf("Lock: %v", err)
	}

	before, err := tx.BatchGetBalances(ctx, q)
	if err != nil || len(before) != 0 {
		t.Fatalf("hali yozuv yo'q: %v %v", before, err)
	}
	if err := tx.BulkInsert(ctx, RegisterTable("Stock"), []storage.Record{
		stockRow(newUUID(), 1, time.Now(), whID, prodID, "50.000", "500.00"),
	}); err != nil {
		t.Fatalf("BulkInsert: %v", err)
	}
	after, err := tx.BatchGetBalances(ctx, q)
	if err != nil || after[key.Hash()].Resources["quantity"] != "50.000" {
		t.Fatalf("tx o'z yozuvini ko'rmadi: %v %v", after, err)
	}
	outside, err := e.BatchGetBalances(ctx, q)
	if err != nil {
		t.Fatalf("BatchGetBalances (tashqarida): %v", err)
	}
	if _, ok := outside[key.Hash()]; ok {
		t.Fatalf("Commit qilinmagan yozuv boshqa ulanishga ko'rindi: %v", outside)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	final, err := e.BatchGetBalances(ctx, q)
	if err != nil || final[key.Hash()].Resources["quantity"] != "50.000" {
		t.Fatalf("Commit'dan keyin: %v %v", final, err)
	}
}

// TestSQLite_BeginTx_SerializesWriters — Postgres'dagi Lock testining SQLite
// tengdoshi: bu yerda qulf Lock() emas, BeginTx (BEGIN IMMEDIATE) o'zi —
// ikkinchi yozuvchi tranzaksiya birinchisi tugaguncha BOSHLANMASLIGI kerak.
func TestSQLite_BeginTx_SerializesWriters(t *testing.T) {
	e, _ := testEngine(t)
	ctx := context.Background()

	tx1, err := e.BeginTx(ctx)
	if err != nil {
		t.Fatalf("BeginTx (tx1): %v", err)
	}
	defer func() { _ = tx1.Rollback(ctx) }()

	done := make(chan error, 1)
	go func() {
		tx2, err := e.BeginTx(ctx)
		if err != nil {
			done <- fmt.Errorf("BeginTx (tx2): %w", err)
			return
		}
		done <- tx2.Rollback(ctx)
	}()

	select {
	case err := <-done:
		t.Fatalf("tx2 tx1 ochiq turganda boshlanmasligi kerak edi, qaytdi: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := tx1.Rollback(ctx); err != nil {
		t.Fatalf("Rollback (tx1): %v", err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("tx1 tugagach tx2 boshlanishi kerak edi: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("tx1 tugagach tx2 3 soniyada boshlanmadi")
	}
}

func TestSQLite_ChartOfAccountsAndLedger(t *testing.T) {
	e, _ := testEngine(t)
	ctx := context.Background()

	grpID, leafID := newUUID(), newUUID()
	for _, r := range []storage.Record{
		{Table: ChartTable("Main"), ID: grpID, Fields: map[string]any{"name": "acc_10", "code": "10", "title": "Materiallar", "is_group": true, "is_active": true, "parent_id": nil}},
		{Table: ChartTable("Main"), ID: leafID, Fields: map[string]any{"name": "acc_10_01", "code": "10.01", "title": "Xom ashyo", "is_group": false, "is_active": true, "parent_id": grpID}},
	} {
		if err := e.Insert(ctx, r); err != nil {
			t.Fatalf("hisob Insert: %v", err)
		}
	}
	err := e.Insert(ctx, storage.Record{Table: ChartTable("Main"), ID: newUUID(), Fields: map[string]any{
		"name": "acc_99", "code": "99", "title": "Yaroqsiz", "is_group": false, "is_active": true, "parent_id": newUUID(),
	}})
	if !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("ota hisob topilmasa ErrNotFound kutilgandi, olingani: %v", err)
	}

	cpID := newUUID()
	seedCatalogRow(t, ctx, e, "Counterparties", cpID, map[string]any{"title": "Ta'minotchi MChJ"})
	entry := ledgerRow(newUUID(), time.Now(), leafID, grpID, "500.00")
	entry.Fields["subconto_dt"] = `{"Counterparties":"` + cpID + `"}`
	bulkInsertCommit(t, ctx, e, LedgerTable("JournalEntry"), []storage.Record{entry})

	recs, err := e.Find(ctx, storage.Query{Table: LedgerTable("JournalEntry")})
	if err != nil || len(recs) != 1 {
		t.Fatalf("Find ledger: %v %+v", err, recs)
	}
	if sd, _ := recs[0].Fields["subconto_dt"].(string); !strings.Contains(sd, cpID) {
		t.Errorf("subconto_dt noto'g'ri: %v", recs[0].Fields["subconto_dt"])
	}
	chartRecs, err := e.Find(ctx, storage.Query{Table: ChartTable("Main"), Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: grpID}}})
	if err != nil || len(chartRecs) != 1 || chartRecs[0].Fields["is_group"] != true {
		t.Errorf("is_group bool true bo'lishi kerak: %+v %v", chartRecs, err)
	}

	bad := ledgerRow(newUUID(), time.Now(), newUUID(), grpID, "1.00")
	if err := e.Insert(ctx, bad); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("debit_account FK buzilishida ErrNotFound kutilgandi, olingani: %v", err)
	}
}

func TestSQLite_BatchGetLedgerBalances(t *testing.T) {
	e, _ := testEngine(t)
	ctx := context.Background()
	cash, expense := newUUID(), newUUID()
	for _, r := range []storage.Record{
		{Table: ChartTable("Main"), ID: cash, Fields: map[string]any{"name": "acc_cash", "code": "50", "title": "Kassa", "is_group": false, "is_active": true, "parent_id": nil}},
		{Table: ChartTable("Main"), ID: expense, Fields: map[string]any{"name": "acc_expense", "code": "44", "title": "Xarajat", "is_group": false, "is_active": true, "parent_id": nil}},
	} {
		if err := e.Insert(ctx, r); err != nil {
			t.Fatalf("hisob Insert: %v", err)
		}
	}
	bulkInsertCommit(t, ctx, e, LedgerTable("JournalEntry"), []storage.Record{
		ledgerRow(newUUID(), time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC), expense, cash, "100.00"),
		ledgerRow(newUUID(), time.Date(2026, 2, 5, 0, 0, 0, 0, time.UTC), expense, cash, "50.00"),
	})

	res, err := e.BatchGetLedgerBalances(ctx, storage.LedgerBalanceQuery{Ledger: "JournalEntry", Resources: []string{"amount"}, Accounts: []string{cash, expense, newUUID()}})
	if err != nil {
		t.Fatalf("BatchGetLedgerBalances: %v", err)
	}
	if len(res) != 2 {
		t.Fatalf("hisoblar soni = %d, kutilgan 2: %v", len(res), res)
	}
	checks := []struct{ got, want, what string }{
		{res[cash].Credit["amount"], "150.00", "cash.Credit"},
		{res[cash].Debit["amount"], "0", "cash.Debit"},
		{res[cash].Net["amount"], "-150.00", "cash.Net"},
		{res[expense].Debit["amount"], "150.00", "expense.Debit"},
		{res[expense].Credit["amount"], "0", "expense.Credit"},
		{res[expense].Net["amount"], "150.00", "expense.Net"},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %q, kutilgan %q", c.what, c.got, c.want)
		}
	}

	asOf := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)
	res2, err := e.BatchGetLedgerBalances(ctx, storage.LedgerBalanceQuery{Ledger: "JournalEntry", Resources: []string{"amount"}, Accounts: []string{cash, expense}, AsOf: &asOf})
	if err != nil || res2[cash].Credit["amount"] != "100.00" {
		t.Errorf("AsOf cash.Credit = %v (err=%v), kutilgan 100.00", res2[cash].Credit, err)
	}

	empty, err := e.BatchGetLedgerBalances(ctx, storage.LedgerBalanceQuery{Ledger: "JournalEntry", Resources: []string{"amount"}})
	if err != nil || len(empty) != 0 {
		t.Errorf("bo'sh Accounts: %v %v", empty, err)
	}
}

func TestSQLite_DocumentSection_NoIDColumn_InsertAndFind(t *testing.T) {
	e, _ := testEngine(t)
	ctx := context.Background()
	whID, prodID := seedWarehouseAndItem(t, ctx, e)
	docID := seedGoodsReceiptHeader(t, ctx, e, whID)
	sectionTable := DocumentSectionTable("GoodsReceipt", "items")

	if err := e.Insert(ctx, storage.Record{Table: sectionTable, Fields: map[string]any{
		"doc_id": docID, "line_no": int64(1), "product": prodID, "quantity": "5.000", "price": "10.00",
	}}); err != nil {
		t.Fatalf("id-siz Insert: %v", err)
	}
	bulkInsertCommit(t, ctx, e, sectionTable, []storage.Record{{Table: sectionTable, Fields: map[string]any{
		"doc_id": docID, "line_no": int64(2), "product": prodID, "quantity": "3.000", "price": "10.00",
	}}})

	recs, err := e.Find(ctx, storage.Query{
		Table:   sectionTable,
		Where:   []storage.Condition{{Column: "doc_id", Op: storage.OpEq, Value: docID}},
		OrderBy: []string{"line_no"},
	})
	if err != nil || len(recs) != 2 {
		t.Fatalf("Find: %v %+v", err, recs)
	}
	for _, r := range recs {
		if r.ID != "" {
			t.Errorf("id-siz jadval qatorining Record.ID bo'sh bo'lishi kerak: %q", r.ID)
		}
		if _, has := r.Fields["created_at"]; has {
			t.Errorf("tabel qismi jadvalida created_at bo'lmasligi kerak: %+v", r.Fields)
		}
	}
	if recs[0].Fields["quantity"] != "5.000" || recs[1].Fields["quantity"] != "3.000" {
		t.Errorf("qatorlar: %+v", recs)
	}
}

func TestSQLite_TxUpdate_DocumentPostedFlag(t *testing.T) {
	e, _ := testEngine(t)
	ctx := context.Background()
	whID, _ := seedWarehouseAndItem(t, ctx, e)
	docID := seedGoodsReceiptHeader(t, ctx, e, whID)
	docTable := DocumentTable("GoodsReceipt")

	tx, err := e.BeginTx(ctx)
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	if err := tx.Update(ctx, docTable, docID, map[string]any{"posted": true}, -1); err != nil {
		t.Fatalf("Tx.Update: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	recs, err := e.Find(ctx, storage.Query{Table: docTable, Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: docID}}})
	if err != nil || len(recs) != 1 {
		t.Fatalf("Find: %v %+v", err, recs)
	}
	// document paketi `posted.(bool)` tekshiradi — int64(1) jim xato bo'lardi.
	if recs[0].Fields["posted"] != true {
		t.Errorf("posted = %#v, kutilgan bool true", recs[0].Fields["posted"])
	}
	if v, ok := recs[0].Fields["version"].(int64); !ok || v != 2 {
		t.Errorf("version = %v, kutilgan 2", recs[0].Fields["version"])
	}
	if s, _ := recs[0].Fields["state"].(string); s != "Draft" {
		t.Errorf("state DEFAULT = %v, kutilgan Draft", recs[0].Fields["state"])
	}

	tx, err = e.BeginTx(ctx)
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := tx.Update(ctx, RegisterTable("Stock"), newUUID(), map[string]any{"quantity": "1"}, -1); !errors.Is(err, storage.ErrAppendOnly) {
		t.Errorf("Tx.Update(registr) uchun ErrAppendOnly kutilgandi, olingani: %v", err)
	}
}

func TestSQLite_DeleteWhere_AppendOnlyRestriction(t *testing.T) {
	e, _ := testEngine(t)
	ctx := context.Background()
	whID, prodID := seedWarehouseAndItem(t, ctx, e)
	docID, otherDocID := newUUID(), newUUID()
	now := time.Now().UTC().Truncate(time.Second)
	bulkInsertCommit(t, ctx, e, RegisterTable("Stock"), []storage.Record{
		stockRow(docID, 1, now, whID, prodID, "10.000", "100.00"),
		stockRow(otherDocID, 1, now, whID, prodID, "5.000", "50.00"),
	})

	deleteInTx := func(where []storage.Condition, commit bool) (int64, error) {
		tx, err := e.BeginTx(ctx)
		if err != nil {
			t.Fatalf("BeginTx: %v", err)
		}
		n, derr := tx.DeleteWhere(ctx, RegisterTable("Stock"), where)
		if commit && derr == nil {
			if err := tx.Commit(ctx); err != nil {
				t.Fatalf("Commit: %v", err)
			}
		} else {
			_ = tx.Rollback(ctx)
		}
		return n, derr
	}

	if _, err := deleteInTx([]storage.Condition{{Column: "quantity", Op: storage.OpEq, Value: "10.000"}}, false); !errors.Is(err, storage.ErrAppendOnly) {
		t.Errorf("recorder_id'siz DeleteWhere uchun ErrAppendOnly kutilgandi, olingani: %v", err)
	}
	if _, err := deleteInTx(nil, false); err == nil {
		t.Error("bo'sh where uchun xato kutilgandi")
	}
	n, err := deleteInTx([]storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: docID}}, true)
	if err != nil || n != 1 {
		t.Fatalf("DeleteWhere (recorder_id): n=%d err=%v", n, err)
	}
	recs, err := e.Find(ctx, storage.Query{Table: RegisterTable("Stock")})
	if err != nil || len(recs) != 1 || recs[0].Fields["recorder_id"] != otherDocID {
		t.Fatalf("faqat otherDocID qatori qolishi kerak edi: %+v %v", recs, err)
	}
}

func TestSQLite_DeleteWhere_NonAppendOnlyTable(t *testing.T) {
	e, _ := testEngine(t)
	ctx := context.Background()
	whID, prodID := seedWarehouseAndItem(t, ctx, e)
	docID := seedGoodsReceiptHeader(t, ctx, e, whID)
	sectionTable := DocumentSectionTable("GoodsReceipt", "items")
	if err := e.Insert(ctx, storage.Record{Table: sectionTable, Fields: map[string]any{
		"doc_id": docID, "line_no": int64(1), "product": prodID, "quantity": "1.000", "price": "1.00",
	}}); err != nil {
		t.Fatalf("seed section row: %v", err)
	}

	tx, err := e.BeginTx(ctx)
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	n, err := tx.DeleteWhere(ctx, sectionTable, []storage.Condition{{Column: "doc_id", Op: storage.OpEq, Value: docID}})
	if err != nil {
		t.Fatalf("DeleteWhere: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if n != 1 {
		t.Errorf("o'chirilgan qatorlar soni = %d, kutilgan 1", n)
	}
	if recs, err := e.Find(ctx, storage.Query{Table: sectionTable}); err != nil || len(recs) != 0 {
		t.Errorf("qator qolmasligi kerak edi: %+v %v", recs, err)
	}
}

func TestSQLite_HasLaterMovement(t *testing.T) {
	e, _ := testEngine(t)
	ctx := context.Background()
	whID, prodID := seedWarehouseAndItem(t, ctx, e)
	earlyDoc, laterDoc := newUUID(), newUUID()
	base := time.Now().UTC().Truncate(time.Second)
	bulkInsertCommit(t, ctx, e, RegisterTable("Stock"), []storage.Record{
		stockRow(earlyDoc, 1, base, whID, prodID, "10.000", "100.00"),
		stockRow(laterDoc, 1, base.Add(time.Hour), whID, prodID, "5.000", "50.00"),
	})
	key := storage.BalanceKey{Dims: map[string]any{"warehouse": whID, "product": prodID}}

	tx, err := e.BeginTx(ctx)
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	res, err := tx.HasLaterMovement(ctx, []storage.LaterMovementCheck{{Register: "Stock", Key: key, AfterPeriod: base, ExcludeRecorderID: earlyDoc}})
	if err != nil || len(res) != 1 || !res[0].Found || res[0].BlockingRecorderID != laterDoc {
		t.Errorf("earlyDoc uchun Found=true, Blocking=laterDoc kutilgandi: %+v %v", res, err)
	}
	res, err = tx.HasLaterMovement(ctx, []storage.LaterMovementCheck{{Register: "Stock", Key: key, AfterPeriod: base.Add(time.Hour), ExcludeRecorderID: laterDoc}})
	if err != nil || len(res) != 1 || res[0].Found {
		t.Errorf("laterDoc uchun Found=false kutilgandi: %+v %v", res, err)
	}
	otherKey := storage.BalanceKey{Dims: map[string]any{"warehouse": newUUID(), "product": prodID}}
	res, err = tx.HasLaterMovement(ctx, []storage.LaterMovementCheck{{Register: "Stock", Key: otherKey, AfterPeriod: base, ExcludeRecorderID: earlyDoc}})
	if err != nil || len(res) != 1 || res[0].Found {
		t.Errorf("tegilmagan kalit uchun Found=false kutilgandi: %+v %v", res, err)
	}
}

func TestSQLite_SeedChartOfAccounts(t *testing.T) {
	e, reg := testEngine(t)
	ctx := context.Background()
	chart, ok := reg.ChartOfAccounts("Main")
	if !ok {
		t.Fatal("ChartOfAccounts.Main topilmadi")
	}
	if err := SeedChartOfAccounts(ctx, e.DB(), chart); err != nil {
		t.Fatalf("birinchi SeedChartOfAccounts: %v", err)
	}
	groupID := chart.AccountID("acc_10").String()
	leafID := chart.AccountID("acc_10_01").String()

	recs, err := e.Find(ctx, storage.Query{Table: ChartTable("Main"), Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: leafID}}})
	if err != nil || len(recs) != 1 {
		t.Fatalf("acc_10_01 topilmadi: %v %+v", err, recs)
	}
	if recs[0].Fields["name"] != "acc_10_01" || recs[0].Fields["code"] != "10.01" {
		t.Errorf("qator noto'g'ri: %+v", recs[0].Fields)
	}
	if pid, _ := recs[0].Fields["parent_id"].(string); pid != groupID {
		t.Errorf("parent_id = %v, kutilgan %s", recs[0].Fields["parent_id"], groupID)
	}
	if recs[0].Fields["is_group"] != false {
		t.Errorf("is_group = %#v, kutilgan bool false", recs[0].Fields["is_group"])
	}

	if err := SeedChartOfAccounts(ctx, e.DB(), chart); err != nil {
		t.Fatalf("qayta SeedChartOfAccounts: %v", err)
	}
	all, err := e.Find(ctx, storage.Query{Table: ChartTable("Main")})
	if err != nil || len(all) != 3 {
		t.Fatalf("qayta seed'dan keyin qatorlar soni = %d (err=%v), kutilgan 3", len(all), err)
	}
	bulkInsertCommit(t, ctx, e, LedgerTable("JournalEntry"), []storage.Record{ledgerRow(newUUID(), time.Now(), leafID, groupID, "10.00")})
}

func TestSQLite_HasLaterLedgerEntry(t *testing.T) {
	e, reg := testEngine(t)
	ctx := context.Background()
	chart, _ := reg.ChartOfAccounts("Main")
	if err := SeedChartOfAccounts(ctx, e.DB(), chart); err != nil {
		t.Fatalf("SeedChartOfAccounts: %v", err)
	}
	groupID := chart.AccountID("acc_10").String()
	leafID := chart.AccountID("acc_10_01").String()
	earlyDoc, laterDoc := newUUID(), newUUID()
	base := time.Now().UTC().Truncate(time.Second)
	bulkInsertCommit(t, ctx, e, LedgerTable("JournalEntry"), []storage.Record{
		ledgerRow(earlyDoc, base, leafID, groupID, "100.00"),
		ledgerRow(laterDoc, base.Add(time.Hour), leafID, groupID, "50.00"),
	})

	tx, err := e.BeginTx(ctx)
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	check := func(account string, after time.Time, exclude string, want bool) {
		t.Helper()
		res, err := tx.HasLaterLedgerEntry(ctx, []storage.LaterLedgerEntryCheck{
			{Ledger: "JournalEntry", Account: account, Subconto: map[string]string{}, AfterPeriod: after, ExcludeRecorderID: exclude},
		})
		if err != nil || len(res) != 1 || res[0].Found != want {
			t.Errorf("HasLaterLedgerEntry(%s): Found kutilgan %v, olingan %+v (err=%v)", account, want, res, err)
		}
		if want && len(res) == 1 && res[0].BlockingRecorderID != laterDoc {
			t.Errorf("BlockingRecorderID = %q, kutilgan laterDoc", res[0].BlockingRecorderID)
		}
	}
	check(leafID, base, earlyDoc, true)
	check(leafID, base.Add(time.Hour), laterDoc, false)
	check(chart.AccountID("acc_60").String(), base, earlyDoc, false)
	check(groupID, base, earlyDoc, true) // faqat credit tomonda ishtirok etgan
}

func TestSQLite_Find_LimitOffset(t *testing.T) {
	e, _ := testEngine(t)
	ctx := context.Background()
	table := CatalogTable("Warehouses")
	ids := make([]string, 5)
	for i := range ids {
		ids[i] = newUUID()
		seedCatalogRow(t, ctx, e, "Warehouses", ids[i], map[string]any{"code": fmt.Sprintf("WH%d", i), "title": fmt.Sprintf("Ombor %d", i)})
	}
	sort.Strings(ids)

	var got []string
	for offset := 0; offset < len(ids); offset += 2 {
		recs, err := e.Find(ctx, storage.Query{Table: table, OrderBy: []string{"id"}, Limit: 2, Offset: offset})
		if err != nil {
			t.Fatalf("Find(offset=%d): %v", offset, err)
		}
		for _, r := range recs {
			got = append(got, r.ID)
		}
	}
	if fmt.Sprint(got) != fmt.Sprint(ids) {
		t.Fatalf("sahifalar birlashmasi noto'g'ri:\n got=%v\nwant=%v", got, ids)
	}
	if recs, err := e.Find(ctx, storage.Query{Table: table, OrderBy: []string{"id"}, Offset: 3}); err != nil || len(recs) != 2 || recs[0].ID != ids[3] {
		t.Fatalf("Limit'siz Offset (LIMIT -1): %+v %v", recs, err)
	}
	for i, q := range []storage.Query{
		{Table: table, Limit: -1},
		{Table: table, Offset: -1, OrderBy: []string{"id"}},
		{Table: table, Offset: 5},
	} {
		if _, err := e.Find(ctx, q); err == nil {
			t.Errorf("case %d: xato kutilgandi", i)
		}
	}
}

// ---------------------------------------------------------------------------
// SQLite'ga xos tur tizimi himoyalari (ddl.go 1-2-bandlar, Engine doc-izohi)
// ---------------------------------------------------------------------------

// TestSQLite_Decimal_CanonicalAndExact — AGENTS.md rule 1 SQLite'da: qiymat
// shkalaga kanonik keltiriladi (Postgres NUMERIC(p,s) kabi), yig'indi
// float emas (0.1 + 0.2 = 0.3 aniq), float64 va sig'imdan oshish rad etiladi.
func TestSQLite_Decimal_CanonicalAndExact(t *testing.T) {
	e, _ := testEngine(t)
	ctx := context.Background()
	whID, prodID := seedWarehouseAndItem(t, ctx, e)
	docID := newUUID()
	now := time.Now()
	bulkInsertCommit(t, ctx, e, RegisterTable("Stock"), []storage.Record{
		stockRow(docID, 1, now, whID, prodID, "0.1", "0.1"),
		stockRow(docID, 2, now, whID, prodID, "0.2", "0.2"),
		stockRow(docID, 3, now, whID, prodID, "1.23456", "0.126"),
	})

	recs, err := e.Find(ctx, storage.Query{Table: RegisterTable("Stock"), OrderBy: []string{"line_no"}})
	if err != nil || len(recs) != 3 {
		t.Fatalf("Find: %v %+v", err, recs)
	}
	for i, want := range [][2]string{{"0.100", "0.10"}, {"0.200", "0.20"}, {"1.235", "0.13"}} {
		if recs[i].Fields["quantity"] != want[0] || recs[i].Fields["amount"] != want[1] {
			t.Errorf("qator %d: quantity=%v amount=%v, kutilgan %v", i+1, recs[i].Fields["quantity"], recs[i].Fields["amount"], want)
		}
	}

	key := storage.BalanceKey{Dims: map[string]any{"warehouse": whID, "product": prodID}}
	bal, err := e.BatchGetBalances(ctx, storage.BalanceQuery{Register: "Stock", Resources: []string{"quantity", "amount"}, Keys: []storage.BalanceKey{key}})
	if err != nil {
		t.Fatalf("BatchGetBalances: %v", err)
	}
	if got := bal[key.Hash()].Resources; got["quantity"] != "1.535" || got["amount"] != "0.43" {
		t.Errorf("aniq yig'indi kutilgan quantity=1.535 amount=0.43, olingan %v", got)
	}

	// Kanonik bo'lmagan literal bilan tenglik sharti ham ishlaydi.
	if recs, err := e.Find(ctx, storage.Query{Table: RegisterTable("Stock"), Where: []storage.Condition{{Column: "quantity", Op: storage.OpEq, Value: "0.1"}}}); err != nil || len(recs) != 1 {
		t.Errorf("quantity = \"0.1\" kanonik \"0.100\"ni topishi kerak edi: %+v %v", recs, err)
	}

	bad := stockRow(docID, 4, now, whID, prodID, "1.000", "1.00")
	bad.Fields["quantity"] = 1.5
	if err := e.Insert(ctx, bad); err == nil {
		t.Error("float64 decimal qiymat rad etilishi kerak edi")
	}
	overflow := stockRow(docID, 5, now, whID, prodID, "1000000000000000", "1.00") // 10^15 — NUMERIC(18,3) sig'imidan oshadi
	if err := e.Insert(ctx, overflow); err == nil {
		t.Error("sig'imdan oshgan decimal rad etilishi kerak edi")
	}
	maxOK := stockRow(docID, 6, now, whID, prodID, "999999999999999.999", "1.00")
	if err := e.Insert(ctx, maxOK); err != nil {
		t.Errorf("sig'im chegarasidagi qiymat qabul qilinishi kerak edi: %v", err)
	}
}

func TestSQLite_Decimal_RangeAndOrderRejected(t *testing.T) {
	e, _ := testEngine(t)
	ctx := context.Background()
	if _, err := e.Find(ctx, storage.Query{Table: RegisterTable("Stock"), Where: []storage.Condition{{Column: "quantity", Op: storage.OpGt, Value: "1"}}}); err == nil {
		t.Error("decimal ustunda > sharti rad etilishi kerak edi")
	}
	if _, err := e.Find(ctx, storage.Query{Table: RegisterTable("Stock"), OrderBy: []string{"quantity"}}); err == nil {
		t.Error("decimal ustun bo'yicha ORDER BY rad etilishi kerak edi")
	}
}

// TestSQLite_SumOverflow_IsErrorNotFloat — int64 yig'indi to'lib ketsa XATO
// (SQLite SUM "integer overflow"), jim float yoki noto'g'ri son emas.
func TestSQLite_SumOverflow_IsErrorNotFloat(t *testing.T) {
	e, _ := testEngine(t)
	ctx := context.Background()
	whID, prodID := seedWarehouseAndItem(t, ctx, e)
	docID := newUUID()
	var rows []storage.Record
	for i := 1; i <= 10; i++ {
		rows = append(rows, stockRow(docID, int64(i), time.Now(), whID, prodID, "999999999999999.999", "0.00"))
	}
	bulkInsertCommit(t, ctx, e, RegisterTable("Stock"), rows)

	key := storage.BalanceKey{Dims: map[string]any{"warehouse": whID, "product": prodID}}
	res, err := e.BatchGetBalances(ctx, storage.BalanceQuery{Register: "Stock", Resources: []string{"quantity"}, Keys: []storage.BalanceKey{key}})
	if err == nil {
		t.Fatalf("int64 to'lib ketishi xato berishi kerak edi, olingan natija: %v", res)
	}
}

// TestSQLite_Timestamp_RoundTripAndOrder — vaqt aniq qaytadi (boshqa soat
// mintaqasi va nanosekund bilan) va "…:00Z"/"…:00.5Z" to'g'ri tartiblanadi
// (time.RFC3339Nano bilan yozilganda teskari bo'lardi).
func TestSQLite_Timestamp_RoundTripAndOrder(t *testing.T) {
	e, _ := testEngine(t)
	ctx := context.Background()
	whID, prodID := seedWarehouseAndItem(t, ctx, e)
	loc := time.FixedZone("UZT", 5*3600)
	t1 := time.Date(2026, 9, 14, 10, 0, 0, 0, loc)
	t2 := t1.Add(500 * time.Millisecond)
	docID := newUUID()
	bulkInsertCommit(t, ctx, e, RegisterTable("Stock"), []storage.Record{
		stockRow(docID, 1, t2, whID, prodID, "2.000", "0.00"),
		stockRow(docID, 2, t1, whID, prodID, "1.000", "0.00"),
	})

	recs, err := e.Find(ctx, storage.Query{Table: RegisterTable("Stock"), OrderBy: []string{"period"}})
	if err != nil || len(recs) != 2 {
		t.Fatalf("Find: %v %+v", err, recs)
	}
	p0, ok0 := recs[0].Fields["period"].(time.Time)
	p1, ok1 := recs[1].Fields["period"].(time.Time)
	if !ok0 || !ok1 || !p0.Equal(t1) || !p1.Equal(t2) {
		t.Fatalf("tartib/qiymat noto'g'ri: %v, %v (kutilgan %v, %v)", recs[0].Fields["period"], recs[1].Fields["period"], t1, t2)
	}

	if recs, err := e.Find(ctx, storage.Query{Table: RegisterTable("Stock"), Where: []storage.Condition{{Column: "period", Op: storage.OpEq, Value: t1}}}); err != nil || len(recs) != 1 {
		t.Errorf("period = t1 bitta qator topishi kerak: %+v %v", recs, err)
	}
	key := storage.BalanceKey{Dims: map[string]any{"warehouse": whID, "product": prodID}}
	bal, err := e.BatchGetBalances(ctx, storage.BalanceQuery{Register: "Stock", Resources: []string{"quantity"}, Keys: []storage.BalanceKey{key}, AsOf: &t1})
	if err != nil || bal[key.Hash()].Resources["quantity"] != "1.000" {
		t.Errorf("AsOf=t1 faqat birinchi harakat (1.000) kutilgandi: %v %v", bal, err)
	}
}

func TestSQLite_UnknownTable(t *testing.T) {
	e, _ := testEngine(t)
	if _, err := e.Find(context.Background(), storage.Query{Table: "catalog_yoq"}); err == nil {
		t.Error("mavjud bo'lmagan jadval uchun xato kutilgandi")
	}
}

func TestParseDeclType(t *testing.T) {
	cases := map[string]column{
		"DECIMAL_TEXT(18,3)": {kind: kindDecimal, precision: 18, scale: 3},
		"decimal_text(10,0)": {kind: kindDecimal, precision: 10, scale: 0},
		"TIMESTAMP_TEXT":     {kind: kindTimestamp},
		"BOOLEAN":            {kind: kindBool},
		"INTEGER":            {kind: kindInteger},
		"TEXT":               {kind: kindText},
	}
	for decl, want := range cases {
		got, err := parseDeclType(decl)
		if err != nil || got != want {
			t.Errorf("parseDeclType(%q) = %+v, %v; kutilgan %+v", decl, got, err, want)
		}
	}
	for _, bad := range []string{"DECIMAL_TEXT", "DECIMAL_TEXT(18)", "DECIMAL_TEXT(a,b)", "DECIMAL_TEXT(2,3)"} {
		if _, err := parseDeclType(bad); err == nil {
			t.Errorf("parseDeclType(%q): xato kutilgandi", bad)
		}
	}
}

// OrderDesc (2026-09-19): kamayish tartibi + Limit/Offset sahifalari.
func TestSQLite_Find_OrderDesc(t *testing.T) {
	e, _ := testEngine(t)
	ctx := context.Background()
	table := CatalogTable("Warehouses")
	ids := make([]string, 5)
	for i := range ids {
		ids[i] = newUUID()
		seedCatalogRow(t, ctx, e, "Warehouses", ids[i], map[string]any{"code": fmt.Sprintf("WH%d", i), "title": fmt.Sprintf("Ombor %d", i)})
	}
	sort.Strings(ids)
	var got []string
	for offset := 0; offset < len(ids); offset += 2 {
		recs, err := e.Find(ctx, storage.Query{Table: table, OrderBy: []string{"id"}, OrderDesc: true, Limit: 2, Offset: offset})
		if err != nil {
			t.Fatalf("Find(offset=%d): %v", offset, err)
		}
		for _, r := range recs {
			got = append(got, r.ID)
		}
	}
	want := []string{ids[4], ids[3], ids[2], ids[1], ids[0]}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("kamayish tartibi noto'g'ri:\n got=%v\nwant=%v", got, want)
	}
}
