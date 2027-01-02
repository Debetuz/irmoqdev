package sqlite

import (
	"context"
	"database/sql"
	"errors"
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
// ishorali aylanma; decimal — kanonik shkalali matn, butun — INTEGER),
// PRIMARY KEY (o'lchovlar, month). Yozish: o'qish-o'zgartirish-yozish Go'da
// (shopspring — aniq); SQLite'da yagona yozuvchi (BEGIN IMMEDIATE) shuning
// uchun poyga yo'q. O'qish: aniq butun-son yig'indi (scalarExpr) — float yo'q.

const totalsMonthCol = "month"

// RegisterTotalsTable — registrning jamlanma jadvali nomi.
func RegisterTotalsTable(name string) string { return safeIdent("totals", name) }

// registerTotalsDDL — jamlanma jadvali (faqat r.Totals bo'lsa chaqiriladi).
func registerTotalsDDL(r *metadata.RegisterDef) (string, error) {
	table := RegisterTotalsTable(r.Name)
	var cols, pk []string
	for _, f := range r.Dimensions {
		typ, err := sqliteColumnType(f)
		if err != nil {
			return "", fmt.Errorf("Register.%s totals: %w", r.Name, err)
		}
		col := sqliteColumnName(f.Name) + " " + typ
		if !storage.TotalsNullableDim(f) { // SQLite'da PRIMARY KEY ustuni NULL bölişi mumkin
			col += " NOT NULL"
		}
		cols = append(cols, col)
		pk = append(pk, sqliteColumnName(f.Name))
	}
	cols = append(cols, totalsMonthCol+" TEXT NOT NULL")
	pk = append(pk, totalsMonthCol)
	for _, f := range r.Resources {
		typ, err := sqliteColumnType(f)
		if err != nil {
			return "", fmt.Errorf("Register.%s totals: %w", r.Name, err)
		}
		col := sqliteColumnName(f.Name) + " " + typ + " NOT NULL"
		if f.Type == metadata.TypeDecimal {
			col += " " + sqliteDecimalCheck(sqliteColumnName(f.Name), f.Scale)
		}
		cols = append(cols, col)
	}
	cols = append(cols, storage.TotalsCountCol+" INTEGER NOT NULL DEFAULT 0")
	cols = append(cols, "PRIMARY KEY ("+strings.Join(pk, ", ")+")")
	return createTable(table, cols), nil
}

// sqlTotals — bitta registrning ish vaqtidagi jamlanma tavsifi.
type sqlTotals struct {
	spec        storage.TotalsSpec
	table       string
	totalsTable string
	dimCols     []string
	dimKinds    []column
	resCols     []string
	resKinds    []column
	state       *storage.TotalsState
}

// ConfigureTotals — sxemadagi `totals: {enabled: true}` registrlar uchun
// jamlanmani yoqadi (qarang postgres tengdoshi). Ishga tushirishda va Konfigurator "▶" da
// çaqiriladi; yangi yoqilgan jamlanma SyncTotals uni qurgunça işlatilmaydi.
func (e *Engine) ConfigureTotals(reg *metadata.SchemaRegistry) error {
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
	if err := e.configureLedgerTotals(c, prev, reg); err != nil {
		return err
	}
	c.totals = map[string]*sqlTotals{}
	c.dimTypes = make(map[string]map[string]metadata.DataType, len(reg.Registers))
	for _, name := range sortedKeys2(reg.Registers) {
		r := reg.Registers[name]
		types := make(map[string]metadata.DataType, len(r.Dimensions))
		for _, d := range r.Dimensions {
			types[d.Name] = d.Type
		}
		c.dimTypes[RegisterTable(r.Name)] = types
		if !r.Totals {
			c.totalsOff = append(c.totalsOff, RegisterTotalsTable(r.Name))
			continue
		}
		tt, err := newTotals(r)
		if err != nil {
			return err
		}
		tt.state = prev.totalsState(tt.table)
		c.totals[tt.table] = tt
	}
	e.conf.Store(c)
	return nil
}

func newTotals(r *metadata.RegisterDef) (*sqlTotals, error) {
	tt := &sqlTotals{table: RegisterTable(r.Name), totalsTable: RegisterTotalsTable(r.Name)}
	tt.spec.Register = r.Name
	for _, d := range r.Dimensions {
		typ, err := sqliteColumnType(d)
		if err != nil {
			return nil, err
		}
		k, err := parseDeclType(typ)
		if err != nil {
			return nil, err
		}
		tt.spec.Dimensions = append(tt.spec.Dimensions, d.Name)
		tt.dimCols = append(tt.dimCols, sqliteColumnName(d.Name))
		tt.dimKinds = append(tt.dimKinds, k)
	}
	for _, f := range r.Resources {
		typ, err := sqliteColumnType(f)
		if err != nil {
			return nil, err
		}
		k, err := parseDeclType(typ)
		if err != nil {
			return nil, err
		}
		tt.spec.Resources = append(tt.spec.Resources, storage.TotalsResource{Name: f.Name, Decimal: f.Type == metadata.TypeDecimal, Scale: int32(f.Scale)})
		tt.resCols = append(tt.resCols, sqliteColumnName(f.Name))
		tt.resKinds = append(tt.resKinds, k)
	}
	return tt, nil
}

// apply — deltalarni jamlanmaga qo'shadi: o'qish (mavjud qiymat) -> Go'da aniq
// qo'shish -> INSERT yoki UPDATE (mutlaq qiymat). UPSERT emas: böş ixtiyoriy ölçov NULL, ON CONFLICT esa NULL kalitni
// tengdoş hisoblamaydi (yozuvçi bitta - orada boşqa qator paydo bölmaydi).
func (tt *sqlTotals) apply(ctx context.Context, conn execQuerier, deltas []storage.TotalsDelta) error {
	cols := append(append(append([]string{}, tt.dimCols...), totalsMonthCol), tt.resCols...)
	cols = append(cols, storage.TotalsCountCol)
	pk := append(append([]string{}, tt.dimCols...), totalsMonthCol)
	sets := make([]string, len(tt.resCols)+1)
	for i, c := range tt.resCols {
		sets[i] = c + " = ?"
	}
	sets[len(tt.resCols)] = storage.TotalsCountCol + " = ?"
	var whereParts []string
	for _, c := range pk {
		whereParts = append(whereParts, c+" IS ?") // IS - NULL ham mos keladi
	}
	where := strings.Join(whereParts, " AND ")
	deleteSQL := fmt.Sprintf("DELETE FROM %s WHERE %s", tt.totalsTable, where)
	selectSQL := fmt.Sprintf("SELECT %s, %s FROM %s WHERE %s", strings.Join(tt.resCols, ", "), storage.TotalsCountCol, tt.totalsTable, where)
	insertSQL := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", tt.totalsTable, strings.Join(cols, ", "),
		strings.TrimSuffix(strings.Repeat("?, ", len(cols)), ", "))
	updateSQL := fmt.Sprintf("UPDATE %s SET %s WHERE %s", tt.totalsTable, strings.Join(sets, ", "), where)

	selStmt := newTotalsStmt(ctx, conn, selectSQL, len(deltas))
	delStmt := newTotalsStmt(ctx, conn, deleteSQL, len(deltas))
	insStmt := newTotalsStmt(ctx, conn, insertSQL, len(deltas))
	updStmt := newTotalsStmt(ctx, conn, updateSQL, len(deltas))
	defer selStmt.close()
	defer delStmt.close()
	defer insStmt.close()
	defer updStmt.close()

	for _, d := range deltas {
		keyArgs := make([]any, 0, len(tt.dimCols)+1)
		for i, v := range d.Dims {
			dv, err := toDBValue(tt.dimKinds[i], v)
			if err != nil {
				return fmt.Errorf("sqlite: totals %s.%s: %w", tt.totalsTable, tt.dimCols[i], err)
			}
			keyArgs = append(keyArgs, dv)
		}
		keyArgs = append(keyArgs, d.Month)

		raw := make([]any, len(tt.resCols)+1)
		ptrs := make([]any, len(raw))
		for i := range raw {
			ptrs[i] = &raw[i]
		}
		current := make([]decimal.Decimal, len(tt.resCols))
		var curCount int64
		found := false
		err := selStmt.queryRow(ctx, keyArgs...).Scan(ptrs...)
		switch {
		case err == nil:
			found = true
			curCount, _ = raw[len(tt.resCols)].(int64)
			for i := range tt.resCols {
				// NULL — nol (2026-12-19): registrga resurs KEYIN qo'shilgan bo'lsa, migratsiya jamlanma
				// jadvaliga ustunni NULL bilan qo'shadi (mavjud qatorlarda qiymat yo'q — eski harakatlarda bu
				// resurs bo'lmagan). Avval shu yerda xato qaytib, eski kalit va oyga yozish ham, eski hujjatni
				// bekor qilish ham to'xtardi. Buxgalteriya jamlanmasi bilan bir xil qoida (parseStoredDecimal).
				dd, perr := parseStoredDecimal(tt.totalsTable, raw[i])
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
			// Harakat soni 0 ga tushdi: qator o'chiriladi (kalit "yo'q" bo'ladi).
			if _, err := delStmt.exec(ctx, keyArgs...); err != nil {
				return translateError(err)
			}
			continue
		}
		vals := make([]any, 0, len(cols))
		for i, r := range tt.spec.Resources {
			nv, err := totalsValue(r, current[i].Add(d.Res[i]))
			if err != nil {
				return fmt.Errorf("sqlite: totals %s.%s: %w", tt.totalsTable, tt.resCols[i], err)
			}
			vals = append(vals, nv)
		}
		vals = append(vals, newCount)
		if found {
			_, err = updStmt.exec(ctx, append(vals, keyArgs...)...)
		} else {
			_, err = insStmt.exec(ctx, append(keyArgs, vals...)...)
		}
		if err != nil {
			return translateError(err)
		}
	}
	return nil
}

// totalsValue - jamlanma ustuniga yoziladigan qiymat. Butun sonli jami int64'ga sig'masa - xato (tranzaksiya bekor
// böladi): IntPart uni jim boşqa songa aylantirardi, harakatlar böyiça hisob esa töliş xatosini beradi.
func totalsValue(r storage.TotalsResource, v decimal.Decimal) (any, error) {
	if r.Decimal {
		return v.StringFixed(r.Scale), nil
	}
	if !v.BigInt().IsInt64() {
		return nil, &storage.ValueError{Msg: errTextOverflow}
	}
	return v.IntPart(), nil
}

func isNoRows(err error) bool { return errors.Is(err, sql.ErrNoRows) }

// applyRecords — yozilgan (sign=+1) yoki o'chiriladigan (sign=−1) qatorlar
// uchun jamlanmani yangilaydi.
func (tt *sqlTotals) applyRecords(ctx context.Context, conn execQuerier, recs []storage.Record, sign int) error {
	deltas, err := storage.MovementDeltas(tt.spec, recs, sign)
	if err != nil {
		return err
	}
	return tt.apply(ctx, conn, deltas)
}

// movementRecords — register jadvalidan (shart bo'yicha) qatorlarni jamlanma
// hisobi uchun o'qiydi: o'lchovlar, period, movement_kind, resurslar.
func (e *Engine) movementRecords(ctx context.Context, conn execQuerier, tt *sqlTotals, clause string, args []any) ([]storage.Record, error) {
	cols := append(append(append([]string{}, tt.dimCols...), colPeriod, colMovementKind), tt.resCols...)
	q := fmt.Sprintf("SELECT %s FROM %s", strings.Join(cols, ", "), tt.table)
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
		for i, n := range tt.spec.Dimensions {
			v, err := fromDBValue(tt.dimKinds[i], raw[i])
			if err != nil {
				return nil, err
			}
			f[n] = v
		}
		p, err := fromDBValue(column{kind: kindTimestamp}, raw[len(tt.dimCols)])
		if err != nil {
			return nil, err
		}
		f["period"] = p
		k, _ := fromDBValue(column{kind: kindText}, raw[len(tt.dimCols)+1])
		f[colMovementKind] = k
		for i, r := range tt.spec.Resources {
			v := raw[len(tt.dimCols)+2+i]
			if b, ok := v.([]byte); ok {
				v = string(b)
			}
			f[r.Name] = v
		}
		out = append(out, storage.Record{Fields: f})
	}
	return out, translateError(rows.Err())
}

// deleteWithTotals — jamlanmali registrda DeleteWhere: o'chiriladigan qatorlar
// avval o'qiladi, manfiy delta qo'llanadi, keyin qatorlar o'chiriladi.
func (e *Engine) deleteWithTotals(ctx context.Context, conn execQuerier, tt *sqlTotals, table string, where []storage.Condition) (int64, error) {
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
	recs, err := e.movementRecords(ctx, conn, tt, clause, args)
	if err != nil {
		return 0, err
	}
	if err := tt.applyRecords(ctx, conn, recs, -1); err != nil {
		return 0, err
	}
	return e.deleteWhere(ctx, conn, table, where)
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

// SyncTotals — jamlanma bo'sh, lekin harakatlar bor bo'lsa (masalan totals keyin
// yoqilgan) yoki eskirgan deb belgilangan bölsa (totals_stale.go) — qayta qurish. DDL'dan keyin chaqiriladi.
func (e *Engine) SyncTotals(ctx context.Context) error {
	conf := e.cfg()
	if len(conf.totals)+len(conf.ledgerTotals)+len(conf.totalsOff) == 0 {
		return nil
	}
	stale, err := e.staleTotals(ctx)
	if err != nil {
		return err
	}
	if err := e.clearDisabledTotals(ctx); err != nil {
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

// RebuildTotals — registr jamlanmasini harakatlardan noldan qayta quradi.
func (e *Engine) RebuildTotals(ctx context.Context, register string) error {
	tt := e.cfg().totals[RegisterTable(register)]
	if tt == nil {
		return fmt.Errorf("sqlite: RebuildTotals: %q registrida totals yoqilmagan", register)
	}
	return e.rebuildTotals(ctx, tt)
}

func (e *Engine) rebuildTotals(ctx context.Context, tt *sqlTotals) error {
	tx, err := e.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	st := tx.(*sqliteTx)
	if err := e.refillTotals(ctx, st.tx, tt); err != nil {
		return err
	}
	if err := e.clearStale(ctx, st.tx, tt.totalsTable); err != nil {
		return err
	}
	return tt.state.Commit(func() error { return tx.Commit(ctx) })
}

// refillTotals - jamlanma jadvalini harakatlardan qaytadan töldiradi.
func (e *Engine) refillTotals(ctx context.Context, conn execQuerier, tt *sqlTotals) error {
	if _, err := conn.ExecContext(ctx, "DELETE FROM "+tt.totalsTable); err != nil {
		return translateError(err)
	}
	recs, err := e.movementRecords(ctx, conn, tt, "", nil)
	if err != nil {
		return err
	}
	return tt.applyRecords(ctx, conn, recs, +1)
}

// CheckTotals — barcha jamlanmali registrlar uchun jamlanma harakatlar
// yig'indisiga mosligini tekshiradi (oflayn, to'liq skan).
func (e *Engine) CheckTotals(ctx context.Context) ([]storage.TotalsMismatch, error) {
	out, err := e.checkLedgerTotals(ctx)
	if err != nil {
		return nil, err
	}
	conf := e.cfg()
	for _, name := range sortedKeys2(conf.totals) {
		tt := conf.totals[name]
		recs, err := e.movementRecords(ctx, e.db, tt, "", nil)
		if err != nil {
			return nil, err
		}
		deltas, err := storage.MovementDeltas(tt.spec, recs, +1)
		if err != nil {
			return nil, err
		}
		type entry struct {
			dims  map[string]any
			month string
			res   map[string]decimal.Decimal
			count int64
		}
		key := func(dims []any, month string) string {
			var b strings.Builder
			for _, v := range dims {
				fmt.Fprintf(&b, "%v\x00", v)
			}
			return b.String() + month
		}
		expected := map[string]entry{}
		for _, d := range deltas {
			m := map[string]decimal.Decimal{}
			dm := map[string]any{}
			for i, r := range tt.spec.Resources {
				m[r.Name] = d.Res[i]
			}
			for i, n := range tt.spec.Dimensions {
				dm[n] = d.Dims[i]
			}
			expected[key(d.Dims, d.Month)] = entry{dims: dm, month: d.Month, res: m, count: d.Count}
		}

		// Jamlanma jadvali.
		cols := append(append(append([]string{}, tt.dimCols...), totalsMonthCol), tt.resCols...)
		cols = append(cols, storage.TotalsCountCol)
		rows, err := e.db.QueryContext(ctx, fmt.Sprintf("SELECT %s FROM %s", strings.Join(cols, ", "), tt.totalsTable))
		if err != nil {
			return nil, translateError(err)
		}
		actual := map[string]entry{}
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
			dims := make([]any, len(tt.dimCols))
			dm := map[string]any{}
			for i, n := range tt.spec.Dimensions {
				v, ferr := fromDBValue(tt.dimKinds[i], raw[i])
				if ferr != nil {
					rows.Close()
					return nil, ferr
				}
				dims[i], dm[n] = v, v
			}
			month := fmt.Sprintf("%v", raw[len(tt.dimCols)])
			if b, ok := raw[len(tt.dimCols)].([]byte); ok {
				month = string(b)
			}
			m := map[string]decimal.Decimal{}
			for i, r := range tt.spec.Resources {
				v := raw[len(tt.dimCols)+1+i]
				if b, ok := v.([]byte); ok {
					v = string(b)
				}
				var d decimal.Decimal
				switch x := v.(type) {
				case string:
					d, err = decimal.NewFromString(x)
					if err != nil {
						rows.Close()
						return nil, err
					}
				case int64:
					d = decimal.NewFromInt(x)
				}
				m[r.Name] = d
			}
			cn, _ := raw[len(raw)-1].(int64)
			actual[key(dims, month)] = entry{dims: dm, month: month, res: m, count: cn}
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
			ex, hasEx := expected[k]
			ac, hasAc := actual[k]
			same := ex.count == ac.count
			for _, r := range tt.spec.Resources {
				if !ex.res[r.Name].Equal(ac.res[r.Name]) { // yo'q qator = 0 (Decimal nol qiymat)
					same = false
				}
			}
			if same {
				continue
			}
			base := ex
			if !hasEx {
				base = ac
			}
			mm := storage.TotalsMismatch{Register: tt.spec.Register, Dims: base.dims, Month: base.month}
			toStr := func(m map[string]decimal.Decimal, has bool) map[string]string {
				if !has {
					return nil
				}
				o := map[string]string{}
				for _, r := range tt.spec.Resources {
					o[r.Name] = storage.FormatTotalsValue(r, m[r.Name])
				}
				return o
			}
			mm.Expected, mm.Actual = toStr(ex.res, hasEx), toStr(ac.res, hasAc)
			mm.ExpectedCount, mm.ActualCount = ex.count, ac.count
			out = append(out, mm)
		}
	}
	return out, nil
}

// totalsForList — postgres tengdoshi bilan bir xil qoida (sabab va o'lchov natijalari
// uchun qarang storage/postgres/totals.go): AsOf + Limit holatida sahifa harakatlardan
// oqimli hisoblanadi, jamlanmadan emas.
func totalsForList(tt *sqlTotals, asOf *time.Time, limit int) *sqlTotals {
	if asOf != nil && limit > 0 {
		return nil
	}
	return tt
}
