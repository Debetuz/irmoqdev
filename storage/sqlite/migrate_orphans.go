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
//
// Sxemada bor, lekin endi ixtiyoriy maydon ustuni ham şunday (2026-12-26): avval eski bazada NOT NULL qolib, maydonni böş
// qoldirgan foydalanuvçi xato olardi. Farq ikkita: bunda DEFAULT'li ustun ham bösatiladi va faqat maʼlumotnoma, hujjat
// va tabel qismlari köriladi (registr tuzilmasi migratsiya qamrovidan taşqarida). Teskari yönaliş (ixtiyoriydan
// majburiyga) bazani özgartirmaydi: eski böş qiymatlar bor, majburiylikni dastur tekşiradi.

type rowQuerier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// staleNotNull - bazada ortiqça qolgan NOT NULL ustunlar (jadval -> ustunlar), kalitga kiruvçilarsiz: orphan - sxemada yöq
// va DEFAULT'siz, optional - sxemada ixtiyoriy.
func staleNotNull(ctx context.Context, q rowQuerier, reg *metadata.SchemaRegistry) (orphan, optional map[string][]string, err error) {
	ddl, err := GenerateDDL(reg)
	if err != nil {
		return nil, nil, fmt.Errorf("migrate: DDL generatsiyasi: %w", err)
	}
	orphan, optional = map[string][]string{}, map[string][]string{}
	fields := fieldTables(reg)
	for _, stmt := range ddl.CreateTables {
		table := wordAfter(stmt, "CREATE TABLE ")
		if table == "" {
			continue
		}
		_, defs := TableColumnDefs(stmt)
		want := map[string]string{}
		for n, def := range defs {
			want[strings.ToLower(n)] = def
		}
		rows, err := q.QueryContext(ctx, "SELECT name, \"notnull\", dflt_value, pk FROM pragma_table_info(?)", table)
		if err != nil {
			return nil, nil, fmt.Errorf("migrate %s: %w", table, translateError(err))
		}
		for rows.Next() {
			var name string
			var notNull, pk int
			var dflt sql.NullString
			if err := rows.Scan(&name, &notNull, &dflt, &pk); err != nil {
				rows.Close()
				return nil, nil, err
			}
			if notNull == 0 || pk != 0 {
				continue
			}
			def, ok := want[strings.ToLower(name)]
			switch {
			case !ok && !dflt.Valid:
				orphan[table] = append(orphan[table], name)
			case ok && fields[table] && stripTopLevel(def, notNullRe) == def:
				optional[table] = append(optional[table], name)
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, nil, err
		}
		rows.Close()
	}
	return orphan, optional, nil
}

// fieldTables - maydonlari migratsiya qilinadigan jadvallar: maʼlumotnoma, hujjat, tabel qismi va balansdan taşqari
// hisobli rejaning provodkalari (debet yoki kredit tomoni böş bölişi mumkin).
func fieldTables(reg *metadata.SchemaRegistry) map[string]bool {
	out := map[string]bool{}
	for name := range reg.Catalogs {
		out[CatalogTable(name)] = true
	}
	for name, d := range reg.Documents {
		out[DocumentTable(name)] = true
		for _, sec := range d.TabularOrder {
			out[DocumentSectionTable(name, sec)] = true
		}
	}
	for name, r := range reg.AccountingRegisters {
		if c := r.Chart(); c != nil && c.HasOffBalance() {
			out[LedgerTable(name)] = true
		}
	}
	return out
}

// relaxOptional - ixtiyoriy maydonlar ustunlarining eski NOT NULL'ini oladi. Taşqi kalitlar çaqiruvçida öçirilgan böladi.
func relaxOptional(ctx context.Context, tx *sql.Tx, optional map[string][]string) ([]MigrateChange, error) {
	var changes []MigrateChange
	for _, table := range sortedKeys2(optional) {
		if err := relaxColumns(ctx, tx, table, optional[table]); err != nil {
			return nil, fmt.Errorf("migrate %s: ixtiyoriy ustunlarni NULL qabul qiladigan qiliş: %w", table, translateError(err))
		}
		for _, c := range optional[table] {
			changes = append(changes, MigrateChange{Table: table, Kind: MigrateOptionalColumn, Column: c})
		}
	}
	return changes, nil
}

// RelaxOptionalColumns - sxema versiyasi özgarmagan baza oçilganda: ixtiyoriy maydonlarda eski NOT NULL qolgan bölsa oladi
// (0.58 gaça migratsiya uni qoldirardi, versiya esa allaqaçon yangi - oddiy migratsiya qayta işlamaydi). before (nil
// bölişi mumkin) özgarişdan oldin bir marta çaqiriladi (zaxira), xatosi hammasini töxtatadi. Natija - özgarişlar matni.
func (e *Engine) RelaxOptionalColumns(ctx context.Context, reg *metadata.SchemaRegistry, before func() error) ([]string, error) {
	_, optional, err := staleNotNull(ctx, e.db, reg)
	if err != nil || len(optional) == 0 {
		return nil, err
	}
	if before != nil {
		if err := before(); err != nil {
			return nil, err
		}
	}
	tx, done, err := e.beginNoFK(ctx)
	if err != nil {
		return nil, err
	}
	defer done()
	changes, err := relaxOptional(ctx, tx, optional)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, translateError(err)
	}
	out := make([]string, len(changes))
	for i, c := range changes {
		out[i] = c.String()
	}
	return out, nil
}

// beginNoFK - taşqi kalitlar öçirilgan ulanişda tranzaksiya (jadvalni qayta quriş uçun; `PRAGMA foreign_keys` tranzaksiya
// içida işlamaydi). done tranzaksiyani bekor qiladi (Commit'dan keyin tasirsiz) va kalitlarni qaytaradi.
func (e *Engine) beginNoFK(ctx context.Context) (tx *sql.Tx, done func(), err error) {
	conn, err := e.db.Conn(ctx)
	if err != nil {
		return nil, nil, translateError(err)
	}
	restore := func() {
		_, _ = conn.ExecContext(context.Background(), "PRAGMA foreign_keys = ON")
		_ = conn.Close()
	}
	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys = OFF"); err != nil {
		restore()
		return nil, nil, translateError(err)
	}
	tx, err = conn.BeginTx(ctx, nil)
	if err != nil {
		restore()
		return nil, nil, translateError(err)
	}
	return tx, func() { _ = tx.Rollback(); restore() }, nil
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
