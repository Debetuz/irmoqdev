package api

import (
	"net/http"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Harakatsiz ötkazilgan hujjatni bekor qiliş va uni uşlab turib ketma-ketlik belgisini yozayotgan tranzaksiya (tahrir): ikkalasi
// ham avval hujjat qatorini, keyin sozlamalar qulfini olişi kerak, aks holda bir-birini kutib qoladi.
func TestUnpost_LockOrder(t *testing.T) {
	pgOnly(t)
	var srv *Server
	reg, err := metadata.LoadFS(fstest.MapFS{
		"documents/note.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: Memo\nheader:\n  - {name: text, type: string, length: 50}\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	ts := testServerPostgresReg(t, reg, nil, func(s *Server) { srv = s })
	e := &repostEnv{t: t, ts: ts, srv: srv}
	id := e.create("documents/Memo", map[string]any{"header": map[string]any{"text": "n"}, "sections": map[string]any{}})
	if c, r := e.call("POST", "documents/Memo/"+id+"/post", map[string]any{"period": "2026-01-05T09:00:00Z"}); c != http.StatusOK {
		t.Fatalf("post: %d %v", c, r)
	}
	db, _ := storeDB(srv)
	ctx := t.Context()
	tx, err := srv.Store.BeginTx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := tx.Update(ctx, postgres.DocumentTable("Memo"), id, map[string]any{"text": "tahrir"}, -1); err != nil {
		t.Fatal(err)
	}
	done := make(chan int, 1)
	go func() {
		c, _ := callCtx(ctx, http.MethodPost, ts.URL+"/api/v1/documents/Memo/"+id+"/unpost", map[string]any{})
		done <- c
	}()
	waitBlocked(t, db, 1)
	err = storage.GuardSettings(ctx, tx, true)
	_ = tx.Rollback(ctx)
	if c := <-done; err != nil || c != http.StatusNoContent {
		t.Fatalf("özaro kutiş: qatorni uşlagan tranzaksiya %v, bekor qiliş %d", err, c)
	}
}
