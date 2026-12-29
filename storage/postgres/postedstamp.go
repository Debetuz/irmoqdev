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
	query := "SELECT COUNT(*), CAST(COALESCE(SUM(version), 0) AS BIGINT) FROM " + q.Table
	if whereClause != "" {
		query += " WHERE " + whereClause
	}
	err = translateError(conn.QueryRowContext(ctx, query, args...).Scan(&st.Count, &st.Versions))
	return st, err
}
