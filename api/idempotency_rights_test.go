package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// O50: takroriy sörovga saqlangan javob HOZIRGI huquqdan ötadi. Yaşirin maydon javobda qolmaydi, hisobga yopilgan yoki butunlay
// öçirilgan yozuvga 409 idempotency_gone, qolgan hollarda birinçi javob baytma-bayt qaytadi. Hamma holda sörov qayta
// bajarilmaydi. /hs/* çeklangan hisobga kalitdan oldin yopiladi.
func TestIdempotency_CurrentRights(t *testing.T) {
	const pw = "correct-horse-1"
	const perm = "permissions:\n  catalogs: {Items: [read, write]}\n  documents: {Deal: [read, write]}\n  http_services: {Shop: [run]}\n"
	const fields = "  - {name: title, type: string, length: 50}\n  - {name: region, type: string, length: 5}\n" +
		"  - {name: cost, type: decimal, precision: 15, scale: 2, optional: true}\n  - {name: vendor, type: string, length: 20, optional: true}\n"
	dealTable := postgres.DocumentTable("Deal")
	const rule = "      - {field: region, user_attr: region}\n"
	role := func(name, tail string) *fstest.MapFile { return rvFile("kind: role\nname: " + name + "\n" + tail) }
	for _, b := range rvBackends() {
		t.Run(b.name, func(t *testing.T) {
			reg := rvLoad(t, fstest.MapFS{
				"catalogs/items.yaml": rvFile("kind: catalog\nname: Items\nattributes:\n" + fields + "before_write: |\n  if is_new { set({vendor: \"MAXFIY-7\"}) }\n"),
				"documents/deal.yaml": rvFile("kind: document\nname: Deal\nheader:\n" + fields),
				"http_services/shop.yaml": rvFile("kind: http_service\nname: Shop\nhandlers:\n  - method: POST\n    path: orders\n    script_inline: |\n" +
					"      documents.Deal.add({header: {title: \"hs\", region: \"N\"}})\n      respond(201, {price: \"9.99\"})\n"),
				"roles/full.yaml":   role("Full", perm),
				"roles/blind.yaml":  role("Blind", perm+"hidden_fields:\n  catalogs: {Items: [cost, vendor]}\n  documents: {Deal: [cost]}\n"),
				"roles/zone.yaml":   role("Zone", perm+"row_access:\n  catalogs:\n    Items:\n"+rule+"  documents:\n    Deal:\n"+rule),
				"roles/writer.yaml": role("Writer", "permissions:\n  catalogs: {Items: [write]}\n  documents: {Deal: [write]}\n"),
				"roles/reader.yaml": role("Reader", "permissions:\n  catalogs: {Items: [read]}\n  documents: {Deal: [read]}\n"),
			})
			path := filepath.Join(testutil.TempDir(t), "auth.json")
			var srv *Server
			ts := b.open(t, reg, func(s *Server) { srv, s.AuthPath = s, path })
			base := ts.URL + "/api/v1/"
			type M = map[string]any
			rbacCall(t, "POST", base+"users", "", M{"name": "boss", "password": pw})
			admin := rbacLogin(t, ts.URL, "boss", pw)
			adm := func(method, p string, body any) M {
				t.Helper()
				code, m := rbacCall(t, method, base+p, admin, body)
				if code < 200 || code > 299 {
					t.Fatalf("%s %s: %d %v", method, p, code, m)
				}
				return m
			}
			// post - bitta kalit bilan yuboriş: holat, tana va "takror" belgisi.
			post := func(token, url, body string) (int, string, bool) {
				req, _ := http.NewRequest("POST", url, strings.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set(idemHeader, "k")
				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					t.Error(err)
					return 0, "", false
				}
				defer resp.Body.Close()
				raw, _ := io.ReadAll(resp.Body)
				return resp.StatusCode, string(raw), resp.Header.Get(idemReplayHeader) == "true"
			}
			rows := func(table string) int {
				t.Helper()
				n, err := srv.Store.Count(context.Background(), storage.Query{Table: table})
				if err != nil {
					t.Fatal(err)
				}
				return int(n)
			}
			hire := func(name, role string) string {
				t.Helper()
				adm("POST", "users", M{"name": name, "password": pw, "roles": []string{role}, "attrs": M{"region": "S"}})
				return rbacLogin(t, ts.URL, name, pw)
			}
			move := func(kind, p, region string) {
				t.Helper()
				rec := adm("GET", p, nil)
				if kind == "documents" {
					adm("PUT", p, M{"header": M{"region": region}, "version": rec["header"].(M)["version"]})
					return
				}
				adm("PUT", p, M{"region": region, "version": rec["version"]})
			}
			mark := func(p string) { adm("POST", p+"/deletion-mark", M{"deleted": true}) }

			const same, hidden = "same", "hidden"
			cases := []struct {
				name, role string
				act        func(user, kind, object, id string)
				want       string // same - birinçi javob, hidden - yaşirin maydonlarsiz, aks holda xato kodi
			}{
				{"ozgarmagan", "Zone", func(u, k, o, id string) {}, same},
				{"yozuvçi", "Writer", func(u, k, o, id string) {}, same}, // faqat `write`: öqiş huquqi söralmaydi
				{"tahrir", "Full", func(u, k, o, id string) { move(k, k+"/"+o+"/"+id, "N") }, same},
				{"belgi", "Full", func(u, k, o, id string) { mark(k + "/" + o + "/" + id) }, same},
				{"yaşirin", "Full", func(u, k, o, id string) { adm("PUT", "users/"+u, M{"roles": []string{"Blind"}}) }, hidden},
				{"hudud", "Zone", func(u, k, o, id string) { adm("PUT", "users/"+u, M{"attrs": M{"region": "N"}}) }, "idempotency_gone"},
				{"köçdi", "Zone", func(u, k, o, id string) { move(k, k+"/"+o+"/"+id, "N") }, "idempotency_gone"},
				{"öçdi", "Full", func(u, k, o, id string) {
					mark(k + "/" + o + "/" + id)
					out := adm("POST", "trash/delete", M{"items": []M{{"kind": strings.TrimSuffix(k, "s"), "name": o, "id": id}}})
					if left, _ := out["blocked"].([]any); len(left) != 0 {
						t.Fatalf("öçmadi: %v", out)
					}
				}, "idempotency_gone"},
				{"öqiş", "Full", func(u, k, o, id string) { adm("PUT", "users/"+u, M{"roles": []string{"Reader"}}) }, "forbidden"},
			}
			for i, c := range cases {
				for _, o := range []struct{ kind, object, body, table string }{
					{"catalogs", "Items", `{"title":"a","region":"S","cost":"7.50"}`, postgres.CatalogTable("Items")},
					{"documents", "Deal", `{"header":{"title":"a","region":"S","cost":"7.50"},"sections":{}}`, dealTable},
				} {
					user := o.kind[:3] + string(rune('a'+i))
					token := hire(user, c.role)
					url := base + o.kind + "/" + o.object
					code, first, _ := post(token, url, o.body)
					var m M
					if err := json.Unmarshal([]byte(first), &m); err != nil || code != http.StatusCreated {
						t.Fatalf("%s %s: %d %s", c.name, o.kind, code, first)
					}
					c.act(user, o.kind, o.object, m["id"].(string))
					before := rows(o.table)
					code, again, replay := post(token, url, o.body)
					var got M
					_ = json.Unmarshal([]byte(again), &got)
					want := first
					if c.want == hidden {
						delete(m, "cost")
						delete(m, "vendor")
						raw, _ := json.Marshal(m)
						want = string(raw) + "\n"
					}
					switch c.want {
					case same, hidden:
						if code != http.StatusCreated || again != want || !replay {
							t.Errorf("%s %s: %d takror=%v %s kutilgan %s", c.name, o.kind, code, replay, again, want)
						}
					default:
						if code < 400 || got["code"] != c.want || replay || strings.Contains(again, "MAXFIY") {
							t.Errorf("%s %s: %d takror=%v %s kutilgan %s", c.name, o.kind, code, replay, again, c.want)
						}
					}
					if n := rows(o.table); n != before {
						t.Errorf("%s %s: sörov qayta bajarildi, %d -> %d", c.name, o.kind, before, n)
					}
				}
			}

			for i, c := range []struct {
				role string
				want int
			}{{"Full", 201}, {"Blind", 403}, {"Zone", 403}} {
				user := "hs" + string(rune('a'+i))
				token := hire(user, "Full")
				_, first, _ := post(token, ts.URL+"/hs/Shop/orders", "{}")
				adm("PUT", "users/"+user, M{"roles": []string{c.role}})
				code, again, replay := post(token, ts.URL+"/hs/Shop/orders", "{}")
				if code != c.want || replay != (c.want == 201) || c.want == 201 && again != first || c.want != 201 && strings.Contains(again, "9.99") {
					t.Errorf("hs %s: %d takror=%v %s", c.role, code, replay, again)
				}
			}

			// Almaşuv hujjatni qayta yozayotganda takror uning tugaşini kutadi: oraliq hudud böyiça 409 berilmaydi.
			token := hire("waiter", "Zone")
			body := `{"header":{"title":"a","region":"S"},"sections":{}}`
			_, first, _ := post(token, base+"documents/Deal", body)
			var m struct{ ID string }
			if err := json.NewDecoder(bytes.NewReader([]byte(first))).Decode(&m); err != nil {
				t.Fatal(err)
			}
			free, err := srv.docs.edit(m.ID)
			if err != nil {
				t.Fatal(err)
			}
			setRegion := func(v string) {
				t.Helper()
				tx, err := srv.Store.BeginTx(context.Background())
				if err != nil {
					t.Fatal(err)
				}
				rec := recordOf(t, srv, dealTable, m.ID)
				if err := tx.Update(context.Background(), dealTable, m.ID, M{"region": v}, recordVersion(rec)); err != nil {
					t.Fatal(err)
				}
				if err := tx.Commit(context.Background()); err != nil {
					t.Fatal(err)
				}
			}
			setRegion("N")
			type reply struct {
				code int
				body string
			}
			done := make(chan reply, 1)
			go func() {
				code, again, _ := post(token, base+"documents/Deal", body)
				done <- reply{code, again}
			}()
			var early *reply
			select {
			case r := <-done:
				early = &r
			case <-time.After(300 * time.Millisecond):
			}
			setRegion("S")
			free()
			if early != nil {
				t.Fatalf("takror almaşuvni kutmadi: %v", *early)
			}
			if r := <-done; r.code != http.StatusCreated || r.body != first {
				t.Errorf("almaşuvdan keyin: %v, kutilgan %s", r, first)
			}
		})
	}
}

func recordOf(t *testing.T, s *Server, table, id string) storage.Record {
	t.Helper()
	recs, err := s.Store.Find(context.Background(), storage.Query{Table: table, Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: id}}})
	if err != nil || len(recs) != 1 {
		t.Fatalf("%s %s: %v %v", table, id, recs, err)
	}
	return recs[0]
}
