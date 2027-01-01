// Package callsql - telefon roboti jurnali va ijarasi (storage.CallStore) SQL'i, SQLite va PostgreSQL uçun umumiy (O148).
// Vaqtlar - Unix millisekundlar, summa - decimal matn (yiğindi Go'da, decimal bilan).
package callsql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/storage"
)

// DB - *sql.DB.
type DB interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Dialect - backend farqlari.
type Dialect struct {
	Rebind  func(string) string // `?` -> backend belgisi
	Exists  string              // irmoq_calls borligini qaytaradigan sörov
	IntType string              // BIGINT / INTEGER
	Now     string              // bazaning hozirgi vaqti, Unix millisoniya
}

// DDL - jadvallar.
func DDL(d Dialect) []string {
	it := " " + d.IntType + " NOT NULL"
	return []string{
		"CREATE TABLE IF NOT EXISTS irmoq_calls (id TEXT PRIMARY KEY, line TEXT NOT NULL, phone TEXT NOT NULL, started_at" + it + ", seconds" + it +
			", end_reason TEXT NOT NULL, test" + it + ", orders" + it + ", audio_in" + it + ", text_in" + it + ", audio_out" + it + ", text_out" + it +
			", cost TEXT NOT NULL, detail TEXT NOT NULL)",
		"CREATE INDEX IF NOT EXISTS idx_irmoq_calls_started ON irmoq_calls (started_at)",
		"CREATE TABLE IF NOT EXISTS irmoq_phone_lease (line TEXT PRIMARY KEY, holder TEXT NOT NULL, until_at" + it + ")",
	}
}

const cols = "id, line, phone, started_at, seconds, end_reason, test, orders, audio_in, text_in, audio_out, text_out, cost"

func ms(t time.Time) int64 { return t.UnixMilli() }

func exists(ctx context.Context, db DB, d Dialect) (bool, error) {
	var ok bool
	err := db.QueryRowContext(ctx, d.Exists).Scan(&ok)
	return ok, err
}

func scan(row interface{ Scan(...any) error }, detail bool) (c storage.PhoneCallRecord, err error) {
	var started, test int64
	dst := []any{&c.ID, &c.Line, &c.Phone, &started, &c.Seconds, &c.EndReason, &test, &c.Orders, &c.AudioIn, &c.TextIn, &c.AudioOut, &c.TextOut, &c.Cost}
	if detail {
		dst = append(dst, &c.Detail)
	}
	err = row.Scan(dst...)
	c.StartedAt, c.Test = time.UnixMilli(started).UTC(), test != 0
	return c, err
}

// Save - storage.CallStore.SaveCall.
func Save(ctx context.Context, db DB, d Dialect, c storage.PhoneCallRecord) error {
	test := 0
	if c.Test {
		test = 1
	}
	_, err := db.ExecContext(ctx, d.Rebind("INSERT INTO irmoq_calls ("+cols+", detail) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) "+
		"ON CONFLICT (id) DO UPDATE SET seconds = excluded.seconds, end_reason = excluded.end_reason, orders = excluded.orders, audio_in = excluded.audio_in, "+
		"text_in = excluded.text_in, audio_out = excluded.audio_out, text_out = excluded.text_out, cost = excluded.cost, detail = excluded.detail"),
		c.ID, strings.ToLower(c.Line), c.Phone, ms(c.StartedAt), c.Seconds, c.EndReason, test, c.Orders, c.AudioIn, c.TextIn, c.AudioOut, c.TextOut, c.Cost, c.Detail)
	return err
}

// List - storage.CallStore.ListCalls.
func List(ctx context.Context, db DB, d Dialect, f storage.PhoneCallFilter) ([]storage.PhoneCallRecord, error) {
	if ok, err := exists(ctx, db, d); err != nil || !ok {
		return nil, err
	}
	where, args := []string{"1 = 1"}, []any{}
	add := func(cond string, v any) { where = append(where, cond); args = append(args, v) }
	if f.Line != "" {
		add("line = ?", strings.ToLower(f.Line))
	}
	if digits := strings.Map(onlyDigits, f.Phone); digits != "" {
		add("phone LIKE ?", "%"+digits+"%")
	}
	if !f.From.IsZero() {
		add("started_at >= ?", ms(f.From))
	}
	if !f.To.IsZero() {
		add("started_at < ?", ms(f.To))
	}
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 100
	}
	rows, err := db.QueryContext(ctx, d.Rebind(fmt.Sprintf("SELECT "+cols+" FROM irmoq_calls WHERE "+strings.Join(where, " AND ")+
		" ORDER BY started_at DESC, id DESC LIMIT %d OFFSET %d", f.Limit, max(f.Offset, 0))), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []storage.PhoneCallRecord
	for rows.Next() {
		c, err := scan(rows, false)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func onlyDigits(r rune) rune {
	if r >= '0' && r <= '9' {
		return r
	}
	return -1
}

// Get - storage.CallStore.GetCall.
func Get(ctx context.Context, db DB, d Dialect, id string) (*storage.PhoneCallRecord, error) {
	if ok, err := exists(ctx, db, d); err != nil {
		return nil, err
	} else if !ok {
		return nil, storage.ErrNotFound
	}
	c, err := scan(db.QueryRowContext(ctx, d.Rebind("SELECT "+cols+", detail FROM irmoq_calls WHERE id = ?"), id), true)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, storage.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// Usage - storage.CallStore.CallUsage.
func Usage(ctx context.Context, db DB, d Dialect, line string, phone *string, since time.Time) (storage.PhoneUsage, error) {
	u := storage.PhoneUsage{Cost: "0"}
	if ok, err := exists(ctx, db, d); err != nil || !ok {
		return u, err
	}
	q, args := "SELECT seconds, cost FROM irmoq_calls WHERE line = ? AND started_at >= ?", []any{strings.ToLower(line), ms(since)}
	if phone != nil {
		q += " AND test = 0"
		if n := len(*phone); n >= 9 { // operator bitta raqamni mamlakat kodi bilan ham, usiz ham yuborişi mumkin
			q += " AND phone LIKE ?"
			args = append(args, "%"+(*phone)[n-9:])
		} else {
			q += " AND phone = ?"
			args = append(args, *phone)
		}
	}
	rows, err := db.QueryContext(ctx, d.Rebind(q), args...)
	if err != nil {
		return u, err
	}
	defer rows.Close()
	sum := decimal.Zero
	for rows.Next() {
		var sec int64
		var cost string
		if err := rows.Scan(&sec, &cost); err != nil {
			return u, err
		}
		if sec > 0 {
			u.Calls++
		}
		u.Seconds += sec
		if c, err := decimal.NewFromString(cost); err == nil {
			sum = sum.Add(c)
		}
	}
	u.Cost = sum.String()
	return u, rows.Err()
}

// Purge - storage.CallStore.PurgeCalls.
func Purge(ctx context.Context, db DB, d Dialect, line string, before time.Time) (int, error) {
	if ok, err := exists(ctx, db, d); err != nil || !ok {
		return 0, err
	}
	res, err := db.ExecContext(ctx, d.Rebind("UPDATE irmoq_calls SET detail = '' WHERE line = ? AND started_at < ? AND detail <> ''"), strings.ToLower(line), ms(before))
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// Lease - storage.CallStore.LeaseLine: bitta şartli yozuv, ikki server bir vaqtda ega böla olmaydi.
func Lease(ctx context.Context, db DB, d Dialect, line, holder string, ttl time.Duration) (bool, error) {
	res, err := db.ExecContext(ctx, d.Rebind(fmt.Sprintf("INSERT INTO irmoq_phone_lease (line, holder, until_at) VALUES (?, ?, %s + %d) "+
		"ON CONFLICT (line) DO UPDATE SET holder = excluded.holder, until_at = excluded.until_at "+
		"WHERE irmoq_phone_lease.holder = excluded.holder OR irmoq_phone_lease.until_at < %s", d.Now, ttl.Milliseconds(), d.Now)), strings.ToLower(line), holder)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// Release - storage.CallStore.ReleaseLine.
func Release(ctx context.Context, db DB, d Dialect, line, holder string) error {
	_, err := db.ExecContext(ctx, d.Rebind("DELETE FROM irmoq_phone_lease WHERE line = ? AND holder = ?"), strings.ToLower(line), holder)
	return err
}
