package posting

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"
	_ "github.com/lib/pq"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Ushbu fayl — Post()ning AccountingRegister (ledger) integratsiyasi
// (Bosqich B, 2026-09-05) uchun HAQIQIY PostgreSQL'ga qarshi test.
// post_test.go'dagi barcha boshqa testlar fakeStore bilan ishlaydi (tez,
// DB'siz) — bu yerda esa haqiqiy `storage/postgres` + haqiqiy Chart of
// Accounts seed (posting'ning "AccountName -> UUID" tarjimasi to'g'ri
// ishlashini faqat haqiqiy bazaga qarshi to'liq tasdiqlash mumkin, chunki
// bu FK cheklovlariga tayanadi).

func ledgerTestDB(t *testing.T) *sql.DB {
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

func ledgerTestSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	fsys := map[string]string{
		"charts/main.yaml": "kind: chart_of_accounts\n" +
			"name: Main\n" +
			"accounts:\n" +
			"  - name: acc_expense\n" +
			"    code: \"26\"\n" +
			"    title: \"Xarajatlar\"\n" +
			"  - name: acc_cash\n" +
			"    code: \"50\"\n" +
			"    title: \"Kassa\"\n",
		"accounting_registers/journal.yaml": "kind: accounting_register\n" +
			"name: JournalEntry\n" +
			"chart: Main\n" +
			"resources:\n" +
			"  - name: amount\n" +
			"    type: decimal\n" +
			"    precision: 18\n" +
			"    scale: 2\n",
		"documents/expense.yaml": "kind: document\n" +
			"name: Expense\n" +
			"header:\n" +
			"  - name: number\n" +
			"    type: string\n" +
			"    length: 20\n" +
			"  - name: amount\n" +
			"    type: decimal\n" +
			"    precision: 18\n" +
			"    scale: 2\n" +
			"post_ledgers: [JournalEntry]\n" +
			"script_inline: |\n" +
			"  entries.JournalEntry.add({debit: \"acc_expense\", credit: \"acc_cash\", amount: header.amount})\n",
	}
	memFS := make(fstest.MapFS, len(fsys))
	for p, c := range fsys {
		memFS[p] = &fstest.MapFile{Data: []byte(c)}
	}
	reg, err := metadata.LoadFS(memFS, ".")
	if err != nil {
		t.Fatalf("test sxemasi yuklanmadi:\n%v", err)
	}
	return reg
}

func ledgerFreshSchema(t *testing.T, db *sql.DB, reg *metadata.SchemaRegistry) {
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
}

// TestIntegration_PostDocument_WritesLedgerEntries — ROADMAP.md §2.2ning
// o'zagi: Document skripti entries.<Ledger>.add(...) chaqiradi -> Post()
// haqiqiy ledger_<Nom> jadvaliga (AccountName -> AccountID orqali to'g'ri
// UUID FK bilan) yozadi, hujjat posted=true bo'ladi.
func TestIntegration_PostDocument_WritesLedgerEntries(t *testing.T) {
	db := ledgerTestDB(t)
	reg := ledgerTestSchema(t)
	ledgerFreshSchema(t, db, reg)

	chart, ok := reg.ChartOfAccounts("Main")
	if !ok {
		t.Fatal("ChartOfAccounts.Main topilmadi")
	}
	ctx := context.Background()
	if err := postgres.SeedChartOfAccounts(ctx, db, chart); err != nil {
		t.Fatalf("SeedChartOfAccounts: %v", err)
	}

	eng := postgres.NewEngine(db)
	docID := newUUIDForTest(t)
	docTable := postgres.DocumentTable("Expense")
	if err := eng.Insert(ctx, storage.Record{
		Table: docTable, ID: docID,
		Fields: map[string]any{"number": "EXP-1", "amount": "100.00"},
	}); err != nil {
		t.Fatalf("hujjat sarlavhasini yozishda xato: %v", err)
	}

	expenseDoc, ok := reg.Documents["Expense"]
	if !ok {
		t.Fatal("Document.Expense topilmadi")
	}
	period := time.Now().UTC()

	res, err := PostDocument(ctx, reg, eng, Input{
		Document:   expenseDoc,
		DocumentID: docID,
		Period:     period,
		Header:     map[string]interface{}{"number": "EXP-1", "amount": "100.00"},
	})
	if err != nil {
		t.Fatalf("PostDocument xato qaytardi: %v", err)
	}
	if len(res.Entries) != 1 {
		t.Fatalf("1 ta Entry kutilgan edi, %d ta keldi", len(res.Entries))
	}
	if res.Entries[0].Fields["amount"] != "100" {
		t.Errorf("Entries[0].Fields[amount] = %v, kutilgan \"100\"", res.Entries[0].Fields["amount"])
	}

	// Ledger jadvalidagi haqiqiy qatorni tekshirish.
	recs, err := eng.Find(ctx, storage.Query{Table: postgres.LedgerTable("JournalEntry")})
	if err != nil {
		t.Fatalf("Find (ledger): %v", err)
	}
	if len(recs) != 1 {
		t.Fatalf("ledger yozuvlar soni = %d, kutilgani 1", len(recs))
	}
	rec := recs[0]
	wantDebit := chart.AccountID("acc_expense").String()
	wantCredit := chart.AccountID("acc_cash").String()
	if rec.Fields["debit_account"] != wantDebit {
		t.Errorf("debit_account = %v, kutilgan %s (acc_expense)", rec.Fields["debit_account"], wantDebit)
	}
	if rec.Fields["credit_account"] != wantCredit {
		t.Errorf("credit_account = %v, kutilgan %s (acc_cash)", rec.Fields["credit_account"], wantCredit)
	}
	if rec.Fields["recorder_id"] != docID {
		t.Errorf("recorder_id = %v, kutilgan %s", rec.Fields["recorder_id"], docID)
	}
	if rec.Fields["recorder_type"] != "Expense" {
		t.Errorf("recorder_type = %v, kutilgan Expense", rec.Fields["recorder_type"])
	}

	// Hujjatning o'zi ham posted=true bo'lishi kerak (6.5-qadam).
	docRecs, err := eng.Find(ctx, storage.Query{
		Table: docTable,
		Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: docID}},
	})
	if err != nil {
		t.Fatalf("Find (document): %v", err)
	}
	if len(docRecs) != 1 || docRecs[0].Fields["posted"] != true {
		t.Errorf("hujjat posted=true bo'lishi kerak edi, olingani: %+v", docRecs)
	}
}

// TestIntegration_PostDocument_LedgerNotInPostLedgers_Rejected —
// validatePostLedgers ishlashini tasdiqlaydi: skript e'lon qilinmagan
// ledger'ga yozsa, Post() DARHOL rad etadi, hech narsa Commit qilinmaydi.
func TestIntegration_PostDocument_LedgerNotInPostLedgers_Rejected(t *testing.T) {
	db := ledgerTestDB(t)
	reg := ledgerTestSchema(t)
	ledgerFreshSchema(t, db, reg)

	chart, _ := reg.ChartOfAccounts("Main")
	ctx := context.Background()
	if err := postgres.SeedChartOfAccounts(ctx, db, chart); err != nil {
		t.Fatalf("SeedChartOfAccounts: %v", err)
	}
	eng := postgres.NewEngine(db)

	// Expense hujjati nusxasini o'z ichiga oladigan, lekin post_ledgers'i
	// BO'SH bo'lgan hujjat turi (himoyaviy tekshiruvni tekshirish uchun,
	// businesslogic.Run() registr NOMINING umuman mavjudligini tekshiradi,
	// lekin "shu hujjat turi shu ledgerga haqlimi" — buni faqat
	// validatePostLedgers biladi).
	noLedgerDoc := &metadata.DocumentDef{
		Name:         "NoLedger",
		HeaderFields: []metadata.FieldDef{},
		TengoScript:  `entries.JournalEntry.add({debit: "acc_expense", credit: "acc_cash", amount: "1"})`,
	}

	// 2026-09-14: Post() skriptdan OLDIN hujjat qatorini (posted/version)
	// o'qiydi — shuning uchun sxemada yo'q bu ad-hoc hujjat turi uchun ham
	// minimal jadval va qator kerak (aks holda test validatePostLedgers'ga
	// yetib bormasdan "jadval yo'q" xatosida to'xtaydi).
	docID := newUUIDForTest(t)
	noLedgerTable := postgres.DocumentTable(noLedgerDoc.Name)
	if _, err := db.ExecContext(ctx, "CREATE TABLE "+noLedgerTable+" (id UUID PRIMARY KEY, posted BOOLEAN NOT NULL DEFAULT false, version BIGINT NOT NULL DEFAULT 1)"); err != nil {
		t.Fatalf("NoLedger jadvali: %v", err)
	}
	if err := eng.Insert(ctx, storage.Record{Table: noLedgerTable, ID: docID, Fields: map[string]any{}}); err != nil {
		t.Fatalf("NoLedger qatori: %v", err)
	}
	if _, err := PostDocument(ctx, reg, eng, Input{
		Document:   noLedgerDoc,
		DocumentID: docID,
		Period:     time.Now(),
	}); err == nil || !strings.Contains(err.Error(), "post_ledgers") {
		t.Fatalf("post_ledgers'da yo'q ledger uchun xato kutilgan edi, olingani: %v", err)
	}

	recs, err := eng.Find(ctx, storage.Query{Table: postgres.LedgerTable("JournalEntry")})
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	if len(recs) != 0 {
		t.Errorf("rad etilgan Post() hech narsa yozmasligi kerak edi, %d ta qator topildi", len(recs))
	}
}

// newUUIDForTest — testlar uchun yetarlicha tasodifiy ID (UUIDv7, boshqa
// paketlarda — masalan document/posting ishlab chiqarish kodida — ishlatilgan
// bir xil konvensiya).
func newUUIDForTest(t *testing.T) string {
	t.Helper()
	id, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("UUID generatsiyasida xato: %v", err)
	}
	return id.String()
}
