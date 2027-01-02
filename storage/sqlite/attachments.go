package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// Ilova fayllar (B29, storage.AttachmentStore): irmoq_attachments jadvali birinchi murojaatda yaratiladi.
const attachmentsDDL = `CREATE TABLE IF NOT EXISTS irmoq_attachments (
	id TEXT PRIMARY KEY,
	owner_table TEXT NOT NULL,
	object_id TEXT NOT NULL,
	file_name TEXT NOT NULL,
	content_type TEXT NOT NULL,
	size BIGINT NOT NULL,
	sha256 TEXT NOT NULL,
	created_at TEXT NOT NULL,
	created_by TEXT NOT NULL,
	data BLOB NOT NULL
)`

const attachmentsIndexDDL = "CREATE INDEX IF NOT EXISTS idx_irmoq_attachments_owner ON irmoq_attachments (owner_table, object_id)"

func (e *Engine) EnsureAttachments(ctx context.Context) error {
	return e.createLazy(ctx, &e.attachTable, attachmentsDDL, attachmentsIndexDDL)
}

const attachmentCols = "id, owner_table, object_id, file_name, content_type, size, sha256, created_at, created_by"

// AddAttachment - storage.AttachmentStore.
func (e *Engine) AddAttachment(ctx context.Context, a storage.Attachment, data []byte) error {
	if err := e.EnsureAttachments(ctx); err != nil {
		return err
	}
	return insertAttachment(ctx, e.db, a, data)
}

// AddAttachment - storage.AttachmentTx. Jadvalni çaqiruvçi tranzaksiyadan oldin yaratgan (EnsureAttachments).
func (t *sqliteTx) AddAttachment(ctx context.Context, a storage.Attachment, data []byte) error {
	return insertAttachment(ctx, t.tx, a, data)
}

func insertAttachment(ctx context.Context, conn execQuerier, a storage.Attachment, data []byte) error {
	_, err := conn.ExecContext(ctx, "INSERT INTO irmoq_attachments ("+attachmentCols+", data) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		a.ID, a.Table, a.ObjectID, a.FileName, a.ContentType, a.Size, a.SHA256, attachTime(a.CreatedAt), a.CreatedBy, data)
	return translateError(err)
}

func scanAttachment(sc interface{ Scan(...any) error }, extra ...any) (storage.Attachment, error) {
	var a storage.Attachment
	var created any
	dst := append([]any{&a.ID, &a.Table, &a.ObjectID, &a.FileName, &a.ContentType, &a.Size, &a.SHA256, &created, &a.CreatedBy}, extra...)
	if err := sc.Scan(dst...); err != nil {
		return a, err
	}
	t, err := parseAttachTime(created)
	if err != nil {
		return a, err
	}
	a.CreatedAt = t
	return a, nil
}

// ListAttachments - storage.AttachmentStore (yaratilish tartibida).
func (e *Engine) ListAttachments(ctx context.Context, table, objectID string) ([]storage.Attachment, error) {
	if err := e.EnsureAttachments(ctx); err != nil {
		return nil, err
	}
	rows, err := e.db.QueryContext(ctx, "SELECT "+attachmentCols+" FROM irmoq_attachments WHERE owner_table = ? AND object_id = ? ORDER BY created_at, id", table, objectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []storage.Attachment{}
	for rows.Next() {
		a, err := scanAttachment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// GetAttachment - storage.AttachmentStore.
func (e *Engine) GetAttachment(ctx context.Context, id string) (storage.Attachment, []byte, error) {
	if err := e.EnsureAttachments(ctx); err != nil {
		return storage.Attachment{}, nil, err
	}
	var data []byte
	a, err := scanAttachment(e.db.QueryRowContext(ctx, "SELECT "+attachmentCols+", data FROM irmoq_attachments WHERE id = ?", id), &data)
	if errors.Is(err, sql.ErrNoRows) {
		return a, nil, fmt.Errorf("%w: fayl %s", storage.ErrNotFound, id)
	}
	return a, data, err
}

// DeleteAttachment - storage.AttachmentStore.
func (e *Engine) DeleteAttachment(ctx context.Context, id string) error {
	if err := e.EnsureAttachments(ctx); err != nil {
		return err
	}
	return deleteAttachment(ctx, e.db, id)
}

// DeleteAttachment - storage.AttachmentTx.
func (t *sqliteTx) DeleteAttachment(ctx context.Context, id string) error {
	return deleteAttachment(ctx, t.tx, id)
}

func deleteAttachment(ctx context.Context, conn execQuerier, id string) error {
	res, err := conn.ExecContext(ctx, "DELETE FROM irmoq_attachments WHERE id = ?", id)
	if err != nil {
		return translateError(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("%w: fayl %s", storage.ErrNotFound, id)
	}
	return nil
}

// DeleteAttachmentsOf - storage.AttachmentStore.
func (e *Engine) DeleteAttachmentsOf(ctx context.Context, table, objectID string) error {
	if err := e.EnsureAttachments(ctx); err != nil {
		return err
	}
	return deleteAttachmentsOf(ctx, e.db, table, objectID)
}

// DeleteAttachmentsOf - storage.AttachmentTx.
func (t *sqliteTx) DeleteAttachmentsOf(ctx context.Context, table, objectID string) error {
	return deleteAttachmentsOf(ctx, t.tx, table, objectID)
}

func deleteAttachmentsOf(ctx context.Context, conn execQuerier, table, objectID string) error {
	_, err := conn.ExecContext(ctx, "DELETE FROM irmoq_attachments WHERE owner_table = ? AND object_id = ?", table, objectID)
	return translateError(err)
}

// AllAttachments - storage.AttachmentStore.
func (e *Engine) AllAttachments(ctx context.Context, fn func(storage.Attachment, []byte) error) error {
	if err := e.EnsureAttachments(ctx); err != nil {
		return err
	}
	rows, err := e.db.QueryContext(ctx, "SELECT "+attachmentCols+", data FROM irmoq_attachments ORDER BY created_at, id")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var data []byte
		a, err := scanAttachment(rows, &data)
		if err != nil {
			return err
		}
		if err := fn(a, data); err != nil {
			return err
		}
	}
	return rows.Err()
}

// SQLite: vaqt RFC3339Nano UTC matn sifatida (tartiblash leksik to'g'ri).
func attachTime(t time.Time) any { return t.UTC().Format(time.RFC3339Nano) }

func parseAttachTime(v any) (time.Time, error) {
	switch x := v.(type) {
	case string:
		return time.Parse(time.RFC3339Nano, x)
	case []byte:
		return time.Parse(time.RFC3339Nano, string(x))
	case time.Time:
		return x.UTC(), nil
	}
	return time.Time{}, fmt.Errorf("irmoq_attachments.created_at: kutilmagan tur %T", v)
}

var _ storage.AttachmentStore = (*Engine)(nil)
