package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/storage"
)

// O'tkazishdan chiqarish izi (B60): qarang storage/unpostlog.go. Vaqt - RFC3339Nano UTC matn.
const unpostLogDDL = "CREATE TABLE IF NOT EXISTS " + storage.UnpostLogTable + " (id TEXT PRIMARY KEY, document TEXT NOT NULL, doc_id TEXT NOT NULL, " +
	"number TEXT NOT NULL, reason TEXT NOT NULL, user_name TEXT NOT NULL, row_data TEXT NOT NULL, created_at TEXT NOT NULL)"

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// EnsureUnpostLog — storage.UnpostLogStore (xato bölsa keyingi çaqiruvda yana urinadi).
func (e *Engine) EnsureUnpostLog(ctx context.Context) error {
	if e.unpostLogOK.Load() {
		return nil
	}
	e.unpostLogMu.Lock()
	defer e.unpostLogMu.Unlock()
	if e.unpostLogOK.Load() {
		return nil
	}
	_, err := e.db.ExecContext(ctx, unpostLogDDL)
	if err != nil { // boşqa server ham hozirgina yaratgan bölişi mumkin: endi jadval bor
		_, err = e.db.ExecContext(ctx, unpostLogDDL)
	}
	if err != nil {
		return translateError(err)
	}
	e.unpostLogOK.Store(true)
	return nil
}

func insertUnpostLog(ctx context.Context, db execer, e storage.UnpostEntry) error {
	if e.ID == "" {
		e.ID = uuid.Must(uuid.NewV7()).String()
	}
	if e.CreatedAt.IsZero() {
		e.CreatedAt = time.Now()
	}
	rows, err := json.Marshal(e.Rows)
	if err != nil {
		return fmt.Errorf("unpost jurnali: JSON: %w", err)
	}
	_, err = db.ExecContext(ctx, "INSERT INTO "+storage.UnpostLogTable+" (id, document, doc_id, number, reason, user_name, row_data, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)",
		e.ID, e.Document, e.DocID, e.Number, e.Reason, e.User, string(rows), e.CreatedAt.UTC().Format(time.RFC3339Nano))
	return translateError(err)
}

// LogUnpost — storage.UnpostLogTx.
func (t *pgTx) LogUnpost(ctx context.Context, e storage.UnpostEntry) error {
	if !t.e.unpostLogOK.Load() { // çaqiruvçi EnsureUnpostLog'ni bajarmagan
		if _, err := t.tx.ExecContext(ctx, unpostLogDDL); err != nil {
			return translateError(err)
		}
	}
	return insertUnpostLog(ctx, t.tx, e)
}

// AppendUnpostLog — storage.UnpostLogStore (SQLite -> PostgreSQL ko'chirish).
func (e *Engine) AppendUnpostLog(ctx context.Context, en storage.UnpostEntry) error {
	if err := e.EnsureUnpostLog(ctx); err != nil {
		return err
	}
	return insertUnpostLog(ctx, e.db, en)
}

// ListUnpostLog — storage.UnpostLogStore: eng yangisi birinchi.
func (e *Engine) ListUnpostLog(ctx context.Context, q storage.UnpostLogQuery) ([]storage.UnpostEntry, error) {
	if err := e.EnsureUnpostLog(ctx); err != nil {
		return nil, err
	}
	query := "SELECT id, document, doc_id, number, reason, user_name, row_data, created_at FROM " + storage.UnpostLogTable
	var args []any
	if q.DocID != "" {
		query += " WHERE doc_id = $1"
		args = append(args, q.DocID)
	}
	query += " ORDER BY id DESC"
	if q.Limit > 0 {
		query += fmt.Sprintf(" LIMIT %d", q.Limit)
		if q.Offset > 0 {
			query += fmt.Sprintf(" OFFSET %d", q.Offset)
		}
	}
	rows, err := e.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	var out []storage.UnpostEntry
	for rows.Next() {
		var en storage.UnpostEntry
		var data, created string
		if err := rows.Scan(&en.ID, &en.Document, &en.DocID, &en.Number, &en.Reason, &en.User, &data, &created); err != nil {
			return nil, translateError(err)
		}
		if err := json.Unmarshal([]byte(data), &en.Rows); err != nil {
			return nil, fmt.Errorf("unpost jurnali: %s: %w", en.ID, err)
		}
		en.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, en)
	}
	return out, translateError(rows.Err())
}
