package sqlite

import (
	"context"
	"strings"

	"github.com/Debetuz/irmoqdev/storage"
)

// PostedStamp - storage.PostedStamper.
func (e *Engine) PostedStamp(ctx context.Context, q storage.Query, key ...string) (storage.PostedStamp, error) {
	return e.postedStampOn(ctx, e.db, q, key)
}

// PostedStamp - storage.PostedStamper (tranzaksiya içida).
func (t *sqliteTx) PostedStamp(ctx context.Context, q storage.Query, key ...string) (storage.PostedStamp, error) {
	return t.e.postedStampOn(ctx, t.tx, q, key)
}

func (e *Engine) postedStampOn(ctx context.Context, conn execQuerier, q storage.Query, key []string) (st storage.PostedStamp, err error) {
	cols, err := e.tableColumns(ctx, conn, q.Table)
	if err != nil {
		return st, err
	}
	whereClause, args, err := buildWhere(q.Table, cols, q.Where)
	if err != nil {
		return st, err
	}
	sel, scan := "id, version", storage.StampRows
	if len(key) > 0 {
		names := make([]string, len(key))
		for i, k := range key {
			if _, err := lookupColumn(cols, q.Table, k); err != nil {
				return st, err
			}
			names[i] = sqliteColumnName(k)
		}
		sel, scan = strings.Join(names, ", "), storage.StampKeyRows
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
