package sqlite

import (
	"context"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Jamlanma öçirilib, keyin qayta yoqilganda eskirgan jadval işlatilmasligi kerak (2026-12-19): öçiq paytida
// SyncTotals jadvalni böşatadi, yoqilganda u harakatlardan qayta quriladi.
func TestSQLite_Totals_OffThenOn_Rebuilds(t *testing.T) {
	a, b := totalsEngines(t) // a - jamlanma yoqilgan, b - xuddi shu fayl
	ctx := context.Background()
	wh, p1 := seedWarehouseAndItem(t, ctx, a)
	doc1, doc2 := newUUID(), newUUID()
	bulkInsertCommit(t, ctx, a, RegisterTable("Stock"), []storage.Record{stockRow(doc1, 1, utc(2026, 9, 1, 10, 0, 0, 0), wh, p1, "100.000", "1000.00")})

	// Jamlanma o'chirilgan sxema bilan ishlash: harakat yoziladi, jamlanma yuritilmaydi (eskiradi).
	reg := mustLoadDDLTestdata(t)
	off := *reg
	off.Registers = map[string]*metadata.RegisterDef{}
	for n, r := range reg.Registers {
		cp := *r
		cp.Totals = false
		off.Registers[n] = &cp
	}
	if err := b.ConfigureTotals(&off); err != nil {
		t.Fatal(err)
	}
	bulkInsertCommit(t, ctx, b, RegisterTable("Stock"), []storage.Record{stockRow(doc2, 1, utc(2026, 9, 2, 10, 0, 0, 0), wh, p1, "30.000", "300.00")})
	if err := b.SyncTotals(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := b.DB().QueryRowContext(ctx, "SELECT count(*) FROM "+RegisterTotalsTable("Stock")).Scan(&n); err != nil || n != 0 {
		t.Fatalf("o'chirilgan jamlanma jadvali bo'shatilishi kerak: %d qator, err=%v", n, err)
	}

	// Qayta yoqildi: bo'sh jadval harakatlardan qayta quriladi, qoldiq to'g'ri (130).
	if err := a.SyncTotals(ctx); err != nil {
		t.Fatal(err)
	}
	if mm, err := a.CheckTotals(ctx); err != nil || len(mm) != 0 {
		t.Fatalf("CheckTotals: %+v err=%v", mm, err)
	}
	bal, err := a.BatchGetBalances(ctx, storage.BalanceQuery{Register: "Stock", Resources: []string{"quantity"},
		Keys: []storage.BalanceKey{{Dims: map[string]any{"warehouse": wh, "product": p1}}}})
	if err != nil || len(bal) != 1 {
		t.Fatalf("qoldiq: %v err=%v", bal, err)
	}
	for _, v := range bal {
		if v.Resources["quantity"] != "130.000" {
			t.Fatalf("qoldiq %q, kutilgan 130.000", v.Resources["quantity"])
		}
	}
}
