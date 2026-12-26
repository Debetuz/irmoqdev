package api

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Ötkaziş huquqlari alohida (0.59, postrights.go): `post` avvalgidek hammasini beradi, `post_only` - faqat bugungi sana
// bilan ötkaziş, `unpost`, `edit_posted`, `backdate` esa bittalab qöşiladi.

const (
	rightsToday = "2026-03-20T09:00:00Z" // pastNow kuni
	rightsYest  = "2026-03-19T09:00:00Z"
)

func postRightsFS() fstest.MapFS {
	fs := errInfoFS()
	for name := range fs {
		if len(name) > 6 && name[:6] == "roles/" {
			delete(fs, name)
		}
	}
	role := func(name, sale, extra string) {
		fs["roles/"+name+".yaml"] = &fstest.MapFile{Data: []byte("kind: role\nname: " + name + "\npermissions:\n  catalogs:\n    \"*\": [read, write]\n" +
			"  registers:\n    \"*\": [read]\n  documents:\n    Sale: [" + sale + "]\n" + extra)}
	}
	role("Full", "read, write, post", "")
	role("Cashier", "read, write, post_only", "")
	role("Undoer", "read, unpost", "")
	role("Editor", "read, write, post_only, edit_posted", "")
	role("Dater", "read, write, post_only, backdate", "")
	role("Reader", "read, write", "")
	role("OwnUndoer", "read, unpost", "row_access:\n  documents:\n    Sale:\n      - {field: place, user_attr: place}\n")
	return fs
}

type rightsEnv struct {
	*pastEnv
	item   string
	tokens map[string]string
}

func postRightsServer(t *testing.T, pg bool) *rightsEnv {
	t.Helper()
	e := &rightsEnv{pastEnv: pastServer(t, pg, postRightsFS()), tokens: map[string]string{}}
	e.item = e.pastEnv.item("Un")
	e.pastEnv.post("Receipt", "2026-03-01T09:00:00Z", e.item, "1000")
	const pw = "correct-horse-1"
	user := func(name string, attrs map[string]any, roles ...string) {
		t.Helper()
		body := map[string]any{"name": name, "password": pw, "roles": roles}
		if attrs != nil {
			body["attrs"] = attrs
		}
		code, b := rbacCall(t, "POST", e.base+"/api/v1/users", e.token, body)
		if code >= 300 {
			t.Fatalf("user %s: %d %v", name, code, b)
		}
		b = e.call("POST", "auth/login", map[string]any{"username": name, "password": pw}, 200)
		e.tokens[name], _ = b["token"].(string)
		if e.token == "" {
			e.token = e.tokens[name]
		}
	}
	user("boss", nil, "admin")
	for _, r := range []string{"Full", "Cashier", "Undoer", "Editor", "Dater", "Reader"} {
		user(r, nil, r)
	}
	user("Both", nil, "Cashier", "Undoer")
	user("Own", map[string]any{"place": e.place}, "Cashier", "OwnUndoer")
	user("Alien", map[string]any{"place": "00000000-0000-0000-0000-000000000001"}, "Cashier", "OwnUndoer")
	return e
}

// as - amal foydalanuvçi nomidan. denied - kutilgan rad etiş sababi ("" - bajariladi).
func (e *rightsEnv) as(user, what, path string, body map[string]any, denied string) {
	e.t.Helper()
	if body == nil {
		body = map[string]any{}
	}
	code, b := rbacCall(e.t, "POST", e.base+"/api/v1/documents/Sale/"+path, e.tokens[user], body)
	if denied == "" {
		if code >= 300 {
			e.t.Errorf("%s, %s: %d %v", user, what, code, b)
		}
		return
	}
	info, _ := b["info"].(map[string]any)
	if code != http.StatusForbidden || b["code"] != "forbidden" || info["denied"] != denied {
		e.t.Errorf("%s, %s: %d %v; kutilgan 403, denied %q", user, what, code, b, denied)
	}
}

func (e *rightsEnv) draft(date string) string {
	e.t.Helper()
	return e.mk("documents/Sale", e.body(date, e.item, "1"))
}

func (e *rightsEnv) posted(date string) string {
	e.t.Helper()
	id, _ := e.pastEnv.post("Sale", date, e.item, "1")
	return id
}

func (e *rightsEnv) state(what, id string, posted, deleted bool, date string) {
	e.t.Helper()
	h := e.call("GET", "documents/Sale/"+id, nil, 200)["header"].(map[string]any)
	if h["posted"] != posted || h["deleted"] != deleted || (date != "" && h["date"] != date) {
		e.t.Errorf("%s: posted %v, deleted %v, date %v; kutilgan %v, %v, %s", what, h["posted"], h["deleted"], h["date"], posted, deleted, date)
	}
}

func TestPostRights_Actions(t *testing.T) {
	bothBackends(t, func(t *testing.T, pg bool) {
		e := postRightsServer(t, pg)
		mark := map[string]any{"deleted": true}
		// amal -> foydalanuvçi -> rad etiş sababi ("" - mumkin)
		for _, c := range []struct {
			what, action, date, newDate string
			posted                      bool
			want                        map[string]string
		}{
			{what: "bugungi hujjatni ötkaziş", action: "post", date: rightsToday,
				want: map[string]string{"Full": "", "Cashier": "", "Editor": "", "Dater": "", "Both": "", "Undoer": "post", "Reader": "post"}},
			{what: "keçagi hujjatni ötkaziş", action: "post", date: rightsYest,
				want: map[string]string{"Full": "", "Dater": "", "Cashier": "backdate", "Editor": "backdate", "Both": "backdate"}},
			{what: "bekor qiliş", action: "unpost", date: rightsYest, posted: true,
				want: map[string]string{"Full": "", "Undoer": "", "Both": "", "Own": "", "Cashier": "unpost", "Editor": "unpost", "Dater": "unpost", "Reader": "unpost"}},
			{what: "ötkazilganni belgilaş", action: "deletion-mark", date: rightsToday, posted: true,
				want: map[string]string{"Full": "", "Both": "", "Own": "", "Cashier": "unpost", "Editor": "unpost", "Dater": "unpost", "Reader": "unpost", "Alien": "unpost"}},
			{what: "qoralamani belgilaş", action: "deletion-mark", date: rightsYest,
				want: map[string]string{"Full": "", "Cashier": "", "Editor": "", "Reader": "", "Alien": ""}},
			{what: "ötkazilganni özgartiriş", action: "repost", date: rightsToday, newDate: "2026-03-20T10:00:00Z", posted: true,
				want: map[string]string{"Full": "", "Editor": "", "Cashier": "edit_posted", "Dater": "edit_posted", "Both": "edit_posted", "Reader": "edit_posted"}},
			{what: "sanani keçaga suriş", action: "repost", date: rightsToday, newDate: rightsYest, posted: true,
				want: map[string]string{"Full": "", "Editor": "backdate"}},
			{what: "keçagini bugunga suriş", action: "repost", date: rightsYest, newDate: rightsToday, posted: true,
				want: map[string]string{"Full": "", "Editor": "backdate"}},
			{what: "keçagi, sana yuborilmagan", action: "repost", date: rightsYest, posted: true,
				want: map[string]string{"Full": "", "Editor": "backdate"}},
		} {
			for _, user := range sortedKeys(c.want) {
				denied := c.want[user]
				id := ""
				if c.posted {
					id = e.posted(c.date)
				} else {
					id = e.draft(c.date)
				}
				var body map[string]any
				switch c.action {
				case "deletion-mark":
					body = mark
				case "repost":
					if body = e.body(c.newDate, e.item, "2"); c.newDate == "" {
						delete(body["header"].(map[string]any), "date")
					}
				}
				e.as(user, c.what, id+"/"+c.action, body, denied)
				wantPosted, deleted, date := c.posted, false, c.date
				if denied == "" {
					wantPosted = c.action == "post" || c.action == "repost"
					deleted = c.action == "deletion-mark"
					if c.newDate != "" {
						date = c.newDate
					}
				}
				e.state(user+", "+c.what, id, wantPosted, deleted, date)
			}
		}
	})
}

// Harakatlar sanasi alohida berilganda ham hujjat sanasi tekşiriladi va aksinça.
func TestPostRights_Period(t *testing.T) {
	bothBackends(t, func(t *testing.T, pg bool) {
		e := postRightsServer(t, pg)
		e.as("Cashier", "bugungi hujjat, keçagi davr", e.draft(rightsToday)+"/post", map[string]any{"period": rightsYest}, "backdate")
		e.as("Cashier", "keçagi hujjat, bugungi davr", e.draft(rightsYest)+"/post", map[string]any{"period": rightsToday}, "backdate")
		e.as("Cashier", "bugungi hujjat, bugungi davr", e.draft(rightsToday)+"/post", map[string]any{"period": rightsToday}, "")
	})
}

func TestPostRights_Metadata(t *testing.T) {
	e := postRightsServer(t, false)
	want := map[string][5]bool{ // can_write, can_post, can_unpost, can_edit_posted, can_backdate
		"boss": {true, true, true, true, true}, "Full": {true, true, true, true, true},
		"Cashier": {true, true, false, false, false}, "Undoer": {false, false, true, false, false},
		"Editor": {true, true, false, true, false}, "Dater": {true, true, false, false, true},
		"Reader": {true, false, false, false, false}, "Both": {true, true, true, false, false},
	}
	for _, user := range sortedKeys(want) {
		_, b := rbacCall(t, "GET", e.base+"/api/v1/metadata", e.tokens[user], nil)
		var sale map[string]any
		for _, d := range b["documents"].([]any) {
			if m := d.(map[string]any); m["name"] == "Sale" {
				sale = m
			}
		}
		for i, k := range []string{"can_write", "can_post", "can_unpost", "can_edit_posted", "can_backdate"} {
			if sale[k] != want[user][i] {
				t.Errorf("%s: %s = %v, kutilgan %v", user, k, sale[k], want[user][i])
			}
		}
	}
}

// 1C'dan yuklab darhol ötkaziş: davr orqa sanadan boşlansa hujjatlar yarmi ötmay qolgunça emas, boşida rad etiladi.
func TestPostRights_OneCDocSync(t *testing.T) {
	layer := t.TempDir()
	if err := os.MkdirAll(filepath.Join(layer, "roles"), 0o755); err != nil {
		t.Fatal(err)
	}
	role := "kind: role\nname: Loader\npermissions:\n  catalogs:\n    \"*\": [read, write]\n  documents:\n    \"*\": [read, write, post_only]\n"
	if err := os.WriteFile(filepath.Join(layer, "roles", "loader.yaml"), []byte(role), 0o644); err != nil {
		t.Fatal(err)
	}
	reg, err := metadata.LoadDirs(filepath.Join("..", "configs", "savdo"), layer)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "auth.json")
	ts := testServerSQLiteReg(t, reg, nil, func(s *Server) { s.AuthPath, s.Now = path, func() time.Time { return pastNow } })
	const pw = "correct-horse-1"
	login := func(name, admin string, roles ...string) string {
		t.Helper()
		if code, b := rbacCall(t, "POST", ts.URL+"/api/v1/users", admin, map[string]any{"name": name, "password": pw, "roles": roles}); code != http.StatusCreated {
			t.Fatalf("%s: %d %v", name, code, b)
		}
		_, b := rbacCall(t, "POST", ts.URL+"/api/v1/auth/login", "", map[string]any{"username": name, "password": pw})
		return b["token"].(string)
	}
	token := login("loader", login("boss", "", "admin"), "Loader")
	for _, c := range []struct {
		from   string
		post   bool
		denied any
	}{{"2026-03-19", true, "backdate"}, {"2026-03-20", true, nil}, {"2026-03-19", false, nil}} {
		code, b := rbacCall(t, "POST", ts.URL+"/api/v1/documents/CashIn/onec-sync", token, map[string]any{"onec": "buh",
			"object": "Document_ПоступлениеНаРасчетныйСчет", "from": c.from, "to": "2026-03-20", "post": c.post})
		info, _ := b["info"].(map[string]any)
		if info["denied"] != c.denied || (code == http.StatusForbidden) != (c.denied != nil) || (c.denied == nil && b["code"] != "onec_not_configured") {
			t.Errorf("%s, post %v: %d %v", c.from, c.post, code, b)
		}
	}
}
