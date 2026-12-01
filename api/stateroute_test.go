package api

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// B71: hujjat bosqichlari marshruti - o'tishlar grafigi (strict / warn), rol bo'yicha ruxsat, tarix va
// "qayerda qotib qoldi" hisoboti. Ikkala backend.

const stateRouteDoc = `kind: document
name: %s
header:
  - {name: title, type: string, length: 50}
states: [draft, review, approved, rejected]
state_route:
  transitions:
    - {from: draft,    to: [review]}
    - {from: review,   to: [approved, rejected], roles: [Manager]}
    - {from: rejected, to: [draft]}
  deadline_days: {review: 2}
  enforce: %s
`

func stateRouteSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"documents/request.yaml":  &fstest.MapFile{Data: []byte(strings.Replace(strings.Replace(stateRouteDoc, "%s", "Request", 1), "%s", "strict", 1))},
		"documents/request2.yaml": &fstest.MapFile{Data: []byte(strings.Replace(strings.Replace(stateRouteDoc, "%s", "Memo", 1), "%s", "warn", 1))},
		"roles/manager.yaml":      &fstest.MapFile{Data: []byte("kind: role\nname: Manager\npermissions:\n  documents: {\"*\": [read, write]}\n")},
		"roles/clerk.yaml":        &fstest.MapFile{Data: []byte("kind: role\nname: Clerk\npermissions:\n  documents: {\"*\": [read, write]}\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

// later - hisobot 3 kun keyingi vaqtni ko'radi (review bosqichi muddati 2 kun).
func later() time.Time { return time.Now().Add(72 * time.Hour) }

func TestSQLite_StateRoute(t *testing.T) {
	runStateRoute(t, testServerSQLiteReg(t, stateRouteSchema(t), later, nil))
}

func TestIntegration_StateRoute(t *testing.T) {
	runStateRoute(t, testServerPostgresReg(t, stateRouteSchema(t), later, nil))
}

func runStateRoute(t *testing.T, ts *httptest.Server) {
	mk := func(doc string) string {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+doc, map[string]any{"header": map[string]any{"title": "x"}, "sections": map[string]any{}})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", doc, resp.StatusCode, b)
		}
		return b["id"].(string)
	}
	move := func(doc, id, st string) (int, map[string]any) {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+doc+"/"+id+"/state", map[string]any{"state": st})
		return resp.StatusCode, b
	}

	// strict: draft -> approved marshrutda yo'q - 409, bosqich o'zgarmaydi.
	a := mk("Request")
	if code, b := move("Request", a, "approved"); code != http.StatusConflict || b["code"] != "state_transition" || !strings.Contains(jsonText(b["error"]), "review") {
		t.Fatalf("strict sakrash: %d %v", code, b)
	}
	if code, b := move("Request", a, "review"); code != http.StatusOK || b["from"] != "draft" || b["changed"] != true || b["off_route"] != false {
		t.Fatalf("draft -> review: %d %v", code, b)
	}
	if code, b := move("Request", a, "review"); code != http.StatusOK || b["changed"] != false {
		t.Fatalf("takroriy: %d %v", code, b)
	}
	if code, b := move("Request", a, "draft"); code != http.StatusConflict {
		t.Fatalf("review -> draft yo'q: %d %v", code, b)
	}
	// Ochiq rejimda rol cheklovi yo'q (hamma - admin).
	if code, b := move("Request", a, "approved"); code != http.StatusOK {
		t.Fatalf("review -> approved: %d %v", code, b)
	}

	// warn: marshrutdan tashqari o'tish yoziladi, belgilanadi.
	m := mk("Memo")
	if code, b := move("Memo", m, "approved"); code != http.StatusOK || b["off_route"] != true {
		t.Fatalf("warn sakrash: %d %v", code, b)
	}
	m2 := mk("Memo")
	if code, _ := move("Memo", m2, "review"); code != http.StatusOK {
		t.Fatal("Memo review")
	}
	mk("Memo") // draft'da qolgan

	// Tarix: o'zgarishsiz chaqiruv yozilmaydi, marshrutdan tashqarisi - state_off.
	_, hist := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/history/document/Request/"+a, nil)
	var states []string
	for _, e := range hist {
		if e["action"] == "state" {
			states = append(states, e["detail"].(string))
		}
	}
	if len(states) != 2 || states[0] != "review → approved" || states[1] != "draft → review" {
		t.Fatalf("Request tarixi: %v", hist)
	}
	_, hist = doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/history/document/Memo/"+m, nil)
	if len(hist) == 0 || hist[0]["action"] != "state_off" {
		t.Fatalf("Memo tarixi: %v", hist)
	}

	// "Qayerda qotib qoldi": 3 kundan keyin review'dagi hujjat muddati o'tgan, warn sakrash - marshrutdan tashqari.
	resp, rep := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/Memo/stages", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stages: %d %v", resp.StatusCode, rep)
	}
	counts := map[string][2]float64{}
	for _, s := range rep["stages"].([]any) {
		sm := s.(map[string]any)
		counts[sm["state"].(string)] = [2]float64{sm["count"].(float64), sm["overdue"].(float64)}
	}
	if counts["draft"] != [2]float64{1, 0} || counts["review"] != [2]float64{1, 1} || counts["approved"] != [2]float64{1, 0} || rep["off_route"] != float64(1) {
		t.Fatalf("stages: %v", rep)
	}
	items := rep["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("items: %v", items)
	}

	// /metadata: marshrut UI uchun.
	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	found := false
	for _, d := range meta["documents"].([]any) {
		dm := d.(map[string]any)
		if r, ok := dm["state_route"].(map[string]any); ok && dm["name"] == "Request" && r["enforce"] == "strict" && len(r["transitions"].([]any)) == 3 {
			found = true
		}
	}
	if !found {
		t.Fatalf("/metadata da state_route yo'q: %v", meta["documents"])
	}
}

// Rol bo'yicha ruxsat: review -> approved faqat Manager (va admin).
func TestSQLite_StateRouteRoles(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	ts := testServerSQLiteReg(t, stateRouteSchema(t), nil, func(s *Server) { s.AuthPath = authPath })
	base := ts.URL
	const pw = "correct-horse-1"
	if code, b := rbacCall(t, "POST", base+"/api/v1/users", "", map[string]any{"name": "boss", "password": pw}); code != http.StatusCreated {
		t.Fatalf("admin: %d %v", code, b)
	}
	admin := rbacLogin(t, base, "boss", pw)
	for _, u := range []map[string]any{{"name": "clerk", "password": pw, "roles": []string{"Clerk"}}, {"name": "mgr", "password": pw, "roles": []string{"Manager"}}} {
		if code, b := rbacCall(t, "POST", base+"/api/v1/users", admin, u); code != http.StatusCreated {
			t.Fatalf("user: %d %v", code, b)
		}
	}
	clerk, mgr := rbacLogin(t, base, "clerk", pw), rbacLogin(t, base, "mgr", pw)
	code, d := rbacCall(t, "POST", base+"/api/v1/documents/Request", clerk, map[string]any{"header": map[string]any{"title": "x"}, "sections": map[string]any{}})
	if code != http.StatusCreated {
		t.Fatalf("create: %d %v", code, d)
	}
	path := base + "/api/v1/documents/Request/" + d["id"].(string) + "/state"
	if code, b := rbacCall(t, "POST", path, clerk, map[string]any{"state": "review"}); code != http.StatusOK {
		t.Fatalf("clerk draft -> review: %d %v", code, b)
	}
	if code, b := rbacCall(t, "POST", path, clerk, map[string]any{"state": "approved"}); code != http.StatusForbidden || b["code"] != "forbidden" {
		t.Fatalf("clerk review -> approved: %d %v", code, b)
	}
	if code, b := rbacCall(t, "POST", path, mgr, map[string]any{"state": "approved"}); code != http.StatusOK {
		t.Fatalf("manager review -> approved: %d %v", code, b)
	}
	_, meta := rbacCall(t, "GET", base+"/api/v1/metadata", clerk, nil)
	if roles, _ := meta["me"].(map[string]any)["roles"].([]any); len(roles) != 1 || roles[0] != "Clerk" {
		t.Fatalf("me.roles: %v", meta["me"])
	}
}

func TestStateRouteValidation(t *testing.T) {
	load := func(route string, extra map[string]string) error {
		fs := fstest.MapFS{"documents/d.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: D\nheader:\n  - {name: t, type: string, length: 9}\nstates: [a, b, c]\n" + route)}}
		for k, v := range extra {
			fs[k] = &fstest.MapFile{Data: []byte(v)}
		}
		_, err := metadata.LoadFS(fs, ".")
		return err
	}
	for route, want := range map[string]string{
		"state_route:\n  transitions:\n    - {from: a, to: [x]}\n":                           "states ro'yxatida yo'q",
		"state_route:\n  transitions:\n    - {from: a, to: [a]}\n":                           "o'ziga",
		"state_route:\n  transitions:\n    - {from: a, to: [b]}\n    - {from: a, to: [b]}\n": "takrorlangan",
		"state_route:\n  transitions:\n    - {from: a, to: [b]}\n  enforce: hard\n":          "noma'lum",
		"state_route:\n  transitions:\n    - {from: a, to: [b]}\n  deadline_days: {b: 0}\n":  "1..3650",
		"state_route:\n  transitions:\n    - {from: a, to: [b], roles: [Ghost]}\n":           "Ghost",
		"state_route:\n  transitions:\n    - {from: a, to: [b], roles: [admin]}\n":           "administrator",
		"state_route:\n  transitions: []\n":                                                  "bo'sh",
	} {
		if err := load(route, nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", want, err)
		}
	}
	fs := fstest.MapFS{"documents/d.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: D\nheader:\n  - {name: t, type: string, length: 9}\nstate_route:\n  transitions:\n    - {from: a, to: [b]}\n")}}
	if _, err := metadata.LoadFS(fs, "."); err == nil || !strings.Contains(err.Error(), "states bilan birga") {
		t.Errorf("states'siz: %v", err)
	}
	if err := load("state_route:\n  transitions:\n    - {from: a, to: [b, c], roles: [M]}\n  deadline_days: {b: 3}\n  enforce: strict\n",
		map[string]string{"roles/m.yaml": "kind: role\nname: M\npermissions:\n  documents: {D: [read]}\n"}); err != nil {
		t.Errorf("to'g'ri marshrut: %v", err)
	}
}
