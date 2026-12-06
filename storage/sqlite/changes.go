package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// O'zgarishlar jurnali (almashuv rejalari), qarang storage/changes.go.

const changesDDL = "CREATE TABLE IF NOT EXISTS " + storage.ChangesTable + " (seq INTEGER PRIMARY KEY AUTOINCREMENT, kind TEXT NOT NULL, " +
	"object TEXT NOT NULL, object_id TEXT NOT NULL, origin TEXT NOT NULL DEFAULT '', at TEXT NOT NULL)"

// ensureChanges — jadval bir marta, tranzaksiyadan tashqarida (ensureVersions sababi bilan).
func (e *Engine) ensureChanges(ctx context.Context) error {
	e.chgOnce.Do(func() {
		if _, err := e.db.ExecContext(ctx, changesDDL); err != nil {
			e.chgErr = fmt.Errorf("sqlite: %s yaratilmadi: %w", storage.ChangesTable, translateError(err))
		}
	})
	return e.chgErr
}

// logChange — Commit'dan oldin shu tranzaksiyada (SQLite'da yozuvchi bitta - seq tartibi Commit tartibi).
func (e *Engine) logChange(ctx context.Context, conn execQuerier, sp *storage.HistorySpec, id, origin string) error {
	if _, err := conn.ExecContext(ctx, "INSERT INTO "+storage.ChangesTable+" (kind, object, object_id, origin, at) VALUES (?, ?, ?, ?, ?)",
		sp.Kind, sp.Object, id, origin, formatTime(time.Now())); err != nil {
		return fmt.Errorf("sqlite: o'zgarish jurnalga yozilmadi (%s %s): %w", sp.Object, id, translateError(err))
	}
	return nil
}

// ChangesAfter — storage.ChangeLog.
func (e *Engine) ChangesAfter(ctx context.Context, after int64, limit int) ([]storage.Change, error) {
	if err := e.ensureChanges(ctx); err != nil {
		return nil, err
	}
	rows, err := e.db.QueryContext(ctx, "SELECT seq, kind, object, object_id, origin, at FROM "+storage.ChangesTable+" WHERE seq > ? ORDER BY seq LIMIT ?", after, limit)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	var out []storage.Change
	for rows.Next() {
		var c storage.Change
		var at string
		if err := rows.Scan(&c.Seq, &c.Kind, &c.Object, &c.ObjectID, &c.Origin, &at); err != nil {
			return nil, translateError(err)
		}
		if t, err := time.Parse(time.RFC3339Nano, at); err == nil {
			c.At = t.UTC()
		}
		out = append(out, c)
	}
	return out, translateError(rows.Err())
}

// MaxChangeSeq — storage.ChangeLog. AUTOINCREMENT tufayli tozalangandan keyin ham raqam qaytmaydi.
func (e *Engine) MaxChangeSeq(ctx context.Context) (int64, error) {
	if err := e.ensureChanges(ctx); err != nil {
		return 0, err
	}
	var n sql.NullInt64
	if err := e.db.QueryRowContext(ctx, "SELECT seq FROM sqlite_sequence WHERE name = ?", storage.ChangesTable).Scan(&n); err != nil && err != sql.ErrNoRows {
		return 0, translateError(err)
	}
	return n.Int64, nil
}

// PurgeChanges — storage.ChangeLog.
func (e *Engine) PurgeChanges(ctx context.Context, upto int64) error {
	if err := e.ensureChanges(ctx); err != nil {
		return err
	}
	_, err := e.db.ExecContext(ctx, "DELETE FROM "+storage.ChangesTable+" WHERE seq <= ?", upto)
	return translateError(err)
}
