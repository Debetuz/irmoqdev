package sqlite

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/internal/diskfree"
	"github.com/Debetuz/irmoqdev/metadata"
)

// RestoreReport - zaxira nusxani tiklab tekşirish natijasi (2026-12-07, B77).
type RestoreReport struct {
	File          string    `json:"file"`
	Size          int64     `json:"size"`
	CheckedAt     time.Time `json:"checked_at"`
	DurationMS    int64     `json:"duration_ms"`
	SchemaVersion string    `json:"schema_version,omitempty"`
	StorageFormat string    `json:"storage_format,omitempty"`
	Tables        int       `json:"tables"`
	Rows          int64     `json:"rows"`
	Documents     int64     `json:"documents"`
	Movements     int64     `json:"movements"`
	FKViolations  int       `json:"fk_violations"`
	TotalsChecked bool      `json:"totals_checked"`
	TotalsBad     int       `json:"totals_bad"`
	OK            bool      `json:"ok"`
	Error         string    `json:"error,omitempty"`
}

// Summary - qisqa matn (holat va jurnal uchun).
func (r RestoreReport) Summary() string {
	if !r.OK {
		return "XATO: " + r.Error
	}
	s := fmt.Sprintf("tiklandi va tekshirildi: %d jadval, %d qator (%d hujjat, %d harakat)", r.Tables, r.Rows, r.Documents, r.Movements)
	if r.TotalsChecked {
		s += ", jamlanmalar mos"
	}
	return s
}

// VerifyRestore - zaxira nusxani vaqtinchalik papkaga tiklaydi (nusxa ustida, asl fayl o'zgarmaydi) va to'liq
// ochib tekshiradi: butunlik (integrity_check), IRMOQ bazasi ekani, xizmat ma'lumoti, har jadvalni o'qish
// (qatorlar soni), tashqi kalitlar (foreign_key_check); reg berilsa - registr jamlanmalari harakatlar bilan
// solishtiriladi (CheckTotals). Natija xatoda ham to'ldiriladi (OK=false, Error).
func VerifyRestore(ctx context.Context, backupPath string, reg *metadata.SchemaRegistry) (RestoreReport, error) {
	start := time.Now()
	rep := RestoreReport{File: filepath.Base(backupPath), CheckedAt: start.UTC()}
	fail := func(err error) (RestoreReport, error) {
		rep.Error = err.Error()
		rep.DurationMS = time.Since(start).Milliseconds()
		return rep, err
	}
	st, err := os.Stat(backupPath)
	if err != nil {
		return fail(fmt.Errorf("zaxira fayli topilmadi: %w", err))
	}
	rep.Size = st.Size()
	if err := verifyDB(ctx, backupPath); err != nil {
		return fail(err)
	}
	if err := requireIRMOQ(ctx, backupPath); err != nil {
		return fail(err)
	}
	// Sinov nusxasi vaqtinça papkaga yoziladi. Unda joy yetmasa (sistema diski tölgan) - zaxira yoniga, u yerda ham bölmasa - xato:
	// sistema diski oxirigaça töldirilmaydi.
	root := ""
	if diskfree.Require(os.TempDir(), 2*rep.Size) != nil {
		root = filepath.Dir(backupPath)
		if err := diskfree.Require(root, rep.Size); err != nil {
			return fail(err)
		}
	}
	dir, err := os.MkdirTemp(root, "irmoq-restore-check-*")
	if err != nil {
		return fail(err)
	}
	defer os.RemoveAll(dir)
	target := filepath.Join(dir, "restored.db")
	if err := copyFile(backupPath, target); err != nil {
		return fail(fmt.Errorf("tiklash (nusxalash): %w", err))
	}
	eng, err := Open(target)
	if err != nil {
		return fail(fmt.Errorf("tiklangan bazani ochib bo'lmadi: %w", err))
	}
	defer eng.Close()
	db := eng.DB()
	var hasMeta int
	_ = db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type='table' AND name='irmoq_meta'").Scan(&hasMeta)
	if hasMeta > 0 {
		_ = db.QueryRowContext(ctx, "SELECT value FROM irmoq_meta WHERE key='schema_version'").Scan(&rep.SchemaVersion)
		_ = db.QueryRowContext(ctx, "SELECT value FROM irmoq_meta WHERE key='storage_format'").Scan(&rep.StorageFormat)
	}
	rows, err := db.QueryContext(ctx, "SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite!_%' ESCAPE '!' ORDER BY name")
	if err != nil {
		return fail(err)
	}
	var tables []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			rows.Close()
			return fail(err)
		}
		tables = append(tables, n)
	}
	rows.Close()
	docTables := map[string]bool{}
	if reg != nil {
		for name := range reg.Documents {
			docTables[DocumentTable(name)] = true
		}
	}
	for _, tb := range tables {
		var n int64
		if err := db.QueryRowContext(ctx, `SELECT count(*) FROM "`+strings.ReplaceAll(tb, `"`, `""`)+`"`).Scan(&n); err != nil {
			return fail(fmt.Errorf("%s jadvali o'qilmadi: %w", tb, err))
		}
		rep.Tables++
		rep.Rows += n
		switch {
		case docTables[tb]:
			rep.Documents += n
		case strings.HasPrefix(tb, "register_") || strings.HasPrefix(tb, "ledger_"):
			rep.Movements += n
		}
	}
	fk, err := db.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return fail(err)
	}
	for fk.Next() {
		rep.FKViolations++
	}
	fk.Close()
	if rep.FKViolations > 0 {
		return fail(fmt.Errorf("tashqi kalitlar buzilgan: %d qator mavjud bo'lmagan yozuvga havola qiladi", rep.FKViolations))
	}
	if reg != nil {
		if err := eng.ConfigureTotals(reg); err == nil {
			bad, err := eng.CheckTotals(ctx)
			if err != nil {
				return fail(fmt.Errorf("jamlanmalarni tekshirib bo'lmadi: %w", err))
			}
			rep.TotalsChecked = true
			rep.TotalsBad = len(bad)
			if len(bad) > 0 {
				return fail(fmt.Errorf("registr jamlanmalari harakatlarga mos emas (%d ta farq) - tiklangandan keyin `-totals rebuild` kerak bo'ladi", len(bad)))
			}
		}
	}
	rep.OK = true
	rep.DurationMS = time.Since(start).Milliseconds()
	return rep, nil
}
