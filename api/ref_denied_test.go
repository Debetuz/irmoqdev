package api

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// O56: maʼlumotnomani öqiş huquqi yöq odamga jurnal `where:` şartini server qöllaydi (`?journal=`); öçiq opsiya yaşirgan
// obyektlar /metadata ning `feature_hidden` bölimida faqat öqiş huquqi borga va yaşirin maydonlarsiz beriladi.
func refDeniedReg(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	role := func(name, body string) *fstest.MapFile {
		return f("kind: role\nname: " + name + "\npermissions:\n  documents:\n    In: [read]\n" + body)
	}
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/a.yaml": f("kind: catalog\nname: Accs\nattributes:\n  - {name: title, type: string, length: 50}\n" +
			"  - {name: kind, type: enum, values: [bank, cash]}\n  - {name: main, type: bool}\n"),
		"documents/in.yaml": f("kind: document\nname: In\nheader:\n  - {name: note, type: string, length: 50}\n" +
			"  - {name: acc, type: ref, ref: Catalog.Accs, optional: true}\n"),
		"documents/out.yaml": f("kind: document\nname: Out\nheader:\n  - {name: note, type: string, length: 50}\n"),
		"j.yaml":             f("kind: journal\nname: Bank\ndocuments: [In]\nwhere:\n  acc: {kind: bank, main: \"true\"}\n"),
		"c.yaml": f("kind: constants\nconstants:\n  - name: use_accs\n    type: bool\n    default: false\n" +
			"    feature:\n      group: {ru: \"X\"}\n      hides: [Catalog.Accs]\n"),
		"roles/clerk.yaml":  role("Clerk", ""),
		"roles/reader.yaml": role("Reader", "  catalogs:\n    Accs: [read]\n"),
		"roles/masked.yaml": role("Masked", "  catalogs:\n    Accs: [read]\nhidden_fields:\n  catalogs:\n    Accs: [kind]\n"),
		"roles/region.yaml": role("Region", "  catalogs:\n    Accs: [read]\nrow_access:\n  catalogs:\n    Accs:\n      - {field: title, value: Kassa}\n"),
		"roles/nofld.yaml":  role("NoField", "hidden_fields:\n  documents:\n    In: [acc]\n"),
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_RefDenied(t *testing.T) {
	path := filepath.Join(t.TempDir(), "auth.json")
	runRefDenied(t, testServerSQLiteReg(t, refDeniedReg(t), nil, func(s *Server) { s.AuthPath = path }))
}

func TestIntegration_RefDenied(t *testing.T) {
	path := filepath.Join(t.TempDir(), "auth.json")
	runRefDenied(t, testServerPostgresReg(t, refDeniedReg(t), nil, func(s *Server) { s.AuthPath = path }))
}

func runRefDenied(t *testing.T, ts *httptest.Server) {
	base := ts.URL + "/api/v1/"
	const pw = "correct-horse-1"
	post := func(token, path string, body map[string]any) string {
		t.Helper()
		code, m := rbacCall(t, "POST", base+path, token, body)
		if code != http.StatusCreated && code != http.StatusOK {
			t.Fatalf("POST %s: %d %v", path, code, m)
		}
		id, _ := m["id"].(string)
		return id
	}
	post("", "auth/setup", map[string]any{"username": "boss", "password": pw})
	admin := rbacLogin(t, ts.URL, "boss", pw)
	acc := func(title, kind string, main bool) string {
		return post(admin, "catalogs/Accs", map[string]any{"title": title, "kind": kind, "main": main})
	}
	docs := map[string]any{"mos": acc("Bank", "bank", true), "kassa": acc("Kassa", "cash", true), "yordamçi": acc("Bank 2", "bank", false), "hisobsiz": nil}
	for note, id := range docs {
		post(admin, "documents/In", map[string]any{"header": map[string]any{"note": note, "acc": id}})
	}
	list := func(token, path string) (int, []string) {
		t.Helper()
		code, rows := rbacCallList(t, base+path, token)
		var notes []string
		for _, r := range rows {
			notes = append(notes, r["note"].(string))
		}
		return code, notes
	}
	for role, want := range map[string]struct {
		journal int
		found   int
		fields  int // feature_hidden dagi Accs maydonlari; -1 - obyekt berilmaydi
	}{"Clerk": {200, 1, -1}, "Reader": {200, 1, 3}, "Region": {200, 0, 3}, "Masked": {403, 0, 2}, "NoField": {403, 0, -1}} {
		post(admin, "users", map[string]any{"name": "u" + role, "password": pw, "roles": []string{role}})
		tok := rbacLogin(t, ts.URL, "u"+role, pw)
		if code, notes := list(tok, "documents/In"); code != 200 || len(notes) != 4 {
			t.Errorf("%s, jurnalsiz: %d %v", role, code, notes)
		}
		code, notes := list(tok, "documents/In?journal=Bank&sort=date&limit=10")
		if code != want.journal || len(notes) != want.found || (len(notes) == 1 && notes[0] != "mos") {
			t.Errorf("%s, jurnal: %d %v, kutilgan %d, %d ta", role, code, notes, want.journal, want.found)
		}
		_, m := rbacCall(t, "GET", base+"metadata", tok, nil)
		if n := len(m["catalogs"].([]any)); n != 0 {
			t.Errorf("%s: öçiq opsiya obyekti catalogs'da: %d", role, n)
		}
		got := -1
		for _, c := range m["feature_hidden"].(map[string]any)["catalogs"].([]any) {
			got = len(c.(map[string]any)["fields"].([]any))
		}
		if got != want.fields {
			t.Errorf("%s: feature_hidden maydonlari %d, kutilgan %d", role, got, want.fields)
		}
	}
	for _, path := range []string{"documents/In?journal=Yoq", "documents/Out?journal=Bank"} {
		if code, _ := list(admin, path); code != http.StatusBadRequest {
			t.Errorf("%s: %d, kutilgan 400", path, code)
		}
	}
}
