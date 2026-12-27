package api

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
)

func jobOwnerReg(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/items.yaml": file("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: cost, type: decimal, precision: 15, scale: 2, optional: true}\n"),
		"reports/items.yaml":  file("kind: report\nname: ItemList\nquery: |\n  SELECT i.title AS title FROM Catalog.Items AS i\n"),
		"processors/calc.yaml": file("kind: processor\nname: Calc\nbackground: true\nparams:\n  - {name: fail, type: bool}\nscript_inline: |\n" +
			"  row := query.run(\"SELECT i.title AS title, i.cost AS cost FROM Catalog.Items AS i\")[0]\n  progress(1, 2, row.title + \" narxi \" + string(row.cost))\n" +
			"  if params.fail { reject(row.title + \" narxi \" + string(row.cost)) }\n  log(row.title + \" narxi \" + string(row.cost))\n"),
		"roles/rep.yaml":      file("kind: role\nname: Rep\npermissions:\n  catalogs: {Items: [read]}\n  reports: {ItemList: [run]}\n  processors: {Calc: [run]}\n"),
		"roles/norep.yaml":    file("kind: role\nname: NoRep\npermissions:\n  catalogs: {Items: [read]}\n"),
		"roles/repblind.yaml": file("kind: role\nname: RepBlind\npermissions:\n  catalogs: {Items: [read]}\n  reports: {ItemList: [run]}\n  processors: {Calc: [run]}\nhidden_fields:\n  catalogs: {Items: [cost]}\n"),
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

// Fon işi va uning fayli hisobga tegişli, nomiga emas; huquq özgarsa eski eksport bekor böladi (Codex topilmasi, 2026-12-27).
func TestSQLite_BackgroundJobOwner(t *testing.T) {
	path := filepath.Join(testutil.TempDir(t), "auth.json")
	ts := testServerSQLiteReg(t, jobOwnerReg(t), nil, func(s *Server) { s.AuthPath = path })
	base := ts.URL + "/api/v1/"
	const pw = "correct-horse-1"
	call := func(method, p, token string, body any, want int) map[string]any {
		t.Helper()
		code, m := rbacCall(t, method, base+p, token, body)
		if code != want {
			t.Errorf("%s %s: %d %v, kutilgan %d", method, p, code, m, want)
		}
		return m
	}
	call("POST", "users", "", map[string]any{"name": "jobboss", "password": pw}, http.StatusCreated)
	admin := rbacLogin(t, ts.URL, "jobboss", pw)
	call("POST", "catalogs/Items", admin, map[string]any{"title": "Daftar"}, http.StatusCreated)
	user := func(name string, roles ...string) string {
		t.Helper()
		call("POST", "users", admin, map[string]any{"name": name, "password": pw, "roles": roles}, http.StatusCreated)
		return rbacLogin(t, ts.URL, name, pw)
	}
	roles := func(name string, roles ...string) {
		t.Helper()
		call("PUT", "users/"+name, admin, map[string]any{"roles": roles}, http.StatusOK)
	}
	export := func(token string) string {
		t.Helper()
		id, _ := call("POST", "reports/ItemList/export", token, nil, http.StatusAccepted)["job"].(string)
		for i := 0; i < 200; i++ {
			if j := call("GET", "background/"+id, token, nil, http.StatusOK); j["state"] != "running" {
				if j["state"] != "done" {
					t.Fatalf("eksport: %v", j)
				}
				return id
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("eksport tugamadi")
		return ""
	}
	fileCode := func(token, id string) int {
		t.Helper()
		code, _ := rbacCall(t, "GET", base+"background/"+id+"/file", token, nil)
		return code
	}
	foreign := func(what, token, id string) {
		t.Helper()
		if _, list := rbacCallList(t, base+"background", token); len(list) != 0 {
			t.Errorf("%s: begona işlar röyxatda: %v", what, list)
		}
		if code := fileCode(token, id); code != http.StatusNotFound {
			t.Errorf("%s: begona fayl: %d", what, code)
		}
		if code, _ := rbacCall(t, "GET", base+"background/"+id, token, nil); code != http.StatusNotFound {
			t.Errorf("%s: begona iş holati: %d", what, code)
		}
		if code, _ := rbacCall(t, "POST", base+"background/"+id+"/cancel", token, nil); code != http.StatusNotFound {
			t.Errorf("%s: begona işni bekor qiliş: %d", what, code)
		}
	}

	// Nomi faqat katta-kiçik harf bilan farq qiladigan foydalanuvçi.
	ali, big := user("ali", "Rep"), user("Ali", "Rep")
	ch, closeFn := sseOpen(t, ts.URL, big)
	defer closeFn()
	id := export(ali)
	foreign("Ali", big, id)
	sseNone(t, ch)
	if code := fileCode(ali, id); code != http.StatusOK {
		t.Errorf("egasi: %d", code)
	}

	// Parol almaşsa hisob öşa-öşa: fayl öziniki bölib qoladi.
	call("PUT", "users/ali", admin, map[string]any{"password": pw + "x"}, http.StatusOK)
	ali = rbacLogin(t, ts.URL, "ali", pw+"x")
	if code := fileCode(ali, id); code != http.StatusOK {
		t.Errorf("parol almaşgandan keyin egasi: %d", code)
	}

	// Öçirilib, şu nom bilan yaratilgan yangi foydalanuvçi.
	call("DELETE", "users/ali", admin, nil, http.StatusNoContent)
	foreign("yangi ali", user("ali", "Rep"), id)
	if code := fileCode(admin, id); code != http.StatusOK {
		t.Errorf("administrator: %d", code)
	}

	// Huquq toraydi: hisobot yopildi yoki maydon yaşirildi - eski fayl berilmaydi, huquq qaytsa ham tirilmaydi.
	for _, c := range []struct{ name, role string }{{"vali", "NoRep"}, {"soli", "RepBlind"}} {
		tok := user(c.name, "Rep")
		id := export(tok)
		roles(c.name, c.role)
		if code := fileCode(tok, id); code != http.StatusNotFound {
			t.Errorf("%s: huquq toraygandan keyin fayl: %d", c.role, code)
		}
		j := call("GET", "background/"+id, tok, nil, http.StatusOK)
		if res, _ := j["result"].(map[string]any); res["expired"] != true || res["size"] != nil {
			t.Errorf("%s: iş holati faylni hali bor deb körsatadi: %v", c.role, j)
		}
		roles(c.name, "Rep")
		if code := fileCode(tok, id); code != http.StatusNotFound {
			t.Errorf("%s: huquq qaytgandan keyin eski fayl: %d", c.role, code)
		}
		if code := fileCode(tok, export(tok)); code != http.StatusOK {
			t.Errorf("%s: qayta eksport: %d", c.role, code)
		}
	}
}

// Işlov natijasi eski huquq bilan yiğilgan: huquq toraygandan keyin egasi uni ham, xato matnini ham, skriptning holat matnini
// ham körmaydi (Codex topilmasi, 2026-12-27). Holati va administratorga körinişi qoladi.
func TestSQLite_BackgroundResultAfterRightsChange(t *testing.T) {
	path := filepath.Join(testutil.TempDir(t), "auth.json")
	ts := testServerSQLiteReg(t, jobOwnerReg(t), nil, func(s *Server) { s.AuthPath = path })
	const pw = "correct-horse-1"
	token := ""
	call := func(method, p string, body any, want int) map[string]any {
		t.Helper()
		code, m := rbacCall(t, method, ts.URL+"/api/v1/"+p, token, body)
		if code != want {
			t.Fatalf("%s %s: %d %v, kutilgan %d", method, p, code, m, want)
		}
		return m
	}
	call("POST", "users", map[string]any{"name": "resboss", "password": pw}, http.StatusCreated)
	admin := rbacLogin(t, ts.URL, "resboss", pw)
	token = admin
	call("POST", "catalogs/Items", map[string]any{"title": "Daftar", "cost": "777.77"}, http.StatusCreated)
	call("POST", "users", map[string]any{"name": "resali", "password": pw, "roles": []string{"Rep"}}, http.StatusCreated)
	ali := rbacLogin(t, ts.URL, "resali", pw)

	run := func(fail bool) string {
		t.Helper()
		token = ali
		id := call("POST", "processors/Calc/run", map[string]any{"params": map[string]any{"fail": fail}}, http.StatusAccepted)["job"].(string)
		for i := 0; i < 200 && call("GET", "background/"+id, nil, http.StatusOK)["state"] == "running"; i++ {
			time.Sleep(20 * time.Millisecond)
		}
		return id
	}
	ids := map[string]string{"done": run(false), "failed": run(true)}
	views := func(tok, id string) map[string]map[string]any {
		t.Helper()
		token = tok
		out := map[string]map[string]any{"holat": call("GET", "background/"+id, nil, http.StatusOK)}
		_, list := rbacCallList(t, ts.URL+"/api/v1/background", tok)
		for _, j := range list {
			if j["id"] == id {
				out["röyxat"] = j
			}
		}
		return out
	}
	check := func(when, tok string, open bool) {
		t.Helper()
		for state, id := range ids {
			for where, j := range views(tok, id) {
				raw, _ := json.Marshal(j)
				if j["state"] != state || strings.Contains(string(raw), "777.77") != open || strings.Contains(string(raw), "Daftar") != open {
					t.Errorf("%s, %s, %s: oçiq bölişi %v: %s", when, state, where, open, raw)
				}
				if !open && state == "failed" && (j["error"] == nil || j["code"] != "forbidden") {
					t.Errorf("%s, %s: sababi aytilmagan: %s", when, where, raw)
				}
			}
		}
	}
	check("huquq özgarmagan", ali, true)
	token = admin
	call("PUT", "users/resali", map[string]any{"roles": []string{"RepBlind"}}, http.StatusOK)
	check("huquq toraygan", ali, false)
	check("administrator", admin, true)
	if code, m := rbacCall(t, "POST", ts.URL+"/api/v1/background/"+ids["done"]+"/cancel", ali, nil); code != http.StatusConflict {
		t.Errorf("tugagan işni bekor qiliş: %d %v", code, m)
	}
}
