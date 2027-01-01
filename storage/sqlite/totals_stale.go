package sqlite

import (
	"context"
	"database/sql"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Eskirgan jamlanma belgisi (2027-01-01): irmoq_settings dagi storage.TotalsStaleKey (postgres tengdoşi bilan bir xil). Jadvalning
// böş emasligi uning töğriligini bildirmaydi: jamlanma öçirilib, tozalaş yiqilsa (yoki dastur şu orada töxtasa) keyingi
// harakatlar unga tuşmaydi. Belgi migratsiya bilan bitta tranzaksiyada qöyiladi, jadvalni böşatgan yoki qayta qurgan
// tranzaksiya uni oladi.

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
		if _, err := tx.ExecContext(ctx, "INSERT INTO irmoq_settings (key, value) VALUES (?, '1') ON CONFLICT (key) DO NOTHING", storage.TotalsStaleKey+table); err != nil {
			return translateError(err)
		}
	}
	return nil
}

// refillRetyped - turi özgargan harakatlar jadvalining jamlanmasi şu tranzaksiyada qayta quriladi: yumaloqlangan harakatlar
// yiğindisi yiğindining yumaloqlanganiga teng emas. Belgi ham qöyiladi: eski sozlama bilan işlayotgan server ConfigureTotals gaça
// eski aniqlikdagi delta yozişi mumkin. Böş jadval (jamlanma şu migratsiyada yoqilgan) SyncTotals ga qoladi.
func (e *Engine) refillRetyped(ctx context.Context, tx *sql.Tx, reg *metadata.SchemaRegistry, changes []MigrateChange) error {
	retyped := map[string]bool{}
	for _, c := range changes {
		if c.Kind == MigrateRetypeColumn {
			retyped[c.Table] = true
		}
	}
	refill := func(table string, fill func() error) error {
		var filled bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM "+table+")").Scan(&filled); err != nil || !filled {
			return translateError(err)
		}
		if err := fill(); err != nil {
			return err
		}
		return markStaleTotals(ctx, tx, []string{table})
	}
	for _, name := range sortedKeys2(reg.Registers) {
		r := reg.Registers[name]
		if !r.Totals || !retyped[RegisterTable(name)] {
			continue
		}
		tt, err := newTotals(r)
		if err != nil {
			return err
		}
		if err := refill(tt.totalsTable, func() error { return e.refillTotals(ctx, tx, tt) }); err != nil {
			return err
		}
	}
	for _, name := range sortedKeys2(reg.AccountingRegisters) {
		r := reg.AccountingRegisters[name]
		if !r.Totals || !retyped[LedgerTable(name)] {
			continue
		}
		lt, err := newLedgerTotals(r)
		if err != nil {
			return err
		}
		if err := refill(lt.totalsTable, func() error { return e.refillLedgerTotals(ctx, tx, lt) }); err != nil {
			return err
		}
	}
	return nil
}

// staleTotals - belgi qöyilgan jamlanma jadvallari.
func (e *Engine) staleTotals(ctx context.Context) (map[string]bool, error) {
	if err := e.ensureSettings(ctx); err != nil {
		return nil, translateError(err)
	}
	rows, err := e.db.QueryContext(ctx, "SELECT key FROM irmoq_settings WHERE substr(key, 1, ?) = ?", len(storage.TotalsStaleKey), storage.TotalsStaleKey)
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
	if !e.settingsOK.Load() {
		if _, err := tx.ExecContext(ctx, SettingsDDL); err != nil {
			return translateError(err)
		}
	}
	_, err := tx.ExecContext(ctx, "DELETE FROM irmoq_settings WHERE key = ?", storage.TotalsStaleKey+table)
	return translateError(err)
}
