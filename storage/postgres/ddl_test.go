package postgres

import (
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

func mustLoadDDLTestdata(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadDir("testdata/schema")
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
		"subconto_dt JSONB",
		"subconto_ct JSONB",
		"USING GIN (subconto_dt",
		"debit_account UUID NOT NULL",
		"credit_account UUID NOT NULL",
		// §12.2 — type: enum -> VARCHAR + CHECK IN (...).
		"quality VARCHAR(7)",
		"CHECK (quality IN ('New', 'Damaged'))",
		// §10.1 — Document.States -> implicit `state` ustuni, birinchi holat DEFAULT.
		"state VARCHAR(9) NOT NULL DEFAULT 'Draft'",
		"CHECK (state IN ('Draft', 'Confirmed'))",
	}
	for _, want := range mustContain {
		if !strings.Contains(all, want) {
			t.Errorf("DDL ichida %q yo'q.\nDDL:\n%s", want, all)
		}
	}

	// Register va Ledger jadvallarida ATAYLAB active/updated_at ustuni
	// bo'lmasligi kerak (Append-Only, Sync Decision Log).
	for _, tbl := range []string{"register_stock", "ledger_journalentry"} {
		create := extractCreateTable(t, ddl.CreateTables, tbl)
		if strings.Contains(create, "updated_at") {
			t.Errorf("%s: append-only jadvalda updated_at bo'lmasligi kerak", tbl)
		}
		if strings.Contains(strings.ToLower(create), "active boolean") {
			t.Errorf("%s: append-only jadvalda active/toggle ustuni bo'lmasligi kerak", tbl)
		}
	}

	// FK'lar CREATE TABLE'lardan KEYIN, ALTER TABLE sifatida kelishi kerak
	// (forward/aylanma referensiyalarni tabiiy hal qilish uchun).
	if len(ddl.AddForeignKeys) == 0 {
		t.Fatal("FK cheklovlari umuman generatsiya qilinmadi")
	}
	for _, fk := range ddl.AddForeignKeys {
		if !strings.HasPrefix(fk, "ALTER TABLE") {
			t.Errorf("FK bayonoti ALTER TABLE bilan boshlanishi kerak: %q", fk)
		}
	}

	// Statements() tartibi: avval CREATE TABLE, keyin INDEX, keyin FK.
	stmts := ddl.Statements()
	firstFKIdx, firstTableIdx := -1, -1
	for i, s := range stmts {
		if strings.HasPrefix(s, "CREATE TABLE") && firstTableIdx == -1 {
			firstTableIdx = i
		}
		if strings.HasPrefix(s, "ALTER TABLE") && firstFKIdx == -1 {
			firstFKIdx = i
		}
	}
	if firstFKIdx != -1 && firstFKIdx < firstTableIdx {
		t.Error("FK CREATE TABLE'dan oldin kelmasligi kerak")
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

func TestSafeIdent_TruncatesLongNames(t *testing.T) {
	long1 := strings.Repeat("a", 48)
	long2 := strings.Repeat("b", 48)
	got := safeIdent("document", long1, long2)
	if len(got) > maxPgIdent {
		t.Fatalf("safeIdent uzunligi = %d, ruxsat: %d", len(got), maxPgIdent)
	}
	// Deterministik: bir xil kirish -> bir xil chiqish.
	if got2 := safeIdent("document", long1, long2); got != got2 {
		t.Error("safeIdent deterministik emas")
	}
	// Har xil kirish -> har xil (kolliziyasiz) chiqish.
	long3 := strings.Repeat("c", 48)
	if got3 := safeIdent("document", long1, long3); got3 == got {
		t.Error("ikkita har xil uzun nom bir xil identifikatorga tushib qoldi")
	}
}

func TestSafeIdent_ShortNamesUnchanged(t *testing.T) {
	got := CatalogTable("Items")
	if got != "catalog_items" {
		t.Errorf("CatalogTable(Items) = %q, kutilgani catalog_items", got)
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
