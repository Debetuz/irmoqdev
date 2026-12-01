package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/sqlgen"
)

// RunQuery — so'rov tili rejasini PostgreSQL'da bajaradi (storage.Engine.RunQuery). SQL sqlgen'dan (pgDialect), qiymatlar bind
// parametrlari, tranzaksiya READ ONLY (yozuvchi operatsiya bo'lishi jismonan mumkin emas).
func (e *Engine) RunQuery(ctx context.Context, plan *storage.PlanQuery, args map[string]any, opts storage.QueryOptions) (*storage.QueryResult, error) {
	vals, err := sqlgen.BindArgs(plan.Params, args)
	if err != nil {
		return nil, err
	}
	q, err := sqlgen.Generate(plan, pgDialect{e}, vals)
	if err != nil {
		return nil, err
	}
	bind := make([]any, 0, len(q.Used)+len(q.Extra))
	for _, i := range q.Used {
		bind = append(bind, vals[i])
	}
	vals = append(bind, q.Extra...)
	max := opts.MaxRows
	if max <= 0 {
		max = storage.DefaultMaxQueryRows
	}

	tx, err := e.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, translateError(err)
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(ctx, q.SQL, vals...)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()

	res := &storage.QueryResult{Columns: plan.Columns}
	for rows.Next() {
		if len(res.Rows) >= max {
			return nil, storage.ErrResultTooLarge
		}
		raw := make([]any, len(plan.Columns))
		ptrs := make([]any, len(raw))
		for i := range raw {
			ptrs[i] = &raw[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, translateError(err)
		}
		row := make([]any, len(raw))
		for i, c := range plan.Columns {
			v, err := sqlgen.Decode(c.Type, raw[i])
			if err != nil {
				return nil, fmt.Errorf("postgres: %q ustuni: %w", c.Name, err)
			}
			row[i] = v
		}
		res.Rows = append(res.Rows, row)
	}
	if err := rows.Err(); err != nil {
		return nil, translateError(err)
	}
	return res, nil
}

// pgDialect — sqlgen.Dialect (PostgreSQL). Decimal — NUMERIC (aniq); satr tartibi COLLATE "C" (binar — SQLite bilan bir xil);
// NULL tartibi aniq (ASC — avval, DESC — oxirida); vaqt bo'laklari UTC bo'yicha.
type pgDialect struct{ e *Engine } // e — jamlanma sozlamasi uchun (nil bo'lishi mumkin: jamlanma ishlatilmaydi)

func (pgDialect) Table(t *storage.PlanTable) (string, error) {
	switch t.Kind {
	case "catalog":
		return CatalogTable(t.Name), nil
	case "document":
		return DocumentTable(t.Name), nil
	case "document_section":
		return DocumentSectionTable(t.Name, t.Section), nil
	case "register":
		return RegisterTable(t.Name), nil
	case "info_register":
		return InfoRegisterTable(t.Name), nil
	case "ledger":
		return LedgerTable(t.Name), nil
	case "chart":
		return ChartTable(t.Name), nil
	}
	return "", fmt.Errorf("postgres: noma'lum jadval turi %q", t.Kind)
}

func pgType(t storage.ColType) string {
	switch t.Kind {
	case storage.ValString:
		return "text"
	case storage.ValInt:
		return "bigint"
	case storage.ValDecimal:
		return "numeric"
	case storage.ValBool:
		return "boolean"
	case storage.ValTimestamp:
		return "timestamptz"
	case storage.ValUUID:
		return "uuid"
	}
	return ""
}

func (pgDialect) Param(i int, t storage.ColType) string {
	if c := pgType(t); c != "" {
		return fmt.Sprintf("$%d::%s", i+1, c)
	}
	return fmt.Sprintf("$%d", i+1)
}

func (pgDialect) Bool(v bool) string {
	if v {
		return "TRUE"
	}
	return "FALSE"
}

func (pgDialect) Literal(text string, t storage.ColType) string {
	if t.Kind == storage.ValString {
		return sqlgen.QuoteString(text)
	}
	return text // int va decimal literal — NUMERIC (PostgreSQL'da aniq)
}

func (pgDialect) Compare(op string, l, r sqlgen.Operand) string {
	if l.T.Kind == storage.ValString && op != "=" && op != "<>" {
		return "(" + l.SQL + ` COLLATE "C" ` + op + " " + r.SQL + ")"
	}
	return "(" + l.SQL + " " + op + " " + r.SQL + ")"
}

func (pgDialect) Arith(op string, l, r sqlgen.Operand, res storage.ColType) (string, error) {
	if op == "/" {
		return fmt.Sprintf("ROUND((%s)::numeric / (%s)::numeric, %d)", l.SQL, r.SQL, res.Scale), nil
	}
	return "(" + l.SQL + " " + op + " " + r.SQL + ")", nil
}

func (pgDialect) Neg(x sqlgen.Operand, res storage.ColType) string { return "(-" + x.SQL + ")" }

func (pgDialect) Concat(l, r sqlgen.Operand) string { return "(" + l.SQL + " || " + r.SQL + ")" }

func (pgDialect) Agg(name string, distinct bool, arg *sqlgen.Operand, res storage.ColType) (string, error) {
	if arg == nil {
		return "COUNT(*)", nil
	}
	d := ""
	if distinct {
		d = "DISTINCT "
	}
	switch name {
	case "COUNT":
		return "COUNT(" + d + arg.SQL + ")", nil
	case "SUM":
		if res.Kind == storage.ValInt {
			return "SUM(" + d + arg.SQL + ")::bigint", nil // PostgreSQL SUM(bigint) -> numeric; sig'masa xato beradi
		}
		return "SUM(" + d + arg.SQL + ")", nil
	case "AVG":
		return fmt.Sprintf("ROUND(AVG(%s%s), %d)", d, arg.SQL, res.Scale), nil
	case "MIN", "MAX":
		if res.Kind == storage.ValString {
			return name + "(" + arg.SQL + ` COLLATE "C")`, nil
		}
		return name + "(" + arg.SQL + ")", nil
	}
	return "", fmt.Errorf("postgres: noma'lum agregat %s", name)
}

func (pgDialect) Func(name string, a []sqlgen.Operand, res storage.ColType) (string, error) {
	switch name {
	case "COALESCE":
		parts := make([]string, len(a))
		for i, x := range a {
			parts[i] = x.SQL
		}
		return "COALESCE(" + strings.Join(parts, ", ") + ")", nil
	case "ROUND":
		if res.Kind == storage.ValInt {
			return a[0].SQL, nil
		}
		return fmt.Sprintf("ROUND(%s, %d)", a[0].SQL, res.Scale), nil
	case "ABS":
		return "ABS(" + a[0].SQL + ")", nil
	case "LOWER", "UPPER":
		return name + "(" + a[0].SQL + ")", nil
	case "TRIM":
		return "BTRIM(" + a[0].SQL + ")", nil
	case "LENGTH":
		return "LENGTH(" + a[0].SQL + ")::bigint", nil
	case "SUBSTRING":
		s := "SUBSTR(" + a[0].SQL + ", (" + a[1].SQL + ")::int"
		if len(a) == 3 {
			s += ", (" + a[2].SQL + ")::int"
		}
		return s + ")", nil
	case "YEAR", "MONTH", "DAY":
		return "EXTRACT(" + name + " FROM (" + a[0].SQL + " AT TIME ZONE 'UTC'))::bigint", nil
	}
	return "", fmt.Errorf("postgres: noma'lum funksiya %s", name)
}

func (pgDialect) Cast(x sqlgen.Operand, to storage.ColType) string {
	return fmt.Sprintf("(%s)::numeric(%d,%d)", x.SQL, to.Precision, to.Scale)
}

func (pgDialect) Like(x, p sqlgen.Operand, not bool) string {
	if not {
		return "(" + x.SQL + " NOT LIKE " + p.SQL + ")"
	}
	return "(" + x.SQL + " LIKE " + p.SQL + ")"
}

func (pgDialect) In(x sqlgen.Operand, list []sqlgen.Operand, not bool) string {
	parts := make([]string, len(list))
	for i, e := range list {
		parts[i] = e.SQL
	}
	n := ""
	if not {
		n = "NOT "
	}
	return "(" + x.SQL + " " + n + "IN (" + strings.Join(parts, ", ") + "))"
}

func (pgDialect) InSub(x sqlgen.Operand, sub string, not bool) string {
	n := ""
	if not {
		n = "NOT "
	}
	return "(" + x.SQL + " " + n + "IN (" + sub + "))"
}

// Item — satr ustunlari COLLATE "C" bilan (binar tartib, SQLite bilan bir xil): natija ustuni shu tartibni ORDER BY'ga olib boradi.
func (pgDialect) Item(x sqlgen.Operand) string {
	if x.T.Kind == storage.ValString {
		return x.SQL + ` COLLATE "C"`
	}
	return x.SQL
}

func (pgDialect) Order(x sqlgen.Operand, desc bool) string {
	s := x.SQL
	if x.T.Kind == storage.ValString && !x.Alias {
		s += ` COLLATE "C"`
	}
	if desc {
		return s + " DESC NULLS LAST"
	}
	return s + " ASC NULLS FIRST"
}

func (pgDialect) Limit(limit, offset *int64) string {
	s := ""
	if limit != nil {
		s += fmt.Sprintf(" LIMIT %d", *limit)
	}
	if offset != nil {
		s += fmt.Sprintf(" OFFSET %d", *offset)
	}
	return s
}

// Totals — jamlanma FAQAT shu Engine'da yoqilgan bo'lsa ishlatiladi (ConfigureTotals): yoqilmagan Engine jamlanmani yangilamaydi,
// jadval eskirgan bo'lishi mumkin.
func (d pgDialect) Totals(register string) (string, bool) {
	if d.e == nil {
		return "", false
	}
	if tt := d.e.totals[RegisterTable(register)]; tt != nil {
		return tt.totalsTable, true
	}
	return "", false
}

// Precision — timestamptz mikrosekund aniqligida saqlanadi (oy kaliti shu aniqlikdagi qiymatdan).
func (pgDialect) Precision() time.Duration { return time.Microsecond }

func (pgDialect) PeriodKey(level string) (string, error) { return periodKeySQL(level) }

// LedgerTotals — buxgalteriya jamlanmasi FAQAT shu Engine'da yoqilgan bo'lsa.
func (d pgDialect) LedgerTotals(ledger string) (string, bool) {
	if d.e == nil {
		return "", false
	}
	if lt := d.e.ledgerTotals[LedgerTable(ledger)]; lt != nil {
		return lt.totalsTable, true
	}
	return "", false
}

// SubcontoUUID — JSONB subconto'dan tur qiymati (UUID).
func (pgDialect) SubcontoUUID(col, key string) string {
	return "(" + col + " ->> " + sqlgen.QuoteString(key) + ")::uuid"
}

// ToExact/FromExact — PostgreSQL'da decimal ALLAQACHON aniq (numeric): hech narsa
// o'zgartirilmaydi, faqat yakunda kerakli shkalaga keltiriladi.
func (pgDialect) ToExact(sql string, t storage.ColType) string { return sql }

func (d pgDialect) FromExact(sql string, t storage.ColType) string {
	if t.Kind != storage.ValDecimal {
		return sql
	}
	return d.Cast(sqlgen.Operand{SQL: sql, T: t}, t)
}
