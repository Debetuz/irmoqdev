package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// UnusedAttachments - storage.UnusedAttachments. REPEATABLE READ: qidiruv paytida boşqa jadvalga köçgan rasm ham körinadi.
func (e *Engine) UnusedAttachments(ctx context.Context, table string, before time.Time) ([]storage.Attachment, error) {
	if err := e.ensureAttachments(ctx); err != nil {
		return nil, err
	}
	tx, err := e.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, translateError(err)
	}
	defer func() { _ = tx.Rollback() }()

	rows, err := tx.QueryContext(ctx, "SELECT "+attachmentCols+" FROM irmoq_attachments WHERE owner_table = $1 AND created_at < $2", table, before.UTC())
	if err != nil {
		return nil, translateError(err)
	}
	var old []storage.Attachment
	for rows.Next() {
		a, err := scanAttachment(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		old = append(old, a)
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}
	sw := storage.NewUnusedSweep(old)
	if sw.Done() {
		return nil, nil
	}
	cols, err := sweepableColumns(ctx, tx)
	if err != nil {
		return nil, err
	}
	for _, c := range cols {
		if err := sweepTable(ctx, tx, c.table, c.cols, sw); err != nil {
			return nil, err
		}
		if sw.Done() {
			return nil, nil
		}
	}
	return sw.Left(), nil
}

func closeRows(rows *sql.Rows) error {
	err := rows.Err()
	if cerr := rows.Close(); err == nil {
		err = cerr
	}
	return translateError(err)
}

type sweepColumns struct {
	table string // sxemasi bilan, qöştirnoqda
	cols  []string
}

// sweepableColumns - irmoq_attachments'dan boşqa jadvallarning matnga aylanadigan ustunlari: son, sana, mantiqiy va UUID turlarida
// rasm maydoni bölmaydi. Bölingan jadvalning ("p") qatorlari bölaklarida öqiladi.
func sweepableColumns(ctx context.Context, tx *sql.Tx) ([]sweepColumns, error) {
	rows, err := tx.QueryContext(ctx, `SELECT quote_ident(n.nspname) || '.' || quote_ident(c.relname), quote_ident(a.attname)
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace JOIN pg_attribute a ON a.attrelid = c.oid JOIN pg_type t ON t.oid = a.atttypid
		WHERE c.relkind IN ('r', 'f') AND pg_table_is_visible(c.oid) AND n.nspname NOT IN ('pg_catalog', 'information_schema')
			AND c.relname <> 'irmoq_attachments' AND a.attnum > 0 AND NOT a.attisdropped
			AND t.typcategory NOT IN ('N', 'D', 'B', 'T') AND t.typname NOT IN ('uuid', 'bytea')
		ORDER BY 1, a.attnum`)
	if err != nil {
		return nil, translateError(err)
	}
	var out []sweepColumns
	for rows.Next() {
		var table, col string
		if err := rows.Scan(&table, &col); err != nil {
			rows.Close()
			return nil, translateError(err)
		}
		if n := len(out); n == 0 || out[n-1].table != table {
			out = append(out, sweepColumns{table: table})
		}
		t := &out[len(out)-1]
		t.cols = append(t.cols, col+"::text")
	}
	return out, closeRows(rows)
}

func sweepTable(ctx context.Context, tx *sql.Tx, table string, cols []string, sw *storage.UnusedSweep) error {
	sel, where := make([]string, len(cols)), make([]string, len(cols))
	for i, c := range cols { // qisqa qiymat tarmoqdan ötmaydi
		where[i] = "octet_length(" + c + ") >= 36"
		sel[i] = "CASE WHEN " + where[i] + " THEN " + c + " END"
	}
	rows, err := tx.QueryContext(ctx, "SELECT "+strings.Join(sel, ", ")+" FROM "+table+" WHERE "+strings.Join(where, " OR "))
	if err != nil {
		return fmt.Errorf("postgres: %s: %w", table, translateError(err))
	}
	vals, dst := make([]sql.RawBytes, len(cols)), make([]any, len(cols))
	for i := range vals {
		dst[i] = &vals[i]
	}
	for rows.Next() && !sw.Done() {
		if err := rows.Scan(dst...); err != nil {
			rows.Close()
			return fmt.Errorf("postgres: %s: %w", table, translateError(err))
		}
		for _, v := range vals {
			sw.Seen(v)
		}
	}
	return closeRows(rows)
}

var _ storage.UnusedAttachments = (*Engine)(nil)
