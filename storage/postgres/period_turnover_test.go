package postgres

import (
	"context"
	"fmt"
	"sort"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/storage"
)

// Registr aylanmasi davr bo'yicha (2026-09-19): natija mustaqil hisob (test ichidagi
// "oracle", decimal + Go vaqt funksiyalari) bilan solishtiriladi — har davr darajasi,
// guruhlash o'lchovlari, filtr, HideZero, sahifalash. Stsenariy SQLite testi bilan
// bir xil (storage/sqlite/period_turnover_test.go).

type ptRow struct {
	product, recorder, rtype string
	at                       time.Time
	kind, qty                string
}

func ptKey(level string, r ptRow) string {
	t := r.at.UTC()
	switch level {
	case storage.PeriodDay:
		return t.Format("2006-01-02")
	case storage.PeriodWeek:
		monday := t.AddDate(0, 0, -((int(t.Weekday()) + 6) % 7))
		return monday.Format("2006-01-02")
	case storage.PeriodMonth:
		return t.Format("2006-01")
	case storage.PeriodQuarter:
		return fmt.Sprintf("%d-Q%d", t.Year(), (int(t.Month())-1)/3+1)
	case storage.PeriodYear:
		return t.Format("2006")
	}
	return r.recorder
}

// ptSetup — sinov ma'lumotini yozadi (yil/chorak/oy/hafta chegaralari, storno, bir hujjatda ikki tovar).
func ptSetup(t *testing.T, a *Engine) ([]ptRow, string, string) {
	t.Helper()
	ctx := context.Background()
	wh, p1, p2 := newUUID(), newUUID(), newUUID()
	if err := a.Insert(ctx, storage.Record{Table: CatalogTable("Warehouses"), ID: wh, Fields: map[string]any{"code": "WH1", "title": "Ombor"}}); err != nil {
		t.Fatal(err)
	}
	for i, id := range []string{p1, p2} {
		if err := a.Insert(ctx, storage.Record{Table: CatalogTable("Items"), ID: id, Fields: map[string]any{"code": "P" + string(rune('1'+i)), "title": "Mahsulot"}}); err != nil {
			t.Fatal(err)
		}
	}
	docs := []string{newUUID(), newUUID(), newUUID(), newUUID(), newUUID()}
	// Yil, chorak, oy, hafta (dushanba/yakshanba), kun chegaralari; storno; bir hujjatda ikki tovar.
	data := []ptRow{
		{p1, docs[0], "GoodsReceipt", utc(2025, 12, 28, 23, 59, 59, 0), "receipt", "10.000"}, // yakshanba
		{p1, docs[0], "GoodsReceipt", utc(2025, 12, 29, 0, 0, 0, 0), "receipt", "5.000"},     // dushanba
		{p1, docs[1], "Sale", utc(2025, 12, 31, 23, 59, 59, 0), "expense", "3.000"},
		{p1, docs[1], "Sale", utc(2026, 1, 1, 0, 0, 0, 0), "expense", "2.000"}, // yangi yil, payshanba
		{p2, docs[1], "Sale", utc(2026, 1, 1, 12, 0, 0, 0), "expense", "1.500"},
		{p1, docs[2], "GoodsReceipt", utc(2026, 3, 31, 23, 59, 59, 0), "receipt", "7.000"}, // 1-chorak oxiri
		{p1, docs[2], "GoodsReceipt", utc(2026, 4, 1, 0, 0, 0, 0), "receipt", "-2.000"},    // 2-chorak, storno
		{p2, docs[3], "GoodsReceipt", utc(2026, 9, 5, 9, 0, 0, 0), "receipt", "8.000"},
		{p2, docs[3], "Sale", utc(2026, 9, 5, 18, 0, 0, 0), "expense", "8.000"}, // bir kunda kirim = chiqim
		{p1, docs[4], "GoodsReceipt", utc(2026, 9, 6, 10, 0, 0, 0), "receipt", "1.000"},
	}
	var recs []storage.Record
	for i, d := range data {
		recs = append(recs, storage.Record{Table: RegisterTable("Stock"), ID: newUUID(), Fields: map[string]any{
			"recorder_id": d.recorder, "recorder_type": d.rtype, "line_no": int64(i), "period": d.at,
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

	return data, p1, p2
}

func TestIntegration_RegisterPeriodTurnover_MatchesOracle(t *testing.T) {
	a, _ := totalsEngines(t)
	ctx := context.Background()
	data, _, p2 := ptSetup(t, a)

	type sums struct{ in, out decimal.Decimal }
	oracle := func(level string, byProduct bool, from, to *time.Time, only string) map[string]sums {
		res := map[string]sums{}
		for _, d := range data {
			if (from != nil && d.at.Before(*from)) || (to != nil && d.at.After(*to)) || (only != "" && d.product != only) {
				continue
			}
			k := ptKey(level, d)
			if level == storage.PeriodRecorder {
				k += "|" + d.rtype
			}
			if byProduct {
				k += "|" + d.product
			}
			s := res[k]
			q := decimal.RequireFromString(d.qty)
			if d.kind == "receipt" {
				s.in = s.in.Add(q)
			} else {
				s.out = s.out.Add(q)
			}
			res[k] = s
		}
		return res
	}
	check := func(label string, q storage.RegisterPeriodTurnoverQuery, byProduct bool, only string, hide bool) {
		t.Helper()
		q.Register, q.Resources, q.HideZero = "Stock", []string{"quantity"}, hide
		if byProduct {
			q.Dimensions = []string{"product"}
		}
		got, err := a.ListRegisterPeriodTurnover(ctx, q)
		if err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		expect := map[string]sums{}
		for k, s := range oracle(q.Period, byProduct, q.From, q.To, only) {
			if hide && s.in.IsZero() && s.out.IsZero() {
				continue
			}
			expect[k] = s
		}
		if len(got) != len(expect) {
			t.Fatalf("%s: qatorlar soni %d != %d\n got=%+v\nwant=%+v", label, len(got), len(expect), got, expect)
		}
		var order []string
		for _, r := range got {
			k := r.Period
			if q.Period == storage.PeriodRecorder {
				k += "|" + r.RecorderType
			}
			if byProduct {
				k += "|" + r.Dims["product"].(string)
			}
			order = append(order, k)
			w, ok := expect[k]
			if !ok {
				t.Fatalf("%s: kutilmagan qator %q", label, k)
			}
			for _, c := range []struct {
				n    string
				got  string
				want decimal.Decimal
			}{{"receipt", r.Receipt["quantity"], w.in}, {"expense", r.Expense["quantity"], w.out}, {"turnover", r.Turnover["quantity"], w.in.Sub(w.out)}} {
				if !decimal.RequireFromString(c.got).Equal(c.want) {
					t.Errorf("%s: %s %s = %s, kutilgan %s", label, k, c.n, c.got, c.want)
				}
			}
		}
		if q.Period != storage.PeriodRecorder && q.Limit == 0 && !sort.StringsAreSorted(order) {
			t.Errorf("%s: tartib davr bo'yicha emas: %v", label, order)
		}
	}

	from, to := utc(2025, 12, 29, 0, 0, 0, 0), utc(2026, 4, 1, 0, 0, 0, 0)
	for _, level := range storage.PeriodLevels {
		check(level+"/jami", storage.RegisterPeriodTurnoverQuery{Period: level}, false, "", false)
		check(level+"/tovar kesimida", storage.RegisterPeriodTurnoverQuery{Period: level}, true, "", false)
		check(level+"/oraliq", storage.RegisterPeriodTurnoverQuery{Period: level, From: &from, To: &to}, true, "", false)
		check(level+"/filtr", storage.RegisterPeriodTurnoverQuery{Period: level, Filter: map[string]any{"product": p2}}, true, p2, false)
		check(level+"/hidezero", storage.RegisterPeriodTurnoverQuery{Period: level}, true, "", true)
	}

	// Sahifalash: bo'laklar birlashmasi butun natijaga teng.
	full, err := a.ListRegisterPeriodTurnover(ctx, storage.RegisterPeriodTurnoverQuery{Register: "Stock", Period: storage.PeriodDay, Dimensions: []string{"product"}, Resources: []string{"quantity"}})
	if err != nil {
		t.Fatal(err)
	}
	var paged []storage.RegisterPeriodTurnoverRow
	for off := 0; ; off += 2 {
		pg, err := a.ListRegisterPeriodTurnover(ctx, storage.RegisterPeriodTurnoverQuery{Register: "Stock", Period: storage.PeriodDay, Dimensions: []string{"product"}, Resources: []string{"quantity"}, Limit: 2, Offset: off})
		if err != nil {
			t.Fatal(err)
		}
		if len(pg) == 0 {
			break
		}
		paged = append(paged, pg...)
	}
	if len(paged) != len(full) {
		t.Errorf("sahifalangan %d != to'liq %d", len(paged), len(full))
	}

	// Xatolar.
	base := storage.RegisterPeriodTurnoverQuery{Register: "Stock", Resources: []string{"quantity"}}
	bad := []storage.RegisterPeriodTurnoverQuery{
		{Register: "Stock", Resources: []string{"quantity"}, Period: "soat"},
		{Register: "Stock", Resources: []string{"quantity"}, Period: storage.PeriodDay, Dimensions: []string{"x; drop table"}},
		{Register: "Stock", Resources: []string{"quantity"}, Period: storage.PeriodDay, Filter: map[string]any{"a b": 1}},
		{Register: "Stock", Period: storage.PeriodDay},
		{Register: base.Register, Resources: base.Resources, Period: storage.PeriodDay, From: &to, To: &from},
	}
	for i, q := range bad {
		if _, err := a.ListRegisterPeriodTurnover(ctx, q); err == nil {
			t.Errorf("xato holat #%d: xato kutilgandi", i)
		}
	}
}

// WithBalances: har davr uchun boshlang'ich/oxirgi qoldiq (1C: ОстаткиИОбороты(..., Периодичность)).
// Oracle: boshlang'ich = From'dan oldingi barcha harakatlar + diapazondagi oldingi davrlar sof aylanmasi.
func TestIntegration_RegisterPeriodTurnover_WithBalances(t *testing.T) {
	a, b := totalsEngines(t) // a — jamlanma bilan, b — jamlanmasiz
	ctx := context.Background()
	data, p1, p2 := ptSetup(t, a)

	signed := func(d ptRow) decimal.Decimal {
		q := decimal.RequireFromString(d.qty)
		if d.kind == "receipt" {
			return q
		}
		return q.Neg()
	}
	type want struct{ open, in, out decimal.Decimal }
	oracle := func(level string, byProduct bool, from, to *time.Time, only string) map[string]want {
		dimKey := func(d ptRow) string {
			if byProduct {
				return d.product
			}
			return ""
		}
		res := map[string]want{}
		for _, d := range data {
			if only != "" && d.product != only {
				continue
			}
			if to != nil && d.at.After(*to) {
				continue
			}
			if from != nil && d.at.Before(*from) {
				continue
			}
			k := ptKey(level, d) + "|" + dimKey(d)
			w := res[k]
			q := decimal.RequireFromString(d.qty)
			if d.kind == "receipt" {
				w.in = w.in.Add(q)
			} else {
				w.out = w.out.Add(q)
			}
			res[k] = w
		}
		for k, w := range res {
			var pkey, dkey string
			for i := 0; i < len(k); i++ {
				if k[i] == '|' {
					pkey, dkey = k[:i], k[i+1:]
					break
				}
			}
			open := decimal.Zero
			for _, d := range data {
				if only != "" && d.product != only {
					continue
				}
				if dimKey(d) != dkey {
					continue
				}
				switch {
				case from != nil && d.at.Before(*from):
					open = open.Add(signed(d))
				case (from == nil || !d.at.Before(*from)) && (to == nil || !d.at.After(*to)) && ptKey(level, d) < pkey:
					open = open.Add(signed(d))
				}
			}
			w.open = open
			res[k] = w
		}
		return res
	}
	check := func(label string, e *Engine, q storage.RegisterPeriodTurnoverQuery, byProduct bool, only string, hide bool) {
		t.Helper()
		q.Register, q.Resources, q.HideZero, q.WithBalances = "Stock", []string{"quantity"}, hide, true
		if byProduct {
			q.Dimensions = []string{"product"}
		}
		got, err := e.ListRegisterPeriodTurnover(ctx, q)
		if err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		expect := map[string]want{}
		for k, w := range oracle(q.Period, byProduct, q.From, q.To, only) {
			if hide && w.open.IsZero() && w.in.IsZero() && w.out.IsZero() {
				continue
			}
			expect[k] = w
		}
		if len(got) != len(expect) {
			t.Fatalf("%s: qatorlar soni %d != %d\n got=%+v\nwant=%+v", label, len(got), len(expect), got, expect)
		}
		for _, r := range got {
			dk := ""
			if byProduct {
				dk = r.Dims["product"].(string)
			}
			w, ok := expect[r.Period+"|"+dk]
			if !ok {
				t.Fatalf("%s: kutilmagan qator %s|%s", label, r.Period, dk)
			}
			closing := w.open.Add(w.in).Sub(w.out)
			for _, c := range []struct {
				n    string
				got  string
				want decimal.Decimal
			}{{"opening", r.Opening["quantity"], w.open}, {"receipt", r.Receipt["quantity"], w.in}, {"expense", r.Expense["quantity"], w.out}, {"turnover", r.Turnover["quantity"], w.in.Sub(w.out)}, {"closing", r.Closing["quantity"], closing}} {
				if !decimal.RequireFromString(c.got).Equal(c.want) {
					t.Errorf("%s: %s|%s %s = %s, kutilgan %s", label, r.Period, dk, c.n, c.got, c.want)
				}
			}
		}
	}

	instants := []*time.Time{nil}
	for _, at := range []time.Time{utc(2025, 12, 29, 0, 0, 0, 0), utc(2026, 1, 1, 0, 0, 0, 0), utc(2026, 1, 15, 12, 0, 0, 0), utc(2026, 4, 1, 0, 0, 0, 0), utc(2026, 9, 5, 12, 0, 0, 0)} {
		at := at
		instants = append(instants, &at)
	}
	for name, e := range map[string]*Engine{"jamlanmasiz": b, "jamlanma bilan": a} {
		for _, level := range []string{storage.PeriodDay, storage.PeriodWeek, storage.PeriodMonth, storage.PeriodQuarter, storage.PeriodYear} {
			for i, from := range instants {
				for j, to := range instants {
					if from != nil && to != nil && to.Before(*from) {
						continue
					}
					check(fmt.Sprintf("%s/%s/from#%d-to#%d/tovar", name, level, i, j), e, storage.RegisterPeriodTurnoverQuery{Period: level, From: from, To: to}, true, "", false)
					check(fmt.Sprintf("%s/%s/from#%d-to#%d/jami", name, level, i, j), e, storage.RegisterPeriodTurnoverQuery{Period: level, From: from, To: to}, false, "", false)
				}
			}
			from := instants[2]
			check(name+"/"+level+"/hidezero", e, storage.RegisterPeriodTurnoverQuery{Period: level, From: from}, true, "", true)
			check(name+"/"+level+"/filtr", e, storage.RegisterPeriodTurnoverQuery{Period: level, From: from, Filter: map[string]any{"product": p1}}, true, p1, false)
			check(name+"/"+level+"/filtr2", e, storage.RegisterPeriodTurnoverQuery{Period: level, Filter: map[string]any{"product": p2}}, false, p2, false)
		}
		if _, err := e.ListRegisterPeriodTurnover(ctx, storage.RegisterPeriodTurnoverQuery{Register: "Stock", Period: storage.PeriodRecorder, Resources: []string{"quantity"}, WithBalances: true}); err == nil {
			t.Errorf("%s: hujjat darajasida qoldiq uchun xato kutilgandi", name)
		}
	}
}

// FillGaps: harakatsiz davrlar ham chiqadi (1C МетодДополнения). Oracle: to'liq to'r — har davr x har guruh.
func TestIntegration_RegisterPeriodTurnover_FillGaps(t *testing.T) {
	a, b := totalsEngines(t)
	ctx := context.Background()
	data, p1, p2 := ptSetup(t, a)
	_ = p2

	signed := func(d ptRow) decimal.Decimal {
		q := decimal.RequireFromString(d.qty)
		if d.kind == "receipt" {
			return q
		}
		return q.Neg()
	}
	type cell struct{ open, in, out decimal.Decimal }
	oracle := func(level string, byProduct bool, from, to *time.Time, only string) (map[string]cell, []string) {
		dimKey := func(d ptRow) string {
			if byProduct {
				return d.product
			}
			return ""
		}
		inRange := func(d ptRow) bool {
			return (from == nil || !d.at.Before(*from)) && (to == nil || !d.at.After(*to)) && (only == "" || d.product == only)
		}
		// Davr oralig'i.
		var startKey, endKey string
		if from != nil {
			startKey, _ = storage.PeriodKeyOf(level, *from)
		}
		if to != nil {
			endKey, _ = storage.PeriodKeyOf(level, *to)
		}
		groups := map[string]bool{}
		for _, d := range data {
			if !inRange(d) {
				continue
			}
			k := ptKey(level, d)
			if from == nil && (startKey == "" || k < startKey) {
				startKey = k
			}
			if to == nil && k > endKey {
				endKey = k
			}
			groups[dimKey(d)] = true
		}
		// Boshlang'ich qoldig'i nolmas guruhlar (From bor bo'lsa).
		if from != nil {
			base := map[string]decimal.Decimal{}
			for _, d := range data {
				if d.at.Before(*from) && (only == "" || d.product == only) {
					base[dimKey(d)] = base[dimKey(d)].Add(signed(d))
				}
			}
			for g, v := range base {
				if !v.IsZero() {
					groups[g] = true
				}
			}
		}
		var keys []string
		if startKey != "" && endKey != "" {
			for k := startKey; k <= endKey; {
				keys = append(keys, k)
				next, err := storage.NextPeriodKeyForTest(level, k)
				if err != nil {
					t.Fatal(err)
				}
				k = next
			}
		}
		res := map[string]cell{}
		for g := range groups {
			for _, k := range keys {
				var c cell
				for _, d := range data {
					if dimKey(d) != g || (only != "" && d.product != only) {
						continue
					}
					switch {
					case from != nil && d.at.Before(*from):
						c.open = c.open.Add(signed(d))
					case inRange(d) && ptKey(level, d) < k:
						c.open = c.open.Add(signed(d))
					case inRange(d) && ptKey(level, d) == k:
						q := decimal.RequireFromString(d.qty)
						if d.kind == "receipt" {
							c.in = c.in.Add(q)
						} else {
							c.out = c.out.Add(q)
						}
					}
				}
				res[k+"|"+g] = c
			}
		}
		return res, keys
	}
	check := func(label string, e *Engine, q storage.RegisterPeriodTurnoverQuery, byProduct bool, only string) []storage.RegisterPeriodTurnoverRow {
		t.Helper()
		q.Register, q.Resources, q.FillGaps = "Stock", []string{"quantity"}, true
		if byProduct {
			q.Dimensions = []string{"product"}
		}
		got, err := e.ListRegisterPeriodTurnover(ctx, q)
		if err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		expect, _ := oracle(q.Period, byProduct, q.From, q.To, only)
		full := map[string]cell{}
		for k, c := range expect {
			full[k] = c
		}
		if !q.HideZero && q.Limit == 0 && q.Offset == 0 && len(got) != len(expect) {
			t.Fatalf("%s: qatorlar soni %d != %d", label, len(got), len(expect))
		}
		for _, r := range got {
			dk := ""
			if byProduct {
				dk = r.Dims["product"].(string)
			}
			c, ok := full[r.Period+"|"+dk]
			if !ok {
				t.Fatalf("%s: kutilmagan qator %s|%s", label, r.Period, dk)
			}
			want := []decimal.Decimal{c.in, c.out, c.in.Sub(c.out)}
			gotv := []string{r.Receipt["quantity"], r.Expense["quantity"], r.Turnover["quantity"]}
			names := []string{"receipt", "expense", "turnover"}
			if q.WithBalances {
				want = append(want, c.open, c.open.Add(c.in).Sub(c.out))
				gotv = append(gotv, r.Opening["quantity"], r.Closing["quantity"])
				names = append(names, "opening", "closing")
			}
			for i := range want {
				if !decimal.RequireFromString(gotv[i]).Equal(want[i]) {
					t.Errorf("%s: %s|%s %s = %s, kutilgan %s", label, r.Period, dk, names[i], gotv[i], want[i])
				}
			}
		}
		// Tartib: davr, keyin o'lchov.
		for i := 1; i < len(got); i++ {
			if got[i-1].Period > got[i].Period {
				t.Errorf("%s: tartib buzildi: %s > %s", label, got[i-1].Period, got[i].Period)
			}
		}
		return got
	}

	from, to := utc(2025, 12, 29, 0, 0, 0, 0), utc(2026, 4, 1, 0, 0, 0, 0)
	late := utc(2026, 2, 10, 12, 0, 0, 0)
	for name, e := range map[string]*Engine{"jamlanmasiz": b, "jamlanma bilan": a} {
		for _, level := range []string{storage.PeriodDay, storage.PeriodWeek, storage.PeriodMonth, storage.PeriodQuarter, storage.PeriodYear} {
			for _, bal := range []bool{false, true} {
				for _, byProduct := range []bool{false, true} {
					l := fmt.Sprintf("%s/%s/bal=%v/tovar=%v", name, level, bal, byProduct)
					check(l+"/oraliq", e, storage.RegisterPeriodTurnoverQuery{Period: level, From: &from, To: &to, WithBalances: bal}, byProduct, "")
					check(l+"/faqat from", e, storage.RegisterPeriodTurnoverQuery{Period: level, From: &late, WithBalances: bal}, byProduct, "")
					check(l+"/oraliqsiz", e, storage.RegisterPeriodTurnoverQuery{Period: level, WithBalances: bal}, byProduct, "")
				}
			}
		}
		// Filtr, HideZero, sahifalash (to'ldirishdan keyin).
		q := storage.RegisterPeriodTurnoverQuery{Period: storage.PeriodMonth, From: &from, To: &to, WithBalances: true}
		check(name+"/filtr", e, storage.RegisterPeriodTurnoverQuery{Period: storage.PeriodMonth, From: &from, To: &to, WithBalances: true, Filter: map[string]any{"product": p1}}, true, p1)
		fullRows := check(name+"/to'liq", e, q, true, "")
		pg := q
		pg.Limit, pg.Offset = 3, 2
		paged := check(name+"/sahifa", e, pg, true, "")
		if len(paged) != 3 || paged[0].Period != fullRows[2].Period || fmt.Sprint(paged[2].Dims) != fmt.Sprint(fullRows[4].Dims) {
			t.Errorf("%s: sahifa to'liq natijaning bo'lagi emas: %d qator", name, len(paged))
		}
		hz := q
		hz.HideZero = true
		hzRows := check(name+"/hidezero", e, hz, true, "")
		for _, r := range hzRows {
			if storage.IsZeroText(r.Receipt["quantity"]) && storage.IsZeroText(r.Expense["quantity"]) && storage.IsZeroText(r.Opening["quantity"]) {
				t.Errorf("%s: hidezero nol qatorni yashirmadi: %+v", name, r)
			}
		}
		if _, err := e.ListRegisterPeriodTurnover(ctx, storage.RegisterPeriodTurnoverQuery{Register: "Stock", Period: storage.PeriodRecorder, Resources: []string{"quantity"}, FillGaps: true}); err == nil {
			t.Errorf("%s: hujjat darajasida to'ldirish uchun xato kutilgandi", name)
		}
	}
}
