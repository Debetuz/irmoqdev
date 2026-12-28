package storage

import (
	"context"
	"fmt"
)

// TxReader - Engine öqişlarining tranzaksiya içidagi tengdoşi (storage.Tx da yöqlari). Oçiq tranzaksiya içida Engine orqali
// öqilmaydi: u puldan boşqa ulaniş söraydi (pulda bitta bölsa özini kutib qoladi) va öz tranzaksiyasi yozganini körmaydi.
type TxReader interface {
	Find(ctx context.Context, q Query) ([]Record, error)
	Count(ctx context.Context, q Query) (int64, error)
	RunQuery(ctx context.Context, plan *PlanQuery, args map[string]any, opts QueryOptions) (*QueryResult, error)
	SliceLast(ctx context.Context, q SliceLastQuery) ([]Record, error)
	ListLedgerTurnover(ctx context.Context, q LedgerTurnoverQuery) ([]LedgerTurnoverRow, error)
	ListRegisterTurnover(ctx context.Context, q RegisterTurnoverQuery) ([]RegisterTurnoverRow, error)
	ListRegisterPeriodTurnover(ctx context.Context, q RegisterPeriodTurnoverQuery) ([]RegisterPeriodTurnoverRow, error)
}

// ReaderOf - tx ning öqiydigan tomoni.
func ReaderOf(tx Tx) (TxReader, error) {
	rd, ok := tx.(TxReader)
	if !ok {
		return nil, fmt.Errorf("bu ombor tranzaksiya içida öqiy olmaydi: %T", tx)
	}
	return rd, nil
}
