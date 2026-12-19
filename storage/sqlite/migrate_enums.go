package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Enum qiymatlari va hujjat holatlari özgarişi (tekşiruv H6, 2026-12-20). Ruxsat etilgan qiymatlar ustundagi
// `CHECK (ustun IN (...))` çeklovida; avval migratsiya uni yangilamasdi - yangi qiymat (masalan yangi `shipped` holati)
// eski çeklov bilan "CHECK constraint failed" bölib rad etilardi, buzuvçi rejim ham yordam bermasdi. SQLite çeklovni
// ALTER bilan özgartira olmaydi - jadval özining joriy taʼrifidan (sqlite_master) qayta quriladi, faqat şu çeklov
// matni almaştiriladi; maʼlumot, boşqa ustunlar va indekslar özgarmaydi. Olib taşlangan qiymat bazada uçrasa
// migratsiya aniq xato bilan töxtaydi.

type enumDiff struct {
	column, oldText, newText string
	removed                  []string
}

// enumDiffs - mavjud jadvallarda qiymatlar röyxati sxemadagidan farq qiladigan enum çeklovlari.
func enumDiffs(ctx context.Context, q rowQuerier, reg *metadata.SchemaRegistry) (map[string][]enumDiff, error) {
	ddl, err := GenerateDDL(reg)
	if err != nil {
		return nil, fmt.Errorf("migrate: DDL generatsiyasi: %w", err)
	}
	out := map[string][]enumDiff{}
	for _, stmt := range ddl.CreateTables {
		table := wordAfter(stmt, "CREATE TABLE ")
		if table == "" {
			continue
		}
		rows, err := q.QueryContext(ctx, "SELECT sql FROM sqlite_master WHERE type = 'table' AND name = ?", table)
		if err != nil {
			return nil, fmt.Errorf("migrate %s: %w", table, translateError(err))
		}
		var actual string
		found := rows.Next()
		if found {
			if err := rows.Scan(&actual); err != nil {
				rows.Close()
				return nil, err
			}
		}
		rows.Close()
		if !found {
			continue
		}
		want := storage.EnumChecks(stmt)
		for col, have := range storage.EnumChecks(actual) {
			w, ok := want[col]
			if !ok || storage.SameValues(have.Values, w.Values) {
				continue
			}
			out[table] = append(out[table], enumDiff{column: have.Column, oldText: have.Text, newText: w.Text,
				removed: storage.RemovedValues(have.Values, w.Values)})
		}
	}
	return out, nil
}

// applyEnumDiffs - jadvalni yangi çeklov bilan qayta quradi. Taşqi kalitlar çaqiruvçida öçirilgan bölişi şart.
func applyEnumDiffs(ctx context.Context, tx *sql.Tx, table string, diffs []enumDiff) error {
	for _, d := range diffs {
		if len(d.removed) == 0 {
			continue
		}
		args := make([]any, len(d.removed))
		marks := make([]string, len(d.removed))
		for i, v := range d.removed {
			args[i], marks[i] = v, "?"
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM "`+table+`" WHERE "`+d.column+`" IN (`+strings.Join(marks, ", ")+`)`, args...).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return fmt.Errorf("%s.%s: olib taşlangan qiymat (%s) %d ta yozuvda bor - avval şu yozuvlarni boşqa qiymatga özgartiring yoki qiymatni sxemaga qaytaring",
				table, d.column, strings.Join(d.removed, ", "), n)
		}
	}
	return rebuildFromCurrent(ctx, tx, table, nil, func(stmt string) (string, error) {
		for _, d := range diffs {
			if !strings.Contains(stmt, d.oldText) {
				return "", fmt.Errorf("%s çeklovi taʼrifda topilmadi", d.column)
			}
			stmt = strings.Replace(stmt, d.oldText, d.newText, 1)
		}
		return stmt, nil
	})
}

// rebuildFromCurrent - jadvalni joriy taʼrifidan (sqlite_master) transform bilan özgartirib qayta quradi: maʼlumot
// köçiriladi (exprs - ustun -> köçiriş ifodasi, masalan decimal yangi şkalaga; bös bölsa hammasi özgarişsiz),
// indekslar qayta yaratiladi. Taşqi kalitlar çaqiruvçida öçirilgan bölişi şart (MigrateSchemaOpts).
func rebuildFromCurrent(ctx context.Context, tx *sql.Tx, table string, exprs map[string]string, transform func(string) (string, error)) error {
	var stmt string
	if err := tx.QueryRowContext(ctx, "SELECT sql FROM sqlite_master WHERE type = 'table' AND name = ?", table).Scan(&stmt); err != nil {
		return err
	}
	changed, err := transform(stmt)
	if err != nil {
		return err
	}
	tmp := table + "__rebuild"
	// Qayta qurilgan jadval nomi sqlite_master'da qöştirnoq bilan yoziladi (`CREATE TABLE "x" (`, RENAME TO natijasi) -
	// nom ham, qöştirnoqli nom ham tanilişi kerak, aks holda ikkinçi qayta quriş yiqilardi.
	open := strings.IndexByte(changed, '(')
	head := strings.Join(strings.Fields(changed[:max(open, 0)]), " ")
	if open < 0 || (head != "CREATE TABLE "+table && head != `CREATE TABLE "`+table+`"`) {
		return fmt.Errorf("CREATE TABLE operatori tanilmadi")
	}
	create := "CREATE TABLE " + tmp + " " + changed[open:]

	rows, err := tx.QueryContext(ctx, "SELECT sql FROM sqlite_master WHERE type = 'index' AND tbl_name = ? AND sql IS NOT NULL", table)
	if err != nil {
		return err
	}
	var indexes []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			rows.Close()
			return err
		}
		indexes = append(indexes, s)
	}
	rows.Close()

	for _, q := range []string{
		create,
		copySelect(ctx, tx, table, tmp, exprs),
		"DROP TABLE " + table,
		"ALTER TABLE " + tmp + " RENAME TO " + table,
	} {
		if q == "" {
			return fmt.Errorf("%s ustunlari öqilmadi", table)
		}
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	for _, idx := range indexes {
		if _, err := tx.ExecContext(ctx, idx); err != nil {
			return err
		}
	}
	return nil
}

// copySelect - qayta quriş uçun INSERT ... SELECT: exprs bös bölsa `SELECT *`, aks holda ustunma-ustun ("" - xato).
func copySelect(ctx context.Context, tx *sql.Tx, table, tmp string, exprs map[string]string) string {
	if len(exprs) == 0 {
		return "INSERT INTO " + tmp + " SELECT * FROM " + table
	}
	rows, err := tx.QueryContext(ctx, "SELECT name FROM pragma_table_info(?)", table)
	if err != nil {
		return ""
	}
	defer rows.Close()
	var cols, sel []string
	for rows.Next() {
		var n string
		if rows.Scan(&n) != nil {
			return ""
		}
		cols = append(cols, `"`+n+`"`)
		if e, ok := exprs[n]; ok {
			sel = append(sel, e)
		} else {
			sel = append(sel, `"`+n+`"`)
		}
	}
	if rows.Err() != nil || len(cols) == 0 {
		return ""
	}
	return "INSERT INTO " + tmp + " (" + strings.Join(cols, ", ") + ") SELECT " + strings.Join(sel, ", ") + " FROM " + table
}
