package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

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
		switch se.Code() {
		case sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY, sqlite3.SQLITE_CONSTRAINT_UNIQUE:
			return fmt.Errorf("%w: %v", storage.ErrDuplicate, se)
		case sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY:
			return &storage.RefError{}
		}
	}
	return &Error{Op: "sql", Err: err}
}

// explainFK — FK buzilganda (modernc xabari tafsilotsiz) qaysi maydon va qiymat aybdor ekanini
// PRAGMA foreign_key_list + mavjudlik so'rovi bilan aniqlaydi. vals: ustun nomi -> DB qiymati.
// FK xatosi bo'lmasa oddiy translateError.
func explainFK(ctx context.Context, conn execQuerier, table string, vals map[string]any, err error) error {
	out := translateError(err)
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
