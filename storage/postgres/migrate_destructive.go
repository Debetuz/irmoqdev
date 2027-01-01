package postgres

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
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
		_, defs := TableColumnDefs(stmt)
		have, err := tableColumns(ctx, tx, table)
		if err != nil {
			return nil, err
		}
		pk, err := primaryKeyColumns(ctx, tx, table)
		if err != nil {
			return nil, err
		}
		for _, c := range have {
			if defs[c.name] == "" {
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
			if !retyped(wantType, c.typ) {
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

type column struct{ name, typ string }

// tableColumns - jadvalning bazadagi ustunlari; jadval yöq bölsa böş.
func tableColumns(ctx context.Context, q rowQuerier, table string) ([]column, error) {
	rows, err := q.QueryContext(ctx, `SELECT a.attname, format_type(a.atttypid, a.atttypmod) FROM pg_attribute a
		WHERE a.attrelid = to_regclass($1) AND a.attnum > 0 AND NOT a.attisdropped ORDER BY a.attnum`, table)
	if err != nil {
		return nil, fmt.Errorf("migrate %s: %w", table, translateError(err))
	}
	defer rows.Close()
	var out []column
	for rows.Next() {
		var c column
		if err := rows.Scan(&c.name, &c.typ); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, translateError(rows.Err())
}

// retyped - buzuvçi rejim ustunni have turidan want turiga özgartiradi.
func retyped(want, have string) bool {
	nw := normPGType(want)
	base, _, _ := strings.Cut(nw, "(")
	return want != "" && pgKnownTypes[base] && nw != normPGType(have)
}

// widened - oddiy rejim ustunni kengaytiradi: VARCHAR(n) -> uzunroq VARCHAR(m).
func widened(want, have string) bool {
	w, ok := varcharLen(normPGType(want))
	if !ok {
		return false
	}
	h, ok := varcharLen(normPGType(have))
	return ok && h < w
}

// movesClass - hujjat ötkazilganda yoziladigan jadvallar turi, yoziş tartibida: registr, jurnal, maʼlumot registri,
// hisob-kitob registri (posting/post.go, document.Unpost); boşqa jadval - -1.
func movesClass(table string) int {
	return slices.IndexFunc([]string{"register_", "ledger_", "info_", "calc_"}, func(p string) bool { return strings.HasPrefix(table, p) })
}

// postingOrder - tables ötkaziş yozadigan tartibda: turlar movesClass böyiça, jurnallar jadval nomi, qolganlari sxemadagi nom
// böyiça.
func postingOrder(reg *metadata.SchemaRegistry, tables []string) []string {
	names := map[string]string{}
	if reg != nil {
		for n := range reg.Registers {
			names[RegisterTable(n)] = n
		}
		for n := range reg.InformationRegisters {
			names[InfoRegisterTable(n)] = n
		}
		for n := range reg.CalculationRegisters {
			names[CalcRegisterTable(n)] = n
		}
	}
	return slices.SortedFunc(slices.Values(tables), func(a, b string) int {
		return cmp.Or(cmp.Compare(movesClass(a), movesClass(b)), cmp.Compare(names[a], names[b]), cmp.Compare(a, b))
	})
}

// alteredMoves - ustunlari yoki ruxsat etilgan qiymatlari şu yangilanişda özgaradigan harakat jadvallari (movesClass): ular
// boşqalari bilan birga, oldindan qulflanadi (lockMoves). Şart migrateExistingColumns, migrateWidenVarchar, migrateDestructive va
// migrateEnumChecks niki bilan bir xil.
func alteredMoves(ctx context.Context, tx *sql.Tx, reg *metadata.SchemaRegistry, destructive bool) ([]string, error) {
	ddl, err := GenerateDDL(reg)
	if err != nil {
		return nil, fmt.Errorf("migrate: DDL generatsiyasi: %w", err)
	}
	var out []string
	for _, stmt := range ddl.CreateTables {
		table := wordAfter(stmt, "CREATE TABLE ")
		if movesClass(table) < 0 {
			continue
		}
		have, err := tableColumns(ctx, tx, table)
		if err != nil {
			return nil, err
		}
		if len(have) == 0 {
			continue // yangi jadval
		}
		_, defs := TableColumnDefs(stmt)
		known, altered := 0, false
		for _, c := range have {
			if defs[c.name] != "" {
				known++
			} else if destructive {
				altered = true
			}
			want := columnTypeOf(defs[c.name])
			altered = altered || widened(want, c.typ) || destructive && retyped(want, c.typ)
		}
		if !altered && known == len(defs) {
			diffs, err := enumCheckDiffs(ctx, tx, table, stmt)
			if err != nil {
				return nil, err
			}
			altered = len(diffs) > 0
		}
		if altered || known < len(defs) {
			out = append(out, table)
		}
	}
	return out, nil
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
			if _, ok := varcharLen(normPGType(wantType)); !ok {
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
			if !widened(wantType, have.String) {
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
