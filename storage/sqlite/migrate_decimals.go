package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Maʼlumotnoma va hujjat maydonida decimal aniqligi özgarişi (tekşiruv H8, 2026-12-20): `price decimal(18,2)` ->
// `(18,4)`. Avval migratsiya ustun turiga tegmasdi - yozuvçi ustunning eski şkalasi böyiça yaxlitlardi va yangi
// "1.2345" jim "1.23" bölib saqlanardi. Endi ustun yangi turga keltiriladi: jadval joriy taʼrifidan qayta quriladi,
// qiymatlar yangi şkalaga aniq köçiriladi (1.23 -> 1.2300). Şkala yoki butun qism kamaysa va biror qiymat
// yangi turga sig'masa (yaxlitlaş yoki taşib ketiş) - aniq xato, hech narsa özgarmaydi: maʼlumot jim yöqolmaydi.
// Registr, jamlanma va boşqa jadvallar bu yerda emas - ular uçun dastur aniq sabab bilan töxtaydi (H3).

type decimalDiff struct {
	column, oldType, newType string
	newDef                   string
	oldP, oldS, newP, newS   int
}

var decTypeRe = regexp.MustCompile(`(?i)^DECIMAL_TEXT\((\d+),\s*(\d+)\)$`)

func parseDecType(t string) (p, s int, ok bool) {
	m := decTypeRe.FindStringSubmatch(strings.TrimSpace(t))
	if m == nil {
		return 0, 0, false
	}
	p, _ = strconv.Atoi(m[1])
	s, _ = strconv.Atoi(m[2])
	return p, s, true
}

// decimalDiffs - maʼlumotnoma va hujjat jadvallarida aniqligi sxemadagidan farq qiladigan decimal ustunlar.
func decimalDiffs(ctx context.Context, q rowQuerier, reg *metadata.SchemaRegistry) (map[string][]decimalDiff, error) {
	ddl, err := GenerateDDL(reg)
	if err != nil {
		return nil, fmt.Errorf("migrate: DDL generatsiyasi: %w", err)
	}
	out := map[string][]decimalDiff{}
	for _, stmt := range ddl.CreateTables {
		table := wordAfter(stmt, "CREATE TABLE ")
		if !strings.HasPrefix(table, "catalog_") && !strings.HasPrefix(table, "document_") {
			continue
		}
		names, defs := TableColumnDefs(stmt)
		rows, err := q.QueryContext(ctx, "SELECT name, type FROM pragma_table_info(?)", table)
		if err != nil {
			return nil, fmt.Errorf("migrate %s: %w", table, translateError(err))
		}
		have := map[string]string{}
		for rows.Next() {
			var n, t string
			if err := rows.Scan(&n, &t); err != nil {
				rows.Close()
				return nil, err
			}
			have[strings.ToLower(n)] = t
		}
		rows.Close()
		for _, n := range names {
			newType := columnTypeOf(defs[n])
			np, ns, ok := parseDecType(newType)
			if !ok {
				continue
			}
			oldType, exists := have[strings.ToLower(n)]
			op, os, ok := parseDecType(oldType)
			if !exists || !ok || (op == np && os == ns) {
				continue
			}
			out[table] = append(out[table], decimalDiff{column: n, oldType: oldType, newType: newType, newDef: defs[n],
				oldP: op, oldS: os, newP: np, newS: ns})
		}
	}
	return out, nil
}

// applyDecimalDiffs - qiymatlar yangi turga sig'işini tekşirib, jadvalni yangi ustun taʼrifi bilan qayta quradi.
func applyDecimalDiffs(ctx context.Context, tx *sql.Tx, table string, diffs []decimalDiff) error {
	exprs := map[string]string{}
	for _, d := range diffs {
		if d.newS < d.oldS || d.newP-d.newS < d.oldP-d.oldS {
			if err := checkDecimalFits(ctx, tx, table, d); err != nil {
				return err
			}
		}
		exprs[d.column] = fmt.Sprintf(`irm_dec_fmt("%s", %d)`, d.column, d.newS)
	}
	return rebuildFromCurrent(ctx, tx, table, exprs, func(stmt string) (string, error) {
		open := strings.IndexByte(stmt, '(')
		closeAt := strings.LastIndexByte(stmt, ')')
		if open < 0 || closeAt < open {
			return "", fmt.Errorf("CREATE TABLE qavslari topilmadi")
		}
		parts := splitTopLevel(stmt[open+1 : closeAt])
		for _, d := range diffs {
			found := false
			for i, p := range parts {
				t := strings.TrimSpace(p)
				if isTableConstraintLine(t) {
					continue
				}
				name := t
				if j := strings.IndexAny(t, " \t\r\n"); j > 0 {
					name = t[:j]
				}
				if !strings.EqualFold(strings.Trim(name, "\"`[]"), d.column) {
					continue
				}
				def := d.newDef
				// Keyin qöşilgan ustun NULL qabul qiladi (addableColumnDef) - şu holat saqlanadi.
				if !notNullRe.MatchString(t) {
					def = strings.Replace(def, " NOT NULL", "", 1)
				}
				parts[i] = p[:len(p)-len(strings.TrimLeft(p, " \t\r\n"))] + def
				found = true
				break
			}
			if !found {
				return "", fmt.Errorf("%s ustuni taʼrifi topilmadi", d.column)
			}
		}
		return stmt[:open+1] + strings.Join(parts, ",") + stmt[closeAt:], nil
	})
}

// checkDecimalFits - har qiymat yangi şkalada yaxlitlaşsiz va yangi aniqlikka sig'adimi.
func checkDecimalFits(ctx context.Context, tx *sql.Tx, table string, d decimalDiff) error {
	rows, err := tx.QueryContext(ctx, `SELECT "`+d.column+`" FROM `+table+` WHERE "`+d.column+`" IS NOT NULL`)
	if err != nil {
		return err
	}
	defer rows.Close()
	limit := decimal.New(1, int32(d.newP-d.newS))
	bad, sample := 0, ""
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return err
		}
		x, err := decimal.NewFromString(v)
		if err != nil {
			return fmt.Errorf("%s.%s: qiymat %q son emas", table, d.column, v)
		}
		if !x.Round(int32(d.newS)).Equal(x) || x.Abs().Truncate(0).GreaterThanOrEqual(limit) {
			if bad == 0 {
				sample = v
			}
			bad++
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if bad > 0 {
		return fmt.Errorf("%s.%s: aniqlik %s -> %s - %d ta qiymat yangi turga sig'maydi (masalan %s), ular yaxlitlanib yoki kesilib qolardi. Avval şu qiymatlarni tuzating yoki aniqlikni kamaytirmang",
			table, d.column, d.oldType, d.newType, bad, sample)
	}
	return nil
}
