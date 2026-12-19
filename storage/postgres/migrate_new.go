package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Yangi jadvallar migratsiyasi (2026-10-02): sxemaga YANGI qo'shilgan har qanday obyekt (registr, ma'lumot registri, topshiriq,
// hisob-kitob registri, hisoblar rejasi, leder, jamlanma, audit jurnali, raqam hisoblagichi ...) uchun bazada jadval yo'q bo'lsa —
// GenerateDDL'dagi CREATE TABLE (+ FK + indeks) bajariladi. MAVJUD jadvallarga TEGILMAYDI (Catalog/Document'dan tashqari ularning
// o'zgarishi hamon qo'llab-quvvatlanmaydi — qarang MigrateSchema).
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
	for _, stmt := range ddl.AddForeignKeys {
		if fresh[wordAfter(stmt, "ALTER TABLE ")] {
			if _, err := tx.ExecContext(ctx, stmt); err != nil {
				return nil, fmt.Errorf("migrate: FK: %w", translateError(err))
			}
		}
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

// wordAfter — operator prefiksidan keyingi birinchi so'z (jadval nomi).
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

// indexTable — `CREATE INDEX <nom> ON <jadval> ...` -> jadval.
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
		def := addableColumnDef(defs[n])
		if _, err := tx.ExecContext(ctx, "ALTER TABLE "+table+" ADD COLUMN "+def); err != nil {
			return nil, fmt.Errorf("migrate %s.%s: %w", table, n, translateError(err))
		}
		if f := strings.Fields(def); len(f) > 1 && strings.EqualFold(f[1], "BOOLEAN") {
			if err := fillFalse(ctx, tx, table, n); err != nil {
				return nil, err
			}
		}
		changes = append(changes, MigrateChange{Table: table, Kind: MigrateAddColumn, Column: n})
	}
	return changes, nil
}

// StmtOnlyAdds — yangi CREATE TABLE ta'rifi eskisiga faqat QO'SHIMCHA qatorlar (ustun) qo'shadimi: eskining har bir
// qatori yangisida bor (vergul farqi e'tiborsiz). Konfigurator "Play" shu bilan xavfsiz o'zgarishni ajratadi.
func StmtOnlyAdds(oldStmt, newStmt string) bool {
	norm := func(s string) map[string]bool {
		m := map[string]bool{}
		for i, ln := range strings.Split(s, "\n") {
			if i == 0 {
				continue
			}
			// Enum qiymatlari röyxati soliştirilmaydi: uning özgarişini migratsiya qöllaydi (migrate_enums.go, H6).
			t := storage.NormalizeEnumChecks(strings.TrimSuffix(strings.TrimSpace(ln), ","))
			if t != "" && !strings.HasPrefix(t, ")") {
				m[t] = true
			}
		}
		return m
	}
	have := norm(newStmt)
	for t := range norm(oldStmt) {
		if !have[t] {
			return false
		}
	}
	return true
}
