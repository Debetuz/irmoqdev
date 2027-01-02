package sqlite

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/storage"
)

// Obyekt tarixi (2026-12-01, storage.EventLog): irmoq_events jadvali birinchi murojaatda yaratiladi.
const eventsDDL = "CREATE TABLE IF NOT EXISTS irmoq_events (id TEXT PRIMARY KEY, kind TEXT NOT NULL, object TEXT NOT NULL, " +
	"object_id TEXT NOT NULL, action TEXT NOT NULL, user_name TEXT NOT NULL, at TEXT NOT NULL, detail TEXT NOT NULL, scope TEXT NOT NULL DEFAULT '')"

// scope (0.61) - hodisa paytidagi qator doirasi, JSON; boş - nomaʼlum. Eski bazadagi jadvalga ustun qöşiladi.
const eventsScope = "ALTER TABLE irmoq_events ADD COLUMN scope TEXT NOT NULL DEFAULT ''"
const eventsIdx = "CREATE INDEX IF NOT EXISTS idx_irmoq_events_object ON irmoq_events (object_id)"

// EnsureEvents - storage.EventPreparer.
func (e *Engine) EnsureEvents(ctx context.Context) error {
	return e.eventsTable.Ensure(func() error {
		if err := e.execAll(ctx, eventsDDL, eventsIdx); err != nil {
			return err
		}
		has := false
		if err := e.db.QueryRowContext(ctx, "SELECT COUNT(*) > 0 FROM pragma_table_info('irmoq_events') WHERE name = 'scope'").Scan(&has); err != nil || has {
			return translateError(err)
		}
		return e.execAll(ctx, eventsScope)
	})
}

// AppendEvent — storage.EventLog.
func (e *Engine) AppendEvent(ctx context.Context, ev storage.ObjectEvent) error {
	if err := e.EnsureEvents(ctx); err != nil {
		return err
	}
	return insertEvent(ctx, e.db, ev)
}

// AppendEvent - storage.EventTx. Jadvalni çaqiruvçi tranzaksiyadan oldin yaratgan (EnsureEvents).
func (t *sqliteTx) AppendEvent(ctx context.Context, ev storage.ObjectEvent) error {
	return insertEvent(ctx, t.tx, ev)
}

func insertEvent(ctx context.Context, conn execQuerier, ev storage.ObjectEvent) error {
	if ev.ID == "" {
		ev.ID = uuid.Must(uuid.NewV7()).String()
	}
	if ev.At.IsZero() {
		ev.At = time.Now()
	}
	_, err := conn.ExecContext(ctx, "INSERT INTO irmoq_events (id, kind, object, object_id, action, user_name, at, detail, scope) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		ev.ID, ev.Kind, ev.Object, ev.ObjectID, ev.Action, ev.User, ev.At.UTC().Format(time.RFC3339Nano), ev.Detail, ev.ScopeText())
	return translateError(err)
}

// ListEvents — storage.EventLog.
func (e *Engine) ListEvents(ctx context.Context, kind, object, objectID string, limit int) ([]storage.ObjectEvent, error) {
	if err := e.EnsureEvents(ctx); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := e.db.QueryContext(ctx, "SELECT id, kind, object, object_id, action, user_name, at, detail, scope FROM irmoq_events "+
		"WHERE object_id = ? AND kind = ? AND object = ? ORDER BY id DESC LIMIT ?", objectID, kind, object, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []storage.ObjectEvent
	for rows.Next() {
		var ev storage.ObjectEvent
		var scope string
		var at string
		if err := rows.Scan(&ev.ID, &ev.Kind, &ev.Object, &ev.ObjectID, &ev.Action, &ev.User, &at, &ev.Detail, &scope); err != nil {
			return nil, err
		}
		ev.At, _ = time.Parse(time.RFC3339Nano, at)
		ev.SetScopeText(scope)
		out = append(out, ev)
	}
	return out, rows.Err()
}

// AllEvents — storage.EventsLister.
func (e *Engine) AllEvents(ctx context.Context) ([]storage.ObjectEvent, error) {
	if err := e.EnsureEvents(ctx); err != nil {
		return nil, err
	}
	rows, err := e.db.QueryContext(ctx, "SELECT id, kind, object, object_id, action, user_name, at, detail, scope FROM irmoq_events ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []storage.ObjectEvent
	for rows.Next() {
		var ev storage.ObjectEvent
		var scope string
		var at string
		if err := rows.Scan(&ev.ID, &ev.Kind, &ev.Object, &ev.ObjectID, &ev.Action, &ev.User, &at, &ev.Detail, &scope); err != nil {
			return nil, err
		}
		ev.At, _ = time.Parse(time.RFC3339Nano, at)
		ev.SetScopeText(scope)
		out = append(out, ev)
	}
	return out, rows.Err()
}

// LatestStateMarks — storage.StateMarksReader: har hujjatning oxirgi "state"/"state_off" yozuvi (id - UUIDv7, vaqt
// tartibida; keyingisi oldingisini almashtiradi).
func (e *Engine) LatestStateMarks(ctx context.Context, object string) (map[string]storage.StateMark, error) {
	if err := e.EnsureEvents(ctx); err != nil {
		return nil, err
	}
	rows, err := e.db.QueryContext(ctx, "SELECT object_id, action, at FROM irmoq_events WHERE kind = 'document' AND object = ? "+
		"AND action IN ('state', 'state_off') ORDER BY id", object)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]storage.StateMark{}
	for rows.Next() {
		var id, action string
		var at string
		if err := rows.Scan(&id, &action, &at); err != nil {
			return nil, err
		}
		t, _ := time.Parse(time.RFC3339Nano, at)
		out[id] = storage.StateMark{At: t, OffRoute: action == "state_off"}
	}
	return out, rows.Err()
}
