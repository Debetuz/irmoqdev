package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/Debetuz/irmoqdev/storage"
)

// PostedStamp - storage.PostedStamper.
func (e *Engine) PostedStamp(ctx context.Context, q storage.Query, key ...string) (storage.PostedStamp, error) {
	return e.postedStampOn(ctx, e.db, q, key)
}

// PostedStamp - storage.PostedStamper (tranzaksiya içida).
func (t *pgTx) PostedStamp(ctx context.Context, q storage.Query, key ...string) (storage.PostedStamp, error) {
	return t.e.postedStampOn(ctx, t.tx, q, key)
}

func (e *Engine) postedStampOn(ctx context.Context, conn execQuerier, q storage.Query, key []string) (st storage.PostedStamp, err error) {
	whereClause, args, err := buildWhere(q.Where)
	if err != nil {
		return st, fmt.Errorf("postgres: PostedStamp: %w", err)
	}
	sel, scan := "id, version", storage.StampRows
	if len(key) > 0 {
		sel, scan = strings.Join(mapStrings(key, pgColumnName), ", "), storage.StampKeyRows
	}
	query := "SELECT " + sel + " FROM " + q.Table
	if whereClause != "" {
		query += " WHERE " + whereClause
	}
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return st, translateError(err)
	}
	st, err = scan(rows)
	return st, translateError(err)
}
