package postgres

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/lib/pq"
	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Buxgalteriya registri jamlanmalari (2026-09-19) — qarora storage/ledger_totals.go.
// Jadval `ltotals_<Nom>`: hisob + subconto (JSONB) + `month` (UTC "YYYY-MM") +
// har resurs uchun `<res>_dt` / `<res>_ct` + `mov_count`;
// PRIMARY KEY (account, subconto, month). "ltotals_" prefiksi register jamlanmasi
// (`totals_<Nom>`) bilan nom to'qnashuvini oldini oladi (Register va
// AccountingRegister bir xil nomli bo'lishi mumkin).

const (
	ltAccountCol  = "account"
	ltSubcontoCol = "subconto"
)

// LedgerTotalsTable — buxgalteriya registrining jamlanma jadvali nomi.
func LedgerTotalsTable(name string) string { return safeIdent("ltotals", name) }

func ledgerTotalsDDL(r *metadata.AccountingRegisterDef) (string, error) {
	table := LedgerTotalsTable(r.Name)
	cols := []string{
		ltAccountCol + " UUID NOT NULL",
		ltSubcontoCol + " JSONB NOT NULL DEFAULT '{}'::jsonb",
		totalsMonthCol + " VARCHAR(7) NOT NULL",
	}
	for _, f := range r.Resources {
		c := pgColumnName(f.Name)
		cols = append(cols, c+"_dt NUMERIC NOT NULL DEFAULT 0", c+"_ct NUMERIC NOT NULL DEFAULT 0")
	}
	cols = append(cols, storage.TotalsCountCol+" BIGINT NOT NULL DEFAULT 0")
	cols = append(cols, "PRIMARY KEY ("+ltAccountCol+", "+ltSubcontoCol+", "+totalsMonthCol+")")
	return createTable(table, cols), nil
}

// pgLedgerTotals — bitta buxgalteriya registrining ish vaqtidagi jamlanma tavsifi.
type pgLedgerTotals struct {
	spec        storage.LedgerTotalsSpec
	table       string // ledger_<nom>
	totalsTable string // ltotals_<nom>
	resCols     []string
	state       *storage.TotalsState
}

func (e *Engine) configureLedgerTotals(c, prev *totalsConfig, reg *metadata.SchemaRegistry) {
	c.ledgerTotals = map[string]*pgLedgerTotals{}
	for _, name := range sortedKeys2(reg.AccountingRegisters) {
		r := reg.AccountingRegisters[name]
		if !r.Totals {
			c.off(prev, LedgerTable(r.Name), LedgerTotalsTable(r.Name))
			continue
		}
		lt := newLedgerTotals(r)
		lt.state = prev.totalsState(lt.table)
		c.ledgerTotals[lt.table] = lt
	}
}

func newLedgerTotals(r *metadata.AccountingRegisterDef) *pgLedgerTotals {
	lt := &pgLedgerTotals{table: LedgerTable(r.Name), totalsTable: LedgerTotalsTable(r.Name)}
	lt.spec.Ledger = r.Name
	lt.spec.PeriodPrecision = time.Microsecond
	for _, f := range r.Resources {
		lt.spec.Resources = append(lt.spec.Resources, storage.TotalsResource{Name: f.Name, Decimal: f.Type == metadata.TypeDecimal, Scale: int32(f.Scale)})
		lt.resCols = append(lt.resCols, pgColumnName(f.Name))
	}
	return lt
}

// columns — jamlanma jadvalining ustunlari: hisob, subconto, oy, dt..., ct..., soni.
func (lt *pgLedgerTotals) columns() []string {
	cols := []string{ltAccountCol, ltSubcontoCol, totalsMonthCol}
	for _, c := range lt.resCols {
		cols = append(cols, c+"_dt")
	}
	for _, c := range lt.resCols {
		cols = append(cols, c+"_ct")
	}
	return append(cols, storage.TotalsCountCol)
}

func (lt *pgLedgerTotals) applyRecords(ctx context.Context, conn execQuerier, recs []storage.Record, sign int) error {
	deltas, err := storage.LedgerDeltas(lt.spec, recs, sign)
	if err != nil {
		return err
	}
	return lt.apply(ctx, conn, deltas)
}

// recordsApplier — jamlanma yuritiladigan registr/ledger (deleteWithTotals uchun).
type recordsApplier interface {
	applyRecords(ctx context.Context, conn execQuerier, recs []storage.Record, sign int) error
}

// halvesSQL — provodka "yarimlari" manbasi: ustunlar account, sub, period,
// d_<res>, c_<res>. cut != nil bo'lsa: cut oyidan OLDINGI oylar jamlanmadan
// (period = oy boshi), qolgani (period >= cut oy boshi) provodkalardan; cut ==
// nil bo'lsa: lt bo'lmasa — hammasi provodkalardan, lt bo'lsa — hammasi
// jamlanmadan. acctPh — hisob filtri ("$n::uuid[]") yoki "".
func (lt *pgLedgerTotals) halvesSQL(table string, res []string, cut *time.Time, acctPh string, arg func(any) string) string {
	dcols, ccols := make([]string, len(res)), make([]string, len(res))
	for i, c := range res {
		dcols[i] = fmt.Sprintf("%s AS d_%s, 0 AS c_%s", c, c, c)
		ccols[i] = fmt.Sprintf("0, %s", c)
	}
	whereOf := func(acctCol string, extra ...string) string {
		var conds []string
		if acctPh != "" {
			conds = append(conds, acctCol+" = ANY("+acctPh+")")
		}
		conds = append(conds, extra...)
		if len(conds) == 0 {
			return ""
		}
		return " WHERE " + strings.Join(conds, " AND ")
	}
	var rawExtra []string
	var totalsSQL string
	if lt != nil {
		monthCond := ""
		if cut != nil {
			c := cut.Round(time.Microsecond)
			rawExtra = append(rawExtra, colPeriod+" >= "+arg(storage.TotalsMonthStart(c)))
			monthCond = totalsMonthCol + " < " + arg(storage.TotalsMonthKey(c))
		}
		tcols := make([]string, len(res))
		for i, c := range res {
			tcols[i] = fmt.Sprintf("%s_dt AS d_%s, %s_ct AS c_%s", c, c, c, c)
		}
		tw := whereOf(ltAccountCol)
		if monthCond != "" {
			if tw == "" {
				tw = " WHERE " + monthCond
			} else {
				tw += " AND " + monthCond
			}
		}
		totalsSQL = fmt.Sprintf("SELECT %s AS account, %s AS sub, (to_date(%s, 'YYYY-MM')::timestamp AT TIME ZONE 'UTC') AS %s, %s FROM %s%s",
			ltAccountCol, ltSubcontoCol, totalsMonthCol, colPeriod, strings.Join(tcols, ", "), lt.totalsTable, tw)
		if cut == nil {
			return totalsSQL // hammasi jamlanmadan
		}
	}
	// Balansdan taşqari provodkaning böş (NULL) tomoni yarim emas.
	side := func(col string) string {
		if acctPh != "" {
			return whereOf(col, rawExtra...)
		}
		return whereOf(col, append([]string{col + " IS NOT NULL"}, rawExtra...)...)
	}
	raw := fmt.Sprintf(
		"SELECT debit_account AS account, subconto_dt AS sub, %s AS %s, %s FROM %s%s UNION ALL SELECT credit_account, subconto_ct, %s, %s FROM %s%s",
		colPeriod, colPeriod, strings.Join(dcols, ", "), table, side("debit_account"),
		colPeriod, strings.Join(ccols, ", "), table, side("credit_account"),
	)
	if totalsSQL != "" {
		return raw + " UNION ALL " + totalsSQL
	}
	return raw
}

// deleteWithTotals — jamlanmali registrda DeleteWhere: o'chiriladigan qatorlar
// avval o'qiladi, manfiy delta qo'llanadi, keyin qatorlar o'chiriladi.
func deleteWithTotals(ctx context.Context, conn execQuerier, tt recordsApplier, table string, where []storage.Condition) (int64, error) {
	if err := assertDeleteAllowed(table, where); err != nil {
		return 0, err
	}
	clause, args, err := buildWhere(where)
	if err != nil {
		return 0, fmt.Errorf("postgres: DeleteWhere: %w", err)
	}
	rows, err := conn.QueryContext(ctx, "SELECT * FROM "+table+" WHERE "+clause, args...)
	if err != nil {
		return 0, translateError(err)
	}
	recs, err := scanRecords(rows, table)
	rows.Close()
	if err != nil {
		return 0, err
	}
	if err := tt.applyRecords(ctx, conn, recs, -1); err != nil {
		return 0, err
	}
	return deleteWhere(ctx, conn, table, where)
}

// ledgerHalvesAggSQL — provodkalardan (hisob, subconto, oy) bo'yicha yig'indi:
// jamlanma tarkibi (qayta qurish) va tekshiruv (kutilgan) uchun umumiy.
func (lt *pgLedgerTotals) ledgerHalvesAggSQL() string {
	monthExpr := "to_char(period AT TIME ZONE 'UTC', 'YYYY-MM')"
	var dcols, ccols, sums []string
	for _, c := range lt.resCols {
		dcols = append(dcols, fmt.Sprintf("%s AS d_%s, 0 AS c_%s", c, c, c))
		ccols = append(ccols, fmt.Sprintf("0, %s", c))
	}
	for _, c := range lt.resCols {
		sums = append(sums, fmt.Sprintf("SUM(d_%s) AS %s_dt", c, c))
	}
	for _, c := range lt.resCols {
		sums = append(sums, fmt.Sprintf("SUM(c_%s) AS %s_ct", c, c))
	}
	halves := fmt.Sprintf(
		"SELECT debit_account AS account, subconto_dt AS sub, %s AS m, %s FROM %s WHERE debit_account IS NOT NULL UNION ALL SELECT credit_account, subconto_ct, %s, %s FROM %s WHERE credit_account IS NOT NULL",
		monthExpr, strings.Join(dcols, ", "), lt.table, monthExpr, strings.Join(ccols, ", "), lt.table)
	return fmt.Sprintf("SELECT account AS %s, sub AS %s, m AS %s, %s, COUNT(*) AS %s FROM (%s) h GROUP BY account, sub, m",
		ltAccountCol, ltSubcontoCol, totalsMonthCol, strings.Join(sums, ", "), storage.TotalsCountCol, halves)
}

func (e *Engine) rebuildLedgerTotals(ctx context.Context, lt *pgLedgerTotals) error {
	return e.rebuild(ctx, lt.table, lt.totalsTable, lt.state, lt.refill)
}

// refill - jamlanma jadvalini provodkalardan qaytadan töldiradi; provodka jadvalining qulfi - çaqiruvçida.
func (lt *pgLedgerTotals) refill(ctx context.Context, conn execQuerier) error {
	if _, err := conn.ExecContext(ctx, "DELETE FROM "+lt.totalsTable); err != nil {
		return translateError(err)
	}
	_, err := conn.ExecContext(ctx, fmt.Sprintf("INSERT INTO %s (%s) %s", lt.totalsTable, strings.Join(lt.columns(), ", "), lt.ledgerHalvesAggSQL()))
	return translateError(err)
}

// RebuildLedgerTotals — buxgalteriya registri jamlanmasini provodkalardan noldan
// qayta quradi.
func (e *Engine) RebuildLedgerTotals(ctx context.Context, ledger string) error {
	lt := e.cfg().ledgerTotals[LedgerTable(ledger)]
	if lt == nil {
		return fmt.Errorf("postgres: RebuildLedgerTotals: %q buxgalteriya registrida totals yoqilmagan", ledger)
	}
	return e.rebuildLedgerTotals(ctx, lt)
}

func (e *Engine) syncLedgerTotals(ctx context.Context, stale map[string]bool) error {
	conf := e.cfg()
	for _, name := range sortedKeys2(conf.ledgerTotals) {
		lt := conf.ledgerTotals[name]
		if !lt.state.Readable() || stale[lt.totalsTable] {
			if err := e.rebuildLedgerTotals(ctx, lt); err != nil {
				return err
			}
			continue
		}
		var hasTotals, hasMoves bool
		if err := e.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM "+lt.totalsTable+")").Scan(&hasTotals); err != nil {
			return translateError(err)
		}
		if hasTotals {
			continue
		}
		if err := e.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM "+lt.table+")").Scan(&hasMoves); err != nil {
			return translateError(err)
		}
		if hasMoves {
			if err := e.rebuildLedgerTotals(ctx, lt); err != nil {
				return err
			}
		}
	}
	return nil
}

type ledgerTotalsRow struct {
	account, subconto, month string
	dt, ct                   map[string]decimal.Decimal
	count                    int64
}

func (lt *pgLedgerTotals) readRows(ctx context.Context, e *Engine, query string) (map[string]ledgerTotalsRow, error) {
	rows, err := e.db.QueryContext(ctx, query)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	n := len(lt.resCols)
	out := map[string]ledgerTotalsRow{}
	for rows.Next() {
		raw := make([]any, 3+2*n+1)
		ptrs := make([]any, len(raw))
		for i := range raw {
			ptrs[i] = &raw[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, translateError(err)
		}
		row := ledgerTotalsRow{
			account: strings.ToLower(fmt.Sprintf("%v", normalizeScanned(raw[0]))),
			month:   fmt.Sprintf("%v", normalizeScanned(raw[2])),
			dt:      map[string]decimal.Decimal{}, ct: map[string]decimal.Decimal{},
		}
		sub, err := storage.CanonicalSubconto(normalizeScanned(raw[1]))
		if err != nil {
			return nil, fmt.Errorf("postgres: CheckTotals: %s: %w", lt.totalsTable, err)
		}
		row.subconto = sub
		for i, r := range lt.spec.Resources {
			d, err := decimal.NewFromString(fmt.Sprintf("%v", normalizeScanned(raw[3+i])))
			if err != nil {
				return nil, fmt.Errorf("postgres: CheckTotals: %s.%s: %w", lt.totalsTable, r.Name, err)
			}
			c, err := decimal.NewFromString(fmt.Sprintf("%v", normalizeScanned(raw[3+n+i])))
			if err != nil {
				return nil, fmt.Errorf("postgres: CheckTotals: %s.%s: %w", lt.totalsTable, r.Name, err)
			}
			row.dt[r.Name], row.ct[r.Name] = d, c
		}
		cn, _ := normalizeScanned(raw[len(raw)-1]).(int64)
		row.count = cn
		out[row.account+"\x00"+row.subconto+"\x00"+row.month] = row
	}
	return out, translateError(rows.Err())
}

func (e *Engine) checkLedgerTotals(ctx context.Context) ([]storage.TotalsMismatch, error) {
	var out []storage.TotalsMismatch
	conf := e.cfg()
	for _, name := range sortedKeys2(conf.ledgerTotals) {
		lt := conf.ledgerTotals[name]
		expected, err := lt.readRows(ctx, e, lt.ledgerHalvesAggSQL())
		if err != nil {
			return nil, err
		}
		actual, err := lt.readRows(ctx, e, "SELECT "+strings.Join(lt.columns(), ", ")+" FROM "+lt.totalsTable)
		if err != nil {
			return nil, err
		}
		keys := map[string]bool{}
		for k := range expected {
			keys[k] = true
		}
		for k := range actual {
			keys[k] = true
		}
		sorted := make([]string, 0, len(keys))
		for k := range keys {
			sorted = append(sorted, k)
		}
		sort.Strings(sorted)
		for _, k := range sorted {
			ex, ac := expected[k], actual[k]
			same := ex.count == ac.count
			for _, r := range lt.spec.Resources {
				if !ex.dt[r.Name].Equal(ac.dt[r.Name]) || !ex.ct[r.Name].Equal(ac.ct[r.Name]) {
					same = false
				}
			}
			if same {
				continue
			}
			row := ex
			if row.dt == nil {
				row = ac
			}
			mm := storage.TotalsMismatch{
				Register: lt.spec.Ledger, Month: row.month,
				Dims:     map[string]any{"account": row.account, "subconto": row.subconto},
				Expected: map[string]string{}, Actual: map[string]string{},
			}
			for _, r := range lt.spec.Resources {
				mm.Expected[r.Name+"_dt"] = storage.FormatTotalsValue(r, ex.dt[r.Name])
				mm.Expected[r.Name+"_ct"] = storage.FormatTotalsValue(r, ex.ct[r.Name])
				mm.Actual[r.Name+"_dt"] = storage.FormatTotalsValue(r, ac.dt[r.Name])
				mm.Actual[r.Name+"_ct"] = storage.FormatTotalsValue(r, ac.ct[r.Name])
			}
			mm.ExpectedCount, mm.ActualCount = ex.count, ac.count
			out = append(out, mm)
		}
	}
	return out, nil
}

// accountsArray — hisoblar ro'yxati parametri (UUID[] cast bilan).
func accountsArray(accounts []string, arg func(any) string) string {
	if len(accounts) == 0 {
		return ""
	}
	return arg(pq.Array(accounts)) + "::uuid[]"
}
