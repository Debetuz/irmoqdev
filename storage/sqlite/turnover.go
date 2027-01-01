package sqlite

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// subcontoKeyRe — subconto turi identifikatori; JSON yo'lida to'g'ridan-to'g'ri
// SQL matniga yoziladi, shuning uchun qat'iy tekshiriladi.
var subcontoKeyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// scalarExpr — resurs ustunining ANIQ butun-son ifodasi (sumExpr'dan SUM'siz):
// decimal — nuqtani olib tashlash (10^scale marta katta butun son), butun son —
// o'zi. Qo'shish/ayirish/yig'indi shundan keyin int64'da aniq bajariladi.
func scalarExpr(table, name string, col column) (string, error) {
	switch col.kind {
	case kindDecimal:
		return scaledInt(name), nil
	case kindInteger:
		return name, nil
	default:
		return "", fmt.Errorf("sqlite: %s.%s: aylanma faqat decimal/int ustun uchun", table, name)
	}
}

// scaledInt - kanonik decimal ustun qiymatini 10^şkala marta katta butun songa aylantiradi ("-2.500" -> -2500).
// CAST int64'ga siğmagan matnni xatosiz 9223372036854775807 ga qisadi, şuning uçun 17 raqamdan uzun bölişi mumkin
// bölgan qiymat (jamlanma qatori) Go funksiyasidan ötadi: u aniq son yoki xato beradi. Qisqa qiymatlar - sof SQL (tez).
func scaledInt(col string) string {
	return fmt.Sprintf("CASE WHEN LENGTH(%[1]s) <= 18 THEN CAST(REPLACE(%[1]s, '.', '') AS INTEGER) ELSE irm_dec_to_int(%[1]s) END", col)
}

func (e *Engine) ListLedgerTurnover(ctx context.Context, q storage.LedgerTurnoverQuery) ([]storage.LedgerTurnoverRow, error) {
	return e.listLedgerTurnoverOn(ctx, e.db, q)
}

func (e *Engine) listLedgerTurnoverOn(ctx context.Context, conn execQuerier, q storage.LedgerTurnoverQuery) ([]storage.LedgerTurnoverRow, error) {
	return steady(e, func(c *totalsConfig) ([]storage.LedgerTurnoverRow, error) {
		return e.listLedgerTurnoverWith(ctx, conn, c, q)
	})
}

func (e *Engine) listLedgerTurnoverWith(ctx context.Context, conn execQuerier, conf *totalsConfig, q storage.LedgerTurnoverQuery) ([]storage.LedgerTurnoverRow, error) {
	if len(q.Resources) == 0 {
		return nil, fmt.Errorf("sqlite: ListLedgerTurnover: Resources bo'sh")
	}
	if q.Limit < 0 || q.Offset < 0 {
		return nil, fmt.Errorf("sqlite: ListLedgerTurnover: Limit/Offset manfiy bo'lishi mumkin emas")
	}
	for _, k := range q.SubcontoBy {
		if !subcontoKeyRe.MatchString(k) {
			return nil, fmt.Errorf("sqlite: ListLedgerTurnover: subconto turi %q identifikator emas", k)
		}
	}
	filterKeys := make([]string, 0, len(q.Subconto))
	for k := range q.Subconto {
		if !subcontoKeyRe.MatchString(k) {
			return nil, fmt.Errorf("sqlite: ListLedgerTurnover: subconto filtri turi %q identifikator emas", k)
		}
		filterKeys = append(filterKeys, k)
	}
	sort.Strings(filterKeys)

	table := LedgerTable(q.Ledger)
	cols, err := e.tableColumns(ctx, conn, table)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(q.Resources))
	kinds := make([]column, len(q.Resources))
	scalars := make([]string, len(q.Resources))
	for i, r := range q.Resources {
		col, err := lookupColumn(cols, table, r)
		if err != nil {
			return nil, err
		}
		expr, err := scalarExpr(table, sqliteColumnName(r), col)
		if err != nil {
			return nil, err
		}
		names[i], kinds[i], scalars[i] = sqliteColumnName(r), col, expr
	}

	// DIQQAT: "?" belgilari SQL matnidagi tartibda to'ldiriladi (pastga qarang: allArgs).
	// Manba — provodka "yarimlari". Jamlanma yoqilgan bo'lsa chegara oyidan oldingi
	// oylar jamlanmadan, qolgani provodkalardan: chegara — From (bo'lsa), aks holda
	// To; ikkalasi ham yo'q — hammasi jamlanmadan. Jamlanma qatorlarining period'i
	// oy boshi (chegara oyidan oldingi), shuning uchun "From'dan oldin" va "To'gacha"
	// shartlari o'zgarishsiz ishlaydi. To chegara oyidan oldin bo'lsa (noto'g'ri
	// diapazon) — jamlanmadan foydalanilmaydi (postgres tengdoshi bilan bir xil).
	lt := conf.readLedger(table)
	var cut *time.Time
	if lt != nil {
		switch {
		case q.From != nil:
			cut = q.From
		case q.To != nil:
			cut = q.To
		}
		if cut != nil && q.To != nil && q.To.Before(storage.TotalsMonthStart(*cut)) {
			lt, cut = nil, nil
		}
	}
	halves, args, err := lt.halvesSQL(table, names, scalars, cut, q.Accounts)
	if err != nil {
		return nil, err
	}

	var where []string
	if q.To != nil {
		where = append(where, colPeriod+" <= ?")
		args = append(args, formatTime(*q.To))
	}
	for _, k := range filterKeys {
		where = append(where, fmt.Sprintf("json_extract(sub, '$.%s') = ?", k))
		args = append(args, q.Subconto[k])
	}
	whereSQL := ""
	if len(where) > 0 {
		whereSQL = " WHERE " + strings.Join(where, " AND ")
	}

	// Select ro'yxatidagi "?" (From) SQL matnida halves va where'dan OLDIN keladi —
	// shuning uchun ular alohida (selArgs) ro'yxatga yig'iladi.
	var selArgs []any
	inRange, before := "1", "0"
	if q.From != nil {
		inRange, before = colPeriod+" >= ?", colPeriod+" < ?"
	}
	fromArg := func() {
		if q.From != nil {
			selArgs = append(selArgs, formatTime(*q.From))
		}
	}

	selectCols := []string{"account"}
	groupCols := []string{"account"}
	for i, k := range q.SubcontoBy {
		selectCols = append(selectCols, fmt.Sprintf("json_extract(sub, '$.%s') AS s%d", k, i))
		groupCols = append(groupCols, fmt.Sprintf("s%d", i))
	}
	var zeroConds []string
	for _, n := range names {
		selectCols = append(selectCols,
			fmt.Sprintf("COALESCE(SUM(CASE WHEN %s THEN d_%s - c_%s ELSE 0 END), 0) AS o_%s", before, n, n, n),
			fmt.Sprintf("COALESCE(SUM(CASE WHEN %s THEN d_%s ELSE 0 END), 0) AS td_%s", inRange, n, n),
			fmt.Sprintf("COALESCE(SUM(CASE WHEN %s THEN c_%s ELSE 0 END), 0) AS tc_%s", inRange, n, n),
			fmt.Sprintf("COALESCE(SUM(d_%s - c_%s), 0) AS cl_%s", n, n, n),
		)
		fromArg() // o_
		fromArg() // td_
		fromArg() // tc_
		zeroConds = append(zeroConds, fmt.Sprintf("(o_%s <> 0 OR td_%s <> 0 OR tc_%s <> 0 OR cl_%s <> 0)", n, n, n, n))
	}

	// SQL matnidagi "?" tartibi: select ro'yxati (From), so'ng halves (hisoblar,
	// ikki marta), so'ng where (To, subconto filtrlari).
	allArgs := append(append([]any{}, selArgs...), args...)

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
	switch {
	case q.Limit > 0:
		query += fmt.Sprintf(" LIMIT %d", q.Limit)
		if q.Offset > 0 {
			query += fmt.Sprintf(" OFFSET %d", q.Offset)
		}
	case q.Offset > 0:
		query += fmt.Sprintf(" LIMIT -1 OFFSET %d", q.Offset)
	}

	rows, err := conn.QueryContext(ctx, query, allArgs...)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()

	var out []storage.LedgerTurnoverRow
	for rows.Next() {
		raw := make([]any, 1+len(q.SubcontoBy)+4*len(names))
		ptrs := make([]any, len(raw))
		for i := range raw {
			ptrs[i] = &raw[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, translateError(err)
		}
		account, _ := fromDBValue(column{kind: kindText}, raw[0])
		accountStr, _ := account.(string)
		row := storage.LedgerTurnoverRow{
			Account:        accountStr,
			Subconto:       make(map[string]string, len(q.SubcontoBy)),
			Opening:        make(map[string]string, len(names)),
			DebitTurnover:  make(map[string]string, len(names)),
			CreditTurnover: make(map[string]string, len(names)),
			Closing:        make(map[string]string, len(names)),
		}
		for i, k := range q.SubcontoBy {
			v, _ := fromDBValue(column{kind: kindText}, raw[1+i])
			s, _ := v.(string)
			row.Subconto[k] = s
		}
		base := 1 + len(q.SubcontoBy)
		targets := []map[string]string{row.Opening, row.DebitTurnover, row.CreditTurnover, row.Closing}
		for i, r := range q.Resources {
			for j, target := range targets {
				d, _, err := scaledDecimal(raw[base+i*4+j], kinds[i])
				if err != nil {
					return nil, fmt.Errorf("sqlite: ListLedgerTurnover: %s.%s: %w", table, r, err)
				}
				target[r] = formatDecimal(d, kinds[i])
			}
		}
		out = append(out, row)
	}
	return out, translateError(rows.Err())
}
