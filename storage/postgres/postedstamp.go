package postgres

import (
	"context"
	"fmt"

	"github.com/Debetuz/irmoqdev/storage"
)

// PostedStamp - storage.PostedStamper.
func (e *Engine) PostedStamp(ctx context.Context, q storage.Query) (storage.PostedStamp, error) {
	return e.postedStampOn(ctx, e.db, q)
}

// PostedStamp - storage.PostedStamper (tranzaksiya içida).
func (t *pgTx) PostedStamp(ctx context.Context, q storage.Query) (storage.PostedStamp, error) {
	return t.e.postedStampOn(ctx, t.tx, q)
}

func (e *Engine) postedStampOn(ctx context.Context, conn execQuerier, q storage.Query) (st storage.PostedStamp, err error) {
	whereClause, args, err := buildWhere(q.Where)
	if err != nil {
		return st, fmt.Errorf("postgres: PostedStamp: %w", err)
	}
	query := "SELECT id, version FROM " + q.Table
	if whereClause != "" {
		query += " WHERE " + whereClause
	}
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return st, translateError(err)
	}
	st, err = storage.StampRows(rows)
	return st, translateError(err)
}
