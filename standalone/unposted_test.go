package standalone

import (
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Dastur ötkazilgan hujjat tahriri ortasida öçirilgan (0.62): keyingi işga tuşişda hujjat birinçi sörovdan oldin ötkazilgan
// mazmuniga qaytadi (api/unposted.go).
func TestRun_RestoresInterruptedEdit(t *testing.T) {
	schema := fstest.MapFS{"documents/note.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: Note\nheader:\n  - {name: title, type: string, length: 50}\nscript_inline: |\n  x := 1\n")}}
	db := filepath.Join(testutil.TempDir(t), "irmoq.db")
	base, stop := startApp(t, schema, db)
	_, b := doReq(t, "POST", base+"/api/v1/documents/Note", `{"header": {"title": "eski", "date": "2026-01-05T09:00:00Z"}}`)
	id, _ := b["id"].(string)
	if code, b := doReq(t, "POST", base+"/api/v1/documents/Note/"+id+"/post", "{}"); code != 200 {
		t.Fatalf("ötkaziş: %d %v", code, b)
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	eng, err := sqlite.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	for _, q := range []string{
		"UPDATE document_note SET posted = 0, title = 'yangi', version = version + 2",
		"INSERT INTO irmoq_settings (key, value) SELECT 'unposted/Note/' || id, " +
			`'{"kind":"document","object":"Note","id":"' || id || '","fields":{"title":"eski","date":"2026-01-05T09:00:00Z"},"version":' || (version - 1) || ',"written":' || version || '}' FROM document_note`,
	} {
		if _, err := eng.DB().Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	_ = eng.Close()
	base, stop = startApp(t, schema, db)
	defer func() { _ = stop() }()
	_, b = doReq(t, "GET", base+"/api/v1/documents/Note/"+id, "")
	if h, _ := b["header"].(map[string]any); h["posted"] != true || h["title"] != "eski" {
		t.Errorf("hujjat: %v", b)
	}
}
