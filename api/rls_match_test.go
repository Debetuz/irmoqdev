package api

import (
	"net/http"
	"path/filepath"
	"testing"
	"testing/fstest"
)

// O116: qator çeklovi SQL va Go'da bir xil solişturadi. Baza ustun nomini kiçik harf bilan qaytaradi, şuning uçun nomida katta harf
// bor maydonli yozuv röyxatda körinib, oçilganda "topilmadi" bölardi.
func TestRowScope_SameAsSQL(t *testing.T) {
	const pw = "correct-horse-1"
	const fields = "  - {name: Region, type: string, length: 5, optional: true}\n  - {name: note, type: string, length: 20, optional: true}\n"
	const rule = "      - {field: Region, user_attr: region}\n"
	type M = map[string]any
	for _, b := range rvBackends() {
		t.Run(b.name, func(t *testing.T) {
			reg := rvLoad(t, fstest.MapFS{
				"catalogs/clients.yaml": rvFile("kind: catalog\nname: Clients\nattributes:\n" + fields),
				"documents/deal.yaml":   rvFile("kind: document\nname: Deal\nheader:\n" + fields),
				"roles/north.yaml": rvFile("kind: role\nname: North\npermissions:\n  catalogs: {Clients: [read, write]}\n  documents: {Deal: [read, write]}\n" +
					"row_access:\n  catalogs:\n    Clients:\n" + rule + "  documents:\n    Deal:\n" + rule),
			})
			path := filepath.Join(t.TempDir(), "auth.json")
			ts := b.open(t, reg, func(s *Server) { s.AuthPath = path })
			base := ts.URL + "/api/v1/"
			call := func(method, p, token string, body any, want int) M {
				t.Helper()
				code, m := rbacCall(t, method, base+p, token, body)
				if code != want {
					t.Errorf("%s %s: %d %v, kutilgan %d", method, p, code, m, want)
				}
				return m
			}
			call("POST", "users", "", M{"name": "boss", "password": pw}, http.StatusCreated)
			admin := rbacLogin(t, ts.URL, "boss", pw)
			user := func(name, region string) string {
				t.Helper()
				call("POST", "users", admin, M{"name": name, "password": pw, "roles": []string{"North"}, "attrs": map[string]string{"region": region}}, http.StatusCreated)
				return rbacLogin(t, ts.URL, name, pw)
			}
			own := call("POST", "catalogs/Clients", admin, M{"Region": "N"}, http.StatusCreated)["id"].(string)
			other := call("POST", "catalogs/Clients", admin, M{"Region": "S"}, http.StatusCreated)["id"].(string)
			none := call("POST", "catalogs/Clients", admin, M{"note": "böş"}, http.StatusCreated)["id"].(string)
			north := user("north", "N")

			if _, rows := rbacCallList(t, base+"catalogs/Clients", north); len(rows) != 1 || rows[0]["id"] != own {
				t.Errorf("röyxat: %v", rows)
			}
			call("GET", "catalogs/Clients/"+own, north, nil, http.StatusOK)
			call("GET", "catalogs/Clients/"+other, north, nil, http.StatusNotFound)
			call("PUT", "catalogs/Clients/"+own, north, M{"note": "a", "version": 1}, http.StatusNoContent)
			call("PUT", "catalogs/Clients/"+own, north, M{"Region": "S", "version": 2}, http.StatusForbidden) // doiradan çiqariş
			call("POST", "catalogs/Clients", north, M{"Region": "S"}, http.StatusForbidden)
			if evs := rvEvents(t, base+"history/catalog/Clients/"+own, north); evs != 2 {
				t.Errorf("tarix: %d ta hodisa, kutilgan 2", evs)
			}

			deal := call("POST", "documents/Deal", north, M{"header": M{"Region": "N"}, "sections": M{}}, http.StatusCreated)["id"].(string)
			call("GET", "documents/Deal/"+deal, north, nil, http.StatusOK)
			call("PUT", "documents/Deal/"+deal, north, M{"header": M{"Region": "S"}}, http.StatusForbidden)

			// Böş maydon heç qanday belgiga teng emas.
			empty := user("empty", "<nil>")
			if _, rows := rbacCallList(t, base+"catalogs/Clients", empty); len(rows) != 0 {
				t.Errorf("böş maydon röyxatda: %v", rows)
			}
			call("GET", "catalogs/Clients/"+none, empty, nil, http.StatusNotFound)
		})
	}
}

func rvEvents(t *testing.T, url, token string) int {
	t.Helper()
	code, rows := rbacCallList(t, url, token)
	if code != http.StatusOK {
		t.Errorf("%s: %d", url, code)
	}
	return len(rows)
}

// Bir maydonga ikki xil qiymat talab qilingan rol registr hisobotida heç narsa körmaydi: ilgari oxirgi şart avvalgisini bosardi.
func TestRowScope_FilterMapConflict(t *testing.T) {
	sc := rowScope{sets: [][]rowCond{{{Field: "Region", Value: "N"}, {Field: "Region", Value: "S"}}}}
	if m, deny, err := sc.filterMap(); err != nil || !deny {
		t.Errorf("zid şartlar: %v %v %v", m, deny, err)
	}
	sc.sets[0][1].Value = "N"
	if m, deny, err := sc.filterMap(); err != nil || deny || m["Region"] != "N" {
		t.Errorf("bir xil şartlar: %v %v %v", m, deny, err)
	}
}
