package sqlite

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/internal/benchdata"
	"github.com/Debetuz/irmoqdev/metadata"
)

// Ishlash o'lchovi (2026-09-19) — postgres tengdoshi bilan bir xil to'plam:
//
//	IRMOQ_BENCH_ROWS=1000000 go test -run NONE -bench Balances -benchtime 30x -timeout 60m ./storage/sqlite
//
// Oddiy `go test` da ishlamaydi. Standart hajm 100 000. Fayl vaqtinchalik papkada.

var (
	sqBenchOnce sync.Once
	sqBench     struct {
		plain, totals *Engine
		ds            benchdata.Dataset
		err           error
	}
)

func benchNames() benchdata.Names {
	return benchdata.Names{
		Warehouses: CatalogTable("Warehouses"), Items: CatalogTable("Items"),
		Stock: RegisterTable("Stock"), Chart: ChartTable("Main"), Ledger: LedgerTable("JournalEntry"),
	}
}

func sqBenchSetup(b *testing.B) {
	sqBenchOnce.Do(func() {
		ctx := context.Background()
		reg, err := metadata.LoadDir("../postgres/testdata/schema")
		if err != nil {
			sqBench.err = err
			return
		}
		dir, err := os.MkdirTemp("", "irmoq-bench-")
		if err != nil {
			sqBench.err = err
			return
		}
		path := filepath.Join(dir, "bench.db")
		plain, err := Open(path)
		if err != nil {
			sqBench.err = err
			return
		}
		ddl, err := GenerateDDL(reg)
		if err != nil {
			sqBench.err = err
			return
		}
		if err := ApplyDDL(ctx, plain.DB(), ddl.Statements()); err != nil {
			sqBench.err = err
			return
		}
		if os.Getenv("IRMOQ_BENCH_NO_PERIOD_INDEX") != "" { // A/B: davr indeksisiz
			if _, err := plain.DB().ExecContext(ctx, "DROP INDEX idx_register_stock_period"); err != nil {
				sqBench.err = err
				return
			}
			fmt.Println("bench: period indeksi OLIB TASHLANDI (A/B)")
		}
		rows := 100000
		if v, err := strconv.Atoi(os.Getenv("IRMOQ_BENCH_ROWS")); err == nil && v > 0 {
			rows = v
		}
		t0 := time.Now()
		ds, err := benchdata.Generate(ctx, plain, benchNames(), rows)
		if err != nil {
			sqBench.err = err
			return
		}
		fmt.Printf("bench: %d harakat + %d provodka yozildi: %v\n", rows, rows, time.Since(t0).Round(time.Millisecond))
		totals, err := Open(path)
		if err != nil {
			sqBench.err = err
			return
		}
		if err := totals.ConfigureTotals(reg); err != nil {
			sqBench.err = err
			return
		}
		t0 = time.Now()
		if err := totals.RebuildTotals(ctx, "Stock"); err != nil {
			sqBench.err = err
			return
		}
		fmt.Printf("bench: totals_stock qayta qurildi: %v\n", time.Since(t0).Round(time.Millisecond))
		t0 = time.Now()
		if err := totals.RebuildLedgerTotals(ctx, "JournalEntry"); err != nil {
			sqBench.err = err
			return
		}
		fmt.Printf("bench: ltotals_journalentry qayta qurildi: %v\n", time.Since(t0).Round(time.Millisecond))
		if _, err := plain.DB().ExecContext(ctx, "ANALYZE"); err != nil {
			sqBench.err = err
			return
		}
		for _, t := range []string{RegisterTable("Stock"), RegisterTotalsTable("Stock"), LedgerTable("JournalEntry"), LedgerTotalsTable("JournalEntry")} {
			var n int64
			_ = plain.DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM "+t).Scan(&n)
			fmt.Printf("bench: %-24s qatorlar %d\n", t, n)
		}
		if st, err := os.Stat(path); err == nil {
			fmt.Printf("bench: baza fayli %.1f MB\n", float64(st.Size())/1e6)
		}
		sqBench.plain, sqBench.totals, sqBench.ds = plain, totals, ds
	})
	if sqBench.err != nil {
		b.Skipf("bench tayyorlanmadi: %v", sqBench.err)
	}
}

func BenchmarkBalances(b *testing.B) {
	sqBenchSetup(b)
	benchdata.Run(b, sqBench.plain, sqBench.totals, benchNames(), sqBench.ds)
}
