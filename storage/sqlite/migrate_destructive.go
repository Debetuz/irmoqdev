package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Buzuvchi migratsiya (2026-10-08, FAQAT aniq so'ralganda): sxemada yo'q ustunlarni `ALTER TABLE DROP COLUMN` bilan
// O'CHIRADI (ma'lumoti bilan). SQLite ustun turini o'zgartira olmaydi (jadvalni qayta qurish kerak) — turi o'zgargan
// ustunlar faqat hisobotga yoziladi. Indeks/cheklovda ishtirok etgan ustunni o'chirish SQLite xatosi bilan tugaydi
// (tranzaksiya bekor qilinadi).

var typeStop = []string{" NOT NULL", " NULL", " DEFAULT", " CHECK", " REFERENCES", " PRIMARY", " UNIQUE", " GENERATED"}

func columnTypeOf(def string) string {
	i := strings.IndexByte(def, ' ')
	if i < 0 {
		return ""
	}
	rest := strings.TrimSpace(def[i+1:])
	up := strings.ToUpper(rest)
	cut := len(rest)
	for _, st := range typeStop {
		if j := strings.Index(up, st); j >= 0 && j < cut {
			cut = j
		}
	}
	return strings.TrimSpace(rest[:cut])
}

func normType(t string) string {
	return strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(t), " ", ""))
}

func migrateDestructive(ctx context.Context, tx *sql.Tx, reg *metadata.SchemaRegistry, touched map[string]bool) ([]MigrateChange, error) {
	ddl, err := GenerateDDL(reg)
	if err != nil {
		return nil, fmt.Errorf("migrate: DDL generatsiyasi: %w", err)
	}
	var changes []MigrateChange
	for _, stmt := range ddl.CreateTables {
		table := wordAfter(stmt, "CREATE TABLE ")
		if table == "" {
			continue
		}
		if ok, err := tableExists(ctx, tx, table); err != nil {
			return nil, fmt.Errorf("migrate %s: %w", table, err)
		} else if !ok {
			continue
		}
		names, defs := TableColumnDefs(stmt)
		want := map[string]bool{}
		for _, n := range names {
			want[n] = true
		}
		rows, err := tx.QueryContext(ctx, "SELECT name, type FROM pragma_table_info(?)", table)
		if err != nil {
			return nil, fmt.Errorf("migrate %s: %w", table, translateError(err))
		}
		var retyped []MigrateChange
		type col struct{ name, typ string }
		var have []col
		for rows.Next() {
			var c col
			if err := rows.Scan(&c.name, &c.typ); err != nil {
				rows.Close()
				return nil, err
			}
			have = append(have, c)
		}
		rows.Close()
		for _, c := range have {
			if !want[c.name] {
				if _, err := tx.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s;", table, c.name)); err != nil {
					return nil, fmt.Errorf("migrate %s: drop %s: %w", table, c.name, translateError(err))
				}
				touched[table] = true
				changes = append(changes, MigrateChange{Table: table, Kind: MigrateDropColumn, Column: c.name})
				continue
			}
			if wt := columnTypeOf(defs[c.name]); wt != "" && normType(wt) != normType(c.typ) {
				retyped = append(retyped, MigrateChange{Table: table, Kind: MigrateRetypeColumn, Column: c.name, From: c.typ, To: wt})
			}
		}
		if len(retyped) > 0 {
			if err := rebuildTable(ctx, tx, ddl, table, stmt, names, defs); err != nil {
				return nil, fmt.Errorf("migrate %s: jadvalni qayta qurish: %w", table, err)
			}
			touched[table] = true
			changes = append(changes, retyped...)
		}
	}
	return changes, nil
}

// rebuildTable - SQLite ustun turini ALTER bilan o'zgartira olmaydi: kerakli CREATE TABLE bilan vaqtinchalik jadval
// yaratiladi, umumiy ustunlar ko'chiriladi (decimal ustun - irm_dec_fmt bilan yangi shkalaga), eskisi o'chiriladi, yangisi
// qayta nomlanadi va jadvalning indekslari qayta yaratiladi. FK chaqiruvchida o'chirilgan (MigrateSchemaOpts).
// Qiymat yangi turga/CHECK'ka sig'masa - xato, tranzaksiya bekor.
func rebuildTable(ctx context.Context, tx *sql.Tx, ddl DDL, table, stmt string, names []string, defs map[string]string) error {
	tmp := table + "__rebuild"
	create := strings.Replace(stmt, "CREATE TABLE "+table, "CREATE TABLE "+tmp, 1)
	if create == stmt {
		return fmt.Errorf("CREATE TABLE operatori tanilmadi")
	}
	rows, err := tx.QueryContext(ctx, "SELECT name, type, \"notnull\" FROM pragma_table_info(?)", table)
	if err != nil {
		return err
	}
	have := map[string]bool{}
	nullable := map[string]bool{}
	oldType := map[string]string{}
	for rows.Next() {
		var n, typ string
		var notNull int
		if err := rows.Scan(&n, &typ, &notNull); err != nil {
			rows.Close()
			return err
		}
		have[n] = true
		nullable[n] = notNull == 0
		oldType[n] = normType(typ)
	}
	rows.Close()
	// Hozir NULL qabul qiladigan ustun qayta qurilgan jadvalda ham NULL qabul qiladi (tekşiruv M5, 2026-12-20): keyin
	// qöşilgan ustunda eski qatorlar NULL, yangi taʼrifdagi NOT NULL esa qayta qurişni yiqitardi.
	create = relaxNullable(create, nullable)
	if _, err := tx.ExecContext(ctx, create); err != nil {
		return err
	}
	var cols, sel []string
	for _, n := range names {
		if !have[n] {
			continue
		}
		cols = append(cols, n)
		if t := normType(columnTypeOf(defs[n])); strings.HasPrefix(t, "DECIMAL_TEXT(") {
			scale := strings.TrimSuffix(t[strings.LastIndex(t, ",")+1:], ")")
			sel = append(sel, fmt.Sprintf("irm_dec_fmt(%s, %s)", n, scale))
		} else {
			sel = append(sel, n)
		}
	}
	copySQL := fmt.Sprintf("INSERT INTO %s (%s) SELECT %s FROM %s", tmp, strings.Join(cols, ", "), strings.Join(sel, ", "), table)
	if _, err := tx.ExecContext(ctx, copySQL); err != nil {
		return err
	}
	// Tur özgargan ustun qiymatlari yangi turga mosmi (tekşiruv M5): SQLite turni majburlamaydi - "abc" butun son
	// ustuniga ham matn bölib yoziladi va keyin öqişda xato beradi. Mos kelmasa butun migratsiya bekor.
	for _, n := range cols {
		newType := normType(columnTypeOf(defs[n]))
		if newType == oldType[n] {
			continue
		}
		cond := ""
		switch {
		case newType == "INTEGER":
			cond = "typeof(" + n + ") <> 'integer'"
		case newType == "BOOLEAN":
			cond = "typeof(" + n + ") <> 'integer' OR " + n + " NOT IN (0, 1)"
		case newType == normType(declTimestamp):
			cond = "typeof(" + n + ") <> 'text' OR julianday(" + n + ") IS NULL"
		default:
			continue
		}
		var bad sql.NullString
		var cnt int
		if err := tx.QueryRowContext(ctx, fmt.Sprintf("SELECT count(*), min(CAST(%s AS TEXT)) FROM %s WHERE %s IS NOT NULL AND (%s)", n, tmp, n, cond)).Scan(&cnt, &bad); err != nil {
			return err
		}
		if cnt > 0 {
			return fmt.Errorf("%s.%s: %d ta qiymat yangi turga (%s) mos emas, masalan %q - avval maʼlumotni tuzating", table, n, cnt, newType, bad.String)
		}
	}
	if _, err := tx.ExecContext(ctx, "DROP TABLE "+table); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s RENAME TO %s", tmp, table)); err != nil {
		return err
	}
	for _, idx := range ddl.CreateIndexes {
		if indexTable(idx) == table {
			if _, err := tx.ExecContext(ctx, idx); err != nil {
				return err
			}
		}
	}
	return nil
}

// relaxNullable - CREATE TABLE matnida hozir NULL qabul qiladigan ustunlar qatoridan NOT NULL olib taşlanadi.
func relaxNullable(stmt string, nullable map[string]bool) string {
	lines := strings.Split(stmt, "\n")
	for i, ln := range lines {
		f := strings.Fields(ln)
		if len(f) < 2 || !nullable[f[0]] {
			continue
		}
		lines[i] = strings.Replace(ln, " NOT NULL", "", 1)
	}
	return strings.Join(lines, "\n")
}
