package transfer

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/lib/pq"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Ma'lumot registrlari (id-siz jadvallar: offset-sahifalash) va yarim yo'lda xatoda tozalash.
// To'liq hayot sikli (hujjatlar, provodkalar, jamlanmalar, raqamlar) — api/transfer_integration_test.go.

func testEnv(t *testing.T) (*metadata.SchemaRegistry, *sqlite.Engine, *postgres.Engine, *sql.DB) {
	t.Helper()
	dsn := os.Getenv("IRMOQ_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("IRMOQ_TEST_DATABASE_URL o'rnatilmagan — integratsion test skip qilindi")
	}
	reg, err := metadata.LoadDir(filepath.Join("..", "storage", "postgres", "testdata", "schema"))
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	ctx := context.Background()

	sq, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "src.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	t.Cleanup(func() { _ = sq.Close() })
	ddl, err := sqlite.GenerateDDL(reg)
	if err != nil {
		t.Fatalf("sqlite.GenerateDDL: %v", err)
	}
	if err := sqlite.ApplyDDL(ctx, sq.DB(), ddl.Statements()); err != nil {
		t.Fatalf("sqlite.ApplyDDL: %v", err)
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("postgres ochish: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.ExecContext(ctx, "DROP SCHEMA public CASCADE; CREATE SCHEMA public;"); err != nil {
		t.Fatalf("nishonni tozalab bo'lmadi: %v", err)
	}
	return reg, sq, postgres.NewEngine(db), db
}

func insertRow(t *testing.T, e *sqlite.Engine, table, id string, fields map[string]any) {
	t.Helper()
	if err := e.Insert(context.Background(), storage.Record{Table: table, ID: id, Fields: fields}); err != nil {
		t.Fatalf("Insert %s: %v", table, err)
	}
}

func TestTransfer_InformationRegisters_Paged(t *testing.T) {
	ctx := context.Background()
	reg, sq, pg, _ := testEnv(t)

	items := []string{uuid.NewString(), uuid.NewString(), uuid.NewString()}
	for i, id := range items {
		insertRow(t, sq, postgres.CatalogTable("Items"), id, map[string]any{"code": string(rune('A' + i)), "title": "Tovar " + string(rune('A'+i))})
	}
	day := func(d int) time.Time { return time.Date(2026, 9, d, 8, 30, 0, 0, time.UTC) }
	prices := postgres.InfoRegisterTable("Prices")
	for _, p := range []struct {
		item  string
		day   int
		price string
	}{{items[0], 1, "10.00"}, {items[0], 10, "12.50"}, {items[1], 5, "7.25"}, {items[2], 3, "99999999999999.99"}, {items[2], 20, "0.01"}} {
		insertRow(t, sq, prices, "", map[string]any{"item": p.item, "period": day(p.day), "price": p.price})
	}
	upsert := func(item string) {
		t.Helper()
		// Ombor katalogi ham kerak.
		wh := uuid.NewString()
		insertRow(t, sq, postgres.CatalogTable("Warehouses"), wh, map[string]any{"code": "W" + item[:4], "title": "Ombor"})
		if err := sq.Upsert(ctx, storage.Record{Table: postgres.InfoRegisterTable("ItemDefaultWarehouse"), Fields: map[string]any{"item": item, "warehouse": wh}}, []string{"item"}); err != nil {
			t.Fatalf("Upsert: %v", err)
		}
	}
	upsert(items[0])
	upsert(items[1])

	rep, err := SQLiteToPostgres(ctx, reg, sq, pg, Options{PageSize: 2})
	if err != nil {
		t.Fatalf("SQLiteToPostgres: %v", err)
	}
	counts := map[string]int64{}
	for _, tr := range rep.Tables {
		counts[tr.Table] = tr.Rows
	}
	if counts[prices] != 5 || counts[postgres.InfoRegisterTable("ItemDefaultWarehouse")] != 2 || counts[postgres.CatalogTable("Items")] != 3 {
		t.Fatalf("hisobotdagi qatorlar: %v", counts)
	}

	// Nishonda qiymatlar aniq va davr UTC'da.
	recs, err := pg.Find(ctx, storage.Query{Table: prices, OrderBy: []string{"period"}})
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	if len(recs) != 5 {
		t.Fatalf("nishonda %d qator, 5 kutilgandi", len(recs))
	}
	seen := map[string]bool{}
	for _, r := range recs {
		seen[r.Fields["price"].(string)] = true
	}
	for _, want := range []string{"10.00", "12.50", "7.25", "99999999999999.99", "0.01"} {
		if !seen[want] {
			t.Errorf("narx %s nishonda yo'q: %v", want, seen)
		}
	}
	got := recs[0].Fields["period"].(time.Time)
	if got.Location() != time.UTC {
		t.Errorf("davr UTC'da emas: %v", got.Location())
	}
}

func TestTransfer_FailureLeavesTargetEmpty(t *testing.T) {
	ctx := context.Background()
	reg, sq, pg, db := testEnv(t)

	// Manbada yetim havola (FK tekshiruvi o'chirilgan ulanishda) — nishonda FK qo'shishda yiqiladi.
	conn, err := sq.DB().Conn(ctx)
	if err != nil {
		t.Fatalf("Conn: %v", err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys = OFF"); err != nil {
		t.Fatalf("PRAGMA: %v", err)
	}
	if _, err := conn.ExecContext(ctx, "INSERT INTO info_prices (item, period, price, created_at) VALUES (?, ?, ?, ?)",
		uuid.NewString(), "2026-09-01T00:00:00Z", "1.00", "2026-09-01T00:00:00Z"); err != nil {
		t.Fatalf("yetim qator: %v", err)
	}

	_, err = SQLiteToPostgres(ctx, reg, sq, pg, Options{})
	if err == nil || !strings.Contains(err.Error(), "FK") {
		t.Fatalf("FK xatosi kutilgandi: %v", err)
	}
	var n int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public'").Scan(&n); err != nil {
		t.Fatalf("jadvallarni sanash: %v", err)
	}
	if n != 0 {
		t.Errorf("xatodan keyin nishonda %d ta jadval qolgan (0 kutilgandi)", n)
	}
}
