package query

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Jamlanma işlab turgan bazada yoqiladi (Konfigurator "▶"): sozlama almaşgandan jamlanma qayta qurilgunça ham, undan
// keyin ham hamma öqiş yöli harakatlardan hisoblangan son bilan bir xil bölişi kerak (0.67.0 tekşiruvi, 2027-01-01).

type totalsEngine interface {
	storage.Engine
	SyncTotals(context.Context) error
	CheckTotals(context.Context) ([]storage.TotalsMismatch, error)
}

func configureTotals(t *testing.T, e storage.Engine, reg *metadata.SchemaRegistry) {
	t.Helper()
	switch e := e.(type) {
	case *sqlite.Engine:
		if err := e.ConfigureTotals(reg); err != nil {
			t.Fatal(err)
		}
	case *postgres.Engine:
		e.ConfigureTotals(reg)
	default:
		t.Fatalf("%T", e)
	}
}

// totalsSwitchSchemas - demo sxemaning jamlanmasi yoqilgan va öçirilgan nusxalari.
func totalsSwitchSchemas(t *testing.T) (on, off *metadata.SchemaRegistry) {
	on, off = demoReg(t), demoReg(t)
	if !on.Registers["Stock"].Totals || !on.AccountingRegisters["Journal"].Totals {
		t.Fatal("demo sxemada jamlanma yoqilgan bölişi kerak")
	}
	for _, r := range off.Registers {
		r.Totals = false
	}
	for _, r := range off.AccountingRegisters {
		r.Totals = false
	}
	return on, off
}

// readAll - qoldiq va aylanmaning hamma öqiş yöli bitta matnda. tx - şu tranzaksiya içidagi yöllar ham.
func readAll(t *testing.T, e storage.Engine, tx storage.Tx, reg *metadata.SchemaRegistry) string {
	t.Helper()
	ctx := context.Background()
	var out strings.Builder
	add := func(name string, v any, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&out, "%s: %s\n", name, strings.ReplaceAll(string(b), `"0.00"`, `"0"`)) // nolning yozilişi yölga qarab farq qiladi
	}
	at := time.Date(2026, 3, 18, 0, 0, 0, 0, time.UTC)
	from, to := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	var keys []storage.BalanceKey
	for i := 1; i <= 3; i++ {
		keys = append(keys, storage.BalanceKey{Dims: map[string]any{"item": itemID(i)}})
	}
	var accounts []string
	for _, n := range []string{"acc_2910", "acc_4010", "acc_6010", "acc_9020"} {
		accounts = append(accounts, reg.ChartsOfAccounts["Main"].AccountID(n).String())
	}
	qty, item, amount := []string{"quantity"}, []string{"item"}, []string{"amount"}
	for _, asOf := range []*time.Time{nil, &at} {
		list := storage.ListBalancesQuery{Register: "Stock", Dimensions: item, Resources: qty, AsOf: asOf}
		batch := storage.BalanceQuery{Register: "Stock", Resources: qty, Keys: keys, AsOf: asOf}
		ledger := storage.LedgerBalanceQuery{Ledger: "Journal", Resources: amount, Accounts: accounts, AsOf: asOf}
		if tx != nil {
			lb, err := tx.ListBalances(ctx, list)
			add("tx ListBalances", lb, err)
			bb, err := tx.BatchGetBalances(ctx, batch)
			add("tx BatchGetBalances", bb, err)
			gb, err := tx.BatchGetLedgerBalances(ctx, ledger)
			add("tx BatchGetLedgerBalances", gb, err)
			continue
		}
		lb, err := e.ListBalances(ctx, list)
		add("ListBalances", lb, err)
		bb, err := e.BatchGetBalances(ctx, batch)
		add("BatchGetBalances", bb, err)
		gb, err := e.BatchGetLedgerBalances(ctx, ledger)
		add("BatchGetLedgerBalances", gb, err)
		for _, src := range []string{
			`SELECT b.item AS i, b.quantity_balance AS q FROM Register.Stock.Balance(&AsOf) AS b ORDER BY i`,
			`SELECT l.account.code AS c, l.amount_debit AS d, l.amount_credit AS k FROM Ledger.Journal.Balance(&AsOf) AS l ORDER BY c`,
		} {
			plan, err := Prepare(src, reg)
			if err != nil {
				t.Fatal(err)
			}
			var arg any
			if asOf != nil {
				arg = *asOf
			}
			res, err := e.RunQuery(ctx, plan, map[string]any{"AsOf": arg}, storage.QueryOptions{})
			if err != nil {
				t.Fatal(err)
			}
			out.WriteString(dumpRows(res) + "\n")
		}
	}
	if tx != nil {
		neg, err := tx.FirstNegative(ctx, storage.NegativeQuery{Register: "Stock", Resource: "quantity", Keys: keys, From: from})
		add("tx FirstNegative", neg, err)
		return out.String()
	}
	rt, err := e.ListRegisterTurnover(ctx, storage.RegisterTurnoverQuery{Register: "Stock", Dimensions: item, Resources: qty, From: &from, To: &to})
	add("ListRegisterTurnover", rt, err)
	pt, err := e.ListRegisterPeriodTurnover(ctx, storage.RegisterPeriodTurnoverQuery{Register: "Stock", Period: storage.PeriodMonth, Dimensions: item, Resources: qty, From: &from, To: &to, WithBalances: true})
	add("ListRegisterPeriodTurnover", pt, err)
	lt, err := e.ListLedgerTurnover(ctx, storage.LedgerTurnoverQuery{Ledger: "Journal", Resources: amount, From: &from, To: &to})
	add("ListLedgerTurnover", lt, err)
	return out.String()
}

// switchMoves - bitta hujjatning harakati va provodkasi (n - hujjat raqami).
func switchMoves(reg *metadata.SchemaRegistry, n int, at time.Time, kind, qty, amount string) (move, entry storage.Record) {
	doc := fmt.Sprintf("00000000-0000-4000-8000-0000000007%02d", n)
	acc := func(n string) string { return reg.ChartsOfAccounts["Main"].AccountID(n).String() }
	return storage.Record{Table: postgres.RegisterTable("Stock"), ID: fmt.Sprintf("00000000-0000-4000-8000-0000000008%02d", n), Fields: map[string]any{
			"recorder_id": doc, "recorder_type": "Receipt", "line_no": int64(1), "period": at, "movement_kind": kind, "item": itemID(1), "quantity": qty,
		}}, storage.Record{Table: postgres.LedgerTable("Journal"), ID: fmt.Sprintf("00000000-0000-4000-8000-0000000009%02d", n), Fields: map[string]any{
			"recorder_id": doc, "recorder_type": "Expense", "line_no": int64(1), "period": at,
			"debit_account": acc("acc_4010"), "credit_account": acc("acc_9020"), "subconto_dt": `{}`, "subconto_ct": `{}`, "amount": amount,
		}}
}

func switchPost(t *testing.T, tx storage.Tx, move, entry storage.Record) {
	t.Helper()
	ctx := context.Background()
	for _, r := range []storage.Record{move, entry} {
		if err := tx.BulkInsert(ctx, r.Table, []storage.Record{r}); err != nil {
			t.Fatal(err)
		}
	}
}

func switchUnpost(t *testing.T, tx storage.Tx, doc string) {
	t.Helper()
	for _, table := range []string{postgres.RegisterTable("Stock"), postgres.LedgerTable("Journal")} {
		if n, err := tx.DeleteWhere(context.Background(), table, []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: doc}}); err != nil {
			t.Fatal(err)
		} else if n == 0 {
			t.Fatalf("%s: %s öçmadi", table, doc)
		}
	}
}

func totalsRowCount(t *testing.T, db *sql.DB) (n int) {
	t.Helper()
	if err := db.QueryRow("SELECT (SELECT COUNT(*) FROM totals_stock) + (SELECT COUNT(*) FROM ltotals_journal)").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func sameReads(t *testing.T, stage string, totals, plain storage.Engine, reg *metadata.SchemaRegistry) {
	t.Helper()
	if got, want := readAll(t, totals, nil, reg), readAll(t, plain, nil, reg); got != want {
		t.Errorf("%s: jamlanmali öqiş harakatlarga mos emas\n got:\n%s\nwant:\n%s", stage, got, want)
	}
}

func cleanTotals(t *testing.T, stage string, e totalsEngine) {
	t.Helper()
	if mm, err := e.CheckTotals(context.Background()); err != nil || len(mm) != 0 {
		t.Errorf("%s: CheckTotals: %+v %v", stage, mm, err)
	}
}

func TestExec_TotalsEnabledOnLiveBase(t *testing.T) {
	ctx := context.Background()
	on, off := totalsSwitchSchemas(t)
	backends := setupVirtual(t, off, append(demoSeedWithStock(off), ledgerRows(off)...))
	at := time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC)
	for i := 0; i < len(backends); i += 2 {
		t.Run(backends[i].name, func(t *testing.T) {
			plain, e := backends[i].eng, backends[i+1].eng.(totalsEngine)
			var db *sql.DB
			var err error
			switch x := e.(type) {
			case *sqlite.Engine:
				db = x.DB()
				_, err = sqlite.MigrateSchema(ctx, x, on, false)
			case *postgres.Engine:
				db = x.DB()
				_, err = postgres.MigrateSchema(ctx, db, on, false)
			}
			if err != nil {
				t.Fatal(err)
			}
			configureTotals(t, e, on)
			sameReads(t, "yoqildi, hali qurilmagan", e, plain, on)

			// Şu orada hujjat ötkaziladi va eskisi bekor qilinadi.
			move, entry := switchMoves(on, 1, at, "expense", "2.000", "15.00")
			tx, err := e.BeginTx(ctx)
			if err != nil {
				t.Fatal(err)
			}
			switchPost(t, tx, move, entry)
			inTx := readAll(t, nil, tx, on)
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			ptx, err := plain.BeginTx(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if want := readAll(t, nil, ptx, on); inTx != want {
				t.Errorf("tranzaksiya içidagi öqiş:\n got:\n%s\nwant:\n%s", inTx, want)
			}
			_ = ptx.Rollback(ctx)
			move, entry = switchMoves(on, 2, at.AddDate(0, -1, 0), "receipt", "4.000", "7.00")
			for _, r := range []storage.Record{move, entry} {
				if err := e.Insert(ctx, r); err != nil {
					t.Fatal(err)
				}
			}
			tx, err = e.BeginTx(ctx)
			if err != nil {
				t.Fatal(err)
			}
			switchUnpost(t, tx, "00000000-0000-4000-8000-000000000701")
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			sameReads(t, "yoqildi, hujjatlar ötdi, hali qurilmagan", e, plain, on)
			// Dastur şu yerda töxtasa, keyingi işga tuşiş çala jamlanmani "tayyor" deb qabul qilmasin.
			if n := totalsRowCount(t, db); n != 0 {
				t.Errorf("qurilmagan jamlanmaga %d qator yozildi", n)
			}

			if err := e.SyncTotals(ctx); err != nil {
				t.Fatal(err)
			}
			if totalsRowCount(t, db) == 0 {
				t.Error("jamlanma qurilmadi")
			}
			sameReads(t, "qurildi", e, plain, on)
			cleanTotals(t, "qurildi", e)

			move, entry = switchMoves(on, 3, at, "receipt", "9.000", "1.25")
			tx, err = e.BeginTx(ctx)
			if err != nil {
				t.Fatal(err)
			}
			switchPost(t, tx, move, entry)
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			sameReads(t, "qurilgandan keyin", e, plain, on)
			cleanTotals(t, "qurilgandan keyin", e)

			// Yana bir "▶" - tayyor jamlanma qayta quriş kutmaydi: öqiş undan ketaveradi.
			configureTotals(t, e, on)
			if _, err := db.Exec("UPDATE totals_stock SET quantity = '0.000'"); err != nil {
				t.Fatal(err)
			}
			if readAll(t, e, nil, on) == readAll(t, plain, nil, on) {
				t.Error("tayyor jamlanma işlatilmayapti")
			}
		})
	}
}

// Jamlanma qayta-qayta öçirilib yoqilayotganda qoldiq soralaveradi. Öqiş eski sozlama böyiça jamlanma jadvalini tanlab, sörovni
// jadval böşatilgandan keyin yuborsa, qoldiq böş çiqardi.
func TestExec_TotalsToggledUnderReaders(t *testing.T) {
	ctx := context.Background()
	on, off := totalsSwitchSchemas(t)
	backends := setupVirtual(t, on, append(demoSeedWithStock(on), ledgerRows(on)...))
	for i := 0; i < len(backends); i += 2 {
		t.Run(backends[i].name, func(t *testing.T) {
			e := backends[i+1].eng.(totalsEngine)
			want := readAll(t, backends[i].eng, nil, on)
			stop, done := make(chan struct{}), make(chan error, 1)
			go func() {
				for n := 0; ; n++ {
					select {
					case <-stop:
						done <- nil
						return
					default:
					}
					reg := off
					if n%2 == 1 {
						reg = on
					}
					switch x := e.(type) {
					case *sqlite.Engine:
						if err := x.ConfigureTotals(reg); err != nil {
							done <- err
							return
						}
					case *postgres.Engine:
						x.ConfigureTotals(reg)
					}
					if err := e.SyncTotals(ctx); err != nil {
						done <- err
						return
					}
				}
			}()
			bad := ""
			for end := time.Now().Add(3 * time.Second); time.Now().Before(end) && bad == ""; {
				if got := readAll(t, e, nil, on); got != want {
					bad = got
				}
			}
			close(stop)
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			if bad != "" {
				t.Errorf("jamlanma öçirilayotganda:\n got:\n%s\nwant:\n%s", bad, want)
			}
		})
	}
}

// migrateTotals - bazani sxemaga moslaştiradi ("▶" yoki işga tuşişdagi kabi).
func migrateTotals(t *testing.T, e storage.Engine, reg *metadata.SchemaRegistry, destructive bool) {
	t.Helper()
	var err error
	switch e := e.(type) {
	case *sqlite.Engine:
		_, err = sqlite.MigrateSchemaOpts(context.Background(), e, reg, false, destructive)
	case *postgres.Engine:
		_, err = e.MigrateSchema(context.Background(), reg, false, destructive)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// reopen - şu bazaga yangi Engine, sozlamasiz (harakatlardan öqiydi).
func reopen(t *testing.T, e storage.Engine) totalsEngine {
	t.Helper()
	switch e := e.(type) {
	case *sqlite.Engine:
		var seq int
		var name, file string
		if err := e.DB().QueryRow("PRAGMA database_list").Scan(&seq, &name, &file); err != nil {
			t.Fatal(err)
		}
		n, err := sqlite.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = n.Close() })
		return n
	case *postgres.Engine:
		return postgres.NewEngine(e.DB())
	}
	t.Fatalf("%T", e)
	return nil
}

// reopened - dastur qayta işga tuşgandagi kabi: sozlanadi va jamlanma tekşiriladi.
func reopened(t *testing.T, e storage.Engine, reg *metadata.SchemaRegistry) totalsEngine {
	t.Helper()
	out := reopen(t, e)
	configureTotals(t, out, reg)
	if err := out.SyncTotals(context.Background()); err != nil {
		t.Fatal(err)
	}
	return out
}

// Jamlanma öçirildi, lekin jadvalini tozalaş yiqildi (yoki dastur şu orada töxtadi) va hujjat ötkazildi. Eski sxema qaytarilib
// dastur qayta oçilsa, jadval "böş emas" deb tayyor hisoblanmasin: u öçiq paytdagi harakatni bilmaydi.
func TestExec_StaleTotalsAfterRestart(t *testing.T) {
	ctx := context.Background()
	on, off := totalsSwitchSchemas(t)
	backends := setupVirtual(t, on, append(demoSeedWithStock(on), ledgerRows(on)...))
	for i := 0; i < len(backends); i += 2 {
		t.Run(backends[i].name, func(t *testing.T) {
			plain, e := backends[i].eng, backends[i+1].eng
			migrateTotals(t, e, off, false)
			configureTotals(t, e, off) // SyncTotals yöq: tozalaş bajarilmadi
			move, entry := switchMoves(on, 1, time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC), "expense", "2.000", "15.00")
			tx, err := e.BeginTx(ctx)
			if err != nil {
				t.Fatal(err)
			}
			switchPost(t, tx, move, entry)
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			migrateTotals(t, e, on, false)
			again := reopened(t, e, on)
			sameReads(t, "qayta oçildi", again, plain, on)
			cleanTotals(t, "qayta oçildi", again)

			// Qurilgan jamlanma keyingi oçilişda qayta qurilmaydi.
			db := again.(interface{ DB() *sql.DB }).DB()
			if _, err := db.Exec("UPDATE totals_stock SET quantity = '0.000'"); err != nil {
				t.Fatal(err)
			}
			if readAll(t, reopened(t, again, on), nil, on) == readAll(t, plain, nil, on) {
				t.Error("tayyor jamlanma har oçilişda qayta qurilyapti")
			}
		})
	}
}

// Buzuvçi migratsiya summa aniqligini kamaytiradi: har harakat alohida yumaloqlanadi, jamlanma esa ularning yiğindisi bölib
// qolişi kerak (1.235 + 1.235 = 1.24 + 1.24, 2.47 emas).
func TestExec_TotalsFollowRetypedResource(t *testing.T) {
	ctx := context.Background()
	wide, narrow := demoReg(t), demoReg(t)
	scale := func(reg *metadata.SchemaRegistry, s int) {
		reg.Registers["Stock"].Resources[0].Scale = s
		reg.AccountingRegisters["Journal"].Resources[0].Scale = s
	}
	scale(wide, 3)
	scale(narrow, 2)
	backends := setupVirtual(t, wide, append(demoSeedWithStock(wide), ledgerRows(wide)...))
	for i := 0; i < len(backends); i += 2 {
		t.Run(backends[i].name, func(t *testing.T) {
			plain, e := backends[i].eng, backends[i+1].eng.(totalsEngine)
			for n := 1; n <= 2; n++ {
				move, entry := switchMoves(wide, n, time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC), "receipt", "1.235", "1.235")
				tx, err := e.BeginTx(ctx)
				if err != nil {
					t.Fatal(err)
				}
				switchPost(t, tx, move, entry)
				if err := tx.Commit(ctx); err != nil {
					t.Fatal(err)
				}
			}
			migrateTotals(t, e, narrow, true)
			if _, ok := e.(*postgres.Engine); ok { // baza yumaloqlaydi, sozlama hali eski: eski aniqlikdagi delta jamlanmaga tuşmasin
				sameReads(t, "moslaştirildi, hali sozlanmagan", e, reopen(t, plain), narrow)
				move, entry := switchMoves(wide, 3, time.Date(2026, 2, 10, 0, 0, 0, 0, time.UTC), "receipt", "1.235", "1.235")
				tx, err := e.BeginTx(ctx)
				if err != nil {
					t.Fatal(err)
				}
				switchPost(t, tx, move, entry)
				if err := tx.Commit(ctx); err != nil {
					t.Fatal(err)
				}
				sameReads(t, "sozlaşgaça ötkazildi", e, reopen(t, plain), narrow)
			}
			configureTotals(t, e, narrow)
			if err := e.SyncTotals(ctx); err != nil {
				t.Fatal(err)
			}
			sameReads(t, "aniqlik 3 -> 2", e, reopen(t, plain), narrow)
			cleanTotals(t, "aniqlik 3 -> 2", e)
		})
	}
}

// PostgreSQL'da sozlama eski tranzaksiya oçiq turganda almaşadi: u yozgan harakat jamlanmaga ham tuşişi (yoqilganda),
// öçirilgan jamlanmada esa uning izi qolmasligi kerak.
func TestExec_TotalsSwitchWithOpenTx(t *testing.T) {
	if os.Getenv("IRMOQ_TEST_DATABASE_URL") == "" {
		t.Skip("IRMOQ_TEST_DATABASE_URL yöq")
	}
	ctx := context.Background()
	on, off := totalsSwitchSchemas(t)
	backends := setupVirtual(t, on, append(demoSeedWithStock(on), ledgerRows(on)...))
	plain, e := backends[2].eng, backends[3].eng.(*postgres.Engine)
	at := time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC)
	begin := func() storage.Tx {
		t.Helper()
		tx, err := e.BeginTx(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return tx
	}
	commit := func(tx storage.Tx) {
		t.Helper()
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}

	// Öçiriladi: oçiq tranzaksiya jamlanmaga yozib bölgan - tozalaş uni kutadi.
	tx := begin()
	move, entry := switchMoves(on, 1, at, "expense", "2.000", "15.00")
	switchPost(t, tx, move, entry)
	configureTotals(t, e, off)
	done := make(chan error, 1)
	go func() { done <- e.SyncTotals(ctx) }()
	select {
	case err := <-done:
		t.Errorf("tozalaş oçiq tranzaksiyani kutmadi: %v", err)
		done <- err
	case <-time.After(300 * time.Millisecond):
	}
	commit(tx)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if n := totalsRowCount(t, e.DB()); n != 0 {
		t.Errorf("öçirilgan jamlanmada %d qator qoldi", n)
	}
	sameReads(t, "öçirildi", e, plain, on)

	// Yoqiladi: ikki tranzaksiya undan oldin oçilgan, yozuvi esa qurilgandan keyin.
	post, unpost := begin(), begin()
	configureTotals(t, e, on)
	if err := e.SyncTotals(ctx); err != nil {
		t.Fatal(err)
	}
	move, entry = switchMoves(on, 2, at, "receipt", "4.000", "7.00")
	switchPost(t, post, move, entry)
	inTx := readAll(t, nil, post, on)
	commit(post)
	ptx, err := plain.BeginTx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := readAll(t, nil, ptx, on); inTx != want {
		t.Errorf("eski tranzaksiya içidagi öqiş:\n got:\n%s\nwant:\n%s", inTx, want)
	}
	_ = ptx.Rollback(ctx)
	switchUnpost(t, unpost, "00000000-0000-4000-8000-000000000701")
	commit(unpost)
	sameReads(t, "eski tranzaksiyalardan keyin", e, plain, on)
	cleanTotals(t, "eski tranzaksiyalardan keyin", e)
}
