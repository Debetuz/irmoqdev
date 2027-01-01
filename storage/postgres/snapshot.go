package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// DatasetTable — BI nusxa jadvali (0.30, BI-1).
func DatasetTable(name string) string { return safeIdent("bi", name) }

// ReplaceSnapshot — storage.SnapshotStore: DROP + CREATE + COPY bitta tranzaksiyada.
func (e *Engine) ReplaceSnapshot(ctx context.Context, table string, fields []metadata.FieldDef, rows []map[string]any) error {
	tx, err := e.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if err := tx.(*pgTx).ReplaceSnapshot(ctx, table, fields, rows); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (t *pgTx) ReplaceSnapshot(ctx context.Context, table string, fields []metadata.FieldDef, rows []map[string]any) error {
	if !strings.HasPrefix(table, "bi_") {
		return fmt.Errorf("postgres: nusxa jadvali bi_ bilan boşlanişi kerak: %q", table)
	}
	cols := make([]string, 0, len(fields))
	for _, f := range fields {
		c, _, err := fieldColumn(table, storage.SnapshotField(f), false)
		if err != nil {
			return err
		}
		cols = append(cols, c)
	}
	if len(cols) == 0 {
		return fmt.Errorf("postgres: %s: ustunlar yo'q", table)
	}
	if _, err := t.tx.ExecContext(ctx, "DROP TABLE IF EXISTS "+table); err != nil {
		return translateError(err)
	}
	if _, err := t.tx.ExecContext(ctx, "CREATE TABLE "+table+" (\n  "+strings.Join(cols, ",\n  ")+"\n)"); err != nil {
		return translateError(err)
	}
	recs := make([]storage.Record, len(rows))
	for i, r := range rows {
		m := make(map[string]any, len(fields))
		for _, f := range fields {
			m[f.Name] = r[f.Name]
		}
		recs[i] = storage.Record{Table: table, Fields: m}
	}
	return t.BulkInsert(ctx, table, recs)
}
