package apicmd

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/lib/pq"

	"github.com/Debetuz/irmoqdev/internal/appmigrate"
	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// `-apply-ddl` yangi bazada `migrations:` ni ikkala saqlaş turida ham bajaradi (0.60.2 töliq sinovi, 3.1 № 3). Avval
// PostgreSQL'da bajarilmasdi: Savdo'da asosiy taşkilot yaratilmay, u qölda kiritilguniça birorta hujjat ötmasdi.

const migrationTengo = `id := migrate.ensure_catalog("Orgs", "title", "Asosiy", {rate: "12.50", main: true, rank: 3, note: "izoh"})
again := migrate.ensure_catalog("Orgs", "title", "Asosiy")
if id != again { reject("ikkinçi çaqiruv yangi yozuv yaratdi") }
if !is_undefined(migrate.ensure_constant("main_org")) { reject("konstanta böş bölişi kerak") }
migrate.ensure_constant("main_org", id)
migrate.ensure_constant("company", "Şirkat")
if migrate.ensure_constant("company", "Boşqa") != "Şirkat" { reject("kiritilgan konstanta almaştirildi") }
if migrate.fill_null("Register.Stock", "org", id) != 0 { reject("yangi bazada harakat yöq") }
`

func migrationSchema(t *testing.T, script string) string {
	return writeSchema(t, map[string]string{
		"app.yaml": "kind: app\nversion: \"2.0.0\"\nmigrations:\n  - {version: \"2.0.0\", script: migrations/2_0_0.tengo}\n",
		"orgs.yaml": "kind: catalog\nname: Orgs\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: rate, type: decimal, precision: 10, scale: 2, optional: true}\n" +
			"  - {name: main, type: bool}\n  - {name: rank, type: int64, optional: true}\n  - {name: note, type: string, length: 50}\n  - {name: code, type: string, length: 50}\n",
		"constants.yaml": "kind: constants\nconstants:\n  - {name: main_org, type: ref, ref: Catalog.Orgs}\n  - {name: company, type: string, length: 50}\n",
		"stock.yaml": "kind: register\nname: Stock\ntype: balance\ntotals: {enabled: true}\ndimensions:\n  - {name: org, type: ref, ref: Catalog.Orgs, optional: true}\n" +
			"  - {name: code, type: string, length: 20}\nlock_order: [org, code]\nresources:\n  - {name: qty, type: decimal, precision: 15, scale: 3}\n",
		"migrations/2_0_0.tengo": script,
	})
}

// eachBackend - yangi böş SQLite fayli va (IRMOQ_TEST_DATABASE_URL bölsa) böşatilgan PostgreSQL bazasi.
func eachBackend(t *testing.T, fn func(t *testing.T, backend, dsn string, db *sql.DB)) {
	t.Run("sqlite", func(t *testing.T) {
		path := filepath.Join(testutil.TempDir(t), "yangi.db")
		eng, err := sqlite.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer eng.Close()
		fn(t, "sqlite", path, eng.DB())
	})
	t.Run("postgres", func(t *testing.T) {
		dsn := os.Getenv("IRMOQ_TEST_DATABASE_URL")
		if dsn == "" {
			t.Skip("IRMOQ_TEST_DATABASE_URL örnatilmagan")
		}
		db, err := sql.Open("postgres", dsn)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if _, err := db.Exec("DROP SCHEMA public CASCADE; CREATE SCHEMA public;"); err != nil {
			t.Fatal(err)
		}
		fn(t, "postgres", dsn, db)
	})
}

func TestRun_ApplyDDL_RunsMigrations(t *testing.T) {
	ctx := context.Background()
	schema := migrationSchema(t, migrationTengo)
	eachBackend(t, func(t *testing.T, backend, dsn string, db *sql.DB) {
		if err := run(ctx, schema, backend, dsn, "", "uz-Latn", true, "check", ""); err != nil {
			t.Fatal(err)
		}
		var id, title, note, code, mainOrg, company, mark string
		var rate float64
		var main bool
		var rank, version int
		if err := db.QueryRow("SELECT id, title, rate, main, rank, note, code, version FROM catalog_orgs WHERE NOT deleted").
			Scan(&id, &title, &rate, &main, &rank, &note, &code, &version); err != nil {
			t.Fatal(err)
		}
		if title != "Asosiy" || rate != 12.5 || !main || rank != 3 || note != "izoh" || code != "" || version != 1 {
			t.Errorf("maʼlumotnoma: %q %v %v %d %q %q v%d", title, rate, main, rank, note, code, version)
		}
		if err := db.QueryRow("SELECT main_org, company FROM constants").Scan(&mainOrg, &company); err != nil {
			t.Fatal(err)
		}
		if mainOrg != id || company != "Şirkat" {
			t.Errorf("konstantalar: %q (kutilgan %q), %q", mainOrg, id, company)
		}
		if err := db.QueryRow("SELECT value FROM irmoq_settings WHERE key = 'app_migration_2.0.0'").Scan(&mark); err != nil || mark != "1" {
			t.Errorf("migratsiya belgisi: %q, %v", mark, err)
		}
		if err := run(ctx, schema, backend, dsn, "", "uz-Latn", false, "check", ""); err != nil {
			t.Errorf("tayyor baza oçilmadi: %v", err)
		}
	})
}

// Harakatlari bor bazada fill_null: böş ölçov töldiriladi, jamlanma yangi kalit bilan qayta quriladi - ikkala bazada.
func TestMigration_FillNullRebuildsTotals(t *testing.T) {
	ctx := context.Background()
	schema := migrationSchema(t, "migrate.fill_null(\"Register.Stock\", \"org\", migrate.ensure_catalog(\"Orgs\", \"title\", \"Asosiy\"))\n")
	reg, err := metadata.LoadDirs(schema)
	if err != nil {
		t.Fatal(err)
	}
	eachBackend(t, func(t *testing.T, backend, dsn string, db *sql.DB) {
		if err := run(ctx, schema, backend, dsn, "", "uz-Latn", true, "check", ""); err != nil {
			t.Fatal(err)
		}
		// Harakat migratsiyadan oldin yozilgan holat: belgi olib taşlanadi, jamlanmada tashkilotsiz kalit turibdi.
		var eng interface {
			appmigrate.Engine
			SyncTotals(context.Context) error
			CheckTotals(context.Context) ([]storage.TotalsMismatch, error)
		}
		if backend == "sqlite" {
			e, err := sqlite.Open(dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer e.Close()
			if err := e.ConfigureTotals(reg); err != nil {
				t.Fatal(err)
			}
			eng = e
		} else {
			e := postgres.NewEngine(db)
			e.ConfigureTotals(reg)
			eng = e
		}
		const id = "01890000-0000-7000-8000-000000000001"
		for _, q := range []string{
			"INSERT INTO register_stock (id, period, recorder_id, recorder_type, line_no, movement_kind, code, qty, created_at) VALUES ('" + id +
				"', '2026-12-01T00:00:00.000000000Z', '" + id + "', 'Manual', 1, 'receipt', 'A', '5.000', '2026-12-01T00:00:00.000000000Z')",
			"DELETE FROM irmoq_settings WHERE key = 'app_migration_2.0.0'",
		} {
			if _, err := db.Exec(q); err != nil {
				t.Fatal(err)
			}
		}
		if err := eng.SyncTotals(ctx); err != nil {
			t.Fatal(err)
		}
		if p, err := appmigrate.Pending(ctx, eng, reg); err != nil || !p {
			t.Fatalf("migratsiya kutilayotgan bölişi kerak: %v, %v", p, err)
		}
		for i := 0; i < 2; i++ { // ikkinçi marta heç narsa özgarmaydi
			if err := appmigrate.Run(ctx, eng, reg, t.Logf); err != nil {
				t.Fatal(err)
			}
		}
		if err := eng.SyncTotals(ctx); err != nil {
			t.Fatal(err)
		}
		var n int
		if err := db.QueryRow("SELECT count(*) FROM register_stock s JOIN totals_stock t ON t.org = s.org JOIN catalog_orgs o ON o.id = s.org").Scan(&n); err != nil || n != 1 {
			t.Errorf("töldirilgan harakat va jamlanma: %d, %v", n, err)
		}
		if bad, err := eng.CheckTotals(ctx); err != nil || len(bad) != 0 {
			t.Errorf("jamlanma harakatlarga mos emas: %v, %v", bad, err)
		}
	})
}

// Skript xato bersa, undan oldingi yozuvlar ham qolmaydi va sabab körinadi.
func TestRun_ApplyDDL_MigrationErrorRollsBack(t *testing.T) {
	schema := migrationSchema(t, "migrate.ensure_catalog(\"Orgs\", \"title\", \"Yarim\")\nreject(\"qasddan xato\")\n")
	eachBackend(t, func(t *testing.T, backend, dsn string, db *sql.DB) {
		err := run(context.Background(), schema, backend, dsn, "", "uz-Latn", true, "check", "")
		if err == nil || !strings.Contains(err.Error(), "qasddan xato") {
			t.Fatalf("xato kutilgan edi: %v", err)
		}
		// Jadvallar ham qolmaydi (2026-12-28, Codex topilmasi): avval ular saqlanib, keyingi oddiy işga tuşiriş çala bazani
		// jimgina oçardi, -apply-ddl esa "jadval bor" deb yiqilardi.
		var n int
		if err := db.QueryRow("SELECT count(*) FROM catalog_orgs").Scan(&n); err == nil {
			t.Errorf("çala örnatişdan jadval qoldi (%d yozuv)", n)
		}
		if err := run(context.Background(), schema, backend, dsn, "", "uz-Latn", false, "check", ""); err == nil || !strings.Contains(err.Error(), "-apply-ddl") {
			t.Errorf("çala örnatilgan baza oçildi yoki sabab tuşunarsiz: %v", err)
		}
		fixed := migrationSchema(t, "migrate.ensure_catalog(\"Orgs\", \"title\", \"Yarim\")\n")
		for i, applyDDL := range []bool{true, false} { // skript tuzatilgaç örnatiş ötadi, keyin baza oddiy oçiladi
			if err := run(context.Background(), fixed, backend, dsn, "", "uz-Latn", applyDDL, "check", ""); err != nil {
				t.Fatalf("%d-işga tuşiriş: %v", i+1, err)
			}
			if err := db.QueryRow("SELECT count(*) FROM catalog_orgs").Scan(&n); err != nil || n != 1 {
				t.Errorf("%d-işga tuşirişdan keyin yozuvlar: %d, %v", i+1, n, err)
			}
		}
	})
}

// Tayyor bazaga tegilmaydi: takroriy -apply-ddl rad etiladi va heç narsani özgartirmaydi, migratsiya belgisi yöq eski
// baza (masalan 0.60.3 da oçilgan) oddiy işga tuşirişda avvalgidek oçiladi, migratsiya unda öz-özidan bajarilmaydi.
func TestRun_FinishedBaseUntouched(t *testing.T) {
	ctx := context.Background()
	schema := migrationSchema(t, migrationTengo)
	eachBackend(t, func(t *testing.T, backend, dsn string, db *sql.DB) {
		if err := run(ctx, schema, backend, dsn, "", "uz-Latn", true, "check", ""); err != nil {
			t.Fatal(err)
		}
		state := func() (s string) {
			t.Helper()
			var orgs, marks int
			if err := db.QueryRow("SELECT (SELECT count(*) FROM catalog_orgs), (SELECT count(*) FROM irmoq_settings WHERE key LIKE 'app_migration_%')").Scan(&orgs, &marks); err != nil {
				t.Fatal(err)
			}
			return fmt.Sprintf("orgs=%d marks=%d", orgs, marks)
		}
		if err := run(ctx, schema, backend, dsn, "", "uz-Latn", true, "check", ""); err == nil {
			t.Error("tayyor bazada -apply-ddl ötib ketdi")
		}
		if got := state(); got != "orgs=1 marks=1" {
			t.Errorf("takroriy -apply-ddl dan keyin: %s", got)
		}
		if _, err := db.Exec("DELETE FROM irmoq_settings"); err != nil {
			t.Fatal(err)
		}
		if err := run(ctx, schema, backend, dsn, "", "uz-Latn", false, "check", ""); err != nil {
			t.Errorf("belgisiz eski baza oçilmadi: %v", err)
		}
		if got := state(); got != "orgs=1 marks=0" {
			t.Errorf("belgisiz bazani oçişdan keyin: %s", got)
		}
	})
}

// Haqiqiy Savdo: yangi bazada asosiy taşkilot va narx turi tayyor turadi.
func TestRun_ApplyDDL_SavdoInitialRecords(t *testing.T) {
	eachBackend(t, func(t *testing.T, backend, dsn string, db *sql.DB) {
		if err := run(context.Background(), filepath.Join("..", "..", "configs", "savdo"), backend, dsn, "", "uz-Latn", true, "check", ""); err != nil {
			t.Fatal(err)
		}
		var org, price string
		if err := db.QueryRow("SELECT o.title, p.title FROM constants c JOIN catalog_organizations o ON o.id = c.main_organization "+
			"JOIN catalog_pricetypes p ON p.id = c.main_price_type").Scan(&org, &price); err != nil {
			t.Fatal(err)
		}
		if org != "Asosiy taşkilot" || price != "Çakana narx" {
			t.Errorf("boşlang'iç yozuvlar: %q, %q", org, price)
		}
	})
}
