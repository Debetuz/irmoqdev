package posting

import (
	"context"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// Sanagaça tiklaş (Input.BalancesUpTo, 0.59): keyingi davr hujjatlari ötkazilgan holda turadi, lekin skript ham,
// `non_negative` ham ularni körmasligi kerak. Aks holda yanvar sotuvi fevral sotuvi olib qöygan partiyani böş deb topib,
// boşqa partiyadan (notögri tannarx bilan) olardi. Sana berilmagan yoki çegaradan keyingi har qoldiq öqişi çegaraga
// keltiriladi. Sörov (query.run) bunga kirmaydi: metadata.DocumentDef.ReadsCurrentByQuery.

func capTime(t *time.Time, to time.Time) *time.Time {
	if t == nil || t.After(to) {
		return &to
	}
	return t
}

type upToEngine struct {
	storage.Engine
	to time.Time
}

func (e upToEngine) BatchGetBalances(ctx context.Context, q storage.BalanceQuery) (map[string]storage.Balance, error) {
	q.AsOf = capTime(q.AsOf, e.to)
	return e.Engine.BatchGetBalances(ctx, q)
}

func (e upToEngine) ListBalances(ctx context.Context, q storage.ListBalancesQuery) ([]storage.BalanceRow, error) {
	q.AsOf = capTime(q.AsOf, e.to)
	return e.Engine.ListBalances(ctx, q)
}

func (e upToEngine) BatchGetLedgerBalances(ctx context.Context, q storage.LedgerBalanceQuery) (map[string]storage.LedgerBalance, error) {
	q.AsOf = capTime(q.AsOf, e.to)
	return e.Engine.BatchGetLedgerBalances(ctx, q)
}

func (e upToEngine) ListLedgerTurnover(ctx context.Context, q storage.LedgerTurnoverQuery) ([]storage.LedgerTurnoverRow, error) {
	q.To = capTime(q.To, e.to)
	return e.Engine.ListLedgerTurnover(ctx, q)
}

type upToTx struct {
	storage.Tx
	to time.Time
}

func (t upToTx) BatchGetBalances(ctx context.Context, q storage.BalanceQuery) (map[string]storage.Balance, error) {
	q.AsOf = capTime(q.AsOf, t.to)
	return t.Tx.BatchGetBalances(ctx, q)
}

func (t upToTx) ListBalances(ctx context.Context, q storage.ListBalancesQuery) ([]storage.BalanceRow, error) {
	q.AsOf = capTime(q.AsOf, t.to)
	return t.Tx.ListBalances(ctx, q)
}

func (t upToTx) BatchGetLedgerBalances(ctx context.Context, q storage.LedgerBalanceQuery) (map[string]storage.LedgerBalance, error) {
	q.AsOf = capTime(q.AsOf, t.to)
	return t.Tx.BatchGetLedgerBalances(ctx, q)
}

func (t upToTx) ListLedgerTurnover(ctx context.Context, q storage.LedgerTurnoverQuery) ([]storage.LedgerTurnoverRow, error) {
	q.To = capTime(q.To, t.to)
	return t.Tx.ListLedgerTurnover(ctx, q)
}
