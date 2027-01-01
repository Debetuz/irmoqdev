package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/lib/pq"

	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/sqlgen"
)

// RunQuery — so'rov tili rejasini PostgreSQL'da bajaradi (storage.Engine.RunQuery). SQL sqlgen'dan (pgDialect), qiymatlar bind
// parametrlari, tranzaksiya READ ONLY (yozuvchi operatsiya bo'lishi jismonan mumkin emas).
func (e *Engine) RunQuery(ctx context.Context, plan *storage.PlanQuery, args map[string]any, opts storage.QueryOptions) (*storage.QueryResult, error) {
	tx, err := e.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, translateError(err)
	}
	defer func() { _ = tx.Rollback() }()
	return e.runQueryOn(ctx, tx, plan, args, opts)
}

func (e *Engine) runQueryOn(ctx context.Context, conn execQuerier, plan *storage.PlanQuery, args map[string]any, opts storage.QueryOptions) (*storage.QueryResult, error) {
	return steady(e, func(c *totalsConfig) (*storage.QueryResult, error) { return runQuery(ctx, conn, c, plan, args, opts) })
}

func runQuery(ctx context.Context, conn execQuerier, conf *totalsConfig, plan *storage.PlanQuery, args map[string]any, opts storage.QueryOptions) (*storage.QueryResult, error) {
	vals, err := sqlgen.BindArgs(plan.Params, args)
	if err != nil {
		return nil, err
	}
	q, err := sqlgen.Generate(plan, pgDialect{conf}, vals)
	if err != nil {
		return nil, err
	}
	bind := make([]any, 0, len(q.Used)+len(q.Extra))
	for _, i := range q.Used {
		v := vals[i]
		switch x := v.(type) {
		case sqlgen.List:
			v = pgList(x)
		case sqlgen.Rows:
			if v, err = x.JSON(true, func(c any) any { return c }); err != nil {
				return nil, err
			}
		}
		bind = append(bind, v)
	}
	vals = append(bind, q.Extra...)
	max := opts.MaxRows
	if max <= 0 {
		max = storage.DefaultMaxQueryRows
	}

	rows, err := conn.QueryContext(ctx, q.SQL, vals...)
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
type pgDialect struct{ conf *totalsConfig } // jamlanma sozlamasi (nil bo'lishi mumkin: jamlanma ishlatilmaydi)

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
	case "dataset": // 0.30 BI-1: nusxa jadvali
		return DatasetTable(t.Name), nil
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
		// SUBSTR int4 oladi: kattasi 10^9 ga qisqaradi (matn 1 GB dan uzun bölmaydi, ikkalasining yiğindisi ham int4'ga siğadi).
		int4 := func(x string) string {
			return "(CASE WHEN " + x + " > 1000000000 THEN 1000000000 ELSE " + x + " END)::int"
		}
		s := "SUBSTR(" + a[0].SQL + ", " + int4(a[1].SQL)
		if len(a) == 3 {
			s += ", " + int4(a[2].SQL)
		}
		return s + ")", nil
	case "YEAR", "MONTH", "DAY":
		return "EXTRACT(" + name + " FROM (" + a[0].SQL + " AT TIME ZONE 'UTC'))::bigint", nil
	case "BEGINOFPERIOD", "ENDOFPERIOD", "DATEADD", "DATEDIFF":
		return pgDateFunc(name, a)
	case "REPLACE":
		return "REPLACE(" + a[0].SQL + ", " + a[1].SQL + ", " + a[2].SQL + ")", nil
	case "STRPOS":
		return "STRPOS(" + a[0].SQL + ", " + a[1].SQL + ")::bigint", nil
	}
	return "", fmt.Errorf("postgres: noma'lum funksiya %s", name)
}

// pgDateFunc — sana arifmetikasi (2026-12-07): storage/datefn.go bilan aynan bir xil natija, UTC "devor soati"da.
func pgDateFunc(name string, a []sqlgen.Operand) (string, error) {
	unitOf := func(o sqlgen.Operand) string { return strings.Trim(o.SQL, "'") }
	utc := func(o sqlgen.Operand) string { return "(" + o.SQL + " AT TIME ZONE 'UTC')" }
	back := func(s string) string { return "((" + s + ") AT TIME ZONE 'UTC')" }
	span := map[string]string{"minute": "1 minute", "hour": "1 hour", "day": "1 day", "week": "7 days",
		"month": "1 month", "quarter": "3 months", "halfyear": "6 months", "year": "1 year"}
	begin := func(o sqlgen.Operand, u string) (string, error) {
		switch u {
		case "minute", "hour", "day", "week", "month", "quarter", "year":
			return "date_trunc('" + u + "', " + utc(o) + ")", nil
		case "halfyear":
			return "(date_trunc('year', " + utc(o) + ") + CASE WHEN EXTRACT(MONTH FROM " + utc(o) + ") > 6 THEN interval '6 months' ELSE interval '0' END)", nil
		}
		return "", fmt.Errorf("postgres: %s birligi %q", name, u)
	}
	switch name {
	case "BEGINOFPERIOD":
		b, err := begin(a[0], unitOf(a[1]))
		if err != nil {
			return "", err
		}
		return back(b), nil
	case "ENDOFPERIOD":
		u := unitOf(a[1])
		b, err := begin(a[0], u)
		if err != nil {
			return "", err
		}
		return back(b + " + interval '" + span[u] + "' - interval '1 second'"), nil
	case "DATEADD":
		n := "(" + a[2].SQL + ")::int"
		var iv string
		switch unitOf(a[1]) {
		case "second":
			iv = "make_interval(secs => " + n + ")"
		case "minute":
			iv = "make_interval(mins => " + n + ")"
		case "hour":
			iv = "make_interval(hours => " + n + ")"
		case "day":
			iv = "make_interval(days => " + n + ")"
		case "week":
			iv = "make_interval(days => 7 * " + n + ")"
		case "month":
			iv = "make_interval(months => " + n + ")"
		case "quarter":
			iv = "make_interval(months => 3 * " + n + ")"
		case "year":
			iv = "make_interval(months => 12 * " + n + ")"
		default:
			return "", fmt.Errorf("postgres: DATEADD birligi %q", unitOf(a[1]))
		}
		return back(utc(a[0]) + " + " + iv), nil
	case "DATEDIFF":
		ua, ub := utc(a[0]), utc(a[1])
		ym := func(u string) string {
			return "(EXTRACT(YEAR FROM " + u + ")::bigint * 12 + EXTRACT(MONTH FROM " + u + ")::bigint)"
		}
		yq := func(u string) string {
			return "(EXTRACT(YEAR FROM " + u + ")::bigint * 4 + (EXTRACT(MONTH FROM " + u + ")::bigint - 1) / 3)"
		}
		switch unitOf(a[2]) {
		case "second":
			return "TRUNC(EXTRACT(EPOCH FROM (" + a[1].SQL + " - " + a[0].SQL + ")))::bigint", nil
		case "minute":
			return "TRUNC(EXTRACT(EPOCH FROM (" + a[1].SQL + " - " + a[0].SQL + ")) / 60)::bigint", nil
		case "hour":
			return "TRUNC(EXTRACT(EPOCH FROM (" + a[1].SQL + " - " + a[0].SQL + ")) / 3600)::bigint", nil
		case "day":
			return "((" + ub + ")::date - (" + ua + ")::date)::bigint", nil
		case "week":
			return "(((" + ub + ")::date - (" + ua + ")::date) / 7)::bigint", nil
		case "month":
			return "(" + ym(ub) + " - " + ym(ua) + ")", nil
		case "quarter":
			return "(" + yq(ub) + " - " + yq(ua) + ")", nil
		case "year":
			return "(EXTRACT(YEAR FROM " + ub + ")::bigint - EXTRACT(YEAR FROM " + ua + ")::bigint)", nil
		}
		return "", fmt.Errorf("postgres: DATEDIFF birligi %q", unitOf(a[2]))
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

func (pgDialect) Scalar(sub, _ string, _ bool) string { return "(" + sub + ")" } // ortiqça qatorni bazaning özi rad etadi

func (pgDialect) InSub(x sqlgen.Operand, sub, _ string, _ storage.ColType, not bool) string {
	n := ""
	if not {
		n = "NOT "
	}
	return "(" + x.SQL + " " + n + "IN (" + sub + "))"
}

// InParam - bitta text[] bind; içkarida element turiga keltiriladi: reja tuzilayotganda konstanta, şuning uçun ustun indeksi işlayveradi.
func (pgDialect) InParam(x sqlgen.Operand, i int, t storage.ColType, not bool) string {
	arr := fmt.Sprintf("($%d::text[])::%s[]", i+1, pgType(t))
	if not {
		return "(" + x.SQL + " <> ALL(" + arr + "))"
	}
	return "(" + x.SQL + " = ANY(" + arr + "))"
}

// Rows - bitta bind: JSON obyektlar (kaliti - ustunning örni: PostgreSQL 63 baytdan uzun nomni qisqartiradi va kalitga mos kelmay
// qolardi). Qiymatlar Go'da tekşirilgan, numeric aniqligi yozilmaydi - baza heç narsani yaxlitlamaydi.
func (pgDialect) Rows(i int, cols []storage.PlanColumn) (string, bool) {
	sel, def := make([]string, len(cols)), make([]string, len(cols))
	for k, c := range cols {
		def[k] = fmt.Sprintf("c%d %s", k, pgType(c.Type))
		sel[k] = fmt.Sprintf("c%d AS %s", k, sqlgen.Ident(c.Name))
	}
	return fmt.Sprintf("SELECT %s FROM json_to_recordset($%d::json) AS p(%s)", strings.Join(sel, ", "), i+1, strings.Join(def, ", ")), false
}

// pgList - röyxat parametri text[] sifatida (InParam bilan juft).
func pgList(l sqlgen.List) any {
	out := make([]string, len(l.Items))
	for i, v := range l.Items {
		if t, ok := v.(time.Time); ok {
			out[i] = t.Format(time.RFC3339Nano)
		} else {
			out[i] = fmt.Sprint(v) // matn (uuid, decimal, satr), int64 yoki bool
		}
	}
	return pq.Array(out)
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
	if d.conf == nil {
		return "", false
	}
	if tt := d.conf.readTotals(RegisterTable(register)); tt != nil {
		return tt.totalsTable, true
	}
	return "", false
}

// Precision — timestamptz mikrosekund aniqligida saqlanadi (oy kaliti shu aniqlikdagi qiymatdan).
func (pgDialect) Precision() time.Duration { return time.Microsecond }

func (pgDialect) PeriodKey(level string) (string, error) { return periodKeySQL(level) }

// LedgerTotals — buxgalteriya jamlanmasi FAQAT shu Engine'da yoqilgan bo'lsa.
func (d pgDialect) LedgerTotals(ledger string) (string, bool) {
	if d.conf == nil {
		return "", false
	}
	if lt := d.conf.readLedger(LedgerTable(ledger)); lt != nil {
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
