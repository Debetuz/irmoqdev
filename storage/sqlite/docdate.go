package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// EnsureDocumentDates - hujjat sanasi (2026-12-06, 1C "Дата документа", saqlash formati 4) yo'q bazani
// to'ldiradi: har hujjat jadvaliga `date` ustuni (yo'q bo'lsa) va indeksi qo'shiladi, bo'sh qiymatlar
// to'ldiriladi - o'tkazilgan hujjatda harakatlarining eng erta sanasi (registr, buxgalteriya va periodik
// ma'lumot registri), qolganlarida yaratilgan vaqtning "devor soati". Idempotent: hamma narsa joyida bo'lsa
// hech narsa o'zgarmaydi. Jadvali hali yo'q hujjat turi o'tkazib yuboriladi (uni DDL yaratadi).
// Qaytadi: to'ldirilgan qatorlar soni.
func EnsureDocumentDates(ctx context.Context, db execQuerier, reg *metadata.SchemaRegistry) (int, error) {
	names := make([]string, 0, len(reg.Documents))
	for n := range reg.Documents {
		names = append(names, n)
	}
	sort.Strings(names)
	filled := 0
	for _, name := range names {
		doc := reg.Documents[name]
		table := DocumentTable(name)
		ok, err := sqliteTableExists(ctx, db, table)
		if err != nil || !ok {
			if err != nil {
				return filled, err
			}
			continue
		}
		var has int
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?", table, metadata.DocumentDateColumn).Scan(&has); err != nil {
			return filled, fmt.Errorf("%s: ustunlar o'qilmadi: %w", table, err)
		}
		if has == 0 {
			if _, err := db.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, metadata.DocumentDateColumn, declTimestamp)); err != nil {
				return filled, fmt.Errorf("%s: hujjat sanasi ustuni qo'shilmadi: %w", table, err)
			}
		}
		if _, err := db.ExecContext(ctx, fmt.Sprintf("CREATE INDEX IF NOT EXISTS %s ON %s (%s)",
			safeIdent("idx", table, metadata.DocumentDateColumn), table, metadata.DocumentDateColumn)); err != nil {
			return filled, fmt.Errorf("%s: hujjat sanasi indeksi yaratilmadi: %w", table, err)
		}
		n, err := fillDocumentDates(ctx, db, doc, table)
		filled += n
		if err != nil {
			return filled, err
		}
	}
	return filled, nil
}

func sqliteTableExists(ctx context.Context, db execQuerier, table string) (bool, error) {
	var n int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?", table).Scan(&n); err != nil {
		return false, err
	}
	return n > 0, nil
}

// fillDocumentDates - `date` bo'sh qatorlarni to'ldiradi (qarang EnsureDocumentDates).
func fillDocumentDates(ctx context.Context, db execQuerier, doc *metadata.DocumentDef, table string) (int, error) {
	type row struct {
		id, created string
		posted      bool
	}
	rs, err := db.QueryContext(ctx, fmt.Sprintf("SELECT id, created_at, posted FROM %s WHERE %s IS NULL", table, metadata.DocumentDateColumn))
	if err != nil {
		return 0, fmt.Errorf("%s: o'qilmadi: %w", table, err)
	}
	var rows []row
	for rs.Next() {
		var r row
		var created sql.NullString
		if err := rs.Scan(&r.id, &created, &r.posted); err != nil {
			rs.Close()
			return 0, err
		}
		r.created = created.String
		rows = append(rows, r)
	}
	rs.Close()
	if err := rs.Err(); err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, nil
	}

	// O'tkazilgan hujjatlar: harakatlarning eng erta sanasi (matn - bir xil formatda, leksik MIN to'g'ri).
	var movTables []string
	for _, r := range doc.PostRegisterDefs() {
		movTables = append(movTables, RegisterTable(r.Name))
	}
	for _, l := range doc.PostLedgerDefs() {
		movTables = append(movTables, LedgerTable(l.Name))
	}
	for _, ir := range doc.PostInfoRegisterDefs() {
		if ir.Periodic {
			movTables = append(movTables, InfoRegisterTable(ir.Name))
		}
	}
	earliest := map[string]string{}
	for _, mt := range movTables {
		if ok, err := sqliteTableExists(ctx, db, mt); err != nil {
			return 0, err
		} else if !ok {
			continue
		}
		mr, err := db.QueryContext(ctx, fmt.Sprintf("SELECT recorder_id, MIN(period) FROM %s WHERE recorder_type = ? GROUP BY recorder_id", mt), doc.Name)
		if err != nil {
			return 0, fmt.Errorf("%s: harakatlar o'qilmadi: %w", mt, err)
		}
		for mr.Next() {
			var id string
			var p sql.NullString
			if err := mr.Scan(&id, &p); err != nil {
				mr.Close()
				return 0, err
			}
			if p.Valid && (earliest[id] == "" || p.String < earliest[id]) {
				earliest[id] = p.String
			}
		}
		mr.Close()
		if err := mr.Err(); err != nil {
			return 0, err
		}
	}

	upd := fmt.Sprintf("UPDATE %s SET %s = ? WHERE id = ?", table, metadata.DocumentDateColumn)
	n := 0
	for _, r := range rows {
		v := ""
		if r.posted {
			v = earliest[r.id]
		}
		if v == "" {
			t, err := time.Parse(time.RFC3339Nano, r.created)
			if err != nil {
				t = time.Now()
			}
			v = formatTime(metadata.WallClock(t))
		}
		if _, err := db.ExecContext(ctx, upd, v, r.id); err != nil {
			return n, fmt.Errorf("%s: hujjat sanasi yozilmadi: %w", table, err)
		}
		n++
	}
	return n, nil
}

// EnsureDocumentDates - Engine ustidan (`irmoq run` ishga tushishi): bitta yozuv tranzaksiyasida, keyin
// ustunlar keshi tozalanadi.
func (e *Engine) EnsureDocumentDates(ctx context.Context, reg *metadata.SchemaRegistry) (int, error) {
	tx, err := e.DB().BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	n, err := EnsureDocumentDates(ctx, tx, reg)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, translateError(err)
	}
	tables := make([]string, 0, len(reg.Documents))
	for name := range reg.Documents {
		tables = append(tables, DocumentTable(name))
	}
	e.forgetColumns(tables...)
	return n, nil
}

// ForgetColumns - ustunlar keshini to'liq tozalaydi (jadval tuzilishi Engine'dan tashqarida, masalan saqlash
// formatini yangilash tranzaksiyasida o'zgarganda).
func (e *Engine) ForgetColumns() {
	e.mu.Lock()
	clear(e.cols)
	e.colsGen++
	e.mu.Unlock()
}
