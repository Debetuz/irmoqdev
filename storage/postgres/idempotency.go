package postgres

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
	"status BIGINT NOT NULL, body TEXT NOT NULL, created_at BIGINT NOT NULL, PRIMARY KEY (scope, key))"

// GetIdempotency — storage.IdempotencyStore.
func (e *Engine) GetIdempotency(ctx context.Context, scope, key string) (*storage.IdemRecord, error) {
	if err := e.createLazy(ctx, &e.idemTable, "to_regclass('irmoq_idempotency') IS NOT NULL", idemDDL); err != nil {
		return nil, err
	}
	var rec storage.IdemRecord
	var created int64
	err := e.db.QueryRowContext(ctx, "SELECT hash, status, body, created_at FROM irmoq_idempotency WHERE scope = $1 AND key = $2", scope, key).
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
func (t *pgTx) PutIdempotency(ctx context.Context, scope, key string, rec storage.IdemRecord) error {
	now := time.Now()
	if _, err := t.tx.ExecContext(ctx, "DELETE FROM irmoq_idempotency WHERE created_at < $1", now.Add(-storage.IdempotencyTTL).Unix()); err != nil {
		return translateError(err)
	}
	_, err := t.tx.ExecContext(ctx, "INSERT INTO irmoq_idempotency (scope, key, hash, status, body, created_at) VALUES ($1, $2, $3, $4, $5, $6)",
		scope, key, rec.Hash, rec.Status, rec.Body, now.Unix())
	return translateError(err)
}
