package sqlite

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/sqlgen"
)

// RunQuery — so'rov tili rejasini SQLite'da bajaradi (storage.Engine.RunQuery). SQL sqlgen'dan (sqliteDialect: decimal — irm_dec_*
// funksiyalari va IRM_DEC kollatsiyasi, decfuncs.go), qiymatlar bind parametrlari; ulanish `query_only` rejimida (yozish taqiqlangan).
func (e *Engine) RunQuery(ctx context.Context, plan *storage.PlanQuery, args map[string]any, opts storage.QueryOptions) (*storage.QueryResult, error) {
	conn, err := e.db.Conn(ctx)
	if err != nil {
		return nil, translateError(err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "PRAGMA query_only = ON"); err != nil {
		return nil, translateError(err)
	}
	defer func() { _, _ = conn.ExecContext(context.Background(), "PRAGMA query_only = OFF") }()
	return e.runQueryOn(ctx, conn, plan, args, opts)
}

func (e *Engine) runQueryOn(ctx context.Context, conn execQuerier, plan *storage.PlanQuery, args map[string]any, opts storage.QueryOptions) (*storage.QueryResult, error) {
	return steady(e, func(c *totalsConfig) (*storage.QueryResult, error) { return runQuery(ctx, conn, c, plan, args, opts) })
}

func runQuery(ctx context.Context, conn execQuerier, conf *totalsConfig, plan *storage.PlanQuery, args map[string]any, opts storage.QueryOptions) (*storage.QueryResult, error) {
	vals, err := sqlgen.BindArgs(plan.Params, args)
	if err != nil {
		return nil, err
	}
	q, err := sqlgen.Generate(plan, sqliteDialect{conf}, vals)
	if err != nil {
		return nil, err
	}
	bind := make([]any, 0, len(q.Used)+len(q.Extra))
	for _, i := range q.Used {
		bind = append(bind, vals[i])
	}
	vals = append(bind, q.Extra...)
	for i, v := range vals {
		switch x := v.(type) {
		case time.Time:
			vals[i] = sqlgen.SQLiteTime(x)
		case bool:
			vals[i] = boolToInt(x)
		case sqlgen.List:
			if vals[i], err = jsonList(x); err != nil {
				return nil, err
			}
		case sqlgen.Rows:
			if vals[i], err = x.JSON(false, jsonCell); err != nil {
				return nil, err
			}
		}
	}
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
				return nil, fmt.Errorf("sqlite: %q ustuni: %w", c.Name, err)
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

// sqliteDialect — sqlgen.Dialect (SQLite).
type sqliteDialect struct{ conf *totalsConfig } // jamlanma sozlamasi (nil bo'lishi mumkin)

func (sqliteDialect) Table(t *storage.PlanTable) (string, error) {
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
	return "", fmt.Errorf("sqlite: noma'lum jadval turi %q", t.Kind)
}

func (sqliteDialect) Param(i int, t storage.ColType) string { return fmt.Sprintf("?%d", i+1) }

func (sqliteDialect) Bool(v bool) string {
	if v {
		return "1"
	}
	return "0"
}

// Literal — decimal literal MATN (SQLite'da 12.50 ochiq yozilsa REAL bo'lib qoladi!); int — butun son.
func (sqliteDialect) Literal(text string, t storage.ColType) string {
	if t.Kind == storage.ValString || t.Kind == storage.ValDecimal {
		return sqlgen.QuoteString(text)
	}
	return text
}

// decText — decimal solishtirishda butun son operandni matnga keltiradi (INTEGER va TEXT SQLite'da hech qachon teng bo'lmaydi).
func decText(x sqlgen.Operand) string {
	if x.T.Kind == storage.ValInt {
		return "CAST(" + x.SQL + " AS TEXT)"
	}
	return x.SQL
}

func (sqliteDialect) Compare(op string, l, r sqlgen.Operand) string {
	if l.T.Kind == storage.ValDecimal || r.T.Kind == storage.ValDecimal {
		return "(" + decText(l) + " COLLATE IRM_DEC " + op + " " + decText(r) + ")"
	}
	return "(" + l.SQL + " " + op + " " + r.SQL + ")"
}

func (sqliteDialect) Arith(op string, l, r sqlgen.Operand, res storage.ColType) (string, error) {
	if res.Kind == storage.ValDecimal {
		fn := map[string]string{"+": "irm_dec_add", "-": "irm_dec_sub", "*": "irm_dec_mul", "/": "irm_dec_div"}[op]
		if fn == "" {
			return "", fmt.Errorf("sqlite: decimal uchun %q amali yo'q", op)
		}
		return fmt.Sprintf("%s(%s, %s, %d)", fn, l.SQL, r.SQL, res.Scale), nil
	}
	fn := map[string]string{"+": "irm_int_add", "-": "irm_int_sub", "*": "irm_int_mul", "%": "irm_int_mod"}[op]
	if fn == "" {
		return "", fmt.Errorf("sqlite: butun son uchun %q amali yo'q", op)
	}
	return fmt.Sprintf("%s(%s, %s)", fn, l.SQL, r.SQL), nil
}

func (sqliteDialect) Neg(x sqlgen.Operand, res storage.ColType) string {
	return fmt.Sprintf("irm_dec_neg(%s, %d)", x.SQL, res.Scale)
}

func (sqliteDialect) Concat(l, r sqlgen.Operand) string { return "(" + l.SQL + " || " + r.SQL + ")" }

func (sqliteDialect) Agg(name string, distinct bool, arg *sqlgen.Operand, res storage.ColType) (string, error) {
	if arg == nil {
		return "COUNT(*)", nil
	}
	d := ""
	if distinct {
		d = "DISTINCT "
	}
	dec := arg.T.Kind == storage.ValDecimal
	switch name {
	case "COUNT":
		return "COUNT(" + d + arg.SQL + ")", nil
	case "SUM":
		if dec {
			return fmt.Sprintf("irm_dec_sum_s%d(%s%s)", res.Scale, d, arg.SQL), nil
		}
		return "SUM(" + d + arg.SQL + ")", nil // butun son: SQLite to'lib ketsa XATO beradi (jim float emas)
	case "AVG":
		return fmt.Sprintf("irm_dec_avg_s%d(%s%s)", res.Scale, d, arg.SQL), nil
	case "MIN", "MAX":
		if dec {
			return "irm_dec_" + strings.ToLower(name) + "(" + arg.SQL + ")", nil
		}
		return name + "(" + arg.SQL + ")", nil
	}
	return "", fmt.Errorf("sqlite: noma'lum agregat %s", name)
}

func (sqliteDialect) Func(name string, a []sqlgen.Operand, res storage.ColType) (string, error) {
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
		return fmt.Sprintf("irm_dec_round(%s, %d)", a[0].SQL, res.Scale), nil
	case "ABS":
		if res.Kind == storage.ValDecimal {
			return fmt.Sprintf("irm_dec_abs(%s, %d)", a[0].SQL, res.Scale), nil
		}
		return "ABS(" + a[0].SQL + ")", nil
	case "LOWER":
		return "irm_lower(" + a[0].SQL + ")", nil
	case "UPPER":
		return "irm_upper(" + a[0].SQL + ")", nil
	case "TRIM":
		return "TRIM(" + a[0].SQL + ")", nil
	case "LENGTH":
		return "LENGTH(" + a[0].SQL + ")", nil
	case "SUBSTRING":
		s := "SUBSTR(" + a[0].SQL + ", " + a[1].SQL
		if len(a) == 3 {
			s += ", " + a[2].SQL
		}
		return s + ")", nil
	case "YEAR":
		return "CAST(strftime('%Y', " + a[0].SQL + ") AS INTEGER)", nil
	case "MONTH":
		return "CAST(strftime('%m', " + a[0].SQL + ") AS INTEGER)", nil
	case "DAY":
		return "CAST(strftime('%d', " + a[0].SQL + ") AS INTEGER)", nil
	case "BEGINOFPERIOD":
		return "irm_ts_begin(" + a[0].SQL + ", " + a[1].SQL + ")", nil
	case "ENDOFPERIOD":
		return "irm_ts_end(" + a[0].SQL + ", " + a[1].SQL + ")", nil
	case "DATEADD":
		return "irm_ts_add(" + a[0].SQL + ", " + a[1].SQL + ", " + a[2].SQL + ")", nil
	case "DATEDIFF":
		return "irm_ts_diff(" + a[0].SQL + ", " + a[1].SQL + ", " + a[2].SQL + ")", nil
	case "REPLACE":
		return "REPLACE(" + a[0].SQL + ", " + a[1].SQL + ", " + a[2].SQL + ")", nil
	case "STRPOS":
		return "INSTR(" + a[0].SQL + ", " + a[1].SQL + ")", nil
	}
	return "", fmt.Errorf("sqlite: noma'lum funksiya %s", name)
}

func (sqliteDialect) Cast(x sqlgen.Operand, to storage.ColType) string {
	if x.SQL == "0" { // virtual jadvallarda har qatorda bor (sqlgen.zero): funksiya çaqirilmasin
		return sqlgen.QuoteString(decimal.Zero.StringFixed(int32(to.Scale)))
	}
	return fmt.Sprintf("irm_dec_cast(%s, %d, %d)", x.SQL, to.Precision, to.Scale)
}

func (sqliteDialect) Like(x, p sqlgen.Operand, not bool) string {
	if not {
		return "(NOT irm_like(" + p.SQL + ", " + x.SQL + "))"
	}
	return "irm_like(" + p.SQL + ", " + x.SQL + ")"
}

func (sqliteDialect) In(x sqlgen.Operand, list []sqlgen.Operand, not bool) string {
	n := ""
	if not {
		n = "NOT "
	}
	parts := make([]string, len(list))
	left := x.SQL
	if x.T.Kind == storage.ValDecimal || slices.ContainsFunc(list, func(e sqlgen.Operand) bool { return e.T.Kind == storage.ValDecimal }) {
		left = decText(x) + " COLLATE IRM_DEC"
		for i, e := range list {
			parts[i] = decText(e)
		}
	} else {
		for i, e := range list {
			parts[i] = e.SQL
		}
	}
	return "(" + left + " " + n + "IN (" + strings.Join(parts, ", ") + "))"
}

// Scalar - SQLite ortiqça qatorlarni jim taşlab, birinçisini olardi; irm_single ikkinçi qatorda xato beradi.
func (sqliteDialect) Scalar(sub, col string, one bool) string {
	if one {
		return "(" + sub + ")"
	}
	return "(SELECT irm_single(" + col + ") FROM (" + sub + "))"
}

func (sqliteDialect) InSub(x sqlgen.Operand, sub, col string, t storage.ColType, not bool) string {
	n := ""
	if not {
		n = "NOT "
	}
	left := x.SQL
	if x.T.Kind == storage.ValDecimal || t.Kind == storage.ValDecimal {
		left = decText(x) + " COLLATE IRM_DEC"
		if t.Kind == storage.ValInt { // INTEGER ustuni çap tomondagi matnni float'ga aylantirardi
			sub = "SELECT CAST(" + col + " AS TEXT) FROM (" + sub + ")"
		}
	}
	return "(" + left + " " + n + "IN (" + sub + "))"
}

// InParam - bitta bind: JSON massiv, json_each uni bir ustunli jadvalga aylantiradi. Decimal tomonda ikkala operand matn (decText).
func (sqliteDialect) InParam(x sqlgen.Operand, i int, t storage.ColType, not bool) string {
	n, left, val := "", x.SQL, "value"
	if not {
		n = "NOT "
	}
	if x.T.Kind == storage.ValDecimal || t.Kind == storage.ValDecimal {
		left, val = decText(x)+" COLLATE IRM_DEC", "CAST(value AS TEXT)"
	}
	return fmt.Sprintf("(%s %sIN (SELECT %s FROM json_each(?%d)))", left, n, val, i+1)
}

// jsonList - röyxat parametri JSON matn sifatida: elementlar skalyar bind bilan bir xil saqlaş şaklida (InParam bilan juft).
func jsonList(l sqlgen.List) (string, error) {
	out := make([]any, len(l.Items))
	for i, v := range l.Items {
		out[i] = jsonCell(v)
	}
	b, err := json.Marshal(out)
	return string(b), err
}

// jsonCell - JSON içidagi qiymat skalyar bind bilan bir xil saqlaş şaklida.
func jsonCell(v any) any {
	switch x := v.(type) {
	case time.Time:
		return sqlgen.SQLiteTime(x)
	case bool:
		return boolToInt(x)
	}
	return v
}

// Rows - bitta bind: JSON massivlar massivi, ustun - massivdagi örni. Umumiy (MATERIALIZED) jadval JSON'ni butun sörovda bir marta
// öqiydi, boğlangan içki sörovda ham; CAST esa ustunga tur beradi va unga avtomatik indeks quriladi. Ularsiz `items LEFT JOIN &Rows`
// da JSON har qator uçun qayta öqilardi (20000 x 1000 qator - 3 s dan köp, hozir 13 ms).
func (sqliteDialect) Rows(i int, cols []storage.PlanColumn) (string, bool) {
	sel := make([]string, len(cols))
	for k, c := range cols {
		t := "TEXT"
		if c.Type.Kind == storage.ValInt || c.Type.Kind == storage.ValBool {
			t = "INTEGER"
		}
		sel[k] = fmt.Sprintf("CAST(json_extract(value, '$[%d]') AS %s) AS %s", k, t, sqlgen.Ident(c.Name))
	}
	return fmt.Sprintf("SELECT %s FROM json_each(?%d)", strings.Join(sel, ", "), i+1), true
}

func (sqliteDialect) Item(x sqlgen.Operand) string { return x.SQL }

func (sqliteDialect) Order(x sqlgen.Operand, desc bool) string {
	s := x.SQL
	if x.T.Kind == storage.ValDecimal {
		s += " COLLATE IRM_DEC"
	}
	if desc {
		return s + " DESC NULLS LAST"
	}
	return s + " ASC NULLS FIRST"
}

func (sqliteDialect) Limit(limit, offset *int64) string {
	switch {
	case limit != nil && offset != nil:
		return fmt.Sprintf(" LIMIT %d OFFSET %d", *limit, *offset)
	case limit != nil:
		return fmt.Sprintf(" LIMIT %d", *limit)
	case offset != nil:
		return fmt.Sprintf(" LIMIT -1 OFFSET %d", *offset)
	}
	return ""
}

// Totals — jamlanma FAQAT shu Engine'da yoqilgan bo'lsa ishlatiladi (ConfigureTotals).
func (d sqliteDialect) Totals(register string) (string, bool) {
	if d.conf == nil {
		return "", false
	}
	if tt := d.conf.readTotals(RegisterTable(register)); tt != nil {
		return tt.totalsTable, true
	}
	return "", false
}

// Precision — SQLite vaqtni nanosekund aniqligida (qat'iy matn formati) saqlaydi.
func (sqliteDialect) Precision() time.Duration { return time.Nanosecond }

func (sqliteDialect) PeriodKey(level string) (string, error) { return periodKeySQL(level) }

// LedgerTotals — buxgalteriya jamlanmasi FAQAT shu Engine'da yoqilgan bo'lsa.
func (d sqliteDialect) LedgerTotals(ledger string) (string, bool) {
	if d.conf == nil {
		return "", false
	}
	if lt := d.conf.readLedger(LedgerTable(ledger)); lt != nil {
		return lt.totalsTable, true
	}
	return "", false
}

// SubcontoUUID — JSON matn subconto'dan tur qiymati (UUID matni; kalit yo'q bo'lsa NULL).
func (sqliteDialect) SubcontoUUID(col, key string) string {
	return "json_extract(" + col + ", " + sqlgen.QuoteString("$."+key) + ")"
}

// ToExact/FromExact — SQLite'da decimal KANONIK MATN (aynan `scale` xonali), shuning uchun
// nuqtani olib tashlash SHKALALANGAN BUTUN SON beradi: yig'indi va oyna funksiyasi o'rnatilgan
// (window-capable) `SUM` bilan ANIQ hisoblanadi, natija `irm_dec_from_int` bilan qaytariladi.
// Bu — `storage/sqlite/period_turnover.go`dagi usulning o'zi. To'lib ketish (int64) — xato (jim
// noto'g'ri natija emas): matndan songa ötişda irm_dec_to_int, yiğindida SQLite, a + b da irm_dec_from_int.
func (sqliteDialect) ToExact(sql string, t storage.ColType) string {
	if t.Kind != storage.ValDecimal {
		return sql
	}
	return "irm_dec_to_int(" + sql + ")"
}

func (sqliteDialect) FromExact(sql string, t storage.ColType) string {
	if t.Kind != storage.ValDecimal {
		return sql
	}
	return fmt.Sprintf("irm_dec_from_int(%s, %d)", sql, t.Scale)
}
