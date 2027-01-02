package postgres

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

// Registr jamlanmalari (2026-09-19) — qarang storage/totals.go. Jadval
// `totals_<Nom>`: o'lchovlar + `month` (UTC "YYYY-MM") + resurslar (oylik sof
// ishorali aylanma), PRIMARY KEY (o'lchovlar, month).

const totalsMonthCol = "month"

// RegisterTotalsTable — registrning jamlanma jadvali nomi.
func RegisterTotalsTable(name string) string { return safeIdent("totals", name) }

// registerTotalsDDL — jamlanma jadvali (faqat r.Totals bo'lsa chaqiriladi).
// Resurslar chegarasiz NUMERIC: yig'indi ustun aniqligidan oshsa ham xato bermaydi.
func registerTotalsDDL(r *metadata.RegisterDef) (string, error) {
	table := RegisterTotalsTable(r.Name)
	var cols, pk []string
	key := "PRIMARY KEY"
	for _, f := range r.Dimensions {
		typ, err := pgColumnType(f)
		if err != nil {
			return "", fmt.Errorf("Register.%s totals: %w", r.Name, err)
		}
		col := pgColumnName(f.Name) + " " + typ
		if storage.TotalsNullableDim(f) {
			key = "UNIQUE NULLS NOT DISTINCT" // PRIMARY KEY NULL qabul qilmaydi (PostgreSQL 15+)
		} else {
			col += " NOT NULL"
		}
		cols = append(cols, col)
		pk = append(pk, pgColumnName(f.Name))
	}
	cols = append(cols, totalsMonthCol+" VARCHAR(7) NOT NULL")
	pk = append(pk, totalsMonthCol)
	for _, f := range r.Resources {
		cols = append(cols, pgColumnName(f.Name)+" NUMERIC NOT NULL DEFAULT 0")
	}
	cols = append(cols, storage.TotalsCountCol+" BIGINT NOT NULL DEFAULT 0")
	cols = append(cols, key+" ("+strings.Join(pk, ", ")+")")
	return createTable(table, cols), nil
}

// pgTotals — bitta registrning ish vaqtidagi jamlanma tavsifi.
type pgTotals struct {
	spec        storage.TotalsSpec
	table       string // register_<nom>
	totalsTable string // totals_<nom>
	dimCols     []string
	resCols     []string
	state       *storage.TotalsState
}

// ConfigureTotals — sxemadagi `totals: {enabled: true}` registrlar uchun
// jamlanmani yoqadi: shundan keyin Tx.BulkInsert/DeleteWhere shu registr
// jadvallarida jamlanmani ham (bir tranzaksiyada) yangilaydi, qoldiq
// o'qish esa jamlanmadan foydalanadi. Ishga tushirishda va Konfigurator "▶" da
// çaqiriladi; yangi yoqilgan jamlanma SyncTotals uni qurgunça işlatilmaydi.
func (e *Engine) ConfigureTotals(reg *metadata.SchemaRegistry) {
	prev := e.conf.Load()
	c := &totalsConfig{}
	c.history = storage.NewHistoryIndex(storage.HistorySpecs(reg, CatalogTable, DocumentTable, DocumentSectionTable))
	c.audited = map[string]bool{}
	for _, ir := range reg.InformationRegisters {
		if ir.AuditTrail {
			c.audited[InfoRegisterTable(ir.Name)] = true
		}
	}
	c.totalsOff = nil
	e.configureLedgerTotals(c, prev, reg)
	c.totals = map[string]*pgTotals{}
	for _, name := range sortedKeys2(reg.Registers) {
		r := reg.Registers[name]
		if !r.Totals {
			c.off(prev, RegisterTable(r.Name), RegisterTotalsTable(r.Name))
			continue
		}
		tt := newTotals(r)
		tt.state = prev.totalsState(tt.table)
		c.totals[tt.table] = tt
	}
	e.conf.Store(c)
}

func newTotals(r *metadata.RegisterDef) *pgTotals {
	tt := &pgTotals{table: RegisterTable(r.Name), totalsTable: RegisterTotalsTable(r.Name)}
	tt.spec.Register = r.Name
	tt.spec.PeriodPrecision = time.Microsecond // timestamptz aniqligi
	for _, d := range r.Dimensions {
		tt.spec.Dimensions = append(tt.spec.Dimensions, d.Name)
		tt.dimCols = append(tt.dimCols, pgColumnName(d.Name))
	}
	for _, f := range r.Resources {
		tt.spec.Resources = append(tt.spec.Resources, storage.TotalsResource{Name: f.Name, Decimal: f.Type == metadata.TypeDecimal, Scale: int32(f.Scale)})
		tt.resCols = append(tt.resCols, pgColumnName(f.Name))
	}
	return tt
}

// applyRecords — yozilgan (sign=+1) yoki o'chiriladigan (sign=−1) qatorlar
// uchun jamlanmani yangilaydi.
func (tt *pgTotals) applyRecords(ctx context.Context, conn execQuerier, recs []storage.Record, sign int) error {
	deltas, err := storage.MovementDeltas(tt.spec, recs, sign)
	if err != nil {
		return err
	}
	return tt.apply(ctx, conn, deltas)
}

// EnsureTotals - yoqilgan, lekin bazada hali yöq jamlanma jadvallarini yaratadi: `totals` eski bazada keyin yoqilgan (O202).
// Ular böş qoladi, harakatlardan SyncTotals töldiradi. Sxema migratsiyasidan ötadigan dasturda (.exe) bunga hojat yöq, serverda
// (irmoqapi) esa migratsiya yurmaydi. Harakatlar jadvali ham yöq bölsa tegilmaydi.
func (e *Engine) EnsureTotals(ctx context.Context, reg *metadata.SchemaRegistry) error {
	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		return translateError(err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockSchema(ctx, tx); err != nil { // ikki server birga işga tuşişi mumkin
		return err
	}
	ensure := func(moves, table string, ddl func() (string, error)) error {
		if ok, err := tableExists(ctx, tx, moves); err != nil || !ok {
			return err
		}
		if ok, err := tableExists(ctx, tx, table); err != nil || ok {
			return err
		}
		stmt, err := ddl()
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, stmt)
		return translateError(err)
	}
	for _, name := range sortedKeys2(reg.Registers) {
		if r := reg.Registers[name]; r.Totals {
			if err := ensure(RegisterTable(name), RegisterTotalsTable(name), func() (string, error) { return registerTotalsDDL(r) }); err != nil {
				return err
			}
		}
	}
	for _, name := range sortedKeys2(reg.AccountingRegisters) {
		if r := reg.AccountingRegisters[name]; r.Totals {
			if err := ensure(LedgerTable(name), LedgerTotalsTable(name), func() (string, error) { return ledgerTotalsDDL(r) }); err != nil {
				return err
			}
		}
	}
	return translateError(tx.Commit())
}

// SyncTotals — jamlanmali registrlarda jamlanma bo'sh, lekin harakatlar bor
// bo'lsa (masalan totals keyin yoqilgan) yoki eskirgan deb belgilangan bölsa (totals_stale.go) — qayta qurish. Ishga
// tushirishda, DDL'dan keyin chaqiriladi.
func (e *Engine) SyncTotals(ctx context.Context) error {
	conf := e.cfg()
	if len(conf.totals)+len(conf.ledgerTotals)+len(conf.totalsOff) == 0 {
		return nil
	}
	stale, err := e.staleTotals(ctx)
	if err != nil {
		return err
	}
	if err := e.clearDisabledTotals(ctx, stale); err != nil {
		return err
	}
	if err := e.syncLedgerTotals(ctx, stale); err != nil {
		return err
	}
	for _, name := range sortedKeys2(conf.totals) {
		tt := conf.totals[name]
		if !tt.state.Readable() || stale[tt.totalsTable] {
			if err := e.rebuildTotals(ctx, tt); err != nil {
				return err
			}
			continue
		}
		var hasTotals, hasMoves bool
		if err := e.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM "+tt.totalsTable+")").Scan(&hasTotals); err != nil {
			return translateError(err)
		}
		if hasTotals {
			continue
		}
		if err := e.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM "+tt.table+")").Scan(&hasMoves); err != nil {
			return translateError(err)
		}
		if hasMoves {
			if err := e.rebuildTotals(ctx, tt); err != nil {
				return err
			}
		}
	}
	return nil
}

// RebuildTotals — registr jamlanmasini harakatlardan noldan qayta quradi
// (tuzatish/qayta tiklash uchun).
func (e *Engine) RebuildTotals(ctx context.Context, register string) error {
	tt := e.cfg().totals[RegisterTable(register)]
	if tt == nil {
		return fmt.Errorf("postgres: RebuildTotals: %q registrida totals yoqilmagan", register)
	}
	return e.rebuildTotals(ctx, tt)
}

func (e *Engine) rebuildTotals(ctx context.Context, tt *pgTotals) error {
	return e.rebuild(ctx, tt.table, tt.totalsTable, tt.state, tt.refill)
}

// refill - jamlanma jadvalini harakatlardan qaytadan töldiradi; harakat jadvalining qulfi - çaqiruvçida.
func (tt *pgTotals) refill(ctx context.Context, conn execQuerier) error {
	if _, err := conn.ExecContext(ctx, "DELETE FROM "+tt.totalsTable); err != nil {
		return translateError(err)
	}
	cols := append(append(append([]string{}, tt.dimCols...), totalsMonthCol), tt.resCols...)
	cols = append(cols, storage.TotalsCountCol)
	monthExpr := "to_char(" + colPeriod + " AT TIME ZONE 'UTC', 'YYYY-MM')"
	sel := append(append(append([]string{}, tt.dimCols...), monthExpr), func() []string {
		out := make([]string, len(tt.resCols))
		for i, c := range tt.resCols {
			out[i] = signedSumSQL(c)
		}
		return out
	}()...)
	sel = append(sel, "COUNT(*)")
	q := fmt.Sprintf("INSERT INTO %s (%s) SELECT %s FROM %s GROUP BY %s",
		tt.totalsTable, strings.Join(cols, ", "), strings.Join(sel, ", "), tt.table,
		strings.Join(append(append([]string{}, tt.dimCols...), monthExpr), ", "))
	_, err := conn.ExecContext(ctx, q)
	return translateError(err)
}

// CheckTotals — barcha jamlanmali registrlar uchun jamlanma harakatlar
// yig'indisiga mosligini tekshiradi (oflayn, to'liq skan). Nomuvofiq qatorlar
// ro'yxatini qaytaradi (bo'sh — hammasi mos).
func (e *Engine) CheckTotals(ctx context.Context) ([]storage.TotalsMismatch, error) {
	out, err := e.checkLedgerTotals(ctx)
	if err != nil {
		return nil, err
	}
	conf := e.cfg()
	for _, name := range sortedKeys2(conf.totals) {
		tt := conf.totals[name]
		// Kutilgan: harakatlardan (o'lchovlar, oy) bo'yicha ishorali yig'indi.
		monthExpr := "to_char(" + colPeriod + " AT TIME ZONE 'UTC', 'YYYY-MM')"
		cols := append(append([]string{}, tt.dimCols...), monthExpr+" AS "+totalsMonthCol)
		res := make([]string, len(tt.resCols))
		for i, c := range tt.resCols {
			res[i] = signedSumSQL(c) + " AS " + c
		}
		res = append(res, "COUNT(*) AS "+storage.TotalsCountCol)
		expected, err := e.readTotalsRows(ctx, tt, fmt.Sprintf("SELECT %s FROM %s GROUP BY %s",
			strings.Join(append(cols, res...), ", "), tt.table, strings.Join(append(append([]string{}, tt.dimCols...), monthExpr), ", ")))
		if err != nil {
			return nil, err
		}
		actual, err := e.readTotalsRows(ctx, tt, fmt.Sprintf("SELECT %s FROM %s",
			strings.Join(append(append(append(append([]string{}, tt.dimCols...), totalsMonthCol), tt.resCols...), storage.TotalsCountCol), ", "), tt.totalsTable))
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
			for _, r := range tt.spec.Resources {
				if !ex.res[r.Name].Equal(ac.res[r.Name]) { // yo'q qator — nol qiymat
					same = false
				}
			}
			if same {
				continue
			}
			row := ex
			if row.res == nil {
				row = ac
			}
			mm := storage.TotalsMismatch{Register: tt.spec.Register, Dims: row.dims, Month: row.month}
			mm.Expected = decimalsToStrings(tt.spec, ex.res)
			mm.Actual = decimalsToStrings(tt.spec, ac.res)
			mm.ExpectedCount, mm.ActualCount = ex.count, ac.count
			out = append(out, mm)
		}
	}
	return out, nil
}

type totalsRow struct {
	dims  map[string]any
	month string
	res   map[string]decimal.Decimal
	count int64
}

func decimalsToStrings(spec storage.TotalsSpec, m map[string]decimal.Decimal) map[string]string {
	if m == nil {
		return nil
	}
	out := make(map[string]string, len(m))
	for _, r := range spec.Resources {
		out[r.Name] = storage.FormatTotalsValue(r, m[r.Name])
	}
	return out
}

// readTotalsRows — (o'lchovlar, oy, resurslar) so'rovi natijasini kalit bo'yicha xaritaga o'qiydi.
func (e *Engine) readTotalsRows(ctx context.Context, tt *pgTotals, query string) (map[string]totalsRow, error) {
	rows, err := e.db.QueryContext(ctx, query)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	out := map[string]totalsRow{}
	for rows.Next() {
		raw := make([]any, len(tt.dimCols)+1+len(tt.resCols)+1)
		ptrs := make([]any, len(raw))
		for i := range raw {
			ptrs[i] = &raw[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, translateError(err)
		}
		row := totalsRow{dims: map[string]any{}, res: map[string]decimal.Decimal{}}
		var key strings.Builder
		for i, n := range tt.spec.Dimensions {
			v := normalizeScanned(raw[i])
			row.dims[n] = v
			fmt.Fprintf(&key, "%v\x00", v)
		}
		row.month = fmt.Sprintf("%v", normalizeScanned(raw[len(tt.dimCols)]))
		key.WriteString(row.month)
		for i, r := range tt.spec.Resources {
			d, err := decimal.NewFromString(fmt.Sprintf("%v", normalizeScanned(raw[len(tt.dimCols)+1+i])))
			if err != nil {
				return nil, fmt.Errorf("postgres: CheckTotals: %s.%s: %w", tt.totalsTable, r.Name, err)
			}
			row.res[r.Name] = d
		}
		cn, _ := normalizeScanned(raw[len(raw)-1]).(int64)
		row.count = cn
		out[key.String()] = row
	}
	return out, translateError(rows.Err())
}

// totalsForList — ListBalances uchun jamlanmadan foydalanish qarori. AsOf + Limit
// (sahifalangan ro'yxat, ma'lum sanadagi qoldiq) holatida jamlanma yo'li ("oldingi
// oylar jamlanmasi UNION ALL oy dumi") sahifadan OLDIN butun jadvalni yig'ishga
// majbur (UNION ALL oqimli GROUP BY + LIMIT ni buzadi) — 1M harakatda 117 ms (PG) /
// 699 ms (SQLite) vs harakatlar indeksidan oqimli yo'lda 1.9 / 18 ms
// (docs/bench, 2026-09-19). Shuning uchun bunday sahifa harakatlardan hisoblanadi
// (nil jamlanma); jamlanma — sahifasiz (Limit == 0) yoki AsOf'siz so'rovlarda.
func totalsForList(tt *pgTotals, asOf *time.Time, limit int) *pgTotals {
	if asOf != nil && limit > 0 {
		return nil
	}
	return tt
}
