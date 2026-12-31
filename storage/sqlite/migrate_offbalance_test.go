package sqlite

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

func offBalanceReg(t *testing.T, off bool) *metadata.SchemaRegistry {
	t.Helper()
	mark := ""
	if off {
		mark = ", off_balance: true"
	}
	reg, err := metadata.LoadFS(fstest.MapFS{
		"charts/main.yaml": {Data: []byte("kind: chart_of_accounts\nname: Main\naccounts:\n  - {name: acc_50, code: \"5010\", title: Kassa}\n  - {name: acc_85, code: \"8500\", title: Kapital}\n" +
			"  - {name: grp, code: \"001\", title: Ijaradagi, is_group: true" + mark + "}\n")},
		"accounting_registers/journal.yaml": {Data: []byte("kind: accounting_register\nname: Journal\nchart: Main\nresources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\ntotals: {enabled: true}\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

// Işlab turgan bazada birinçi balansdan taşqari hisob paydo böldi: provodka jadvalida debet va kredit NULL qabul qiladi,
// eski provodka va jamlanma joyida, dasturda qöşilgan hisob guruhining belgisini oladi.
func TestMigrate_OffBalance(t *testing.T) {
	ctx := context.Background()
	e := openMigTestEngine(t)
	v1, v2 := offBalanceReg(t, false), offBalanceReg(t, true)
	setup := func(reg *metadata.SchemaRegistry) []MigrateChange {
		t.Helper()
		cs, err := MigrateSchema(ctx, e, reg, false)
		if err != nil {
			t.Fatal(err)
		}
		if err := SeedAllChartsOfAccounts(ctx, e.db, reg); err != nil {
			t.Fatal(err)
		}
		if err := e.ConfigureTotals(reg); err != nil {
			t.Fatal(err)
		}
		return cs
	}
	ddl, err := GenerateDDL(v1)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(ddl.Statements(), "\n"), "off_balance") {
		t.Error("balansdan taşqari hisobi yöq rejada ustun bor")
	}
	if err := ApplyDDL(ctx, e.db, ddl.Statements()); err != nil {
		t.Fatal(err)
	}
	setup(v1)
	chart := v1.ChartsOfAccounts["Main"]
	const sub, deep = "00000000-0000-0000-0000-0000000000d1", "00000000-0000-0000-0000-0000000000d2"
	for _, a := range [][]any{{sub, "001.1", chart.AccountID("grp").String(), true}, {deep, "001.1.1", sub, false}} {
		if err := e.Insert(ctx, storage.Record{Table: "chart_main", ID: a[0].(string), Fields: map[string]any{"code": a[1], "title": "x", "parent_id": a[2],
			"is_group": a[3], "is_active": true, "predefined": false, "required_subconto": "[]"}}); err != nil {
			t.Fatal(err)
		}
	}
	n := 0
	post := func(dt, ct any, amount string) error {
		n++
		tx, err := e.BeginTx(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if err := tx.BulkInsert(ctx, "ledger_journal", []storage.Record{{Table: "ledger_journal", ID: fmt.Sprintf("00000000-0000-0000-0000-%012d", n), Fields: map[string]any{
			"recorder_id": fmt.Sprintf("00000000-0000-0000-0001-%012d", n), "recorder_type": "X", "line_no": int64(1), "period": time.Date(2026, 1, n, 0, 0, 0, 0, time.UTC),
			"debit_account": dt, "credit_account": ct, "subconto_dt": "{}", "subconto_ct": "{}", "amount": amount}}}); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	a50, a85 := chart.AccountID("acc_50").String(), chart.AccountID("acc_85").String()
	if err := post(a50, a85, "5.00"); err != nil {
		t.Fatal(err)
	}
	if err := post(deep, nil, "1.00"); err == nil {
		t.Error("oddiy rejada böş tomon qabul qilindi")
	}

	if got := optionalChanges(setup(v2)); !strings.Contains(got, "ledger_journal.credit_account") || !strings.Contains(got, "ledger_journal.debit_account") || !strings.Contains(got, "chart_main.off_balance") {
		t.Errorf("özgarişlar: %s", got)
	}
	recs, err := e.Find(ctx, storage.Query{Table: "chart_main"})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range recs {
		if want := strings.HasPrefix(r.Fields["code"].(string), "001"); r.Fields["off_balance"] != want {
			t.Errorf("%v: off_balance = %v", r.Fields["code"], r.Fields["off_balance"])
		}
	}
	if err := post(deep, nil, "960.00"); err != nil {
		t.Fatalf("balansdan taşqari provodka: %v", err)
	}
	check := func() {
		t.Helper()
		if mm, err := e.CheckTotals(ctx); err != nil || len(mm) != 0 {
			t.Errorf("jamlanma: %+v %v", mm, err)
		}
		bal, err := e.BatchGetLedgerBalances(ctx, storage.LedgerBalanceQuery{Ledger: "Journal", Resources: []string{"amount"}, Accounts: []string{deep, a50, a85}})
		if err != nil || bal[deep].Net["amount"] != "960.00" || bal[a50].Net["amount"] != "5.00" || bal[a85].Net["amount"] != "-5.00" {
			t.Errorf("qoldiq: %+v %v", bal, err)
		}
	}
	check()
	if err := e.RebuildLedgerTotals(ctx, "Journal"); err != nil {
		t.Fatal(err)
	}
	check()
	if again := setup(v2); len(again) != 0 {
		t.Errorf("ikkinçi migratsiya: %+v", again)
	}
}

// Belgi almaşişi eski provodkani buzsa rad etiladi va reja avvalgidek qoladi; buzmasa - yoziladi. Oxirgi belgi olib
// taşlanganda bazada eski belgi qolmaydi; YAML'dan çiqarilgan hisob otasining belgisini oladi.
func TestSeed_OffBalanceMarks(t *testing.T) {
	ctx := context.Background()
	load := func(accounts string) *metadata.SchemaRegistry {
		t.Helper()
		reg, err := metadata.LoadFS(fstest.MapFS{
			"charts/main.yaml":                  {Data: []byte("kind: chart_of_accounts\nname: Main\naccounts:\n" + accounts)},
			"accounting_registers/journal.yaml": {Data: []byte("kind: accounting_register\nname: Journal\nchart: Main\nresources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n")},
		}, ".")
		if err != nil {
			t.Fatal(err)
		}
		return reg
	}
	const cash, capital = "  - {name: a50, code: \"5010\", title: K}\n", "  - {name: a85, code: \"8500\", title: S}\n"
	const grp, child = "  - {name: grp, code: \"001\", title: G, is_group: true}\n", "  - {name: sub, code: \"001.1\", title: C, parent: grp}\n"
	const other = "  - {name: other, code: \"009\", title: O, off_balance: true}\n"
	off := func(s string) string { return strings.Replace(s, "}", ", off_balance: true}", 1) }
	base := load(cash + capital + grp + child + other)

	e := openMigTestEngine(t)
	ddl, err := GenerateDDL(base)
	if err != nil {
		t.Fatal(err)
	}
	if err := ApplyDDL(ctx, e.db, ddl.Statements()); err != nil {
		t.Fatal(err)
	}
	seed := func(accounts string) error { return SeedAllChartsOfAccounts(ctx, e.db, load(accounts)) }
	marks := func() string {
		t.Helper()
		recs, err := e.Find(ctx, storage.Query{Table: "chart_main", OrderBy: []string{"code"}})
		if err != nil {
			t.Fatal(err)
		}
		var s []string
		for _, r := range recs {
			if r.Fields["off_balance"] == true {
				s = append(s, r.Fields["code"].(string))
			}
		}
		return strings.Join(s, " ")
	}
	if err := seed(cash + capital + grp + child + other); err != nil {
		t.Fatal(err)
	}
	chart := base.ChartsOfAccounts["Main"]
	n := 0
	post := func(dt, ct string) {
		t.Helper()
		n++
		id := func(name string) any {
			if name == "" {
				return nil
			}
			return chart.AccountID(name).String()
		}
		if err := e.Insert(ctx, storage.Record{Table: "ledger_journal", ID: fmt.Sprintf("00000000-0000-0000-0000-%012d", n), Fields: map[string]any{
			"recorder_id": fmt.Sprintf("00000000-0000-0000-0001-%012d", n), "recorder_type": "X", "line_no": int64(1), "period": time.Date(2026, 1, n, 0, 0, 0, 0, time.UTC),
			"debit_account": id(dt), "credit_account": id(ct), "subconto_dt": "{}", "subconto_ct": "{}", "amount": "1.00"}}); err != nil {
			t.Fatal(err)
		}
	}
	post("a50", "a85")

	if err := seed(off(cash) + capital + grp + child + other); err == nil || !strings.Contains(err.Error(), "Dt 5010 Kt 8500") {
		t.Errorf("bir tomoni balansdan çiqadigan belgi: %v", err)
	}
	if got := marks(); got != "009" {
		t.Errorf("rad etilgandan keyin belgilar: %q", got)
	}
	if err := seed(off(cash) + off(capital) + grp + child + other); err != nil || marks() != "009 5010 8500" {
		t.Errorf("ikkala tomon birga: %v, %q", err, marks())
	}
	if err := seed(cash + capital + off(grp) + other); err != nil || marks() != "001 001.1 009" {
		t.Errorf("YAML'dan çiqqan hisob: %v, %q", err, marks())
	}
	if err := seed(cash + capital + grp + child); err != nil || marks() != "" {
		t.Errorf("oxirgi belgi olib taşlandi: %v, %q", err, marks())
	}
	if err := seed(cash + capital + grp + child + other); err != nil {
		t.Fatal(err)
	}
	post("other", "")
	if err := seed(cash + capital + grp + child); err == nil || !strings.Contains(err.Error(), "Dt 009 Kt -") || marks() != "009" {
		t.Errorf("yolğiz provodkali hisobdan belgi olindi: %v, %q", err, marks())
	}
}
