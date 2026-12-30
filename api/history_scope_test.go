package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// moveStore - n-yozuv tugaşi bilan (tarixga yozişdan oldin) table'dagi S hududi qatorlarini N ga ötkazadi.
type moveStore struct {
	*stepStore
	storage.EventLog
	table string
	n     int
}

type moveTx struct {
	*stepTx
	m *moveStore
}

func (m *moveStore) BeginTx(ctx context.Context) (storage.Tx, error) {
	tx, err := m.stepStore.BeginTx(ctx)
	if err != nil {
		return nil, err
	}
	return &moveTx{tx.(*stepTx), m}, nil
}

func (x *moveTx) Commit(ctx context.Context) error { return x.m.written(x.stepTx.Commit(ctx)) }

func (m *moveStore) Insert(ctx context.Context, rec storage.Record) error {
	return m.written(m.stepStore.Insert(ctx, rec))
}

func (m *moveStore) Update(ctx context.Context, table, id string, fields map[string]any, version int64) error {
	return m.written(m.stepStore.Update(ctx, table, id, fields, version))
}

func (m *moveStore) written(err error) error {
	if err != nil || m.n == 0 {
		return err
	}
	if m.n--; m.n > 0 {
		return nil
	}
	ctx, real := context.Background(), m.stepStore.Engine
	recs, err := real.Find(ctx, storage.Query{Table: m.table, Where: []storage.Condition{{Column: "region", Op: storage.OpEq, Value: "S"}}})
	for _, rec := range recs {
		if err == nil {
			err = real.Update(ctx, m.table, rec.ID, map[string]any{"region": "N"}, rec.Fields["version"].(int64))
		}
	}
	return err
}

// Idempotency-Key bilan takrorlangan sörovga saqlangan javob qaytadi, yangi amal esa bölmagan: tarixga ikkinçi hodisa
// yozilmaydi (Codex 12-qism).
func TestHistory_ReplayedRequest(t *testing.T) {
	for _, b := range rvBackends() {
		t.Run(b.name, func(t *testing.T) {
			reg := rvLoad(t, fstest.MapFS{
				"catalogs/items.yaml":  rvFile("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n"),
				"documents/order.yaml": rvFile("kind: document\nname: Order\nheader:\n  - {name: title, type: string, length: 50}\n"),
			})
			var srv *Server
			base := b.open(t, reg, func(s *Server) { srv = s }).URL + "/api/v1/"
			for _, c := range []struct{ kind, name, body string }{
				{"catalog", "Items", `{"title":"a"}`}, {"document", "Order", `{"header":{"title":"a"},"sections":{}}`},
			} {
				ids := []string{}
				for range 3 {
					req, _ := http.NewRequest(http.MethodPost, base+c.kind+"s/"+c.name, strings.NewReader(c.body))
					req.Header.Set(idemHeader, "k-"+c.kind)
					resp, err := http.DefaultClient.Do(req)
					if err != nil {
						t.Fatal(err)
					}
					var m map[string]any
					err = json.NewDecoder(resp.Body).Decode(&m)
					resp.Body.Close()
					if err != nil || resp.StatusCode != http.StatusCreated {
						t.Fatalf("%s: %d %v %v", c.name, resp.StatusCode, m, err)
					}
					ids = append(ids, m["id"].(string))
				}
				evs, err := srv.Store.(storage.EventLog).ListEvents(context.Background(), c.kind, c.name, ids[0], 0)
				if err != nil || ids[0] != ids[2] || len(evs) != 1 {
					t.Errorf("%s: %v, %d ta hodisa, kutilgan bitta (%v)", c.name, ids, len(evs), err)
				}
			}
		})
	}
}

// O15: hodisaning hududi amal tasdiqlagan qatordan olinadi. Amal bilan tarixga yoziş orasida yozuv boşqa hududga ötsa,
// hodisa eski hududda qoladi; avval u bazadan qayta öqilib, yangi hudud foydalanuvçisiga körinardi.
func TestHistory_ScopeOfActedRow(t *testing.T) {
	const fields = "  - {name: region, type: string, length: 5}\n  - {name: note, type: string, length: 20, optional: true}\n"
	const rule = "      - {field: region, user_attr: region}\n"
	const body = "post_registers: [Turn]\nscript_inline: |\n  movements.Turn.add({region: header.region, qty: decimal(\"1\"), movement_kind: \"receipt\"})\n"
	for _, b := range rvBackends() {
		t.Run(b.name, func(t *testing.T) {
			reg := rvLoad(t, fstest.MapFS{
				"catalogs/clients.yaml": rvFile("kind: catalog\nname: Clients\nattributes:\n" + fields),
				"registers/turn.yaml":   rvFile("kind: register\nname: Turn\ntype: turnover\ndimensions:\n  - {name: region, type: string, length: 5}\nresources:\n  - {name: qty, type: decimal, precision: 15, scale: 2}\n"),
				"documents/deal.yaml":   rvFile("kind: document\nname: Deal\nstates: [new, open]\nheader:\n" + fields + body),
				"documents/check.yaml": rvFile("kind: document\nname: Check\nheader:\n" + fields + "  - {name: sign, type: string, length: 10, optional: true}\n" + body +
					"post_external:\n  result_fields: [sign]\n  prepare: |\n    result({sign: \"ok\"})\n  finish: |\n    result({sign: \"ok\"})\n"),
				"processors/mk.yaml": rvFile("kind: processor\nname: Mk\nscript_inline: |\n  documents.Deal.add({header: {region: \"S\"}, post: true})\n"),
				"roles/north.yaml": rvFile("kind: role\nname: North\npermissions:\n  catalogs: {Clients: [read]}\n  documents: {Deal: [read], Check: [read]}\nrow_access:\n  catalogs:\n    Clients:\n" + rule +
					"  documents:\n    Deal:\n" + rule + "    Check:\n" + rule),
			})
			ms := &moveStore{stepStore: &stepStore{}}
			var srv *Server
			base := b.open(t, reg, func(s *Server) {
				srv, ms.EventLog = s, s.Store.(storage.EventLog)
				ms.stepStore.wrap(s)
				s.Store = ms
			}).URL + "/api/v1/"
			call := func(method, p string, body any) map[string]any {
				t.Helper()
				code, m := rbacCall(t, method, base+p, "", body)
				if code < 200 || code > 299 {
					t.Fatalf("%s %s: %d %v", method, p, code, m)
				}
				return m
			}
			type M = map[string]any
			put := func(kind, name string) string {
				t.Helper()
				if kind == "catalog" {
					return call("POST", "catalogs/"+name, M{"region": "S"})["id"].(string)
				}
				return call("POST", "documents/"+name, M{"header": M{"region": "S"}, "sections": M{}})["id"].(string)
			}
			newest := func(table string) string { // S -> N ötgan yagona yangi yozuv
				t.Helper()
				recs, err := srv.Store.Find(context.Background(), storage.Query{Table: table, OrderKeys: []storage.OrderKey{{Column: "id", Desc: true}}, Limit: 1})
				if err != nil || len(recs) != 1 {
					t.Fatalf("%s: %v %v", table, recs, err)
				}
				return recs[0].ID
			}
			day := "2026-11-01T10:00:00Z"
			post := func(id string) { call("POST", "documents/Deal/"+id+"/post", M{"period": day}) }
			for _, c := range []struct {
				what, kind, name string
				before           func(id string)
				n                int // neçançi yozuvdan keyin ötadi
				act              func(id string)
				want             string // oxirgi hodisalar: "amal hudud"
			}{
				{"yaratiş", "document", "Deal", nil, 1, nil, "create S"},
				{"tahrir", "document", "Deal", nil, 1, func(id string) { call("PUT", "documents/Deal/"+id, M{"header": M{"note": "a"}}) }, "update S"},
				{"hududni özgartiriş", "document", "Deal", nil, 1, func(id string) { call("PUT", "documents/Deal/"+id, M{"header": M{"region": "X"}}) }, "update X"},
				{"bosqiç", "document", "Deal", nil, 1, func(id string) { call("POST", "documents/Deal/"+id+"/state", M{"state": "open"}) }, "state S"},
				{"ötkaziş", "document", "Deal", nil, 1, post, "post S"},
				{"ötkazilganni tahrirlaş", "document", "Deal", post, 1, func(id string) {
					call("POST", "documents/Deal/"+id+"/repost", M{"header": M{"note": "b"}, "sections": M{}})
				}, "post S"},
				{"bekor qiliş", "document", "Deal", post, 1, func(id string) { call("POST", "documents/Deal/"+id+"/unpost", nil) }, "unpost S"},
				{"belgilaş", "document", "Deal", nil, 1, func(id string) { call("POST", "documents/Deal/"+id+"/deletion-mark", M{"deleted": true}) }, "mark S"},
				{"guruhlab ötkaziş", "document", "Deal", func(id string) { // öz kunida: boşqa holatlarning qoralamalari ötmasin
					call("PUT", "documents/Deal/"+id, M{"header": M{"date": "2026-10-05T10:00:00Z"}})
				}, 1, func(string) {
					job := call("POST", "bulk-post", M{"documents": []string{"Deal"}, "from": "2026-10-05", "to": "2026-10-05"})["job"].(string)
					for end := time.Now().Add(20 * time.Second); call("GET", "background/"+job, nil)["state"] == "running"; time.Sleep(10 * time.Millisecond) {
						if time.Now().After(end) {
							t.Fatal("iş tugamadi")
						}
					}
				}, "post S"},
				{"işlov: yaratiş", "document", "Deal", nil, 1, func(string) { call("POST", "processors/Mk/run", M{}) }, "create S, post N"},
				{"işlov: ötkaziş", "document", "Deal", nil, 2, func(string) { call("POST", "processors/Mk/run", M{}) }, "create S, post S"},
				{"1C'dan", "document", "Deal", nil, 2, func(string) {
					r := httptest.NewRequest(http.MethodPost, "/", nil)
					item, err := srv.onecCreateDoc(r, reg.Documents["Deal"], M{"Ref_Key": "k", "Number": "1", "Date": day}, nil, M{"region": "S"}, nil, true)
					if err != nil || !item.Posted {
						t.Fatalf("1C: %+v %v", item, err)
					}
				}, "create S, post S"},
				{"taşqi tasdiq", "document", "Check", nil, 1, func(id string) { call("POST", "documents/Check/"+id+"/post", M{"period": day}) }, "external S, post N"},
				{"taşqi natija qölda", "document", "Check", nil, 1, func(id string) { call("POST", "documents/Check/"+id+"/external/result", M{"sign": "7"}) }, "external_manual S"},
				{"sörov tili: UPDATE", "document", "Deal", nil, 1, func(id string) {
					call("POST", "query/exec", M{"query": "UPDATE Document.Deal AS d SET note = 'q' WHERE d.id = &I", "params": M{"I": id}})
				}, "update S"},
				{"sörov tili: DELETE", "document", "Deal", nil, 1, func(id string) {
					call("POST", "query/exec", M{"query": "DELETE FROM Document.Deal AS d WHERE d.id = &I", "params": M{"I": id}})
				}, "mark S"},
				{"element yaratiş", "catalog", "Clients", nil, 1, nil, "create S"},
				{"element tahriri", "catalog", "Clients", nil, 1, func(id string) { call("PUT", "catalogs/Clients/"+id, M{"note": "a", "version": 1}) }, "update S"},
				{"elementni belgilaş", "catalog", "Clients", nil, 1, func(id string) { call("POST", "catalogs/Clients/"+id+"/deletion-mark", M{"deleted": true}) }, "mark S"},
			} {
				t.Run(c.what, func(t *testing.T) {
					ms.table = postgres.DocumentTable(c.name)
					if c.kind == "catalog" {
						ms.table = postgres.CatalogTable(c.name)
					}
					id := ""
					if c.act == nil {
						ms.n = c.n
						id = put(c.kind, c.name)
					} else {
						id = put(c.kind, c.name)
						if c.before != nil {
							c.before(id)
						}
						ms.n = c.n
						c.act(id)
						if strings.HasPrefix(c.want, "create") {
							id = newest(ms.table)
						}
					}
					if ms.n != 0 {
						t.Fatalf("yozuv boşqa hududga ötmadi: %d", ms.n)
					}
					evs, err := ms.ListEvents(context.Background(), c.kind, c.name, id, 0)
					if err != nil {
						t.Fatal(err)
					}
					var got []string // eng yangisi oxirida
					for i := min(len(evs), strings.Count(c.want, ",")+1) - 1; i >= 0; i-- {
						got = append(got, fmt.Sprintf("%s %v", evs[i].Action, evs[i].Scope["region"]))
					}
					if s := strings.Join(got, ", "); s != c.want {
						t.Errorf("keldi %q, kutilgan %q", s, c.want)
					}
				})
			}
		})
	}
}
