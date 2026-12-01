package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/internal/benchdata"
	"github.com/Debetuz/irmoqdev/metadata"
)

// Ishlash o'lchovi (2026-09-19, OneBase'dagi Go-mikrobenchmark yondashuvi):
//
//	IRMOQ_TEST_DATABASE_URL=... IRMOQ_BENCH_ROWS=1000000 \
//	  go test -run NONE -bench Balances -benchtime 30x -timeout 60m ./storage/postgres
//
// Oddiy `go test` da ishlamaydi. Standart hajm 100 000 (IRMOQ_BENCH_ROWS bilan
// o'zgaradi). Test bazasining "public" sxemasi TOZALANADI. Har senariy "plain"
// (jamlanmasiz, lyotda) va "totals" (jamlanma bilan) variantida o'lchanadi.

var (
	pgBenchOnce sync.Once
	pgBench     struct {
		plain, totals *Engine
		ds            benchdata.Dataset
		err           error
	}
)

func benchRows() int {
	if v, err := strconv.Atoi(os.Getenv("IRMOQ_BENCH_ROWS")); err == nil && v > 0 {
		return v
	}
	return 100000
}

func pgBenchSetup(b *testing.B) {
	pgBenchOnce.Do(func() {
		dsn := os.Getenv("IRMOQ_TEST_DATABASE_URL")
		if dsn == "" {
			pgBench.err = fmt.Errorf("IRMOQ_TEST_DATABASE_URL o'rnatilmagan")
			return
		}
		ctx := context.Background()
		db, err := sql.Open("postgres", dsn)
		if err != nil {
			pgBench.err = err
			return
		}
		reg, err := metadata.LoadDir("testdata/schema")
		if err != nil {
			pgBench.err = err
			return
		}
		if _, err := db.ExecContext(ctx, "DROP SCHEMA public CASCADE; CREATE SCHEMA public;"); err != nil {
			pgBench.err = err
			return
		}
		ddl, err := GenerateDDL(reg)
		if err != nil {
			pgBench.err = err
			return
		}
		if err := ApplyDDL(ctx, db, ddl.Statements()); err != nil {
			pgBench.err = err
			return
		}
		if os.Getenv("IRMOQ_BENCH_NO_PERIOD_INDEX") != "" { // A/B: davr indeksisiz
			if _, err := db.ExecContext(ctx, "DROP INDEX idx_register_stock_period"); err != nil {
				pgBench.err = err
				return
			}
			fmt.Println("bench: period indeksi OLIB TASHLANDI (A/B)")
		}
		plain := NewEngine(db)
		rows := benchRows()
		t0 := time.Now()
		ds, err := benchdata.Generate(ctx, plain, benchNames(), rows)
		if err != nil {
			pgBench.err = err
			return
		}
		fmt.Printf("bench: %d harakat + %d provodka yozildi: %v\n", rows, rows, time.Since(t0).Round(time.Millisecond))
		totals := NewEngine(db)
		totals.ConfigureTotals(reg)
		t0 = time.Now()
		if err := totals.RebuildTotals(ctx, "Stock"); err != nil {
			pgBench.err = err
			return
		}
		fmt.Printf("bench: totals_stock qayta qurildi: %v\n", time.Since(t0).Round(time.Millisecond))
		t0 = time.Now()
		if err := totals.RebuildLedgerTotals(ctx, "JournalEntry"); err != nil {
			pgBench.err = err
			return
		}
		fmt.Printf("bench: ltotals_journalentry qayta qurildi: %v\n", time.Since(t0).Round(time.Millisecond))
		if _, err := db.ExecContext(ctx, "ANALYZE"); err != nil {
			pgBench.err = err
			return
		}
		for _, t := range []string{RegisterTable("Stock"), RegisterTotalsTable("Stock"), LedgerTable("JournalEntry"), LedgerTotalsTable("JournalEntry")} {
			var n int64
			var size string
			_ = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+t).Scan(&n)
			_ = db.QueryRowContext(ctx, "SELECT pg_size_pretty(pg_total_relation_size('"+t+"'))").Scan(&size)
			fmt.Printf("bench: %-24s qatorlar %-9d hajm %s\n", t, n, size)
		}
		pgBench.plain, pgBench.totals, pgBench.ds = plain, totals, ds
	})
	if pgBench.err != nil {
		b.Skipf("bench tayyorlanmadi: %v", pgBench.err)
	}
}

func benchNames() benchdata.Names {
	return benchdata.Names{
		Warehouses: CatalogTable("Warehouses"), Items: CatalogTable("Items"),
		Stock: RegisterTable("Stock"), Chart: ChartTable("Main"), Ledger: LedgerTable("JournalEntry"),
	}
}

func BenchmarkBalances(b *testing.B) {
	pgBenchSetup(b)
	benchdata.Run(b, pgBench.plain, pgBench.totals, benchNames(), pgBench.ds)
}
