package standalone

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// P9 (2026-12-02): Konfiguratsiya ma'lumot migratsiyasi (`app.yaml` `migrations:`).
// Eski bazada `Register.Stock` `org` o'lchovisiz bo'lgan; v2 da `Organizations` va
// `org` o'lchovi qo'shiladi, migratsiya skripti barcha eski qatorlarga asosiy tashkilotni yozadi.
func TestRun_AppDataMigration_P9(t *testing.T) {
	dbPath := filepath.Join(testutil.TempDir(t), "p9.db")

	v1 := fstest.MapFS{
		"app.yaml": &fstest.MapFile{Data: []byte("kind: app\nversion: \"1.0.0\"\nsynonyms: {ru: \"Тест\"}\n")},
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte(
			"kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 100\n")},
		"registers/stock.yaml": &fstest.MapFile{Data: []byte(
			"kind: register\nname: Stock\ntype: balance\ndimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\n" +
				"lock_order: [item]\ntotals:\n  enabled: false\nresources:\n  - name: quantity\n    type: decimal\n    precision: 18\n    scale: 3\n")},
	}
	_, stop := startApp(t, v1, dbPath)
	// V1 bazasiga to'g'ridan-to'g'ri bitta tovar va registr harakati yozamiz
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	eng, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	itemID := uuid.Must(uuid.NewV7()).String()
	recID := uuid.Must(uuid.NewV7()).String()
	if _, err := eng.DB().ExecContext(ctx, `INSERT INTO "catalog_items" (id, deleted, created_at, updated_at, title) VALUES (?, 0, '2026-12-01T00:00:00.000000000Z', '2026-12-01T00:00:00.000000000Z', 'Un')`, itemID); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.DB().ExecContext(ctx,
		`INSERT INTO "register_stock" (id, period, recorder_id, recorder_type, line_no, movement_kind, item, quantity, created_at) VALUES (?, '2026-12-01T00:00:00.000000000Z', ?, 'Manual', 1, 'receipt', ?, '5.000', '2026-12-01T00:00:00.000000000Z')`,
		uuid.Must(uuid.NewV7()).String(), recID, itemID); err != nil {
		t.Fatal(err)
	}
	_ = eng.Close()

	// V2: Organizations + org o'lchovi + 2.0.0 migratsiya skripti
	v2 := fstest.MapFS{
		"app.yaml": &fstest.MapFile{Data: []byte(
			"kind: app\nversion: \"2.0.0\"\nsynonyms: {ru: \"Тест\"}\nmigrations:\n  - version: \"2.0.0\"\n    script: migrations/2_0_0.tengo\n")},
		"catalogs/items.yaml": v1["catalogs/items.yaml"],
		"catalogs/organizations.yaml": &fstest.MapFile{Data: []byte(
			"kind: catalog\nname: Organizations\nattributes:\n  - name: title\n    type: string\n    length: 100\n")},
		"registers/stock.yaml": &fstest.MapFile{Data: []byte(
			"kind: register\nname: Stock\ntype: balance\ndimensions:\n  - name: org\n    type: ref\n    ref: Catalog.Organizations\n  - name: item\n    type: ref\n    ref: Catalog.Items\n" +
				"lock_order: [org, item]\ntotals:\n  enabled: false\nresources:\n  - name: quantity\n    type: decimal\n    precision: 18\n    scale: 3\n")},
		"migrations/2_0_0.tengo": &fstest.MapFile{Data: []byte(
			"orgID := migrate.ensure_catalog(\"Organizations\", \"title\", \"Asosiy tashkilot\")\n" +
				"migrate.fill_null(\"Register.Stock\", \"org\", orgID)\n")},
	}

	_, stop2 := startApp(t, v2, dbPath)
	if err := stop2(); err != nil {
		t.Fatal(err)
	}

	eng2, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = eng2.Close() }()

	var orgTitle, gotOrg string
	if err := eng2.DB().QueryRowContext(ctx, `SELECT id, title FROM "catalog_organizations" WHERE deleted = 0 LIMIT 1`).Scan(&gotOrg, &orgTitle); err != nil {
		t.Fatalf("Organizations o'qilmadi: %v", err)
	}
	if orgTitle != "Asosiy tashkilot" {
		t.Fatalf("orgTitle: olindi %q", orgTitle)
	}
	var stockOrg string
	if err := eng2.DB().QueryRowContext(ctx, `SELECT COALESCE(org, '') FROM "register_stock" LIMIT 1`).Scan(&stockOrg); err != nil {
		t.Fatalf("register_stock.org o'qilmadi: %v", err)
	}
	if stockOrg != gotOrg {
		t.Fatalf("stock.org: olindi %q, kutilgan %q", stockOrg, gotOrg)
	}

	// Xato beruvchi migratsiya tranzaksiyani bekor qilishi kerak
	v3Fail := fstest.MapFS{
		"app.yaml": &fstest.MapFile{Data: []byte(
			"kind: app\nversion: \"3.0.0\"\nsynonyms: {ru: \"Тест\"}\nmigrations:\n  - version: \"2.0.0\"\n    script: migrations/2_0_0.tengo\n  - version: \"3.0.0\"\n    script: migrations/3_0_0.tengo\n")},
		"catalogs/items.yaml":         v2["catalogs/items.yaml"],
		"catalogs/organizations.yaml": v2["catalogs/organizations.yaml"],
		"registers/stock.yaml":        v2["registers/stock.yaml"],
		"migrations/2_0_0.tengo":      v2["migrations/2_0_0.tengo"],
		"migrations/3_0_0.tengo":      &fstest.MapFile{Data: []byte(`reject("qasddan xato")`)},
	}
	ctxRun, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err = Run(ctxRun, v3Fail, Options{Addr: "127.0.0.1:0", DBPath: dbPath})
	if err == nil || !strings.Contains(err.Error(), "qasddan xato") {
		t.Fatalf("xato kutilgan edi, olindi: %v", err)
	}
}

// P9 + jamlanma (2026-12-06, ko'rib chiqishda topilgan): o'lchov qo'shilgan registrda totals yoqilgan bo'lsa,
// migratsiyadan keyin jamlanma yangi o'lchov bilan qayta qurilishi kerak (eski kalitli jadval qolmasin),
// structural indeks ham yangi o'lchovni o'z ichiga olishi kerak.
func TestRun_AppDataMigration_P9_Totals(t *testing.T) {
	dbPath := filepath.Join(testutil.TempDir(t), "p9t.db")
	stock := func(dims, lock string) []byte {
		return []byte("kind: register\nname: Stock\ntype: balance\ndimensions:\n" + dims + "lock_order: [" + lock + "]\ntotals:\n  enabled: true\n" +
			"resources:\n  - name: quantity\n    type: decimal\n    precision: 18\n    scale: 3\n")
	}
	itemDim := "  - name: item\n    type: ref\n    ref: Catalog.Items\n"
	items := &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 100\n")}
	v1 := fstest.MapFS{
		"app.yaml":             &fstest.MapFile{Data: []byte("kind: app\nversion: \"1.0.0\"\n")},
		"catalogs/items.yaml":  items,
		"registers/stock.yaml": &fstest.MapFile{Data: stock(itemDim, "item")},
	}
	_, stop := startApp(t, v1, dbPath)
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	eng, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	itemID := uuid.Must(uuid.NewV7()).String()
	if _, err := eng.DB().ExecContext(ctx, `INSERT INTO "catalog_items" (id, deleted, created_at, updated_at, title) VALUES (?, 0, '2026-12-01T00:00:00.000000000Z', '2026-12-01T00:00:00.000000000Z', 'Un')`, itemID); err != nil {
		t.Fatal(err)
	}
	for i, q := range []string{"5.000", "2.000"} {
		if _, err := eng.DB().ExecContext(ctx,
			`INSERT INTO "register_stock" (id, period, recorder_id, recorder_type, line_no, movement_kind, item, quantity, created_at) VALUES (?, '2026-12-01T00:00:00.000000000Z', ?, 'Manual', ?, 'receipt', ?, ?, '2026-12-01T00:00:00.000000000Z')`,
			uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String(), i+1, itemID, q); err != nil {
			t.Fatal(err)
		}
	}
	_ = eng.Close()
	// Jamlanma eski kalit (item, month) bilan to'ldiriladi.
	_, stop = startApp(t, v1, dbPath)
	if err := stop(); err != nil {
		t.Fatal(err)
	}

	v2 := fstest.MapFS{
		"app.yaml":            &fstest.MapFile{Data: []byte("kind: app\nversion: \"2.0.0\"\nmigrations:\n  - version: \"2.0.0\"\n    script: migrations/2_0_0.tengo\n")},
		"catalogs/items.yaml": items,
		"catalogs/organizations.yaml": &fstest.MapFile{Data: []byte(
			"kind: catalog\nname: Organizations\nattributes:\n  - name: title\n    type: string\n    length: 100\n")},
		"registers/stock.yaml": &fstest.MapFile{Data: stock("  - name: org\n    type: ref\n    ref: Catalog.Organizations\n"+itemDim, "org, item")},
		"migrations/2_0_0.tengo": &fstest.MapFile{Data: []byte(
			"orgID := migrate.ensure_catalog(\"Organizations\", \"title\", \"Asosiy\")\nmigrate.fill_null(\"Register.Stock\", \"org\", orgID)\n")},
	}
	_, stop = startApp(t, v2, dbPath)
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	eng2, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = eng2.Close() }()
	var org, qty string
	var n int
	if err := eng2.DB().QueryRowContext(ctx, `SELECT COUNT(*), MAX(COALESCE(org, '')), MAX(quantity) FROM "totals_stock"`).Scan(&n, &org, &qty); err != nil {
		t.Fatalf("totals_stock: %v", err)
	}
	if n != 1 || org == "" || qty != "7.000" {
		t.Fatalf("jamlanma qayta qurilmadi: qatorlar=%d org=%q qty=%q", n, org, qty)
	}
	var pk string
	if err := eng2.DB().QueryRowContext(ctx, `SELECT sql FROM sqlite_master WHERE name = 'totals_stock'`).Scan(&pk); err != nil || !strings.Contains(pk, "PRIMARY KEY (org, item, month)") {
		t.Fatalf("totals_stock kaliti yangilanmadi: %v %s", err, pk)
	}
}
