package sqlite

import (
	"context"

	"github.com/Debetuz/irmoqdev/storage"
)

// createLazy - xizmat jadvalini birinçi murojaatda yaratadi (storage.LazyTable).
func (e *Engine) createLazy(ctx context.Context, l *storage.LazyTable, ddl ...string) error {
	return l.Ensure(func() error { return e.execAll(ctx, ddl...) })
}

func (e *Engine) execAll(ctx context.Context, stmts ...string) error {
	for _, q := range stmts {
		if _, err := e.db.ExecContext(ctx, q); err != nil {
			return translateError(err)
		}
	}
	return nil
}
