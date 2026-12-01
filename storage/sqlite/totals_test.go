package sqlite

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/storage"
)

// Registr jamlanmalari (2026-09-19): jamlanma yo'li == "lyotda" yo'li (asosiy
// invariant), delta yangilash (yozish, Unpost, orqa sana), check/rebuild/sync.
// Stsenariy Postgres testi bilan bir xil (storage/postgres/totals_test.go).

func totalsEngines(t *testing.T) (withTotals, plain *Engine) {
	t.Helper()
	reg := mustLoadDDLTestdata(t)
	path := filepath.Join(testutil.TempDir(t), "totals.db")
	a, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close() })
	ddl, err := GenerateDDL(reg)
	if err != nil {
		t.Fatal(err)
	}
	if err := ApplyDDL(context.Background(), a.DB(), ddl.Statements()); err != nil {
		t.Fatal(err)
	}
	if err := a.ConfigureTotals(reg); err != nil {
		t.Fatal(err)
	}
	b, err := Open(path) // jamlanmasiz o'quvchi: harakatlardan "lyotda" hisoblaydi
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Close() })
	return a, b
}

func utc(y int, m time.Month, d, h, mi, s, ns int) time.Time {
	return time.Date(y, m, d, h, mi, s, ns, time.UTC)
}

func TestSQLite_Totals_EqualsOnTheFly(t *testing.T) {
	a, b := totalsEngines(t)
	ctx := context.Background()
	wh, p1 := seedWarehouseAndItem(t, ctx, a)
	p2, p3 := newUUID(), newUUID()
	seedCatalogRow(t, ctx, a, "Items", p2, map[string]any{"code": "P2", "title": "Ikkinchi"})
	seedCatalogRow(t, ctx, a, "Items", p3, map[string]any{"code": "P3", "title": "Uchinchi"})

	docs := map[string]string{"A": newUUID(), "B": newUUID(), "C": newUUID(), "D": newUUID()}
	row := func(doc string, line int64, at time.Time, product string, kind, qty, amount string) storage.Record {
		r := stockRow(doc, line, at, wh, product, qty, amount)
		r.Fields["movement_kind"] = kind
		return r
	}
	write := func(recs ...storage.Record) {
		t.Helper()
		bulkInsertCommit(t, ctx, a, RegisterTable("Stock"), recs)
	}
	// Turli oylar, oy chegaralari, sторно (manfiy), orqa sana.
	write(
		row(docs["A"], 1, utc(2026, 9, 1, 0, 0, 0, 0), p1, "receipt", "100.000", "1000.00"), // sentyabr boshi (aynan chegara)
		row(docs["A"], 2, utc(2026, 9, 15, 12, 0, 0, 0), p1, "expense", "30.000", "300.00"),
		row(docs["A"], 3, utc(2026, 9, 30, 23, 59, 59, 999999999), p2, "receipt", "50.500", "505.00"),
	)
	write(
		row(docs["B"], 1, utc(2026, 10, 1, 0, 0, 0, 0), p1, "expense", "20.000", "200.00"), // oktyabr boshi (aynan chegara)
		row(docs["B"], 2, utc(2026, 10, 20, 8, 0, 0, 0), p3, "receipt", "7.000", "70.00"),
		row(docs["B"], 3, utc(2026, 10, 21, 8, 0, 0, 0), p1, "receipt", "-5.000", "-50.00"), // sторно
	)
	// Orqa sana: avgust — oktyabr hujjatidan KEYIN yoziladi.
	write(row(docs["C"], 1, utc(2026, 8, 31, 23, 59, 59, 999999999), p1, "receipt", "10.000", "100.00"))
	write(row(docs["D"], 1, utc(2026, 11, 3, 10, 0, 0, 0), p2, "expense", "0.500", "5.00"))

	rd := func(v string) decimal.Decimal { return decimal.RequireFromString(v) }
	compare := func(label string, q storage.ListBalancesQuery) {
		t.Helper()
		got, err := a.ListBalances(ctx, q)
		if err != nil {
			t.Fatalf("%s: jamlanma yo'li: %v", label, err)
		}
		want, err := b.ListBalances(ctx, q)
		if err != nil {
			t.Fatalf("%s: lyotda yo'li: %v", label, err)
		}
		if len(got) != len(want) {
			t.Fatalf("%s: qatorlar soni %d != %d\n got=%v\nwant=%v", label, len(got), len(want), got, want)
		}
		for i := range got {
			if got[i].Dims["product"] != want[i].Dims["product"] {
				t.Fatalf("%s: tartib farq qildi: %v != %v", label, got[i].Dims, want[i].Dims)
			}
			for _, r := range q.Resources {
				if !rd(got[i].Resources[r]).Equal(rd(want[i].Resources[r])) {
					t.Errorf("%s: %v %s: jamlanma %s != lyotda %s", label, got[i].Dims["product"], r, got[i].Resources[r], want[i].Resources[r])
				}
			}
		}
		// BatchGetBalances (kalit bo'yicha) ham xuddi shu natija.
		for _, w := range want {
			key := storage.BalanceKey{Dims: w.Dims}
			g, err := a.BatchGetBalances(ctx, storage.BalanceQuery{Register: "Stock", Resources: q.Resources, Keys: []storage.BalanceKey{key}, AsOf: q.AsOf})
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range q.Resources {
				if !rd(g[key.Hash()].Resources[r]).Equal(rd(w.Resources[r])) {
					t.Errorf("%s: BatchGet %v %s: %s != %s", label, w.Dims["product"], r, g[key.Hash()].Resources[r], w.Resources[r])
				}
			}
		}
	}
	base := storage.ListBalancesQuery{Register: "Stock", Dimensions: []string{"warehouse", "product"}, Resources: []string{"quantity", "amount"}}
	instants := []time.Time{
		utc(2026, 8, 1, 0, 0, 0, 0), utc(2026, 8, 31, 23, 59, 59, 999999999), utc(2026, 9, 1, 0, 0, 0, 0),
		utc(2026, 9, 1, 0, 0, 0, 1), utc(2026, 9, 15, 12, 0, 0, 0), utc(2026, 9, 30, 23, 59, 59, 999999999),
		utc(2026, 10, 1, 0, 0, 0, 0), utc(2026, 10, 25, 0, 0, 0, 0), utc(2026, 11, 3, 10, 0, 0, 0), utc(2027, 1, 1, 0, 0, 0, 0),
	}
	verify := func(stage string) {
		t.Helper()
		compare(stage+"/hozirgacha", base)
		hz := base
		hz.HideZero = true
		compare(stage+"/hidezero", hz)
		f := base
		f.Filter = map[string]any{"product": p1}
		compare(stage+"/filtr", f)
		for i, at := range instants {
			at := at
			q := base
			q.AsOf = &at
			compare(stage+"/asof#"+string(rune('a'+i)), q)
			// AsOf + Limit: sahifa harakatlardan (totalsForList) — natija baribir bir xil.
			qp := q
			qp.Limit, qp.Offset = 2, 1
			compare(stage+"/asof+sahifa#"+string(rune('a'+i)), qp)
		}
	}
	verify("yozilgach")
	if mm, err := a.CheckTotals(ctx); err != nil || len(mm) != 0 {
		t.Fatalf("CheckTotals (yozilgach): %v err=%v", mm, err)
	}

	// Unpost: hujjat B ning harakatlari o'chiriladi (delta manfiy).
	tx, err := a.BeginTx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	n, err := tx.DeleteWhere(ctx, RegisterTable("Stock"), []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: docs["B"]}})
	if err != nil || n != 3 {
		t.Fatalf("DeleteWhere: n=%d err=%v", n, err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	verify("Unpost'dan keyin")
	// Qayta o'tkazish (boshqa qiymatlar bilan) ham mos.
	write(row(docs["B"], 1, utc(2026, 9, 10, 8, 0, 0, 0), p3, "receipt", "3.000", "30.00"))
	verify("qayta o'tkazilgach")
	if mm, err := a.CheckTotals(ctx); err != nil || len(mm) != 0 {
		t.Fatalf("CheckTotals (Unpost/qayta): %v err=%v", mm, err)
	}

	// Engine.Insert (tranzaksiyasiz chaqiruv) ham jamlanmani yangilaydi.
	if err := a.Insert(ctx, row(docs["D"], 2, utc(2026, 9, 5, 1, 0, 0, 0), p2, "receipt", "1.250", "12.50")); err != nil {
		t.Fatal(err)
	}
	verify("Engine.Insert'dan keyin")

	// check nomuvofiqlikni topadi, rebuild tuzatadi.
	if _, err := a.DB().ExecContext(ctx, "UPDATE "+RegisterTotalsTable("Stock")+" SET quantity = '999.000' WHERE month = '2026-09' AND product = ?", p1); err != nil {
		t.Fatal(err)
	}
	mm, err := a.CheckTotals(ctx)
	if err != nil || len(mm) != 1 || mm[0].Month != "2026-09" || mm[0].Actual["quantity"] != "999.000" {
		t.Fatalf("CheckTotals buzilishni topmadi: %+v err=%v", mm, err)
	}
	if err := a.RebuildTotals(ctx, "Stock"); err != nil {
		t.Fatal(err)
	}
	if mm, err = a.CheckTotals(ctx); err != nil || len(mm) != 0 {
		t.Fatalf("rebuild'dan keyin: %+v err=%v", mm, err)
	}
	verify("rebuild'dan keyin")

	// SyncTotals: jamlanma bo'sh, harakatlar bor -> qayta quriladi.
	if _, err := a.DB().ExecContext(ctx, "DELETE FROM "+RegisterTotalsTable("Stock")); err != nil {
		t.Fatal(err)
	}
	if err := a.SyncTotals(ctx); err != nil {
		t.Fatal(err)
	}
	verify("SyncTotals'dan keyin")
}
