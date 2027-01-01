package postgres

import "context"

// totalsOff - jamlanmasi yoqilmagan registr yoki leder.
type totalsOff struct {
	moves, totals string
	was           bool // oldingi sozlamada yoqilgan edi: oçiq tranzaksiya jamlanmaga hali yozib bölmagan bölişi mumkin
}

func (c *totalsConfig) off(prev *totalsConfig, moves, totals string) {
	was := prev != nil && (prev.totals[moves] != nil || prev.ledgerTotals[moves] != nil)
	c.totalsOff = append(c.totalsOff, totalsOff{moves: moves, totals: totals, was: was})
}

// clearDisabledTotals - jamlanmasi ÖÇIRILGAN registr yoki buxgalteriya registrining jamlanma jadvali bazada qolgan
// bölsa, u böşatiladi (2026-12-19). Jamlanma öçiq paytida yuritilmaydi, yaʼni jadval eskiradi; keyin jamlanma qayta
// yoqilsa SyncTotals "jadval böş emas" deb uni qayta qurmas va qoldiq doimiy notöğri çiqar edi. Böş jadval esa
// yoqilganda harakatlardan qayta quriladi.
func (e *Engine) clearDisabledTotals(ctx context.Context, stale map[string]bool) error {
	for _, off := range e.cfg().totalsOff {
		var exists bool
		if err := e.db.QueryRowContext(ctx, "SELECT to_regclass($1) IS NOT NULL", off.totals).Scan(&exists); err != nil {
			return translateError(err)
		}
		if !exists {
			continue
		}
		if !off.was && !stale[off.totals] {
			var filled bool
			if err := e.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM "+off.totals+")").Scan(&filled); err != nil {
				return translateError(err)
			}
			if !filled {
				continue
			}
		}
		if err := e.clearTotals(ctx, off); err != nil {
			return err
		}
	}
	return nil
}

// clearTotals - harakat jadvalining qulfi bilan: eski sozlamada yozayotgan tranzaksiya tugaşi kutiladi, aks holda uning
// deltasi tozalangan jadvalda qolib ketardi (dastur keyingi işga tuşişda jamlanma yoqilsa, jadval "tayyor" körinar edi).
func (e *Engine) clearTotals(ctx context.Context, off totalsOff) error {
	tx, err := e.db.BeginTx(ctx, readCommitted)
	if err != nil {
		return translateError(err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, q := range []string{"LOCK TABLE " + off.moves + " IN SHARE MODE", "DELETE FROM " + off.totals} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return translateError(err)
		}
	}
	if err := e.clearStale(ctx, tx, off.totals); err != nil {
		return err
	}
	return translateError(tx.Commit())
}
