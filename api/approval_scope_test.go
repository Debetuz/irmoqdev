package api

import (
	"fmt"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// movingStore - kelişuv holati yozilayotganda (tarixga yozişdan oldin) hujjatni boşqa hududga ötkazadi.
type movingStore struct {
	*boundStore
	storage.EventLog
}

// O15: kelişuv hodisasining hududi qaror tekşirgan qatordan olinadi. Orada hujjat boşqa hududga ötsa, hodisa eski hududda qoladi;
// avval qator bazadan qayta öqilib, izoh yangi hudud foydalanuvçisiga körinardi.
func TestApproval_EventScope(t *testing.T) {
	type M = map[string]any
	const fields = "  - {name: region, type: string, length: 5}\n  - {name: amount, type: decimal, precision: 15, scale: 2}\n"
	for _, b := range rvBackends() {
		t.Run(b.name, func(t *testing.T) {
			reg := rvLoad(t, fstest.MapFS{
				"documents/purchase.yaml": rvFile("kind: document\nname: Purchase\nheader:\n" + fields + "approval:\n  steps:\n    - {name: head, role: North}\nscript_inline: |\n  x := 1\n"),
				"roles/north.yaml": rvFile("kind: role\nname: North\npermissions:\n  documents: {Purchase: [read]}\nrow_access:\n  documents:\n" +
					"    Purchase:\n      - {field: region, user_attr: region}\n"),
			})
			ms, moved := movingStore{boundStore: &boundStore{}}, 0
			table := postgres.DocumentTable("Purchase")
			e := boundEnv{t: t, base: b.open(t, reg, func(s *Server) {
				ms.Engine, ms.SettingsStore, ms.EventPreparer, ms.EventLog = s.Store, s.Store.(storage.SettingsStore), s.Store.(storage.EventPreparer), s.Store.(storage.EventLog)
				s.Store = ms
			}).URL}
			decide := func(d string) func(string) {
				return func(id string) { e.ok("POST", id, "/approval/decide", M{"decision": d, "comment": "x"}) }
			}
			submit := func(id string) { e.ok("POST", id, "/approval/submit", M{}) }
			for _, c := range []struct {
				action string
				before func(string)
				act    func(string)
			}{
				{"approval_submit", func(string) {}, submit},
				{"approval_approve", submit, decide("approve")},
				{"approval_reject", submit, decide("reject")},
				{"approval_reset", submit, func(id string) { e.ok("PUT", id, "", M{"header": M{"amount": "7"}}) }},
			} {
				t.Run(c.action, func(t *testing.T) {
					e := e
					e.t = t
					id := e.ok("POST", "", "", M{"header": M{"region": "S", "amount": "5", "date": boundDate}, "sections": M{}})["id"].(string)
					c.before(id)
					moved = 0
					ms.setErr = func(key string) error {
						if key != approvalKey("Purchase", id) {
							return nil
						}
						moved++
						return ms.Engine.Update(t.Context(), table, id, M{"region": "N"}, -1)
					}
					c.act(id)
					ms.setErr = nil
					evs, err := ms.ListEvents(t.Context(), "document", "Purchase", id, 0)
					if err != nil || len(evs) == 0 || moved != 1 {
						t.Fatal(err, len(evs), moved)
					}
					got := ""
					for _, ev := range evs {
						if strings.HasPrefix(ev.Action, c.action) {
							got = fmt.Sprint(ev.Scope["region"])
						}
					}
					if got != "S" {
						t.Errorf("hodisa hududi %q, kutilgan S", got)
					}
				})
			}
		})
	}
}
