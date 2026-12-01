package postgres

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/storage"
)

// Buxgalteriya registri jamlanmalari (2026-09-19): jamlanma yo'li == "lyotda"
// yo'li (aylanma-saldo va hisob balansi), delta yangilash (yozish, Unpost, orqa
// sana), check/rebuild/sync. Stsenariy SQLite testi bilan bir xil
// (storage/sqlite/ledger_totals_test.go).

func TestIntegration_LedgerTotals_EqualsOnTheFly(t *testing.T) {
	db := testDB(t)
	reg := mustLoadIntegrationSchema(t)
	freshSchema(t, db, reg)
	a := NewEngine(db)
	a.ConfigureTotals(reg)
	b := NewEngine(db) // jamlanmasiz o'quvchi: provodkalardan "lyotda" hisoblaydi
	ctx := context.Background()

	cash, recv, income := newUUID(), newUUID(), newUUID()
	for _, r := range []storage.Record{
		{Table: ChartTable("Main"), ID: cash, Fields: map[string]any{"name": "acc_cash", "code": "50", "title": "Kassa", "is_group": false, "is_active": true, "parent_id": nil}},
		{Table: ChartTable("Main"), ID: recv, Fields: map[string]any{"name": "acc_recv", "code": "62", "title": "Debitorlar", "is_group": false, "is_active": true, "parent_id": nil}},
		{Table: ChartTable("Main"), ID: income, Fields: map[string]any{"name": "acc_income", "code": "90", "title": "Daromad", "is_group": false, "is_active": true, "parent_id": nil}},
	} {
		if err := a.Insert(ctx, r); err != nil {
			t.Fatalf("hisob: %v", err)
		}
	}
	docs := map[string]string{"A": newUUID(), "B": newUUID(), "C": newUUID(), "D": newUUID()}
	entry := func(doc string, line int64, at time.Time, dt, ct, subDt, subCt, amount string) storage.Record {
		return storage.Record{Table: LedgerTable("JournalEntry"), ID: newUUID(), Fields: map[string]any{
			"recorder_id": doc, "recorder_type": "Expense", "line_no": line, "period": at,
			"debit_account": dt, "credit_account": ct, "subconto_dt": subDt, "subconto_ct": subCt, "amount": amount,
		}}
	}
	write := func(recs ...storage.Record) {
		t.Helper()
		tx, err := a.BeginTx(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := tx.BulkInsert(ctx, LedgerTable("JournalEntry"), recs); err != nil {
			_ = tx.Rollback(ctx)
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	// Oy chegaralari, bir hisob ichida subconto o'tkazmasi (debet == kredit hisob),
	// storno (manfiy), orqa sana.
	write(
		entry(docs["A"], 1, utc(2026, 9, 1, 0, 0, 0, 0), cash, recv, `{}`, `{"Counterparties":"A"}`, "100.00"),
		entry(docs["A"], 2, utc(2026, 9, 15, 12, 0, 0, 0), recv, income, `{"Counterparties":"A"}`, `{}`, "30.00"),
		entry(docs["A"], 3, utc(2026, 9, 30, 23, 59, 59, 999999999), recv, recv, `{"Counterparties":"B"}`, `{"Counterparties":"A"}`, "12.50"),
	)
	write(
		entry(docs["B"], 1, utc(2026, 10, 1, 0, 0, 0, 0), recv, income, `{"Counterparties":"B"}`, `{}`, "70.50"),
		entry(docs["B"], 2, utc(2026, 10, 20, 8, 0, 0, 0), cash, recv, `{}`, `{"Counterparties":"B"}`, "20.00"),
		entry(docs["B"], 3, utc(2026, 10, 21, 8, 0, 0, 0), recv, income, `{"Counterparties":"A"}`, `{}`, "-5.00"),
	)
	write(entry(docs["C"], 1, utc(2026, 8, 31, 23, 59, 59, 999999999), cash, recv, `{}`, `{"Counterparties":"C"}`, "10.00"))
	write(entry(docs["D"], 1, utc(2026, 11, 3, 10, 0, 0, 0), recv, income, `{"Counterparties":"C"}`, `{}`, "5.00"))

	sameMap := func(label string, got, want map[string]string) {
		t.Helper()
		for k, w := range want {
			g, ok := got[k]
			if !ok || !decimal.RequireFromString(g).Equal(decimal.RequireFromString(w)) {
				t.Errorf("%s: %s = %q, kutilgan %q", label, k, g, w)
			}
		}
	}
	instants := []time.Time{
		utc(2026, 8, 1, 0, 0, 0, 0), utc(2026, 8, 31, 23, 59, 59, 999999999), utc(2026, 9, 1, 0, 0, 0, 0),
		utc(2026, 9, 1, 0, 0, 0, 1), utc(2026, 9, 15, 12, 0, 0, 0), utc(2026, 9, 30, 23, 59, 59, 999999999),
		utc(2026, 10, 1, 0, 0, 0, 0), utc(2026, 10, 25, 0, 0, 0, 0), utc(2026, 11, 3, 10, 0, 0, 0), utc(2027, 1, 1, 0, 0, 0, 0),
	}
	verify := func(stage string) {
		t.Helper()
		// 1) Hisob balansi: hozirgacha va har AsOf lahzasida.
		accounts := []string{cash, recv, income}
		bal := func(label string, asOf *time.Time) {
			t.Helper()
			q := storage.LedgerBalanceQuery{Ledger: "JournalEntry", Resources: []string{"amount"}, Accounts: accounts, AsOf: asOf}
			got, err := a.BatchGetLedgerBalances(ctx, q)
			if err != nil {
				t.Fatalf("%s: jamlanma yo'li: %v", label, err)
			}
			want, err := b.BatchGetLedgerBalances(ctx, q)
			if err != nil {
				t.Fatalf("%s: lyotda yo'li: %v", label, err)
			}
			if len(got) != len(want) {
				t.Fatalf("%s: hisoblar soni %d != %d\n got=%v\nwant=%v", label, len(got), len(want), got, want)
			}
			for acc, w := range want {
				sameMap(label+" debit", got[acc].Debit, w.Debit)
				sameMap(label+" credit", got[acc].Credit, w.Credit)
				sameMap(label+" net", got[acc].Net, w.Net)
			}
		}
		bal(stage+"/balans hozirgacha", nil)
		for i, at := range instants {
			at := at
			bal(fmt.Sprintf("%s/balans asof#%d", stage, i), &at)
		}
		// 2) Aylanma-saldo: turli diapazon, guruhlash, filtr.
		turnover := func(label string, q storage.LedgerTurnoverQuery) {
			t.Helper()
			q.Ledger, q.Resources = "JournalEntry", []string{"amount"}
			got, err := a.ListLedgerTurnover(ctx, q)
			if err != nil {
				t.Fatalf("%s: jamlanma yo'li: %v", label, err)
			}
			want, err := b.ListLedgerTurnover(ctx, q)
			if err != nil {
				t.Fatalf("%s: lyotda yo'li: %v", label, err)
			}
			if len(got) != len(want) {
				t.Fatalf("%s: qatorlar soni %d != %d\n got=%+v\nwant=%+v", label, len(got), len(want), got, want)
			}
			for i := range got {
				if got[i].Account != want[i].Account || fmt.Sprint(got[i].Subconto) != fmt.Sprint(want[i].Subconto) {
					t.Fatalf("%s: tartib/kalit farq qildi: %+v != %+v", label, got[i], want[i])
				}
				sameMap(label+" opening", got[i].Opening, want[i].Opening)
				sameMap(label+" dt", got[i].DebitTurnover, want[i].DebitTurnover)
				sameMap(label+" ct", got[i].CreditTurnover, want[i].CreditTurnover)
				sameMap(label+" closing", got[i].Closing, want[i].Closing)
			}
		}
		by := []string{"Counterparties"}
		turnover(stage+"/hammasi", storage.LedgerTurnoverQuery{SubcontoBy: by})
		turnover(stage+"/hisob kesimida", storage.LedgerTurnoverQuery{})
		turnover(stage+"/hidezero", storage.LedgerTurnoverQuery{SubcontoBy: by, HideZero: true})
		turnover(stage+"/filtr", storage.LedgerTurnoverQuery{SubcontoBy: by, Subconto: map[string]string{"Counterparties": "A"}})
		turnover(stage+"/hisoblar", storage.LedgerTurnoverQuery{SubcontoBy: by, Accounts: []string{recv}})
		for i, from := range instants {
			for j, to := range instants {
				from, to := from, to
				if i%3 != 0 && j%3 != 1 { // barcha juftliklar kerak emas — chegara kombinatsiyalari yetarli
					continue
				}
				turnover(fmt.Sprintf("%s/diapazon#%d-%d", stage, i, j), storage.LedgerTurnoverQuery{SubcontoBy: by, From: &from, To: &to})
			}
			turnover(fmt.Sprintf("%s/faqat from#%d", stage, i), storage.LedgerTurnoverQuery{SubcontoBy: by, From: &from})
			turnover(fmt.Sprintf("%s/faqat to#%d", stage, i), storage.LedgerTurnoverQuery{SubcontoBy: by, To: &from})
		}
	}
	verify("yozilgach")
	if mm, err := a.CheckTotals(ctx); err != nil || len(mm) != 0 {
		t.Fatalf("CheckTotals (yozilgach): %v err=%v", mm, err)
	}

	// Unpost: hujjat B provodkalari o'chiriladi (delta manfiy).
	tx, err := a.BeginTx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	n, err := tx.DeleteWhere(ctx, LedgerTable("JournalEntry"), []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: docs["B"]}})
	if err != nil || n != 3 {
		t.Fatalf("DeleteWhere: n=%d err=%v", n, err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	verify("Unpost'dan keyin")
	write(entry(docs["B"], 1, utc(2026, 9, 10, 8, 0, 0, 0), cash, income, `{}`, `{}`, "3.00"))
	verify("qayta o'tkazilgach")
	if mm, err := a.CheckTotals(ctx); err != nil || len(mm) != 0 {
		t.Fatalf("CheckTotals (Unpost/qayta): %v err=%v", mm, err)
	}

	// Engine.Insert (tranzaksiyasiz chaqiruv) ham jamlanmani yangilaydi.
	if err := a.Insert(ctx, entry(docs["D"], 2, utc(2026, 9, 5, 1, 0, 0, 0), income, cash, `{}`, `{}`, "1.25")); err != nil {
		t.Fatal(err)
	}
	verify("Engine.Insert'dan keyin")

	// check nomuvofiqlikni topadi, rebuild tuzatadi.
	if _, err := db.ExecContext(ctx, "UPDATE "+LedgerTotalsTable("JournalEntry")+" SET amount_dt = 999 WHERE month = '2026-09' AND account = $1 AND subconto = '{}'::jsonb", cash); err != nil {
		t.Fatal(err)
	}
	mm, err := a.CheckTotals(ctx)
	if err != nil || len(mm) != 1 || mm[0].Month != "2026-09" || mm[0].Actual["amount_dt"] != "999.00" {
		t.Fatalf("CheckTotals buzilishni topmadi: %+v err=%v", mm, err)
	}
	if err := a.RebuildLedgerTotals(ctx, "JournalEntry"); err != nil {
		t.Fatal(err)
	}
	if mm, err = a.CheckTotals(ctx); err != nil || len(mm) != 0 {
		t.Fatalf("rebuild'dan keyin: %+v err=%v", mm, err)
	}
	verify("rebuild'dan keyin")

	// SyncTotals: jamlanma bo'sh, provodkalar bor -> qayta quriladi.
	if _, err := db.ExecContext(ctx, "DELETE FROM "+LedgerTotalsTable("JournalEntry")); err != nil {
		t.Fatal(err)
	}
	if err := a.SyncTotals(ctx); err != nil {
		t.Fatal(err)
	}
	verify("SyncTotals'dan keyin")
}
