// Package outboxsql — `irmoq_outbox` jadvali bilan ishlash (storage.OutboxStore / OutboxTx), SQLite va PostgreSQL uchun
// umumiy (2026-12-07). SQL ikkala dialektda bir xil; farq faqat parametr belgisida (`?` / `$n`) - Rebind orqali.
// Vaqtlar - Unix millisekundlar (BIGINT), sarlavhalar - JSON matn.
package outboxsql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Debetuz/irmoqdev/storage"
)

// DB — *sql.DB va *sql.Tx umumiy qismi.
type DB interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Dialect — backend farqlari.
type Dialect struct {
	Rebind  func(string) string // `?` -> backend belgisi
	Exists  string              // jadval borligini qaytaradigan so'rov (bitta bool/int ustun)
	IntType string              // BIGINT / INTEGER
}

// DDL — jadval va indekslar.
func DDL(d Dialect) []string {
	it := d.IntType
	return []string{
		"CREATE TABLE IF NOT EXISTS irmoq_outbox (id TEXT PRIMARY KEY, endpoint TEXT NOT NULL, method TEXT NOT NULL, path TEXT NOT NULL, " +
			"body TEXT NOT NULL, headers TEXT NOT NULL, msg_key TEXT NOT NULL, recorder_type TEXT NOT NULL, recorder_id TEXT NOT NULL, " +
			"status TEXT NOT NULL, attempts " + it + " NOT NULL, next_at " + it + " NOT NULL, locked_until " + it + " NOT NULL, " +
			"last_error TEXT NOT NULL, resp_status " + it + " NOT NULL, resp_body TEXT NOT NULL, created_at " + it + " NOT NULL, sent_at " + it + ")",
		"CREATE INDEX IF NOT EXISTS idx_irmoq_outbox_due ON irmoq_outbox (status, next_at)",
		"CREATE INDEX IF NOT EXISTS idx_irmoq_outbox_recorder ON irmoq_outbox (recorder_id)",
		"CREATE INDEX IF NOT EXISTS idx_irmoq_outbox_key ON irmoq_outbox (endpoint, msg_key)",
	}
}

const cols = "id, endpoint, method, path, body, headers, msg_key, recorder_type, recorder_id, status, attempts, next_at, last_error, resp_status, resp_body, created_at, sent_at"

const maxRespBody = 4000

func ms(t time.Time) int64 { return t.UnixMilli() }

func fromMS(v int64) time.Time { return time.UnixMilli(v).UTC() }

func scan(rows interface{ Scan(...any) error }) (storage.OutboxMessage, error) {
	var m storage.OutboxMessage
	var hdr string
	var attempts, next, respStatus, created int64
	var sent sql.NullInt64
	if err := rows.Scan(&m.ID, &m.Endpoint, &m.Method, &m.Path, &m.Body, &hdr, &m.Key, &m.RecorderType, &m.RecorderID, &m.Status,
		&attempts, &next, &m.LastError, &respStatus, &m.RespBody, &created, &sent); err != nil {
		return m, err
	}
	if hdr != "" && hdr != "{}" {
		_ = json.Unmarshal([]byte(hdr), &m.Headers)
	}
	m.Attempts, m.NextAt, m.RespStatus, m.CreatedAt = int(attempts), fromMS(next), int(respStatus), fromMS(created)
	if sent.Valid {
		t := fromMS(sent.Int64)
		m.SentAt = &t
	}
	return m, nil
}

func queryAll(ctx context.Context, db DB, q string, args ...any) ([]storage.OutboxMessage, error) {
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []storage.OutboxMessage
	for rows.Next() {
		m, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// Exists — jadval bormi.
func Exists(ctx context.Context, db DB, d Dialect) (bool, error) {
	var ok bool
	if err := db.QueryRowContext(ctx, d.Exists).Scan(&ok); err != nil {
		return false, err
	}
	return ok, nil
}

// Put — storage.OutboxTx.PutOutbox.
func Put(ctx context.Context, db DB, d Dialect, msgs []storage.OutboxMessage) (int, error) {
	n := 0
	for _, m := range msgs {
		hdr := "{}"
		if len(m.Headers) > 0 {
			b, err := json.Marshal(m.Headers)
			if err != nil {
				return n, err
			}
			hdr = string(b)
		}
		if m.Key != "" {
			// Şu kalitli xabar hozir yölda, hujjati esa bekor qilinib darhol qayta ötkazildi (CancelFor): u yana kutiladi, aks holda ikkita
			// ketardi. Mazmuni yangisiniki: hali yuborilmagan bölsa yoki urinişi yiqilsa tuzatilgani ketadi.
			if _, err := db.ExecContext(ctx, d.Rebind("UPDATE irmoq_outbox SET status = ?, last_error = '', method = ?, path = ?, body = ?, headers = ?, recorder_type = ?, recorder_id = ? "+
				"WHERE endpoint = ? AND msg_key = ? AND status = ? AND locked_until > ?"),
				storage.OutboxSending, m.Method, m.Path, m.Body, hdr, m.RecorderType, m.RecorderID, m.Endpoint, m.Key, storage.OutboxCanceled, ms(m.CreatedAt)); err != nil {
				return n, err
			}
			var c int64
			if err := db.QueryRowContext(ctx, d.Rebind("SELECT COUNT(*) FROM irmoq_outbox WHERE endpoint = ? AND msg_key = ? AND status IN (?, ?, ?)"),
				m.Endpoint, m.Key, storage.OutboxPending, storage.OutboxSending, storage.OutboxSent).Scan(&c); err != nil {
				return n, err
			}
			if c > 0 {
				continue
			}
		}
		if _, err := db.ExecContext(ctx, d.Rebind("INSERT INTO irmoq_outbox ("+cols+", locked_until) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, '', 0, '', ?, NULL, 0)"),
			m.ID, m.Endpoint, m.Method, m.Path, m.Body, hdr, m.Key, m.RecorderType, m.RecorderID, storage.OutboxPending, ms(m.NextAt), ms(m.CreatedAt)); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// storable - taşqi matnni saqlaşga yaroqli qiladi: nol bayt olinadi, UTF-8 bölmagan qismi "\uFFFD" bölib qoladi (PostgreSQL ikkalasini
// ham rad etadi), uzuni harf çegarasida kesiladi.
func storable(s string) string {
	s = strings.ToValidUTF8(strings.ReplaceAll(s, "\x00", ""), "\uFFFD")
	if len(s) <= maxRespBody {
		return s
	}
	n := maxRespBody
	for !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// CancelFor - storage.OutboxTx.CancelOutboxFor. Yuborilayotgan (sending) xabar ham bekor böladi: urinişi yiqilsa yoki dastur töxtab
// qolsa navbatga qaytmaydi, yetib borsa Finish uni "sent" qiladi.
func CancelFor(ctx context.Context, db DB, d Dialect, recorderType, recorderID string) (int, error) {
	if ok, err := Exists(ctx, db, d); err != nil || !ok {
		return 0, err
	}
	res, err := db.ExecContext(ctx, d.Rebind("UPDATE irmoq_outbox SET status = ?, last_error = ? WHERE recorder_type = ? AND recorder_id = ? AND status IN (?, ?)"),
		storage.OutboxCanceled, "hujjat o'tkazishdan chiqarildi", recorderType, recorderID, storage.OutboxPending, storage.OutboxSending)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// List — storage.OutboxStore.ListOutbox.
func List(ctx context.Context, db DB, d Dialect, f storage.OutboxFilter) ([]storage.OutboxMessage, error) {
	if ok, err := Exists(ctx, db, d); err != nil || !ok {
		return nil, err
	}
	var where []string
	var args []any
	add := func(col, v string) {
		if v != "" {
			where = append(where, col+" = ?")
			args = append(args, v)
		}
	}
	add("status", f.Status)
	add("endpoint", f.Endpoint)
	add("recorder_type", f.RecorderType)
	add("recorder_id", f.RecorderID)
	q := "SELECT " + cols + " FROM irmoq_outbox"
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	limit := f.Limit
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	q += fmt.Sprintf(" ORDER BY created_at DESC, id DESC LIMIT %d OFFSET %d", limit, max(f.Offset, 0))
	return queryAll(ctx, db, d.Rebind(q), args...)
}

// Get — storage.OutboxStore.GetOutbox.
func Get(ctx context.Context, db DB, d Dialect, id string) (*storage.OutboxMessage, error) {
	if ok, err := Exists(ctx, db, d); err != nil {
		return nil, err
	} else if !ok {
		return nil, storage.ErrNotFound
	}
	m, err := scan(db.QueryRowContext(ctx, d.Rebind("SELECT "+cols+" FROM irmoq_outbox WHERE id = ?"), id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, storage.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// Claim — storage.OutboxStore.ClaimOutbox: tanlash va shartli UPDATE (boshqa yuboruvchi olgan xabar o'tkazib yuboriladi).
func Claim(ctx context.Context, db DB, d Dialect, now time.Time, limit int, lease time.Duration) ([]storage.OutboxMessage, error) {
	if ok, err := Exists(ctx, db, d); err != nil || !ok {
		return nil, err
	}
	if limit <= 0 {
		limit = 10
	}
	cand, err := queryAll(ctx, db, d.Rebind(fmt.Sprintf("SELECT "+cols+" FROM irmoq_outbox WHERE (status = ? AND next_at <= ?) OR (status = ? AND locked_until < ?) "+
		"ORDER BY next_at, created_at LIMIT %d", limit)), storage.OutboxPending, ms(now), storage.OutboxSending, ms(now))
	if err != nil {
		return nil, err
	}
	var out []storage.OutboxMessage
	for _, m := range cand {
		res, err := db.ExecContext(ctx, d.Rebind("UPDATE irmoq_outbox SET status = ?, locked_until = ? WHERE id = ? AND status = ? AND (status <> ? OR locked_until < ?)"),
			storage.OutboxSending, ms(now.Add(lease)), m.ID, m.Status, storage.OutboxSending, ms(now))
		if err != nil {
			return out, err
		}
		if n, _ := res.RowsAffected(); n == 1 {
			m.Status = storage.OutboxSending
			out = append(out, m)
		}
	}
	return out, nil
}

// Finish - storage.OutboxStore.FinishOutbox. Yuborilayotganda bekor qilingan xabarga faqat "sent" yoziladi (u haqiqatan yetib borgan),
// boşqa natijada ijarasi tugaydi: u endi yölda emas, şu kalitli yangi xabar navbatga tuşa oladi (Put).
func Finish(ctx context.Context, db DB, d Dialect, id string, r storage.OutboxResult) error {
	if r.Status == storage.OutboxSent {
		_, err := db.ExecContext(ctx, d.Rebind("UPDATE irmoq_outbox SET status = ?, attempts = attempts + 1, next_at = ?, locked_until = 0, last_error = ?, "+
			"resp_status = ?, resp_body = ?, sent_at = ?, path = ?, body = ? WHERE id = ? AND status IN (?, ?)"),
			r.Status, ms(r.NextAt), storable(r.Error), r.RespStatus, storable(r.RespBody), ms(r.At), r.Path, r.Body, id, storage.OutboxSending, storage.OutboxCanceled)
		return err
	}
	res, err := db.ExecContext(ctx, d.Rebind("UPDATE irmoq_outbox SET status = ?, attempts = attempts + 1, next_at = ?, locked_until = 0, last_error = ?, "+
		"resp_status = ?, resp_body = ?, sent_at = NULL WHERE id = ? AND status = ?"),
		r.Status, ms(r.NextAt), storable(r.Error), r.RespStatus, storable(r.RespBody), id, storage.OutboxSending)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return nil
	}
	_, err = db.ExecContext(ctx, d.Rebind("UPDATE irmoq_outbox SET locked_until = 0 WHERE id = ? AND status = ?"), id, storage.OutboxCanceled)
	return err
}

// Retry - storage.OutboxStore.RetryOutbox. Yölda turib bekor qilingan xabar navbatga qöyilmaydi: birinçi nusxasi yetib borsa ikkinçisi ham
// ketardi. U yana kutiladi, urinişi yiqilsa yoki ijarasi tugasa özi qayta yuboriladi.
func Retry(ctx context.Context, db DB, d Dialect, id string, now time.Time) error {
	if ok, err := Exists(ctx, db, d); err != nil {
		return err
	} else if ok {
		res, err := db.ExecContext(ctx, d.Rebind("UPDATE irmoq_outbox SET status = ?, attempts = 0, last_error = '' WHERE id = ? AND status = ? AND locked_until > ?"),
			storage.OutboxSending, id, storage.OutboxCanceled, ms(now))
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			return nil
		}
	}
	return change(ctx, db, d, id, "UPDATE irmoq_outbox SET status = ?, attempts = 0, next_at = ?, last_error = '' WHERE id = ? AND status IN (?, ?)",
		storage.OutboxPending, ms(now), id, storage.OutboxFailed, storage.OutboxCanceled)
}

// Cancel — storage.OutboxStore.CancelOutbox.
func Cancel(ctx context.Context, db DB, d Dialect, id string) error {
	return change(ctx, db, d, id, "UPDATE irmoq_outbox SET status = ?, last_error = ? WHERE id = ? AND status IN (?, ?)",
		storage.OutboxCanceled, "administrator bekor qildi", id, storage.OutboxPending, storage.OutboxFailed)
}

func change(ctx context.Context, db DB, d Dialect, id, q string, args ...any) error {
	if _, err := Get(ctx, db, d, id); err != nil {
		return err
	}
	res, err := db.ExecContext(ctx, d.Rebind(q), args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return storage.ErrOutboxState
	}
	return nil
}

// Expedite — storage.OutboxStore.ExpediteOutbox.
func Expedite(ctx context.Context, db DB, d Dialect, endpoint string, now time.Time) (int, error) {
	if ok, err := Exists(ctx, db, d); err != nil || !ok {
		return 0, err
	}
	q, args := "UPDATE irmoq_outbox SET next_at = ? WHERE status = ? AND next_at > ?", []any{ms(now), storage.OutboxPending, ms(now)}
	if endpoint != "" {
		q += " AND endpoint = ?"
		args = append(args, endpoint)
	}
	res, err := db.ExecContext(ctx, d.Rebind(q), args...)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}
