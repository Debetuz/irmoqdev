package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
	"github.com/Debetuz/irmoqdev/transfer"
)

// SQLite'dan PostgreSQL'ga ötgan markaz işni davom ettiradi: yuborilmagan xabar ketadi, filial köçirişdan oldingi va keyingi özgarişlarning
// hammasini oladi. Avval xabar yöqolar, jurnal raqami 1 dan boşlanib, yangi özgarişlar tasdiqlangan hisoblanardi (M4).
func TestIntegration_TransferKeepsQueues(t *testing.T) {
	reg, err := metadata.LoadFS(fstest.MapFS{
		"app.yaml":               &fstest.MapFile{Data: []byte("kind: app\noutbox_endpoints:\n  - {name: soliq, synonyms: {ru: \"N\"}}\n")},
		"documents/invoice.yaml": &fstest.MapFile{Data: []byte(outboxDocYAML)},
		"catalogs/items.yaml":    &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n")},
		"exchange/b.yaml":        &fstest.MapFile{Data: []byte("kind: exchange_plan\nname: Branches\ncontent: [Catalog.Items]\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	db := testDB(t)
	var src *Server
	hq, br := testServerSQLiteReg(t, reg, nil, func(s *Server) { src = s }), testServerSQLiteReg(t, reg, nil, nil)
	H, B := hq.URL+"/api/v1", br.URL+"/api/v1"
	exDo(t, "self", "PUT", H+"/exchange/Branches/self", map[string]any{"code": "HQ"})
	exDo(t, "self", "PUT", B+"/exchange/Branches/self", map[string]any{"code": "B1"})
	exDo(t, "node", "PUT", H+"/exchange/Branches/nodes/B1", map[string]any{"url": br.URL}, 201)
	exDo(t, "node", "PUT", B+"/exchange/Branches/nodes/HQ", map[string]any{}, 201)
	var want []string
	add := func(url, title string) {
		t.Helper()
		exDo(t, title, "POST", url+"/catalogs/Items", map[string]any{"title": title}, 201)
		want = append(want, title)
	}
	for i := range 5 {
		add(H, fmt.Sprint("oldin ", i))
	}
	for range 2 {
		exDo(t, "sync", "POST", H+"/exchange/Branches/nodes/B1/sync", map[string]any{})
	}
	add(H, "yuborilmagan")
	var got atomic.Int32
	ext := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { got.Add(1); _, _ = w.Write([]byte("ok")) }))
	t.Cleanup(ext.Close)
	exDo(t, "manzil", "PUT", H+"/outbox/endpoints/soliq", map[string]any{"url": ext.URL})
	_, d := exCall(t, "POST", H+"/documents/Invoice", map[string]any{"header": map[string]any{"title": "A", "amount": "12.50"}, "sections": map[string]any{}})
	exDo(t, "ötkaziş", "POST", H+"/documents/Invoice/"+d["id"].(string)+"/post", map[string]any{"period": "2026-12-07T10:00:00Z"})

	if _, err := db.Exec("DROP SCHEMA public CASCADE; CREATE SCHEMA public"); err != nil {
		t.Fatal(err)
	}
	pg := postgres.NewEngine(db)
	if _, err := transfer.SQLiteToPostgres(context.Background(), reg, src.Store.(*sqlite.Engine), pg, transfer.Options{}); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(NewServer(reg, pg).Routes())
	t.Cleanup(ts.Close)
	P := ts.URL + "/api/v1"
	exDo(t, "yuboriş", "POST", P+"/outbox/deliver", map[string]any{})
	if n := got.Load(); n != 1 {
		t.Errorf("taşqi tizim %d xabar oldi, 1 kutilgan", n)
	}
	for i := range 8 {
		add(P, fmt.Sprint("keyin ", i))
	}
	exDo(t, "sync", "POST", P+"/exchange/Branches/nodes/B1/sync", map[string]any{})
	_, items := doJSONArray(t, "GET", B+"/catalogs/Items", nil)
	var have []string
	for _, x := range items {
		have = append(have, x["title"].(string))
	}
	slices.Sort(want)
	slices.Sort(have)
	if !slices.Equal(want, have) {
		t.Errorf("filialda: %v\nkutilgan: %v", have, want)
	}
}
