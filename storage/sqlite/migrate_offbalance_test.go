package sqlite

import (
	"context"
	"errors"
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

// Tekşiruv yozuv qulfi ostida butun jurnalni öqimaydi: faqat belgisi almaşgan hisoblar, indeks böyiça.
func TestSeed_MarkedEntriesUseIndex(t *testing.T) {
	ctx := context.Background()
	e := openMigTestEngine(t)
	if _, err := MigrateSchema(ctx, e, offBalanceReg(t, true), false); err != nil {
		t.Fatal(err)
	}
	for _, side := range []string{"debit_account", "credit_account"} {
		rows, err := e.db.Query("EXPLAIN QUERY PLAN "+markedEntriesSQL("ledger_journal", "chart_main", side, 1), "x")
		if err != nil {
			t.Fatal(err)
		}
		var plan []string
		for rows.Next() {
			var id, parent, unused int
			var s string
			if err := rows.Scan(&id, &parent, &unused, &s); err != nil {
				t.Fatal(err)
			}
			plan = append(plan, s)
		}
		rows.Close()
		if got := strings.Join(plan, "\n"); !strings.Contains(got, "SEARCH l USING INDEX") || strings.Contains(got, "SCAN l") {
			t.Errorf("%s:\n%s", side, got)
		}
	}
}

// Belgi bilan birga kelgan boşqa özgariş rad etilganda saqlanmaydi, belgi almaşişi esa hisobotda körinadi.
func TestMigrate_MarksInSameTransaction(t *testing.T) {
	ctx := context.Background()
	for _, destructive := range []bool{false, true} {
		e := openMigTestEngine(t)
		on, off := offBalanceReg(t, true), offBalanceReg(t, false)
		if _, err := MigrateSchema(ctx, e, on, false); err != nil {
			t.Fatal(err)
		}
		id := on.ChartsOfAccounts["Main"].AccountID("grp").String()
		insert := "INSERT INTO ledger_journal (id, recorder_id, recorder_type, line_no, period, debit_account, credit_account, amount, created_at) VALUES ('00000000-0000-0000-0000-000000000001', '00000000-0000-0000-0001-000000000001', 'X', 1, '2026-01-01T00:00:00Z', ?, NULL, '1.00', '2026-01-01T00:00:00Z')"
		if _, err := e.db.Exec(insert, id); err != nil {
			t.Fatal(err)
		}
		var marks *storage.ChartMarksError
		if _, err := MigrateSchemaOpts(ctx, e, off, false, destructive); !errors.As(err, &marks) || marks.Debit != "001" || marks.Credit != "-" {
			t.Errorf("destructive=%v: %v", destructive, err)
		}
		var mark bool
		if err := e.db.QueryRow("SELECT off_balance FROM chart_main WHERE id = ?", id).Scan(&mark); err != nil || !mark {
			t.Errorf("destructive=%v: belgi %v, %v", destructive, mark, err)
		}
		if _, err := e.db.Exec("DELETE FROM ledger_journal"); err != nil {
			t.Fatal(err)
		}
		cs, err := MigrateSchemaOpts(ctx, e, off, false, destructive)
		if err != nil || !strings.Contains(fmt.Sprint(cs), "001 endi balans hisobi") {
			t.Errorf("destructive=%v: %v %v", destructive, cs, err)
		}
	}
}

// Sxemadan olib taşlangan jurnal provodkalari bilan bazada qoladi: belgi ularga ham zid bölmasin, aks holda jurnal
// qaytarilganda ötgan davr balansi teng çiqmaydi. Yakka rejani yoziş ham şu tekşiruvdan ötadi.
func TestSeed_MarksCheckDetachedLedger(t *testing.T) {
	ctx := context.Background()
	e := openMigTestEngine(t)
	old, next := offBalanceReg(t, true), offBalanceReg(t, true)
	if _, err := MigrateSchema(ctx, e, old, false); err != nil {
		t.Fatal(err)
	}
	chart := old.ChartsOfAccounts["Main"]
	if err := e.Insert(ctx, storage.Record{Table: "ledger_journal", ID: "00000000-0000-0000-0000-000000000001", Fields: map[string]any{
		"recorder_id": "00000000-0000-0000-0001-000000000001", "recorder_type": "X", "line_no": int64(1), "period": time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		"debit_account": chart.AccountID("acc_50").String(), "credit_account": chart.AccountID("acc_85").String(), "subconto_dt": "{}", "subconto_ct": "{}", "amount": "1.00"}}); err != nil {
		t.Fatal(err)
	}
	delete(next.AccountingRegisters, "Journal")
	cash := next.ChartsOfAccounts["Main"].Accounts["acc_50"]
	cash.OffBalance, cash.Code = true, "5011"
	for _, destructive := range []bool{false, true} {
		var marks *storage.ChartMarksError
		if _, err := MigrateSchemaOpts(ctx, e, next, false, destructive); !errors.As(err, &marks) || marks.Ledger != "ledger_journal" || marks.Debit != "5010" || marks.Credit != "8500" {
			t.Errorf("destructive=%v: %v", destructive, err)
		}
	}
	if err := SeedChartOfAccounts(ctx, e.db, next.ChartsOfAccounts["Main"]); !errors.As(err, new(*storage.ChartMarksError)) {
		t.Errorf("yakka reja: %v", err)
	}
}

// Çaqiruvçining tranzaksiyasida rad etilgan belgi: u xatodan keyin qolgan işini saqlasa ham, belgi bazada almaşmaydi
// (PostgreSQL tengdoşi - TestIntegration_RejectedMarkLeavesNoTrace).
func TestSeed_RejectedMarkLeavesNoTrace(t *testing.T) {
	ctx := context.Background()
	e := openMigTestEngine(t)
	old, next := offBalanceReg(t, true), offBalanceReg(t, true)
	if _, err := MigrateSchema(ctx, e, old, false); err != nil {
		t.Fatal(err)
	}
	chart := old.ChartsOfAccounts["Main"]
	if err := e.Insert(ctx, storage.Record{Table: "ledger_journal", ID: "00000000-0000-0000-0000-000000000001", Fields: map[string]any{
		"recorder_id": "00000000-0000-0000-0001-000000000001", "recorder_type": "X", "line_no": int64(1), "period": time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		"debit_account": chart.AccountID("acc_50").String(), "credit_account": chart.AccountID("acc_85").String(), "subconto_dt": "{}", "subconto_ct": "{}", "amount": "1.00"}}); err != nil {
		t.Fatal(err)
	}
	next.ChartsOfAccounts["Main"].Accounts["acc_50"].OffBalance = true
	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := SeedAllChartsOfAccounts(ctx, tx, next); !errors.As(err, new(*storage.ChartMarksError)) {
		t.Errorf("zid belgi: %v", err)
	}
	if _, err := tx.Exec("UPDATE ledger_journal SET line_no = 2"); err != nil {
		t.Errorf("çaqiruvçining tranzaksiyasi yaroqsiz: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Error(err)
	}
	var off bool
	if err := e.db.QueryRow("SELECT off_balance FROM chart_main WHERE name = 'acc_50'").Scan(&off); err != nil || off {
		t.Errorf("rad etilgan belgi saqlandi: %v %v", off, err)
	}
}

// Belgilari bazadagidek qoldirilgan rejada mavjud hisob guruhga aylantirilmaydi: yangi hisob oddiy hisob ostiga ham yozilmaydi.
// Aks holda provodkasi bor hisob ostida subschyot paydo bölib, u guruh ham, barg ham bölib qolardi.
func TestSeed_KeptParentNotGroup(t *testing.T) {
	ctx := context.Background()
	e := openMigTestEngine(t)
	load := func(group, extra, mark string) *metadata.SchemaRegistry {
		t.Helper()
		reg, err := metadata.LoadFS(fstest.MapFS{"chart.yaml": {Data: []byte("kind: chart_of_accounts\nname: Main\naccounts:\n  - {name: cash, code: \"5010\", title: A" + group + "}\n" + extra +
			"  - {name: rent, code: \"001\", title: C" + mark + "}\n")}}, ".")
		if err != nil {
			t.Fatal(err)
		}
		return reg
	}
	if _, err := MigrateSchema(ctx, e, load("", "", ", off_balance: true"), false); err != nil {
		t.Fatal(err)
	}
	next := load(", is_group: true", "  - {name: cash_1, code: \"5011\", title: A1, parent: cash}\n", "")
	if differ, err := e.KeepChartMarks(ctx, next); err != nil || len(differ) != 1 {
		t.Fatalf("%v %v", differ, err)
	}
	if err := SeedAllChartsOfAccounts(ctx, e.db, next); err != nil {
		t.Fatal(err)
	}
	if skipped, err := SeedMissingChartAccounts(ctx, e.db, next); err != nil || fmt.Sprint(skipped) != "[Main.cash_1]" {
		t.Errorf("yozilmagan hisob aytilmadi: %v %v", skipped, err)
	}
	var n, group int
	if err := e.db.QueryRow("SELECT COUNT(*), (SELECT is_group FROM chart_main WHERE name = 'cash') FROM chart_main WHERE name = 'cash_1'").Scan(&n, &group); err != nil || n != 0 || group != 0 {
		t.Errorf("oddiy hisob ostida %d hisob, guruh %d: %v", n, group, err)
	}
}

// Belgilari bazadagidek qoldirilgan rejaga keyingi yoziş mavjud hisoblarga tegmaydi: boşqa guruhga köçirilgan hisob yangi
// guruhda eski belgi bilan qolardi. Yangi hisoblar qöşiladi.
func TestKeepChartMarks_KeepsHierarchy(t *testing.T) {
	ctx := context.Background()
	load := func(leafParent, extra string) *metadata.SchemaRegistry {
		t.Helper()
		reg, err := metadata.LoadFS(fstest.MapFS{"chart.yaml": {Data: []byte("kind: chart_of_accounts\nname: Main\naccounts:\n  - {name: off, code: \"001\", title: O, is_group: true, off_balance: true}\n" +
			"  - {name: on, code: \"10\", title: N, is_group: true}\n  - {name: leaf, code: \"001.1\", title: L, parent: " + leafParent + "}\n" + extra)}}, ".")
		if err != nil {
			t.Fatal(err)
		}
		return reg
	}
	e := openMigTestEngine(t)
	if _, err := MigrateSchema(ctx, e, load("off", ""), false); err != nil {
		t.Fatal(err)
	}
	next := load("on", "  - {name: new, code: \"10.2\", title: Y, parent: on}\n")
	if got, err := e.KeepChartMarks(ctx, next); err != nil || fmt.Sprint(got) != "[Main: 001.1]" {
		t.Fatalf("farq: %v %v", got, err)
	}
	if _, err := MigrateSchema(ctx, e, next, false); err != nil {
		t.Fatal(err)
	}
	var bad, n int
	if err := e.db.QueryRow("SELECT COUNT(*), COALESCE(SUM(a.off_balance <> p.off_balance), 0) FROM chart_main a JOIN chart_main p ON p.id = a.parent_id").Scan(&n, &bad); err != nil || n != 2 || bad != 0 {
		t.Errorf("ota-bola: %d ta, belgisi har xil %d ta (%v)", n, bad, err)
	}
}
