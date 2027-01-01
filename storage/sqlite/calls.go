package sqlite

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/callsql"
)

// Telefon roboti jurnali (O148): storage.CallStore - umumiy SQL storage/callsql'da.
var callDialect = callsql.Dialect{Rebind: func(q string) string { return q }, IntType: "INTEGER",
	Now: "CAST((julianday('now') - 2440587.5) * 86400000 AS INTEGER)", Exists: "SELECT COUNT(*) > 0 FROM sqlite_master WHERE type = 'table' AND name = 'irmoq_calls'"}

// EnsureCalls - storage.CallStore: jadvallar bir marta oçiladi (xato bölsa keyingi çaqiruvda yana urinadi).
func (e *Engine) EnsureCalls(ctx context.Context) error {
	e.callsMu.Lock()
	defer e.callsMu.Unlock()
	if e.callsOK {
		return nil
	}
	for _, q := range callsql.DDL(callDialect) {
		if _, err := e.db.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	e.callsOK = true
	return nil
}

func (e *Engine) SaveCall(ctx context.Context, c storage.PhoneCallRecord) error {
	return callsql.Save(ctx, e.db, callDialect, c)
}

func (e *Engine) ListCalls(ctx context.Context, f storage.PhoneCallFilter) ([]storage.PhoneCallRecord, error) {
	return callsql.List(ctx, e.db, callDialect, f)
}

func (e *Engine) GetCall(ctx context.Context, id string) (*storage.PhoneCallRecord, error) {
	return callsql.Get(ctx, e.db, callDialect, id)
}

func (e *Engine) CallUsage(ctx context.Context, line string, phone *string, since time.Time) (storage.PhoneUsage, error) {
	return callsql.Usage(ctx, e.db, callDialect, line, phone, since)
}

func (e *Engine) PurgeCalls(ctx context.Context, line string, before time.Time) (int, error) {
	return callsql.Purge(ctx, e.db, callDialect, line, before)
}

func (e *Engine) LeaseLine(ctx context.Context, line, holder string, ttl time.Duration) (bool, error) {
	return callsql.Lease(ctx, e.db, callDialect, line, holder, ttl)
}

func (e *Engine) ReleaseLine(ctx context.Context, line, holder string) error {
	return callsql.Release(ctx, e.db, callDialect, line, holder)
}

// BasePlace - storage.CallStore: kompyuter nomi va baza faylining töliq yöli.
func (e *Engine) BasePlace(ctx context.Context) (string, error) {
	var file string
	if err := e.db.QueryRowContext(ctx, "SELECT file FROM pragma_database_list WHERE name = 'main'").Scan(&file); err != nil || file == "" {
		return "", err
	}
	if abs, err := filepath.Abs(file); err == nil {
		file = abs
	}
	host, err := os.Hostname()
	return host + "|" + file, err
}
