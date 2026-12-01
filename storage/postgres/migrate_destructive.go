package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Buzuvchi migratsiya (2026-10-08, FAQAT aniq so'ralganda): sxemada yo'q ustunlarni O'CHIRADI (ma'lumoti bilan)
// va turi o'zgargan ustunlarni `ALTER COLUMN TYPE ... USING` bilan o'zgartiradi. Barcha jadvallar (GenerateDDL'dagi)
// ko'rib chiqiladi; sxemadan tashqari jadvallarga (irmoq_*) tegilmaydi. Xato (masalan qiymat yangi turga o'tmaydi) —
// butun tranzaksiya bekor qilinadi.

var typeStop = []string{" NOT NULL", " NULL", " DEFAULT", " CHECK", " REFERENCES", " PRIMARY", " UNIQUE", " GENERATED"}

// columnTypeOf — ustun ta'rifidagi tur qismi ("quantity NUMERIC(18,3) NOT NULL ..." -> "NUMERIC(18,3)").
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

var pgTypeAlias = map[string]string{"varchar": "charactervarying", "timestamptz": "timestampwithtimezone", "int": "integer", "int4": "integer", "int8": "bigint", "bool": "boolean"}

// normPGType — turni format_type() ko'rinishi bilan solishtirish uchun keltiradi (kichik harf, bo'shliqsiz, taxalluslar).
func normPGType(t string) string {
	t = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(t), " ", ""))
	base, rest := t, ""
	if i := strings.IndexByte(t, '('); i >= 0 {
		base, rest = t[:i], t[i:]
	}
	if a, ok := pgTypeAlias[base]; ok {
		base = a
	}
	return base + rest
}

var pgKnownTypes = map[string]bool{"charactervarying": true, "text": true, "bigint": true, "integer": true, "numeric": true, "boolean": true, "timestampwithtimezone": true, "uuid": true, "jsonb": true}

func migrateDestructive(ctx context.Context, tx *sql.Tx, reg *metadata.SchemaRegistry) ([]MigrateChange, error) {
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
		rows, err := tx.QueryContext(ctx, `SELECT a.attname, format_type(a.atttypid, a.atttypmod) FROM pg_attribute a
			WHERE a.attrelid = to_regclass($1) AND a.attnum > 0 AND NOT a.attisdropped ORDER BY a.attnum`, table)
		if err != nil {
			return nil, fmt.Errorf("migrate %s: %w", table, translateError(err))
		}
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
				changes = append(changes, MigrateChange{Table: table, Kind: MigrateDropColumn, Column: c.name})
				continue
			}
			wantType := columnTypeOf(defs[c.name])
			nw := normPGType(wantType)
			base := nw
			if i := strings.IndexByte(nw, '('); i >= 0 {
				base = nw[:i]
			}
			if wantType == "" || !pgKnownTypes[base] || nw == normPGType(c.typ) {
				continue
			}
			alter := fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s TYPE %s USING %s::%s;", table, c.name, wantType, c.name, wantType)
			if _, err := tx.ExecContext(ctx, alter); err != nil {
				return nil, fmt.Errorf("migrate %s.%s: tur %s -> %s: %w", table, c.name, c.typ, wantType, translateError(err))
			}
			changes = append(changes, MigrateChange{Table: table, Kind: MigrateRetypeColumn, Column: c.name, From: c.typ, To: wantType})
		}
	}
	return changes, nil
}
