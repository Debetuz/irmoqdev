package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"

	msqlite "modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/Debetuz/irmoqdev/storage"
)

// Error — neytral turlarga (ErrDuplicate/ErrNotFound/...) to'g'ri kelmaydigan
// SQLite xatosi uchun o'ram — `storage/postgres`dagi Error bilan bir xil
// vazifa (xom drayver xatosi chaqiruvchiga berilmaydi, lekin errors.Unwrap
// orqali sabab saqlanadi).
type Error struct {
	Op  string
	Err error
}

func (e *Error) Is(target error) bool { return target == storage.ErrDriver && e.Op == opSQL }

const opSQL = "sql"

// funcErrors - decfuncs.go funksiyalarining öz xatolari: modernc ularni "SQL logic error: ... (1)" içiga öraydi.
var funcErrors = []string{errTextDivZero, errTextOverflow, errTextNumeric, storage.ErrTextManyRows}

const (
	errTextDivZero  = "nolga bo'lish"
	errTextOverflow = "butun son to'lib ketdi"
	errTextNumeric  = "son juda katta - ustunga yoki hisob natijasiga sig'maydi" // storage/postgres/errors.go bilan bir xil
)

func (e *Error) Error() string { return fmt.Sprintf("sqlite: %s: %v", e.Op, e.Err) }
func (e *Error) Unwrap() error { return e.Err }

// translateError — SQLite'ning KENGAYTIRILGAN xato kodlarini neytral
// storage turlariga o'giradi. Kodlar prototipda tasdiqlangan (2026-09-14,
// modernc.org/sqlite v1.46.1): PRIMARY KEY buzilishi — 1555, UNIQUE — 2067,
// FOREIGN KEY — 787. Postgres backend bilan bir xil xaritalash: unique
// buzilishi -> ErrDuplicate, FK buzilishi -> ErrNotFound (bog'langan yozuv
// yo'q yoki hali unga tayangan yozuv bor).
func translateError(err error) error {
	if err == nil {
		return nil
	}
	var se *msqlite.Error
	if errors.As(err, &se) {
		// Band baza: asosiy kod pastki baytda (kengaytirilgan turlari ham - SQLITE_BUSY_SNAPSHOT va b.).
		if c := se.Code() & 0xff; c == sqlite3.SQLITE_BUSY || c == sqlite3.SQLITE_LOCKED {
			return fmt.Errorf("%w: %w", storage.ErrBusy, &Error{Op: opSQL, Err: err})
		}
		switch se.Code() {
		case sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY:
			return fmt.Errorf("%w: %v", storage.ErrDuplicate, se)
		case sqlite3.SQLITE_CONSTRAINT_UNIQUE:
			table, cols := uniqueColumns(se.Error())
			return &storage.UniqueError{Table: table, Columns: cols, Err: se}
		case sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY:
			return &storage.RefError{}
		case sqlite3.SQLITE_CONSTRAINT_NOTNULL:
			// "NOT NULL constraint failed: jadval.ustun (1299)"
			if m := notNullFailedRe.FindStringSubmatch(se.Error()); m != nil {
				return &storage.NotNullError{Table: m[1], Column: m[2], Err: &Error{Op: opSQL, Err: err}}
			}
		case sqlite3.SQLITE_CONSTRAINT_CHECK:
			return &storage.ValueError{Msg: "qiymat ruxsat etilganlar ichida emas", Err: se}
		case sqlite3.SQLITE_ERROR:
			if strings.Contains(se.Error(), "integer overflow") { // SQLite'ning öz SUM'i
				return &storage.ValueError{Msg: errTextOverflow, Err: se}
			}
			for _, text := range funcErrors {
				if strings.Contains(se.Error(), text) {
					return &storage.ValueError{Msg: text, Err: se}
				}
			}
		}
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, sql.ErrNoRows) {
		return &Error{Op: "so'rov", Err: err} // baza nosozligi emas
	}
	return &Error{Op: opSQL, Err: err}
}

var notNullFailedRe = regexp.MustCompile(`NOT NULL constraint failed: ([^\s.]+)\.([^\s.]+)`)

// explainFK — FK buzilganda (modernc xabari tafsilotsiz) qaysi maydon va qiymat aybdor ekanini
// PRAGMA foreign_key_list + mavjudlik so'rovi bilan aniqlaydi. vals: ustun nomi -> DB qiymati.
// FK xatosi bo'lmasa oddiy translateError.
func explainFK(ctx context.Context, conn execQuerier, table string, vals map[string]any, err error) error {
	out := translateError(err)
	var ue *storage.UniqueError
	if errors.As(out, &ue) {
		explainUnique(ctx, conn, ue, vals)
		return ue
	}
	var re *storage.RefError
	if !errors.As(out, &re) {
		return out
	}
	rows, qerr := conn.QueryContext(ctx, "PRAGMA foreign_key_list("+table+")")
	if qerr != nil {
		return out
	}
	type fk struct{ from, refTable, to string }
	var fks []fk
	for rows.Next() {
		var id, seq int
		var refTable, from, to, onUpd, onDel, match sql.NullString
		if rows.Scan(&id, &seq, &refTable, &from, &to, &onUpd, &onDel, &match) == nil {
			fks = append(fks, fk{from.String, refTable.String, to.String})
		}
	}
	_ = rows.Close()
	for _, f := range fks {
		v, ok := vals[f.from]
		if !ok || v == nil {
			continue
		}
		var one int
		e := conn.QueryRowContext(ctx, fmt.Sprintf("SELECT 1 FROM %s WHERE %s = ?", f.refTable, f.to), v).Scan(&one)
		if errors.Is(e, sql.ErrNoRows) {
			return &storage.RefError{Table: table, Column: f.from, Value: fmt.Sprint(v), RefTable: f.refTable}
		}
	}
	return out
}

// uniqueColumns — "UNIQUE constraint failed: jadval.a, jadval.b (2067)" xabaridan jadval va ustunlar.
func uniqueColumns(msg string) (string, []string) {
	const mark = "UNIQUE constraint failed: "
	i := strings.Index(msg, mark)
	if i < 0 {
		return "", nil
	}
	rest := msg[i+len(mark):]
	if j := strings.Index(rest, " ("); j >= 0 {
		rest = rest[:j]
	}
	table := ""
	var cols []string
	for _, part := range strings.Split(rest, ",") {
		part = strings.TrimSpace(part)
		if k := strings.LastIndex(part, "."); k >= 0 {
			table, part = part[:k], part[k+1:]
		}
		cols = append(cols, part)
	}
	return table, cols
}

// explainUnique — noyoblik sxemadagi `indexes:` dan kelganmi (uq_ indeksi) va qaysi qiymatlar bilan.
func explainUnique(ctx context.Context, conn execQuerier, ue *storage.UniqueError, vals map[string]any) {
	rows, err := conn.QueryContext(ctx, "SELECT name FROM sqlite_master WHERE type = 'index' AND tbl_name = ? AND substr(name,1,3) = ?", ue.Table, storage.IndexPrefixUnique)
	if err != nil {
		return
	}
	var names []string
	for rows.Next() {
		var n string
		if rows.Scan(&n) == nil {
			names = append(names, n)
		}
	}
	_ = rows.Close()
	for _, n := range names {
		info, err := conn.QueryContext(ctx, "SELECT name FROM pragma_index_info(?) ORDER BY seqno", n)
		if err != nil {
			continue
		}
		var cols []string
		for info.Next() {
			var c string
			if info.Scan(&c) == nil {
				cols = append(cols, c)
			}
		}
		_ = info.Close()
		if strings.Join(cols, ",") == strings.Join(ue.Columns, ",") {
			ue.Declared = true
			for _, c := range ue.Columns {
				if v, ok := vals[c]; ok {
					ue.Values = append(ue.Values, fmt.Sprintf("«%v»", v))
				}
			}
			return
		}
	}
}
