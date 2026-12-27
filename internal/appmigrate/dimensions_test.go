package appmigrate

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	_ "github.com/lib/pq"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

type totalsEngine interface {
	Engine
	SyncTotals(context.Context) error
	CheckTotals(context.Context) ([]storage.TotalsMismatch, error)
}

// dimSchema - Stock registri: item va (berilsa) yangi ölçovlar; script böş bölmasa 2.0.0 maʼlumot migratsiyasi bor.
func dimSchema(t *testing.T, totals bool, newDims, lock, script string) *metadata.SchemaRegistry {
	t.Helper()
	files := fstest.MapFS{
		"app.yaml":            {Data: []byte("kind: app\nversion: \"1.0.0\"\n")},
		"catalogs/items.yaml": {Data: []byte("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n")},
		"registers/stock.yaml": {Data: []byte(fmt.Sprintf("kind: register\nname: Stock\ntype: balance\ndimensions:\n  - {name: item, type: string, length: 20}\n%slock_order: [%s]\n"+
			"totals: {enabled: %v}\nresources:\n  - {name: qty, type: decimal, precision: 18, scale: 3}\n", newDims, lock, totals))},
	}
	if script != "" {
		files["app.yaml"] = &fstest.MapFile{Data: []byte("kind: app\nversion: \"2.0.0\"\nmigrations:\n  - {version: \"2.0.0\", script: migrations/m.tengo}\n")}
		files["migrations/m.tengo"] = &fstest.MapFile{Data: []byte(script)}
	}
	reg, err := metadata.LoadFS(files, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

// eachBase - eski sxemadagi baza: bitta tovarning may qoldig'i 10, jamlanma eski kalit bilan. migrate - tuzilmani yangi
// sxemaga keltiradi (faqat ustun qöşadi, dasturdagidek).
func eachBase(t *testing.T, old *metadata.SchemaRegistry, rows int, run func(t *testing.T, e totalsEngine, migrate func(*metadata.SchemaRegistry))) {
	t.Helper()
	ctx := context.Background()
	seed := func(t *testing.T, e totalsEngine) {
		t.Helper()
		const id = "01890000-0000-7000-8000-00000000000"
		for i := 1; i <= rows; i++ {
			if _, err := e.DB().Exec(fmt.Sprintf("INSERT INTO register_stock (id, period, recorder_id, recorder_type, line_no, movement_kind, item, qty, created_at) VALUES ('%s%d', "+
				"'2026-05-01T00:00:00.000000000Z', '%s1', 'Manual', %d, 'receipt', 'A', '5.000', '2026-05-01T00:00:00.000000000Z')", id, i, id, i)); err != nil {
				t.Fatal(err)
			}
		}
		if err := e.SyncTotals(ctx); err != nil {
			t.Fatal(err)
		}
	}
	must := func(t *testing.T, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Run("sqlite", func(t *testing.T) {
		e, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "d.db"))
		must(t, err)
		defer e.Close()
		ddl, err := sqlite.GenerateDDL(old)
		must(t, err)
		must(t, sqlite.ApplyDDL(ctx, e.DB(), ddl.Statements()))
		must(t, e.ConfigureTotals(old))
		seed(t, e)
		run(t, e, func(reg *metadata.SchemaRegistry) {
			_, err := sqlite.MigrateSchema(ctx, e, reg, false)
			must(t, err)
			must(t, e.ConfigureTotals(reg))
		})
	})
	t.Run("postgres", func(t *testing.T) {
		dsn := os.Getenv("IRMOQ_TEST_DATABASE_URL")
		if dsn == "" {
			t.Skip("IRMOQ_TEST_DATABASE_URL örnatilmagan")
		}
		db, err := sql.Open("postgres", dsn)
		must(t, err)
		defer db.Close()
		_, err = db.Exec("DROP SCHEMA public CASCADE; CREATE SCHEMA public;")
		must(t, err)
		ddl, err := postgres.GenerateDDL(old)
		must(t, err)
		must(t, postgres.ApplyDDL(ctx, db, ddl.Statements()))
		e := postgres.NewEngine(db)
		e.ConfigureTotals(old)
		seed(t, e)
		run(t, e, func(reg *metadata.SchemaRegistry) {
			_, err := postgres.MigrateSchema(ctx, db, reg, false)
			must(t, err)
			e.ConfigureTotals(reg)
		})
	})
}

func mark(t *testing.T, e Engine) string {
	t.Helper()
	v, _, err := e.Setting(context.Background(), migrationSettingPrefix+"2.0.0")
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// Aloqasiz migratsiya (ölçovni töldirmaydi) yangi ölçovni qabul qildirmaydi: xato qaysi registr va ölçov ekanini aytadi,
// migratsiya bajarilgan deb belgilanmaydi. Töldiradigan migratsiya bilan esa ötadi va jamlanma yangi kalitda.
func TestRun_NewDimensionMustBeFilled(t *testing.T) {
	const unrelated = `migrate.ensure_catalog("Items", "title", "Non")` + "\n"
	const warehouse = "  - {name: warehouse, type: string, length: 20}\n"
	ctx := context.Background()
	for _, totals := range []bool{false, true} {
		t.Run(fmt.Sprintf("totals=%v", totals), func(t *testing.T) {
			eachBase(t, dimSchema(t, totals, "", "item", ""), 2, func(t *testing.T, e totalsEngine, migrate func(*metadata.SchemaRegistry)) {
				bad := dimSchema(t, totals, warehouse, "item, warehouse", unrelated)
				migrate(bad)
				err := Run(ctx, e, bad, t.Logf)
				if err == nil || !strings.Contains(err.Error(), "Register.Stock") || !strings.Contains(err.Error(), "warehouse") {
					t.Errorf("töldirilmagan ölçov rad etilişi kerak: %v", err)
				}
				if m := mark(t, e); m != "" {
					t.Errorf("migratsiya bajarilgan deb belgilandi: %q", m)
				}
				var n int
				if err := e.DB().QueryRow("SELECT COUNT(*) FROM catalog_items").Scan(&n); err != nil || n != 0 {
					t.Errorf("rad etilgan migratsiya yozuvi qoldi: %d %v", n, err)
				}

				good := dimSchema(t, totals, warehouse, "item, warehouse", unrelated+`migrate.fill_null("Register.Stock", "warehouse", "W1")`+"\n")
				if err := Run(ctx, e, good, t.Logf); err != nil {
					t.Fatal(err)
				}
				if err := e.SyncTotals(ctx); err != nil {
					t.Fatal(err)
				}
				if bad, err := e.CheckTotals(ctx); err != nil || len(bad) != 0 || mark(t, e) != "1" {
					t.Errorf("jamlanma: %v %v, belgi %q", bad, err, mark(t, e))
				}
				if totals {
					if err := e.DB().QueryRow("SELECT COUNT(*) FROM totals_stock WHERE warehouse = 'W1'").Scan(&n); err != nil || n != 1 {
						t.Errorf("jamlanma kaliti: %d %v", n, err)
					}
				}
			})
		})
	}
}

// Eski harakati yöq registr yoki ixtiyoriy ölçov: töldirişga hojat yöq, lekin jamlanma kaliti baribir yangilanadi -
// keyin yangi ölçov bilan yozilgan harakat eski kalit bilan toqnaşmaydi.
func TestRun_NewDimensionRebuildsTotalsKey(t *testing.T) {
	const unrelated = `migrate.ensure_catalog("Items", "title", "Non")` + "\n"
	ctx := context.Background()
	for name, c := range map[string]struct {
		dim  string
		rows int
	}{
		"harakatsiz":       {"{name: warehouse, type: string, length: 20}", 0},
		"ixtiyoriy matn":   {"{name: warehouse, type: string, length: 20, optional: true}", 2},
		"ixtiyoriy havola": {"{name: warehouse, type: ref, ref: Catalog.Items, optional: true}", 2},
	} {
		t.Run(name, func(t *testing.T) {
			eachBase(t, dimSchema(t, true, "", "item", ""), c.rows, func(t *testing.T, e totalsEngine, migrate func(*metadata.SchemaRegistry)) {
				reg := dimSchema(t, true, "  - "+c.dim+"\n", "item, warehouse", unrelated)
				migrate(reg)
				if err := Run(ctx, e, reg, t.Logf); err != nil {
					t.Fatal(err)
				}
				if err := e.SyncTotals(ctx); err != nil {
					t.Fatal(err)
				}
				var item string
				if err := e.DB().QueryRow("SELECT id FROM catalog_items").Scan(&item); err != nil {
					t.Fatal(err)
				}
				store := e.(storage.Engine)
				tx, err := store.BeginTx(ctx)
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = tx.Rollback(ctx) }()
				const id = "01890000-0000-7000-8000-000000000009"
				rec := storage.Record{Table: "register_stock", ID: id, Fields: map[string]any{"period": time.Date(2026, 5, 2, 0, 0, 0, 0, time.UTC), "recorder_id": id,
					"recorder_type": "Manual", "line_no": int64(1), "movement_kind": "receipt", "item": "A", "warehouse": item, "qty": "2.000"}}
				if strings.Contains(c.dim, "string") {
					rec.Fields["warehouse"] = "W2"
				}
				if err := tx.BulkInsert(ctx, "register_stock", []storage.Record{rec}); err != nil {
					t.Fatalf("yangi ölçovli kirim: %v", err)
				}
				if err := tx.Commit(ctx); err != nil {
					t.Fatal(err)
				}
				rows, err := store.ListBalances(ctx, storage.ListBalancesQuery{Register: "Stock", Dimensions: []string{"item", "warehouse"}, Resources: []string{"qty"}})
				want := 1
				if c.rows > 0 {
					want = 2
				}
				if bad, cerr := e.CheckTotals(ctx); err != nil || cerr != nil || len(rows) != want || len(bad) != 0 {
					t.Errorf("qoldiqlar %+v %v, jamlanma farqi %v %v", rows, err, bad, cerr)
				}
			})
		})
	}
}
