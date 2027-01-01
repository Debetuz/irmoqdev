package postgres

import (
	"context"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/callsql"
)

// Telefon roboti jurnali (O148): storage.CallStore - umumiy SQL storage/callsql'da.
var callDialect = callsql.Dialect{Rebind: pgRebind, IntType: "BIGINT",
	Now: "(extract(epoch FROM clock_timestamp()) * 1000)::bigint", Exists: "SELECT to_regclass('irmoq_calls') IS NOT NULL"}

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

const placeSQL = "SELECT (SELECT system_identifier FROM pg_control_system()) || '/' || oid || '/' || current_setting('port') FROM pg_database WHERE datname = current_database()"

// BasePlace - storage.CallStore: klaster belgisi, baza raqami va port. pg_restore bilan tiklangan nusxada birinçi ikkitasidan
// biri boşqa; papkasi köçirilgan klasterda ikkalasi bir xil, lekin u şu kompyuterda boşqa portda işlaydi.
func (e *Engine) BasePlace(ctx context.Context) (string, error) {
	var place string
	err := e.db.QueryRowContext(ctx, placeSQL).Scan(&place)
	return place, err
}
