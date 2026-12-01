package sqlite

import (
	"context"
	"strings"

	"github.com/Debetuz/irmoqdev/storage"
)

// Stats — fayl hajmi (sahifalar × sahifa hajmi, WAL'siz) va harakat qatorlari soni (register_*, ledger_*;
// jamlanma jadvallari `totals_`/`ltotals_` kirmaydi). Katta jadvalda count(*) sekundgacha olishi mumkin —
// chaqiruvchi natijani keshlaydi (api/storage_stats.go).
func (e *Engine) Stats(ctx context.Context) (storage.StorageStats, error) {
	var pages, pageSize int64
	if err := e.db.QueryRowContext(ctx, "PRAGMA page_count").Scan(&pages); err != nil {
		return storage.StorageStats{}, translateError(err)
	}
	if err := e.db.QueryRowContext(ctx, "PRAGMA page_size").Scan(&pageSize); err != nil {
		return storage.StorageStats{}, translateError(err)
	}
	rows, err := e.db.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table'
		AND (name LIKE 'register\_%' ESCAPE '\' OR name LIKE 'ledger\_%' ESCAPE '\')`)
	if err != nil {
		return storage.StorageStats{}, translateError(err)
	}
	var tables []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			rows.Close()
			return storage.StorageStats{}, translateError(err)
		}
		tables = append(tables, n)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return storage.StorageStats{}, translateError(err)
	}
	var movements int64
	for _, t := range tables {
		var n int64
		if err := e.db.QueryRowContext(ctx, "SELECT count(*) FROM "+quoteIdent(t)).Scan(&n); err != nil {
			return storage.StorageStats{}, translateError(err)
		}
		movements += n
	}
	return storage.StorageStats{Backend: "sqlite", SizeBytes: pages * pageSize, MovementRows: movements}, nil
}

func quoteIdent(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }

var _ storage.StatsProvider = (*Engine)(nil)
