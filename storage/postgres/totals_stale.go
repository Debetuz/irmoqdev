package postgres

import (
	"context"
	"database/sql"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Eskirgan jamlanma belgisi (2027-01-01): irmoq_settings dagi storage.TotalsStaleKey. Jadvalning böş emasligi uning töğriligini
// bildirmaydi: jamlanma öçirilib, tozalaş yiqilsa (yoki dastur şu orada töxtasa) keyingi harakatlar unga tuşmaydi. Belgi
// migratsiya bilan bitta tranzaksiyada qöyiladi, jadvalni böşatgan yoki qayta qurgan tranzaksiya uni oladi. Qoida: harakat
// jamlanmasiz saqlansa, belgi bazada bor - uni yozuvçining özi ham qöyadi (markBehind).

// offTotals - jamlanmasi yoqilmagan registr va lederlarning jamlanma jadvallari.
func offTotals(reg *metadata.SchemaRegistry) []string {
	var out []string
	for _, name := range sortedKeys2(reg.Registers) {
		if !reg.Registers[name].Totals {
			out = append(out, RegisterTotalsTable(name))
		}
	}
	for _, name := range sortedKeys2(reg.AccountingRegisters) {
		if !reg.AccountingRegisters[name].Totals {
			out = append(out, LedgerTotalsTable(name))
		}
	}
	return out
}

// markStaleTotals - tables dan bazada borlariga belgi qöyadi.
func markStaleTotals(ctx context.Context, tx *sql.Tx, tables []string) error {
	ready := false
	for _, table := range tables {
		exists, err := tableExists(ctx, tx, table)
		if err != nil {
			return err
		}
		if !exists {
			continue
		}
		if !ready {
			if _, err := tx.ExecContext(ctx, SettingsDDL); err != nil {
				return translateError(err)
			}
			ready = true
		}
		if _, err := tx.ExecContext(ctx, markStaleSQL, storage.TotalsStaleKey+table); err != nil {
			return translateError(err)
		}
	}
	return nil
}

// markRetyped - turi özgargan harakatlar jadvalining jamlanmasi eskirdi: yumaloqlangan harakatlar yiğindisi yiğindining
// yumaloqlanganiga teng emas. Qaytadi: harakat jadvallari - işlayotgan server ularning jamlanmasini SyncTotals qayta qurguniça
// işlatmaydi (suspendTotals).
func markRetyped(ctx context.Context, tx *sql.Tx, reg *metadata.SchemaRegistry, changes []MigrateChange) (map[string]bool, error) {
	retyped := map[string]bool{}
	for _, c := range changes {
		if c.Kind == MigrateRetypeColumn {
			retyped[c.Table] = true
		}
	}
	var stale []string
	for _, name := range sortedKeys2(reg.Registers) {
		if retyped[RegisterTable(name)] {
			stale = append(stale, RegisterTotalsTable(name))
		}
	}
	for _, name := range sortedKeys2(reg.AccountingRegisters) {
		if retyped[LedgerTable(name)] {
			stale = append(stale, LedgerTotalsTable(name))
		}
	}
	return retyped, markStaleTotals(ctx, tx, stale)
}

const markStaleSQL = "INSERT INTO irmoq_settings (key, value) VALUES ($1, '1') ON CONFLICT (key) DO NOTHING"

// markBehind - harakat jamlanmasiz yozildi (jamlanma hali qurilmagan), demak table belgisi bazada bölişi şart: qurgan
// tranzaksiyaning Commit javobi yöqolgan bölsa jadval tölgan va belgisiz turibdi. Belgi bor bölsa yozilmaydi - parallel
// ötkazişlar bir-birini kutmaydi.
func (t *pgTx) markBehind(ctx context.Context, table string) error {
	if _, ok, err := t.Setting(ctx, storage.TotalsStaleKey+table); err != nil || ok {
		return err
	}
	_, err := t.tx.ExecContext(ctx, markStaleSQL, storage.TotalsStaleKey+table)
	return translateError(err)
}

// rebuild - table jamlanmasini harakatlardan (moves) noldan quradi. Qurilmagan jadvalga belgi OLDINDAN qöyiladi: Commit yiqilib,
// oraliqda yozilgan delta böş jadvalda qolsa, keyingi işga tuşiş uni tayyor deb bilmasin.
func (e *Engine) rebuild(ctx context.Context, moves, table string, state *storage.TotalsState, refill func(context.Context, execQuerier) error) error {
	if !state.Readable() {
		if err := e.ensureSettings(ctx); err != nil {
			return translateError(err)
		}
		if _, err := e.db.ExecContext(ctx, markStaleSQL, storage.TotalsStaleKey+table); err != nil {
			return translateError(err)
		}
	}
	tx, err := e.db.BeginTx(ctx, readCommitted)
	if err != nil {
		return translateError(err)
	}
	defer func() { _ = tx.Rollback() }()
	// Qayta quriş paytida harakat yozilmasin (2026-12-19: Konfigurator "▶" ishlab turgan bazada çaqiradi) - aks holda
	// şu orada ötkazilgan hujjatning deltasi yo ikki marta, yo umuman hisobga olinmay qolardi.
	if _, err := tx.ExecContext(ctx, "LOCK TABLE "+moves+" IN SHARE MODE"); err != nil {
		return translateError(err)
	}
	if err := refill(ctx, tx); err != nil {
		return err
	}
	if err := e.clearStale(ctx, tx, table); err != nil {
		return err
	}
	return translateError(state.Commit(tx.Commit))
}

// staleTotals - belgi qöyilgan jamlanma jadvallari.
func (e *Engine) staleTotals(ctx context.Context) (map[string]bool, error) {
	if err := e.ensureSettings(ctx); err != nil {
		return nil, translateError(err)
	}
	rows, err := e.db.QueryContext(ctx, "SELECT key FROM irmoq_settings WHERE substr(key, 1, $1) = $2", len(storage.TotalsStaleKey), storage.TotalsStaleKey)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, translateError(err)
		}
		out[strings.TrimPrefix(k, storage.TotalsStaleKey)] = true
	}
	return out, translateError(rows.Err())
}

func (e *Engine) clearStale(ctx context.Context, tx *sql.Tx, table string) error {
	if !e.settingsOK.Load() { // pgTx.ensureSettings kabi: puldan ikkinçi ulaniş söralmaydi
		if _, err := tx.ExecContext(ctx, SettingsDDL); err != nil {
			return translateError(err)
		}
	}
	_, err := tx.ExecContext(ctx, "DELETE FROM irmoq_settings WHERE key = $1", storage.TotalsStaleKey+table)
	return translateError(err)
}
