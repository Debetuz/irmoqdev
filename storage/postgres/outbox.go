package postgres

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/outboxsql"
)

// Outbox (2026-12-07): storage.OutboxStore va storage.OutboxTx - umumiy SQL storage/outboxsql'da.
var outboxDialect = outboxsql.Dialect{Rebind: pgRebind, IntType: "BIGINT", Exists: "SELECT to_regclass('irmoq_outbox') IS NOT NULL"}

// EnsureOutbox — storage.OutboxStore: jadval bir marta yaratiladi (xato bo'lsa keyingi chaqiruvda yana urinadi).
func (e *Engine) EnsureOutbox(ctx context.Context) error {
	e.outboxMu.Lock()
	defer e.outboxMu.Unlock()
	if e.outboxOK {
		return nil
	}
	for _, q := range outboxsql.DDL(outboxDialect) {
		if _, err := e.db.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	e.outboxOK = true
	return nil
}

func (e *Engine) ListOutbox(ctx context.Context, f storage.OutboxFilter) ([]storage.OutboxMessage, error) {
	return outboxsql.List(ctx, e.db, outboxDialect, f)
}

func (e *Engine) GetOutbox(ctx context.Context, id string) (*storage.OutboxMessage, error) {
	return outboxsql.Get(ctx, e.db, outboxDialect, id)
}

func (e *Engine) ClaimOutbox(ctx context.Context, now time.Time, limit int, lease time.Duration) ([]storage.OutboxMessage, error) {
	return outboxsql.Claim(ctx, e.db, outboxDialect, now, limit, lease)
}

func (e *Engine) FinishOutbox(ctx context.Context, id string, r storage.OutboxResult) error {
	return outboxsql.Finish(ctx, e.db, outboxDialect, id, r)
}

func (e *Engine) RetryOutbox(ctx context.Context, id string, now time.Time) error {
	return outboxsql.Retry(ctx, e.db, outboxDialect, id, now)
}

func (e *Engine) CancelOutbox(ctx context.Context, id string) error {
	return outboxsql.Cancel(ctx, e.db, outboxDialect, id)
}

func (e *Engine) ExpediteOutbox(ctx context.Context, endpoint string, now time.Time) (int, error) {
	return outboxsql.Expedite(ctx, e.db, outboxDialect, endpoint, now)
}

// PutOutbox — storage.OutboxTx (jadval EnsureOutbox bilan oldindan yaratilgan bo'lishi kerak).
func (t *pgTx) PutOutbox(ctx context.Context, msgs []storage.OutboxMessage) (int, error) {
	n, err := outboxsql.Put(ctx, t.tx, outboxDialect, msgs)
	return n, translateError(err)
}

// CancelOutboxFor — storage.OutboxTx (Unpost).
func (t *pgTx) CancelOutboxFor(ctx context.Context, recorderType, recorderID string) (int, error) {
	return outboxsql.CancelFor(ctx, t.tx, outboxDialect, recorderType, recorderID)
}

// pgRebind — `?` belgilarini `$1, $2, ...` ga aylantiradi (outboxsql so'rovlarida matn ichida `?` yo'q).
func pgRebind(q string) string {
	var b strings.Builder
	n := 0
	for _, r := range q {
		if r == '?' {
			n++
			b.WriteString("$" + strconv.Itoa(n))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
