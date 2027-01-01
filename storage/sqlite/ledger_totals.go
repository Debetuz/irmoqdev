package sqlite

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Buxgalteriya registri jamlanmalari (2026-09-19) — qarang storage/ledger_totals.go
// va postgres tengdoshi. Jadval `ltotals_<Nom>`: account TEXT + subconto TEXT
// (kanonik JSON) + month + har resurs uchun `<res>_dt`/`<res>_ct` (decimal —
// kanonik shkalali matn, butun — INTEGER) + mov_count; PRIMARY KEY (account,
// subconto, month). Yozish: o'qish-o'zgartirish-yozish Go'da (shopspring, aniq);
// SQLite'da yagona yozuvchi (BEGIN IMMEDIATE) — poyga yo'q. O'qish: aniq
// butun-son yig'indi (scalarExpr) — float yo'q.

const (
	ltAccountCol  = "account"
	ltSubcontoCol = "subconto"
)

// LedgerTotalsTable — buxgalteriya registrining jamlanma jadvali nomi.
func LedgerTotalsTable(name string) string { return safeIdent("ltotals", name) }

func ledgerTotalsDDL(r *metadata.AccountingRegisterDef) (string, error) {
	table := LedgerTotalsTable(r.Name)
	cols := []string{
		ltAccountCol + " TEXT NOT NULL",
		ltSubcontoCol + " TEXT NOT NULL DEFAULT '{}'",
		totalsMonthCol + " TEXT NOT NULL",
	}
	for _, f := range r.Resources {
		typ, err := sqliteColumnType(f)
		if err != nil {
			return "", fmt.Errorf("AccountingRegister.%s totals: %w", r.Name, err)
		}
		for _, side := range []string{"_dt", "_ct"} {
			name := sqliteColumnName(f.Name) + side
			col := name + " " + typ + " NOT NULL"
			if f.Type == metadata.TypeDecimal {
				col += " " + sqliteDecimalCheck(name, f.Scale)
			}
			cols = append(cols, col)
		}
	}
	cols = append(cols, storage.TotalsCountCol+" INTEGER NOT NULL DEFAULT 0")
	cols = append(cols, "PRIMARY KEY ("+ltAccountCol+", "+ltSubcontoCol+", "+totalsMonthCol+")")
	return createTable(table, cols), nil
}

// sqlLedgerTotals — bitta buxgalteriya registrining ish vaqtidagi jamlanma tavsifi.
type sqlLedgerTotals struct {
	spec        storage.LedgerTotalsSpec
	table       string // ledger_<nom>
	totalsTable string // ltotals_<nom>
	resCols     []string
	resKinds    []column
	state       *storage.TotalsState
}

func (e *Engine) configureLedgerTotals(c, prev *totalsConfig, reg *metadata.SchemaRegistry) error {
	c.ledgerTotals = map[string]*sqlLedgerTotals{}
	for _, name := range sortedKeys2(reg.AccountingRegisters) {
		r := reg.AccountingRegisters[name]
		if !r.Totals {
			c.totalsOff = append(c.totalsOff, LedgerTotalsTable(r.Name))
			continue
		}
		lt, err := newLedgerTotals(r)
		if err != nil {
			return err
		}
		lt.state = prev.totalsState(lt.table)
		c.ledgerTotals[lt.table] = lt
	}
	return nil
}

func newLedgerTotals(r *metadata.AccountingRegisterDef) (*sqlLedgerTotals, error) {
	lt := &sqlLedgerTotals{table: LedgerTable(r.Name), totalsTable: LedgerTotalsTable(r.Name)}
	lt.spec.Ledger = r.Name
	for _, f := range r.Resources {
		typ, err := sqliteColumnType(f)
		if err != nil {
			return nil, err
		}
		k, err := parseDeclType(typ)
		if err != nil {
			return nil, err
		}
		lt.spec.Resources = append(lt.spec.Resources, storage.TotalsResource{Name: f.Name, Decimal: f.Type == metadata.TypeDecimal, Scale: int32(f.Scale)})
		lt.resCols = append(lt.resCols, sqliteColumnName(f.Name))
		lt.resKinds = append(lt.resKinds, k)
	}
	return lt, nil
}

func (lt *sqlLedgerTotals) columns() []string {
	cols := []string{ltAccountCol, ltSubcontoCol, totalsMonthCol}
	for _, c := range lt.resCols {
		cols = append(cols, c+"_dt")
	}
	for _, c := range lt.resCols {
		cols = append(cols, c+"_ct")
	}
	return append(cols, storage.TotalsCountCol)
}

func parseStoredDecimal(table string, v any) (decimal.Decimal, error) {
	if b, ok := v.([]byte); ok {
		v = string(b)
	}
	switch x := v.(type) {
	case string:
		d, err := decimal.NewFromString(x)
		if err != nil {
			return decimal.Zero, fmt.Errorf("sqlite: %s: %q decimal emas: %w", table, x, err)
		}
		return d, nil
	case int64:
		return decimal.NewFromInt(x), nil
	case nil:
		return decimal.Zero, nil
	default:
		return decimal.Zero, fmt.Errorf("sqlite: %s: kutilmagan qiymat turi %T", table, v)
	}
}

// apply — deltalarni jamlanmaga qo'shadi: o'qish -> Go'da aniq qo'shish -> UPSERT.
func (lt *sqlLedgerTotals) apply(ctx context.Context, conn execQuerier, deltas []storage.LedgerTotalsDelta) error {
	cols := lt.columns()
	n := len(lt.resCols)
	pk := []string{ltAccountCol, ltSubcontoCol, totalsMonthCol}
	sets := make([]string, 0, len(cols)-3)
	for _, c := range cols[3:] {
		sets = append(sets, c+" = excluded."+c)
	}
	keyWhere := strings.Join([]string{ltAccountCol + " = ?", ltSubcontoCol + " = ?", totalsMonthCol + " = ?"}, " AND ")
	valueCols := cols[3:]
	selectSQL := fmt.Sprintf("SELECT %s FROM %s WHERE %s", strings.Join(valueCols, ", "), lt.totalsTable, keyWhere)
	deleteSQL := fmt.Sprintf("DELETE FROM %s WHERE %s", lt.totalsTable, keyWhere)
	upsertSQL := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s) ON CONFLICT (%s) DO UPDATE SET %s",
		lt.totalsTable, strings.Join(cols, ", "), strings.TrimSuffix(strings.Repeat("?, ", len(cols)), ", "),
		strings.Join(pk, ", "), strings.Join(sets, ", "))

	selStmt := newTotalsStmt(ctx, conn, selectSQL, len(deltas))
	delStmt := newTotalsStmt(ctx, conn, deleteSQL, len(deltas))
	upsStmt := newTotalsStmt(ctx, conn, upsertSQL, len(deltas))
	defer selStmt.close()
	defer delStmt.close()
	defer upsStmt.close()

	for _, d := range deltas {
		keyArgs := []any{d.Account, d.Subconto, d.Month}
		raw := make([]any, len(valueCols))
		ptrs := make([]any, len(raw))
		for i := range raw {
			ptrs[i] = &raw[i]
		}
		current := make([]decimal.Decimal, 2*n)
		var curCount int64
		err := selStmt.queryRow(ctx, keyArgs...).Scan(ptrs...)
		switch {
		case err == nil:
			curCount, _ = raw[len(raw)-1].(int64)
			for i := 0; i < 2*n; i++ {
				dd, perr := parseStoredDecimal(lt.totalsTable, raw[i])
				if perr != nil {
					return perr
				}
				current[i] = dd
			}
		case isNoRows(err):
			// yangi qator: 0 dan boshlanadi
		default:
			return translateError(err)
		}
		newCount := curCount + d.Count
		if newCount <= 0 {
			if _, err := delStmt.exec(ctx, keyArgs...); err != nil {
				return translateError(err)
			}
			continue
		}
		args := append([]any{}, keyArgs...)
		for side, delta := range [][]decimal.Decimal{d.Dt, d.Ct} {
			for i, r := range lt.spec.Resources {
				v, err := totalsValue(r, current[side*n+i].Add(delta[i]))
				if err != nil {
					return fmt.Errorf("sqlite: ledger totals %s.%s: %w", lt.totalsTable, r.Name, err)
				}
				args = append(args, v)
			}
		}
		args = append(args, newCount)
		if _, err := upsStmt.exec(ctx, args...); err != nil {
			return translateError(err)
		}
	}
	return nil
}

func (lt *sqlLedgerTotals) applyRecords(ctx context.Context, conn execQuerier, recs []storage.Record, sign int) error {
	deltas, err := storage.LedgerDeltas(lt.spec, recs, sign)
	if err != nil {
		return err
	}
	return lt.apply(ctx, conn, deltas)
}

// ledgerRecords — ledger jadvalidan (shart bo'yicha) provodkalarni jamlanma
// hisobi uchun o'qiydi: hisoblar, subconto, period, resurslar.
func (e *Engine) ledgerRecords(ctx context.Context, conn execQuerier, lt *sqlLedgerTotals, clause string, args []any) ([]storage.Record, error) {
	cols := append([]string{"debit_account", "credit_account", "subconto_dt", "subconto_ct", colPeriod}, lt.resCols...)
	q := fmt.Sprintf("SELECT %s FROM %s", strings.Join(cols, ", "), lt.table)
	if clause != "" {
		q += " WHERE " + clause
	}
	rows, err := conn.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	var out []storage.Record
	for rows.Next() {
		raw := make([]any, len(cols))
		ptrs := make([]any, len(raw))
		for i := range raw {
			ptrs[i] = &raw[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, translateError(err)
		}
		f := map[string]any{}
		for i, n := range []string{"debit_account", "credit_account", "subconto_dt", "subconto_ct"} {
			v := raw[i]
			if b, ok := v.([]byte); ok {
				v = string(b)
			}
			f[n] = v
		}
		p, err := fromDBValue(column{kind: kindTimestamp}, raw[4])
		if err != nil {
			return nil, err
		}
		f["period"] = p
		for i, r := range lt.spec.Resources {
			v := raw[5+i]
			if b, ok := v.([]byte); ok {
				v = string(b)
			}
			f[r.Name] = v
		}
		out = append(out, storage.Record{Fields: f})
	}
	return out, translateError(rows.Err())
}

// deleteWithLedgerTotals — jamlanmali ledger'da DeleteWhere: o'chiriladigan
// qatorlar avval o'qiladi, manfiy delta qo'llanadi, keyin qatorlar o'chiriladi.
func (e *Engine) deleteWithLedgerTotals(ctx context.Context, conn execQuerier, lt *sqlLedgerTotals, table string, where []storage.Condition) (int64, error) {
	if err := assertDeleteAllowed(table, where); err != nil {
		return 0, err
	}
	cols, err := e.tableColumns(ctx, conn, table)
	if err != nil {
		return 0, err
	}
	clause, args, err := buildWhere(table, cols, where)
	if err != nil {
		return 0, err
	}
	recs, err := e.ledgerRecords(ctx, conn, lt, clause, args)
	if err != nil {
		return 0, err
	}
	if err := lt.applyRecords(ctx, conn, recs, -1); err != nil {
		return 0, err
	}
	return e.deleteWhere(ctx, conn, table, where)
}

// halvesSQL — provodka "yarimlari" manbasi (postgres tengdoshi): ustunlar
// account, sub, period, d_<res>, c_<res> (ANIQ butun sonlar). cut != nil:
// cut oyidan OLDINGI oylar jamlanmadan (period = oy boshi), qolgani
// provodkalardan; cut == nil: lt yo'q — hammasi provodkalardan, lt bor —
// hammasi jamlanmadan. Natija: SQL va "?" argumentlari (SQL matni tartibida).
func (lt *sqlLedgerTotals) halvesSQL(table string, names []string, scalars []string, cut *time.Time, accounts []string) (string, []any, error) {
	dcols, ccols := make([]string, len(names)), make([]string, len(names))
	for i, n := range names {
		dcols[i] = fmt.Sprintf("%s AS d_%s, 0 AS c_%s", scalars[i], n, n)
		ccols[i] = fmt.Sprintf("0, %s", scalars[i])
	}
	inList := ""
	if len(accounts) > 0 {
		inList = "(" + strings.TrimSuffix(strings.Repeat("?, ", len(accounts)), ", ") + ")"
	}
	// where — (hisob filtri, qo'shimcha shartlar) SQL matni va argumentlari.
	where := func(acctCol string, extra []string, extraArgs []any) (string, []any) {
		var conds []string
		var args []any
		if inList != "" {
			conds = append(conds, acctCol+" IN "+inList)
			for _, a := range accounts {
				args = append(args, a)
			}
		}
		conds = append(conds, extra...)
		args = append(args, extraArgs...)
		if len(conds) == 0 {
			return "", nil
		}
		return " WHERE " + strings.Join(conds, " AND "), args
	}

	var rawExtra []string
	var rawExtraArgs []any
	totalsSQL := ""
	var totalsArgs []any
	if lt != nil {
		var monthConds []string
		var monthArgs []any
		if cut != nil {
			rawExtra = []string{colPeriod + " >= ?"}
			rawExtraArgs = []any{formatTime(storage.TotalsMonthStart(*cut))}
			monthConds = []string{totalsMonthCol + " < ?"}
			monthArgs = []any{storage.TotalsMonthKey(*cut)}
		}
		tcols := make([]string, len(names))
		for i, n := range names {
			idx := -1
			for j, c := range lt.resCols {
				if c == n {
					idx = j
				}
			}
			if idx < 0 {
				return "", nil, fmt.Errorf("sqlite: %s: %q resursi jamlanmada yo'q", lt.totalsTable, n)
			}
			dt, err := scalarExpr(lt.totalsTable, n+"_dt", lt.resKinds[idx])
			if err != nil {
				return "", nil, err
			}
			ct, err := scalarExpr(lt.totalsTable, n+"_ct", lt.resKinds[idx])
			if err != nil {
				return "", nil, err
			}
			tcols[i] = fmt.Sprintf("%s AS d_%s, %s AS c_%s", dt, n, ct, n)
		}
		tw, ta := where(ltAccountCol, monthConds, monthArgs)
		totalsSQL = fmt.Sprintf("SELECT %s AS account, %s AS sub, (%s || '-01T00:00:00.000000000Z') AS %s, %s FROM %s%s",
			ltAccountCol, ltSubcontoCol, totalsMonthCol, colPeriod, strings.Join(tcols, ", "), lt.totalsTable, tw)
		totalsArgs = ta
		if cut == nil {
			return totalsSQL, totalsArgs, nil // hammasi jamlanmadan
		}
	}
	// Balansdan taşqari provodkaning böş (NULL) tomoni yarim emas. NOT NULL ustunda SQLite şartni özi olib taşlaydi.
	side := func(col string) (string, []any) {
		extra := rawExtra
		if inList == "" {
			extra = append([]string{col + " IS NOT NULL"}, rawExtra...)
		}
		return where(col, extra, rawExtraArgs)
	}
	dw, da := side("debit_account")
	cw, ca := side("credit_account")
	sql := fmt.Sprintf(
		"SELECT debit_account AS account, subconto_dt AS sub, %s AS %s, %s FROM %s%s UNION ALL SELECT credit_account, subconto_ct, %s, %s FROM %s%s",
		colPeriod, colPeriod, strings.Join(dcols, ", "), table, dw,
		colPeriod, strings.Join(ccols, ", "), table, cw,
	)
	args := append(append([]any{}, da...), ca...)
	if totalsSQL != "" {
		sql += " UNION ALL " + totalsSQL
		args = append(args, totalsArgs...)
	}
	return sql, args, nil
}

// SyncLedger — jamlanma bo'sh, provodkalar bor bo'lsa qayta quradi.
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

// RebuildLedgerTotals — buxgalteriya registri jamlanmasini provodkalardan noldan
// qayta quradi.
func (e *Engine) RebuildLedgerTotals(ctx context.Context, ledger string) error {
	lt := e.cfg().ledgerTotals[LedgerTable(ledger)]
	if lt == nil {
		return fmt.Errorf("sqlite: RebuildLedgerTotals: %q buxgalteriya registrida totals yoqilmagan", ledger)
	}
	return e.rebuildLedgerTotals(ctx, lt)
}

func (e *Engine) rebuildLedgerTotals(ctx context.Context, lt *sqlLedgerTotals) error {
	tx, err := e.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	st := tx.(*sqliteTx)
	if err := e.refillLedgerTotals(ctx, st.tx, lt); err != nil {
		return err
	}
	if err := e.clearStale(ctx, st.tx, lt.totalsTable); err != nil {
		return err
	}
	return lt.state.Commit(func() error { return tx.Commit(ctx) })
}

// refillLedgerTotals - jamlanma jadvalini provodkalardan qaytadan töldiradi.
func (e *Engine) refillLedgerTotals(ctx context.Context, conn execQuerier, lt *sqlLedgerTotals) error {
	if _, err := conn.ExecContext(ctx, "DELETE FROM "+lt.totalsTable); err != nil {
		return translateError(err)
	}
	recs, err := e.ledgerRecords(ctx, conn, lt, "", nil)
	if err != nil {
		return err
	}
	return lt.applyRecords(ctx, conn, recs, +1)
}

type ledgerTotalsRow struct {
	account, subconto, month string
	dt, ct                   map[string]decimal.Decimal
	count                    int64
}

func (e *Engine) checkLedgerTotals(ctx context.Context) ([]storage.TotalsMismatch, error) {
	var out []storage.TotalsMismatch
	conf := e.cfg()
	for _, name := range sortedKeys2(conf.ledgerTotals) {
		lt := conf.ledgerTotals[name]
		recs, err := e.ledgerRecords(ctx, e.db, lt, "", nil)
		if err != nil {
			return nil, err
		}
		deltas, err := storage.LedgerDeltas(lt.spec, recs, +1)
		if err != nil {
			return nil, err
		}
		keyOf := func(a, s, m string) string { return a + "\x00" + s + "\x00" + m }
		expected := map[string]ledgerTotalsRow{}
		for _, d := range deltas {
			row := ledgerTotalsRow{account: d.Account, subconto: d.Subconto, month: d.Month,
				dt: map[string]decimal.Decimal{}, ct: map[string]decimal.Decimal{}, count: d.Count}
			for i, r := range lt.spec.Resources {
				row.dt[r.Name], row.ct[r.Name] = d.Dt[i], d.Ct[i]
			}
			expected[keyOf(d.Account, d.Subconto, d.Month)] = row
		}

		cols := lt.columns()
		rows, err := e.db.QueryContext(ctx, fmt.Sprintf("SELECT %s FROM %s", strings.Join(cols, ", "), lt.totalsTable))
		if err != nil {
			return nil, translateError(err)
		}
		actual := map[string]ledgerTotalsRow{}
		n := len(lt.resCols)
		for rows.Next() {
			raw := make([]any, len(cols))
			ptrs := make([]any, len(raw))
			for i := range raw {
				ptrs[i] = &raw[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				rows.Close()
				return nil, translateError(err)
			}
			str := func(v any) string {
				if b, ok := v.([]byte); ok {
					return string(b)
				}
				return fmt.Sprintf("%v", v)
			}
			sub, err := storage.CanonicalSubconto(str(raw[1]))
			if err != nil {
				rows.Close()
				return nil, err
			}
			row := ledgerTotalsRow{account: str(raw[0]), subconto: sub, month: str(raw[2]),
				dt: map[string]decimal.Decimal{}, ct: map[string]decimal.Decimal{}}
			for i, r := range lt.spec.Resources {
				d, err := parseStoredDecimal(lt.totalsTable, raw[3+i])
				if err != nil {
					rows.Close()
					return nil, err
				}
				c, err := parseStoredDecimal(lt.totalsTable, raw[3+n+i])
				if err != nil {
					rows.Close()
					return nil, err
				}
				row.dt[r.Name], row.ct[r.Name] = d, c
			}
			row.count, _ = raw[len(raw)-1].(int64)
			actual[keyOf(row.account, row.subconto, row.month)] = row
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, translateError(err)
		}
		rows.Close()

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
			base := ex
			if base.dt == nil {
				base = ac
			}
			mm := storage.TotalsMismatch{
				Register: lt.spec.Ledger, Month: base.month,
				Dims:     map[string]any{"account": base.account, "subconto": base.subconto},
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
