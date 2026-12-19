package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Sxemadan olib taşlangan maydon ustuni (2026-12-19). Buzuvçi rejimsiz migratsiya ustunni maʼlumoti bilan saqlaydi
// (öçiriş faqat -allow-destructive bilan). Lekin ustun NOT NULL bölib qolsa, yangi yozuv uni körsatmagani uçun rad
// etiladi - jadvalga hech narsa yozib bölmay qolardi. Şuning uçun bunday ustunning NOT NULL çeklovi olib taşlanadi
// (OneBase'da reja şu: ustun "osirotevşaya", ammo NULL qabul qiladi). SQLite NOT NULL'ni ALTER bilan olib taşlay
// olmaydi - jadval özining joriy taʼrifidan (sqlite_master) qayta quriladi, faqat şu ustunlarning NOT NULL'i olinadi;
// qolgan hamma narsa (boşqa ustunlar, çeklovlar, indekslar, maʼlumot) özgarmaydi.
//
// Kalitga (PRIMARY KEY) kiruvçi va DEFAULT'li ustunlarga tegilmaydi: birinçisi kalitni özgartiriş demak (alohida
// qaror), ikkinçisi yozuvni buzmaydi.

type rowQuerier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// orphanNotNull - mavjud jadvallarda sxemada yöq, NOT NULL, DEFAULT'siz va kalitga kirmaydigan ustunlar.
func orphanNotNull(ctx context.Context, q rowQuerier, reg *metadata.SchemaRegistry) (map[string][]string, error) {
	ddl, err := GenerateDDL(reg)
	if err != nil {
		return nil, fmt.Errorf("migrate: DDL generatsiyasi: %w", err)
	}
	out := map[string][]string{}
	for _, stmt := range ddl.CreateTables {
		table := wordAfter(stmt, "CREATE TABLE ")
		if table == "" {
			continue
		}
		names, _ := TableColumnDefs(stmt)
		want := map[string]bool{}
		for _, n := range names {
			want[strings.ToLower(n)] = true
		}
		rows, err := q.QueryContext(ctx, "SELECT name, \"notnull\", dflt_value, pk FROM pragma_table_info(?)", table)
		if err != nil {
			return nil, fmt.Errorf("migrate %s: %w", table, translateError(err))
		}
		for rows.Next() {
			var name string
			var notNull, pk int
			var dflt sql.NullString
			if err := rows.Scan(&name, &notNull, &dflt, &pk); err != nil {
				rows.Close()
				return nil, err
			}
			if notNull == 1 && !dflt.Valid && pk == 0 && !want[strings.ToLower(name)] {
				out[table] = append(out[table], name)
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	return out, nil
}

// relaxColumns - jadvalni joriy taʼrifidan qayta quradi, cols ustunlarining NOT NULL'ini olib taşlab. Taşqi kalitlar
// çaqiruvçida öçirilgan bölişi şart (MigrateSchemaOpts).
func relaxColumns(ctx context.Context, tx *sql.Tx, table string, cols []string) error {
	return rebuildFromCurrent(ctx, tx, table, nil, func(stmt string) (string, error) { return relaxNotNull(stmt, cols) })
}

var notNullRe = regexp.MustCompile(`(?i)\s+NOT\s+NULL\b`)

// relaxNotNull - CREATE TABLE matnida cols ustunlari taʼrifidan (qavs taşqarisidagi) NOT NULL'ni olib taşlaydi.
func relaxNotNull(stmt string, cols []string) (string, error) {
	open := strings.IndexByte(stmt, '(')
	close := strings.LastIndexByte(stmt, ')')
	if open < 0 || close < open {
		return "", fmt.Errorf("CREATE TABLE qavslari topilmadi")
	}
	need := map[string]bool{}
	for _, c := range cols {
		need[strings.ToLower(c)] = true
	}
	parts := splitTopLevel(stmt[open+1 : close])
	for i, p := range parts {
		t := strings.TrimSpace(p)
		if isTableConstraintLine(t) {
			continue
		}
		name := t
		if j := strings.IndexAny(t, " \t\r\n"); j > 0 {
			name = t[:j]
		}
		name = strings.ToLower(strings.Trim(name, "\"`[]"))
		if !need[name] {
			continue
		}
		parts[i] = stripTopLevel(p, notNullRe)
		delete(need, name)
	}
	if len(need) > 0 {
		var miss []string
		for n := range need {
			miss = append(miss, n)
		}
		return "", fmt.Errorf("ustun taʼrifi topilmadi: %s", strings.Join(miss, ", "))
	}
	return stmt[:open+1] + strings.Join(parts, ",") + stmt[close:], nil
}

// splitTopLevel - qavs va qöştirnoq taşqarisidagi vergullar böyiça böladi.
func splitTopLevel(s string) []string {
	var parts []string
	depth, start := 0, 0
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"' || c == '`':
			quote = c
		case c == '(':
			depth++
		case c == ')':
			depth--
		case c == ',' && depth == 0:
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}
	return append(parts, s[start:])
}

// stripTopLevel - re mosliklarini faqat qavs va qöştirnoq taşqarisida olib taşlaydi (CHECK (... IS NOT NULL) kabi
// ifodalar özgarmaydi).
func stripTopLevel(s string, re *regexp.Regexp) string {
	depthAt := make([]int, len(s)+1)
	depth := 0
	var quote byte
	for i := 0; i < len(s); i++ {
		if quote != 0 {
			depthAt[i] = 1
		} else {
			depthAt[i] = depth
		}
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"' || c == '`':
			quote = c
			depthAt[i] = 1
		case c == '(':
			depth++
		case c == ')':
			depth--
		}
	}
	var b strings.Builder
	last := 0
	for _, m := range re.FindAllStringIndex(s, -1) {
		if depthAt[m[0]] != 0 {
			continue
		}
		b.WriteString(s[last:m[0]])
		last = m[1]
	}
	b.WriteString(s[last:])
	return b.String()
}
