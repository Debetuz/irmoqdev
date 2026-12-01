package sqlite

import (
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

// mustLoadDDLTestdata — `storage/postgres/testdata/schema`ning O'ZINI
// (nusxa ko'chirilmagan) ishlatadi: ROADMAP.md §2.3'ning tayyorlik mezoni —
// "bir xil test ssenariysi, boshqa backend" — buni SHU YO'L bilan eng
// qat'iy tekshiradi: agar postgres testdata'si o'zgarsa, sqlite testlari
// ham AVTOMATIK shu o'zgargan sxema ustida ishlaydi (ikkita qo'lda
// sinxronlanadigan nusxa saqlashdan ko'ra ishonchliroq).
func mustLoadDDLTestdata(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadDir("../postgres/testdata/schema")
	if err != nil {
		t.Fatalf("testdata yuklanmadi:\n%v", err)
	}
	return reg
}

func TestGenerateDDL_Structural(t *testing.T) {
	reg := mustLoadDDLTestdata(t)
	ddl, err := GenerateDDL(reg)
	if err != nil {
		t.Fatalf("GenerateDDL xato qaytardi: %v", err)
	}
	all := strings.Join(ddl.Statements(), "\n")

	mustContain := []string{
		"CREATE TABLE catalog_items (",
		"CREATE TABLE catalog_warehouses (",
		"CREATE TABLE register_stock (",
		"CREATE INDEX idx_register_stock_recorder ON register_stock (recorder_id);",
		"CREATE INDEX idx_ledger_journalentry_recorder ON ledger_journalentry (recorder_id);",
		"CREATE TABLE document_goodsreceipt (",
		"CREATE TABLE document_goodsreceipt_items (",
		"CREATE TABLE chart_main (",
		"CREATE TABLE ledger_journalentry (",
		// Band 3 — JSONB emas, kanonik JSON matni sifatida TEXT.
		"subconto_dt TEXT NOT NULL DEFAULT '{}'",
		"subconto_ct TEXT NOT NULL DEFAULT '{}'",
		"debit_account TEXT NOT NULL",
		"credit_account TEXT NOT NULL",
		// Band 4 — FK CREATE TABLE ICHIDA (ALTER TABLE emas).
		"FOREIGN KEY (debit_account) REFERENCES chart_main(id) ON DELETE RESTRICT",
		"FOREIGN KEY (credit_account) REFERENCES chart_main(id) ON DELETE RESTRICT",
		// §12.2 — type: enum -> TEXT + CHECK IN (...) (band 6: uzunlik yo'q).
		"quality TEXT",
		"CHECK (quality IN ('New', 'Damaged'))",
		// §10.1 — Document.States -> implicit `state` ustuni, birinchi holat DEFAULT.
		"state TEXT NOT NULL DEFAULT 'Draft'",
		"CHECK (state IN ('Draft', 'Confirmed'))",
		// Band 1 — decimal HECH QACHON NUMERIC/REAL emas: DECIMAL_TEXT(p,s)
		// (TEXT affinligi, shkala tur matnida).
		"quantity DECIMAL_TEXT(",
		"price DECIMAL_TEXT(",
		// Band 2 — vaqt ustunlari TIMESTAMP_TEXT (scan paytida taniladi).
		"period TIMESTAMP_TEXT NOT NULL",
		"created_at TIMESTAMP_TEXT NOT NULL",
	}
	for _, want := range mustContain {
		if !strings.Contains(all, want) {
			t.Errorf("DDL ichida %q yo'q.\nDDL:\n%s", want, all)
		}
	}

	// Band 1 — decimal ustunlarda "NUMERIC"/"REAL" so'zi UMUMAN
	// uchramasligi kerak (tur affinligi orqali floatga aylanib qolish
	// xavfi — qarang fayl boshidagi izoh).
	for _, banned := range []string{"NUMERIC", "REAL", "DOUBLE", "FLOAT"} {
		if strings.Contains(strings.ToUpper(all), banned) {
			t.Errorf("DDL'da %q so'zi topildi — decimal ustunlar HECH QACHON NUMERIC/REAL/FLOAT bo'lishi mumkin emas (tur affinligi floatga aylantirib qo'yadi): DDL:\n%s", banned, all)
		}
	}

	// PostgreSQL'dagi alohida ALTER TABLE ADD CONSTRAINT bosqichi SQLite'da
	// UMUMAN bo'lmasligi kerak (band 4).
	if strings.Contains(all, "ALTER TABLE") {
		t.Error("SQLite DDL'da ALTER TABLE bo'lmasligi kerak — FK'lar CREATE TABLE ICHIDA bo'lishi shart")
	}

	// Register va Ledger jadvallarida ATAYLAB active/updated_at ustuni
	// bo'lmasligi kerak (Append-Only, postgres bilan bir xil qoida).
	for _, tbl := range []string{"register_stock", "ledger_journalentry"} {
		create := extractCreateTable(t, ddl.CreateTables, tbl)
		if strings.Contains(create, "updated_at") {
			t.Errorf("%s: append-only jadvalda updated_at bo'lmasligi kerak", tbl)
		}
		if strings.Contains(strings.ToLower(create), "active boolean") {
			t.Errorf("%s: append-only jadvalda active/toggle ustuni bo'lmasligi kerak", tbl)
		}
	}

	// Statements() tartibi: avval CREATE TABLE, keyin INDEX.
	stmts := ddl.Statements()
	firstIdxIdx, lastTableIdx := -1, -1
	for i, s := range stmts {
		if strings.HasPrefix(s, "CREATE TABLE") {
			lastTableIdx = i
		}
		if strings.HasPrefix(s, "CREATE INDEX") && firstIdxIdx == -1 {
			firstIdxIdx = i
		}
	}
	if firstIdxIdx != -1 && firstIdxIdx < lastTableIdx {
		t.Error("CREATE INDEX oxirgi CREATE TABLE'dan oldin kelmasligi kerak")
	}
}

func TestGenerateDDL_Deterministic(t *testing.T) {
	reg := mustLoadDDLTestdata(t)
	a, err := GenerateDDL(reg)
	if err != nil {
		t.Fatal(err)
	}
	b, err := GenerateDDL(reg)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(a.Statements(), "\n") != strings.Join(b.Statements(), "\n") {
		t.Error("GenerateDDL bir xil registry uchun har xil natija berdi — deterministik bo'lishi kerak")
	}
}

// TestGenerateDDL_TableNamesMatchPostgres — ROADMAP.md §2.3'ning "bir xil
// sxema, bir xil nomlar, boshqa backend" tamoyilini AYNAN shu darajada
// (jadval nomlari darajasida) tekshiradi: safeIdent/CatalogTable va
// h.k. `storage/postgres`dagi bilan bir xil natija berishi SHART, aks
// holda bitta metadata.SchemaRegistry ikki backend'da IKKI XIL jadval
// nomiga tushib qolgan bo'lardi.
func TestGenerateDDL_TableNamesMatchPostgres(t *testing.T) {
	cases := map[string]string{
		CatalogTable("Items"):                         "catalog_items",
		RegisterTable("Stock"):                        "register_stock",
		DocumentTable("GoodsReceipt"):                 "document_goodsreceipt",
		DocumentSectionTable("GoodsReceipt", "items"): "document_goodsreceipt_items",
		ChartTable("Main"):                            "chart_main",
		LedgerTable("JournalEntry"):                   "ledger_journalentry",
	}
	for got, want := range cases {
		if got != want {
			t.Errorf("jadval nomi = %q, kutilgani %q", got, want)
		}
	}
}

func TestSafeIdent_TruncatesLongNames(t *testing.T) {
	long1 := strings.Repeat("a", 48)
	long2 := strings.Repeat("b", 48)
	got := safeIdent("document", long1, long2)
	if len(got) > maxSQLiteIdent {
		t.Fatalf("safeIdent uzunligi = %d, ruxsat: %d", len(got), maxSQLiteIdent)
	}
	if got2 := safeIdent("document", long1, long2); got != got2 {
		t.Error("safeIdent deterministik emas")
	}
	long3 := strings.Repeat("c", 48)
	if got3 := safeIdent("document", long1, long3); got3 == got {
		t.Error("ikkita har xil uzun nom bir xil identifikatorga tushib qoldi")
	}
}

func extractCreateTable(t *testing.T, tables []string, name string) string {
	t.Helper()
	prefix := "CREATE TABLE " + name + " ("
	for _, s := range tables {
		if strings.HasPrefix(s, prefix) {
			return s
		}
	}
	t.Fatalf("jadval topilmadi: %s", name)
	return ""
}
