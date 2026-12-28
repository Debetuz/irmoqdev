package postgres

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Debetuz/irmoqdev/storage"
)

// Tranzaksiya içidagi sozlamalar (2026-12-20, tekşiruv №9): ötkaziş va ötkazişdan çiqariş taqiqlaş sanasini va
// ketma-ketlik belgisini Commit'dan oldin şu tranzaksiyada qayta öqiydi, davr yopuvçi hujjat esa taqiqlaş sanasini
// şu tranzaksiyada yozadi (avval Commit'dan keyin alohida yozilardi va yiqilsa davr yopilmay qolardi).

// GuardSettings - storage.SettingsGuard: umumiy (yoki yolg'iz) advisory qulf; yozuvçi - SetSetting - yolg'iz qulf oladi.
func (t *pgTx) GuardSettings(ctx context.Context, exclusive bool) error {
	q := "SELECT pg_advisory_xact_lock_shared($1)"
	if exclusive {
		q = "SELECT pg_advisory_xact_lock($1)"
	}
	_, err := t.tx.ExecContext(ctx, q, storage.SettingsAdvisoryKey)
	return translateError(err)
}

// ensureSettings - odatda jadval bor: sozlama tranzaksiyadan oldin ham öqiladi (storage.CheckPeriodLock). Bölmasa şu
// tranzaksiyaning özida yaratiladi: Engine orqali yaratiş puldan ikkinçi ulaniş sörardi (AGENTS 73).
func (t *pgTx) ensureSettings(ctx context.Context) error {
	if t.e.settingsOK.Load() {
		return nil
	}
	_, err := t.tx.ExecContext(ctx, SettingsDDL)
	return translateError(err)
}

// Setting - storage.SettingsStore (tranzaksiya içida).
func (t *pgTx) Setting(ctx context.Context, key string) (string, bool, error) {
	if err := t.ensureSettings(ctx); err != nil {
		return "", false, err
	}
	var v string
	err := t.tx.QueryRowContext(ctx, "SELECT value FROM irmoq_settings WHERE key = $1", key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, translateError(err)
	}
	return v, true, nil
}

// SetSetting - storage.SettingsStore (tranzaksiya içida; yozuvçi sifatida yolg'iz qulf).
func (t *pgTx) SetSetting(ctx context.Context, key, value string) error {
	if err := t.ensureSettings(ctx); err != nil {
		return err
	}
	if storage.GuardedSetting(key) {
		if _, err := t.tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", storage.SettingsAdvisoryKey); err != nil {
			return translateError(err)
		}
	}
	_, err := t.tx.ExecContext(ctx, "INSERT INTO irmoq_settings (key, value) VALUES ($1, $2) ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value", key, value)
	return translateError(err)
}
