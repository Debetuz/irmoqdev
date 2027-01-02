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

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

const valueRef = "01890000-0000-7000-8000-0000000000ab"

func valueSchema(t *testing.T, version, script string) *metadata.SchemaRegistry {
	t.Helper()
	vat, note := "  - {name: vat, type: bool}\n", "  - {name: note, type: string, length: 50, optional: true}\n"
	if script == "" {
		vat, note = "", ""
	}
	files := fstest.MapFS{
		"app.yaml": {Data: []byte("kind: app\nversion: \"1.0.0\"\n")},
		"catalogs/items.yaml": {Data: []byte("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n" + vat +
			"  - {name: rate, type: decimal, precision: 10, scale: 2, optional: true}\n  - {name: rank, type: int64, optional: true}\n" +
			"  - {name: since, type: timestamp, optional: true}\n  - {name: parent_item, type: ref, ref: Catalog.Items, optional: true}\n" + note)},
	}
	if script != "" {
		files["app.yaml"] = &fstest.MapFile{Data: []byte("kind: app\nversion: \"" + version + "\"\nmigrations:\n  - {version: \"" + version + "\", script: migrations/m.tengo}\n")}
		files["migrations/m.tengo"] = &fstest.MapFile{Data: []byte(script)}
	}
	reg, err := metadata.LoadFS(files, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

// eachValueBase - bitta element bor baza: title'dan boşqa maydonlari böş, vat va note ustuni keyin qöşilgan (eski yozuvda NULL,
// dastur tuzilmani yangilaganda ham şunday).
func eachValueBase(t *testing.T, fn func(t *testing.T, e interface {
	Engine
	storage.Engine
})) {
	t.Helper()
	reg := valueSchema(t, "", "")
	seed := func(t *testing.T, db *sql.DB) {
		t.Helper()
		if _, err := db.Exec("INSERT INTO catalog_items (id, title, created_at, updated_at) VALUES ('" + valueRef + "', 'A', '2026-05-01T00:00:00.000000000Z', '2026-05-01T00:00:00.000000000Z')"); err != nil {
			t.Fatal(err)
		}
		for _, col := range []string{"vat BOOLEAN", "note TEXT"} {
			if _, err := db.Exec("ALTER TABLE catalog_items ADD COLUMN " + col); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Run("sqlite", func(t *testing.T) {
		e, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "v.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer e.Close()
		if _, err := Install(context.Background(), e, reg, t.Logf); err != nil {
			t.Fatal(err)
		}
		seed(t, e.DB())
		fn(t, e)
	})
	t.Run("postgres", func(t *testing.T) {
		dsn := os.Getenv("IRMOQ_TEST_DATABASE_URL")
		if dsn == "" {
			t.Skip("IRMOQ_TEST_DATABASE_URL örnatilmagan")
		}
		e, err := postgres.Open(dsn)
		if err != nil {
			t.Fatal(err)
		}
		defer e.Close()
		if _, err := e.DB().Exec("DROP SCHEMA public CASCADE; CREATE SCHEMA public;"); err != nil {
			t.Fatal(err)
		}
		if _, err := Install(context.Background(), e, reg, t.Logf); err != nil {
			t.Fatal(err)
		}
		seed(t, e.DB())
		fn(t, e)
	})
}

// Migratsiya yozgan qiymat oddiy yoziş yöli bergan körinişda saqlanadi (2026-12-28, Codex topilmasi): avval fill_null hamma
// turni matnga aylantirardi, SQLite'da mantiqiy maydonga "true" matni tuşib, yozuv öqilmay qolardi.
func TestMigration_ValuesByColumnType(t *testing.T) {
	ctx := context.Background()
	read := func(t *testing.T, e storage.Engine, where ...storage.Condition) string {
		t.Helper()
		rows, err := e.Find(ctx, storage.Query{Table: "catalog_items", Where: where})
		if err != nil {
			t.Fatalf("yozuv öqilmadi: %v", err)
		}
		if len(rows) != 1 {
			t.Fatalf("1 ta yozuv kutilgan: %+v", rows)
		}
		f := rows[0].Fields
		return fmt.Sprintf("%T %v|%v|%T %v|%v|%v|%v", f["vat"], f["vat"], f["rate"], f["rank"], f["rank"], f["since"], f["parent_item"], f["note"])
	}
	const want = "bool true|12.50|int64 7|2026-05-01 05:00:00 +0000 UTC|" + valueRef + "|true"

	t.Run("fill_null", func(t *testing.T) {
		eachValueBase(t, func(t *testing.T, e interface {
			Engine
			storage.Engine
		}) {
			var b strings.Builder
			for _, c := range [][2]string{{"vat", "true"}, {"rate", `"12.5"`}, {"rank", "7"}, {"since", `"2026-05-01T10:00:00+05:00"`},
				{"parent_item", `"` + strings.ToUpper(valueRef) + `"`}, {"note", "true"}} {
				fmt.Fprintf(&b, "if migrate.fill_null(\"Catalog.Items\", %q, %s) != 1 { reject(%q) }\n", c[0], c[1], c[0])
			}
			if err := Run(ctx, e, valueSchema(t, "2.0.0", b.String()), t.Logf); err != nil {
				t.Fatal(err)
			}
			if got := read(t, e); got != want {
				t.Errorf("olindi  %s\nkutilgan %s", got, want)
			}
			read(t, e, storage.Condition{Column: "vat", Op: storage.OpEq, Value: true}) // filtr ham topadi
		})
	})
	t.Run("ensure_catalog", func(t *testing.T) {
		eachValueBase(t, func(t *testing.T, e interface {
			Engine
			storage.Engine
		}) {
			attrs := `{vat: true, rate: "12.5", rank: 7, since: "2026-05-01T10:00:00+05:00", parent_item: "` + strings.ToUpper(valueRef) + `", note: "true"}`
			script := `a := migrate.ensure_catalog("Items", "title", "B", ` + attrs + `)
if migrate.ensure_catalog("Items", "rate", "12.5") != a { reject("kasr böyiça topilmadi") }
if migrate.ensure_catalog("Items", "vat", true) != a { reject("mantiqiy qiymat böyiça topilmadi") }
if migrate.ensure_catalog("Items", "parent_item", "` + strings.ToUpper(valueRef) + `") != a { reject("havola böyiça topilmadi") }
`
			if err := Run(ctx, e, valueSchema(t, "2.0.0", script), t.Logf); err != nil {
				t.Fatal(err)
			}
			if got := read(t, e, storage.Condition{Column: "title", Op: storage.OpEq, Value: "B"}); got != want {
				t.Errorf("olindi  %s\nkutilgan %s", got, want)
			}
			// Faqat migratsiya qöşgan yozuv belgilanadi: almaşuvga ulanayotgan yangi kompyuterda şunday yozuvlar serverniki bilan almaşadi.
			recs, err := e.Find(ctx, storage.Query{Table: postgres.CatalogTable("Items")})
			if err != nil || len(recs) < 2 {
				t.Fatalf("yozuvlar: %d %v", len(recs), err)
			}
			for _, r := range recs {
				mark, _, err := e.(storage.SettingsStore).Setting(ctx, storage.StarterKey("Items", r.ID))
				if err != nil || (mark != "") != (r.Fields["title"] == "B") || mark != "" && r.Fields["version"] != int64(1) {
					t.Errorf("%v: belgi %q, versiya %v, %v", r.Fields["title"], mark, r.Fields["version"], err)
				}
			}
		})
	})
	t.Run("notöğri qiymat", func(t *testing.T) {
		eachValueBase(t, func(t *testing.T, e interface {
			Engine
			storage.Engine
		}) {
			for col, v := range map[string]string{"vat": `"ha"`, "rate": `"abc"`, "rank": `"7.5"`, "since": `"kecha"`, "parent_item": `"A"`} {
				err := Run(ctx, e, valueSchema(t, "2.0.0", fmt.Sprintf("migrate.fill_null(\"Catalog.Items\", %q, %s)\n", col, v)), t.Logf)
				if err == nil || !strings.Contains(err.Error(), col) {
					t.Errorf("%s = %s: maydon nomi bilan xato kutilgan: %v", col, v, err)
				}
			}
			for _, v := range []string{"urn:uuid:" + valueRef, "(" + valueRef + ")"} {
				err := Run(ctx, e, valueSchema(t, "2.0.0", fmt.Sprintf("migrate.fill_null(\"Catalog.Items\", \"parent_item\", %q)\n", v)), t.Logf)
				if err == nil || !strings.Contains(err.Error(), "UUID") {
					t.Errorf("%s: kutilgan yozuv aytilgan xato kerak: %v", v, err)
				}
			}
			if err := Run(ctx, e, valueSchema(t, "2.0.0", "migrate.fill_null(\"Catalog.Items\", \"rate\", \"123456789.00\")\n"), t.Logf); err == nil {
				t.Error("sig'imdan katta kasr qabul qilindi")
			}
			for _, script := range []string{`migrate.fill_null("Catalog.Items", "parent_item", " ")`, `migrate.fill_null("Catalog.Items", "note", "")`,
				`migrate.ensure_catalog("Items", "title", undefined)`} {
				if err := Run(ctx, e, valueSchema(t, "2.0.0", script+"\n"), t.Logf); err == nil {
					t.Errorf("böş qiymat qabul qilindi: %s", script)
				}
			}
		})
	})
}
