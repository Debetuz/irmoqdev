package posting

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

func sidesSchema(t *testing.T, cash string) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"chart.yaml":  {Data: []byte("kind: chart_of_accounts\nname: Main\naccounts:\n  - {name: cash, code: \"5010\", title: A" + cash + "}\n  - {name: capital, code: \"8500\", title: B}\n")},
		"ledger.yaml": {Data: []byte("kind: accounting_register\nname: Journal\nchart: Main\nresources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n")},
		"doc.yaml":    {Data: []byte("kind: document\nname: Entry\nheader:\n  - {name: note, type: string, length: 10}\npost_ledgers: [Journal]\nscript_inline: |\n  entries.Journal.add({debit: \"cash\", credit: \"capital\", amount: decimal(\"5\")})\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

type sqliteBeforeTx struct {
	*sqlite.Engine
	before func()
}

func (e *sqliteBeforeTx) BeginTx(ctx context.Context) (storage.Tx, error) {
	e.before()
	return e.Engine.BeginTx(ctx)
}

type pgBeforeTx struct {
	*postgres.Engine
	before func()
}

func (e *pgBeforeTx) BeginTx(ctx context.Context) (storage.Tx, error) {
	e.before()
	return e.Engine.BeginTx(ctx)
}

// Hujjat hisoblarni tranzaksiyadan oldin öqiydi. Şu orada "▶" hisobni balansdan taşqari qilsa (provodka hali yöq, tekşiruvdan
// ötadi), tayyor provodka yangi rejaga zid yozilmaydi.
func TestPost_MarkChangedBeforeTx(t *testing.T) {
	ctx := context.Background()
	old, marked := sidesSchema(t, ""), sidesSchema(t, ", off_balance: true")
	run := func(t *testing.T, store storage.Engine, count func() int) {
		id := uuid.Must(uuid.NewV7()).String()
		if err := store.Insert(ctx, storage.Record{Table: postgres.DocumentTable("Entry"), ID: id, Fields: map[string]any{"note": "x", "posted": false, "date": time.Now().UTC()}}); err != nil {
			t.Fatal(err)
		}
		_, err := PostDocument(ctx, old, store, Input{Document: old.Documents["Entry"], DocumentID: id, Period: time.Now().UTC(), Header: map[string]any{"note": "x"}})
		var sides *businesslogic.EntrySidesError
		if !errors.As(err, &sides) || sides.Reason != businesslogic.EntryMixed || sides.Account != "8500" || sides.Other != "5010" {
			t.Errorf("aralaş provodka: %v", err)
		}
		if n := count(); n != 0 {
			t.Errorf("jurnalda %d provodka", n)
		}
	}
	t.Run("sqlite", func(t *testing.T) {
		eng, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "a.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer eng.Close()
		if _, err := sqlite.MigrateSchema(ctx, eng, old, false); err != nil {
			t.Fatal(err)
		}
		run(t, &sqliteBeforeTx{eng, func() {
			if _, err := sqlite.MigrateSchema(ctx, eng, marked, false); err != nil {
				t.Errorf("▶: %v", err)
			}
		}}, func() (n int) {
			_ = eng.DB().QueryRow("SELECT COUNT(*) FROM ledger_journal").Scan(&n)
			return n
		})
	})
	t.Run("postgres", func(t *testing.T) {
		db := ledgerTestDB(t)
		if _, err := db.Exec("DROP SCHEMA public CASCADE; CREATE SCHEMA public;"); err != nil {
			t.Fatal(err)
		}
		if _, err := postgres.MigrateSchema(ctx, db, old, false); err != nil {
			t.Fatal(err)
		}
		run(t, &pgBeforeTx{postgres.NewEngine(db), func() {
			if _, err := postgres.MigrateSchema(ctx, db, marked, false); err != nil {
				t.Errorf("▶: %v", err)
			}
		}}, func() (n int) {
			_ = db.QueryRow("SELECT COUNT(*) FROM ledger_journal").Scan(&n)
			return n
		})
	})
}

// Jurnal sxemadan olib taşlangan bölsa (uzoq köçiriş paytida "▶" bosilgan), provodka tekşirilmasdan ötib ketmaydi.
func TestVerifyEntrySides_LedgerGone(t *testing.T) {
	ctx := context.Background()
	reg := sidesSchema(t, "")
	eng, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	if _, err := sqlite.MigrateSchema(ctx, eng, reg, false); err != nil {
		t.Fatal(err)
	}
	tx, err := eng.BeginTx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	id := func(name string) string { return reg.ChartsOfAccounts["Main"].AccountID(name).String() }
	recs := []storage.Record{{Table: "ledger_journal", Fields: map[string]any{"debit_account": id("cash"), "credit_account": id("capital")}}}
	if err := VerifyEntrySides(ctx, tx, reg, "Journal", recs); err != nil {
		t.Errorf("bor jurnal: %v", err)
	}
	delete(reg.AccountingRegisters, "Journal")
	if err := VerifyEntrySides(ctx, tx, reg, "Journal", recs); err == nil || !strings.Contains(err.Error(), "Journal") {
		t.Errorf("sxemada yöq jurnal: %v", err)
	}
	if err := VerifyEntrySides(ctx, tx, reg, "Journal", nil); err != nil {
		t.Errorf("provodka yöq: %v", err)
	}
}

// PostgreSQL'da yozuvçilar parallel: Commit qilinmagan provodka belgi tekşiruviga körinmaydi, şuning uçun "▶" uni kutadi.
// Bazaning standart izolyatsiyasi boşqa bölsa ham şunday: u holda kutib bölgan tekşiruv eski suratni öqib, provodkani körmasdi.
func TestIntegration_MarkWaitsForOpenPosting(t *testing.T) {
	ctx := context.Background()
	_ = ledgerTestDB(t)
	db, err := postgres.OpenDB(os.Getenv("IRMOQ_TEST_DATABASE_URL") + "&default_transaction_isolation=repeatable%20read")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("DROP SCHEMA public CASCADE; CREATE SCHEMA public;"); err != nil {
		t.Fatal(err)
	}
	// Uçinçi hisob belgili: belgi almaşganda jurnal jadvalining özi (ALTER) özgarmaydi, qulfni faqat tekşiruv oladi.
	load := func(cash string) *metadata.SchemaRegistry {
		reg, err := metadata.LoadFS(fstest.MapFS{
			"chart.yaml":  {Data: []byte("kind: chart_of_accounts\nname: Main\naccounts:\n  - {name: cash, code: \"5010\", title: A" + cash + "}\n  - {name: capital, code: \"8500\", title: B}\n  - {name: rent, code: \"001\", title: C, off_balance: true}\n")},
			"ledger.yaml": {Data: []byte("kind: accounting_register\nname: Journal\nchart: Main\nresources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n")},
		}, ".")
		if err != nil {
			t.Fatal(err)
		}
		return reg
	}
	old := load("")
	if _, err := postgres.MigrateSchema(ctx, db, old, false); err != nil {
		t.Fatal(err)
	}
	chart, eng := old.ChartsOfAccounts["Main"], postgres.NewEngine(db)
	tx, err := eng.BeginTx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	recs := []storage.Record{{Table: "ledger_journal", ID: uuid.Must(uuid.NewV7()).String(), Fields: map[string]any{"recorder_id": uuid.Must(uuid.NewV7()).String(), "recorder_type": "X",
		"line_no": int64(1), "period": time.Now().UTC(), "debit_account": chart.AccountID("cash").String(), "credit_account": chart.AccountID("capital").String(),
		"subconto_dt": "{}", "subconto_ct": "{}", "amount": "5.00"}}}
	if err := tx.BulkInsert(ctx, "ledger_journal", recs); err != nil {
		t.Fatal(err)
	}
	if err := VerifyEntrySides(ctx, tx, old, "Journal", recs); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := postgres.MigrateSchema(ctx, db, load(", off_balance: true"), false)
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("▶ oçiq ötkazişni kutmadi: %v", err)
	case <-time.After(700 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var marks *storage.ChartMarksError
	if err := <-done; !errors.As(err, &marks) || marks.Debit != "5010" {
		t.Errorf("▶ yozilgan provodkani körmadi: %v", err)
	}
}
