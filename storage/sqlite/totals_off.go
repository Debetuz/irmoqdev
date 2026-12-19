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
		if _, err := e.db.ExecContext(ctx, "DELETE FROM "+table); err != nil {
			return translateError(err)
		}
	}
	return nil
}
