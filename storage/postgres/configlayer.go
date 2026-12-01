package postgres

import (
	"context"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// Konfiguratsiya qatlami (B64): qarang storage/configlayer.go. Vaqt - RFC3339Nano UTC matn.
const configLayerDDL = "CREATE TABLE IF NOT EXISTS " + storage.ConfigLayerTable +
	" (path TEXT PRIMARY KEY, content BYTEA NOT NULL, base_hash TEXT NOT NULL, updated_at TEXT NOT NULL)"

func (e *Engine) ensureConfigLayer(ctx context.Context) error {
	_, err := e.db.ExecContext(ctx, configLayerDDL)
	return translateError(err)
}

// ConfigLayerFiles — storage.ConfigLayerStore.
func (e *Engine) ConfigLayerFiles(ctx context.Context) ([]storage.ConfigLayerFile, error) {
	if err := e.ensureConfigLayer(ctx); err != nil {
		return nil, err
	}
	rows, err := e.db.QueryContext(ctx, "SELECT path, content, base_hash, updated_at FROM "+storage.ConfigLayerTable+" ORDER BY path")
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	var out []storage.ConfigLayerFile
	for rows.Next() {
		var f storage.ConfigLayerFile
		var at string
		if err := rows.Scan(&f.Path, &f.Content, &f.BaseHash, &at); err != nil {
			return nil, translateError(err)
		}
		f.UpdatedAt, _ = time.Parse(time.RFC3339Nano, at)
		out = append(out, f)
	}
	return out, translateError(rows.Err())
}

// PutConfigLayerFile — storage.ConfigLayerStore.
func (e *Engine) PutConfigLayerFile(ctx context.Context, f storage.ConfigLayerFile) error {
	if err := e.ensureConfigLayer(ctx); err != nil {
		return err
	}
	if f.UpdatedAt.IsZero() {
		f.UpdatedAt = time.Now()
	}
	if f.Content == nil {
		f.Content = []byte{}
	}
	_, err := e.db.ExecContext(ctx, "INSERT INTO "+storage.ConfigLayerTable+" (path, content, base_hash, updated_at) VALUES ($1, $2, $3, $4) "+
		"ON CONFLICT (path) DO UPDATE SET content = excluded.content, base_hash = excluded.base_hash, updated_at = excluded.updated_at",
		f.Path, f.Content, f.BaseHash, f.UpdatedAt.UTC().Format(time.RFC3339Nano))
	return translateError(err)
}

// DeleteConfigLayerFile — storage.ConfigLayerStore.
func (e *Engine) DeleteConfigLayerFile(ctx context.Context, path string) error {
	if err := e.ensureConfigLayer(ctx); err != nil {
		return err
	}
	_, err := e.db.ExecContext(ctx, "DELETE FROM "+storage.ConfigLayerTable+" WHERE path = $1", path)
	return translateError(err)
}
