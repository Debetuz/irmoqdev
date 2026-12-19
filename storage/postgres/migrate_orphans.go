package postgres

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Sxemadan olib taşlangan maydon ustuni (2026-12-19) - sqlite/migrate_orphans.go bilan bir xil qoida. Buzuvçi
// rejimsiz migratsiya ustunni maʼlumoti bilan saqlaydi, lekin NOT NULL bölib qolsa yangi yozuv uni körsatmagani
// uçun rad etiladi. Şuning uçun sxemada yöq, NOT NULL, DEFAULT'siz va kalitga kirmaydigan ustunning NOT NULL'i
// `ALTER COLUMN ... DROP NOT NULL` bilan olib taşlanadi (maʼlumotga tegmaydi).
func migrateOrphanColumns(ctx context.Context, tx *sql.Tx, reg *metadata.SchemaRegistry) ([]MigrateChange, error) {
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
		names, _ := TableColumnDefs(stmt)
		want := map[string]bool{}
		for _, n := range names {
			want[n] = true
		}
		rows, err := tx.QueryContext(ctx, `SELECT a.attname FROM pg_attribute a
			WHERE a.attrelid = to_regclass($1) AND a.attnum > 0 AND NOT a.attisdropped
			  AND a.attnotnull AND NOT a.atthasdef
			  AND NOT EXISTS (SELECT 1 FROM pg_index i WHERE i.indrelid = a.attrelid AND i.indisprimary AND a.attnum = ANY(i.indkey))
			ORDER BY a.attnum`, table)
		if err != nil {
			return nil, fmt.Errorf("migrate %s: %w", table, translateError(err))
		}
		var cols []string
		for rows.Next() {
			var n string
			if err := rows.Scan(&n); err != nil {
				rows.Close()
				return nil, err
			}
			if !want[n] {
				cols = append(cols, n)
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
		for _, c := range cols {
			if _, err := tx.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s DROP NOT NULL", table, c)); err != nil {
				return nil, fmt.Errorf("migrate %s.%s: %w", table, c, translateError(err))
			}
			changes = append(changes, MigrateChange{Table: table, Kind: MigrateRelaxColumn, Column: c})
		}
	}
	return changes, nil
}
