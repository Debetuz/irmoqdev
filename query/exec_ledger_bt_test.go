package query

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/storage"
)

// Ledger.X.BalanceAndTurnover — buxgalteriya "ОстаткиИОбороты" (2026-12-15): barcha backend variantlarida (SQLite/PostgreSQL x
// jamlanma bor/yo'q) bir xil natija; oxirgi qoldiq Balance(&To) bilan, aylanma Turnover(&From, &To) bilan mos.
func TestExec_VirtualTables_LedgerBalanceAndTurnover(t *testing.T) {
	reg := demoReg(t)
	chart := reg.ChartsOfAccounts["Main"]
	acc := func(n string) string { return chart.AccountID(n).String() }
	backends := setupVirtual(t, reg, append(demoSeedWithStock(reg), ledgerRows(reg)...))

	all := `SELECT l.account.code AS c, l.amount_opening AS o, l.amount_opening_dt AS odt, l.amount_opening_ct AS oct,
		l.amount_debit AS d, l.amount_credit AS k, l.amount_closing AS z, l.amount_closing_dt AS zdt, l.amount_closing_ct AS zct
		FROM Ledger.Journal.BalanceAndTurnover(&From, &To) AS l ORDER BY c`
	cases := []qcase{
		{name: "fevral: yanvar qoldig'i + fevral aylanmasi", src: all,
			args: map[string]any{"From": "2026-02-01T00:00:00Z", "To": "2026-02-28T23:59:59Z"},
			want: "2910 | 1250.75 | 1250.75 | 0.00 | 0.00 | 0.00 | 1250.75 | 1250.75 | 0.00\n" +
				"4010 | 0.00 | 0.00 | 0.00 | 300.00 | 0.00 | 300.00 | 300.00 | 0.00\n" +
				"6010 | -1250.75 | 0.00 | 1250.75 | 0.00 | 0.00 | -1250.75 | 0.00 | 1250.75\n" +
				"9020 | 0.00 | 0.00 | 0.00 | 0.00 | 300.00 | -300.00 | 0.00 | 300.00"},
		{name: "chegaralarsiz: qoldiq nol, aylanma hammasi", src: all,
			args: map[string]any{"From": nil, "To": nil},
			want: "2910 | 0.00 | 0.00 | 0.00 | 1290.75 | 0.00 | 1290.75 | 1290.75 | 0.00\n" +
				"4010 | 0.00 | 0.00 | 0.00 | 300.00 | 0.00 | 300.00 | 300.00 | 0.00\n" +
				"6010 | 0.00 | 0.00 | 0.00 | 0.00 | 1290.75 | -1290.75 | 0.00 | 1290.75\n" +
				"9020 | 0.00 | 0.00 | 0.00 | 0.00 | 300.00 | -300.00 | 0.00 | 300.00"},
		{name: "provodka aynan From lahzasida — aylanmaga kiradi", src: `SELECT l.amount_opening AS o, l.amount_debit AS d FROM Ledger.Journal.BalanceAndTurnover(&From, &To, account = &A) AS l`,
			args: map[string]any{"From": "2026-03-05T00:00:00Z", "To": nil, "A": acc("acc_2910")}, want: "1250.75 | 40.00"},
		{name: "subconto (kontragent) bo'yicha, ta'minotchi hisobi", src: `SELECT l.Counterparties.title AS cp, l.amount_opening_ct AS oct, l.amount_credit AS k, l.amount_closing_ct AS zct
			FROM Ledger.Journal.BalanceAndTurnover(&From, &To, Counterparties, account = &A) AS l ORDER BY cp`,
			args: map[string]any{"From": "2026-03-01T00:00:00Z", "To": "2026-03-31T23:59:59Z", "A": acc("acc_6010")},
			want: "Alfa MChJ | 1250.75 | 0.00 | 1250.75\nБета ООО | 0.00 | 40.00 | 40.00"},
		{name: "subconto sharti", src: `SELECT l.Items.title AS it, l.amount_opening AS o, l.amount_debit AS d, l.amount_closing AS z
			FROM Ledger.Journal.BalanceAndTurnover(&From, &To, Items, Items = &I) AS l`,
			args: map[string]any{"From": "2026-02-01T00:00:00Z", "To": nil, "I": itemID(1)}, want: "Ручка | 1000.50 | 40.00 | 1040.50"},
	}
	runCases(t, reg, backends, cases)

	// Balance va Turnover bilan moslik (turli davrlar, barcha backendlar).
	ctx := context.Background()
	bt, err := Prepare(`SELECT l.account AS a, l.amount_debit AS d, l.amount_credit AS k, l.amount_closing AS z FROM Ledger.Journal.BalanceAndTurnover(&From, &To) AS l`, reg)
	if err != nil {
		t.Fatal(err)
	}
	tq, err := Prepare(`SELECT l.account AS a, l.amount_debit AS d, l.amount_credit AS k FROM Ledger.Journal.Turnover(&From, &To) AS l`, reg)
	if err != nil {
		t.Fatal(err)
	}
	bq, err := Prepare(`SELECT l.account AS a, l.amount_balance AS b FROM Ledger.Journal.Balance(&To) AS l`, reg)
	if err != nil {
		t.Fatal(err)
	}
	dec := func(v any) decimal.Decimal { return decimal.RequireFromString(v.(string)) }
	for _, rng := range [][2]string{{"2026-01-15T00:00:00Z", "2026-02-10T00:00:00Z"}, {"2026-02-01T00:00:00Z", "2026-03-31T23:59:59Z"}, {"2026-03-06T00:00:00Z", "2026-12-31T00:00:00Z"}} {
		from, _ := time.Parse(time.RFC3339, rng[0])
		to, _ := time.Parse(time.RFC3339, rng[1])
		args := map[string]any{"From": from, "To": to}
		for _, b := range backends {
			run := func(q *storage.PlanQuery, args map[string]any) [][]any {
				res, err := b.eng.RunQuery(ctx, q, args, storage.QueryOptions{})
				if err != nil {
					t.Fatalf("[%s] %v", b.name, err)
				}
				return res.Rows
			}
			turn := map[string][2]decimal.Decimal{}
			for _, r := range run(tq, args) {
				turn[fmt.Sprint(r[0])] = [2]decimal.Decimal{dec(r[1]), dec(r[2])}
			}
			bal := map[string]decimal.Decimal{}
			for _, r := range run(bq, map[string]any{"To": to}) {
				bal[fmt.Sprint(r[0])] = dec(r[1])
			}
			for _, r := range run(bt, args) {
				a := fmt.Sprint(r[0])
				if tv := turn[a]; !tv[0].Equal(dec(r[1])) || !tv[1].Equal(dec(r[2])) {
					t.Errorf("[%s] %v %s: aylanma %s/%s, Turnover %s/%s", b.name, rng, a, r[1], r[2], tv[0], tv[1])
				}
				if !bal[a].Equal(dec(r[3])) {
					t.Errorf("[%s] %v %s: closing %s, Balance %s", b.name, rng, a, r[3], bal[a])
				}
			}
		}
	}
}
