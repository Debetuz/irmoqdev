package query

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Buxgalteriya virtual jadvallari (Ledger.X.Balance / Turnover) — 4 variantda (SQLite/PostgreSQL x jamlanma bor/yo'q) bir xil natija va
// mavjud generatorlar (BatchGetLedgerBalances, ListLedgerTurnover) bilan mos ta'rif.

func ledgerRows(reg *metadata.SchemaRegistry) []storage.Record {
	ts := func(s string) time.Time {
		tm, _ := time.Parse(time.RFC3339, s)
		return tm
	}
	chart := reg.ChartsOfAccounts["Main"]
	acc := func(n string) string { return chart.AccountID(n).String() }
	rows := []struct {
		at, dt, kt, sdt, skt, amount string
	}{
		{"2026-01-10T00:00:00Z", "acc_2910", "acc_6010", `{"Items":"` + itemID(1) + `"}`, `{"Counterparties":"` + uCpA + `"}`, "1000.50"},
		{"2026-01-20T00:00:00Z", "acc_2910", "acc_6010", `{"Items":"` + itemID(2) + `"}`, `{"Counterparties":"` + uCpA + `"}`, "250.25"},
		{"2026-02-05T00:00:00Z", "acc_4010", "acc_9020", `{"Counterparties":"` + uCpB + `"}`, `{}`, "300.00"},
		{"2026-03-05T00:00:00Z", "acc_2910", "acc_6010", `{"Items":"` + itemID(1) + `"}`, `{"Counterparties":"` + uCpB + `"}`, "40.00"},
	}
	var recs []storage.Record
	for i, r := range rows {
		recs = append(recs, storage.Record{Table: postgres.LedgerTable("Journal"), ID: fmt.Sprintf("00000000-0000-4000-8000-0000000005%02d", i+1), Fields: map[string]any{
			"recorder_id": fmt.Sprintf("00000000-0000-4000-8000-0000000006%02d", i+1), "recorder_type": "Expense", "line_no": int64(1), "period": ts(r.at),
			"debit_account": acc(r.dt), "credit_account": acc(r.kt), "subconto_dt": r.sdt, "subconto_ct": r.skt, "amount": r.amount,
		}})
	}
	return recs
}

func TestExec_VirtualTables_Ledger(t *testing.T) {
	reg := demoReg(t)
	chart := reg.ChartsOfAccounts["Main"]
	acc := func(n string) string { return chart.AccountID(n).String() }
	backends := setupVirtual(t, reg, append(demoSeedWithStock(reg), ledgerRows(reg)...))

	bal := `SELECT l.account.code AS c, l.amount_debit AS d, l.amount_credit AS k, l.amount_balance AS b FROM Ledger.Journal.Balance(&AsOf) AS l ORDER BY c`
	all4 := "2910 | 1290.75 | 0.00 | 1290.75\n4010 | 300.00 | 0.00 | 300.00\n6010 | 0.00 | 1290.75 | -1290.75\n9020 | 0.00 | 300.00 | -300.00"
	cases := []qcase{
		{name: "balans 31.01", src: bal, args: map[string]any{"AsOf": "2026-01-31T23:59:59Z"}, want: "2910 | 1250.75 | 0.00 | 1250.75\n6010 | 0.00 | 1250.75 | -1250.75"},
		{name: "balans 31.03", src: bal, args: map[string]any{"AsOf": "2026-03-31T23:59:59Z"}, want: all4},
		{name: "balans aynan provodka lahzasida (<=)", src: bal, args: map[string]any{"AsOf": "2026-03-05T00:00:00Z"}, want: all4},
		{name: "balans NULL", src: bal, args: map[string]any{"AsOf": nil}, want: all4},
		{name: "balans hisob sharti", src: `SELECT l.amount_balance AS b FROM Ledger.Journal.Balance(&AsOf, account = &Acc) AS l`,
			args: map[string]any{"AsOf": "2026-03-31T23:59:59Z", "Acc": acc("acc_4010")}, want: "300.00"},
		{name: "aylanma subconto (Counterparties) bo'yicha", src: `SELECT l.account.code AS c, l.Counterparties.title AS cp, l.amount_debit AS d, l.amount_credit AS k, l.amount_turnover AS n FROM Ledger.Journal.Turnover(&From, &To, Counterparties, account = &Acc) AS l ORDER BY cp`,
			args: map[string]any{"From": "2026-01-01T00:00:00Z", "To": "2026-12-31T23:59:59Z", "Acc": acc("acc_6010")},
			want: "6010 | Alfa MChJ | 0.00 | 1250.75 | -1250.75\n6010 | Бета ООО | 0.00 | 40.00 | -40.00"},
		{name: "aylanma subconto (Items) va shart", src: `SELECT l.Items.title AS it, l.amount_debit AS d FROM Ledger.Journal.Turnover(&From, &To, Items, account = &Acc AND Items = &I) AS l`,
			args: map[string]any{"From": "2026-01-01T00:00:00Z", "To": "2026-12-31T23:59:59Z", "Acc": acc("acc_2910"), "I": itemID(1)}, want: "Ручка | 1040.50"},
		{name: "aylanma faqat mart", src: `SELECT l.account.code AS c, l.amount_debit AS d, l.amount_credit AS k FROM Ledger.Journal.Turnover(&From, &To) AS l ORDER BY c`,
			args: map[string]any{"From": "2026-03-01T00:00:00Z", "To": "2026-03-31T23:59:59Z"}, want: "2910 | 40.00 | 0.00\n6010 | 0.00 | 40.00"},
		{name: "balans + subconto (jamlanma yo'li ham)", src: `SELECT l.Counterparties.title AS cp, l.amount_credit AS k FROM Ledger.Journal.Balance(&AsOf, Counterparties, account = &Acc) AS l ORDER BY cp`,
			args: map[string]any{"AsOf": "2026-03-31T23:59:59Z", "Acc": acc("acc_6010")}, want: "Alfa MChJ | 1250.75\nБета ООО | 40.00"},
	}
	runCases(t, reg, backends, cases)

	// Mavjud generatorlar bilan bir xil ta'rif: BatchGetLedgerBalances, ListLedgerTurnover.
	ctx := context.Background()
	all := []string{acc("acc_2910"), acc("acc_4010"), acc("acc_6010"), acc("acc_9020")}
	bq, err := Prepare(`SELECT l.account AS a, l.amount_debit AS d, l.amount_credit AS k, l.amount_balance AS n FROM Ledger.Journal.Balance(&AsOf) AS l`, reg)
	if err != nil {
		t.Fatal(err)
	}
	for _, at := range []string{"2026-01-10T00:00:00Z", "2026-01-31T23:59:59.999999999Z", "2026-02-05T00:00:00Z", "2026-03-05T00:00:00Z", "2026-04-01T00:00:00Z"} {
		tm, _ := time.Parse(time.RFC3339Nano, at)
		for _, b := range backends {
			want, err := b.eng.BatchGetLedgerBalances(ctx, storage.LedgerBalanceQuery{Ledger: "Journal", Resources: []string{"amount"}, Accounts: all, AsOf: &tm})
			if err != nil {
				t.Fatalf("[%s] BatchGetLedgerBalances: %v", b.name, err)
			}
			res, err := b.eng.RunQuery(ctx, bq, map[string]any{"AsOf": tm}, storage.QueryOptions{})
			if err != nil {
				t.Fatalf("[%s] RunQuery: %v", b.name, err)
			}
			if len(res.Rows) != len(want) {
				t.Errorf("[%s] AsOf=%s: hisoblar %d (so'rov), %d (BatchGetLedgerBalances)", b.name, at, len(res.Rows), len(want))
			}
			for _, r := range res.Rows {
				w, ok := want[fmt.Sprint(r[0])]
				if !ok || !decimal.RequireFromString(r[1].(string)).Equal(decimal.RequireFromString(w.Debit["amount"])) ||
					!decimal.RequireFromString(r[2].(string)).Equal(decimal.RequireFromString(w.Credit["amount"])) ||
					!decimal.RequireFromString(r[3].(string)).Equal(decimal.RequireFromString(w.Net["amount"])) {
					t.Errorf("[%s] AsOf=%s: %v, kutilgan %+v", b.name, at, r, w)
				}
			}
		}
	}

	tq, err := Prepare(`SELECT l.account AS a, l.Counterparties AS cp, l.amount_debit AS d, l.amount_credit AS k FROM Ledger.Journal.Turnover(&From, &To, Counterparties) AS l`, reg)
	if err != nil {
		t.Fatal(err)
	}
	from, _ := time.Parse(time.RFC3339, "2026-01-15T00:00:00Z")
	to, _ := time.Parse(time.RFC3339, "2026-03-05T00:00:00Z")
	for _, b := range backends {
		want, err := b.eng.ListLedgerTurnover(ctx, storage.LedgerTurnoverQuery{Ledger: "Journal", Resources: []string{"amount"}, SubcontoBy: []string{"Counterparties"}, From: &from, To: &to})
		if err != nil {
			t.Fatalf("[%s] ListLedgerTurnover: %v", b.name, err)
		}
		wantM := map[string][2]decimal.Decimal{}
		for _, r := range want {
			d, k := decimal.RequireFromString(r.DebitTurnover["amount"]), decimal.RequireFromString(r.CreditTurnover["amount"])
			if d.IsZero() && k.IsZero() {
				continue // faqat boshlang'ich qoldiqli qatorlar davr aylanmasida chiqmaydi
			}
			wantM[r.Account+"|"+r.Subconto["Counterparties"]] = [2]decimal.Decimal{d, k}
		}
		res, err := b.eng.RunQuery(ctx, tq, map[string]any{"From": from, "To": to}, storage.QueryOptions{})
		if err != nil {
			t.Fatalf("[%s] RunQuery: %v", b.name, err)
		}
		if len(res.Rows) != len(wantM) {
			t.Errorf("[%s] aylanma qatorlari %d (so'rov), %d (ListLedgerTurnover)", b.name, len(res.Rows), len(wantM))
		}
		for _, r := range res.Rows {
			cp := ""
			if r[1] != nil {
				cp = fmt.Sprint(r[1])
			}
			w, ok := wantM[fmt.Sprint(r[0])+"|"+cp]
			if !ok || !decimal.RequireFromString(r[2].(string)).Equal(w[0]) || !decimal.RequireFromString(r[3].(string)).Equal(w[1]) {
				t.Errorf("[%s] aylanma %v, kutilgan %v", b.name, r, w)
			}
		}
	}
}

func TestResolve_LedgerVirtual(t *testing.T) {
	reg := demoReg(t)
	pq, err := Prepare(`SELECT l.account.code AS c, l.Counterparties.title AS t, l.amount_balance AS b FROM Ledger.Journal.Balance(&AsOf, Counterparties, account = &A) AS l`, reg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pq.Dump(), "virtual:ledger_balance:Journal(") || pq.Params[1].Type.Kind != storage.ValUUID {
		t.Errorf("reja: %s %+v", pq.Dump(), pq.Params)
	}
	for src, msg := range map[string]string{
		`SELECT l.account FROM Ledger.Journal.Balance(&A, Counterparties, Counterparties) AS l`: "takrorlandi",
		`SELECT l.account FROM Ledger.Journal.Balance(&A, Items, nomalum = 1) AS l`:             "topilmadi",
		`SELECT l.account FROM Ledger.Journal.Turnover(&A) AS l`:                                "tugash sanasi",
		`SELECT l.account FROM Ledger.Nomalum.Balance(&A) AS l`:                                 "topilmadi",
		`SELECT l.account FROM Ledger.Journal.Balance(&A, amount > 1) AS l`:                     "topilmadi",
	} {
		if _, err := Prepare(src, reg); err == nil || !strings.Contains(err.Error(), msg) {
			t.Errorf("%s: xato %v, %q kutilgan", src, err, msg)
		}
	}
}
