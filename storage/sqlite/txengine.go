package sqlite

import (
	"context"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// storage.TxEngine ning SQLite tomoni. Yozuvçi bitta (BEGIN IMMEDIATE): tranzaksiya oçilişi bilan boşqa hamma yozuvçi
// kutadi, şuning uçun band kalit bölmaydi, muddat esa oçilgandan hisoblanadi (HoldsWriter).

// TxLimits - storage.TxLimiter. Hold boşqa yozuvçilarning busy_timeout idan (5 s) qisqa: ular xato olmasin. Bizning öz
// kutişimiz ham şu bilan tugaydi: BEGIN IMMEDIATE bekor qilingan kontekstga qaramaydi, Wait - zaxira.
func (e *Engine) TxLimits() storage.TxLimits {
	return storage.TxLimits{Wait: 10 * time.Second, Hold: 4 * time.Second, Commit: 10 * time.Second, Total: 15 * time.Second}
}

// HoldsWriter - oçiq tranzaksiya yagona yozuvçi örnini egallaydi.
func (t *sqliteTx) HoldsWriter() bool { return true }

// TryLock - storage.TxLocker.
func (t *sqliteTx) TryLock(context.Context, []storage.LockKey) ([]storage.LockKey, error) {
	return nil, nil
}

// PrepareCommit - storage.TxPreparer.
func (t *sqliteTx) PrepareCommit(ctx context.Context) error {
	err := t.e.writeVersions(ctx, t.tx, t.hist)
	t.hist = nil
	return err
}
