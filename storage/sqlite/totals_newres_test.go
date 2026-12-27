package sqlite

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Jamlanmali registrga YANGI RESURS qo'shilgach (konfiguratsiyaning yangi relizi, 2026-12-19): migratsiya
// `totals_<Nom>` ga ustun qo'shadi, mavjud qatorlarda u NULL bo'lib qoladi. Shu kalit va oyga yozish ham,
// eski hujjatni bekor qilish ham ishlashi kerak: NULL - nol (eski harakatlarda bu resurs yo'q). Avval ikkalasi
// ham "kutilmagan qiymat turi <nil>" xatosi bilan to'xtardi.
func TestSQLite_Totals_ResourceAddedLater(t *testing.T) {
	ctx := context.Background()
	reg := mustLoadDDLTestdata(t)
	if rs := reg.Registers["Stock"].Resources; len(rs) != 2 || rs[0].Name != "quantity" || rs[1].Name != "amount" {
		t.Fatalf("test sxemasi o'zgargan: Stock resurslari %v", rs)
	}
	// Eski reliz: Stock registrida faqat `quantity`.
	old := *reg
	old.Registers = map[string]*metadata.RegisterDef{}
	for n, r := range reg.Registers {
		cp := *r
		if n == "Stock" {
			cp.Resources = cp.Resources[:1]
		}
		old.Registers[n] = &cp
	}
	path := filepath.Join(testutil.TempDir(t), "newres.db")
	e1, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ddl, err := GenerateDDL(&old)
	if err != nil {
		t.Fatal(err)
	}
	if err := ApplyDDL(ctx, e1.DB(), ddl.Statements()); err != nil {
		t.Fatal(err)
	}
	if err := e1.ConfigureTotals(&old); err != nil {
		t.Fatal(err)
	}
	wh, p1, p2 := newUUID(), newUUID(), newUUID()
	seedCatalogRow(t, ctx, e1, "Warehouses", wh, map[string]any{"code": "WH1", "title": "Ombor"})
	seedCatalogRow(t, ctx, e1, "Items", p1, map[string]any{"code": "P1", "title": "Birinchi"})
	seedCatalogRow(t, ctx, e1, "Items", p2, map[string]any{"code": "P2", "title": "Ikkinchi"})

	table := RegisterTable("Stock")
	at, later := utc(2026, 9, 10, 8, 0, 0, 0), utc(2026, 10, 15, 0, 0, 0, 0)
	doc1, doc2, doc3 := newUUID(), newUUID(), newUUID()
	row := func(doc, product, qty, amount string) storage.Record {
		f := map[string]any{"recorder_id": doc, "recorder_type": "GoodsReceipt", "line_no": int64(1), "period": at,
			"warehouse": wh, "product": product, "movement_kind": "receipt", "quantity": qty}
		if amount != "" {
			f["amount"] = amount
		}
		return storage.Record{Table: table, ID: newUUID(), Fields: f}
	}
	bulkInsertCommit(t, ctx, e1, table, []storage.Record{row(doc1, p1, "5.000", "")})
	bulkInsertCommit(t, ctx, e1, table, []storage.Record{row(doc2, p2, "3.000", "")})
	if err := e1.Close(); err != nil {
		t.Fatal(err)
	}

	// Yangi reliz: dastur qayta ishga tushadi, migratsiya `amount` ustunini registr va jamlanma jadvaliga qo'shadi.
	a, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close() })
	if _, err := MigrateSchemaOpts(ctx, a, reg, false, false); err != nil {
		t.Fatalf("migratsiya: %v", err)
	}
	if err := a.ConfigureTotals(reg); err != nil {
		t.Fatal(err)
	}
	if err := a.SyncTotals(ctx); err != nil {
		t.Fatal(err)
	}
	b, err := Open(path) // jamlanmasiz o'quvchi: harakatlardan hisoblaydi
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Close() })

	rd := decimal.RequireFromString
	// expect - ikkala yo'l (jamlanma va harakatlar) kutilgan qoldiqni beradi: {quantity, amount}.
	expect := func(stage string, want map[string][2]string) {
		t.Helper()
		for i, asOf := range []*time.Time{nil, &later} {
			q := storage.ListBalancesQuery{Register: "Stock", Dimensions: []string{"warehouse", "product"}, Resources: []string{"quantity", "amount"}, AsOf: asOf}
			for name, e := range map[string]*Engine{"jamlanma": a, "harakatlar": b} {
				label := fmt.Sprintf("%s/%s/asof#%d", stage, name, i)
				rows, err := e.ListBalances(ctx, q)
				if err != nil {
					t.Fatalf("%s: %v", label, err)
				}
				if len(rows) != len(want) {
					t.Fatalf("%s: qatorlar soni %d, kutilgan %d: %v", label, len(rows), len(want), rows)
				}
				for _, r := range rows {
					w, ok := want[fmt.Sprint(r.Dims["product"])]
					if !ok {
						t.Fatalf("%s: kutilmagan kalit %v", label, r.Dims)
					}
					if !rd(r.Resources["quantity"]).Equal(rd(w[0])) || !rd(r.Resources["amount"]).Equal(rd(w[1])) {
						t.Errorf("%s: qoldiq %s / %s, kutilgan %s / %s", label, r.Resources["quantity"], r.Resources["amount"], w[0], w[1])
					}
				}
			}
		}
		if mm, err := a.CheckTotals(ctx); err != nil || len(mm) != 0 {
			t.Errorf("%s: CheckTotals: %+v err=%v", stage, mm, err)
		}
	}
	del := func(stage, doc string) {
		t.Helper()
		tx, err := a.BeginTx(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.DeleteWhere(ctx, table, []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: doc}}); err != nil {
			_ = tx.Rollback(ctx)
			t.Fatalf("%s: %v", stage, err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}

	expect("yangilangach", map[string][2]string{p1: {"5.000", "0"}, p2: {"3.000", "0"}})

	// Eski kalit va oyga yangi resurs bilan yozish.
	tx, err := a.BeginTx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.BulkInsert(ctx, table, []storage.Record{row(doc3, p1, "2.000", "10.00")}); err != nil {
		_ = tx.Rollback(ctx)
		t.Fatalf("eski kalitga yozish: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	expect("yozilgach", map[string][2]string{p1: {"7.000", "10.00"}, p2: {"3.000", "0"}})

	// Yangilashdan OLDIN o'tkazilgan hujjatni bekor qilish.
	del("eski hujjatni bekor qilish", doc2)
	expect("eski hujjat bekor qilingach", map[string][2]string{p1: {"7.000", "10.00"}})

	// Yangi hujjatni bekor qilish: qoldiq avvalgi holatga qaytadi.
	del("yangi hujjatni bekor qilish", doc3)
	expect("yangi hujjat bekor qilingach", map[string][2]string{p1: {"5.000", "0"}})
}
