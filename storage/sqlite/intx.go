package sqlite

import (
	"context"

	"github.com/Debetuz/irmoqdev/storage"
)

// Tranzaksiya içidagi öqişlar (storage.TxReader): Engine'dagi bilan bir xil sörov, faqat ulaniş tranzaksiyaniki.

func (t *sqliteTx) Find(ctx context.Context, q storage.Query) ([]storage.Record, error) {
	return t.e.findOn(ctx, t.tx, q)
}

func (t *sqliteTx) Count(ctx context.Context, q storage.Query) (int64, error) {
	return t.e.countOn(ctx, t.tx, q)
}

// LockRow - storage.RowLocker: yozuvçi bitta (BEGIN IMMEDIATE), qator allaqaçon yopiq.
func (t *sqliteTx) LockRow(context.Context, string, string) error { return nil }

// RunQuery - reja faqat SELECT yasaydi (query/, sqlgen), şuning uçun `query_only` bu yerda qöyilmaydi: u butun ulanişga taʼsir
// qiladi va tranzaksiyaning öz yozuvlarini ham taqiqlardi.
func (t *sqliteTx) RunQuery(ctx context.Context, plan *storage.PlanQuery, args map[string]any, opts storage.QueryOptions) (*storage.QueryResult, error) {
	return t.e.runQueryOn(ctx, t.tx, plan, args, opts)
}

func (t *sqliteTx) SliceLast(ctx context.Context, q storage.SliceLastQuery) ([]storage.Record, error) {
	return t.e.sliceLastOn(ctx, t.tx, q)
}

func (t *sqliteTx) ListLedgerTurnover(ctx context.Context, q storage.LedgerTurnoverQuery) ([]storage.LedgerTurnoverRow, error) {
	return t.e.listLedgerTurnoverOn(ctx, t.tx, q)
}

func (t *sqliteTx) ListRegisterTurnover(ctx context.Context, q storage.RegisterTurnoverQuery) ([]storage.RegisterTurnoverRow, error) {
	return t.e.listRegisterTurnoverOn(ctx, t.tx, q)
}

func (t *sqliteTx) ListRegisterPeriodTurnover(ctx context.Context, q storage.RegisterPeriodTurnoverQuery) ([]storage.RegisterPeriodTurnoverRow, error) {
	return t.e.listRegisterPeriodTurnoverOn(ctx, t.tx, q)
}
