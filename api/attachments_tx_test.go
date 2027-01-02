package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Fayl, uning tekşiruvi va tarix hodisasi bitta tranzaksiyada (O224): avval qoida tekşirilib, fayl keyin, hodisa esa undan ham
// keyin alohida yozilardi.

// fileStep - boşqa odam yoki boşqa server şu payt iş qiladi: read - birinçi öqişdan (ruxsat tekşiruvidan) keyin, data - fayllar
// bazadan öqilişidan oldin, write - bazaga yozişdan oldin.
type fileStep struct{ read, data, write func() }

func (h *fileStep) do(fn *func()) {
	if f := *fn; f != nil {
		*fn = nil
		f()
	}
}

type fileSQLite struct {
	*sqlite.Engine
	*fileStep
}

type filePG struct {
	*postgres.Engine
	*fileStep
}

func (f fileSQLite) BeginTx(ctx context.Context) (storage.Tx, error) {
	f.do(&f.write)
	return f.Engine.BeginTx(ctx)
}

func (f filePG) BeginTx(ctx context.Context) (storage.Tx, error) {
	f.do(&f.write)
	return f.Engine.BeginTx(ctx)
}

func (f fileSQLite) Find(ctx context.Context, q storage.Query) ([]storage.Record, error) {
	recs, err := f.Engine.Find(ctx, q)
	f.do(&f.read)
	return recs, err
}

func (f filePG) Find(ctx context.Context, q storage.Query) ([]storage.Record, error) {
	recs, err := f.Engine.Find(ctx, q)
	f.do(&f.read)
	return recs, err
}

func (f fileSQLite) ListAttachments(ctx context.Context, table, id string) ([]storage.Attachment, error) {
	f.do(&f.data)
	return f.Engine.ListAttachments(ctx, table, id)
}

func (f fileSQLite) GetAttachment(ctx context.Context, id string) (storage.Attachment, []byte, error) {
	f.do(&f.data)
	return f.Engine.GetAttachment(ctx, id)
}

func (f fileSQLite) AddAttachment(ctx context.Context, a storage.Attachment, data []byte) error {
	f.do(&f.write)
	return f.Engine.AddAttachment(ctx, a, data)
}

func (f fileSQLite) DeleteAttachment(ctx context.Context, id string) error {
	f.do(&f.write)
	return f.Engine.DeleteAttachment(ctx, id)
}

func (f filePG) ListAttachments(ctx context.Context, table, id string) ([]storage.Attachment, error) {
	f.do(&f.data)
	return f.Engine.ListAttachments(ctx, table, id)
}

func (f filePG) GetAttachment(ctx context.Context, id string) (storage.Attachment, []byte, error) {
	f.do(&f.data)
	return f.Engine.GetAttachment(ctx, id)
}

func (f filePG) AddAttachment(ctx context.Context, a storage.Attachment, data []byte) error {
	f.do(&f.write)
	return f.Engine.AddAttachment(ctx, a, data)
}

func (f filePG) DeleteAttachment(ctx context.Context, id string) error {
	f.do(&f.write)
	return f.Engine.DeleteAttachment(ctx, id)
}

func wrapFiles(s *Server) *fileStep {
	h := &fileStep{}
	switch e := s.Store.(type) {
	case *sqlite.Engine:
		s.Store = fileSQLite{e, h}
	case *postgres.Engine:
		s.Store = filePG{e, h}
	}
	return h
}

func attachTxReg(t *testing.T) *metadata.SchemaRegistry {
	const fields = "  - {name: region, type: string, length: 5}\n  - {name: note, type: string, length: 20, optional: true}\n"
	const scope = "      - {field: region, user_attr: region}\n"
	return rvLoad(t, fstest.MapFS{
		"catalogs/clients.yaml": rvFile("kind: catalog\nname: Clients\nattributes:\n" + fields),
		"registers/turn.yaml":   rvFile("kind: register\nname: Turn\ntype: turnover\ndimensions:\n  - {name: region, type: string, length: 5}\nresources:\n  - {name: qty, type: decimal, precision: 15, scale: 2}\n"),
		"documents/deal.yaml": rvFile("kind: document\nname: Deal\nheader:\n" + fields + "post_registers: [Turn]\n" +
			"script_inline: |\n  movements.Turn.add({region: header.region, qty: decimal(\"1\"), movement_kind: \"receipt\"})\n"),
		"roles/north.yaml": rvFile("kind: role\nname: North\npermissions:\n  catalogs: {Clients: [read, write]}\n  documents: {Deal: [read, write, post]}\n" +
			"row_access:\n  catalogs:\n    Clients:\n" + scope + "  documents:\n    Deal:\n" + scope),
	})
}

func uploadAs(t *testing.T, url, token, name string, data []byte) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", name)
	_, _ = fw.Write(data)
	_ = mw.Close()
	req, _ := http.NewRequest("POST", url, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out := map[string]any{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func (e *repostEnv) files(object, id string) []storage.Attachment {
	e.t.Helper()
	list, err := e.srv.Store.(storage.AttachmentStore).ListAttachments(context.Background(), object, id)
	if err != nil {
		e.t.Fatal(err)
	}
	return list
}

func (e *repostEnv) fileEvents(kind, object, id string) int {
	e.t.Helper()
	evs, err := e.srv.Store.(storage.EventLog).ListEvents(context.Background(), kind, object, id, 0)
	if err != nil {
		e.t.Fatal(err)
	}
	n := 0
	for _, ev := range evs {
		if strings.HasPrefix(ev.Action, "file_") {
			n++
		}
	}
	return n
}

func TestAttachments_EventInTx(t *testing.T) {
	eachStore(t, attachTxReg, func(t *testing.T, e *repostEnv, _ bool) {
		e.t = t
		doc := e.create("documents/Deal", map[string]any{"header": map[string]any{"region": "N", "date": "2026-01-10T09:00:00Z"}})
		client := e.create("catalogs/Clients", map[string]any{"region": "N"})
		for _, o := range []struct{ path, kind, object, id, table string }{
			{"documents/Deal/" + doc, "document", "Deal", doc, postgres.DocumentTable("Deal")},
			{"catalogs/Clients/" + client, "catalog", "Clients", client, postgres.CatalogTable("Clients")},
		} {
			url := e.ts.URL + "/api/v1/" + o.path + "/attachments"
			allow := e.fault("irmoq_events", "NEW.action LIKE 'file%'")
			if resp, m := uploadFile(t, url, "a.png", "image/png", []byte("a")); resp.StatusCode < 300 {
				t.Errorf("%s: fayl qöşildi, hodisasi yöq: %v", o.kind, m)
			}
			allow()
			if n := len(e.files(o.table, o.id)); n != 0 {
				t.Errorf("%s: rad etilgan fayl qoldi: %d", o.kind, n)
			}
			_, m := uploadFile(t, url, "b.png", "image/png", []byte("b"))
			aid := fmt.Sprint(m["id"])
			allow = e.fault("irmoq_events", "NEW.action LIKE 'file%'")
			if code, b := e.call("DELETE", o.path+"/attachments/"+aid, nil); code < 300 {
				t.Errorf("%s: fayl öçdi, hodisasi yöq: %d %v", o.kind, code, b)
			}
			allow()
			had := e.fileEvents(o.kind, o.object, o.id)
			if code, b := e.call("DELETE", o.path+"/attachments/"+aid, nil); code >= 300 {
				t.Fatalf("%s: öçmadi: %d %v", o.kind, code, b)
			}
			if got := e.fileEvents(o.kind, o.object, o.id); got != had+1 || len(e.files(o.table, o.id)) != 0 {
				t.Errorf("%s: fayl hodisalari %d -> %d", o.kind, had, got)
			}
		}
	})
}

// Qoida tekşirilgandan keyin, yozişdan oldin holat özgardi: davr yopildi, hujjat boşqa serverda ötkazildi.
func TestAttachments_RuleAtWrite(t *testing.T) {
	eachStore(t, attachTxReg, func(t *testing.T, e *repostEnv, _ bool) {
		e.t = t
		ctx := context.Background()
		real := e.srv.Store
		table := postgres.DocumentTable("Deal")
		step := wrapFiles(e.srv)
		set := func(key, v string) {
			if err := real.(storage.SettingsStore).SetSetting(ctx, key, v); err != nil {
				t.Fatal(err)
			}
		}
		update := func(id string, f map[string]any) {
			recs, err := real.Find(ctx, storage.Query{Table: table, Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: id}}})
			if err != nil || len(recs) != 1 {
				t.Fatalf("%v %v", recs, err)
			}
			if err := real.Update(ctx, table, id, f, recs[0].Fields["version"].(int64)); err != nil {
				t.Fatal(err)
			}
		}
		for _, c := range []struct {
			what, code string
			del, add   bool // qaysi amal rad etiladi
			change     func(id string)
			undo       func()
		}{
			{"davr yopildi", "period_locked", true, true, func(string) { set(storage.SettingLockDate, "2026-01-31") }, func() { set(storage.SettingLockDate, "") }},
			{"sana yopiq davrga surildi", "period_locked", true, true, func(id string) {
				set(storage.SettingLockDate, "2025-12-31")
				update(id, map[string]any{"date": "2025-12-10T09:00:00Z"})
			}, func() { set(storage.SettingLockDate, "") }},
			{"ötkazildi", "already_posted", true, false, func(id string) { update(id, map[string]any{"posted": true}) }, nil},
			{"töxtagan navbatda", "", true, false, func(id string) {
				set(settingRepostQueue, `{"items":[{"doc":"Deal","id":"`+id+`"}]}`)
			}, func() { set(settingRepostQueue, "") }},
			{"vaqtinça bekor qilingan", "", true, false, func(id string) { set(unpostedKey("Deal", id), "{}") }, nil},
		} {
			for _, del := range []bool{true, false} {
				id := e.create("documents/Deal", map[string]any{"header": map[string]any{"region": "N", "date": "2026-01-10T09:00:00Z"}})
				url := e.ts.URL + "/api/v1/documents/Deal/" + id + "/attachments"
				_, m := uploadFile(t, url, "a.png", "image/png", []byte("a"))
				want := 1
				step.write = func() { c.change(id) }
				var code int
				var b map[string]any
				if del {
					code, b = e.call("DELETE", "documents/Deal/"+id+"/attachments/"+fmt.Sprint(m["id"]), nil)
				} else {
					var resp *http.Response
					resp, b = uploadFile(t, url, "b.png", "image/png", []byte("b"))
					if code = resp.StatusCode; !c.add {
						want = 2
					}
				}
				if step.write != nil {
					t.Fatalf("%s (del=%v): holat özgarmadi, test heç narsani tekşirmadi", c.what, del)
				}
				if refused := del && c.del || !del && c.add; refused != (code >= 400) || refused && c.code != "" && b["code"] != c.code {
					t.Errorf("%s (del=%v): %d %v", c.what, del, code, b)
				}
				if n := len(e.files(table, id)); n != want {
					t.Errorf("%s (del=%v): %d ta fayl, %d ta bölişi kerak", c.what, del, n, want)
				}
				if c.undo != nil {
					c.undo()
				}
			}
		}
	})
}

// Belgilangan hujjat butunlay öçganda fayli ham öşa tranzaksiyada öçadi: fayli öçmasa hujjat ham qoladi, egasiz fayl bölmaydi.
func TestAttachments_PurgeWithOwner(t *testing.T) {
	eachStore(t, attachTxReg, func(t *testing.T, e *repostEnv, pg bool) {
		e.t = t
		id := e.create("documents/Deal", map[string]any{"header": map[string]any{"region": "N", "date": "2026-01-10T09:00:00Z"}})
		if resp, m := uploadFile(t, e.ts.URL+"/api/v1/documents/Deal/"+id+"/attachments", "a.png", "image/png", []byte("a")); resp.StatusCode != http.StatusCreated {
			t.Fatalf("yuklanmadi: %v", m)
		}
		e.ok("POST", "documents/Deal/"+id+"/deletion-mark", map[string]any{"deleted": true})
		if pg {
			e.exec("CREATE FUNCTION stuck() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'disk tölgan'; END $$",
				"CREATE TRIGGER stuck BEFORE DELETE ON irmoq_attachments FOR EACH ROW EXECUTE FUNCTION stuck()")
		} else {
			e.exec("CREATE TRIGGER stuck BEFORE DELETE ON irmoq_attachments BEGIN SELECT RAISE(ABORT, 'disk tölgan'); END")
		}
		table := postgres.DocumentTable("Deal")
		left := func() int {
			recs, err := e.srv.Store.Find(t.Context(), storage.Query{Table: table})
			if err != nil {
				t.Fatal(err)
			}
			return len(recs)
		}
		purge := map[string]any{"items": []map[string]any{{"kind": "document", "name": "Deal", "id": id}}}
		_, b := e.call("POST", "trash/delete", purge)
		if left() != 1 || len(e.files(table, id)) != 1 {
			t.Errorf("fayl öçmadi, hujjat esa öçdi: %v", b)
		}
		if pg {
			e.exec("DROP TRIGGER stuck ON irmoq_attachments", "DROP FUNCTION stuck()")
		} else {
			e.exec("DROP TRIGGER stuck")
		}
		_, b = e.call("POST", "trash/delete", purge)
		if left() != 0 || len(e.files(table, id)) != 0 {
			t.Errorf("hujjat yoki fayli qoldi: %v", b)
		}
	})
}

// Ruxsat tekşirilgandan keyin yozuv boşqa hududga ötdi: çeklangan foydalanuvçi faylini körmaydi, qöşmaydi, öçirmaydi.
func TestAttachments_RowMoved(t *testing.T) {
	for _, b := range rvBackends() {
		t.Run(b.name, func(t *testing.T) {
			var step *fileStep
			var real storage.Engine
			ts := b.open(t, attachTxReg(t), func(s *Server) {
				real = s.Store
				s.AuthPath = filepath.Join(testutil.TempDir(t), "auth.json")
				step = wrapFiles(s)
			})
			base, ctx := ts.URL+"/api/v1/", context.Background()
			const pw = "correct-horse-1"
			must := func(method, p, token string, body any, want int) map[string]any {
				t.Helper()
				code, m := rbacCall(t, method, base+p, token, body)
				if code != want {
					t.Fatalf("%s %s: %d %v", method, p, code, m)
				}
				return m
			}
			must("POST", "users", "", map[string]any{"name": "atboss", "password": pw}, http.StatusCreated)
			admin := rbacLogin(t, ts.URL, "atboss", pw)
			must("POST", "users", admin, map[string]any{"name": "atnorth", "password": pw, "roles": []string{"North"}, "attrs": map[string]string{"region": "N"}}, http.StatusCreated)
			north := rbacLogin(t, ts.URL, "atnorth", pw)
			as := real.(storage.AttachmentStore)
			for _, object := range []string{"documents/Deal", "catalogs/Clients"} {
				table, body := postgres.CatalogTable("Clients"), map[string]any{"region": "N"}
				if object == "documents/Deal" {
					table, body = postgres.DocumentTable("Deal"), map[string]any{"header": map[string]any{"region": "N"}}
				}
				for _, op := range []string{"list", "get", "add", "delete"} {
					for _, at := range []string{"read", "data", "write"} {
						if at == "write" && (op == "list" || op == "get") || at == "data" && op == "add" {
							continue // bu amalda bunday qadam yöq
						}
						id := fmt.Sprint(must("POST", object, admin, body, http.StatusCreated)["id"])
						aid := fmt.Sprintf("file-%s-%s-%s", object, op, at)
						aid = strings.ReplaceAll(aid, "/", "-")
						if err := as.AddAttachment(ctx, storage.Attachment{ID: aid, Table: table, ObjectID: id, FileName: "sir.png", ContentType: "image/png", Size: 1}, []byte("x")); err != nil {
							t.Fatal(err)
						}
						moved := false
						move := func() {
							recs, err := real.Find(ctx, storage.Query{Table: table, Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: id}}})
							if err == nil && len(recs) == 1 {
								err = real.Update(ctx, table, id, map[string]any{"region": "S"}, recs[0].Fields["version"].(int64))
							}
							if err != nil {
								t.Fatal(err)
							}
							moved = true
						}
						*map[string]*func(){"read": &step.read, "data": &step.data, "write": &step.write}[at] = move
						var code int
						var m any
						url := base + object + "/" + id + "/attachments"
						switch op {
						case "list":
							code, m = rbacCall(t, "GET", url, north, nil)
						case "get":
							code, m = rbacCall(t, "GET", url+"/"+aid, north, nil)
						case "delete":
							code, m = rbacCall(t, "DELETE", url+"/"+aid, north, nil)
						case "add":
							code, m = uploadAs(t, url, north, "b.png", []byte("b"))
						}
						step.read, step.data, step.write = nil, nil, nil
						if !moved {
							t.Fatalf("%s %s %s: yozuv köçmadi, test heç narsani tekşirmadi", object, op, at)
						}
						if code != http.StatusNotFound {
							t.Errorf("%s %s, %s dan keyin köçirilgan: %d %v", object, op, at, code, m)
						}
						list, err := as.ListAttachments(ctx, table, id)
						if err != nil || len(list) != 1 {
							t.Errorf("%s %s %s: fayllar %v %v", object, op, at, list, err)
						}
						kind := map[string]string{"documents/Deal": "document", "catalogs/Clients": "catalog"}[object]
						evs, _ := real.(storage.EventLog).ListEvents(ctx, kind, strings.SplitN(object, "/", 2)[1], id, 0)
						for _, ev := range evs {
							if strings.HasPrefix(ev.Action, "file_") {
								t.Errorf("%s %s %s: rad etilgan amal hodisasi: %+v", object, op, at, ev)
							}
						}
					}
				}
			}
		})
	}
}
