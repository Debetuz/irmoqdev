package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Sxemadan olib taşlangan maydon ustuni (2026-12-19) - sqlite/migrate_orphans.go bilan bir xil qoida. Buzuvçi
// rejimsiz migratsiya ustunni maʼlumoti bilan saqlaydi, lekin NOT NULL bölib qolsa yangi yozuv uni körsatmagani
// uçun rad etiladi. Şuning uçun sxemada yöq, NOT NULL, DEFAULT'siz va kalitga kirmaydigan ustunning NOT NULL'i
// `ALTER COLUMN ... DROP NOT NULL` bilan olib taşlanadi (maʼlumotga tegmaydi).
//
// Sxemada bor, lekin endi ixtiyoriy maydon ustuni ham şunday (2026-12-26): avval eski bazada NOT NULL qolib, maydonni böş
// qoldirgan foydalanuvçi xato olardi. Farq ikkita: bunda DEFAULT'li ustun ham bösatiladi va faqat maʼlumotnoma, hujjat
// va tabel qismlari köriladi (registr tuzilmasi migratsiya qamrovidan taşqarida). Teskari yönaliş (ixtiyoriydan
// majburiyga) bazani özgartirmaydi: eski böş qiymatlar bor, majburiylikni dastur tekşiradi.

type rowQuerier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// staleNotNull - bazada ortiqça qolgan NOT NULL ustunlar, kalitga kiruvçilarsiz: MigrateRelaxColumn - sxemada yöq va
// DEFAULT'siz, MigrateOptionalColumn - sxemada ixtiyoriy. Yöq jadval heç narsa bermaydi (to_regclass - NULL).
func staleNotNull(ctx context.Context, q rowQuerier, reg *metadata.SchemaRegistry) ([]MigrateChange, error) {
	ddl, err := GenerateDDL(reg)
	if err != nil {
		return nil, fmt.Errorf("migrate: DDL generatsiyasi: %w", err)
	}
	fields := fieldTables(reg)
	var out []MigrateChange
	for _, stmt := range ddl.CreateTables {
		table := wordAfter(stmt, "CREATE TABLE ")
		if table == "" {
			continue
		}
		_, want := TableColumnDefs(stmt)
		rows, err := q.QueryContext(ctx, `SELECT a.attname, a.atthasdef FROM pg_attribute a
			WHERE a.attrelid = to_regclass($1) AND a.attnum > 0 AND NOT a.attisdropped
			  AND a.attnotnull
			  AND NOT EXISTS (SELECT 1 FROM pg_index i WHERE i.indrelid = a.attrelid AND i.indisprimary AND a.attnum = ANY(i.indkey))
			ORDER BY a.attnum`, table)
		if err != nil {
			return nil, fmt.Errorf("migrate %s: %w", table, translateError(err))
		}
		for rows.Next() {
			var n string
			var hasDefault bool
			if err := rows.Scan(&n, &hasDefault); err != nil {
				rows.Close()
				return nil, err
			}
			def, ok := want[n]
			switch {
			case !ok && !hasDefault:
				out = append(out, MigrateChange{Table: table, Kind: MigrateRelaxColumn, Column: n})
			case ok && fields[table] && !notNullRe.MatchString(def):
				out = append(out, MigrateChange{Table: table, Kind: MigrateOptionalColumn, Column: n})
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

// notNullRe - ustun taʼrifidagi NOT NULL (generator CHECK içida NOT NULL yozmaydi).
var notNullRe = regexp.MustCompile(`(?i)\bNOT\s+NULL\b`)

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

// relaxable - staleNotNull topgan ustunlardan NOT NULL'i olinadiganlari. optionalOnly - faqat ixtiyoriy maydonlar (buzuvçi rejim:
// sxemada yöq ustunlarni migrateDestructive öçiradi).
func relaxable(stale []MigrateChange, optionalOnly bool) []MigrateChange {
	var out []MigrateChange
	for _, c := range stale {
		if !optionalOnly || c.Kind == MigrateOptionalColumn {
			out = append(out, c)
		}
	}
	return out
}

// relaxStale - ustunlardan NOT NULL'ni oladi (harakat jadvallari bundan oldin lockMoves bilan qulflangan böladi).
func relaxStale(ctx context.Context, tx *sql.Tx, stale []MigrateChange) ([]MigrateChange, error) {
	for _, c := range stale {
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s DROP NOT NULL", c.Table, c.Column)); err != nil {
			return nil, fmt.Errorf("migrate %s.%s: %w", c.Table, c.Column, translateError(err))
		}
	}
	return stale, nil
}

// RelaxOptionalColumns - sqlite.Engine.RelaxOptionalColumns bilan bir xil: server oçilişida ixtiyoriy maydonlarda qolgan
// eski NOT NULL olinadi. Keraksiz bölsa jadvallar qulflanmaydi (avval oddiy öqiş).
func (e *Engine) RelaxOptionalColumns(ctx context.Context, reg *metadata.SchemaRegistry, before func() error) ([]string, error) {
	stale, err := staleNotNull(ctx, e.db, reg)
	if err != nil {
		return nil, err
	}
	if len(relaxable(stale, true)) == 0 {
		return nil, nil
	}
	if before != nil {
		if err := before(); err != nil {
			return nil, err
		}
	}
	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, translateError(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "SET LOCAL lock_timeout = '15s'"); err != nil {
		return nil, translateError(err)
	}
	if stale, err = staleNotNull(ctx, tx, reg); err != nil {
		return nil, err
	}
	stale = relaxable(stale, true)
	tables := make([]string, len(stale))
	for i, c := range stale {
		tables[i] = c.Table
	}
	if _, err := lockMoves(ctx, tx, reg, nil, tables); err != nil {
		return nil, err
	}
	changes, err := relaxStale(ctx, tx, stale)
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
