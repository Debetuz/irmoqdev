package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/storage"
)

// O'zgarishlar tarixi - to'liq versiyalar (2026-12-07), qarang storage/history.go va sqlite tengdoshi.

const versionsDDL = "CREATE TABLE IF NOT EXISTS " + storage.VersionsTable + " (id TEXT PRIMARY KEY, kind TEXT NOT NULL, object TEXT NOT NULL, " +
	"object_id TEXT NOT NULL, version BIGINT NOT NULL, at TIMESTAMPTZ NOT NULL, user_name TEXT NOT NULL DEFAULT '', data TEXT NOT NULL, " +
	"UNIQUE (object_id, version))"

func (e *Engine) ensureVersions(ctx context.Context) error {
	e.histOnce.Do(func() {
		if _, err := e.db.ExecContext(ctx, versionsDDL); err != nil {
			e.histErr = fmt.Errorf("postgres: %s yaratilmadi: %w", storage.VersionsTable, translateError(err))
		}
	})
	return e.histErr
}

// writeVersions — Commit'dan oldin, shu tranzaksiyada (qarang sqlite tengdoshi). Bir obyektga parallel
// ikki tranzaksiya yozsa ikkinchisi sarlavha qatori qulfida kutadi (UPDATE/INSERT), shuning uchun
// versiya raqami takrorlanmaydi; takrorlansa UNIQUE xatosi butun tranzaksiyani bekor qiladi.
func (e *Engine) writeVersions(ctx context.Context, conn execQuerier, d *storage.HistoryDirty) error {
	now := time.Now().UTC()
	user := storage.AuditUser(ctx)
	origin := storage.ChangeOrigin(ctx)
	return d.Each(func(sp *storage.HistorySpec, id string) error {
		if sp.Exchange {
			if err := e.logChange(ctx, conn, sp, id, origin); err != nil {
				return err
			}
		}
		if !sp.Versioned {
			return nil
		}
		hdr, err := readRows(ctx, conn, sp.Table, "SELECT * FROM "+sp.Table+" WHERE id = $1", id)
		if err != nil {
			return err
		}
		if len(hdr) == 0 {
			return nil
		}
		secs := map[string][]storage.Record{}
		for _, s := range sp.Sections {
			rows, err := readRows(ctx, conn, s.Table, "SELECT * FROM "+s.Table+" WHERE doc_id = $1 ORDER BY line_no", id)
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
		var lastData string
		err = conn.QueryRowContext(ctx, "SELECT version, data FROM "+storage.VersionsTable+" WHERE object_id = $1 ORDER BY version DESC LIMIT 1", id).Scan(&last, &lastData)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("postgres: versiya o'qilmadi: %w", translateError(err))
		}
		if lastData == string(data) {
			return nil
		}
		vid, err := uuid.NewV7()
		if err != nil {
			return err
		}
		if _, err := conn.ExecContext(ctx, "INSERT INTO "+storage.VersionsTable+" (id, kind, object, object_id, version, at, user_name, data) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)",
			vid.String(), sp.Kind, sp.Object, id, last+1, now, user, string(data)); err != nil {
			return fmt.Errorf("postgres: versiya yozilmadi (%s %s): %w", sp.Object, id, translateError(err))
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

// ListVersions — storage.VersionReader.
func (e *Engine) ListVersions(ctx context.Context, kind, object, objectID string) ([]storage.ObjectVersion, error) {
	if err := e.ensureVersions(ctx); err != nil {
		return nil, err
	}
	return e.queryVersions(ctx, "SELECT id, kind, object, object_id, version, at, user_name, data FROM "+storage.VersionsTable+
		" WHERE kind = $1 AND object = $2 AND object_id = $3 ORDER BY version", kind, object, objectID)
}

// AllVersions — barcha versiyalar.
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
		var data string
		if err := rows.Scan(&v.ID, &v.Kind, &v.Object, &v.ObjectID, &v.Version, &v.At, &v.User, &data); err != nil {
			return nil, translateError(err)
		}
		v.At, v.Data = v.At.UTC(), []byte(data)
		out = append(out, v)
	}
	return out, translateError(rows.Err())
}

// AppendVersion — tayyor versiyani o'zgarishsiz qo'shadi (SQLite -> PostgreSQL ko'chirish).
func (e *Engine) AppendVersion(ctx context.Context, v storage.ObjectVersion) error {
	if err := e.ensureVersions(ctx); err != nil {
		return err
	}
	_, err := e.db.ExecContext(ctx, "INSERT INTO "+storage.VersionsTable+" (id, kind, object, object_id, version, at, user_name, data) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)",
		v.ID, v.Kind, v.Object, v.ObjectID, v.Version, v.At, v.User, string(v.Data))
	return translateError(err)
}
