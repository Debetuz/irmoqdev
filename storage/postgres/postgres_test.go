package postgres

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// testDB — haqiqiy PostgreSQL'ga ulanadi (IRMOQ_TEST_DATABASE_URL orqali).
// O'rnatilmagan bo'lsa, integratsion testlar SKIP qilinadi — go test ./...
// DB'siz muhitda ham (masalan CI, yoki foydalanuvchining Windows mashinasida
// Postgres o'rnatilmagan bo'lsa) qizil bo'lib qolmasligi kerak.
//
// Lokal ishga tushirish:
//
//	export IRMOQ_TEST_DATABASE_URL="host=127.0.0.1 port=5433 user=irmoq dbname=irmoq_test sslmode=disable"
//	go test ./storage/postgres/...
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

// freshSchema — test bazasidagi "public" sxemani butunlay tozalab, berilgan
// SchemaRegistry'dan DDL quradi va qo'llaydi. Har test mustaqil, toza holatdan
// boshlanadi.
func freshSchema(t *testing.T, db *sql.DB, reg *metadata.SchemaRegistry) {
	t.Helper()
	ctx := context.Background()
	if _, err := db.ExecContext(ctx, "DROP SCHEMA public CASCADE; CREATE SCHEMA public;"); err != nil {
		t.Fatalf("sxemani tozalab bo'lmadi: %v", err)
	}
	ddl, err := GenerateDDL(reg)
	if err != nil {
		t.Fatalf("GenerateDDL: %v", err)
	}
	if err := ApplyDDL(ctx, db, ddl.Statements()); err != nil {
		t.Fatalf("ApplyDDL: %v\nDDL:\n%s", err, joinStmts(ddl.Statements()))
	}
}

func joinStmts(s []string) string {
	out := ""
	for _, x := range s {
		out += x + "\n"
	}
	return out
}

func mustLoadIntegrationSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadDir("testdata/schema")
	if err != nil {
		t.Fatalf("testdata yuklanmadi:\n%v", err)
	}
	return reg
}

// newUUID — test uchun yetarlicha tasodifiy, benzersiz ID (UUIDv4 shaklida).
// Haqiqiy loyihada bu ishni Metadata Engine UUIDv7 bilan qiladi (§1.3) —
// StorageEngine qatlami buni bilmaydi ham, shuning uchun testda oddiy
// tasodifiy ID yetarli.
func newUUID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// ---------------------------------------------------------------------------
// DDL -> haqiqiy PostgreSQL
// ---------------------------------------------------------------------------

func TestIntegration_ApplyDDL(t *testing.T) {
	db := testDB(t)
	reg := mustLoadIntegrationSchema(t)
	freshSchema(t, db, reg)

	for _, tbl := range []string{
		"catalog_items", "catalog_warehouses", "catalog_counterparties",
		"register_stock", "document_goodsreceipt", "document_goodsreceipt_items",
		"chart_main", "ledger_journalentry",
	} {
		var exists bool
		err := db.QueryRow("SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = $1)", tbl).Scan(&exists)
		if err != nil {
			t.Fatalf("information_schema so'rovi xato: %v", err)
		}
		if !exists {
			t.Errorf("jadval yaratilmagan: %s", tbl)
		}
	}
}

// ---------------------------------------------------------------------------
// Catalog CRUD + optimistic concurrency + ErrDuplicate/ErrNotFound
// ---------------------------------------------------------------------------

func TestIntegration_CatalogCRUD(t *testing.T) {
	db := testDB(t)
	reg := mustLoadIntegrationSchema(t)
	freshSchema(t, db, reg)
	e := NewEngine(db)
	ctx := context.Background()

	whID := newUUID()
	err := e.Insert(ctx, storage.Record{
		Table: CatalogTable("Warehouses"), ID: whID,
		Fields: map[string]any{"code": "WH1", "title": "Markaziy ombor"},
	})
	if err != nil {
		t.Fatalf("Insert: %v", err)
	}

	// ErrDuplicate — bir xil ID bilan qayta Insert.
	err = e.Insert(ctx, storage.Record{
		Table: CatalogTable("Warehouses"), ID: whID,
		Fields: map[string]any{"code": "WH1-DUP", "title": "Dublikat"},
	})
	if !errors.Is(err, storage.ErrDuplicate) {
		t.Errorf("ErrDuplicate kutilgandi, olingani: %v", err)
	}

	// Find — Eq shart bilan.
	recs, err := e.Find(ctx, storage.Query{
		Table: CatalogTable("Warehouses"),
		Where: []storage.Condition{{Column: "code", Op: storage.OpEq, Value: "WH1"}},
	})
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	if len(recs) != 1 || recs[0].ID != whID {
		t.Fatalf("Find natijasi noto'g'ri: %+v", recs)
	}
	if recs[0].Fields["title"] != "Markaziy ombor" {
		t.Errorf("title = %v, kutilgani 'Markaziy ombor'", recs[0].Fields["title"])
	}

	// Update — to'g'ri version bilan muvaffaqiyatli.
	err = e.Update(ctx, CatalogTable("Warehouses"), whID,
		map[string]any{"title": "Yangilangan ombor"}, 1)
	if err != nil {
		t.Fatalf("Update (to'g'ri version): %v", err)
	}

	// Update — ESKI version bilan ErrStaleState (§1.4, Smart Retry).
	err = e.Update(ctx, CatalogTable("Warehouses"), whID,
		map[string]any{"title": "Yana"}, 1)
	if !errors.Is(err, storage.ErrStaleState) {
		t.Errorf("ErrStaleState kutilgandi, olingani: %v", err)
	}

	// Update — mavjud bo'lmagan ID -> ErrNotFound.
	err = e.Update(ctx, CatalogTable("Warehouses"), newUUID(),
		map[string]any{"title": "Yo'q"}, 1)
	if !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("ErrNotFound kutilgandi, olingani: %v", err)
	}

	recs, err = e.Find(ctx, storage.Query{Table: CatalogTable("Warehouses")})
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	if recs[0].Fields["title"] != "Yangilangan ombor" {
		t.Errorf("Update natijasi kutilganidek emas: %v", recs[0].Fields["title"])
	}
	if v, ok := recs[0].Fields["version"].(int64); !ok || v != 2 {
		t.Errorf("version = %v (%T), kutilgani int64(2)", recs[0].Fields["version"], recs[0].Fields["version"])
	}
}

// FK buzilsa (mavjud bo'lmagan Catalog'ga ref) — ErrNotFound.
func TestIntegration_ForeignKeyViolation(t *testing.T) {
	db := testDB(t)
	reg := mustLoadIntegrationSchema(t)
	freshSchema(t, db, reg)
	e := NewEngine(db)
	ctx := context.Background()

	err := e.Insert(ctx, storage.Record{
		Table: CatalogTable("Items"), ID: newUUID(),
		Fields: map[string]any{"code": "X", "title": "X"},
	})
	if err != nil {
		t.Fatalf("Insert Items: %v", err)
	}

	// register_stock.warehouse -> catalog_warehouses(id), lekin bunday
	// ombor yo'q.
	err = e.Insert(ctx, storage.Record{
		Table: RegisterTable("Stock"), ID: newUUID(),
		Fields: map[string]any{
			"recorder_id": newUUID(), "recorder_type": "GoodsReceipt",
			"line_no": int64(1), "period": time.Now(),
			"warehouse":     newUUID(), // mavjud emas
			"product":       newUUID(),
			"movement_kind": "receipt", "quantity": "10.000", "amount": "100.00",
		},
	})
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

// Append-Only: Register jadvaliga Update — ErrAppendOnly (sxema darajasida
// updated_at yo'q, runtime darajasida ham taqiqlangan — ikki qatlamli
// himoya).
func TestIntegration_AppendOnly_RejectsUpdate(t *testing.T) {
	db := testDB(t)
	reg := mustLoadIntegrationSchema(t)
	freshSchema(t, db, reg)
	e := NewEngine(db)
	ctx := context.Background()

	err := e.Update(ctx, RegisterTable("Stock"), newUUID(), map[string]any{"quantity": "1"}, -1)
	if !errors.Is(err, storage.ErrAppendOnly) {
		t.Errorf("ErrAppendOnly kutilgandi, olingani: %v", err)
	}

	err = e.Update(ctx, LedgerTable("JournalEntry"), newUUID(), map[string]any{"amount": "1"}, -1)
	if !errors.Is(err, storage.ErrAppendOnly) {
		t.Errorf("ErrAppendOnly kutilgandi (ledger), olingani: %v", err)
	}
}

// ---------------------------------------------------------------------------
// Register: BulkInsert (COPY) + BatchGetBalances (Prefetch snapshot, §3.2)
// ---------------------------------------------------------------------------

func TestIntegration_RegisterBulkInsertAndBalance(t *testing.T) {
	db := testDB(t)
	reg := mustLoadIntegrationSchema(t)
	freshSchema(t, db, reg)
	e := NewEngine(db)
	ctx := context.Background()

	whID, prodID := newUUID(), newUUID()
	seedCatalogRow(t, ctx, e, "Warehouses", whID, map[string]any{"code": "WH1", "title": "Ombor"})
	seedCatalogRow(t, ctx, e, "Items", prodID, map[string]any{"code": "P1", "title": "Mahsulot"})

	docID := newUUID()
	now := time.Now().UTC().Truncate(time.Second)

	// §1.4 oqimi: BeginTx -> BulkInsert (COPY) -> Commit. Ikkita alohida
	// hujjat harakati (kirim, keyin qisman chiqim) — GROUP BY to'g'ri
	// yig'indi berishini tekshiradi.
	tx, err := e.BeginTx(ctx)
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	movements := []storage.Record{
		{Table: RegisterTable("Stock"), ID: newUUID(), Fields: map[string]any{
			"recorder_id": docID, "recorder_type": "GoodsReceipt", "line_no": int64(1),
			"period": now, "warehouse": whID, "product": prodID,
			"movement_kind": "receipt", "quantity": "100.000", "amount": "1000.00",
		}},
		{Table: RegisterTable("Stock"), ID: newUUID(), Fields: map[string]any{
			"recorder_id": docID, "recorder_type": "GoodsReceipt", "line_no": int64(2),
			"period": now.Add(time.Hour), "warehouse": whID, "product": prodID,
			"movement_kind": "expense", "quantity": "30.000", "amount": "300.00",
		}},
	}
	if err := tx.BulkInsert(ctx, RegisterTable("Stock"), movements); err != nil {
		t.Fatalf("BulkInsert: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	balances, err := e.BatchGetBalances(ctx, storage.BalanceQuery{
		Register:  "Stock",
		Resources: []string{"quantity", "amount"},
		Keys: []storage.BalanceKey{
			{Dims: map[string]any{"warehouse": whID, "product": prodID}},
		},
	})
	if err != nil {
		t.Fatalf("BatchGetBalances: %v", err)
	}
	key := storage.BalanceKey{Dims: map[string]any{"warehouse": whID, "product": prodID}}
	bal, ok := balances[key.Hash()]
	if !ok {
		t.Fatalf("kalit topilmadi: %s (natija: %v)", key.Hash(), balances)
	}
	if bal.Resources["quantity"] != "70.000" {
		t.Errorf("quantity = %s, kutilgani 70.000", bal.Resources["quantity"])
	}
	if bal.Resources["amount"] != "700.00" {
		t.Errorf("amount = %s, kutilgani 700.00", bal.Resources["amount"])
	}

	// Topilmagan kalit — natijada UMUMAN yo'q (nol bilan chalkashmasin).
	otherKey := storage.BalanceKey{Dims: map[string]any{"warehouse": newUUID(), "product": prodID}}
	balances2, err := e.BatchGetBalances(ctx, storage.BalanceQuery{
		Register: "Stock", Resources: []string{"quantity"},
		Keys: []storage.BalanceKey{otherKey},
	})
	if err != nil {
		t.Fatalf("BatchGetBalances: %v", err)
	}
	if _, ok := balances2[otherKey.Hash()]; ok {
		t.Error("harakat bo'lmagan kalit natijada bo'lmasligi kerak edi")
	}

	// AsOf (Point-in-Time): faqat birinchi harakatgacha bo'lgan qoldiq.
	asOf := now.Add(30 * time.Minute)
	pit, err := e.BatchGetBalances(ctx, storage.BalanceQuery{
		Register: "Stock", Resources: []string{"quantity"},
		Keys: []storage.BalanceKey{key},
		AsOf: &asOf,
	})
	if err != nil {
		t.Fatalf("BatchGetBalances (AsOf): %v", err)
	}
	if pit[key.Hash()].Resources["quantity"] != "100.000" {
		t.Errorf("Point-in-Time quantity = %s, kutilgani 100.000", pit[key.Hash()].Resources["quantity"])
	}
}

// ---------------------------------------------------------------------------
// Tx.Lock / Tx.BatchGetBalances — Deterministic Lock Ordering (2026-09-05,
// PostgreSQL advisory lock)
// ---------------------------------------------------------------------------

// TestIntegration_TxBatchGetBalances_SeesOwnUncommittedWrites — Tx.
// BatchGetBalances USHBU tranzaksiya ichidagi, hali Commit qilinmagan
// yozuvlarni ham ko'rishi kerak (PostgreSQL'ning o'z-tranzaksiyasi ichidagi
// standart ko'rinuvchanligi) — bu aynan micro-check qadamining ishlashi
// uchun zarur (Lock()dan keyin, hali Commit qilinmagan holatda, "hozirgi"
// balansni to'g'ri o'qish).
func TestIntegration_TxBatchGetBalances_SeesOwnUncommittedWrites(t *testing.T) {
	db := testDB(t)
	reg := mustLoadIntegrationSchema(t)
	freshSchema(t, db, reg)
	e := NewEngine(db)
	ctx := context.Background()

	whID, prodID := newUUID(), newUUID()
	seedCatalogRow(t, ctx, e, "Warehouses", whID, map[string]any{"code": "WH1", "title": "Ombor"})
	seedCatalogRow(t, ctx, e, "Items", prodID, map[string]any{"code": "P1", "title": "Mahsulot"})
	docID := newUUID()
	now := time.Now().UTC().Truncate(time.Second)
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

	// Commit'dan OLDIN — hali hech narsa yozilmagan, natija bo'sh bo'lishi
	// kerak.
	before, err := tx.BatchGetBalances(ctx, q)
	if err != nil {
		t.Fatalf("BatchGetBalances (tx, commit'dan oldin): %v", err)
	}
	if _, ok := before[key.Hash()]; ok {
		t.Fatalf("hali hech narsa yozilmagan bo'lsa ham kalit topildi: %v", before)
	}

	if err := tx.BulkInsert(ctx, RegisterTable("Stock"), []storage.Record{
		{Table: RegisterTable("Stock"), ID: newUUID(), Fields: map[string]any{
			"recorder_id": docID, "recorder_type": "GoodsReceipt", "line_no": int64(1),
			"period": now, "warehouse": whID, "product": prodID,
			"movement_kind": "receipt", "quantity": "50.000", "amount": "500.00",
		}},
	}); err != nil {
		t.Fatalf("BulkInsert: %v", err)
	}

	// Commit'dan OLDIN, lekin BulkInsert'dan KEYIN — USHBU tranzaksiya o'z
	// yozuvini ko'rishi kerak (Engine.BatchGetBalances — boshqa, alohida
	// ulanish — buni hali ko'rmasligi kerak, chunki hali Commit bo'lmagan).
	after, err := tx.BatchGetBalances(ctx, q)
	if err != nil {
		t.Fatalf("BatchGetBalances (tx, insert'dan keyin): %v", err)
	}
	if after[key.Hash()].Resources["quantity"] != "50.000" {
		t.Fatalf("tx o'z yozuvini ko'rmadi: %v", after)
	}

	outside, err := e.BatchGetBalances(ctx, q)
	if err != nil {
		t.Fatalf("BatchGetBalances (Engine, tashqarida): %v", err)
	}
	if _, ok := outside[key.Hash()]; ok {
		t.Fatalf("Commit qilinmagan yozuv BOSHQA ulanishga ko'rinib qoldi: %v", outside)
	}

	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	final, err := e.BatchGetBalances(ctx, q)
	if err != nil {
		t.Fatalf("BatchGetBalances (Engine, commit'dan keyin): %v", err)
	}
	if final[key.Hash()].Resources["quantity"] != "50.000" {
		t.Fatalf("Commit'dan keyin tashqi ulanish ham ko'rishi kerak edi: %v", final)
	}
}

// TestIntegration_Lock_BlocksConcurrentTransaction — ikkita HAQIQIY parallel
// tranzaksiya BIR XIL kalitni qulflashga urinsa, IKKINCHISI birinchisi
// Commit/Rollback qilguncha BLOKLANISHI kerak (pg_advisory_xact_lock'ning
// asosiy vazifasi — Deterministic Lock Ordering'ning butun ma'nosi shu).
func TestIntegration_Lock_BlocksConcurrentTransaction(t *testing.T) {
	db := testDB(t)
	reg := mustLoadIntegrationSchema(t)
	freshSchema(t, db, reg)
	e := NewEngine(db)
	ctx := context.Background()

	key := storage.BalanceKey{Dims: map[string]any{"warehouse": newUUID(), "product": newUUID()}}
	lockKeys := []storage.LockKey{{Register: "Stock", Key: key}}

	tx1, err := e.BeginTx(ctx)
	if err != nil {
		t.Fatalf("BeginTx (tx1): %v", err)
	}
	defer func() { _ = tx1.Rollback(ctx) }()
	if err := tx1.Lock(ctx, lockKeys); err != nil {
		t.Fatalf("Lock (tx1): %v", err)
	}

	// tx2 xuddi shu kalitni ALOHIDA ulanishda (haqiqiy parallel tranzaksiya)
	// qulflashga urinadi — tx1 hali ochiq bo'lgani uchun BLOKLANISHI kerak.
	tx2Done := make(chan error, 1)
	go func() {
		tx2, err := e.BeginTx(ctx)
		if err != nil {
			tx2Done <- fmt.Errorf("BeginTx (tx2): %w", err)
			return
		}
		defer func() { _ = tx2.Rollback(ctx) }()
		tx2Done <- tx2.Lock(ctx, lockKeys)
	}()

	select {
	case err := <-tx2Done:
		t.Fatalf("tx2.Lock() tx1 ochiq turganda DARHOL qaytmasligi kerak edi (bloklanishi kerak edi), qaytdi: %v", err)
	case <-time.After(300 * time.Millisecond):
		// Kutilgan holat: tx2 hali bloklangan.
	}

	if err := tx1.Rollback(ctx); err != nil {
		t.Fatalf("Rollback (tx1): %v", err)
	}

	select {
	case err := <-tx2Done:
		if err != nil {
			t.Fatalf("tx1 Rollback qilingandan keyin tx2.Lock() muvaffaqiyatli bo'lishi kerak edi, xato: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("tx1 Rollback qilingandan keyin tx2.Lock() 2 soniya ichida qaytmadi (qulf bo'shamadi)")
	}
}

func seedCatalogRow(t *testing.T, ctx context.Context, e *Engine, catalog, id string, fields map[string]any) {
	t.Helper()
	if err := e.Insert(ctx, storage.Record{Table: CatalogTable(catalog), ID: id, Fields: fields}); err != nil {
		t.Fatalf("seed %s: %v", catalog, err)
	}
}

// ---------------------------------------------------------------------------
// Buxgalteriya yadrosi: ChartOfAccounts (ierarxiya) + AccountingRegister (JSONB subconto)
// ---------------------------------------------------------------------------

func TestIntegration_ChartOfAccountsAndLedger(t *testing.T) {
	db := testDB(t)
	reg := mustLoadIntegrationSchema(t)
	freshSchema(t, db, reg)
	e := NewEngine(db)
	ctx := context.Background()

	grpID := newUUID()
	if err := e.Insert(ctx, storage.Record{
		Table: ChartTable("Main"), ID: grpID,
		Fields: map[string]any{
			"name": "acc_10", "code": "10", "title": "Materiallar",
			"is_group": true, "is_active": true, "parent_id": nil,
		},
	}); err != nil {
		t.Fatalf("guruh hisob Insert: %v", err)
	}

	leafID := newUUID()
	if err := e.Insert(ctx, storage.Record{
		Table: ChartTable("Main"), ID: leafID,
		Fields: map[string]any{
			"name": "acc_10_01", "code": "10.01", "title": "Xom ashyo",
			"is_group": false, "is_active": true, "parent_id": grpID,
		},
	}); err != nil {
		t.Fatalf("leaf hisob Insert: %v", err)
	}

	// parent_id o'zi mavjud bo'lmasa — FK xatosi (ErrNotFound).
	err := e.Insert(ctx, storage.Record{
		Table: ChartTable("Main"), ID: newUUID(),
		Fields: map[string]any{
			"name": "acc_99", "code": "99", "title": "Yaroqsiz",
			"is_group": false, "is_active": true, "parent_id": newUUID(),
		},
	})
	if !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("ota hisob topilmasa ErrNotFound kutilgandi, olingani: %v", err)
	}

	cpID := newUUID()
	seedCatalogRow(t, ctx, e, "Counterparties", cpID, map[string]any{"title": "Ta'minotchi MChJ"})

	// Provodka: debit=acc_10_01 (Materiallar), credit=acc_10 (shartli, faqat
	// test uchun — real hayotda group hisobga proводка yozilmaydi, buni
	// Business Logic qatlami tekshiradi, StorageEngine FAQAT FK'ni biladi).
	tx, err := e.BeginTx(ctx)
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	entry := storage.Record{
		Table: LedgerTable("JournalEntry"), ID: newUUID(),
		Fields: map[string]any{
			"recorder_id": newUUID(), "recorder_type": "GoodsReceipt", "line_no": int64(1),
			"period":         time.Now(),
			"debit_account":  leafID,
			"credit_account": grpID,
			"subconto_dt":    `{"Counterparties":"` + cpID + `"}`,
			"subconto_ct":    `{}`,
			"amount":         "500.00",
		},
	}
	if err := tx.BulkInsert(ctx, LedgerTable("JournalEntry"), []storage.Record{entry}); err != nil {
		t.Fatalf("BulkInsert ledger: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	recs, err := e.Find(ctx, storage.Query{Table: LedgerTable("JournalEntry")})
	if err != nil {
		t.Fatalf("Find ledger: %v", err)
	}
	if len(recs) != 1 {
		t.Fatalf("ledger yozuvlar soni = %d, kutilgani 1", len(recs))
	}
	sd, _ := recs[0].Fields["subconto_dt"].(string)
	if sd == "" {
		t.Error("subconto_dt bo'sh qaytdi")
	}

	// debit_account mavjud bo'lmasa — FK xatosi.
	bad := entry
	bad.ID = newUUID()
	bad.Fields = map[string]any{
		"recorder_id": newUUID(), "recorder_type": "GoodsReceipt", "line_no": int64(1),
		"period": time.Now(), "debit_account": newUUID(), "credit_account": grpID,
		"subconto_dt": `{}`, "subconto_ct": `{}`, "amount": "1.00",
	}
	err = e.Insert(ctx, bad)
	if !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("debit_account FK buzilishida ErrNotFound kutilgandi, olingani: %v", err)
	}
}

// TestIntegration_BatchGetLedgerBalances — BatchGetBalances'ning ledger
// tengdoshi (2026-09-09 kengaytmasi): bir necha hisob, bir necha provodka,
// AsOf filtri va so'ralgan-lekin-ishtirok-etmagan hisobning natijada UMUMAN
// yo'qligini (nolga teng emas) tekshiradi.
func TestIntegration_BatchGetLedgerBalances(t *testing.T) {
	db := testDB(t)
	reg := mustLoadIntegrationSchema(t)
	freshSchema(t, db, reg)
	e := NewEngine(db)
	ctx := context.Background()

	cash := newUUID()
	expense := newUUID()
	if err := e.Insert(ctx, storage.Record{
		Table: ChartTable("Main"), ID: cash,
		Fields: map[string]any{
			"name": "acc_cash", "code": "50", "title": "Kassa",
			"is_group": false, "is_active": true, "parent_id": nil,
		},
	}); err != nil {
		t.Fatalf("cash hisob Insert: %v", err)
	}
	if err := e.Insert(ctx, storage.Record{
		Table: ChartTable("Main"), ID: expense,
		Fields: map[string]any{
			"name": "acc_expense", "code": "44", "title": "Xarajat",
			"is_group": false, "is_active": true, "parent_id": nil,
		},
	}); err != nil {
		t.Fatalf("expense hisob Insert: %v", err)
	}

	tx, err := e.BeginTx(ctx)
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	entries := []storage.Record{
		{
			Table: LedgerTable("JournalEntry"), ID: newUUID(),
			Fields: map[string]any{
				"recorder_id": newUUID(), "recorder_type": "Expense", "line_no": int64(1),
				"period":         time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC),
				"debit_account":  expense,
				"credit_account": cash,
				"subconto_dt":    `{}`, "subconto_ct": `{}`, "amount": "100.00",
			},
		},
		{
			Table: LedgerTable("JournalEntry"), ID: newUUID(),
			Fields: map[string]any{
				"recorder_id": newUUID(), "recorder_type": "Expense", "line_no": int64(1),
				"period":         time.Date(2026, 2, 5, 0, 0, 0, 0, time.UTC),
				"debit_account":  expense,
				"credit_account": cash,
				"subconto_dt":    `{}`, "subconto_ct": `{}`, "amount": "50.00",
			},
		},
	}
	if err := tx.BulkInsert(ctx, LedgerTable("JournalEntry"), entries); err != nil {
		t.Fatalf("BulkInsert ledger: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	res, err := e.BatchGetLedgerBalances(ctx, storage.LedgerBalanceQuery{
		Ledger:    "JournalEntry",
		Resources: []string{"amount"},
		Accounts:  []string{cash, expense, newUUID()},
	})
	if err != nil {
		t.Fatalf("BatchGetLedgerBalances: %v", err)
	}
	if len(res) != 2 {
		t.Fatalf("hisoblar soni = %d, kutilgani 2 (uchinchi so'ralgan hisob ledger'da umuman ishtirok etmagan)", len(res))
	}
	if got := res[cash].Credit["amount"]; got != "150.00" {
		t.Errorf("cash.Credit = %q, kutilgani 150.00", got)
	}
	if got := res[cash].Debit["amount"]; got != "0" {
		t.Errorf("cash.Debit = %q, kutilgani 0 (kassa hech qachon debit tomonda emas)", got)
	}
	if got := res[cash].Net["amount"]; got != "-150.00" {
		t.Errorf("cash.Net = %q, kutilgani -150.00", got)
	}
	if got := res[expense].Debit["amount"]; got != "150.00" {
		t.Errorf("expense.Debit = %q, kutilgani 150.00", got)
	}
	if got := res[expense].Net["amount"]; got != "150.00" {
		t.Errorf("expense.Net = %q, kutilgani 150.00", got)
	}

	// AsOf — faqat birinchi provodkagacha (2026-01-10); 2026-02-05'dagi
	// ikkinchi provodka undan KEYINGI davr, shuning uchun chetlab o'tilishi
	// kerak (Point-in-Time, BalanceQuery.AsOf bilan bir xil semantika).
	asOf := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)
	res2, err := e.BatchGetLedgerBalances(ctx, storage.LedgerBalanceQuery{
		Ledger:    "JournalEntry",
		Resources: []string{"amount"},
		Accounts:  []string{cash, expense},
		AsOf:      &asOf,
	})
	if err != nil {
		t.Fatalf("BatchGetLedgerBalances (AsOf): %v", err)
	}
	if got := res2[cash].Credit["amount"]; got != "100.00" {
		t.Errorf("AsOf cash.Credit = %q, kutilgani 100.00", got)
	}

	// Bo'sh Accounts — so'rovsiz bo'sh natija (BatchGetBalances'ning bo'sh
	// Keys xulq-atvori bilan bir xil).
	empty, err := e.BatchGetLedgerBalances(ctx, storage.LedgerBalanceQuery{Ledger: "JournalEntry", Resources: []string{"amount"}})
	if err != nil {
		t.Fatalf("BatchGetLedgerBalances (bo'sh Accounts): %v", err)
	}
	if len(empty) != 0 {
		t.Errorf("bo'sh Accounts uchun bo'sh xarita kutilgandi, olingani: %v", empty)
	}
}

// ---------------------------------------------------------------------------
// Document Lifecycle (2026-09-05 qarori): id-siz tabel qism jadvallari,
// Tx.Update, DeleteWhere (Append-Only cheklovi bilan), Tx.HasLaterMovement
// ---------------------------------------------------------------------------

// seedGoodsReceiptHeader — GoodsReceipt hujjatining sarlavha qatorini yozadi
// (barcha NOT NULL header maydonlari bilan) va ID'sini qaytaradi.
func seedGoodsReceiptHeader(t *testing.T, ctx context.Context, e *Engine, whID string) string {
	t.Helper()
	id := newUUID()
	if err := e.Insert(ctx, storage.Record{
		Table: DocumentTable("GoodsReceipt"), ID: id,
		Fields: map[string]any{
			"number": "KIR-1", "doc_date": time.Now(), "warehouse": whID, "quality": "New",
		},
	}); err != nil {
		t.Fatalf("GoodsReceipt sarlavhasi Insert: %v", err)
	}
	return id
}

// Hujjat tabel qismi jadvali (document_goodsreceipt_items) kompozit
// PRIMARY KEY (doc_id, line_no) bilan aniqlanadi — sinтетик "id" ustuni
// UMUMAN yo'q (qarang: ddl.go, documentDDL). storage.Record.ID == "" shu
// holatni bildiradi (2026-09-05 qarori, storage/types.go Record doc-izohi).
func TestIntegration_DocumentSection_NoIDColumn_InsertAndFind(t *testing.T) {
	db := testDB(t)
	reg := mustLoadIntegrationSchema(t)
	freshSchema(t, db, reg)
	e := NewEngine(db)
	ctx := context.Background()

	whID := newUUID()
	seedCatalogRow(t, ctx, e, "Warehouses", whID, map[string]any{"code": "WH1", "title": "Ombor"})
	prodID := newUUID()
	seedCatalogRow(t, ctx, e, "Items", prodID, map[string]any{"code": "P1", "title": "Mahsulot"})
	docID := seedGoodsReceiptHeader(t, ctx, e, whID)

	sectionTable := DocumentSectionTable("GoodsReceipt", "items")

	// Bitta yozuv — Engine.Insert (tranzaksiyasiz) orqali, ID BO'SH.
	if err := e.Insert(ctx, storage.Record{
		Table: sectionTable, ID: "",
		Fields: map[string]any{
			"doc_id": docID, "line_no": int64(1),
			"product": prodID, "quantity": "5.000", "price": "10.00",
		},
	}); err != nil {
		t.Fatalf("id-siz Insert: %v", err)
	}

	// Ikkinchi qator — tx.BulkInsert orqali (COPY yo'li ham id-siz jadvalni
	// to'g'ri qo'llab-quvvatlashi kerak).
	tx, err := e.BeginTx(ctx)
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	row2 := storage.Record{
		Table: sectionTable, ID: "",
		Fields: map[string]any{
			"doc_id": docID, "line_no": int64(2),
			"product": prodID, "quantity": "3.000", "price": "10.00",
		},
	}
	if err := tx.BulkInsert(ctx, sectionTable, []storage.Record{row2}); err != nil {
		t.Fatalf("id-siz BulkInsert: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	recs, err := e.Find(ctx, storage.Query{
		Table:   sectionTable,
		Where:   []storage.Condition{{Column: "doc_id", Op: storage.OpEq, Value: docID}},
		OrderBy: []string{"line_no"},
	})
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	if len(recs) != 2 {
		t.Fatalf("qatorlar soni = %d, kutilgani 2", len(recs))
	}
	for _, r := range recs {
		if r.ID != "" {
			t.Errorf("id-siz jadval qatorining Record.ID bo'sh bo'lishi kerak edi, olingani: %q", r.ID)
		}
	}
	if recs[0].Fields["quantity"] != "5.000" || recs[1].Fields["quantity"] != "3.000" {
		t.Errorf("qatorlar tartibi/qiymatlari noto'g'ri: %+v", recs)
	}
}

// Tx.Update — Engine.Update bilan bir xil semantika, lekin tranzaksiya
// ichida (2026-09-05 qarori — PostDocument'ning "posted=true" integratsiyasi
// aynan shunga tayanadi, qarang: posting/post.go).
func TestIntegration_TxUpdate_DocumentPostedFlag(t *testing.T) {
	db := testDB(t)
	reg := mustLoadIntegrationSchema(t)
	freshSchema(t, db, reg)
	e := NewEngine(db)
	ctx := context.Background()

	whID := newUUID()
	seedCatalogRow(t, ctx, e, "Warehouses", whID, map[string]any{"code": "WH1", "title": "Ombor"})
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

	recs, err := e.Find(ctx, storage.Query{
		Table: docTable,
		Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: docID}},
	})
	if err != nil || len(recs) != 1 {
		t.Fatalf("Find: %v, %+v", err, recs)
	}
	if recs[0].Fields["posted"] != true {
		t.Errorf("posted = %v, kutilgani true", recs[0].Fields["posted"])
	}
	if v, ok := recs[0].Fields["version"].(int64); !ok || v != 2 {
		t.Errorf("version = %v, kutilgani 2 (Insert'da 1, Update'da +1)", recs[0].Fields["version"])
	}

	// Append-Only jadvalga Tx.Update — ErrAppendOnly (Engine.Update bilan bir
	// xil cheklov, tranzaksiya ichida ham amal qiladi).
	err = tx2Update(t, ctx, e, RegisterTable("Stock"))
	if !errors.Is(err, storage.ErrAppendOnly) {
		t.Errorf("Tx.Update(registr) uchun ErrAppendOnly kutilgandi, olingani: %v", err)
	}
}

func tx2Update(t *testing.T, ctx context.Context, e *Engine, table string) error {
	t.Helper()
	tx, err := e.BeginTx(ctx)
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	defer tx.Rollback(ctx)
	return tx.Update(ctx, table, newUUID(), map[string]any{"quantity": "1"}, -1)
}

// DeleteWhere — Append-Only jadvalda FAQAT recorder_id (yoki recorder_type)
// tengligiga toraytirilgan bo'lishi SHART (2026-09-05 qarori, Unpost); boshqa
// jadvallarda (masalan hujjat tabel qismi) erkin ishlaydi.
func TestIntegration_DeleteWhere_AppendOnlyRestriction(t *testing.T) {
	db := testDB(t)
	reg := mustLoadIntegrationSchema(t)
	freshSchema(t, db, reg)
	e := NewEngine(db)
	ctx := context.Background()

	whID, prodID := newUUID(), newUUID()
	seedCatalogRow(t, ctx, e, "Warehouses", whID, map[string]any{"code": "WH1", "title": "Ombor"})
	seedCatalogRow(t, ctx, e, "Items", prodID, map[string]any{"code": "P1", "title": "Mahsulot"})

	docID, otherDocID := newUUID(), newUUID()
	now := time.Now().UTC().Truncate(time.Second)

	tx, err := e.BeginTx(ctx)
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	movements := []storage.Record{
		{Table: RegisterTable("Stock"), ID: newUUID(), Fields: map[string]any{
			"recorder_id": docID, "recorder_type": "GoodsReceipt", "line_no": int64(1),
			"period": now, "warehouse": whID, "product": prodID,
			"movement_kind": "receipt", "quantity": "10.000", "amount": "100.00",
		}},
		{Table: RegisterTable("Stock"), ID: newUUID(), Fields: map[string]any{
			"recorder_id": otherDocID, "recorder_type": "GoodsReceipt", "line_no": int64(1),
			"period": now, "warehouse": whID, "product": prodID,
			"movement_kind": "receipt", "quantity": "5.000", "amount": "50.00",
		}},
	}
	if err := tx.BulkInsert(ctx, RegisterTable("Stock"), movements); err != nil {
		t.Fatalf("BulkInsert: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	// recorder_id'dan BOSHQA ustun bilan cheklash — ErrAppendOnly (masalan
	// "quantity" bo'yicha DELETE — bu keng qamrovli, taqiqlangan DELETE turi).
	tx, err = e.BeginTx(ctx)
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	_, err = tx.DeleteWhere(ctx, RegisterTable("Stock"),
		[]storage.Condition{{Column: "quantity", Op: storage.OpEq, Value: "10.000"}})
	_ = tx.Rollback(ctx)
	if !errors.Is(err, storage.ErrAppendOnly) {
		t.Errorf("recorder_id'siz DeleteWhere uchun ErrAppendOnly kutilgandi, olingani: %v", err)
	}

	// Bo'sh where — HAR QANDAY jadval uchun taqiqlangan (butun jadvalni
	// o'chirib yuborish xavfi).
	tx, err = e.BeginTx(ctx)
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	_, err = tx.DeleteWhere(ctx, RegisterTable("Stock"), nil)
	_ = tx.Rollback(ctx)
	if err == nil {
		t.Error("bo'sh where uchun xato kutilgandi, olingani nil")
	}

	// recorder_id bo'yicha — ruxsat etiladi, FAQAT shu recorder'ning
	// qatorlarini o'chiradi.
	tx, err = e.BeginTx(ctx)
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	n, err := tx.DeleteWhere(ctx, RegisterTable("Stock"),
		[]storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: docID}})
	if err != nil {
		t.Fatalf("DeleteWhere (recorder_id): %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if n != 1 {
		t.Errorf("o'chirilgan qatorlar soni = %d, kutilgani 1", n)
	}

	recs, err := e.Find(ctx, storage.Query{Table: RegisterTable("Stock")})
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	if len(recs) != 1 || recs[0].Fields["recorder_id"] != otherDocID {
		t.Fatalf("faqat otherDocID qatori qolishi kerak edi, olingani: %+v", recs)
	}
}

// DeleteWhere — Append-Only bo'lmagan jadvalda (hujjat tabel qismi) erkin
// ishlaydi, id-siz qatorlar uchun ham (doc_id+line_no bo'yicha).
func TestIntegration_DeleteWhere_NonAppendOnlyTable(t *testing.T) {
	db := testDB(t)
	reg := mustLoadIntegrationSchema(t)
	freshSchema(t, db, reg)
	e := NewEngine(db)
	ctx := context.Background()

	whID := newUUID()
	seedCatalogRow(t, ctx, e, "Warehouses", whID, map[string]any{"code": "WH1", "title": "Ombor"})
	prodID := newUUID()
	seedCatalogRow(t, ctx, e, "Items", prodID, map[string]any{"code": "P1", "title": "Mahsulot"})
	docID := seedGoodsReceiptHeader(t, ctx, e, whID)
	sectionTable := DocumentSectionTable("GoodsReceipt", "items")

	if err := e.Insert(ctx, storage.Record{
		Table: sectionTable, ID: "",
		Fields: map[string]any{"doc_id": docID, "line_no": int64(1), "product": prodID, "quantity": "1.000", "price": "1.00"},
	}); err != nil {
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
		t.Errorf("o'chirilgan qatorlar soni = %d, kutilgani 1", n)
	}

	recs, err := e.Find(ctx, storage.Query{Table: sectionTable})
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	if len(recs) != 0 {
		t.Errorf("qator qolmasligi kerak edi: %+v", recs)
	}
}

// Tx.HasLaterMovement — Unpost xavfsizlik sharti (2026-09-05 qarori).
func TestIntegration_HasLaterMovement(t *testing.T) {
	db := testDB(t)
	reg := mustLoadIntegrationSchema(t)
	freshSchema(t, db, reg)
	e := NewEngine(db)
	ctx := context.Background()

	whID, prodID := newUUID(), newUUID()
	seedCatalogRow(t, ctx, e, "Warehouses", whID, map[string]any{"code": "WH1", "title": "Ombor"})
	seedCatalogRow(t, ctx, e, "Items", prodID, map[string]any{"code": "P1", "title": "Mahsulot"})

	earlyDoc, laterDoc := newUUID(), newUUID()
	base := time.Now().UTC().Truncate(time.Second)

	tx, err := e.BeginTx(ctx)
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	movements := []storage.Record{
		{Table: RegisterTable("Stock"), ID: newUUID(), Fields: map[string]any{
			"recorder_id": earlyDoc, "recorder_type": "GoodsReceipt", "line_no": int64(1),
			"period": base, "warehouse": whID, "product": prodID,
			"movement_kind": "receipt", "quantity": "10.000", "amount": "100.00",
		}},
		{Table: RegisterTable("Stock"), ID: newUUID(), Fields: map[string]any{
			"recorder_id": laterDoc, "recorder_type": "GoodsReceipt", "line_no": int64(1),
			"period": base.Add(time.Hour), "warehouse": whID, "product": prodID,
			"movement_kind": "receipt", "quantity": "5.000", "amount": "50.00",
		}},
	}
	if err := tx.BulkInsert(ctx, RegisterTable("Stock"), movements); err != nil {
		t.Fatalf("BulkInsert: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	key := storage.BalanceKey{Dims: map[string]any{"warehouse": whID, "product": prodID}}

	tx, err = e.BeginTx(ctx)
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	defer tx.Rollback(ctx)

	// earlyDoc'ni Unpost qilishga urinilsa — laterDoc undan KEYIN yozgan,
	// demak True (rad etilishi kerak).
	res, err := tx.HasLaterMovement(ctx, []storage.LaterMovementCheck{
		{Register: "Stock", Key: key, AfterPeriod: base, ExcludeRecorderID: earlyDoc},
	})
	if err != nil {
		t.Fatalf("HasLaterMovement: %v", err)
	}
	if len(res) != 1 || !res[0].Found {
		t.Errorf("earlyDoc uchun True kutilgandi (laterDoc undan keyin yozgan), olingani: %+v", res)
	}
	if res[0].BlockingRecorderID != laterDoc {
		t.Errorf("BlockingRecorderID = %q, kutilgani %q (laterDoc)", res[0].BlockingRecorderID, laterDoc)
	}

	// laterDoc'ni Unpost qilishga urinilsa — undan keyin hech kim yozmagan,
	// demak False (ruxsat etiladi).
	res, err = tx.HasLaterMovement(ctx, []storage.LaterMovementCheck{
		{Register: "Stock", Key: key, AfterPeriod: base.Add(time.Hour), ExcludeRecorderID: laterDoc},
	})
	if err != nil {
		t.Fatalf("HasLaterMovement: %v", err)
	}
	if len(res) != 1 || res[0].Found {
		t.Errorf("laterDoc uchun False kutilgandi (undan keyin hech kim yozmagan), olingani: %+v", res)
	}

	// Boshqa (hech kim tegmagan) kalit uchun — har doim False.
	otherKey := storage.BalanceKey{Dims: map[string]any{"warehouse": newUUID(), "product": prodID}}
	res, err = tx.HasLaterMovement(ctx, []storage.LaterMovementCheck{
		{Register: "Stock", Key: otherKey, AfterPeriod: base, ExcludeRecorderID: earlyDoc},
	})
	if err != nil {
		t.Fatalf("HasLaterMovement: %v", err)
	}
	if len(res) != 1 || res[0].Found {
		t.Errorf("tegilmagan kalit uchun False kutilgandi, olingani: %+v", res)
	}
}

// ---------------------------------------------------------------------------
// SeedChartOfAccounts (2026-09-05, Bosqich B — AccountingRegister)
// ---------------------------------------------------------------------------

func TestIntegration_SeedChartOfAccounts(t *testing.T) {
	db := testDB(t)
	reg := mustLoadIntegrationSchema(t)
	freshSchema(t, db, reg)
	e := NewEngine(db)
	ctx := context.Background()

	chart, ok := reg.ChartOfAccounts("Main")
	if !ok {
		t.Fatal("ChartOfAccounts.Main testdata/schema'da topilmadi")
	}

	if err := SeedChartOfAccounts(ctx, db, chart); err != nil {
		t.Fatalf("birinchi SeedChartOfAccounts: %v", err)
	}

	// acc_10 (guruh) va acc_10_01 (leaf, acc_10'ning bolasi) — ikkalasi
	// ham yozilgan, va acc_10_01.parent_id aynan chart.AccountID("acc_10")
	// bo'lishi kerak (ota-bola tartibi to'g'ri saqlangan, FK buzilmagan).
	groupID := chart.AccountID("acc_10").String()
	leafID := chart.AccountID("acc_10_01").String()

	recs, err := e.Find(ctx, storage.Query{
		Table: ChartTable("Main"),
		Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: leafID}},
	})
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	if len(recs) != 1 {
		t.Fatalf("acc_10_01 topilmadi (id=%s)", leafID)
	}
	if recs[0].Fields["name"] != "acc_10_01" {
		t.Errorf("name = %v, kutilgan acc_10_01", recs[0].Fields["name"])
	}
	if recs[0].Fields["code"] != "10.01" {
		t.Errorf("code = %v, kutilgan 10.01", recs[0].Fields["code"])
	}
	if pid, _ := recs[0].Fields["parent_id"].(string); pid != groupID {
		t.Errorf("parent_id = %v, kutilgan %s (acc_10)", recs[0].Fields["parent_id"], groupID)
	}
	if recs[0].Fields["is_group"] != false {
		t.Errorf("acc_10_01.is_group = %v, kutilgan false", recs[0].Fields["is_group"])
	}

	// Idempotentlik: qayta chaqirilganda xato bermaydi va qatorlar soni
	// o'zgarmaydi (INSERT emas, UPDATE bo'lishi kerak).
	if err := SeedChartOfAccounts(ctx, db, chart); err != nil {
		t.Fatalf("ikkinchi (qayta) SeedChartOfAccounts xato berdi: %v", err)
	}
	all, err := e.Find(ctx, storage.Query{Table: ChartTable("Main")})
	if err != nil {
		t.Fatalf("Find (barchasi): %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("qayta seed'dan keyin qatorlar soni = %d, kutilgani 3 (ikkilanmasligi kerak)", len(all))
	}

	// Ledger yozuvi — Entry.DebitAccount/CreditAccount (Name) endi
	// hech qanday qo'shimcha bazaga so'rovsiz, to'g'ridan-to'g'ri
	// chart.AccountID(...) orqali FK'ga yoziladi (businesslogic.Entry'dan
	// posting bosqichida qanday ishlatilishini ko'rsatadi).
	tx, err := e.BeginTx(ctx)
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	entry := storage.Record{
		Table: LedgerTable("JournalEntry"), ID: newUUID(),
		Fields: map[string]any{
			"recorder_id": newUUID(), "recorder_type": "GoodsReceipt", "line_no": int64(1),
			"period":         time.Now(),
			"debit_account":  leafID,
			"credit_account": groupID,
			"subconto_dt":    `{}`,
			"subconto_ct":    `{}`,
			"amount":         "10.00",
		},
	}
	if err := tx.BulkInsert(ctx, LedgerTable("JournalEntry"), []storage.Record{entry}); err != nil {
		t.Fatalf("BulkInsert ledger (AccountID orqali FK): %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("Commit: %v", err)
	}
}

// ---------------------------------------------------------------------------
// HasLaterLedgerEntry (2026-09-05, Bosqich B — Unpost'ning ledger tengdoshi)
// ---------------------------------------------------------------------------

func TestIntegration_HasLaterLedgerEntry(t *testing.T) {
	db := testDB(t)
	reg := mustLoadIntegrationSchema(t)
	freshSchema(t, db, reg)
	e := NewEngine(db)
	ctx := context.Background()

	chart, _ := reg.ChartOfAccounts("Main")
	if err := SeedChartOfAccounts(ctx, db, chart); err != nil {
		t.Fatalf("SeedChartOfAccounts: %v", err)
	}
	groupID := chart.AccountID("acc_10").String()
	leafID := chart.AccountID("acc_10_01").String()

	earlyDoc, laterDoc := newUUID(), newUUID()
	base := time.Now().UTC().Truncate(time.Second)

	tx, err := e.BeginTx(ctx)
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	entries := []storage.Record{
		{Table: LedgerTable("JournalEntry"), ID: newUUID(), Fields: map[string]any{
			"recorder_id": earlyDoc, "recorder_type": "GoodsReceipt", "line_no": int64(1),
			"period": base, "debit_account": leafID, "credit_account": groupID,
			"subconto_dt": `{}`, "subconto_ct": `{}`, "amount": "100.00",
		}},
		{Table: LedgerTable("JournalEntry"), ID: newUUID(), Fields: map[string]any{
			"recorder_id": laterDoc, "recorder_type": "GoodsReceipt", "line_no": int64(1),
			"period": base.Add(time.Hour), "debit_account": leafID, "credit_account": groupID,
			"subconto_dt": `{}`, "subconto_ct": `{}`, "amount": "50.00",
		}},
	}
	if err := tx.BulkInsert(ctx, LedgerTable("JournalEntry"), entries); err != nil {
		t.Fatalf("BulkInsert: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	tx, err = e.BeginTx(ctx)
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	defer tx.Rollback(ctx)

	// earlyDoc'ni Unpost qilishga urinilsa — laterDoc leafID'ga (debit
	// tomondan) undan KEYIN yozgan, demak True.
	res, err := tx.HasLaterLedgerEntry(ctx, []storage.LaterLedgerEntryCheck{
		{Ledger: "JournalEntry", Account: leafID, Subconto: map[string]string{}, AfterPeriod: base, ExcludeRecorderID: earlyDoc},
	})
	if err != nil {
		t.Fatalf("HasLaterLedgerEntry: %v", err)
	}
	if len(res) != 1 || !res[0].Found {
		t.Errorf("earlyDoc uchun True kutilgandi (laterDoc undan keyin yozgan), olingani: %+v", res)
	}
	if res[0].BlockingRecorderID != laterDoc {
		t.Errorf("BlockingRecorderID = %q, kutilgani %q (laterDoc)", res[0].BlockingRecorderID, laterDoc)
	}

	// laterDoc'ni Unpost qilishga urinilsa — undan keyin hech kim yozmagan.
	res, err = tx.HasLaterLedgerEntry(ctx, []storage.LaterLedgerEntryCheck{
		{Ledger: "JournalEntry", Account: leafID, Subconto: map[string]string{}, AfterPeriod: base.Add(time.Hour), ExcludeRecorderID: laterDoc},
	})
	if err != nil {
		t.Fatalf("HasLaterLedgerEntry: %v", err)
	}
	if len(res) != 1 || res[0].Found {
		t.Errorf("laterDoc uchun False kutilgandi, olingani: %+v", res)
	}

	// Boshqa (hech kim tegmagan) hisob uchun — har doim False.
	otherID := chart.AccountID("acc_60").String()
	res, err = tx.HasLaterLedgerEntry(ctx, []storage.LaterLedgerEntryCheck{
		{Ledger: "JournalEntry", Account: otherID, Subconto: map[string]string{}, AfterPeriod: base, ExcludeRecorderID: earlyDoc},
	})
	if err != nil {
		t.Fatalf("HasLaterLedgerEntry: %v", err)
	}
	if len(res) != 1 || res[0].Found {
		t.Errorf("tegilmagan hisob uchun False kutilgandi, olingani: %+v", res)
	}

	// groupID FAQAT credit_account tomonida ishtirok etgan — credit
	// tomondan ham topilishi kerak (debit/credit asimmetriyasi to'g'ri
	// ishlashini tasdiqlaydi).
	res, err = tx.HasLaterLedgerEntry(ctx, []storage.LaterLedgerEntryCheck{
		{Ledger: "JournalEntry", Account: groupID, Subconto: map[string]string{}, AfterPeriod: base, ExcludeRecorderID: earlyDoc},
	})
	if err != nil {
		t.Fatalf("HasLaterLedgerEntry: %v", err)
	}
	if len(res) != 1 || !res[0].Found {
		t.Errorf("groupID (credit tomon) uchun True kutilgandi, olingani: %+v", res)
	}
}
