package apicmd

import (
	"context"
	"database/sql"
	"testing"
	"time"
)

// Server ham işga tuşişda yarmida uzilgan tahrirni tiklaydi (0.62, api/unposted.go; .exe - standalone/unposted_test.go).
func TestRun_RestoresInterruptedEdit(t *testing.T) {
	const id = "01a2ba99-2dc8-785a-9b44-4a90e610fd05"
	schema := writeSchema(t, map[string]string{"note.yaml": "kind: document\nname: Note\nheader:\n  - {name: title, type: string, length: 50}\nscript_inline: |\n  x := 1\n"})
	eachBackend(t, func(t *testing.T, backend, dsn string, db *sql.DB) {
		if err := run(context.Background(), schema, backend, dsn, "", "uz-Latn", true, "check", ""); err != nil {
			t.Fatal(err)
		}
		const at = "2026-01-05T09:00:00.000000000Z"
		for _, q := range []string{
			"CREATE TABLE IF NOT EXISTS irmoq_settings (key TEXT PRIMARY KEY, value TEXT NOT NULL)",
			"INSERT INTO document_note (id, title, date, posted, deleted, version, created_at, updated_at) VALUES ('" + id + "', 'yangi', '" + at + "', FALSE, FALSE, 5, '" + at + "', '" + at + "')",
			"INSERT INTO irmoq_settings (key, value) VALUES ('unposted/Note/" + id + `', '{"kind":"document","object":"Note","id":"` + id + `","fields":{"title":"eski","date":"2026-01-05T09:00:00Z"},"version":4,"written":5}')`,
		} {
			if _, err := db.Exec(q); err != nil {
				t.Fatalf("%s: %v", q, err)
			}
		}
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() { done <- run(ctx, schema, backend, dsn, "127.0.0.1:0", "uz-Latn", false, "", "") }()
		var title string
		var posted bool
		for end := time.Now().Add(15 * time.Second); !posted && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			if err := db.QueryRow("SELECT title, posted FROM document_note").Scan(&title, &posted); err != nil {
				t.Fatal(err)
			}
		}
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
		if !posted || title != "eski" {
			t.Errorf("hujjat: posted=%v title=%s", posted, title)
		}
	})
}
