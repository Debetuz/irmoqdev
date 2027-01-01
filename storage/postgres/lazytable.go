package postgres

import (
	"context"

	"github.com/Debetuz/irmoqdev/storage"
)

// lazyLockKey - xizmat jadvalini yaratayotgan serverlar navbati ("IRMQLT").
const lazyLockKey int64 = 0x49524d51_4c54

// createLazy - xizmat jadvalini birinçi murojaatda yaratadi (storage.LazyTable). ready - hammasi bor-yöqligini aytadigan sörov.
// Bor bölsa DDL yuborilmaydi: CREATE INDEX IF NOT EXISTS bor indeksda ham jadvalni qulflab, ketayotgan ötkazişlarni kutadi.
// Yöq bölsa yaratiş bitta tranzaksiyada, qulf bilan: bir bazaga ulangan ikki server CREATE TABLE IF NOT EXISTS ni bir vaqtda
// yuborsa, PostgreSQL ikkinçisiga tizim jadvalining takrorlaniş xatosini beradi.
func (e *Engine) createLazy(ctx context.Context, l *storage.LazyTable, ready string, ddl ...string) error {
	return l.Ensure(func() error {
		has := false
		if err := e.db.QueryRowContext(ctx, "SELECT "+ready).Scan(&has); err != nil || has {
			return translateError(err)
		}
		tx, err := e.db.BeginTx(ctx, nil)
		if err != nil {
			return translateError(err)
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", lazyLockKey); err != nil {
			return translateError(err)
		}
		for _, q := range ddl {
			if _, err := tx.ExecContext(ctx, q); err != nil {
				return translateError(err)
			}
		}
		return translateError(tx.Commit())
	})
}
