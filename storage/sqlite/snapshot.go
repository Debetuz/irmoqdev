package sqlite

import (
	"context"
	"fmt"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// DatasetTable — BI nusxa jadvali (0.30, BI-1).
func DatasetTable(name string) string { return safeIdent("bi", name) }

// ReplaceSnapshot — storage.SnapshotStore.
func (e *Engine) ReplaceSnapshot(ctx context.Context, table string, fields []metadata.FieldDef, rows []map[string]any) error {
	tx, err := e.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if err := tx.(*sqliteTx).ReplaceSnapshot(ctx, table, fields, rows); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (t *sqliteTx) ReplaceSnapshot(ctx context.Context, table string, fields []metadata.FieldDef, rows []map[string]any) error {
	if !strings.HasPrefix(table, "bi_") {
		return fmt.Errorf("sqlite: nusxa jadvali bi_ bilan boşlanişi kerak: %q", table)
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
		return fmt.Errorf("sqlite: %s: ustunlar yo'q", table)
	}
	if _, err := t.tx.ExecContext(ctx, "DROP TABLE IF EXISTS "+table); err != nil {
		return translateError(err)
	}
	if _, err := t.tx.ExecContext(ctx, "CREATE TABLE "+table+" (\n  "+strings.Join(cols, ",\n  ")+"\n)"); err != nil {
		return translateError(err)
	}
	t.altered = append(t.altered, table)
	t.e.forgetColumns(table)
	recs := snapshotRecords(table, fields, rows)
	for i := 0; i < len(recs); i += 1000 {
		j := min(i+1000, len(recs))
		if err := t.BulkInsert(ctx, table, recs[i:j]); err != nil {
			return err
		}
	}
	return nil
}

// forgetColumns - tuzilmasi özgargan jadvallar ustunlari keşdan çiqadi. Commit'dan KEYIN çaqiriladi.
func (e *Engine) forgetColumns(tables ...string) {
	e.mu.Lock()
	for _, t := range tables {
		delete(e.cols, t)
	}
	e.colsGen++
	e.mu.Unlock()
}

// snapshotRecords — har qatorda barça ustunlar (yo'q qiymat - NULL).
func snapshotRecords(table string, fields []metadata.FieldDef, rows []map[string]any) []storage.Record {
	out := make([]storage.Record, len(rows))
	for i, r := range rows {
		m := make(map[string]any, len(fields))
		for _, f := range fields {
			m[f.Name] = r[f.Name]
		}
		out[i] = storage.Record{Table: table, Fields: m}
	}
	return out
}
