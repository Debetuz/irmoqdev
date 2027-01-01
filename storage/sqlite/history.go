package sqlite

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/storage"
)

// O'zgarishlar tarixi - to'liq versiyalar (2026-12-07), qarang storage/history.go.

const versionsDDL = "CREATE TABLE IF NOT EXISTS " + storage.VersionsTable + " (id TEXT PRIMARY KEY, kind TEXT NOT NULL, object TEXT NOT NULL, " +
	"object_id TEXT NOT NULL, version INTEGER NOT NULL, at TEXT NOT NULL, user_name TEXT NOT NULL DEFAULT '', data TEXT NOT NULL, " +
	"UNIQUE (object_id, version))"

// ensureVersions — jadval bir marta yaratiladi (tranzaksiyadan TASHQARIDA: SQLite'da ochiq yozuv
// tranzaksiyasi bor paytda boshqa ulanishdan DDL qulfni kutib qoladi).
func (e *Engine) ensureVersions(ctx context.Context) error {
	if err := e.createLazy(ctx, &e.versionsTable, versionsDDL); err != nil {
		return fmt.Errorf("sqlite: %s yaratilmadi: %w", storage.VersionsTable, err)
	}
	return nil
}

// writeVersions — Commit'dan oldin, shu tranzaksiyada: o'zgargan har obyektning to'liq holati oxirgi
// versiyadan farq qilsa yangi versiya.
func (e *Engine) writeVersions(ctx context.Context, conn execQuerier, d *storage.HistoryDirty) error {
	now := formatTime(time.Now())
	user := storage.AuditUser(ctx)
	return d.Each(func(sp *storage.HistorySpec, id string) error {
		if sp.Exchange {
			if err := e.logChange(ctx, conn, sp, id, storage.ChangeOriginOf(ctx, id)); err != nil {
				return err
			}
		}
		if !sp.Versioned {
			return nil
		}
		hdr, err := readRows(ctx, conn, sp.Table, "SELECT * FROM "+sp.Table+" WHERE id = ?", id)
		if err != nil {
			return err
		}
		if len(hdr) == 0 {
			return nil // sarlavha o'chirilgan
		}
		secs := map[string][]storage.Record{}
		for _, s := range sp.Sections {
			rows, err := readRows(ctx, conn, s.Table, "SELECT * FROM "+s.Table+" WHERE doc_id = ? ORDER BY line_no", id)
			if err != nil {
				return err
			}
			secs[s.Name] = rows
		}
		data, err := storage.VersionData(sp, hdr[0], secs)
		if err != nil {
			return err
		}
		var last int64
		var lastRaw []byte
		err = conn.QueryRowContext(ctx, "SELECT version, data FROM "+storage.VersionsTable+" WHERE object_id = ? ORDER BY version DESC LIMIT 1", id).Scan(&last, &lastRaw)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("sqlite: versiya o'qilmadi: %w", translateError(err))
		}
		// Oxirgi versiya oçilmasa (buzuq) - farqli deb olinadi: hujjatni saqlaş töxtamasin.
		if lastData, err := unpackVersion(lastRaw); err == nil && bytes.Equal(lastData, data) {
			return nil
		}
		vid, err := uuid.NewV7()
		if err != nil {
			return err
		}
		if _, err := conn.ExecContext(ctx, "INSERT INTO "+storage.VersionsTable+" (id, kind, object, object_id, version, at, user_name, data) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
			vid.String(), sp.Kind, sp.Object, id, last+1, now, user, packVersion(data)); err != nil {
			return fmt.Errorf("sqlite: versiya yozilmadi (%s %s): %w", sp.Object, id, translateError(err))
		}
		return nil
	})
}

func readRows(ctx context.Context, conn execQuerier, table, q string, args ...any) ([]storage.Record, error) {
	rows, err := conn.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	return scanRecords(rows, table)
}

// ListVersions — storage.VersionReader: bitta obyekt versiyalari, eskisi birinchi.
func (e *Engine) ListVersions(ctx context.Context, kind, object, objectID string) ([]storage.ObjectVersion, error) {
	if err := e.ensureVersions(ctx); err != nil {
		return nil, err
	}
	return e.queryVersions(ctx, "SELECT id, kind, object, object_id, version, at, user_name, data FROM "+storage.VersionsTable+
		" WHERE kind = ? AND object = ? AND object_id = ? ORDER BY version", kind, object, objectID)
}

// AllVersions — barcha versiyalar (ko'chirish uchun).
func (e *Engine) AllVersions(ctx context.Context) ([]storage.ObjectVersion, error) {
	if err := e.ensureVersions(ctx); err != nil {
		return nil, err
	}
	return e.queryVersions(ctx, "SELECT id, kind, object, object_id, version, at, user_name, data FROM "+storage.VersionsTable+" ORDER BY object_id, version")
}

func (e *Engine) queryVersions(ctx context.Context, q string, args ...any) ([]storage.ObjectVersion, error) {
	rows, err := e.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	var out []storage.ObjectVersion
	for rows.Next() {
		var v storage.ObjectVersion
		var at string
		var raw []byte
		if err := rows.Scan(&v.ID, &v.Kind, &v.Object, &v.ObjectID, &v.Version, &at, &v.User, &raw); err != nil {
			return nil, translateError(err)
		}
		t, err := time.Parse(time.RFC3339Nano, at)
		if err != nil {
			return nil, fmt.Errorf("sqlite: versiya vaqti %q: %w", at, err)
		}
		v.At = t.UTC()
		if v.Data, err = unpackVersion(raw); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, translateError(rows.Err())
}

// AppendVersion — tayyor versiyani o'zgarishsiz qo'shadi (ko'chirish).
func (e *Engine) AppendVersion(ctx context.Context, v storage.ObjectVersion) error {
	if err := e.ensureVersions(ctx); err != nil {
		return err
	}
	_, err := e.db.ExecContext(ctx, "INSERT INTO "+storage.VersionsTable+" (id, kind, object, object_id, version, at, user_name, data) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
		v.ID, v.Kind, v.Object, v.ObjectID, v.Version, formatTime(v.At), v.User, packVersion(v.Data))
	return translateError(err)
}
