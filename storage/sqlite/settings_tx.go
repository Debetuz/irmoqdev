package sqlite

import (
	"context"
	"database/sql"
	"errors"
)

// Tranzaksiya içidagi sozlamalar (2026-12-20, tekşiruv №9) - PostgreSQL tengdoşi. SQLite'da yozuvçi bitta
// (BEGIN IMMEDIATE), şuning uçun qulf kerak emas: tranzaksiya içida öqilgan qiymatni Commit'gaça hech kim özgartira olmaydi.

// GuardSettings - storage.SettingsGuard (SQLite'da hech narsa qilmaydi).
func (t *sqliteTx) GuardSettings(ctx context.Context, exclusive bool) error { return nil }

// Setting - storage.SettingsStore (tranzaksiya içida). Jadval yöq bölsa - qiymat yöq.
func (t *sqliteTx) Setting(ctx context.Context, key string) (string, bool, error) {
	if _, err := t.tx.ExecContext(ctx, settingsDDL); err != nil {
		return "", false, translateError(err)
	}
	var v string
	err := t.tx.QueryRowContext(ctx, "SELECT value FROM irmoq_settings WHERE key = ?", key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, translateError(err)
	}
	return v, true, nil
}

// SetSetting - storage.SettingsStore (tranzaksiya içida).
func (t *sqliteTx) SetSetting(ctx context.Context, key, value string) error {
	if _, err := t.tx.ExecContext(ctx, settingsDDL); err != nil {
		return translateError(err)
	}
	_, err := t.tx.ExecContext(ctx, "INSERT INTO irmoq_settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value", key, value)
	return translateError(err)
}
