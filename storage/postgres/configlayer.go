package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// Konfiguratsiya qatlami (B64): qarang storage/configlayer.go. Vaqt - RFC3339Nano UTC matn.
const configLayerDDL = "CREATE TABLE IF NOT EXISTS " + storage.ConfigLayerTable +
	" (path TEXT PRIMARY KEY, content BYTEA NOT NULL, base_hash TEXT NOT NULL, updated_at TEXT NOT NULL)"

const configLayerVersionsDDL = "CREATE TABLE IF NOT EXISTS " + storage.ConfigLayerVersionsTable +
	" (id TEXT PRIMARY KEY, created_at TEXT NOT NULL, user_name TEXT NOT NULL, note TEXT NOT NULL, files INTEGER NOT NULL, size BIGINT NOT NULL, data BYTEA NOT NULL)"

func (e *Engine) ensureConfigLayer(ctx context.Context) error {
	if _, err := e.db.ExecContext(ctx, configLayerDDL); err != nil {
		return translateError(err)
	}
	_, err := e.db.ExecContext(ctx, configLayerVersionsDDL)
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

func putConfigLayer(ctx context.Context, db execer, f storage.ConfigLayerFile) error {
	if f.UpdatedAt.IsZero() {
		f.UpdatedAt = time.Now()
	}
	if f.Content == nil {
		f.Content = []byte{}
	}
	_, err := db.ExecContext(ctx, "INSERT INTO "+storage.ConfigLayerTable+" (path, content, base_hash, updated_at) VALUES ($1, $2, $3, $4) "+
		"ON CONFLICT (path) DO UPDATE SET content = excluded.content, base_hash = excluded.base_hash, updated_at = excluded.updated_at",
		f.Path, f.Content, f.BaseHash, f.UpdatedAt.UTC().Format(time.RFC3339Nano))
	return translateError(err)
}

// PutConfigLayerFile — storage.ConfigLayerStore.
func (e *Engine) PutConfigLayerFile(ctx context.Context, f storage.ConfigLayerFile) error {
	if err := e.ensureConfigLayer(ctx); err != nil {
		return err
	}
	return putConfigLayer(ctx, e.db, f)
}

// DeleteConfigLayerFile — storage.ConfigLayerStore.
func (e *Engine) DeleteConfigLayerFile(ctx context.Context, path string) error {
	if err := e.ensureConfigLayer(ctx); err != nil {
		return err
	}
	_, err := e.db.ExecContext(ctx, "DELETE FROM "+storage.ConfigLayerTable+" WHERE path = $1", path)
	return translateError(err)
}

// ChangeConfigLayerFiles - storage.ConfigLayerStore.
func (e *Engine) ChangeConfigLayerFiles(ctx context.Context, puts []storage.ConfigLayerFile, removes []string) error {
	if err := e.ensureConfigLayer(ctx); err != nil {
		return err
	}
	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		return translateError(err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, p := range removes {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+storage.ConfigLayerTable+" WHERE path = $1", p); err != nil {
			return fmt.Errorf("%s: %w", p, translateError(err))
		}
	}
	for _, f := range puts {
		if err := putConfigLayer(ctx, tx, f); err != nil {
			return fmt.Errorf("%s: %w", f.Path, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("%w: %w", storage.ErrCommitUnknown, translateError(err))
	}
	return nil
}

// UndoConfigLayerFiles - storage.ConfigLayerStore. Şart yozuvning özida: tekşirgandan keyin boşqa server ulgurib qolmaydi.
func (e *Engine) UndoConfigLayerFiles(ctx context.Context, puts []storage.ConfigLayerFile, removes []string, written map[string]time.Time) error {
	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		return translateError(err)
	}
	defer func() { _ = tx.Rollback() }()
	one := func(path, q string, args ...any) error {
		res, err := tx.ExecContext(ctx, q, args...)
		if err != nil {
			return fmt.Errorf("%s: %w", path, translateError(err))
		}
		if n, err := res.RowsAffected(); err != nil || n != 1 {
			return errors.Join(fmt.Errorf("%w: %s", storage.ErrStaleState, path), err)
		}
		return nil
	}
	text := func(at time.Time) string { return at.UTC().Format(time.RFC3339Nano) }
	for _, p := range removes {
		if err := one(p, "DELETE FROM "+storage.ConfigLayerTable+" WHERE path = $1 AND updated_at = $2", p, text(written[p])); err != nil {
			return err
		}
	}
	for _, f := range puts {
		if f.UpdatedAt.IsZero() {
			f.UpdatedAt = time.Now()
		}
		if f.Content == nil {
			f.Content = []byte{}
		}
		if at := written[f.Path]; at.IsZero() {
			err = one(f.Path, "INSERT INTO "+storage.ConfigLayerTable+" (path, content, base_hash, updated_at) VALUES ($1, $2, $3, $4) ON CONFLICT (path) DO NOTHING",
				f.Path, f.Content, f.BaseHash, text(f.UpdatedAt))
		} else {
			err = one(f.Path, "UPDATE "+storage.ConfigLayerTable+" SET content = $1, base_hash = $2, updated_at = $3 WHERE path = $4 AND updated_at = $5",
				f.Content, f.BaseHash, text(f.UpdatedAt), f.Path, text(at))
		}
		if err != nil {
			return err
		}
	}
	return translateError(tx.Commit())
}

// ReplaceConfigLayerFiles — storage.ConfigLayerStore: eski qatlam o'chiriladi va yangisi yoziladi, bitta tranzaksiyada.
func (e *Engine) ReplaceConfigLayerFiles(ctx context.Context, files []storage.ConfigLayerFile) error {
	if err := e.ensureConfigLayer(ctx); err != nil {
		return err
	}
	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		return translateError(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "DELETE FROM "+storage.ConfigLayerTable); err != nil {
		return translateError(err)
	}
	for _, f := range files {
		if err := putConfigLayer(ctx, tx, f); err != nil {
			return fmt.Errorf("%s: %w", f.Path, err)
		}
	}
	return translateError(tx.Commit())
}

// ConfigLayerVersions — storage.ConfigLayerStore: eng yangisi birinchi.
func (e *Engine) ConfigLayerVersions(ctx context.Context) ([]storage.ConfigLayerVersion, error) {
	if err := e.ensureConfigLayer(ctx); err != nil {
		return nil, err
	}
	rows, err := e.db.QueryContext(ctx, "SELECT id, created_at, user_name, note, files, size FROM "+storage.ConfigLayerVersionsTable+" ORDER BY id DESC")
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	out := []storage.ConfigLayerVersion{}
	for rows.Next() {
		var v storage.ConfigLayerVersion
		var at string
		if err := rows.Scan(&v.ID, &at, &v.User, &v.Note, &v.Files, &v.Size); err != nil {
			return nil, translateError(err)
		}
		v.CreatedAt, _ = time.Parse(time.RFC3339Nano, at)
		out = append(out, v)
	}
	return out, translateError(rows.Err())
}

// ConfigLayerVersion — storage.ConfigLayerStore.
func (e *Engine) ConfigLayerVersion(ctx context.Context, id string) (storage.ConfigLayerVersion, []byte, error) {
	var v storage.ConfigLayerVersion
	if err := e.ensureConfigLayer(ctx); err != nil {
		return v, nil, err
	}
	var at string
	var data []byte
	err := e.db.QueryRowContext(ctx, "SELECT id, created_at, user_name, note, files, size, data FROM "+storage.ConfigLayerVersionsTable+" WHERE id = $1", id).
		Scan(&v.ID, &at, &v.User, &v.Note, &v.Files, &v.Size, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return v, nil, fmt.Errorf("%w: qatlam versiyasi %s", storage.ErrNotFound, id)
	}
	if err != nil {
		return v, nil, translateError(err)
	}
	v.CreatedAt, _ = time.Parse(time.RFC3339Nano, at)
	return v, data, nil
}

// AddConfigLayerVersion — storage.ConfigLayerStore.
func (e *Engine) AddConfigLayerVersion(ctx context.Context, v storage.ConfigLayerVersion, data []byte) error {
	if err := e.ensureConfigLayer(ctx); err != nil {
		return err
	}
	if v.CreatedAt.IsZero() {
		v.CreatedAt = time.Now()
	}
	_, err := e.db.ExecContext(ctx, "INSERT INTO "+storage.ConfigLayerVersionsTable+" (id, created_at, user_name, note, files, size, data) VALUES ($1, $2, $3, $4, $5, $6, $7)",
		v.ID, v.CreatedAt.UTC().Format(time.RFC3339Nano), v.User, v.Note, v.Files, v.Size, data)
	return translateError(err)
}
