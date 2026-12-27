package api

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
)

// D6 (0.59): "hozir falonçi tahrirlamoqda".

func editingSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	reg, err := metadata.LoadFS(fstest.MapFS{
		"documents/note.yaml":  file("kind: document\nname: Note\nheader:\n  - {name: text, type: string, length: 50}\n  - {name: branch, type: string, length: 20, optional: true}\n"),
		"roles/writer.yaml":    file("kind: role\nname: Writer\npermissions:\n  documents: {Note: [read, write]}\n"),
		"roles/reader.yaml":    file("kind: role\nname: Reader\npermissions:\n  documents: {Note: [read]}\n"),
		"roles/northside.yaml": file("kind: role\nname: North\npermissions:\n  documents: {Note: [read, write]}\nrow_access:\n  documents:\n    Note:\n      - {field: branch, user_attr: branch}\n"),
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

// tab - bitta brauzer yorlig'i: jonli oqim va forma holati.
type tab struct {
	t             *testing.T
	base, tok, id string
	ch            <-chan sseEvent
	stop          func()
}

func openTab(t *testing.T, base, tok, id string) *tab {
	t.Helper()
	b := &tab{t: t, base: base, tok: tok, id: id}
	b.connect()
	t.Cleanup(func() { b.stop() })
	return b
}

func (b *tab) connect() {
	b.t.Helper()
	req, _ := http.NewRequest(http.MethodGet, b.base+"/api/v1/events", nil)
	req.Header.Set(clientHdr, b.id)
	if b.tok != "" {
		req.Header.Set("Authorization", "Bearer "+b.tok)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		b.t.Fatalf("events: %v %v", resp, err)
	}
	ch := make(chan sseEvent, 64)
	go func() {
		defer close(ch)
		var ev sseEvent
		for sc := bufio.NewScanner(resp.Body); sc.Scan(); {
			switch line := sc.Text(); {
			case strings.HasPrefix(line, "event: "):
				ev.Type = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "data: "):
				_ = json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &ev.Data)
			case line == "" && ev.Type != "":
				if ev.Type == "ready" || ev.Type == editingEvent {
					ch <- ev
				}
				ev = sseEvent{}
			}
		}
	}()
	b.ch, b.stop = ch, func() { resp.Body.Close() }
	if ev := sseNext(b.t, ch); ev.Type != "ready" {
		b.t.Fatalf("birinçi hodisa: %v", ev)
	}
}

// names - "ali", "ali*" (özi, boşqa oynada), "?" (kirişsiz).
func names(t *testing.T, data map[string]any) string {
	t.Helper()
	list, ok := data["editors"].([]any)
	if !ok {
		t.Fatalf("editors röyxat emas: %v", data)
	}
	var out []string
	for _, e := range list {
		m := e.(map[string]any)
		n := sv(m["user"])
		if n == "" {
			n = "?"
		}
		if m["self"] == true {
			n += "*"
		}
		if at, err := time.Parse(time.RFC3339, sv(m["since"])); err != nil || time.Since(at) > time.Minute {
			t.Errorf("boşlangan payti: %v", m["since"])
		}
		out = append(out, n)
	}
	return strings.Join(out, ",")
}

func (b *tab) call(doc, state string) (int, map[string]any) {
	b.t.Helper()
	body, _ := json.Marshal(map[string]string{"state": state})
	req, _ := http.NewRequest(http.MethodPost, b.base+"/api/v1/documents/Note/"+doc+"/editing", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(clientHdr, b.id)
	if b.tok != "" {
		req.Header.Set("Authorization", "Bearer "+b.tok)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func (b *tab) form(doc, state, want string) {
	b.t.Helper()
	code, out := b.call(doc, state)
	if code != http.StatusOK {
		b.t.Fatalf("%s %s: %d %v", b.id, state, code, out)
	}
	if got := names(b.t, out); got != want {
		b.t.Errorf("%s %s: %q, kutilgan %q", b.id, state, got, want)
	}
}

func (b *tab) sees(doc, want string) {
	b.t.Helper()
	ev := sseNext(b.t, b.ch)
	if ev.Type != editingEvent || ev.Data["document"] != "Note" || ev.Data["id"] != doc {
		b.t.Fatalf("%s hodisasi: %v", b.id, ev)
	}
	if got := names(b.t, ev.Data); got != want {
		b.t.Errorf("%s köradi: %q, kutilgan %q", b.id, got, want)
	}
}

func (b *tab) quiet() { b.t.Helper(); sseNone(b.t, b.ch) }

func newNote(t *testing.T, base, tok, text, branch string) string {
	t.Helper()
	code, out := rbacCall(t, "POST", base+"/api/v1/documents/Note", tok, map[string]any{"header": map[string]any{"text": text, "branch": branch}, "sections": map[string]any{}})
	if code != http.StatusCreated {
		t.Fatalf("hujjat: %d %v", code, out)
	}
	return sv(out["id"])
}

func TestSQLite_Editing(t *testing.T) {
	runEditing(t, func(fn func(*Server)) *httptest.Server { return testServerSQLiteReg(t, editingSchema(t), nil, fn) })
}

func TestIntegration_Editing(t *testing.T) {
	runEditing(t, func(fn func(*Server)) *httptest.Server { return testServerPostgresReg(t, editingSchema(t), nil, fn) })
}

func runEditing(t *testing.T, start func(func(*Server)) *httptest.Server) {
	base := start(func(s *Server) {
		s.AuthPath = filepath.Join(t.TempDir(), "auth.json")
		s.live.grace = 700 * time.Millisecond
	}).URL
	const pw = "correct-horse-1"
	user := func(tok, name string, extra map[string]any) string {
		t.Helper()
		body := map[string]any{"name": name, "password": pw}
		for k, v := range extra {
			body[k] = v
		}
		if code, b := rbacCall(t, "POST", base+"/api/v1/users", tok, body); code != http.StatusCreated {
			t.Fatalf("%s: %d %v", name, code, b)
		}
		return rbacLogin(t, base, name, pw)
	}
	boss := user("", "boss", nil)
	aliTok := user(boss, "ali", map[string]any{"roles": []string{"Writer"}})
	valiTok := user(boss, "vali", map[string]any{"roles": []string{"Writer"}})
	readTok := user(boss, "reader", map[string]any{"roles": []string{"Reader"}})
	northTok := user(boss, "north", map[string]any{"roles": []string{"North"}, "attrs": map[string]string{"branch": "N"}})
	d1, d2 := newNote(t, base, boss, "bir", "N"), newNote(t, base, boss, "ikki", "S")

	ali, vali := openTab(t, base, aliTok, "tab-ali"), openTab(t, base, valiTok, "tab-vali")
	other := openTab(t, base, boss, "tab-boss") // boşqa hujjat oçiq

	// Şunçaki oçiq forma heç kimni ogohlantirmaydi.
	ali.form(d1, "open", "")
	vali.form(d1, "open", "")
	other.form(d2, "open", "")
	vali.quiet()

	// Ali özgartira boşladi: Vali darhol biladi, boşqa hujjatdagi odam esa yöq. Qayta xabar takrorlanmaydi.
	ali.form(d1, "edit", "")
	vali.sees(d1, "ali")
	ali.form(d1, "edit", "")
	vali.quiet()
	other.quiet()
	ali.quiet()

	// Kech oçgan ham körsin; Alining özi boşqa oynada oçsa - özi ekani aytiladi.
	late := openTab(t, base, boss, "tab-late")
	late.form(d1, "open", "ali")
	twin := openTab(t, base, aliTok, "tab-ali2")
	twin.form(d1, "open", "ali*")
	twin.form(d1, "leave", "")

	// Ikkalasi ham özgartirsa har kim boşqasini köradi.
	vali.form(d1, "edit", "ali")
	ali.sees(d1, "vali")
	late.sees(d1, "ali,vali")
	vali.form(d1, "open", "ali") // özgarişni qaytardi yoki saqladi
	ali.sees(d1, "")
	late.sees(d1, "ali")

	// Boşqa hujjatga ötdi: avvalgisi boşadi, keçikkan "leave" yangisiga tegmaydi.
	ali.form(d2, "edit", "")
	vali.sees(d1, "")
	late.sees(d1, "")
	other.sees(d2, "ali")
	ali.form(d1, "leave", "")
	other.quiet()

	// Oqim bir zum uzildi - yozuv qoladi; brauzer yopildi - muhlatdan keyin özi ketadi.
	ali.stop()
	time.Sleep(100 * time.Millisecond)
	ali.connect()
	time.Sleep(900 * time.Millisecond)
	other.quiet()
	ali.stop()
	other.sees(d2, "")

	// Oqimi umuman yöq yorliq ham abadiy qolmaydi.
	ghost := &tab{t: t, base: base, tok: valiTok, id: "tab-ghost"}
	ghost.form(d2, "edit", "")
	other.sees(d2, "vali")
	other.sees(d2, "")

	// Huquq: öqiydigan odam va begona qator - forma holatini yubora olmaydi, röyxatni ham ololmaydi.
	reader, north := &tab{t: t, base: base, tok: readTok, id: "tab-r"}, &tab{t: t, base: base, tok: northTok, id: "tab-n"}
	if code, out := reader.call(d1, "open"); code != http.StatusForbidden {
		t.Errorf("öqiydigan: %d %v", code, out)
	}
	if code, out := north.call(d2, "open"); code != http.StatusNotFound {
		t.Errorf("begona qator: %d %v", code, out)
	}
	north.form(d1, "open", "")
	if code, out := (&tab{t: t, base: base, id: "tab-x"}).call(d1, "open"); code != http.StatusUnauthorized {
		t.Errorf("kirişsiz: %d %v", code, out)
	}

	// Begona yorliq belgisi bilan boşqaning yozuvini öçirib bölmaydi.
	vali.form(d1, "edit", "")
	late.sees(d1, "vali")
	(&tab{t: t, base: base, tok: aliTok, id: "tab-vali"}).form(d1, "leave", "")
	late.quiet()

	// Notögri sörov.
	for _, bad := range []*tab{{t: t, base: base, tok: aliTok, id: ""}, {t: t, base: base, tok: aliTok, id: "x y"}} {
		if code, out := bad.call(d1, "open"); code != http.StatusBadRequest {
			t.Errorf("belgi %q: %d %v", bad.id, code, out)
		}
	}
	if code, out := ali.call(d1, "sleep"); code != http.StatusBadRequest {
		t.Errorf("holat: %d %v", code, out)
	}

	// Bu blokirovka emas: Vali tahrirlab turganda ham boss saqlay oladi.
	if code, out := rbacCall(t, "PUT", base+"/api/v1/documents/Note/"+d1, boss, map[string]any{"header": map[string]any{"text": "yangi", "branch": "N"}, "sections": map[string]any{}}); code/100 != 2 {
		t.Errorf("saqlaş: %d %v", code, out)
	}
}

// Bitta hisob, bitta yorliq belgisi, ikki kiriş: biri bekor qilinsa ikkinçisi formani hali uşlab turibdi, belgi qolişi kerak
// (Codex topilmasi, 2026-12-27). Oxirgisi ham ketsa belgi darhol öçadi.
func TestSQLite_EditingSecondStream(t *testing.T) {
	base := testServerSQLiteReg(t, editingSchema(t), nil, func(s *Server) {
		s.AuthPath = filepath.Join(testutil.TempDir(t), "auth.json")
		s.live.grace = time.Hour
	}).URL
	const pw = "correct-horse-1"
	do := func(method, p, tok string, body any, want int) {
		t.Helper()
		if code, m := rbacCall(t, method, base+"/api/v1/"+p, tok, body); code != want {
			t.Fatalf("%s %s: %d %v, kutilgan %d", method, p, code, m, want)
		}
	}
	do("POST", "users", "", map[string]any{"name": "boss", "password": pw}, http.StatusCreated)
	boss := rbacLogin(t, base, "boss", pw)
	do("POST", "users", boss, map[string]any{"name": "ali", "password": pw, "roles": []string{"Writer"}}, http.StatusCreated)
	doc := newNote(t, base, boss, "bir", "")
	first, second := rbacLogin(t, base, "ali", pw), rbacLogin(t, base, "ali", pw)

	watch := openTab(t, base, boss, "tab-boss")
	watch.form(doc, "open", "")
	openTab(t, base, first, "tab-ali")
	b := openTab(t, base, second, "tab-ali")
	b.form(doc, "edit", "")
	watch.sees(doc, "ali")

	do("POST", "auth/logout", first, nil, http.StatusOK)
	watch.quiet()
	watch.form(doc, "open", "ali")

	do("POST", "auth/logout", second, nil, http.StatusOK)
	watch.sees(doc, "")
}

// Kirişsiz rejim: nom yöq, lekin boşqa oyna borligi körinadi. Hujjat özgarişlari tarixiga heç narsa yozilmaydi.
func TestSQLite_EditingOpenMode(t *testing.T) {
	base := testServerSQLiteReg(t, editingSchema(t), nil, nil).URL
	d := newNote(t, base, "", "bir", "")
	a, b := openTab(t, base, "", "tab-a"), openTab(t, base, "", "tab-b")
	a.form(d, "edit", "")
	b.form(d, "open", "?")
	a.form(d, "leave", "")
	b.sees(d, "")
	_, h := rbacCallList(t, base+"/api/v1/history/document/Note/"+d, "")
	if len(h) != 1 {
		t.Errorf("tarix: %v", h)
	}
}

// Röyxat çegarasi: tölganda iş töxtamaydi.
func TestEditing_Limit(t *testing.T) {
	var h liveHub
	h.grace = time.Hour
	now := time.Now()
	for i := 0; i < maxEditing+5; i++ {
		h.setForm(tabKey{client: fmt.Sprint(i)}, "D", "1", "edit", now)
	}
	if len(h.forms) != maxEditing {
		t.Errorf("yozuvlar: %d", len(h.forms))
	}
	if l, _ := h.setForm(tabKey{client: "yangi"}, "D", "1", "open", now); len(l) != maxEditing {
		t.Errorf("töla röyxatda körinadi: %d", len(l))
	}
}

// Qoralamani ikki kişi oçgan: keyin saqlagani birinçisining işini bildirmay öçirib yubormasin (avval şunday edi).
func TestSQLite_DraftVersion(t *testing.T) { runDraftVersion(t, testServerSQLiteReg) }

func TestIntegration_DraftVersion(t *testing.T) { runDraftVersion(t, testServerPostgresReg) }

func runDraftVersion(t *testing.T, start func(*testing.T, *metadata.SchemaRegistry, func() time.Time, func(*Server)) *httptest.Server) {
	reg, err := metadata.LoadFS(fstest.MapFS{"documents/note.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: Note\nstates: [new, done]\nheader:\n  - {name: text, type: string, length: 50}\n")}}, ".")
	if err != nil {
		t.Fatal(err)
	}
	base := start(t, reg, nil, nil).URL + "/api/v1/documents/Note"
	_, made := rbacCall(t, "POST", base, "", map[string]any{"header": map[string]any{"text": "bir"}})
	url := base + "/" + sv(made["id"])
	text := func() (string, any) {
		t.Helper()
		_, d := rbacCall(t, "GET", url, "", nil)
		h := d["header"].(map[string]any)
		return sv(h["text"]), h["version"]
	}
	put := func(text string, version any) (int, map[string]any) {
		t.Helper()
		body := map[string]any{"header": map[string]any{"text": text}, "sections": map[string]any{}}
		if version != nil {
			body["version"] = version
		}
		return rbacCall(t, "PUT", url, "", body)
	}
	_, opened := text() // ikkalasi ham şu versiyani oçdi

	code, ali := put("Ali", opened)
	if code != http.StatusOK || ali["version"] == nil {
		t.Fatalf("birinçi saqlaş: %d %v", code, ali)
	}
	if code, out := put("Vali", opened); code != http.StatusConflict || out["code"] != "stale_state" {
		t.Errorf("keyin saqlagan: %d %v", code, out)
	}
	if got, v := text(); got != "Ali" || v != ali["version"] {
		t.Errorf("birinçisining işi: %q, versiya %v (javobda %v)", got, v, ali["version"])
	}

	// Şu formaning özi yana saqlaydi; bosqiçni almaştiriş ham uni eskirtirmaydi - yangi versiya javobda.
	code, again := put("Ali 2", ali["version"])
	if code != http.StatusOK {
		t.Fatalf("yana saqlaş: %d %v", code, again)
	}
	code, st := rbacCall(t, "POST", url+"/state", "", map[string]any{"state": "done"})
	if _, v := text(); code != http.StatusOK || st["version"] != v || v == again["version"] {
		t.Errorf("bosqiç: %d %v, versiya %v", code, st, v)
	}
	code, same := rbacCall(t, "POST", url+"/state", "", map[string]any{"state": "done"})
	if code != http.StatusOK || same["version"] != st["version"] {
		t.Errorf("özgarmagan bosqiç: %d %v", code, same)
	}
	if code, out := put("Ali 3", st["version"]); code != http.StatusOK {
		t.Errorf("bosqiçdan keyin: %d %v", code, out)
	}

	// Versiyasiz sörov (taşqi dasturlar) avvalgidek: tekşiruv yöq, javob 204.
	if code, out := put("integratsiya", nil); code != http.StatusNoContent {
		t.Errorf("versiyasiz: %d %v", code, out)
	}
	for _, bad := range []any{"1", 1.5, -1} {
		if code, out := put("x", bad); code != http.StatusBadRequest {
			t.Errorf("versiya %v: %d %v", bad, code, out)
		}
	}
}
