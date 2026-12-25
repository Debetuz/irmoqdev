package sqlite

import (
	"context"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Jamlanmali registrda ixtiyoriy ölçov (0.58, Savdo xarakteristikalari): böş ölçov NULL - bir kalit va oyga bir neçta
// yoziş BITTA jamlanma qatoriga yig'iladi, bekor qilişda qator öçadi, qayta quriş va tekşiruv mos.
func TestSQLite_Totals_OptionalDimension(t *testing.T) {
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n")},
		"registers/goods.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: Goods\ntype: balance\ndimensions:\n" +
			"  - {name: item, type: ref, ref: Catalog.Items}\n  - {name: variant, type: ref, ref: Catalog.Items, optional: true}\n" +
			"lock_order: [item, variant]\ntotals: {enabled: true}\nresources:\n  - {name: quantity, type: decimal, precision: 18, scale: 3}\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	e, err := Open(filepath.Join(testutil.TempDir(t), "opt.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	ddl, err := GenerateDDL(reg)
	if err != nil {
		t.Fatal(err)
	}
	if err := ApplyDDL(ctx, e.DB(), ddl.Statements()); err != nil {
		t.Fatal(err)
	}
	if err := e.ConfigureTotals(reg); err != nil {
		t.Fatal(err)
	}
	item, red := newUUID(), newUUID()
	for _, id := range []string{item, red} {
		if err := e.Insert(ctx, storage.Record{Table: CatalogTable("Items"), ID: id, Fields: map[string]any{"title": "T"}}); err != nil {
			t.Fatal(err)
		}
	}
	table := RegisterTable("Goods")
	inTx := func(f func(tx storage.Tx) error) {
		t.Helper()
		tx, err := e.BeginTx(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := f(tx); err != nil {
			_ = tx.Rollback(ctx)
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	row := func(doc string, line int64, variant any, kind, qty string) storage.Record {
		return storage.Record{Table: table, ID: newUUID(), Fields: map[string]any{
			"recorder_id": doc, "recorder_type": "D", "line_no": line, "period": utc(2026, 9, 5, 0, 0, 0, 0),
			"item": item, "variant": variant, "movement_kind": kind, "quantity": qty}}
	}
	d1, d2 := newUUID(), newUUID()
	inTx(func(tx storage.Tx) error {
		return tx.BulkInsert(ctx, table, []storage.Record{row(d1, 1, nil, "receipt", "10"), row(d1, 2, red, "receipt", "5")})
	})
	inTx(func(tx storage.Tx) error {
		return tx.BulkInsert(ctx, table, []storage.Record{row(d2, 1, nil, "expense", "3"), row(d2, 2, red, "expense", "1")})
	})
	check := func(label string, blank, colored string, rows int) {
		t.Helper()
		keys := []storage.BalanceKey{{Dims: map[string]any{"item": item, "variant": nil}}, {Dims: map[string]any{"item": item, "variant": red}}}
		got, err := e.BatchGetBalances(ctx, storage.BalanceQuery{Register: "Goods", Resources: []string{"quantity"}, Keys: keys})
		if err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		bal := map[bool]string{}
		for i, blankKey := range []bool{true, false} {
			d, _ := decimal.NewFromString(got[keys[i].Hash()].Resources["quantity"]) // qoldiq yöq - 0
			bal[blankKey] = d.StringFixed(3)
		}
		if bal[true] != blank || bal[false] != colored {
			t.Fatalf("%s: böş %s (kutilgan %s), qizil %s (kutilgan %s)", label, bal[true], blank, bal[false], colored)
		}
		var n int
		if err := e.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+RegisterTotalsTable("Goods")).Scan(&n); err != nil || n != rows {
			t.Fatalf("%s: jamlanma qatorlari %d, kutilgan %d (%v)", label, n, rows, err)
		}
		if bad, err := e.CheckTotals(ctx); err != nil || len(bad) != 0 {
			t.Fatalf("%s: CheckTotals: %v %v", label, bad, err)
		}
	}
	check("yozişdan keyin", "7.000", "4.000", 2)
	if err := e.RebuildTotals(ctx, "Goods"); err != nil {
		t.Fatal(err)
	}
	check("qayta qurişdan keyin", "7.000", "4.000", 2)
	undo := func(doc string) {
		t.Helper()
		inTx(func(tx storage.Tx) error {
			_, err := tx.DeleteWhere(ctx, table, []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: doc}})
			return err
		})
	}
	undo(d2)
	check("ikkinçi hujjat bekor", "10.000", "5.000", 2)
	undo(d1)
	check("hammasi bekor", "0.000", "0.000", 0)
}
