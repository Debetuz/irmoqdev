package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// O'zgarishlar jurnali (almashuv rejalari), qarang storage/changes.go.

const changesDDL = "CREATE TABLE IF NOT EXISTS " + storage.ChangesTable + " (seq BIGSERIAL PRIMARY KEY, kind TEXT NOT NULL, " +
	"object TEXT NOT NULL, object_id TEXT NOT NULL, origin TEXT NOT NULL DEFAULT '', at TIMESTAMPTZ NOT NULL)"

// changesLockKey — o'zgarish yozuvchilarini Commit'gacha ketma-ketlashtiruvchi maslahat qulfi: aks holda
// kechroq Commit qilingan kichik seq eksport chegarasidan keyin paydo bo'lib, tugunga hech qachon yetmasdi.
const changesLockKey = 7262871001

func (e *Engine) ensureChanges(ctx context.Context) error {
	if err := e.createLazy(ctx, &e.changesTable, "to_regclass('"+storage.ChangesTable+"') IS NOT NULL", changesDDL); err != nil {
		return fmt.Errorf("postgres: %s yaratilmadi: %w", storage.ChangesTable, err)
	}
	return nil
}

func (e *Engine) logChange(ctx context.Context, conn execQuerier, sp *storage.HistorySpec, id, origin string) error {
	if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", int64(changesLockKey)); err != nil {
		return fmt.Errorf("postgres: o'zgarishlar jurnali qulfi: %w", translateError(err))
	}
	if _, err := conn.ExecContext(ctx, "INSERT INTO "+storage.ChangesTable+" (kind, object, object_id, origin, at) VALUES ($1, $2, $3, $4, $5)",
		sp.Kind, sp.Object, id, origin, time.Now().UTC()); err != nil {
		return fmt.Errorf("postgres: o'zgarish jurnalga yozilmadi (%s %s): %w", sp.Object, id, translateError(err))
	}
	return nil
}

// ChangesAfter — storage.ChangeLog.
func (e *Engine) ChangesAfter(ctx context.Context, after int64, limit int) ([]storage.Change, error) {
	if err := e.ensureChanges(ctx); err != nil {
		return nil, err
	}
	rows, err := e.db.QueryContext(ctx, "SELECT seq, kind, object, object_id, origin, at FROM "+storage.ChangesTable+" WHERE seq > $1 ORDER BY seq LIMIT $2", after, limit)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	var out []storage.Change
	for rows.Next() {
		var c storage.Change
		if err := rows.Scan(&c.Seq, &c.Kind, &c.Object, &c.ObjectID, &c.Origin, &c.At); err != nil {
			return nil, translateError(err)
		}
		c.At = c.At.UTC()
		out = append(out, c)
	}
	return out, translateError(rows.Err())
}

// MaxChangeSeq — storage.ChangeLog: ketma-ketlikning oxirgi berilgan qiymati (tozalangandan keyin ham).
func (e *Engine) MaxChangeSeq(ctx context.Context) (int64, error) {
	if err := e.ensureChanges(ctx); err != nil {
		return 0, err
	}
	var n sql.NullInt64
	var called bool
	if err := e.db.QueryRowContext(ctx, "SELECT last_value, is_called FROM "+storage.ChangesTable+"_seq_seq").Scan(&n, &called); err != nil {
		return 0, translateError(err)
	}
	if !called {
		return 0, nil
	}
	return n.Int64, nil
}

// PurgeChanges — storage.ChangeLog.
func (e *Engine) PurgeChanges(ctx context.Context, upto int64) error {
	if err := e.ensureChanges(ctx); err != nil {
		return err
	}
	_, err := e.db.ExecContext(ctx, "DELETE FROM "+storage.ChangesTable+" WHERE seq <= $1", upto)
	return translateError(err)
}
