package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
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
		pk, err := primaryKeyColumns(ctx, tx, table)
		if err != nil {
			return nil, err
		}
		for _, c := range have {
			if !want[c.name] {
				// Kalit ustuni jim öçirilmaydi (tekşiruv M12): PostgreSQL DROP COLUMN kalitni ham olib taşlaydi va
				// jadval noyobliksiz qoladi (maʼlumot registrida ölçovni olib taşlaş).
				if pk[c.name] {
					return nil, fmt.Errorf("migrate %s: %s - kalit (PRIMARY KEY) ustuni, uni öçirib bölmaydi: ölçovni olib taşlaş uçun yangi registr yarating va maʼlumotni köçiring", table, c.name)
				}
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

// primaryKeyColumns - jadval kaliti (PRIMARY KEY) ustunlari.
func primaryKeyColumns(ctx context.Context, tx *sql.Tx, table string) (map[string]bool, error) {
	rows, err := tx.QueryContext(ctx, `SELECT a.attname FROM pg_index i JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = ANY(i.indkey)
		WHERE i.indrelid = to_regclass($1) AND i.indisprimary`, table)
	if err != nil {
		return nil, fmt.Errorf("migrate %s: kalit: %w", table, translateError(err))
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out[n] = true
	}
	return out, rows.Err()
}

// migrateWidenVarchar - buzuvçi bölmagan rejimda VARCHAR(n) ustunni sxemadagi uzunroq VARCHAR(m) ga kengaytiradi
// (tekşiruv M12, 2026-12-20): string `length` oşirilsa yoki enum'ga uzunroq qiymat qöşilsa, avval ustun eski
// uzunlikda qolib, yangi qiymat "value too long" bilan rad etilardi. Qisqartiriş - faqat buzuvçi rejimda.
func migrateWidenVarchar(ctx context.Context, tx *sql.Tx, reg *metadata.SchemaRegistry) ([]MigrateChange, error) {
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
		names, defs := TableColumnDefs(stmt)
		for _, n := range names {
			wantType := columnTypeOf(defs[n])
			want, ok := varcharLen(normPGType(wantType))
			if !ok {
				continue
			}
			var have sql.NullString
			if err := tx.QueryRowContext(ctx, `SELECT format_type(a.atttypid, a.atttypmod) FROM pg_attribute a
				WHERE a.attrelid = to_regclass($1) AND a.attname = $2 AND a.attnum > 0 AND NOT a.attisdropped`, table, n).Scan(&have); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					continue
				}
				return nil, fmt.Errorf("migrate %s.%s: %w", table, n, translateError(err))
			}
			cur, ok := varcharLen(normPGType(have.String))
			if !ok || cur >= want {
				continue
			}
			if _, err := tx.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s TYPE %s;", table, n, wantType)); err != nil {
				return nil, fmt.Errorf("migrate %s.%s: kengaytiriş: %w", table, n, translateError(err))
			}
			changes = append(changes, MigrateChange{Table: table, Kind: MigrateRetypeColumn, Column: n, From: have.String, To: wantType})
		}
	}
	return changes, nil
}

// varcharLen - "charactervarying(20)" -> 20.
func varcharLen(t string) (int, bool) {
	if !strings.HasPrefix(t, "charactervarying(") || !strings.HasSuffix(t, ")") {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(t, "charactervarying("), ")"))
	return n, err == nil
}
