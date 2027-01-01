package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

func marksReg(t *testing.T, cash, rent string) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"chart.yaml": {Data: []byte("kind: chart_of_accounts\nname: Main\naccounts:\n  - {name: cash, code: \"5010\", title: A" + cash + "}\n  - {name: capital, code: \"8500\", title: B}\n" +
			"  - {name: rent, code: \"001\", title: C" + rent + "}\n")},
		"ledger.yaml": {Data: []byte("kind: accounting_register\nname: Journal\nchart: Main\nresources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

const offMark = ", off_balance: true"

// Hisoblar rejasi search_path dagi ikkinçi sxemada tursa ham eski belgilar öşa jadvaldan öqiladi (sqlite tengdoşi -
// TestSeed_OffBalanceMarks).
func TestIntegration_SeedMarks_SearchPath(t *testing.T) {
	db, ctx := testDB(t), context.Background()
	emptyDB(t, db)
	old := marksReg(t, "", offMark)
	if _, err := MigrateSchema(ctx, db, old, false); err != nil {
		t.Fatal(err)
	}
	chart := old.ChartsOfAccounts["Main"]
	if _, err := db.Exec(`INSERT INTO ledger_journal (id, recorder_id, recorder_type, line_no, period, debit_account, credit_account, amount)
VALUES (gen_random_uuid(), gen_random_uuid(), 'X', 1, now(), $1, $2, 5)`, chart.AccountID("cash").String(), chart.AccountID("capital").String()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("DROP SCHEMA IF EXISTS tenant CASCADE; CREATE SCHEMA tenant"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec("DROP SCHEMA IF EXISTS tenant CASCADE") })
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec("SET LOCAL search_path = tenant, public"); err != nil {
		t.Fatal(err)
	}
	var marks *storage.ChartMarksError
	if err := SeedAllChartsOfAccounts(ctx, tx, marksReg(t, offMark, offMark)); !errors.As(err, &marks) || marks.Debit != "5010" || marks.Credit != "8500" {
		t.Errorf("balansni buzadigan belgi: %v", err)
	}
}

// Tekşiruv sörovi hisob indeksidan foydalana oladi. Rejalaştiruvçi hisob köp uçraydigan bazada baribir jadvalni töliq öqişni
// tanlaşi mumkin - bu yerda u öçirilgan, haqiqiy hajmdagi reja sinalmaydi.
func TestIntegration_MarkedEntriesUseIndex(t *testing.T) {
	db, ctx := testDB(t), context.Background()
	emptyDB(t, db)
	reg := marksReg(t, "", offMark)
	if _, err := MigrateSchema(ctx, db, reg, false); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec("SET LOCAL enable_seqscan = off"); err != nil { // böş jadvalda rejalaştiruvçi indeksni tanlamaydi
		t.Fatal(err)
	}
	for _, side := range []string{"debit_account", "credit_account"} {
		rows, err := tx.Query("EXPLAIN "+markedEntriesSQL("ledger_journal", "chart_main", side, 1), reg.ChartsOfAccounts["Main"].AccountID("rent").String())
		if err != nil {
			t.Fatal(err)
		}
		var plan []string
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			plan = append(plan, s)
		}
		rows.Close()
		if got := strings.Join(plan, "\n"); !strings.Contains(got, "Index Cond: ("+side+" = ") || strings.Contains(got, "Seq Scan on ledger_journal") {
			t.Errorf("%s:\n%s", side, got)
		}
	}
}

// Ikki sxema yangilaniş parallel: ikkinçisi eski belgilarni birinçisi tugagandan keyin öqiydi. Avval u belgini orada
// yozilgan yolğiz provodka bilan soliştirmasdan jimgina qaytarardi.
func TestIntegration_OverlappingMigrations(t *testing.T) {
	db, ctx := testDB(t), context.Background()
	emptyDB(t, db)
	old, marked := marksReg(t, "", offMark), marksReg(t, offMark, offMark)
	if _, err := MigrateSchema(ctx, db, old, false); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := SeedAllChartsOfAccounts(ctx, tx, marked); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`INSERT INTO ledger_journal (id, recorder_id, recorder_type, line_no, period, debit_account, amount)
VALUES (gen_random_uuid(), gen_random_uuid(), 'X', 1, now(), $1, 5)`, old.ChartsOfAccounts["Main"].AccountID("cash").String()); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := MigrateSchema(ctx, db, old, false)
		done <- err
	}()
	time.Sleep(500 * time.Millisecond) // ikkinçisi qulfda yoki hisob qatorida kutadi
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var marks *storage.ChartMarksError
	if err := <-done; !errors.As(err, &marks) || marks.Debit != "5010" || marks.Credit != "-" {
		t.Errorf("parallel yangilaniş: %v", err)
	}
}

// Belgi almaşadigan rejalarning jurnallari ötkaziş tartibida (nom böyiça) va hisoblar yozilişidan oldin qulflanadi. Birinçi belgi
// jurnalning NOT NULL ini ham oladi: u ALTER şu tartibdan oldin bajarilmasin.
func TestIntegration_MarkLocksInPostingOrder(t *testing.T) {
	for _, first := range []bool{false, true} {
		t.Run(fmt.Sprintf("birinçi belgi=%v", first), func(t *testing.T) { markLocksInPostingOrder(t, first, "", "", false) })
	}
	// Ikkinçi jurnalning ustuni ham özgaradi: u ALTER ham qulflar tartibini buzmasin.
	t.Run("yangi ustun", func(t *testing.T) {
		markLocksInPostingOrder(t, false, "", "  - {name: cost, type: decimal, precision: 18, scale: 2}\n", false)
	})
	t.Run("ustun öçadi", func(t *testing.T) {
		markLocksInPostingOrder(t, false, "  - {name: cost, type: decimal, precision: 18, scale: 2, optional: true}\n", "", true)
	})
	t.Run("ustun turi", func(t *testing.T) {
		markLocksInPostingOrder(t, false, "  - {name: cost, type: decimal, precision: 18, scale: 2, optional: true}\n", "  - {name: cost, type: decimal, precision: 18, scale: 4, optional: true}\n", true)
	})
}

// before, after - Abc jurnalining qöşimça resursi yangilanişdan oldin va keyin.
func markLocksInPostingOrder(t *testing.T, first bool, before, after string, destructive bool) {
	db, ctx := testDB(t), context.Background()
	emptyDB(t, db)
	load := func(mark, extra string) *metadata.SchemaRegistry {
		chart := func(name string) *fstest.MapFile {
			rent := offMark
			if name == "Second" && before+after != "" { // Abc faqat ustuni uçun qulflanadi
				mark = ""
			}
			if first && name == "First" { // Zed jurnali: belgi rejada birinçi marta paydo böladi
				rent = mark
			}
			return &fstest.MapFile{Data: []byte("kind: chart_of_accounts\nname: " + name + "\naccounts:\n  - {name: cash, code: \"5010\", title: A" + mark + "}\n  - {name: rent, code: \"001\", title: C" + rent + "}\n")}
		}
		ledger := func(name, chart, extra string) *fstest.MapFile {
			return &fstest.MapFile{Data: []byte("kind: accounting_register\nname: " + name + "\nchart: " + chart + "\nresources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n" + extra)}
		}
		reg, err := metadata.LoadFS(fstest.MapFS{"a.yaml": chart("First"), "b.yaml": chart("Second"), "c.yaml": ledger("Zed", "First", ""), "d.yaml": ledger("Abc", "Second", extra)}, ".")
		if err != nil {
			t.Fatal(err)
		}
		return reg
	}
	old := load("", before)
	if _, err := MigrateSchema(ctx, db, old, false); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	write := func(ledger, chart string) error {
		_, err := tx.Exec(`INSERT INTO `+ledger+` (id, recorder_id, recorder_type, line_no, period, debit_account, credit_account, amount)
VALUES (gen_random_uuid(), gen_random_uuid(), 'X', 1, now(), $1, $1, 5)`, old.ChartsOfAccounts[chart].AccountID("cash").String())
		return err
	}
	if err := write("ledger_abc", "Second"); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := MigrateSchemaOpts(ctx, db, load(", off_balance: true", after), false, destructive)
		done <- err
	}()
	time.Sleep(500 * time.Millisecond)
	if err := write("ledger_zed", "First"); err != nil {
		t.Errorf("ötkaziş va yangilaniş bir-birini kutib qoldi: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Error(err)
	}
	if err := <-done; err != nil {
		t.Errorf("yangilaniş: %v", err)
	}
}

// Hujjat registr, jurnal, maʼlumot va hisob-kitob registrlariga şu tartibda yozadi. Sxema yangilanişi ularning istalgan ikkitasini
// birga özgartirsa ham, qulflarni şu tartibda olsin: aks holda ikkalasi bir-birini kutib, biri uzilardi.
func TestIntegration_MovesLockedInPostingOrder(t *testing.T) {
	db, ctx := testDB(t), context.Background()
	load := func(mark, extra string) *metadata.SchemaRegistry {
		f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
		const res = "resources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n"
		reg, err := metadata.LoadFS(fstest.MapFS{
			"a.yaml": f("kind: chart_of_accounts\nname: Main\naccounts:\n  - {name: cash, code: \"5010\", title: A" + mark + "}\n  - {name: rent, code: \"001\", title: C, off_balance: true}\n"),
			"b.yaml": f("kind: accounting_register\nname: Journal\nchart: Main\n" + res),
			"c.yaml": f("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 40}\n"),
			"d.yaml": f("kind: register\nname: Zstock\ntype: turnover\ndimensions:\n  - {name: item, type: ref, ref: Catalog.Items}\nlock_order: [item]\n" + res + extra),
			"e.yaml": f("kind: register\nname: abc\ntype: turnover\ndimensions:\n  - {name: item, type: ref, ref: Catalog.Items}\nlock_order: [item]\n" + res + extra),
			"g.yaml": f("kind: information_register\nname: Rates\ndimensions:\n  - {name: item, type: ref, ref: Catalog.Items}\nfields:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n" + extra),
			"h.yaml": f("kind: chart_of_calculations\nname: Types\ntypes:\n  - name: Salary\n"),
			"i.yaml": f("kind: calculation_register\nname: Pay\nchart: Types\n" + res + extra),
		}, ".")
		if err != nil {
			t.Fatal(err)
		}
		return reg
	}
	tables := []string{"register_zstock", "register_abc", "ledger_journal", "info_rates", "calc_pay"} // ötkaziş tartibi: nom böyiça ("Zstock" < "abc")
	for i, held := range tables[:len(tables)-1] {
		t.Run(held+", keyin "+tables[i+1], func(t *testing.T) {
			emptyDB(t, db)
			if _, err := MigrateSchema(ctx, db, load("", ""), false); err != nil {
				t.Fatal(err)
			}
			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback() }()
			if _, err := tx.Exec("LOCK TABLE " + held + " IN ROW EXCLUSIVE MODE"); err != nil { // INSERT oladigan qulf
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() {
				_, err := MigrateSchema(ctx, db, load(", off_balance: true", "  - {name: cost, type: decimal, precision: 18, scale: 2}\n"), false)
				done <- err
			}()
			time.Sleep(300 * time.Millisecond)
			if _, err := tx.Exec("LOCK TABLE " + tables[i+1] + " IN ROW EXCLUSIVE MODE"); err != nil {
				t.Errorf("ötkaziş va yangilaniş bir-birini kutib qoldi: %v", err)
			}
			if err := tx.Commit(); err != nil {
				t.Error(err)
			}
			if err := <-done; err != nil {
				t.Errorf("yangilaniş: %v", err)
			}
		})
	}
}

// Ötkaziş jurnal qoldiğini öqib, keyin registrga yozsa (yoki teskari), yoziş tartibi yordam bermaydi: ikkala jadval özgaradigan
// yangilaniş ulardan birini qulflab, ikkinçisini kutib qolardi, ötkaziş esa birinçisini kutardi.
func TestIntegration_MovesLockedWithReaders(t *testing.T) {
	db, ctx := testDB(t), context.Background()
	load := func(extra string) *metadata.SchemaRegistry {
		f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
		const res = "resources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n"
		reg, err := metadata.LoadFS(fstest.MapFS{
			"a.yaml": f("kind: chart_of_accounts\nname: Main\naccounts:\n  - {name: cash, code: \"5010\", title: A}\n"),
			"b.yaml": f("kind: accounting_register\nname: Journal\nchart: Main\n" + res + extra),
			"c.yaml": f("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 40}\n"),
			"d.yaml": f("kind: register\nname: Stock\ntype: turnover\ndimensions:\n  - {name: item, type: ref, ref: Catalog.Items}\nlock_order: [item]\n" + res + extra),
		}, ".")
		if err != nil {
			t.Fatal(err)
		}
		return reg
	}
	for _, c := range [][2]string{{"ledger_journal", "register_stock"}, {"register_stock", "ledger_journal"}} {
		t.Run(c[0]+" öqildi, "+c[1]+" yoziladi", func(t *testing.T) {
			emptyDB(t, db)
			if _, err := MigrateSchema(ctx, db, load(""), false); err != nil {
				t.Fatal(err)
			}
			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback() }()
			var n int
			if err := tx.QueryRow("SELECT COUNT(*) FROM " + c[0]).Scan(&n); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() {
				_, err := MigrateSchema(ctx, db, load("  - {name: cost, type: decimal, precision: 18, scale: 2}\n"), false)
				done <- err
			}()
			time.Sleep(300 * time.Millisecond)
			if _, err := tx.Exec("LOCK TABLE " + c[1] + " IN ROW EXCLUSIVE MODE"); err != nil {
				t.Errorf("ötkaziş va yangilaniş bir-birini kutib qoldi: %v", err)
			}
			if err := tx.Commit(); err != nil {
				t.Error(err)
			}
			if err := <-done; err != nil {
				t.Errorf("yangilaniş: %v", err)
			}
		})
	}
}

// Qisqa urinişlar tugagaç odatdagi kutiş qoladi, tranzaksiyaning lock_timeout qiymati esa özgarmaydi.
func TestIntegration_LockTablesWaitsLongPosting(t *testing.T) {
	db, ctx := testDB(t), context.Background()
	emptyDB(t, db)
	if _, err := db.Exec("CREATE TABLE register_a (id int); CREATE TABLE register_b (id int)"); err != nil {
		t.Fatal(err)
	}
	tables := []string{"register_a", "register_b"}
	mode := map[string]string{"register_a": "ACCESS EXCLUSIVE", "register_b": "ACCESS EXCLUSIVE"}
	for _, held := range []time.Duration{0, lockAttempts*(lockAttempt+50*time.Millisecond) + 500*time.Millisecond} {
		long, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = long.Rollback() }()
		start := time.Now() // qulf muddati ham şu yerdan: sekin kompyuterda orada ötgan vaqt hisobdan tuşib qolmasin
		if held > 0 {
			if _, err := long.Exec("LOCK TABLE register_b IN ROW EXCLUSIVE MODE"); err != nil {
				t.Fatal(err)
			}
			time.AfterFunc(held, func() { _ = long.Rollback() })
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.Exec("SET LOCAL lock_timeout = '15s'"); err != nil {
			t.Fatal(err)
		}
		if err := lockTables(ctx, tx, tables, mode); err != nil || time.Since(start) < held {
			t.Errorf("held=%v: %v, %v", held, err, time.Since(start))
		}
		var timeout string
		var n int
		if err := tx.QueryRow("SELECT current_setting('lock_timeout'), (SELECT COUNT(*) FROM pg_locks WHERE pid = pg_backend_pid() AND mode = 'AccessExclusiveLock' AND granted AND relation IN ('register_a'::regclass, 'register_b'::regclass))").Scan(&timeout, &n); err != nil || timeout != "15s" || n != 2 {
			t.Errorf("held=%v: lock_timeout=%q, qulf=%d, %v", held, timeout, n, err)
		}
		if err := tx.Rollback(); err != nil {
			t.Error(err)
		}
	}
}

// Sxemadan olib taşlangan jurnal provodkalari bilan bazada qoladi: belgi ularga ham zid bölmasin (sqlite tengdoşi -
// TestSeed_MarksCheckDetachedLedger). Xabarda hisobning bazadagi kodi: yangisi rad etiliş bilan birga yöqoladi.
func TestIntegration_MarksCheckDetachedLedger(t *testing.T) {
	db, ctx := testDB(t), context.Background()
	emptyDB(t, db)
	old := marksReg(t, "", offMark)
	if _, err := MigrateSchema(ctx, db, old, false); err != nil {
		t.Fatal(err)
	}
	chart := old.ChartsOfAccounts["Main"]
	if _, err := db.Exec(`INSERT INTO ledger_journal (id, recorder_id, recorder_type, line_no, period, debit_account, credit_account, amount)
VALUES (gen_random_uuid(), gen_random_uuid(), 'X', 1, now(), $1, $2, 5)`, chart.AccountID("cash").String(), chart.AccountID("capital").String()); err != nil {
		t.Fatal(err)
	}
	next := marksReg(t, offMark, offMark)
	delete(next.AccountingRegisters, "Journal")
	next.ChartsOfAccounts["Main"].Accounts["cash"].Code = "5011"
	for _, destructive := range []bool{false, true} {
		var marks *storage.ChartMarksError
		if _, err := MigrateSchemaOpts(ctx, db, next, false, destructive); !errors.As(err, &marks) || marks.Ledger != "ledger_journal" || marks.Debit != "5010" || marks.Credit != "8500" {
			t.Errorf("destructive=%v: %v", destructive, err)
		}
	}
	var marks *storage.ChartMarksError
	if err := SeedChartOfAccounts(ctx, db, next.ChartsOfAccounts["Main"]); !errors.As(err, &marks) {
		t.Errorf("yakka reja: %v", err)
	}
}

// Çaqiruvçining tranzaksiyasi eski suratda (REPEATABLE READ) bölsa, qulfni kutib bölgan tekşiruv orada yozilgan provodkani
// körmaydi: belgi almaştirilmaydi. Belgi almaşmaydigan yoziş avvalgidek öta oladi.
func TestIntegration_SeedMarksNeedsReadCommitted(t *testing.T) {
	db, ctx := testDB(t), context.Background()
	emptyDB(t, db)
	old := marksReg(t, "", offMark)
	if _, err := MigrateSchema(ctx, db, old, false); err != nil {
		t.Fatal(err)
	}
	seed := func(iso sql.IsolationLevel, reg *metadata.SchemaRegistry) error {
		tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: iso})
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback() }()
		return SeedAllChartsOfAccounts(ctx, tx, reg)
	}
	next := marksReg(t, offMark, offMark)
	for _, iso := range []sql.IsolationLevel{sql.LevelRepeatableRead, sql.LevelSerializable} {
		if err := seed(iso, next); err == nil || !strings.Contains(err.Error(), "READ COMMITTED") {
			t.Errorf("%v: %v", iso, err)
		}
		if err := seed(iso, old); err != nil {
			t.Errorf("%v, belgi özgarmagan: %v", iso, err)
		}
	}
	if err := seed(sql.LevelReadCommitted, next); err != nil {
		t.Error(err)
	}
}

// Belgilari bazadagidek qoldirilgan rejada (KeepOffBalance) mavjud hisob guruhga aylantirilmaydi: yangi hisob oddiy hisob ostiga
// ham yozilmaydi (sqlite tengdoşi - TestSeed_KeptParentNotGroup).
func TestIntegration_SeedKeptParentNotGroup(t *testing.T) {
	db, ctx := testDB(t), context.Background()
	emptyDB(t, db)
	if _, err := MigrateSchema(ctx, db, marksReg(t, "", offMark), false); err != nil {
		t.Fatal(err)
	}
	next := keptParentReg(t)
	if differ, err := NewEngine(db).KeepChartMarks(ctx, next); err != nil || len(differ) != 1 {
		t.Fatalf("%v %v", differ, err)
	}
	if err := SeedAllChartsOfAccounts(ctx, db, next); err != nil {
		t.Fatal(err)
	}
	var n, group int
	if err := db.QueryRow("SELECT COUNT(*) FILTER (WHERE name = 'cash_1'), COUNT(*) FILTER (WHERE name = 'cash' AND is_group) FROM chart_main").Scan(&n, &group); err != nil || n != 0 || group != 0 {
		t.Errorf("oddiy hisob ostida %d hisob, guruh %d: %v", n, group, err)
	}
}

// keptParentReg - 5010 guruhga aylangan va ostida yangi hisob bor; 001 ning belgisi bazadagidan farq qiladi.
func keptParentReg(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"chart.yaml": {Data: []byte("kind: chart_of_accounts\nname: Main\naccounts:\n  - {name: cash, code: \"5010\", title: A, is_group: true}\n  - {name: cash_1, code: \"5011\", title: A1, parent: cash}\n" +
			"  - {name: capital, code: \"8500\", title: B}\n  - {name: rent, code: \"001\", title: C}\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

// Çaqiruvçining tranzaksiyasida rad etilgan belgi: çaqiruvçi xatoni hisobga olib, qolgan işini saqlasa ham, belgi bazada
// almaşmay qoladi (sqlite tengdoşi - TestSeed_RejectedMarkLeavesNoTrace).
func TestIntegration_RejectedMarkLeavesNoTrace(t *testing.T) {
	db, ctx := testDB(t), context.Background()
	emptyDB(t, db)
	old := marksReg(t, "", offMark)
	if _, err := MigrateSchema(ctx, db, old, false); err != nil {
		t.Fatal(err)
	}
	chart := old.ChartsOfAccounts["Main"]
	if _, err := db.Exec(`INSERT INTO ledger_journal (id, recorder_id, recorder_type, line_no, period, debit_account, credit_account, amount)
VALUES (gen_random_uuid(), gen_random_uuid(), 'X', 1, now(), $1, $2, 5)`, chart.AccountID("cash").String(), chart.AccountID("capital").String()); err != nil {
		t.Fatal(err)
	}
	for _, iso := range []sql.IsolationLevel{sql.LevelReadCommitted, sql.LevelRepeatableRead} {
		tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: iso})
		if err != nil {
			t.Fatal(err)
		}
		if err := SeedAllChartsOfAccounts(ctx, tx, marksReg(t, offMark, offMark)); err == nil {
			t.Errorf("%v: zid belgi qabul qilindi", iso)
		}
		if _, err := tx.Exec("UPDATE ledger_journal SET line_no = line_no + 1"); err != nil {
			t.Errorf("%v: çaqiruvçining tranzaksiyasi yaroqsiz: %v", iso, err)
		}
		if err := tx.Commit(); err != nil {
			t.Errorf("%v: %v", iso, err)
		}
		var off bool
		if err := db.QueryRow("SELECT off_balance FROM chart_main WHERE name = 'cash'").Scan(&off); err != nil || off {
			t.Errorf("%v: rad etilgan belgi saqlandi: %v %v", iso, off, err)
		}
	}
}
