package sqlite

import (
	"context"
	"database/sql"
	"strings"

	"github.com/Debetuz/irmoqdev/storage"
)

// Hujjatlar bog'lanişi (2026-12-25): storage.DocLinkStore va storage.DocLinkTx.
var docLinksDDL = []string{
	"CREATE TABLE IF NOT EXISTS irmoq_doc_links (child_doc TEXT NOT NULL, child_id TEXT NOT NULL, " +
		"parent_doc TEXT NOT NULL, parent_id TEXT NOT NULL, PRIMARY KEY (child_id, child_doc, parent_id, parent_doc))",
	"CREATE INDEX IF NOT EXISTS idx_irmoq_doc_links_parent ON irmoq_doc_links (parent_id)",
}

const (
	docLinkCols   = "child_doc, child_id, parent_doc, parent_id"
	docLinkInsert = "INSERT INTO irmoq_doc_links (" + docLinkCols + ") VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING"
)

// EnsureDocLinks — storage.DocLinkStore.
func (e *Engine) EnsureDocLinks(ctx context.Context) error {
	e.docLinksMu.Lock()
	defer e.docLinksMu.Unlock()
	if e.docLinksOK {
		return nil
	}
	for _, q := range docLinksDDL {
		if _, err := e.db.ExecContext(ctx, q); err != nil {
			return translateError(err)
		}
	}
	e.docLinksOK = true
	return nil
}

func (e *Engine) queryDocLinks(ctx context.Context, where string, args ...any) ([]storage.DocLink, error) {
	if err := e.EnsureDocLinks(ctx); err != nil {
		return nil, err
	}
	rows, err := e.db.QueryContext(ctx, "SELECT "+docLinkCols+" FROM irmoq_doc_links"+where+" ORDER BY child_id, parent_id", args...)
	if err != nil {
		return nil, translateError(err)
	}
	return scanDocLinks(rows)
}

func scanDocLinks(rows *sql.Rows) ([]storage.DocLink, error) {
	defer func() { _ = rows.Close() }()
	var out []storage.DocLink
	for rows.Next() {
		var l storage.DocLink
		if err := rows.Scan(&l.Child.Doc, &l.Child.ID, &l.Parent.Doc, &l.Parent.ID); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// DocLinks — storage.DocLinkStore.
func (e *Engine) DocLinks(ctx context.Context, ids []string) ([]storage.DocLink, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	ph := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, 0, 2*len(ids))
	for i := 0; i < 2; i++ {
		for _, id := range ids {
			args = append(args, id)
		}
	}
	return e.queryDocLinks(ctx, " WHERE child_id IN ("+ph+") OR parent_id IN ("+ph+")", args...)
}

// AllDocLinks — storage.DocLinkStore (köçiriş uçun).
func (e *Engine) AllDocLinks(ctx context.Context) ([]storage.DocLink, error) {
	return e.queryDocLinks(ctx, "")
}

// AddDocLink — storage.DocLinkStore (köçiriş uçun, tranzaksiyasiz).
func (e *Engine) AddDocLink(ctx context.Context, l storage.DocLink) error {
	if err := e.EnsureDocLinks(ctx); err != nil {
		return err
	}
	_, err := e.db.ExecContext(ctx, docLinkInsert, l.Child.Doc, l.Child.ID, l.Parent.Doc, l.Parent.ID)
	return translateError(err)
}

// DeleteDocLinksOf — storage.DocLinkStore.
func (e *Engine) DeleteDocLinksOf(ctx context.Context, k storage.DocKey) error {
	if err := e.EnsureDocLinks(ctx); err != nil {
		return err
	}
	_, err := e.db.ExecContext(ctx, "DELETE FROM irmoq_doc_links WHERE (child_id = ?1 AND child_doc = ?2) OR (parent_id = ?1 AND parent_doc = ?2)", k.ID, k.Doc)
	return translateError(err)
}

// PutDocLink — storage.DocLinkTx.
func (t *sqliteTx) PutDocLink(ctx context.Context, l storage.DocLink) error {
	_, err := t.tx.ExecContext(ctx, docLinkInsert, l.Child.Doc, l.Child.ID, l.Parent.Doc, l.Parent.ID)
	return translateError(err)
}
