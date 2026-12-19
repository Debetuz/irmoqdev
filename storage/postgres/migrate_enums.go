package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/lib/pq"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// migrateEnumChecks - enum maydoni va hujjat holatlarining ruxsat etilgan qiymatlari özgarganda (tekşiruv H6,
// 2026-12-20) bazadagi bir ustunli CHECK çeklovi yangisiga almaştiriladi; avval migratsiya unga tegmasdi va yangi
// qiymat eski çeklov bilan rad etilardi. PostgreSQL çeklovni öz körinişida saqlaydi (`col = ANY (ARRAY['a'::...])`),
// şuning uçun qiymatlar literallardan olinadi. Olib taşlangan qiymat bazada uçrasa - aniq xato, hech narsa özgarmaydi.
func migrateEnumChecks(ctx context.Context, tx *sql.Tx, reg *metadata.SchemaRegistry) ([]MigrateChange, error) {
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
		want := storage.EnumChecks(stmt)
		if len(want) == 0 {
			continue
		}
		var exists bool
		if err := tx.QueryRowContext(ctx, "SELECT to_regclass($1) IS NOT NULL", table).Scan(&exists); err != nil {
			return nil, translateError(err)
		}
		if !exists {
			continue
		}
		for _, col := range sortedKeys2(want) {
			w := want[col]
			rows, err := tx.QueryContext(ctx, `SELECT c.conname, pg_get_constraintdef(c.oid)
				FROM pg_constraint c JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = c.conkey[1]
				WHERE c.conrelid = $1::regclass AND c.contype = 'c' AND array_length(c.conkey, 1) = 1 AND a.attname = $2`, table, w.Column)
			if err != nil {
				return nil, translateError(err)
			}
			type con struct{ name, def string }
			var cons []con
			for rows.Next() {
				var c con
				if err := rows.Scan(&c.name, &c.def); err != nil {
					rows.Close()
					return nil, err
				}
				cons = append(cons, c)
			}
			rows.Close()
			for _, c := range cons {
				have := storage.QuotedValues(c.def)
				if len(have) == 0 || storage.SameValues(have, w.Values) {
					continue
				}
				if removed := storage.RemovedValues(have, w.Values); len(removed) > 0 {
					var n int
					if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table+` WHERE `+w.Column+`::text = ANY($1)`, pq.Array(removed)).Scan(&n); err != nil {
						return nil, translateError(err)
					}
					if n > 0 {
						return nil, fmt.Errorf("migrate %s.%s: olib taşlangan qiymat (%s) %d ta yozuvda bor - avval şu yozuvlarni boşqa qiymatga özgartiring yoki qiymatni sxemaga qaytaring",
							table, w.Column, strings.Join(removed, ", "), n)
					}
				}
				for _, q := range []string{
					`ALTER TABLE ` + table + ` DROP CONSTRAINT "` + c.name + `"`,
					`ALTER TABLE ` + table + ` ADD CONSTRAINT "` + c.name + `" ` + w.Text,
				} {
					if _, err := tx.ExecContext(ctx, q); err != nil {
						return nil, fmt.Errorf("migrate %s.%s: ruxsat etilgan qiymatlar: %w", table, w.Column, translateError(err))
					}
				}
				changes = append(changes, MigrateChange{Table: table, Kind: MigrateEnumValues, Column: w.Column})
			}
		}
	}
	return changes, nil
}
