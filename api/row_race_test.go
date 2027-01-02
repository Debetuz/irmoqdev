package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// findStore - jadvaldan bitta yozuv n-marta öqilgandan keyin bir marta fire'ni çaqiradi: öqiş bilan yoziş orasida boşqa
// odam yozuvni özgartirgan holat.
type findStore struct {
	storage.Engine
	storage.SettingsStore
	storage.EventPreparer
	table string
	left  int
	fire  func()
}

func (f *findStore) Find(ctx context.Context, q storage.Query) ([]storage.Record, error) {
	recs, err := f.Engine.Find(ctx, q)
	if fn := f.fire; fn != nil && q.Table == f.table && len(q.Where) == 1 && q.Where[0].Column == "id" {
		if f.left--; f.left == 0 {
			f.fire = nil
			fn()
		}
	}
	return recs, err
}

func rowRaceReg(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	const fields = "  - {name: region, type: string, length: 5}\n  - {name: note, type: string, length: 20, optional: true}\n"
	const scope = "      - {field: region, user_attr: region}\n"
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/clients.yaml": file("kind: catalog\nname: Clients\nattributes:\n" + fields),
		"registers/turn.yaml":   file("kind: register\nname: Turn\ntype: turnover\ndimensions:\n  - {name: region, type: string, length: 5}\nresources:\n  - {name: qty, type: decimal, precision: 15, scale: 2}\n"),
		"documents/deal.yaml": file("kind: document\nname: Deal\nstates: [new, done]\nheader:\n" + fields + "post_registers: [Turn]\n" +
			"script_inline: |\n  movements.Turn.add({region: header.region, qty: decimal(\"1\"), movement_kind: \"receipt\"})\n"),
		"documents/ask.yaml": file("kind: document\nname: Ask\nheader:\n" + fields + "approval:\n  steps:\n    - {name: a, role: North}\n"),
		"roles/north.yaml": file("kind: role\nname: North\npermissions:\n  catalogs: {Clients: [read, write]}\n  documents: {Deal: [read, write, post], Ask: [read, write]}\n" +
			"row_access:\n  catalogs:\n    Clients:\n" + scope + "  documents:\n    Deal:\n" + scope + "    Ask:\n" + scope),
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_RowMovedBeforeAction(t *testing.T) {
	var fs *findStore
	path := filepath.Join(testutil.TempDir(t), "auth.json")
	ts := testServerSQLiteReg(t, rowRaceReg(t), nil, func(s *Server) { fs = wrapFind(s, path) })
	runRowRace(t, ts, fs)
}

func TestIntegration_RowMovedBeforeAction(t *testing.T) {
	var fs *findStore
	path := filepath.Join(testutil.TempDir(t), "auth.json")
	ts := testServerPostgresReg(t, rowRaceReg(t), nil, func(s *Server) { fs = wrapFind(s, path) })
	runRowRace(t, ts, fs)
}

func wrapFind(s *Server, authPath string) *findStore {
	s.AuthPath = authPath
	fs := &findStore{Engine: s.Store, SettingsStore: s.Store.(storage.SettingsStore), EventPreparer: s.Store.(storage.EventPreparer)}
	s.Store = fs
	return fs
}

// Amal ruxsat tekşirilgan yozuvda emas, keyin qayta öqilganida bajarilardi (Codex topilmasi, 2026-12-27): orada yozuv boşqa
// hududga ötsa, çeklangan foydalanuvçi begona hujjatni ötkazar, bekor qilar yoki belgilardi. Yozuv amalning har bir öqişidan
// keyin köçiriladi: qaysi payt bölmasin, amal rad etiladi va begona yozuv özgarmaydi.
func runRowRace(t *testing.T, ts *httptest.Server, fs *findStore) {
	base, ctx := ts.URL+"/api/v1/", context.Background()
	const pw = "correct-horse-1"
	must := func(method, p, token string, body any, want int) map[string]any {
		t.Helper()
		code, m := rbacCall(t, method, base+p, token, body)
		if code != want {
			t.Fatalf("%s %s: %d %v, kutilgan %d", method, p, code, m, want)
		}
		return m
	}
	must("POST", "users", "", map[string]any{"name": "rrboss", "password": pw}, http.StatusCreated)
	admin := rbacLogin(t, ts.URL, "rrboss", pw)
	must("POST", "users", admin, map[string]any{"name": "rrnorth", "password": pw, "roles": []string{"North"}, "attrs": map[string]string{"region": "N"}}, http.StatusCreated)
	north := rbacLogin(t, ts.URL, "rrnorth", pw)

	read := func(table, id string) map[string]any {
		t.Helper()
		recs, err := fs.Engine.Find(ctx, storage.Query{Table: table, Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: id}}})
		if err != nil || len(recs) != 1 {
			t.Fatalf("%s %s: %v %v", table, id, recs, err)
		}
		f := recs[0].Fields
		f["id"] = id
		return f
	}
	posted := func(f map[string]any) bool { return f["posted"] == true }
	noted := func(f map[string]any) bool { return f["note"] == "mine" }
	approval := func(want string) func(map[string]any) bool {
		return func(f map[string]any) bool {
			v, _, _ := fs.Setting(ctx, approvalKey("Ask", f["id"].(string)))
			return strings.Contains(v, `"status":"`+want+`"`)
		}
	}
	for _, c := range []struct {
		what, object, method, path string
		body                       any
		before                     []string // oldingi amallar (administrator)
		reads                      int      // 0 - hammasi
		done                       func(f map[string]any) bool
	}{
		{"ötkaziş", "documents/Deal", "POST", "/post", map[string]any{}, nil, 0, posted},
		{"bekor qiliş", "documents/Deal", "POST", "/unpost", nil, []string{"/post"}, 0, func(f map[string]any) bool { return !posted(f) }},
		// Bekor qilingandan keyin hujjatni faqat boşqa server jarayoni özgartira oladi (docgate.go).
		{"tahrirlab ötkaziş", "documents/Deal", "POST", "/repost", map[string]any{"header": map[string]any{"note": "mine"}}, []string{"/post"}, 3, noted},
		{"saqlaş", "documents/Deal", "PUT", "", map[string]any{"header": map[string]any{"note": "mine"}}, nil, 0, noted},
		{"olib qoyiş", "documents/Deal", "PUT", "", map[string]any{"header": map[string]any{"region": "N", "note": "mine"}}, nil, 0, noted},
		{"belgilaş", "documents/Deal", "POST", "/deletion-mark", map[string]any{"deleted": true}, nil, 0, func(f map[string]any) bool { return f["deleted"] == true }},
		{"ötkazilganni belgilaş", "documents/Deal", "POST", "/deletion-mark", map[string]any{"deleted": true}, []string{"/post"}, 0, func(f map[string]any) bool { return f["deleted"] == true }},
		{"bosqiç", "documents/Deal", "POST", "/state", map[string]any{"state": "done"}, nil, 0, func(f map[string]any) bool { return f["state"] == "done" }},
		// Kelişuv holati alohida yozuv, hujjat versiyasiga bog'lanmaydi: faqat ruxsat tekşiruvidan keyingi öqiş.
		{"kelişuvga yuboriş", "documents/Ask", "POST", "/approval/submit", nil, nil, 1, approval("pending")},
		{"kelişuv", "documents/Ask", "POST", "/approval/decide", map[string]any{"decision": "approve"}, []string{"/approval/submit"}, 1, approval("approved")},
		{"maʼlumotnoma", "catalogs/Clients", "PUT", "", map[string]any{"note": "mine", "version": 2}, nil, 0, noted},
		{"maʼlumotnomani belgilaş", "catalogs/Clients", "POST", "/deletion-mark", map[string]any{"deleted": true}, nil, 0, func(f map[string]any) bool { return f["deleted"] == true }},
	} {
		name := c.object[strings.Index(c.object, "/")+1:]
		moved := 0
		for n := 1; c.reads == 0 || n <= c.reads; n++ {
			new := map[string]any{"region": "N", "note": "a"}
			table := postgres.CatalogTable(name)
			var body any = new
			if strings.HasPrefix(c.object, "documents/") {
				table, body = postgres.DocumentTable(name), map[string]any{"header": new, "sections": map[string]any{}}
			}
			id, _ := must("POST", c.object, admin, body, http.StatusCreated)["id"].(string)
			for _, p := range c.before {
				must("POST", c.object+"/"+id+p, admin, map[string]any{"period": "2026-12-01T10:00:00Z"}, http.StatusOK)
			}
			var state map[string]any // köçirilgandan keyingi holat; nil - köçirilmadi
			fired := false
			fs.table, fs.left = table, n
			fs.fire = func() {
				fired = true
				cur := read(table, id)
				if c.done(cur) {
					return // amal bajarilib böldi, bu oxirgi öqişlar
				}
				if err := fs.Engine.Update(ctx, table, id, map[string]any{"region": "S"}, cur["version"].(int64)); err != nil {
					t.Fatalf("%s: köçiriş: %v", c.what, err)
				}
				state = read(table, id)
			}
			code, m := rbacCall(t, c.method, base+c.object+"/"+id+c.path, north, c.body)
			fs.fire = nil
			if !fired {
				if code >= 300 && c.object != "catalogs/Clients" { // oraliqsiz amal işlaydi
					t.Errorf("%s: %d %v", c.what, code, m)
				}
				break
			}
			if state == nil {
				continue
			}
			moved++
			after := read(table, id)
			if code < 400 || c.done(after) || after["version"] != state["version"] || after["region"] != "S" {
				t.Errorf("%s, %d-öqişdan keyin köçirilgan: %d %v, saqlangani %v", c.what, n, code, m, after)
			}
		}
		if moved == 0 {
			t.Errorf("%s: yozuv köçirilmadi, test hech narsani tekşirmadi", c.what)
		}
	}
}
