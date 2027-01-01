package sqlite

import "context"

// clearDisabledTotals - jamlanmasi ÖÇIRILGAN registr yoki buxgalteriya registrining jamlanma jadvali bazada qolgan
// bölsa, u böşatiladi (2026-12-19). Jamlanma öçiq paytida yuritilmaydi, yaʼni jadval eskiradi; keyin jamlanma qayta
// yoqilsa SyncTotals "jadval böş emas" deb uni qayta qurmas va qoldiq doimiy notöğri çiqar edi. Böş jadval esa
// yoqilganda harakatlardan qayta quriladi.
func (e *Engine) clearDisabledTotals(ctx context.Context) error {
	for _, table := range e.cfg().totalsOff {
		var exists bool
		if err := e.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = ?)", table).Scan(&exists); err != nil {
			return translateError(err)
		}
		if !exists {
			continue
		}
		if err := e.clearTotals(ctx, table); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) clearTotals(ctx context.Context, table string) error {
	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		return translateError(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "DELETE FROM "+table); err != nil {
		return translateError(err)
	}
	if err := e.clearStale(ctx, tx, table); err != nil {
		return err
	}
	return translateError(tx.Commit())
}
