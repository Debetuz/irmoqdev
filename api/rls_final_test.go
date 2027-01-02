package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

func rlsFinalReg(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	const fields = "  - {name: region, type: string, length: 5}\n  - {name: note, type: string, length: 20, optional: true}\n"
	const hook = "before_write: |\n  if object.note == \"move\" { set({region: \"S\"}) }\n"
	const rule = "row_access:\n  catalogs:\n    Clients:\n      - {field: region, user_attr: region}\n  documents:\n    Deal:\n      - {field: region, user_attr: region}\n"
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/clients.yaml": file("kind: catalog\nname: Clients\nattributes:\n" + fields + hook),
		"registers/turn.yaml":   file("kind: register\nname: Turn\ntype: turnover\ndimensions:\n  - {name: region, type: string, length: 5}\nresources:\n  - {name: qty, type: decimal, precision: 15, scale: 2}\n"),
		"documents/deal.yaml": file("kind: document\nname: Deal\nheader:\n" + fields + "post_registers: [Turn]\n" + hook +
			"script_inline: |\n  movements.Turn.add({region: header.region, qty: decimal(\"1\"), movement_kind: \"receipt\"})\n"),
		"roles/north.yaml": file("kind: role\nname: North\npermissions:\n  catalogs: {Clients: [read, write]}\n  documents: {Deal: [read, write, post]}\n" + rule),
		// Ikki rol: ötkazilganini tuzatiş - hamma hujjatda, yoziş - faqat öz hududida.
		"roles/fixer.yaml":  file("kind: role\nname: Fixer\npermissions:\n  documents: {Deal: [read, post]}\n"),
		"roles/writer.yaml": file("kind: role\nname: Writer\npermissions:\n  documents: {Deal: [read, write]}\nrow_access:\n  documents:\n    Deal:\n      - {field: region, user_attr: region}\n"),
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_RowAccessFinalState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "auth.json")
	runRowAccessFinal(t, testServerSQLiteReg(t, rlsFinalReg(t), nil, func(s *Server) { s.AuthPath = path }))
}

func TestIntegration_RowAccessFinalState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "auth.json")
	runRowAccessFinal(t, testServerPostgresReg(t, rlsFinalReg(t), nil, func(s *Server) { s.AuthPath = path }))
}

// Qator doirasi saqlanadigan yakuniy holatda tekşiriladi (Codex topilmasi, 2026-12-27): `before_write` dagi set(...) yozuvni
// foydalanuvçi doirasidan çiqarib yubora olmaydi. /repost da joriy yozuv ham yoziş doirasida bölişi kerak.
func runRowAccessFinal(t *testing.T, ts *httptest.Server) {
	base := ts.URL + "/api/v1/"
	const pw = "correct-horse-1"
	call := func(what, method, p, token string, body any, want int) map[string]any {
		t.Helper()
		code, m := rbacCall(t, method, base+p, token, body)
		if code != want {
			t.Errorf("%s: %d %v, kutilgan %d", what, code, m, want)
		}
		return m
	}
	call("administrator", "POST", "users", "", map[string]any{"name": "rfboss", "password": pw}, http.StatusCreated)
	admin := rbacLogin(t, ts.URL, "rfboss", pw)
	user := func(name string, roles ...string) string {
		t.Helper()
		call(name, "POST", "users", admin, map[string]any{"name": name, "password": pw, "roles": roles, "attrs": map[string]string{"region": "N"}}, http.StatusCreated)
		return rbacLogin(t, ts.URL, name, pw)
	}
	north, mixed := user("rfnorth", "North"), user("rfmixed", "Fixer", "Writer")
	deal := func(token, region string) string {
		t.Helper()
		id, _ := call("hujjat", "POST", "documents/Deal", token, map[string]any{"header": map[string]any{"region": region, "note": "a"}, "sections": map[string]any{}}, http.StatusCreated)["id"].(string)
		return id
	}
	post := func(token, id string) {
		t.Helper()
		call("ötkaziş", "POST", "documents/Deal/"+id+"/post", token, map[string]any{"period": "2026-12-01T10:00:00Z"}, http.StatusOK)
	}
	state := func(what, p, region, note string) {
		t.Helper()
		m := call(what, "GET", p, admin, nil, http.StatusOK)
		if h, ok := m["header"].(map[string]any); ok {
			m = h
		}
		if m["region"] != region || m["note"] != note {
			t.Errorf("%s: saqlangani %v/%v, kutilgan %s/%s", what, m["region"], m["note"], region, note)
		}
	}
	header := func(kv map[string]any) map[string]any { return map[string]any{"header": kv} }

	// Maʼlumotnoma.
	call("yaratişda", "POST", "catalogs/Clients", north, map[string]any{"region": "N", "note": "move"}, http.StatusForbidden)
	c, _ := call("element", "POST", "catalogs/Clients", north, map[string]any{"region": "N", "note": "a"}, http.StatusCreated)["id"].(string)
	call("maʼlumotnoma PUT", "PUT", "catalogs/Clients/"+c, north, map[string]any{"note": "move", "version": 1}, http.StatusForbidden)
	state("maʼlumotnoma PUT", "catalogs/Clients/"+c, "N", "a")
	call("doira içida", "PUT", "catalogs/Clients/"+c, north, map[string]any{"note": "b", "version": 1}, http.StatusNoContent)
	call("administrator", "PUT", "catalogs/Clients/"+c, admin, map[string]any{"note": "move", "version": 2}, http.StatusNoContent)
	state("administrator", "catalogs/Clients/"+c, "S", "move")

	// Hujjat.
	d := deal(north, "N")
	call("yangi hujjat", "POST", "documents/Deal", north, map[string]any{"header": map[string]any{"region": "N", "note": "move"}, "sections": map[string]any{}}, http.StatusForbidden)
	call("hujjat PUT", "PUT", "documents/Deal/"+d, north, header(map[string]any{"note": "move"}), http.StatusForbidden)
	state("hujjat PUT", "documents/Deal/"+d, "N", "a")
	call("hujjat doira içida", "PUT", "documents/Deal/"+d, north, header(map[string]any{"note": "b"}), http.StatusNoContent)

	// Ötkazilgan hujjat.
	post(north, d)
	call("repost", "POST", "documents/Deal/"+d+"/repost", north, header(map[string]any{"note": "move"}), http.StatusForbidden)
	state("repost", "documents/Deal/"+d, "N", "b")
	call("repost doira içida", "POST", "documents/Deal/"+d+"/repost", north, header(map[string]any{"note": "c"}), http.StatusOK)

	// Yoziş doirasidan taşqaridagi ötkazilgan hujjatni öz hududiga "olib qoyiş" ham mumkin emas.
	alien := deal(admin, "S")
	post(admin, alien)
	call("begona hujjat", "POST", "documents/Deal/"+alien+"/repost", mixed, header(map[string]any{"region": "N"}), http.StatusForbidden)
	state("begona hujjat", "documents/Deal/"+alien, "S", "a")
	own := deal(mixed, "N")
	post(mixed, own)
	call("öz hujjati", "POST", "documents/Deal/"+own+"/repost", mixed, header(map[string]any{"note": "b"}), http.StatusOK)
	// Sanaş ham (O198) faqat öz qatorlarini beradi.
	for _, region := range []string{"N", "S", "S"} {
		call("mijoz", "POST", "catalogs/Clients", admin, map[string]any{"region": region, "note": "sanaş"}, http.StatusCreated)
	}
	for token, want := range map[string]string{admin: "3", north: "1"} {
		if got := fmt.Sprint(call("sanaş", "GET", "catalogs/Clients/count?note=sana%C5%9F", token, nil, http.StatusOK)["total"]); got != want {
			t.Errorf("sanaş: %s, kutilgan %s", got, want)
		}
	}
	call("sanaş, huquqsiz", "GET", "catalogs/Clients/count", mixed, nil, http.StatusForbidden)
}
