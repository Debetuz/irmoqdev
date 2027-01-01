package postgres

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/lib/pq"

	"github.com/Debetuz/irmoqdev/storage"
)

// subcontoKeyRe — subconto turi identifikatori. SQL matniga (JSON kalit sifatida)
// to'g'ridan-to'g'ri yoziladi, shuning uchun qat'iy tekshiriladi (SQL injection yo'q).
var subcontoKeyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func (e *Engine) ListLedgerTurnover(ctx context.Context, q storage.LedgerTurnoverQuery) ([]storage.LedgerTurnoverRow, error) {
	return e.listLedgerTurnoverOn(ctx, e.db, q)
}

func (e *Engine) listLedgerTurnoverOn(ctx context.Context, conn execQuerier, q storage.LedgerTurnoverQuery) ([]storage.LedgerTurnoverRow, error) {
	return steady(e, func(c *totalsConfig) ([]storage.LedgerTurnoverRow, error) {
		return listLedgerTurnover(ctx, conn, c, q)
	})
}

func listLedgerTurnover(ctx context.Context, conn execQuerier, conf *totalsConfig, q storage.LedgerTurnoverQuery) ([]storage.LedgerTurnoverRow, error) {
	if len(q.Resources) == 0 {
		return nil, fmt.Errorf("postgres: ListLedgerTurnover: Resources bo'sh")
	}
	if q.Limit < 0 || q.Offset < 0 {
		return nil, fmt.Errorf("postgres: ListLedgerTurnover: Limit/Offset manfiy bo'lishi mumkin emas")
	}
	for _, k := range q.SubcontoBy {
		if !subcontoKeyRe.MatchString(k) {
			return nil, fmt.Errorf("postgres: ListLedgerTurnover: subconto turi %q identifikator emas", k)
		}
	}
	filterKeys := make([]string, 0, len(q.Subconto))
	for k := range q.Subconto {
		if !subcontoKeyRe.MatchString(k) {
			return nil, fmt.Errorf("postgres: ListLedgerTurnover: subconto filtri turi %q identifikator emas", k)
		}
		filterKeys = append(filterKeys, k)
	}
	sort.Strings(filterKeys)

	table := LedgerTable(q.Ledger)
	res := make([]string, len(q.Resources))
	for i, r := range q.Resources {
		res[i] = pgColumnName(r)
	}

	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}

	// Hisob filtri har yarimning O'Z hisob ustuniga qo'llanadi (halvesSQL ichida).
	acctPh := ""
	if len(q.Accounts) > 0 {
		acctPh = arg(pq.Array(q.Accounts)) + "::uuid[]"
	}

	// Manba — provodka "yarimlari". Jamlanma yoqilgan bo'lsa chegara oyidan
	// oldingi oylar jamlanmadan, qolgani provodkalardan: chegara — From (bo'lsa),
	// aks holda To; ikkalasi ham yo'q — hammasi jamlanmadan. Jamlanma qatorlarining
	// period'i oy boshi — chegara oyidan oldingi bo'lgani uchun "From'dan oldin"
	// va "To'gacha" shartlari o'zgarishsiz ishlaydi. To chegara oyidan oldin
	// bo'lsa (noto'g'ri diapazon) — jamlanmadan foydalanilmaydi.
	lt := conf.readLedger(table)
	var cut *time.Time
	if lt != nil {
		switch {
		case q.From != nil:
			cut = q.From
		case q.To != nil:
			cut = q.To
		}
		if cut != nil && q.To != nil {
			c := cut.Round(time.Microsecond)
			if q.To.Before(storage.TotalsMonthStart(c)) {
				lt, cut = nil, nil
			}
		}
	}
	halves := lt.halvesSQL(table, res, cut, acctPh, arg)

	var where []string
	if q.To != nil {
		where = append(where, colPeriod+" <= "+arg(*q.To))
	}
	for _, k := range filterKeys {
		where = append(where, fmt.Sprintf("sub ->> '%s' = %s::text", k, arg(q.Subconto[k])))
	}
	whereSQL := ""
	if len(where) > 0 {
		whereSQL = " WHERE " + strings.Join(where, " AND ")
	}

	fromPh := ""
	if q.From != nil {
		fromPh = arg(*q.From)
	}
	inRange, before := "TRUE", "FALSE"
	if q.From != nil {
		inRange = colPeriod + " >= " + fromPh
		before = colPeriod + " < " + fromPh
	}

	selectCols := []string{"account"}
	groupCols := []string{"account"}
	for i, k := range q.SubcontoBy {
		selectCols = append(selectCols, fmt.Sprintf("sub ->> '%s' AS s%d", k, i))
		groupCols = append(groupCols, fmt.Sprintf("s%d", i))
	}
	var zeroConds []string
	for _, c := range res {
		selectCols = append(selectCols,
			fmt.Sprintf("COALESCE(SUM(CASE WHEN %s THEN d_%s - c_%s ELSE 0 END), 0) AS o_%s", before, c, c, c),
			fmt.Sprintf("COALESCE(SUM(CASE WHEN %s THEN d_%s ELSE 0 END), 0) AS td_%s", inRange, c, c),
			fmt.Sprintf("COALESCE(SUM(CASE WHEN %s THEN c_%s ELSE 0 END), 0) AS tc_%s", inRange, c, c),
			fmt.Sprintf("COALESCE(SUM(d_%s - c_%s), 0) AS cl_%s", c, c, c),
		)
		zeroConds = append(zeroConds, fmt.Sprintf("(o_%s <> 0 OR td_%s <> 0 OR tc_%s <> 0 OR cl_%s <> 0)", c, c, c, c))
	}

	query := fmt.Sprintf("SELECT * FROM (SELECT %s FROM (%s) h%s GROUP BY %s) g",
		strings.Join(selectCols, ", "), halves, whereSQL, strings.Join(groupCols, ", "))
	if q.HideZero {
		query += " WHERE " + strings.Join(zeroConds, " OR ")
	}
	orderCols := []string{"account"}
	for i := range q.SubcontoBy {
		orderCols = append(orderCols, fmt.Sprintf("s%d NULLS FIRST", i))
	}
	query += " ORDER BY " + strings.Join(orderCols, ", ")
	if q.Limit > 0 {
		query += fmt.Sprintf(" LIMIT %d", q.Limit)
	}
	if q.Offset > 0 {
		query += fmt.Sprintf(" OFFSET %d", q.Offset)
	}

	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()

	var out []storage.LedgerTurnoverRow
	for rows.Next() {
		raw := make([]any, 1+len(q.SubcontoBy)+4*len(res))
		ptrs := make([]any, len(raw))
		for i := range raw {
			ptrs[i] = &raw[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, translateError(err)
		}
		row := storage.LedgerTurnoverRow{
			Account:        fmt.Sprintf("%v", normalizeScanned(raw[0])),
			Subconto:       make(map[string]string, len(q.SubcontoBy)),
			Opening:        make(map[string]string, len(res)),
			DebitTurnover:  make(map[string]string, len(res)),
			CreditTurnover: make(map[string]string, len(res)),
			Closing:        make(map[string]string, len(res)),
		}
		for i, k := range q.SubcontoBy {
			if v := normalizeScanned(raw[1+i]); v != nil {
				row.Subconto[k] = fmt.Sprintf("%v", v)
			} else {
				row.Subconto[k] = ""
			}
		}
		base := 1 + len(q.SubcontoBy)
		for i, r := range q.Resources {
			row.Opening[r] = fmt.Sprintf("%v", normalizeScanned(raw[base+i*4]))
			row.DebitTurnover[r] = fmt.Sprintf("%v", normalizeScanned(raw[base+i*4+1]))
			row.CreditTurnover[r] = fmt.Sprintf("%v", normalizeScanned(raw[base+i*4+2]))
			row.Closing[r] = fmt.Sprintf("%v", normalizeScanned(raw[base+i*4+3]))
		}
		out = append(out, row)
	}
	return out, translateError(rows.Err())
}
