package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/storage"
)

// COMMIT javobi yöqolsa (aloqa uzildi, server qayta işga tuşdi) migratsiya saqlangan bölişi ham mumkin. Avval çaqiruvçi buni
// "heç narsa saqlanmadi" deb bilardi: "▶" eski reyestrda qolar, keyingi yozuvlar esa yöq ustunga murojaat qilardi. Endi
// migratsiya tranzaksiyasi öz belgisini irmoq_settings ga yozadi va Commit xatosida şu belgi yangi ulanişdan qidiriladi.

const migrationsKey = "migrations_done" // oxirgi migratsiyalar belgilari, yangisi oldinda

// commitChecks - belgini neça marta qidiriş (oraliq 1 soniya): baza şunça vaqtda qaytmasa natija nomaʼlum.
var commitChecks = 10

// commitMigration - migratsiya tranzaksiyasini yakunlaydi: nil - saqlandi, storage.ErrCommitUnknown - nomaʼlum, boşqasi -
// saqlanmadi.
func commitMigration(ctx context.Context, db *sql.DB, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, SettingsDDL); err != nil {
		return translateError(err)
	}
	id := uuid.NewString()
	// Bir neçta belgi saqlanadi: şu orada boşqa server ham migratsiya qilsa, bizniki yöqolmaydi.
	if _, err := tx.ExecContext(ctx, `INSERT INTO irmoq_settings (key, value) VALUES ($1, $2)
ON CONFLICT (key) DO UPDATE SET value = left(EXCLUDED.value || ' ' || irmoq_settings.value, 740)`, migrationsKey, id); err != nil {
		return translateError(err)
	}
	err := tx.Commit()
	if err == nil {
		return nil
	}
	err = translateError(err)
	ctx = context.WithoutCancel(ctx)
	for i := range commitChecks {
		if i > 0 {
			time.Sleep(time.Second)
		}
		saved, cerr := migrationSaved(ctx, db, id)
		if cerr == nil && saved {
			return nil
		}
		if cerr == nil {
			return err
		}
	}
	return fmt.Errorf("%w: %w", storage.ErrCommitUnknown, err)
}

// migrationSaved - belgi bazadami. lockSchema öşa tranzaksiya tugaşini kutadi: server uni hali yakunlayotgan bölişi mumkin.
func migrationSaved(ctx context.Context, db *sql.DB, id string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	tx, err := db.BeginTx(ctx, readCommitted)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockSchema(ctx, tx); err != nil {
		return false, err
	}
	if ok, err := tableExists(ctx, tx, "irmoq_settings"); err != nil || !ok {
		return false, err
	}
	var have sql.NullString
	if err := tx.QueryRowContext(ctx, "SELECT MAX(value) FROM irmoq_settings WHERE key = $1", migrationsKey).Scan(&have); err != nil {
		return false, err
	}
	return strings.Contains(have.String, id), nil
}
