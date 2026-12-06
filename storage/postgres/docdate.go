package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// EnsureDocumentDates - hujjat sanasi (2026-12-06, 1C "Дата документа") yo'q bazani to'ldiradi:
// sqlite.EnsureDocumentDates bilan bir xil qoida (ustun va indeks qo'shiladi; bo'sh qiymat o'tkazilgan
// hujjatda harakatlarining eng erta sanasi, qolganlarida yaratilgan vaqtning "devor soati"). Idempotent,
// bitta tranzaksiyada. Jadvali yo'q hujjat turi o'tkazib yuboriladi. Qaytadi: to'ldirilgan qatorlar soni.
func (e *Engine) EnsureDocumentDates(ctx context.Context, reg *metadata.SchemaRegistry) (int, error) {
	tx, err := e.DB().BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	names := make([]string, 0, len(reg.Documents))
	for n := range reg.Documents {
		names = append(names, n)
	}
	sort.Strings(names)
	filled := 0
	for _, name := range names {
		doc := reg.Documents[name]
		table := DocumentTable(name)
		ok, err := pgTableExists(ctx, tx, table)
		if err != nil {
			return 0, err
		}
		if !ok {
			continue
		}
		// Ustun holati: yo'q ("") yoki is_nullable YES/NO. Majburiy bo'lsa (yangi yoki avval tayyorlangan baza)
		// faqat indeks tekshiriladi - har ishga tushishda jadval qayta ko'rilmaydi.
		var nullable string
		if err := tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(is_nullable), '') FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = $1 AND column_name = $2",
			table, metadata.DocumentDateColumn).Scan(&nullable); err != nil {
			return 0, fmt.Errorf("%s: ustun holati o'qilmadi: %w", table, err)
		}
		if nullable == "NO" {
			if _, err := tx.ExecContext(ctx, fmt.Sprintf("CREATE INDEX IF NOT EXISTS %s ON %s (%s)",
				safeIdent("idx", table, metadata.DocumentDateColumn), table, metadata.DocumentDateColumn)); err != nil {
				return 0, fmt.Errorf("%s: hujjat sanasi indeksi yaratilmadi: %w", table, err)
			}
			continue
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s ADD COLUMN IF NOT EXISTS %s TIMESTAMPTZ", table, metadata.DocumentDateColumn)); err != nil {
			return 0, fmt.Errorf("%s: hujjat sanasi ustuni qo'shilmadi: %w", table, err)
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("CREATE INDEX IF NOT EXISTS %s ON %s (%s)",
			safeIdent("idx", table, metadata.DocumentDateColumn), table, metadata.DocumentDateColumn)); err != nil {
			return 0, fmt.Errorf("%s: hujjat sanasi indeksi yaratilmadi: %w", table, err)
		}

		// O'tkazilgan hujjatlar: harakatlarning eng erta sanasi.
		var parts []string
		addMov := func(mt string) error {
			ok, err := pgTableExists(ctx, tx, mt)
			if err == nil && ok {
				parts = append(parts, fmt.Sprintf("SELECT MIN(period) AS p FROM %s WHERE recorder_id = d.id AND recorder_type = $1", mt))
			}
			return err
		}
		for _, r := range doc.PostRegisterDefs() {
			if err := addMov(RegisterTable(r.Name)); err != nil {
				return 0, err
			}
		}
		for _, l := range doc.PostLedgerDefs() {
			if err := addMov(LedgerTable(l.Name)); err != nil {
				return 0, err
			}
		}
		for _, ir := range doc.PostInfoRegisterDefs() {
			if ir.Periodic {
				if err := addMov(InfoRegisterTable(ir.Name)); err != nil {
					return 0, err
				}
			}
		}
		if len(parts) > 0 {
			res, err := tx.ExecContext(ctx, fmt.Sprintf(
				"UPDATE %s AS d SET %s = (SELECT MIN(p) FROM (%s) AS m) WHERE d.%s IS NULL AND d.posted",
				table, metadata.DocumentDateColumn, strings.Join(parts, " UNION ALL "), metadata.DocumentDateColumn), doc.Name)
			if err != nil {
				return 0, fmt.Errorf("%s: o'tkazilgan hujjatlar sanasi yozilmadi: %w", table, err)
			}
			n, _ := res.RowsAffected()
			filled += int(n)
		}

		// Qolganlari (o'tkazilmagan yoki harakatsiz): yaratilgan vaqtning devor soati (dastur mahalliy vaqti).
		rows, err := tx.QueryContext(ctx, fmt.Sprintf("SELECT id, created_at FROM %s WHERE %s IS NULL", table, metadata.DocumentDateColumn))
		if err != nil {
			return 0, err
		}
		type rec struct {
			id      string
			created time.Time
		}
		var rest []rec
		for rows.Next() {
			var r rec
			if err := rows.Scan(&r.id, &r.created); err != nil {
				rows.Close()
				return 0, err
			}
			rest = append(rest, r)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return 0, err
		}
		upd := fmt.Sprintf("UPDATE %s SET %s = $1 WHERE id = $2", table, metadata.DocumentDateColumn)
		for _, r := range rest {
			if _, err := tx.ExecContext(ctx, upd, metadata.WallClock(r.created), r.id); err != nil {
				return 0, fmt.Errorf("%s: hujjat sanasi yozilmadi: %w", table, err)
			}
			filled++
		}
		// Yangi bazadagi kabi: majburiy va zaxira qiymatli (to'ldirilgandan KEYIN - aks holda ADD COLUMN
		// DEFAULT bilan barcha eski qatorlarga joriy vaqt yozilardi).
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s SET DEFAULT %s, ALTER COLUMN %s SET NOT NULL",
			table, metadata.DocumentDateColumn, pgDocDateDefault, metadata.DocumentDateColumn)); err != nil {
			return 0, fmt.Errorf("%s: hujjat sanasi ustuni majburiy qilinmadi: %w", table, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return filled, nil
}

func pgTableExists(ctx context.Context, tx *sql.Tx, table string) (bool, error) {
	var ok bool
	err := tx.QueryRowContext(ctx, "SELECT to_regclass($1) IS NOT NULL", table).Scan(&ok)
	return ok, err
}
