package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
)

// migrateDecimalScale - maʼlumotnoma va hujjat maydonida decimal aniqligi özgarsa (tekşiruv H8, 2026-12-20) ustun
// `ALTER COLUMN TYPE NUMERIC(p,s)` bilan yangi turga keltiriladi; avval eski tur qolib, yangi qiymat jim
// yaxlitlanardi. Aniqlik kamaysa va qiymat yangi turga sig'masa (yaxlitlaş yoki taşib ketiş) - aniq xato, hech narsa
// özgarmaydi. Registr va boşqa jadvallar bu yerda emas (SQLite tengdoşi kabi).
func migrateDecimalScale(ctx context.Context, tx *sql.Tx, reg *metadata.SchemaRegistry) ([]MigrateChange, error) {
	ddl, err := GenerateDDL(reg)
	if err != nil {
		return nil, fmt.Errorf("migrate: DDL generatsiyasi: %w", err)
	}
	numRe := regexp.MustCompile(`(?i)^NUMERIC\((\d+),\s*(\d+)\)$`)
	var changes []MigrateChange
	for _, stmt := range ddl.CreateTables {
		table := wordAfter(stmt, "CREATE TABLE ")
		if !strings.HasPrefix(table, "catalog_") && !strings.HasPrefix(table, "document_") {
			continue
		}
		names, defs := TableColumnDefs(stmt)
		for _, n := range names {
			f := strings.Fields(defs[n])
			if len(f) < 2 {
				continue
			}
			m := numRe.FindStringSubmatch(f[1])
			if m == nil {
				continue
			}
			np, _ := strconv.Atoi(m[1])
			ns, _ := strconv.Atoi(m[2])
			var op, os sql.NullInt64
			err := tx.QueryRowContext(ctx, `SELECT numeric_precision, numeric_scale FROM information_schema.columns
				WHERE table_schema = current_schema() AND table_name = $1 AND column_name = $2 AND data_type = 'numeric'`, table, n).Scan(&op, &os)
			if err == sql.ErrNoRows {
				continue
			}
			if err != nil {
				return nil, translateError(err)
			}
			if !op.Valid || !os.Valid || (int(op.Int64) == np && int(os.Int64) == ns) {
				continue
			}
			oldType := fmt.Sprintf("NUMERIC(%d,%d)", op.Int64, os.Int64)
			newType := fmt.Sprintf("NUMERIC(%d,%d)", np, ns)
			if ns < int(os.Int64) || np-ns < int(op.Int64-os.Int64) {
				var bad int
				var sample sql.NullString
				q := fmt.Sprintf(`SELECT COUNT(*), MIN(%[1]s::text) FROM %[2]s WHERE %[1]s IS NOT NULL AND (%[1]s <> round(%[1]s, %[3]d) OR abs(trunc(%[1]s)) >= 10::numeric ^ %[4]d)`,
					n, table, ns, np-ns)
				if err := tx.QueryRowContext(ctx, q).Scan(&bad, &sample); err != nil {
					return nil, translateError(err)
				}
				if bad > 0 {
					return nil, fmt.Errorf("migrate %s.%s: aniqlik %s -> %s - %d ta qiymat yangi turga sig'maydi (masalan %s), ular yaxlitlanib yoki kesilib qolardi. Avval şu qiymatlarni tuzating yoki aniqlikni kamaytirmang",
						table, n, oldType, newType, bad, sample.String)
				}
			}
			if _, err := tx.ExecContext(ctx, fmt.Sprintf(`ALTER TABLE %s ALTER COLUMN %s TYPE %s`, table, n, newType)); err != nil {
				return nil, fmt.Errorf("migrate %s.%s: decimal aniqligi: %w", table, n, translateError(err))
			}
			changes = append(changes, MigrateChange{Table: table, Kind: MigrateRetypeColumn, Column: n, From: oldType, To: newType})
		}
	}
	return changes, nil
}
