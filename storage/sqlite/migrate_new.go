package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Yangi jadvallar migratsiyasi (2026-10-02) — postgres/migrate_new.go bilan bir xil qoida (FK inline, shuning uchun alohida bosqich yo'q).
func migrateNewTables(ctx context.Context, tx *sql.Tx, reg *metadata.SchemaRegistry) ([]MigrateChange, error) {
	ddl, err := GenerateDDL(reg)
	if err != nil {
		return nil, fmt.Errorf("migrate: DDL generatsiyasi: %w", err)
	}
	var changes []MigrateChange
	fresh := map[string]bool{}
	for _, stmt := range ddl.CreateTables {
		table := wordAfter(stmt, "CREATE TABLE ")
		if table == "" {
			continue
		}
		exists, err := tableExists(ctx, tx, table)
		if err != nil {
			return nil, fmt.Errorf("migrate %s: %w", table, err)
		}
		if exists {
			cols, err := migrateExistingColumns(ctx, tx, table, stmt)
			if err != nil {
				return nil, err
			}
			changes = append(changes, cols...)
			continue
		}
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return nil, fmt.Errorf("migrate %s: create: %w", table, translateError(err))
		}
		fresh[table] = true
		changes = append(changes, MigrateChange{Table: table, Kind: MigrateCreateTable})
	}
	for _, stmt := range ddl.CreateIndexes {
		if fresh[indexTable(stmt)] {
			if _, err := tx.ExecContext(ctx, stmt); err != nil {
				return nil, fmt.Errorf("migrate: indeks: %w", translateError(err))
			}
		}
	}
	return changes, nil
}

func wordAfter(stmt, prefix string) string {
	s := strings.TrimSpace(stmt)
	if !strings.HasPrefix(s, prefix) {
		return ""
	}
	s = strings.TrimSpace(s[len(prefix):])
	if i := strings.IndexAny(s, " \t\r\n("); i >= 0 {
		s = s[:i]
	}
	return s
}

func indexTable(stmt string) string {
	i := strings.Index(stmt, " ON ")
	if i < 0 || !strings.HasPrefix(strings.TrimSpace(stmt), "CREATE INDEX") {
		return ""
	}
	rest := strings.TrimSpace(stmt[i+4:])
	if j := strings.IndexAny(rest, " \t\r\n("); j >= 0 {
		rest = rest[:j]
	}
	return rest
}

// TableColumnDefs — CREATE TABLE operatoridagi ustun ta'riflari (generator har ustunni alohida qatorga yozadi);
// jadval darajasidagi cheklovlar (PRIMARY KEY, FOREIGN KEY, ...) o'tkazib yuboriladi.
func TableColumnDefs(stmt string) (names []string, defs map[string]string) {
	defs = map[string]string{}
	lines := strings.Split(stmt, "\n")
	for i, ln := range lines {
		if i == 0 {
			continue
		}
		t := strings.TrimSpace(ln)
		if t == "" || strings.HasPrefix(t, ")") {
			continue
		}
		if isTableConstraintLine(t) {
			continue
		}
		t = strings.TrimSuffix(t, ",")
		name := t
		if j := strings.IndexByte(t, ' '); j > 0 {
			name = t[:j]
		}
		names = append(names, name)
		defs[name] = t
	}
	return
}

// isTableConstraintLine - qator jadval darajasidagi çeklovmi (PRIMARY KEY, FOREIGN KEY, CONSTRAINT, UNIQUE, CHECK).
// Solishtiriş BIRINÇI SÖZ böyiça: prefiks böyiça solishtirilganda `check_number`, `checked`, `unique_code` kabi
// ustunlar çeklov deb öqilib, migratsiyaga körinmay qolardi (buzuvçi rejimda maʼlumoti bilan öçirilardi).
// Bu sözlarning özi ustun nomi böla olmaydi (metadata sqlReservedWords).
func isTableConstraintLine(t string) bool {
	word := t
	if j := strings.IndexAny(t, " \t("); j >= 0 {
		word = t[:j]
	}
	switch strings.ToUpper(word) {
	case "PRIMARY", "FOREIGN", "CONSTRAINT", "UNIQUE", "CHECK":
		return true
	}
	return false
}

// addableColumnDef — mavjud qatorlar uchun ustun NULL bo'lishi kerak: DEFAULT'siz NOT NULL olib tashlanadi.
func addableColumnDef(def string) string {
	if !strings.Contains(strings.ToUpper(def), " DEFAULT ") {
		def = strings.Replace(def, " NOT NULL", "", 1)
	}
	return def
}

// withoutUnique - ustun taʼrifidan UNIQUE kalit sözini olib taşlaydi (bor edimi - ikkinçi qiymat).
func withoutUnique(def string) (string, bool) {
	f := strings.Fields(def)
	out := f[:0]
	found := false
	for _, w := range f {
		if strings.EqualFold(w, "UNIQUE") {
			found = true
			continue
		}
		out = append(out, w)
	}
	if !found {
		return def, false
	}
	return strings.Join(out, " "), true
}

// migrateExistingColumns — jadval allaqachon bor: sxemada yangi qo'shilgan ustunlar ALTER TABLE ADD COLUMN bilan qo'shiladi
// (nullable; FK cheklovi qo'shilmaydi). Mavjud ustunga TEGILMAYDI.
func migrateExistingColumns(ctx context.Context, tx *sql.Tx, table, stmt string) ([]MigrateChange, error) {
	names, defs := TableColumnDefs(stmt)
	var changes []MigrateChange
	for _, n := range names {
		ok, err := columnExists(ctx, tx, table, n)
		if err != nil {
			return nil, fmt.Errorf("migrate %s: %w", table, err)
		}
		if ok {
			continue
		}
		def, unique := withoutUnique(addableColumnDef(defs[n]))
		if _, err := tx.ExecContext(ctx, "ALTER TABLE "+table+" ADD COLUMN "+def); err != nil {
			return nil, fmt.Errorf("migrate %s.%s: %w", table, n, translateError(err))
		}
		// SQLite mavjud jadvalga UNIQUE ustun qöşmaydi ("Cannot add a UNIQUE column"; tekşiruv H4: hujjatga keyin
		// `numbering:` qöşilsa dastur oçilmasdi) - noyoblik alohida indeks bilan. Eski qatorlar NULL - SQLite noyob
		// indeksida bir neçta NULL ruxsat, ya'ni eski hujjatlar raqamsiz qoladi.
		if unique {
			if _, err := tx.ExecContext(ctx, `CREATE UNIQUE INDEX IF NOT EXISTS "uq_`+table+`_`+n+`" ON `+table+` (`+n+`)`); err != nil {
				return nil, fmt.Errorf("migrate %s.%s: noyob indeks: %w", table, n, translateError(err))
			}
		}
		if isBoolColumnDef(def) {
			if err := fillFalse(ctx, tx, table, n); err != nil {
				return nil, err
			}
		}
		changes = append(changes, MigrateChange{Table: table, Kind: MigrateAddColumn, Column: n})
	}
	return changes, nil
}

// isBoolColumnDef - ustun taʼrifi (nomidan keyingi qism) bool turidami.
func isBoolColumnDef(def string) bool {
	f := strings.Fields(def)
	return len(f) > 1 && strings.EqualFold(f[1], "BOOLEAN")
}
