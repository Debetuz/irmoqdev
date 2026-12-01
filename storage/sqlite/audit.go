package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/storage"
)

// Audit izi (qarang storage/audit.go va storage/postgres/audit.go — bir xil mantiq). SQLite'da tranzaksiya
// `BEGIN IMMEDIATE` (yagona yozuvchi), shuning uchun alohida FOR UPDATE kerak emas.

const auditTableName = storage.AuditTable

func auditTableDDL() []string {
	return []string{
		fmt.Sprintf(`CREATE TABLE %s (
  id TEXT PRIMARY KEY,
  table_name TEXT NOT NULL,
  record_pk TEXT NOT NULL,
  action TEXT NOT NULL CHECK (action IN ('INSERT','UPDATE')),
  diff TEXT NOT NULL,
  user_name TEXT,
  created_at %s NOT NULL
);`, auditTableName, declTimestamp),
		fmt.Sprintf("CREATE INDEX idx_sys_audit_log_table ON %s (table_name, created_at);", auditTableName),
	}
}

var auditSkipCols = map[string]bool{colUpdatedAt: true, colCreatedAt: true}

func (e *Engine) auditedUpsert(ctx context.Context, rec storage.Record, keyColumns []string) error {
	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		return translateError(err)
	}
	defer func() { _ = tx.Rollback() }()

	cols, err := e.tableColumns(ctx, tx, rec.Table)
	if err != nil {
		return err
	}
	conds := make([]storage.Condition, len(keyColumns))
	for i, k := range keyColumns {
		conds[i] = storage.Condition{Column: k, Op: storage.OpEq, Value: rec.Fields[k]}
	}
	where, args, err := buildWhere(rec.Table, cols, conds)
	if err != nil {
		return err
	}
	old, err := selectOne(ctx, tx, rec.Table, where, args)
	if err != nil {
		return err
	}
	if err := e.upsertOn(ctx, tx, rec, keyColumns); err != nil {
		return err
	}
	cur, err := selectOne(ctx, tx, rec.Table, where, args)
	if err != nil {
		return err
	}
	if cur == nil {
		return fmt.Errorf("sqlite: audit: upsert'dan keyin qator topilmadi (%s)", rec.Table)
	}
	pk := make(map[string]any, len(keyColumns))
	for _, k := range keyColumns {
		pk[k] = cur[sqliteColumnName(k)]
	}
	action := "INSERT"
	if old != nil {
		action = "UPDATE"
	}
	if diff := storage.AuditDiff(old, cur, auditSkipCols); diff != nil {
		pkJSON, err1 := json.Marshal(pk)
		diffJSON, err2 := json.Marshal(diff)
		if err1 != nil || err2 != nil {
			return fmt.Errorf("sqlite: audit: JSON: %v %v", err1, err2)
		}
		var user any
		if u := storage.AuditUser(ctx); u != "" {
			user = u
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("INSERT INTO %s (id, table_name, record_pk, action, diff, user_name, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)", auditTableName),
			uuid.Must(uuid.NewV7()).String(), rec.Table, string(pkJSON), action, string(diffJSON), user, formatTime(time.Now())); err != nil {
			return translateError(err)
		}
	}
	return translateError(tx.Commit())
}

func selectOne(ctx context.Context, tx *sql.Tx, table, where string, args []any) (map[string]any, error) {
	rows, err := tx.QueryContext(ctx, "SELECT * FROM "+table+" WHERE "+where, args...)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	recs, err := scanRecords(rows, table)
	if err != nil {
		return nil, err
	}
	if len(recs) == 0 {
		return nil, nil
	}
	return recs[0].Fields, nil
}

// ListAudit — jurnal (eng yangisi birinchi). storage.AuditReader.
func (e *Engine) ListAudit(ctx context.Context, q storage.AuditQuery) ([]storage.AuditEntry, error) {
	var args []any
	query := fmt.Sprintf("SELECT id, table_name, record_pk, action, diff, COALESCE(user_name, ''), created_at FROM %s", auditTableName)
	if q.Table != "" {
		args = append(args, q.Table)
		query += " WHERE table_name = ?"
	}
	query += " ORDER BY created_at DESC, id DESC"
	switch {
	case q.Limit > 0:
		query += fmt.Sprintf(" LIMIT %d", q.Limit)
	case q.Offset > 0:
		query += " LIMIT -1"
	}
	if q.Offset > 0 {
		query += fmt.Sprintf(" OFFSET %d", q.Offset)
	}
	rows, err := e.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	var out []storage.AuditEntry
	for rows.Next() {
		var en storage.AuditEntry
		var pk, diff, created string
		if err := rows.Scan(&en.ID, &en.Table, &pk, &en.Action, &diff, &en.User, &created); err != nil {
			return nil, translateError(err)
		}
		_ = json.Unmarshal([]byte(pk), &en.PK)
		_ = json.Unmarshal([]byte(diff), &en.Diff)
		if t, err := time.Parse(time.RFC3339Nano, created); err == nil {
			en.CreatedAt = t.UTC()
		}
		out = append(out, en)
	}
	return out, translateError(rows.Err())
}
