package query

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/storage"
)

// Ledger.X.TurnoverDrCr — korrespondensiya aylanmasi: 4 variantda (SQLite/PostgreSQL x jamlanma bor/yo'q) bir xil natija,
// va Turnover bilan mos: debet hisob bo'yicha yig'indi = amount_debit, kredit hisob bo'yicha = amount_credit.
func TestExec_VirtualTables_LedgerDrCr(t *testing.T) {
	reg := demoReg(t)
	chart := reg.ChartsOfAccounts["Main"]
	acc := func(n string) string { return chart.AccountID(n).String() }
	backends := setupVirtual(t, reg, append(demoSeedWithStock(reg), ledgerRows(reg)...))
	year := map[string]any{"From": "2026-01-01T00:00:00Z", "To": "2026-12-31T23:59:59Z"}

	cases := []qcase{
		{name: "korrespondensiya, yil", src: `SELECT l.debit_account.code AS dt, l.credit_account.code AS kt, l.amount_turnover AS s FROM Ledger.Journal.TurnoverDrCr(&From, &To) AS l ORDER BY dt, kt`,
			args: year, want: "2910 | 6010 | 1290.75\n4010 | 9020 | 300.00"},
		{name: "oy bo'yicha", src: `SELECT l.period AS p, l.debit_account.code AS dt, l.credit_account.code AS kt, l.amount_turnover AS s FROM Ledger.Journal.TurnoverDrCr(&From, &To, month) AS l ORDER BY p`,
			args: year, want: "2026-01 | 2910 | 6010 | 1250.75\n2026-02 | 4010 | 9020 | 300.00\n2026-03 | 2910 | 6010 | 40.00"},
		{name: "subconto ikki tomonda", src: `SELECT l.debit_account.code AS dt, l.Counterparties_dt.title AS cd, l.Counterparties_ct.title AS ck, l.amount_turnover AS s FROM Ledger.Journal.TurnoverDrCr(&From, &To, Counterparties) AS l ORDER BY dt, ck`,
			args: year, want: "2910 | NULL | Alfa MChJ | 1250.75\n2910 | NULL | Бета ООО | 40.00\n4010 | Бета ООО | NULL | 300.00"},
		{name: "shart: debet hisob", src: `SELECT l.credit_account.code AS kt, l.amount_turnover AS s FROM Ledger.Journal.TurnoverDrCr(&From, &To, debit_account = &A) AS l`,
			args: map[string]any{"From": nil, "To": nil, "A": acc("acc_4010")}, want: "9020 | 300.00"},
		{name: "davr: faqat yanvar ikkinchi yarmi", src: `SELECT l.amount_turnover AS s FROM Ledger.Journal.TurnoverDrCr(&From, &To) AS l`,
			args: map[string]any{"From": "2026-01-15T00:00:00Z", "To": "2026-01-31T23:59:59Z"}, want: "250.25"},
		{name: "subconto sharti", src: `SELECT l.Items_dt.title AS it, l.amount_turnover AS s FROM Ledger.Journal.TurnoverDrCr(&From, &To, Items, Items_dt = &I) AS l`,
			args: map[string]any{"From": nil, "To": nil, "I": itemID(1)}, want: "Ручка | 1040.50"},
	}
	runCases(t, reg, backends, cases)

	// Turnover bilan moslik.
	ctx := context.Background()
	dq, err := Prepare(`SELECT l.debit_account AS a, SUM(l.amount_turnover) AS s FROM Ledger.Journal.TurnoverDrCr(&From, &To) AS l GROUP BY l.debit_account`, reg)
	if err != nil {
		t.Fatal(err)
	}
	cq, err := Prepare(`SELECT l.credit_account AS a, SUM(l.amount_turnover) AS s FROM Ledger.Journal.TurnoverDrCr(&From, &To) AS l GROUP BY l.credit_account`, reg)
	if err != nil {
		t.Fatal(err)
	}
	tq, err := Prepare(`SELECT l.account AS a, l.amount_debit AS d, l.amount_credit AS k FROM Ledger.Journal.Turnover(&From, &To) AS l`, reg)
	if err != nil {
		t.Fatal(err)
	}
	for _, rng := range [][2]string{{"2026-01-01T00:00:00Z", "2026-12-31T23:59:59Z"}, {"2026-01-15T00:00:00Z", "2026-03-05T00:00:00Z"}, {"2026-02-01T00:00:00Z", "2026-02-28T23:59:59Z"}} {
		from, _ := time.Parse(time.RFC3339, rng[0])
		to, _ := time.Parse(time.RFC3339, rng[1])
		args := map[string]any{"From": from, "To": to}
		for _, b := range backends {
			run := func(q *storage.PlanQuery) map[string]decimal.Decimal {
				res, err := b.eng.RunQuery(ctx, q, args, storage.QueryOptions{})
				if err != nil {
					t.Fatalf("[%s] %v", b.name, err)
				}
				m := map[string]decimal.Decimal{}
				for _, r := range res.Rows {
					m[fmt.Sprint(r[0])] = decimal.RequireFromString(r[1].(string))
				}
				return m
			}
			dm, cm := run(dq), run(cq)
			res, err := b.eng.RunQuery(ctx, tq, args, storage.QueryOptions{})
			if err != nil {
				t.Fatalf("[%s] %v", b.name, err)
			}
			for _, r := range res.Rows {
				a := fmt.Sprint(r[0])
				d, k := decimal.RequireFromString(r[1].(string)), decimal.RequireFromString(r[2].(string))
				if !d.Equal(dm[a]) || !k.Equal(cm[a]) {
					t.Errorf("[%s] %v: Turnover d=%s k=%s, TurnoverDrCr d=%s k=%s", b.name, rng, d, k, dm[a], cm[a])
				}
			}
		}
	}

	for src, msg := range map[string]string{
		`SELECT l.debit_account FROM Ledger.Journal.TurnoverDrCr(&A) AS l`:                   "tugash sanasi",
		`SELECT l.debit_account FROM Ledger.Journal.TurnoverDrCr(&A, &B, Items, Items) AS l`: "takrorlandi",
		`SELECT l.account FROM Ledger.Journal.TurnoverDrCr(&A, &B) AS l`:                     "account",
		`SELECT l.debit_account FROM Ledger.Journal.TurnoverDrCr(&A, &B, amount > 1) AS l`:   "amount",
	} {
		if _, err := Prepare(src, reg); err == nil || !strings.Contains(err.Error(), msg) {
			t.Errorf("%s: xato %v, %q kutilgan", src, err, msg)
		}
	}
}
