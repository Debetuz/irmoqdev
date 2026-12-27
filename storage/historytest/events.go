package historytest

import (
	"context"
	"fmt"
	"testing"

	"github.com/Debetuz/irmoqdev/storage"
)

type eventStore interface {
	storage.EventLog
	storage.EventsLister
}

// OldEvents - 0.61 gaça bölgan irmoq_events jadvali va undagi bitta yozuv; at - vaqt ustunining turi.
func OldEvents(at string) []string {
	return []string{
		"CREATE TABLE irmoq_events (id TEXT PRIMARY KEY, kind TEXT NOT NULL, object TEXT NOT NULL, object_id TEXT NOT NULL, action TEXT NOT NULL, " +
			"user_name TEXT NOT NULL, at " + at + " NOT NULL, detail TEXT NOT NULL)",
		"INSERT INTO irmoq_events (id, kind, object, object_id, action, user_name, at, detail) VALUES ('0', 'document', 'Sale', 'd1', 'post', 'ali', '2026-01-02T03:04:05Z', 'eski')",
	}
}

// RunEvents - eski jadval ustida: yangi yozuv doirasi bilan saqlanadi, eskisi doirasiz öqiladi.
func RunEvents(t *testing.T, st eventStore) {
	t.Helper()
	for _, ev := range []storage.ObjectEvent{
		{ID: "1", Scope: map[string]any{"region": "N", "place": nil}},
		{ID: "2"},
		{ID: "3", Scope: map[string]any{}},
	} {
		ev.Kind, ev.Object, ev.ObjectID, ev.Action = "document", "Sale", "d1", "update"
		if err := st.AppendEvent(context.Background(), ev); err != nil {
			t.Fatal(err)
		}
	}
	RunEventsAgain(t, st)
}

// RunEventsAgain - RunEvents yozganlari öşa holida öqiladi.
func RunEventsAgain(t *testing.T, st eventStore) {
	t.Helper()
	list, err := st.ListEvents(context.Background(), "document", "Sale", "d1", 0)
	if err != nil {
		t.Fatal(err)
	}
	all, err := st.AllEvents(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	text := func(evs []storage.ObjectEvent) string {
		s := ""
		for _, ev := range evs {
			s += fmt.Sprintf("%s:%s:%v:%v ", ev.ID, ev.Detail, ev.Scope == nil, ev.Scope)
		}
		return s
	}
	const want = "0:eski:true:map[] 1::false:map[place:<nil> region:N] 2::true:map[] 3::false:map[] "
	if got := text(all); got != want {
		t.Errorf("AllEvents:\n  %s\n  %s", got, want)
	}
	const newest = "3::false:map[] 2::true:map[] 1::false:map[place:<nil> region:N] 0:eski:true:map[] "
	if got := text(list); got != newest {
		t.Errorf("ListEvents:\n  %s\n  %s", got, newest)
	}
}
