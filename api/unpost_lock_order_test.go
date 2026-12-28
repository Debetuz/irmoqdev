package api

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/document"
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

// Bekor qiliş harakatlarni qulfdan oldin öqiydi. Orada hujjat boşqa mazmun bilan qayta ötkazilgan bölsa, yangi harakatlarning
// kalitlari bizda yöq: ularga tegmasdan rad etiladi. Avval ular öçirilib, jamlanma qatori begona tranzaksiyani kutardi (oxirida
// versiya baribir rad etardi) - ikki tahrir bir-birini kutib qolardi.
func TestUnpost_MovementsChanged(t *testing.T) {
	eachStore(t, func(t *testing.T) *metadata.SchemaRegistry { return rvLoad(t, rvMoveFS("")) }, func(t *testing.T, e *repostEnv, pg bool) {
		doc, _ := e.srv.reg().Document("Move")
		newDoc := func(wh string) string {
			id := e.create("documents/Move", rvBody("2026-03-05T10:00:00Z", rvRow("receipt", wh, "x", "10", "100")))
			e.ok("POST", "documents/Move/"+id+"/post", map[string]any{})
			return id
		}
		id := newDoc("A")
		newDoc("B") // B omborining jamlanma qatori bor
		st := &beginStore{Engine: e.srv.Store, SettingsStore: e.srv.Store.(storage.SettingsStore)}
		between := func() {
			e.ok("POST", "documents/Move/"+id+"/repost", rvBody("2026-03-05T10:00:00Z", rvRow("receipt", "B", "x", "7", "70")))
			if pg { // B ning jamlanmasi boşqa tranzaksiyada band
				db, _ := storeDB(e.srv)
				tx, err := db.Begin()
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = tx.Rollback() })
				if _, err := tx.Exec("SELECT 1 FROM totals_stock WHERE wh = 'B' FOR UPDATE"); err != nil {
					t.Fatal(err)
				}
			}
		}
		st.on.Store(&between)
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		if err := document.Unpost(ctx, st, doc, id); !errors.Is(err, storage.ErrStaleState) {
			t.Fatalf("orada özgargan hujjat: %v", err)
		}
		if h := e.get("Move", id); h["posted"] != true {
			t.Fatalf("hujjat: %v", h)
		}
	})
}

// Bekor qiliş jurnalining jadvali birinçi kerak bölganda yaratiladi - oçiq tranzaksiyadan oldin. Avval tranzaksiya içida
// yaratilardi: yangi bazadagi birinçi ikki bekor qiliş (tahrir) bir vaqtga tuşsa, ikkinçisi "takror" xatosini olardi.
func TestUnpost_LogTableFirstUse(t *testing.T) {
	pgOnly(t)
	var srv *Server
	ts := testServerPostgresReg(t, rvLoad(t, rvMoveFS("")), nil, func(s *Server) { srv = s })
	e := &repostEnv{t: t, ts: ts, srv: srv}
	doc, _ := srv.reg().Document("Move")
	var ids []string
	for _, wh := range []string{"A", "B"} {
		id := e.create("documents/Move", rvBody("2026-03-05T10:00:00Z", rvRow("receipt", wh, "x", "10", "100")))
		e.ok("POST", "documents/Move/"+id+"/post", map[string]any{})
		ids = append(ids, id)
	}
	db, _ := storeDB(srv)
	second := make(chan error, 1)
	// Birinçisi hamma yozuvni bajargan, COMMIT hali yöq.
	hook := document.WithUnpostTx(t.Context(), func(ctx context.Context, _ storage.Tx) error {
		go func() { second <- document.Unpost(t.Context(), srv.Store, doc, ids[1]) }()
		for until := time.Now().Add(5 * time.Second); time.Now().Before(until) && len(second) == 0; time.Sleep(10 * time.Millisecond) {
			var n int
			if err := db.QueryRow("SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'").Scan(&n); err != nil || n > 0 {
				break
			}
		}
		return nil
	})
	if err := document.Unpost(hook, srv.Store, doc, ids[0]); err != nil {
		t.Fatal(err)
	}
	if err := <-second; err != nil {
		t.Fatalf("ikkinçi bekor qiliş: %v", err)
	}
	if log, err := srv.Store.(storage.UnpostLogStore).ListUnpostLog(t.Context(), storage.UnpostLogQuery{}); err != nil || len(log) != 2 {
		t.Fatalf("jurnal: %d yozuv, %v", len(log), err)
	}
}
