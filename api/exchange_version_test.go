package api

import (
	"fmt"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Xabardagi hujjat bitta versiyadan: sarlavha va jadval qismlari alohida öqiladi, orada qoralama saqlansa yoki ötkazilgan
// hujjat tahrirlansa, avval xabarga eski sarlavha bilan yangi qatorlar tuşardi.
func TestExchange_OneVersion(t *testing.T) {
	order := func(fs fstest.MapFS) {
		fs["documents/order.yaml"] = &fstest.MapFile{Data: []byte("kind: document\nname: Order\nheader:\n  - {name: note, type: string, length: 20}\n" +
			"tabular_sections:\n  lines:\n    - {name: text, type: string, length: 20}\n")}
		fs["exchange/branches.yaml"] = &fstest.MapFile{Data: []byte("kind: exchange_plan\nname: Branches\ncontent: [Document.Order]\n")}
	}
	body := func(v string) map[string]any {
		return map[string]any{"header": map[string]any{"note": v, "date": "2026-01-02T09:00:00Z"}, "sections": map[string]any{"lines": []any{map[string]any{"text": v}}}}
	}
	for name, posted := range map[string]bool{"qoralama": false, "ötkazilgan": true} {
		t.Run(name, func(t *testing.T) {
			onExchangeBasesWith(t, order, func(t *testing.T, hq, br *repostEnv) {
				send(br, hq) // birinçi xabar doim töliq
				id := br.create("documents/Order", body("eski"))
				if posted {
					br.ok("POST", "documents/Order/"+id+"/post", map[string]any{})
				}
				real := br.srv.Store
				fs := br.mid(postgres.DocumentSectionTable("Order", "lines"), id, func(read func()) {
					if posted {
						br.ok("POST", "documents/Order/"+id+"/repost", body("yangi"))
					} else {
						br.ok("PUT", "documents/Order/"+id, body("yangi"))
					}
					read()
				})
				br.srv.Store = &logStore{fs, real.(storage.ChangeLog)}
				msg := br.ok("GET", "exchange/Branches/nodes/HQ/export", nil)
				br.srv.Store = real
				objs := msg["objects"].([]any)
				if len(objs) != 1 {
					t.Fatalf("xabarda %d obyekt", len(objs))
				}
				o := objs[0].(map[string]any)
				head, line := o["fields"].(map[string]any), o["sections"].(map[string]any)["lines"].([]any)[0].(map[string]any)
				if got, want := fmt.Sprint(head["note"], head["posted"], line["text"]), fmt.Sprint("yangi", posted, "yangi"); got != want {
					t.Errorf("xabarda: %s, kutilgan %s", got, want)
				}
			})
		})
	}
}
