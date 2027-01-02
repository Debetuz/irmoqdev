package postgres

import (
	"context"
	"database/sql"

	"github.com/Debetuz/irmoqdev/storage"
)

// Tranzaksiya içidagi öqişlar (storage.TxReader). UUID ustuniga UUID bölmagan matn bilan sörov xato beradi; Engine uni
// "bunday yozuv yöq" deb oladi. Tranzaksiyada esa har qanday xato uni butunlay buzadi, şuning uçun şunday qiymat bölişi
// mumkin bölgan öqiş saqlaş nuqtasi ostida bajariladi.

func (t *pgTx) Find(ctx context.Context, q storage.Query) ([]storage.Record, error) {
	return readIn(ctx, t.tx, riskyWhere(q.Where), func() ([]storage.Record, error) { return t.e.findOn(ctx, t.tx, q) })
}

func (t *pgTx) Count(ctx context.Context, q storage.Query) (int64, error) {
	return readIn(ctx, t.tx, riskyWhere(q.Where), func() (int64, error) { return t.e.countOn(ctx, t.tx, q) })
}

// LockRow - storage.RowLocker. id UUID bölmasa bunday qator yöq: baza xatosi butun tranzaksiyani buzardi.
func (t *pgTx) LockRow(ctx context.Context, table, id string) error {
	if !storage.IsUUID(id) {
		return nil
	}
	_, err := t.tx.ExecContext(ctx, "SELECT 1 FROM "+table+" WHERE id = $1 FOR UPDATE", id)
	return translateError(err)
}

// RunQuery - reja faqat SELECT yasaydi (query/, sqlgen), şuning uçun READ ONLY rejimi bu yerda şart emas.
func (t *pgTx) RunQuery(ctx context.Context, plan *storage.PlanQuery, args map[string]any, opts storage.QueryOptions) (*storage.QueryResult, error) {
	return t.e.runQueryOn(ctx, t.tx, plan, args, opts)
}

func (t *pgTx) SliceLast(ctx context.Context, q storage.SliceLastQuery) ([]storage.Record, error) {
	return readKeys(ctx, t.tx, InfoRegisterTable(q.Register), q.Keys, nil, func(keys []storage.BalanceKey) ([]storage.Record, error) {
		q.Keys = keys
		return t.e.sliceLastOn(ctx, t.tx, q)
	})
}

func (t *pgTx) ListLedgerTurnover(ctx context.Context, q storage.LedgerTurnoverQuery) ([]storage.LedgerTurnoverRow, error) {
	return t.e.listLedgerTurnoverOn(ctx, t.tx, q)
}

func (t *pgTx) ListRegisterTurnover(ctx context.Context, q storage.RegisterTurnoverQuery) ([]storage.RegisterTurnoverRow, error) {
	return readIn(ctx, t.tx, riskyDims(q.Filter), func() ([]storage.RegisterTurnoverRow, error) {
		return t.e.listRegisterTurnoverOn(ctx, t.tx, q)
	})
}

func (t *pgTx) ListRegisterPeriodTurnover(ctx context.Context, q storage.RegisterPeriodTurnoverQuery) ([]storage.RegisterPeriodTurnoverRow, error) {
	return readIn(ctx, t.tx, riskyDims(q.Filter), func() ([]storage.RegisterPeriodTurnoverRow, error) {
		return t.e.listRegisterPeriodTurnoverOn(ctx, t.tx, q)
	})
}

func isID(v any) bool {
	s, ok := v.(string)
	return !ok || storage.IsUUID(s)
}

func riskyWhere(where []storage.Condition) bool {
	for _, c := range where {
		if c.Op == storage.OpEq && !isID(c.Value) {
			return true
		}
	}
	return false
}

func riskyDims(dims map[string]any) bool {
	for _, v := range dims {
		if !isID(v) {
			return true
		}
	}
	return false
}

func riskyKeys(keys []storage.BalanceKey) bool {
	for _, k := range keys {
		if riskyDims(k.Dims) {
			return true
		}
	}
	return false
}

func readIn[T any](ctx context.Context, tx *sql.Tx, risky bool, fn func() (T, error)) (T, error) {
	if !risky {
		return fn()
	}
	var zero T
	if _, err := tx.ExecContext(ctx, "SAVEPOINT irmoq_read"); err != nil {
		return zero, translateError(err)
	}
	out, err := fn()
	if _, rerr := tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT irmoq_read; RELEASE SAVEPOINT irmoq_read"); rerr != nil && err == nil {
		return zero, translateError(rerr)
	}
	return out, err
}

// readKeys - kalitlar böyiça öqiş: UUID emas qiymatli kalit "topilmadi" deb olinadi, qolganlari öqiladi (Engine kabi).
// none - bitta ham kalit qolmagandagi natija (SliceLast'da böş röyxat "hammasi" degani, unga yuborilmaydi).
func readKeys[T any](ctx context.Context, tx *sql.Tx, table string, keys []storage.BalanceKey, none T, read func([]storage.BalanceKey) (T, error)) (T, error) {
	for {
		out, err := readIn(ctx, tx, riskyKeys(keys), func() (T, error) { return read(keys) })
		left, ok := possibleKeys(ctx, tx, table, keys, err) // xato bölmasa ok=false
		if !ok {
			return out, err
		}
		if len(left) == 0 {
			return none, nil
		}
		keys = left
	}
}
