package postgres

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Debetuz/irmoqdev/storage"
)

// Tizim sozlamalari (2026-12-01, storage.SettingsStore): irmoq_settings jadvali birinchi
// murojaatda yaratiladi (sxema DDL'iga kirmaydi).
const SettingsDDL = "CREATE TABLE IF NOT EXISTS irmoq_settings (key TEXT PRIMARY KEY, value TEXT NOT NULL)"

func (e *Engine) ensureSettings(ctx context.Context) error {
	if e.settingsOK.Load() {
		return nil
	}
	e.settingsMu.Lock()
	defer e.settingsMu.Unlock()
	if e.settingsOK.Load() {
		return nil
	}
	if _, err := e.db.ExecContext(ctx, SettingsDDL); err != nil {
		return err // keyingi çaqiruvda yana urinadi: birinçi sörov uzilgani eslab qolinmasin
	}
	e.settingsOK.Store(true)
	return nil
}

// Setting — storage.SettingsStore.
func (e *Engine) Setting(ctx context.Context, key string) (string, bool, error) {
	if err := e.ensureSettings(ctx); err != nil {
		return "", false, err
	}
	var v string
	err := e.db.QueryRowContext(ctx, "SELECT value FROM irmoq_settings WHERE key = $1", key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return v, true, nil
}

// SetSetting — storage.SettingsStore.
func (e *Engine) SetSetting(ctx context.Context, key, value string) error {
	if err := e.ensureSettings(ctx); err != nil {
		return err
	}
	if storage.GuardedSetting(key) {
		// Taqiqlaş sanasi va ketma-ketlik: ötkaziş tranzaksiyalari şu sozlamani umumiy qulf bilan öqiydi - yozuv
		// yolg'iz qulf bilan, ular tugagunça kutadi (tekşiruv №9).
		tx, err := e.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", storage.SettingsAdvisoryKey); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO irmoq_settings (key, value) VALUES ($1, $2) ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value", key, value); err != nil {
			return err
		}
		return tx.Commit()
	}
	_, err := e.db.ExecContext(ctx, "INSERT INTO irmoq_settings (key, value) VALUES ($1, $2) ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value", key, value)
	return err
}

// AllSettings — storage.SettingsLister (ko'chirish uchun: barcha kalitlar).
func (e *Engine) AllSettings(ctx context.Context) (map[string]string, error) {
	if err := e.ensureSettings(ctx); err != nil {
		return nil, err
	}
	rows, err := e.db.QueryContext(ctx, "SELECT key, value FROM irmoq_settings")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}
