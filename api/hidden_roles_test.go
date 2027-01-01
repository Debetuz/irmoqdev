package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
)

func hiddenRolesReg(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	role := func(name, actions, hidden string) *fstest.MapFile {
		s := "kind: role\nname: " + name + "\npermissions:\n  catalogs:\n    Items: " + actions + "\n  documents:\n    Deal: " + actions + "\n  info_registers:\n    Rates: " + actions + "\n"
		if hidden != "" {
			s += "hidden_fields:\n  catalogs:\n    Items: " + hidden + "\n  documents:\n    Deal: " + hidden + "\n  info_registers:\n    Rates: " + hidden + "\n"
		}
		return f(s)
	}
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/items.yaml":       f("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: cost, type: int64}\n"),
		"documents/deal.yaml":       f("kind: document\nname: Deal\nheader:\n  - {name: title, type: string, length: 50}\n  - {name: cost, type: int64, optional: true}\n"),
		"info_registers/rates.yaml": f("kind: information_register\nname: Rates\nperiodic: false\ndimensions:\n  - {name: code, type: string, length: 20}\nfields:\n  - {name: title, type: string, length: 50}\n  - {name: cost, type: int64}\n"),
		"roles/masked_reader.yaml":  role("MaskedReader", "[read]", "[cost]"),
		"roles/masked_clerk.yaml":   role("MaskedClerk", "[read, write]", "[cost]"),
		"roles/masked_writer.yaml":  role("MaskedWriter", "[write]", "[cost]"),
		"roles/reader.yaml":         role("Reader", "[read]", ""),
		"roles/writer.yaml":         role("Writer", "[write]", ""),
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_HiddenFieldsPerAction(t *testing.T) {
	path := filepath.Join(testutil.TempDir(t), "auth.json")
	runHiddenPerAction(t, testServerSQLiteReg(t, hiddenRolesReg(t), nil, func(s *Server) { s.AuthPath = path }))
}

func TestIntegration_HiddenFieldsPerAction(t *testing.T) {
	path := filepath.Join(testutil.TempDir(t), "auth.json")
	runHiddenPerAction(t, testServerPostgresReg(t, hiddenRolesReg(t), nil, func(s *Server) { s.AuthPath = path }))
}

// Öqiş va yoziş uçun yaşirin maydonlar alohida (O115): faqat yozadigan rol öqişda yaşirin maydonni oçmaydi, faqat
// öqiydigan rol esa uni yozişga oçmaydi.
func runHiddenPerAction(t *testing.T, ts *httptest.Server) {
	base := ts.URL + "/api/v1/"
	const pw = "correct-horse-1"
	call := func(method, p, token string, body any, want int) map[string]any {
		t.Helper()
		code, m := rbacCall(t, method, base+p, token, body)
		if code != want {
			t.Fatalf("%s %s: %d %v, kutilgan %d", method, p, code, m, want)
		}
		return m
	}
	call("POST", "users", "", map[string]any{"name": "boss", "password": pw}, http.StatusCreated)
	admin := rbacLogin(t, ts.URL, "boss", pw)
	item := "catalogs/Items/" + call("POST", "catalogs/Items", admin, map[string]any{"title": "a", "cost": 777}, http.StatusCreated)["id"].(string)
	deal := "documents/Deal/" + call("POST", "documents/Deal", admin, map[string]any{"header": map[string]any{"title": "a", "cost": 777}}, http.StatusCreated)["id"].(string)
	call("POST", "info-registers/Rates", admin, map[string]any{"code": "x", "title": "a", "cost": 777}, http.StatusOK)

	for i, c := range []struct {
		roles               []string
		sees, writes, locks bool // locks - /metadata maydonni "yozib bölmaydi" deb belgilaydi
	}{
		{[]string{"MaskedReader", "Writer"}, false, true, false},
		{[]string{"Writer", "MaskedReader"}, false, true, false},
		{[]string{"MaskedClerk", "Writer"}, false, true, false},
		{[]string{"MaskedClerk", "Reader"}, true, false, true},
		{[]string{"Reader", "MaskedWriter"}, true, false, true},
		{[]string{"MaskedClerk"}, false, false, false},
		{[]string{"MaskedClerk", "Reader", "Writer"}, true, true, false},
		{[]string{"Reader", "Writer"}, true, true, false},
	} {
		t.Run(fmt.Sprint(c.roles), func(t *testing.T) {
			name := fmt.Sprintf("u%d", i)
			call("POST", "users", admin, map[string]any{"name": name, "password": pw, "roles": c.roles}, http.StatusCreated)
			tok := rbacLogin(t, ts.URL, name, pw)
			check := func(what string, m map[string]any) {
				t.Helper()
				if _, ok := m["cost"]; ok != c.sees || m["title"] == nil {
					t.Errorf("%s: %v, maydon körinişi kerakmi: %v", what, m, c.sees)
				}
			}
			check("element", call("GET", item, tok, nil, http.StatusOK))
			check("hujjat", call("GET", deal, tok, nil, http.StatusOK)["header"].(map[string]any))
			for _, p := range []string{"catalogs/Items", "documents/Deal", "info-registers/Rates"} {
				code, rows := rbacCallArr(t, base+p, tok)
				if code != http.StatusOK || len(rows) == 0 {
					t.Fatalf("%s: %d %v", p, code, rows)
				}
				check(p, rows[0].(map[string]any))
				want := http.StatusForbidden
				if c.sees {
					want = http.StatusOK
				}
				if code, _ := rbacCallArr(t, base+p+"?cost=777", tok); code != want {
					t.Errorf("%s yaşirin maydon filtri: %d, kutilgan %d", p, code, want)
				}
			}
			check("belgilaş javobi", call("POST", item+"/deletion-mark", tok, map[string]any{"deleted": false}, http.StatusOK))

			meta := call("GET", "metadata", tok, nil, http.StatusOK)
			for group, key := range map[string]string{"catalogs": "fields", "documents": "header", "info_registers": "fields"} {
				var found, locked bool
				for _, f := range meta[group].([]any)[0].(map[string]any)[key].([]any) {
					if m := f.(map[string]any); m["name"] == "cost" {
						found, locked = true, m["locked"] == true
					} else if m["locked"] != nil {
						t.Errorf("metadata %s: %v yopiq", group, m["name"])
					}
				}
				if found != c.sees || locked != c.locks {
					t.Errorf("metadata %s: bor=%v yopiq=%v, kutilgan %v %v", group, found, locked, c.sees, c.locks)
				}
			}

			wantWrite := func(ok int) int {
				if c.writes {
					return ok
				}
				return http.StatusForbidden
			}
			ver := call("GET", item, tok, nil, http.StatusOK)["version"]
			call("PUT", item, tok, map[string]any{"version": ver, "cost": 777}, wantWrite(http.StatusNoContent))
			call("PUT", deal, tok, map[string]any{"header": map[string]any{"cost": 777}}, wantWrite(http.StatusNoContent))
			if m := call("POST", "info-registers/Rates", tok, map[string]any{"code": "x", "title": "a", "cost": 777}, wantWrite(http.StatusOK)); c.writes {
				check("registr javobi", m)
			}
			if m := call("POST", "catalogs/Items", tok, map[string]any{"title": "b", "cost": 5}, wantWrite(http.StatusCreated)); c.writes {
				check("yaratiş javobi", m)
			}
			// Maydonsiz yoziş hammada ötadi, eski qiymat joyida qoladi.
			ver = call("GET", item, tok, nil, http.StatusOK)["version"]
			call("PUT", item, tok, map[string]any{"version": ver, "title": "a"}, http.StatusNoContent)
			call("PUT", deal, tok, map[string]any{"header": map[string]any{"title": "a"}}, http.StatusNoContent)
			if got := fmt.Sprint(call("GET", item, admin, nil, http.StatusOK)["cost"], call("GET", deal, admin, nil, http.StatusOK)["header"].(map[string]any)["cost"]); got != "777 777" {
				t.Errorf("qiymat özgardi: %s", got)
			}
		})
	}

	// Öqiş huquqi umuman yöq bölsa biror rol yaşirgan maydon ham qaytmaydi.
	for roles, sees := range map[string]bool{"Writer": true, "MaskedWriter": false, "MaskedWriter,Writer": false} {
		name := "only" + strings.ReplaceAll(roles, ",", "")
		call("POST", "users", admin, map[string]any{"name": name, "password": pw, "roles": strings.Split(roles, ",")}, http.StatusCreated)
		m := call("POST", item+"/deletion-mark", rbacLogin(t, ts.URL, name, pw), map[string]any{"deleted": false}, http.StatusOK)
		if _, ok := m["cost"]; ok != sees {
			t.Errorf("%s: %v", roles, m)
		}
	}
}

func lockedDraftReg(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	role := func(name, actions, hidden string) *fstest.MapFile {
		return f("kind: role\nname: " + name + "\npermissions:\n  catalogs: {Goods: " + actions + ", Plain: " + actions + ", Terms: " + actions + "}\n  documents: {Deal: " + actions + "}\n" + hidden)
	}
	const attrs = "attributes:\n  - {name: title, type: string, length: 50}\n  - {name: cost, type: int64}\n"
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/goods.yaml": f("kind: catalog\nname: Goods\n" + attrs + "before_write: |\n  if object.title != \"böş\" { set({cost: 100}) }\n"),
		"catalogs/terms.yaml": f("kind: catalog\nname: Terms\n" + attrs + "  - {name: note, type: string, length: 20, optional: true, required_when: [{field: cost, equals: 100}]}\nbefore_write: |\n  set({cost: 100})\n"),
		"catalogs/plain.yaml": f("kind: catalog\nname: Plain\n" + attrs),
		"documents/deal.yaml": f("kind: document\nname: Deal\nheader:\n  - {name: title, type: string, length: 50}\n  - {name: cost, type: int64, optional: true}\n" +
			"on_open: |\n  set_header({title: \"ochildi\", cost: 5})\non_change:\n  title: |\n    set_header({cost: 6})\n" +
			"based_on:\n  - source: Deal\n    script_inline: |\n      fill.header.set({title: source.title, cost: 7})\n"),
		"roles/masked.yaml": role("Masked", "[read, write]", "hidden_fields:\n  catalogs: {Goods: [cost], Plain: [cost], Terms: [cost]}\n  documents: {Deal: [cost]}\n"),
		"roles/reader.yaml": role("Reader", "[read]", ""),
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

// Yaşirin maydonga skript qöygan qiymat qoralama javobida qaytmaydi; foydalanuvçi yoza olmaydigan majburiy maydonni esa
// before_write töldira oladi (O115, Codex).
func TestSQLite_LockedFieldScripts(t *testing.T) {
	path := filepath.Join(testutil.TempDir(t), "auth.json")
	runLockedScripts(t, testServerSQLiteReg(t, lockedDraftReg(t), nil, func(s *Server) { s.AuthPath = path }))
}

func TestIntegration_LockedFieldScripts(t *testing.T) {
	path := filepath.Join(testutil.TempDir(t), "auth.json")
	runLockedScripts(t, testServerPostgresReg(t, lockedDraftReg(t), nil, func(s *Server) { s.AuthPath = path }))
}

func runLockedScripts(t *testing.T, ts *httptest.Server) {
	base := ts.URL + "/api/v1/"
	const pw = "correct-horse-1"
	call := func(p, token string, body any, want int) map[string]any {
		t.Helper()
		code, m := rbacCall(t, "POST", base+p, token, body)
		if code != want {
			t.Fatalf("%s: %d %v, kutilgan %d", p, code, m, want)
		}
		return m
	}
	call("users", "", map[string]any{"name": "boss", "password": pw}, http.StatusCreated)
	admin := rbacLogin(t, ts.URL, "boss", pw)
	deal := call("documents/Deal", admin, map[string]any{"header": map[string]any{"title": "a", "cost": 1}}, http.StatusCreated)["id"]
	for name, c := range map[string]struct {
		roles []string
		sees  bool
	}{"masked": {[]string{"Masked"}, false}, "mixed": {[]string{"Masked", "Reader"}, true}} {
		call("users", admin, map[string]any{"name": name, "password": pw, "roles": c.roles}, http.StatusCreated)
		tok := rbacLogin(t, ts.URL, name, pw)
		for p, body := range map[string]map[string]any{
			"on-open":   {"header": map[string]any{}, "sections": map[string]any{}},
			"on-change": {"field": "title", "header": map[string]any{"title": "b"}, "sections": map[string]any{}},
			"based-on":  {"source": "Deal", "source_id": deal},
		} {
			head := call("documents/Deal/"+p, tok, body, http.StatusOK)["header"].(map[string]any)
			if _, ok := head["cost"]; ok != c.sees {
				t.Errorf("%s, %s: %v", name, p, head)
			}
		}
		if m := call("catalogs/Goods", tok, map[string]any{"title": "a"}, http.StatusCreated); c.sees != (fmt.Sprint(m["cost"]) == "100") {
			t.Errorf("%s: %v", name, m)
		}
		for p, title := range map[string]string{"catalogs/Goods": "böş", "catalogs/Plain": "a"} { // skript töldirmadi
			if m := call(p, tok, map[string]any{"title": title}, http.StatusBadRequest); !strings.Contains(fmt.Sprint(m), "reason:required") || strings.Contains(fmt.Sprint(m), "cost") != c.sees {
				t.Errorf("%s, %s: %v", name, p, m)
			}
		}
	}
	// Skript töldirgan qiymat boşqa maydonni majburiy qiladi.
	tok := rbacLogin(t, ts.URL, "masked", pw)
	call("catalogs/Terms", tok, map[string]any{"title": "a"}, http.StatusBadRequest)
	call("catalogs/Terms", tok, map[string]any{"title": "a", "note": "izoh"}, http.StatusCreated)
	call("catalogs/Goods", admin, map[string]any{"title": "a"}, http.StatusBadRequest) // özi yoza oladi: avvalgidek
}
