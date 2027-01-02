package standalone

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Saqlash formatini yangilash (B51a, 2026-12-01; 1C "Режим совместимости" ning bir qismi): platforma
// yangilanib `metadata.StorageFormat` oshganda mijozning bazasi YANGI BAZA TALAB QILINMASDAN yangi formatga
// keltiriladi. v0.7.0 (format "3") - boshlang'ich nuqta: undan oldingi sinov bazalari (pilotdan oldingi
// davr) uchun moslik kerak emas, keyingi har bir format uchun esa yangilash qadami MAJBURIY
// (TestFormatUpgradesComplete va AGENTS.md 18-qoida).
//
// Tartib: avval zaxira (`<baza>.before-format-<eski>-<vaqt>.db`, VACUUM INTO), keyin har qadam
// (eski+1 .. joriy) BITTA tranzaksiyada; xato bo'lsa hech narsa o'zgarmaydi va zaxira qoladi.

// baselineStorageFormat - v0.7.0 dagi format: shundan boshlab yangilash qadamlari yoziladi.
const baselineStorageFormat = 3

// formatUpgrade - bazani (format-1) dan formatga keltiruvchi qadam (tranzaksiya ichida).
type formatUpgrade func(ctx context.Context, tx *sql.Tx, reg *metadata.SchemaRegistry) error

// formatUpgrades - kalit: MAQSAD format. Yangi format qo'shilganda shu yerga qadam yoziladi, masalan:
//
//	4: func(ctx context.Context, tx *sql.Tx, reg *metadata.SchemaRegistry) error {
//		_, err := tx.ExecContext(ctx, "ALTER TABLE ... ADD COLUMN ...")
//		return err
//	},
var formatUpgrades = map[int]formatUpgrade{
	// 4 (2026-12-06): hujjat sanasi (1C "Дата документа") - har hujjat jadvalida `date` ustuni va indeksi;
	// eski hujjatlarda o'tkazilganlari harakatlar sanasi, qolganlari yaratilgan vaqt bilan to'ldiriladi.
	4: func(ctx context.Context, tx *sql.Tx, reg *metadata.SchemaRegistry) error {
		_, err := sqlite.EnsureDocumentDates(ctx, tx, reg)
		return err
	},
	// 5 (2027-01-02): yangi versiya maʼlumoti siqib yoziladi (storage/sqlite/versiondata.go). Eski yozuvlar özgarmaydi va avvalgidek
	// öqiladi; raqam faqat eski dastur siqilgan versiyani buzuq deb körsatmasligi uçun oşgan.
	5: func(context.Context, *sql.Tx, *metadata.SchemaRegistry) error { return nil },
}

// upgradeStorageFormat - bazani have formatdan cur formatga keltiradi (have < cur). steps - qadamlar
// (testlarda soxta qadamlar beriladi). Zaxira yo'lini qaytaradi.
func upgradeStorageFormat(ctx context.Context, eng *sqlite.Engine, dbPath string, reg *metadata.SchemaRegistry, have, cur int, steps map[int]formatUpgrade, now time.Time, logf func(string, ...any)) (string, error) {
	for f := have + 1; f <= cur; f++ {
		if steps[f] == nil {
			return "", fmt.Errorf("%s: saqlash formatini %d dan %d ga yangilash qadami dasturda yo'q (dastur xatosi); baza o'zgartirilmadi", dbPath, f-1, f)
		}
	}
	base := strings.TrimSuffix(dbPath, filepath.Ext(dbPath))
	backup, err := sqlite.Backup(ctx, dbPath, fmt.Sprintf("%s.before-format-%d-%s.db", base, have, strings.ReplaceAll(now.Format("20060102-150405.000"), ".", "-")), now)
	if err != nil {
		return "", fmt.Errorf("%s: yangilashdan oldin zaxira olinmadi, baza o'zgartirilmadi: %w", dbPath, err)
	}
	tx, err := eng.DB().BeginTx(ctx, nil)
	if err != nil {
		return backup, err
	}
	defer func() { _ = tx.Rollback() }()
	for f := have + 1; f <= cur; f++ {
		if err := steps[f](ctx, tx, reg); err != nil {
			return backup, fmt.Errorf("%s: saqlash formatini %d dan %d ga yangilashda xato, baza o'zgartirilmadi (zaxira: %s): %w", dbPath, f-1, f, backup, err)
		}
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO "+metaTable+" (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value", metaStorageFormat, strconv.Itoa(cur)); err != nil {
		return backup, err
	}
	if err := tx.Commit(); err != nil {
		return backup, err
	}
	eng.ForgetColumns()
	logf("saqlash formati yangilandi: %d -> %d (zaxira: %s)", have, cur, backup)
	return backup, nil
}

// formatRollbackError - şu oçişda saqlaş formati yangilangan, keyingi moslaştiriş esa xato bergan (checkSchemaVersion).
type formatRollbackError struct {
	backup string
	err    error
}

func (e *formatRollbackError) Error() string { return e.err.Error() }
func (e *formatRollbackError) Unwrap() error { return e.err }

// restore - bazani format yangilanişidan oldingi zaxiradan tiklaydi (ulanişlar yopilgan bölişi şart). Muvaffaqiyatsiz
// holat ".before-restore-..." nomi bilan saqlanadi. Qaytgan xato asl sababni ham, tiklaş natijasini ham aytadi.
func (e *formatRollbackError) restore(ctx context.Context, dbPath string, logf func(string, ...any)) error {
	moved, rerr := sqlite.Restore(ctx, e.backup, dbPath, time.Now())
	if rerr != nil {
		return fmt.Errorf("%w; baza saqlaş formati yangilanişidan oldingi holatga TIKLANMADI (%v) - uni qöl bilan tiklang: %s", e.err, rerr, e.backup)
	}
	logf("baza saqlaş formati yangilanişidan oldingi holatga tiklandi: %s (muvaffaqiyatsiz holat: %s)", e.backup, moved)
	return fmt.Errorf("%w; baza saqlaş formati yangilanişidan oldingi holatga avtomatik tiklandi (eski dastur uni oçadi; zaxira: %s, muvaffaqiyatsiz holat: %s)", e.err, e.backup, moved)
}
