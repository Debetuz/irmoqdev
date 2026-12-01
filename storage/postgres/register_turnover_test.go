package postgres

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/storage"
)

// Registr "qoldiq va aylanmalar" (2026-09-19): natija mustaqil hisob (test ichidagi
// "oracle", decimal) bilan solishtiriladi — ham jamlanmali, ham jamlanmasiz Engine
// uchun. Stsenariy SQLite testi bilan bir xil (storage/sqlite/register_turnover_test.go).

type turnoverRow struct {
	product string
	at      time.Time
	kind    string
	qty     string
}

func TestIntegration_RegisterTurnover_MatchesOracle(t *testing.T) {
	a, b := totalsEngines(t)
	ctx := context.Background()
	wh, p1, p2, p3 := newUUID(), newUUID(), newUUID(), newUUID()
	if err := a.Insert(ctx, storage.Record{Table: CatalogTable("Warehouses"), ID: wh, Fields: map[string]any{"code": "WH1", "title": "Ombor"}}); err != nil {
		t.Fatal(err)
	}
	for i, id := range []string{p1, p2, p3} {
		if err := a.Insert(ctx, storage.Record{Table: CatalogTable("Items"), ID: id, Fields: map[string]any{"code": "P" + string(rune('1'+i)), "title": "Mahsulot"}}); err != nil {
			t.Fatal(err)
		}
	}
	data := []turnoverRow{
		{p1, utc(2026, 8, 20, 9, 0, 0, 0), "receipt", "100.000"},
		{p1, utc(2026, 8, 31, 23, 59, 59, 0), "expense", "10.000"},
		{p1, utc(2026, 9, 1, 0, 0, 0, 0), "receipt", "50.000"}, // aynan oy boshi
		{p1, utc(2026, 9, 15, 12, 0, 0, 0), "expense", "30.000"},
		{p1, utc(2026, 9, 30, 23, 59, 59, 0), "receipt", "-5.000"}, // storno
		{p1, utc(2026, 10, 1, 0, 0, 0, 0), "expense", "20.000"},
		{p2, utc(2026, 9, 10, 8, 0, 0, 0), "receipt", "7.500"},
		{p2, utc(2026, 10, 20, 8, 0, 0, 0), "expense", "7.500"}, // p2 oxirida nol
		{p3, utc(2026, 11, 3, 10, 0, 0, 0), "receipt", "4.000"}, // faqat kelajakda
	}
	var recs []storage.Record
	for i, d := range data {
		recs = append(recs, storage.Record{Table: RegisterTable("Stock"), ID: newUUID(), Fields: map[string]any{
			"recorder_id": newUUID(), "recorder_type": "GoodsReceipt", "line_no": int64(i), "period": d.at,
			"warehouse": wh, "product": d.product, "movement_kind": d.kind, "quantity": d.qty, "amount": "1.00",
		}})
	}
	tx, err := a.BeginTx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.BulkInsert(ctx, RegisterTable("Stock"), recs); err != nil {
		_ = tx.Rollback(ctx)
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	type want struct{ open, in, out, closing decimal.Decimal }
	oracle := func(from, to *time.Time, only string) map[string]want {
		res := map[string]want{}
		for _, d := range data {
			if only != "" && d.product != only {
				continue
			}
			if to != nil && d.at.After(*to) {
				continue
			}
			q := decimal.RequireFromString(d.qty)
			w := res[d.product]
			switch {
			case from != nil && d.at.Before(*from):
				if d.kind == "receipt" {
					w.open = w.open.Add(q)
				} else {
					w.open = w.open.Sub(q)
				}
			case d.kind == "receipt":
				w.in = w.in.Add(q)
			default:
				w.out = w.out.Add(q)
			}
			res[d.product] = w
		}
		for k, w := range res {
			w.closing = w.open.Add(w.in).Sub(w.out)
			res[k] = w
		}
		return res
	}
	check := func(label string, e *Engine, q storage.RegisterTurnoverQuery, wantRows map[string]want, hideZero bool) {
		t.Helper()
		q.Register, q.Dimensions, q.Resources = "Stock", []string{"warehouse", "product"}, []string{"quantity"}
		q.HideZero = hideZero
		got, err := e.ListRegisterTurnover(ctx, q)
		if err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		expect := map[string]want{}
		for k, w := range wantRows {
			if hideZero && w.open.IsZero() && w.in.IsZero() && w.out.IsZero() {
				continue
			}
			expect[k] = w
		}
		if len(got) != len(expect) {
			t.Fatalf("%s: qatorlar soni %d != %d\n got=%+v\nwant=%+v", label, len(got), len(expect), got, expect)
		}
		for _, r := range got {
			w, ok := expect[r.Dims["product"].(string)]
			if !ok {
				t.Fatalf("%s: kutilmagan kalit %v", label, r.Dims)
			}
			for _, c := range []struct {
				name string
				got  string
				want decimal.Decimal
			}{{"opening", r.Opening["quantity"], w.open}, {"receipt", r.Receipt["quantity"], w.in}, {"expense", r.Expense["quantity"], w.out}, {"closing", r.Closing["quantity"], w.closing}} {
				if !decimal.RequireFromString(c.got).Equal(c.want) {
					t.Errorf("%s: %v %s = %s, kutilgan %s", label, r.Dims["product"], c.name, c.got, c.want)
				}
			}
		}
	}

	instants := []time.Time{
		utc(2026, 8, 1, 0, 0, 0, 0), utc(2026, 8, 31, 23, 59, 59, 0), utc(2026, 9, 1, 0, 0, 0, 0),
		utc(2026, 9, 15, 12, 0, 0, 0), utc(2026, 9, 30, 23, 59, 59, 0), utc(2026, 10, 1, 0, 0, 0, 0),
		utc(2026, 10, 31, 0, 0, 0, 0), utc(2027, 1, 1, 0, 0, 0, 0),
	}
	for name, e := range map[string]*Engine{"jamlanmasiz": b, "jamlanma bilan": a} {
		for i := range instants {
			for j := range instants {
				if j < i {
					continue
				}
				from, to := instants[i], instants[j]
				label := fmt.Sprintf("%s/from#%d-to#%d", name, i, j)
				check(label, e, storage.RegisterTurnoverQuery{From: &from, To: &to}, oracle(&from, &to, ""), false)
			}
			from := instants[i]
			check(fmt.Sprintf("%s/faqat from#%d", name, i), e, storage.RegisterTurnoverQuery{From: &from}, oracle(&from, nil, ""), false)
			to := instants[i]
			check(fmt.Sprintf("%s/faqat to#%d", name, i), e, storage.RegisterTurnoverQuery{To: &to}, oracle(nil, &to, ""), false)
		}
		from, to := instants[2], instants[4]
		check(name+"/hidezero", e, storage.RegisterTurnoverQuery{From: &from, To: &to}, oracle(&from, &to, ""), true)
		check(name+"/filtr", e, storage.RegisterTurnoverQuery{From: &from, To: &to, Filter: map[string]any{"product": p1}}, oracle(&from, &to, p1), false)
		check(name+"/hammasi", e, storage.RegisterTurnoverQuery{}, oracle(nil, nil, ""), false)

		// Sahifalash: Limit/Offset tartibli bo'laklar butun natijaga teng.
		full, err := e.ListRegisterTurnover(ctx, storage.RegisterTurnoverQuery{Register: "Stock", Dimensions: []string{"warehouse", "product"}, Resources: []string{"quantity"}, From: &from, To: &to})
		if err != nil {
			t.Fatal(err)
		}
		var paged []storage.RegisterTurnoverRow
		for off := 0; ; off++ {
			pg, err := e.ListRegisterTurnover(ctx, storage.RegisterTurnoverQuery{Register: "Stock", Dimensions: []string{"warehouse", "product"}, Resources: []string{"quantity"}, From: &from, To: &to, Limit: 1, Offset: off})
			if err != nil {
				t.Fatal(err)
			}
			if len(pg) == 0 {
				break
			}
			paged = append(paged, pg...)
		}
		if len(paged) != len(full) {
			t.Errorf("%s: sahifalangan %d != to'liq %d", name, len(paged), len(full))
		}
	}

	// Xatolar.
	f, tt := instants[3], instants[1]
	if _, err := a.ListRegisterTurnover(ctx, storage.RegisterTurnoverQuery{Register: "Stock", Dimensions: []string{"warehouse", "product"}, Resources: []string{"quantity"}, From: &f, To: &tt}); err == nil {
		t.Error("To From'dan oldin bo'lsa xato kutilgandi")
	}
	if _, err := a.ListRegisterTurnover(ctx, storage.RegisterTurnoverQuery{Register: "Stock", Dimensions: []string{"warehouse", "product"}, Resources: []string{"quantity"}, Filter: map[string]any{"noma": 1}}); err == nil {
		t.Error("noma'lum filtr uchun xato kutilgandi")
	}
}
