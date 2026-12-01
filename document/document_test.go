package document

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"
	_ "github.com/lib/pq"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/posting"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// ---------------------------------------------------------------------------
// Test sxemasi: Catalog.Items, Register.Stock, Document.Receipt (rows tabel
// qismi, header.warehouse'ga qarab Stock'ga harakat yozadigan skript).
// posting/post_test.go'dagi testSchema'ga o'xshash, lekin Document Lifecycle
// (Create/Update/Unpost) uchun mos header/tabular shakl bilan.
// ---------------------------------------------------------------------------

const receiptScript = `
for row in rows {
    movements.Stock.add({movement_kind: "receipt", 
        item:      row.item,
        warehouse: header.warehouse,
        quantity:  decimal(row.qty)
    })
}
`

func testSchema(t *testing.T) *metadata.SchemaRegistry {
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
		"documents/receipt.yaml": &fstest.MapFile{Data: []byte(
			"kind: document\n" +
				"name: Receipt\n" +
				"header:\n" +
				"  - name: number\n" +
				"    type: string\n" +
				"    length: 20\n" +
				"  - name: warehouse\n" +
				"    type: string\n" +
				"    length: 50\n" +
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
				"script_inline: |\n" +
				indentScript(receiptScript),
		)},
	}
	reg, err := metadata.LoadFS(fsys, ".")
	if err != nil {
		t.Fatalf("test sxemasi yuklanmadi: %v", err)
	}
	return reg
}

func indentScript(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	out := ""
	for _, l := range lines {
		out += "    " + l + "\n"
	}
	return out
}

// ---------------------------------------------------------------------------
// Sof validatsiya testlari — storage'siz (tez, DB kerak emas)
// ---------------------------------------------------------------------------

func TestValidateHeader_Create_MissingField(t *testing.T) {
	reg := testSchema(t)
	doc, _ := reg.Document("Receipt")
	err := validateHeader(doc, map[string]any{"number": "K-1"}, true)
	if err == nil {
		t.Fatal("warehouse berilmagan — xato kutilgandi")
	}
}

func TestValidateHeader_Create_UnknownField(t *testing.T) {
	reg := testSchema(t)
	doc, _ := reg.Document("Receipt")
	err := validateHeader(doc, map[string]any{"number": "K-1", "warehouse": "WH1", "typo_field": "x"}, true)
	if !errors.Is(err, errUnknownField) {
		t.Fatalf("errUnknownField kutilgandi, olingani: %v", err)
	}
}

func TestValidateHeader_Create_WrongType(t *testing.T) {
	reg := testSchema(t)
	doc, _ := reg.Document("Receipt")
	err := validateHeader(doc, map[string]any{"number": "K-1", "warehouse": 123}, true)
	if err == nil {
		t.Fatal("string o'rniga int — xato kutilgandi")
	}
}

func TestValidateHeader_Update_PartialOK(t *testing.T) {
	reg := testSchema(t)
	doc, _ := reg.Document("Receipt")
	// Update'da faqat bitta maydon berilishi mumkin (requireAll=false).
	if err := validateHeader(doc, map[string]any{"number": "K-2"}, false); err != nil {
		t.Fatalf("qisman header Update uchun xato bo'lmasligi kerak edi: %v", err)
	}
}

func TestValidateSections_DecimalMustBeString(t *testing.T) {
	reg := testSchema(t)
	doc, _ := reg.Document("Receipt")
	err := validateSections(doc, map[string][]map[string]any{
		"rows": {{"item": "item-1", "qty": 3.5}}, // float64 — TAQIQLANGAN
	})
	if err == nil {
		t.Fatal("decimal maydon uchun float64 — xato kutilgandi")
	}
}

func TestValidateSections_UnknownSection(t *testing.T) {
	reg := testSchema(t)
	doc, _ := reg.Document("Receipt")
	err := validateSections(doc, map[string][]map[string]any{
		"unknown_section": {{"x": "y"}},
	})
	if err == nil {
		t.Fatal("noma'lum bo'lim uchun xato kutilgandi")
	}
}

func TestValidateSections_Valid(t *testing.T) {
	reg := testSchema(t)
	doc, _ := reg.Document("Receipt")
	err := validateSections(doc, map[string][]map[string]any{
		"rows": {{"item": "item-1", "qty": "3.5"}},
	})
	if err != nil {
		t.Fatalf("to'g'ri qatorlar uchun xato bo'lmasligi kerak edi: %v", err)
	}
}

// ---------------------------------------------------------------------------
// Integratsion testlar — haqiqiy PostgreSQL (IRMOQ_TEST_DATABASE_URL)
// ---------------------------------------------------------------------------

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
}

func seedItem(t *testing.T, ctx context.Context, e *postgres.Engine, title string) string {
	t.Helper()
	id, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("uuid: %v", err)
	}
	if err := e.Insert(ctx, storage.Record{
		Table: postgres.CatalogTable("Items"), ID: id.String(),
		Fields: map[string]any{"title": title},
	}); err != nil {
		t.Fatalf("seedItem: %v", err)
	}
	return id.String()
}

func TestIntegration_Create_HeaderAndSections(t *testing.T) {
	db := testDB(t)
	reg := testSchema(t)
	freshSchema(t, db, reg)
	e := postgres.NewEngine(db)
	ctx := context.Background()
	doc, _ := reg.Document("Receipt")

	itemID := seedItem(t, ctx, e, "Mahsulot-1")

	id, err := Create(ctx, e, doc,
		map[string]any{"number": "K-1", "warehouse": "WH1"},
		map[string][]map[string]any{
			"rows": {
				{"item": itemID, "qty": "5.000"},
				{"item": itemID, "qty": "2.000"},
			},
		},
	)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if id == "" {
		t.Fatal("Create bo'sh id qaytardi")
	}

	hdr, err := findByID(ctx, e, postgres.DocumentTable("Receipt"), id)
	if err != nil {
		t.Fatalf("findByID: %v", err)
	}
	if hdr.Fields["number"] != "K-1" || hdr.Fields["warehouse"] != "WH1" {
		t.Errorf("header noto'g'ri: %+v", hdr.Fields)
	}
	if hdr.Fields["posted"] != false {
		t.Errorf("yangi hujjat posted=false bo'lishi kerak edi: %v", hdr.Fields["posted"])
	}

	rows, err := e.Find(ctx, storage.Query{
		Table:   postgres.DocumentSectionTable("Receipt", "rows"),
		Where:   []storage.Condition{{Column: "doc_id", Op: storage.OpEq, Value: id}},
		OrderBy: []string{"line_no"},
	})
	if err != nil {
		t.Fatalf("Find rows: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("qatorlar soni = %d, kutilgani 2", len(rows))
	}
	if rows[0].Fields["qty"] != "5.000" || rows[1].Fields["qty"] != "2.000" {
		t.Errorf("qatorlar mazmuni noto'g'ri: %+v", rows)
	}
}

func TestIntegration_Create_RejectsUnknownField(t *testing.T) {
	db := testDB(t)
	reg := testSchema(t)
	freshSchema(t, db, reg)
	e := postgres.NewEngine(db)
	ctx := context.Background()
	doc, _ := reg.Document("Receipt")

	_, err := Create(ctx, e, doc,
		map[string]any{"number": "K-1", "warehouse": "WH1", "typo": "x"},
		nil,
	)
	if !errors.Is(err, errUnknownField) {
		t.Fatalf("errUnknownField kutilgandi, olingani: %v", err)
	}
}

func TestIntegration_Update_HeaderPatchAndSectionReplace(t *testing.T) {
	db := testDB(t)
	reg := testSchema(t)
	freshSchema(t, db, reg)
	e := postgres.NewEngine(db)
	ctx := context.Background()
	doc, _ := reg.Document("Receipt")

	itemID := seedItem(t, ctx, e, "Mahsulot-1")
	id, err := Create(ctx, e, doc,
		map[string]any{"number": "K-1", "warehouse": "WH1"},
		map[string][]map[string]any{"rows": {{"item": itemID, "qty": "1.000"}}},
	)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	// Faqat "number"ni o'zgartirish + "rows"ni to'liq almashtirish.
	err = Update(ctx, e, doc, id,
		map[string]any{"number": "K-1-EDITED"},
		map[string][]map[string]any{"rows": {{"item": itemID, "qty": "9.000"}}},
	)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}

	hdr, err := findByID(ctx, e, postgres.DocumentTable("Receipt"), id)
	if err != nil {
		t.Fatalf("findByID: %v", err)
	}
	if hdr.Fields["number"] != "K-1-EDITED" {
		t.Errorf("number = %v, kutilgani K-1-EDITED", hdr.Fields["number"])
	}
	if hdr.Fields["warehouse"] != "WH1" {
		t.Errorf("warehouse o'zgarmasligi kerak edi, olingani: %v", hdr.Fields["warehouse"])
	}
	if v, ok := hdr.Fields["version"].(int64); !ok || v != 2 {
		t.Errorf("version = %v, kutilgani 2", hdr.Fields["version"])
	}

	rows, err := e.Find(ctx, storage.Query{
		Table: postgres.DocumentSectionTable("Receipt", "rows"),
		Where: []storage.Condition{{Column: "doc_id", Op: storage.OpEq, Value: id}},
	})
	if err != nil {
		t.Fatalf("Find rows: %v", err)
	}
	if len(rows) != 1 || rows[0].Fields["qty"] != "9.000" {
		t.Fatalf("rows almashtirilmagan: %+v", rows)
	}
}

func TestIntegration_Update_RejectsWhenPosted(t *testing.T) {
	db := testDB(t)
	reg := testSchema(t)
	freshSchema(t, db, reg)
	e := postgres.NewEngine(db)
	ctx := context.Background()
	doc, _ := reg.Document("Receipt")

	itemID := seedItem(t, ctx, e, "Mahsulot-1")
	id, err := Create(ctx, e, doc,
		map[string]any{"number": "K-1", "warehouse": "WH1"},
		map[string][]map[string]any{"rows": {{"item": itemID, "qty": "1.000"}}},
	)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	mustPost(t, ctx, reg, e, doc, id, "WH1", []map[string]any{{"item": itemID, "qty": "1.000"}}, time.Now())

	err = Update(ctx, e, doc, id, map[string]any{"number": "K-2"}, nil)
	if err == nil {
		t.Fatal("posted hujjatni tahrirlashda xato kutilgandi")
	}
}

// mustPost — posting.PostDocument'ni test uchun qulay chaqiruv bilan
// ishga tushiradi (document paketi o'zi Post()ni chaqirmaydi — bu FAQAT
// to'liq tsiklni sinash uchun, doc.go'dagi "Nega Post()ning o'zi bu
// paketda emas" izohiga qarang).
func mustPost(t *testing.T, ctx context.Context, reg *metadata.SchemaRegistry, e *postgres.Engine, doc *metadata.DocumentDef, docID, warehouse string, rows []map[string]any, period time.Time) *posting.Result {
	t.Helper()
	res, err := posting.PostDocument(ctx, reg, e, posting.Input{
		Document:   doc,
		DocumentID: docID,
		Period:     period,
		Header:     map[string]interface{}{"warehouse": warehouse},
		Sections:   map[string][]map[string]interface{}{"rows": toIfaceRows(rows)},
	})
	if err != nil {
		t.Fatalf("PostDocument: %v", err)
	}
	return res
}

func toIfaceRows(rows []map[string]any) []map[string]interface{} {
	out := make([]map[string]interface{}, len(rows))
	for i, r := range rows {
		m := make(map[string]interface{}, len(r))
		for k, v := range r {
			m[k] = v
		}
		out[i] = m
	}
	return out
}

// TestIntegration_FullLifecycle — ROADMAP.md §2.1 tayyorlik mezoni:
// CreateDocument -> PostDocument -> UnpostDocument -> tahrirlash -> qayta
// PostDocument, to'liq tsikl, haqiqiy PostgreSQL'ga qarshi.
func TestIntegration_FullLifecycle(t *testing.T) {
	db := testDB(t)
	reg := testSchema(t)
	freshSchema(t, db, reg)
	e := postgres.NewEngine(db)
	ctx := context.Background()
	doc, _ := reg.Document("Receipt")

	itemID := seedItem(t, ctx, e, "Mahsulot-1")
	period1 := time.Date(2026, 9, 5, 10, 0, 0, 0, time.UTC)

	// 1) Create
	id, err := Create(ctx, e, doc,
		map[string]any{"number": "K-1", "warehouse": "WH1"},
		map[string][]map[string]any{"rows": {{"item": itemID, "qty": "5.000"}}},
	)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	// 2) Post
	mustPost(t, ctx, reg, e, doc, id, "WH1", []map[string]any{{"item": itemID, "qty": "5.000"}}, period1)

	hdr, err := findByID(ctx, e, postgres.DocumentTable("Receipt"), id)
	if err != nil || hdr.Fields["posted"] != true {
		t.Fatalf("Post'dan keyin posted=true kutilgandi: %v, %+v", err, hdr.Fields)
	}
	movs, err := e.Find(ctx, storage.Query{
		Table: postgres.RegisterTable("Stock"),
		Where: []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: id}},
	})
	if err != nil || len(movs) != 1 {
		t.Fatalf("Post'dan keyin 1 ta Movement kutilgandi: %v, %+v", err, movs)
	}

	// 3) Unpost
	if err := Unpost(ctx, e, doc, id); err != nil {
		t.Fatalf("Unpost: %v", err)
	}
	hdr, err = findByID(ctx, e, postgres.DocumentTable("Receipt"), id)
	if err != nil || hdr.Fields["posted"] != false {
		t.Fatalf("Unpost'dan keyin posted=false kutilgandi: %v, %+v", err, hdr.Fields)
	}
	movs, err = e.Find(ctx, storage.Query{
		Table: postgres.RegisterTable("Stock"),
		Where: []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: id}},
	})
	if err != nil || len(movs) != 0 {
		t.Fatalf("Unpost'dan keyin 0 ta Movement kutilgandi: %v, %+v", err, movs)
	}

	// 4) Tahrirlash (endi posted=false, ruxsat etiladi)
	if err := Update(ctx, e, doc, id,
		map[string]any{"number": "K-1-v2"},
		map[string][]map[string]any{"rows": {{"item": itemID, "qty": "8.000"}}},
	); err != nil {
		t.Fatalf("Update: %v", err)
	}

	// 5) Qayta Post
	mustPost(t, ctx, reg, e, doc, id, "WH1", []map[string]any{{"item": itemID, "qty": "8.000"}}, period1.Add(time.Hour))

	hdr, err = findByID(ctx, e, postgres.DocumentTable("Receipt"), id)
	if err != nil || hdr.Fields["posted"] != true || hdr.Fields["number"] != "K-1-v2" {
		t.Fatalf("qayta Post'dan keyin holat noto'g'ri: %v, %+v", err, hdr.Fields)
	}
	movs, err = e.Find(ctx, storage.Query{
		Table: postgres.RegisterTable("Stock"),
		Where: []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: id}},
	})
	if err != nil || len(movs) != 1 || movs[0].Fields["quantity"] != "8.000" {
		t.Fatalf("qayta Post'dan keyin 1 ta Movement (8.000) kutilgandi: %v, %+v", err, movs)
	}
}

// TestIntegration_Unpost_BlockedByLaterDocument — xavfsizlik sharti: agar
// boshqa hujjat KEYINROQ davrda shu kalitga yozgan bo'lsa, Unpost rad
// etiladi va ANIQ qaysi hujjatni oldin bekor qilish kerakligini ko'rsatadi.
func TestIntegration_Unpost_BlockedByLaterDocument(t *testing.T) {
	db := testDB(t)
	reg := testSchema(t)
	freshSchema(t, db, reg)
	e := postgres.NewEngine(db)
	ctx := context.Background()
	doc, _ := reg.Document("Receipt")

	itemID := seedItem(t, ctx, e, "Mahsulot-1")
	base := time.Date(2026, 9, 5, 10, 0, 0, 0, time.UTC)

	id1, err := Create(ctx, e, doc, map[string]any{"number": "K-1", "warehouse": "WH1"},
		map[string][]map[string]any{"rows": {{"item": itemID, "qty": "5.000"}}})
	if err != nil {
		t.Fatalf("Create id1: %v", err)
	}
	mustPost(t, ctx, reg, e, doc, id1, "WH1", []map[string]any{{"item": itemID, "qty": "5.000"}}, base)

	id2, err := Create(ctx, e, doc, map[string]any{"number": "K-2", "warehouse": "WH1"},
		map[string][]map[string]any{"rows": {{"item": itemID, "qty": "3.000"}}})
	if err != nil {
		t.Fatalf("Create id2: %v", err)
	}
	mustPost(t, ctx, reg, e, doc, id2, "WH1", []map[string]any{{"item": itemID, "qty": "3.000"}}, base.Add(time.Hour))

	// id1'ni Unpost qilishga urinish — id2 undan KEYIN yozgan, rad etilishi
	// kerak, xato matnida id2 ko'rsatilgan holda.
	err = Unpost(ctx, e, doc, id1)
	if err == nil {
		t.Fatal("id1 Unpost qilinmasligi kerak edi (id2 undan keyin yozgan)")
	}
	if !strings.Contains(err.Error(), id2) {
		t.Errorf("xato matnida bloklovchi hujjat (%s) ko'rsatilishi kerak edi, olingani: %v", id2, err)
	}

	// id2'ni AVVAL Unpost qilish — muvaffaqiyatli bo'lishi kerak.
	if err := Unpost(ctx, e, doc, id2); err != nil {
		t.Fatalf("id2 Unpost: %v", err)
	}
	// Endi id1'ni Unpost qilish — ruxsat etiladi.
	if err := Unpost(ctx, e, doc, id1); err != nil {
		t.Fatalf("id1 Unpost (id2 bekor qilingandan keyin): %v", err)
	}
}

func TestIntegration_Unpost_NotPosted(t *testing.T) {
	db := testDB(t)
	reg := testSchema(t)
	freshSchema(t, db, reg)
	e := postgres.NewEngine(db)
	ctx := context.Background()
	doc, _ := reg.Document("Receipt")

	itemID := seedItem(t, ctx, e, "Mahsulot-1")
	id, err := Create(ctx, e, doc, map[string]any{"number": "K-1", "warehouse": "WH1"},
		map[string][]map[string]any{"rows": {{"item": itemID, "qty": "1.000"}}})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := Unpost(ctx, e, doc, id); err == nil {
		t.Fatal("posted=false hujjatni Unpost qilishda xato kutilgandi")
	}
}

func TestIntegration_Unpost_NotFound(t *testing.T) {
	db := testDB(t)
	reg := testSchema(t)
	freshSchema(t, db, reg)
	e := postgres.NewEngine(db)
	ctx := context.Background()
	doc, _ := reg.Document("Receipt")

	id, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("uuid: %v", err)
	}
	err = Unpost(ctx, e, doc, id.String())
	if !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("ErrNotFound kutilgandi, olingani: %v", err)
	}
}

// ---------------------------------------------------------------------------
// Bosqich B (2026-09-06) — Unpost'ning ledger (AccountingRegister) kengaytmasi
// ---------------------------------------------------------------------------

const expenseScript = `entries.JournalEntry.add({debit: "acc_expense", credit: "acc_cash", amount: header.amount})`

// testLedgerSchema — Create/Post/Unpost'ning ledger yo'lini (post_ledgers,
// entries.<Ledger>.add) sinash uchun mo'ljallangan minimal sxema:
// posting/post_ledger_integration_test.go'dagi ledgerTestSchema'ga o'xshash,
// lekin bu yerda header-only (tabel qismsiz) Document — Unpost'ning ledger
// tekshiruvi tabular section bilan bog'liq emas.
func testLedgerSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	fsys := fstest.MapFS{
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
		"documents/expense.yaml": &fstest.MapFile{Data: []byte(
			"kind: document\n" +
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
				"  " + expenseScript + "\n",
		)},
	}
	reg, err := metadata.LoadFS(fsys, ".")
	if err != nil {
		t.Fatalf("test ledger sxemasi yuklanmadi:\n%v", err)
	}
	return reg
}

// mustPostExpense — Expense hujjatini (tabel qismsiz, faqat header) Post
// qiladi va natijani qaytaradi.
func mustPostExpense(t *testing.T, ctx context.Context, reg *metadata.SchemaRegistry, e *postgres.Engine, doc *metadata.DocumentDef, docID, amount string, period time.Time) *posting.Result {
	t.Helper()
	res, err := posting.PostDocument(ctx, reg, e, posting.Input{
		Document:   doc,
		DocumentID: docID,
		Period:     period,
		Header:     map[string]interface{}{"number": "irrelevant", "amount": amount},
	})
	if err != nil {
		t.Fatalf("PostDocument (Expense): %v", err)
	}
	return res
}

// TestIntegration_FullLifecycle_WithLedger — TestIntegration_FullLifecycle'ning
// ledger tengdoshi: Create -> Post (ledger_JournalEntry'ga yozadi) -> Unpost
// (ledger qatorlarini o'chiradi, posted=false) -> qayta Post — to'liq tsikl,
// haqiqiy PostgreSQL'ga qarshi.
func TestIntegration_FullLifecycle_WithLedger(t *testing.T) {
	db := testDB(t)
	reg := testLedgerSchema(t)
	freshSchema(t, db, reg)
	e := postgres.NewEngine(db)
	ctx := context.Background()
	doc, ok := reg.Documents["Expense"]
	if !ok {
		t.Fatal("Document.Expense topilmadi")
	}
	chart, ok := reg.ChartOfAccounts("Main")
	if !ok {
		t.Fatal("ChartOfAccounts.Main topilmadi")
	}
	if err := postgres.SeedChartOfAccounts(ctx, db, chart); err != nil {
		t.Fatalf("SeedChartOfAccounts: %v", err)
	}
	period1 := time.Date(2026, 9, 6, 10, 0, 0, 0, time.UTC)

	// 1) Create
	id, err := Create(ctx, e, doc, map[string]any{"number": "EXP-1", "amount": "100.00"}, nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	// 2) Post
	mustPostExpense(t, ctx, reg, e, doc, id, "100.00", period1)

	hdr, err := findByID(ctx, e, postgres.DocumentTable("Expense"), id)
	if err != nil || hdr.Fields["posted"] != true {
		t.Fatalf("Post'dan keyin posted=true kutilgandi: %v, %+v", err, hdr.Fields)
	}
	entries, err := e.Find(ctx, storage.Query{
		Table: postgres.LedgerTable("JournalEntry"),
		Where: []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: id}},
	})
	if err != nil || len(entries) != 1 {
		t.Fatalf("Post'dan keyin 1 ta ledger yozuvi kutilgandi: %v, %+v", err, entries)
	}

	// 3) Unpost
	if err := Unpost(ctx, e, doc, id); err != nil {
		t.Fatalf("Unpost: %v", err)
	}
	hdr, err = findByID(ctx, e, postgres.DocumentTable("Expense"), id)
	if err != nil || hdr.Fields["posted"] != false {
		t.Fatalf("Unpost'dan keyin posted=false kutilgandi: %v, %+v", err, hdr.Fields)
	}
	entries, err = e.Find(ctx, storage.Query{
		Table: postgres.LedgerTable("JournalEntry"),
		Where: []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: id}},
	})
	if err != nil || len(entries) != 0 {
		t.Fatalf("Unpost'dan keyin 0 ta ledger yozuvi kutilgandi: %v, %+v", err, entries)
	}

	// 4) Qayta Post — bo'shatilgan hisob/kalitga qayta yozish muvaffaqiyatli
	// bo'lishi kerak (Unpost DELETE haqiqiy, storno emas).
	mustPostExpense(t, ctx, reg, e, doc, id, "50.00", period1.Add(time.Hour))
	hdr, err = findByID(ctx, e, postgres.DocumentTable("Expense"), id)
	if err != nil || hdr.Fields["posted"] != true {
		t.Fatalf("qayta Post'dan keyin posted=true kutilgandi: %v, %+v", err, hdr.Fields)
	}
	entries, err = e.Find(ctx, storage.Query{
		Table: postgres.LedgerTable("JournalEntry"),
		Where: []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: id}},
	})
	if err != nil || len(entries) != 1 || entries[0].Fields["amount"] != "50.00" {
		t.Fatalf("qayta Post'dan keyin 1 ta ledger yozuvi (50.00) kutilgandi: %v, %+v", err, entries)
	}
}

// TestIntegration_Unpost_BlockedByLaterLedgerDocument —
// TestIntegration_Unpost_BlockedByLaterDocument'ning ledger tengdoshi:
// bir xil hisobga (acc_expense) ikkinchi hujjat KEYINROQ davrda yozgan
// bo'lsa, birinchisini Unpost qilish rad etiladi (HasLaterLedgerEntry).
func TestIntegration_Unpost_BlockedByLaterLedgerDocument(t *testing.T) {
	db := testDB(t)
	reg := testLedgerSchema(t)
	freshSchema(t, db, reg)
	e := postgres.NewEngine(db)
	ctx := context.Background()
	doc, ok := reg.Documents["Expense"]
	if !ok {
		t.Fatal("Document.Expense topilmadi")
	}
	chart, ok := reg.ChartOfAccounts("Main")
	if !ok {
		t.Fatal("ChartOfAccounts.Main topilmadi")
	}
	if err := postgres.SeedChartOfAccounts(ctx, db, chart); err != nil {
		t.Fatalf("SeedChartOfAccounts: %v", err)
	}
	base := time.Date(2026, 9, 6, 10, 0, 0, 0, time.UTC)

	id1, err := Create(ctx, e, doc, map[string]any{"number": "EXP-1", "amount": "100.00"}, nil)
	if err != nil {
		t.Fatalf("Create id1: %v", err)
	}
	mustPostExpense(t, ctx, reg, e, doc, id1, "100.00", base)

	id2, err := Create(ctx, e, doc, map[string]any{"number": "EXP-2", "amount": "30.00"}, nil)
	if err != nil {
		t.Fatalf("Create id2: %v", err)
	}
	mustPostExpense(t, ctx, reg, e, doc, id2, "30.00", base.Add(time.Hour))

	// id1'ni Unpost qilishga urinish — id2 undan KEYIN, bir xil hisoblarga
	// (acc_expense/acc_cash) yozgan, rad etilishi kerak.
	err = Unpost(ctx, e, doc, id1)
	if err == nil {
		t.Fatal("id1 Unpost qilinmasligi kerak edi (id2 undan keyin yozgan)")
	}
	if !strings.Contains(err.Error(), id2) {
		t.Errorf("xato matnida bloklovchi hujjat (%s) ko'rsatilishi kerak edi, olingani: %v", id2, err)
	}

	// id2'ni AVVAL Unpost qilish — muvaffaqiyatli.
	if err := Unpost(ctx, e, doc, id2); err != nil {
		t.Fatalf("id2 Unpost: %v", err)
	}
	// Endi id1'ni Unpost qilish — ruxsat etiladi.
	if err := Unpost(ctx, e, doc, id1); err != nil {
		t.Fatalf("id1 Unpost (id2 bekor qilingandan keyin): %v", err)
	}
}
