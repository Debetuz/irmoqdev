package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// Idempotentlik kaliti (B59): storage.IdempotencyStore va storage.IdempotencyTx. Jadval birinchi
// murojaatda yaratiladi (sxema DDL'iga kirmaydi); vaqt - Unix soniyalar.
const idemDDL = "CREATE TABLE IF NOT EXISTS irmoq_idempotency (scope TEXT NOT NULL, key TEXT NOT NULL, hash TEXT NOT NULL, " +
	"status INTEGER NOT NULL, body TEXT NOT NULL, created_at INTEGER NOT NULL, PRIMARY KEY (scope, key))"

// GetIdempotency — storage.IdempotencyStore.
func (e *Engine) GetIdempotency(ctx context.Context, scope, key string) (*storage.IdemRecord, error) {
	e.idemOnce.Do(func() { _, e.idemErr = e.db.ExecContext(ctx, idemDDL) })
	if e.idemErr != nil {
		return nil, e.idemErr
	}
	var rec storage.IdemRecord
	var created int64
	err := e.db.QueryRowContext(ctx, "SELECT hash, status, body, created_at FROM irmoq_idempotency WHERE scope = ? AND key = ?", scope, key).
		Scan(&rec.Hash, &rec.Status, &rec.Body, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if time.Since(time.Unix(created, 0)) > storage.IdempotencyTTL {
		return nil, nil
	}
	return &rec, nil
}

// PutIdempotency — storage.IdempotencyTx: eskirgan kalitlar o'chiriladi, yangisi yoziladi (bor bo'lsa ErrDuplicate).
func (t *sqliteTx) PutIdempotency(ctx context.Context, scope, key string, rec storage.IdemRecord) error {
	now := time.Now()
	if _, err := t.tx.ExecContext(ctx, "DELETE FROM irmoq_idempotency WHERE created_at < ?", now.Add(-storage.IdempotencyTTL).Unix()); err != nil {
		return translateError(err)
	}
	_, err := t.tx.ExecContext(ctx, "INSERT INTO irmoq_idempotency (scope, key, hash, status, body, created_at) VALUES (?, ?, ?, ?, ?, ?)",
		scope, key, rec.Hash, rec.Status, rec.Body, now.Unix())
	return translateError(err)
}
