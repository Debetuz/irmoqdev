package api

import (
	"fmt"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Skript UUID ölçovini hujjatdagi matn bilan qidiradi (O37). UUID bölmagan matn - "bunday kalit yöq", ikkala bazada bir xil:
// PostgreSQL uni rad etadi va himoyasiz öqiş ötkaziş tranzaksiyasini buzardi.

const formsLot = "01a28f00-0000-7000-8000-00000000abcd"

func uuidFormsReg(t *testing.T) *metadata.SchemaRegistry {
	stock := func(name string) *fstest.MapFile {
		return rvFile("kind: register\nname: " + name + "\ntype: balance\nlock_order: [lot]\ndimensions:\n  - {name: lot, type: uuid}\n" +
			"resources:\n  - {name: qty, type: decimal, precision: 18, scale: 3}\n")
	}
	return rvLoad(t, fstest.MapFS{
		"registers/stock.yaml": stock("Stock"),
		"registers/seen.yaml":  stock("Seen"),
		"documents/memo.yaml": rvFile(`kind: document
name: Memo
header:
  - {name: how, type: string, length: 10}
  - {name: key, type: string, length: 60}
post_registers: [Stock, Seen]
script_inline: |
  if header.how == "in" {
      movements.Stock.add({movement_kind: "receipt", lot: header.key, qty: decimal("5")})
  } else {
      n := decimal("0")
      if header.how == "get" { n = balances.Stock.get({lot: header.key}).qty }
      if header.how == "list" { for r in balances.Stock.list({lot: header.key}) { n = r.qty } }
      movements.Seen.add({movement_kind: "receipt", lot: document_id, qty: n + decimal("1")})
  }
`),
	})
}

func TestPost_LookupByNotUUID(t *testing.T) {
	eachStore(t, uuidFormsReg, func(t *testing.T, e *repostEnv, pg bool) {
		body := func(how, key string) map[string]any {
			return map[string]any{"header": map[string]any{"date": "2026-05-01T10:00:00Z", "how": how, "key": key}}
		}
		e.newPosted("Memo", body("in", formsLot))
		seen := func(id string) string {
			recs, err := e.srv.Store.Find(t.Context(), storage.Query{Table: postgres.RegisterTable("Seen"),
				Where: []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: id}}})
			if err != nil || len(recs) != 1 {
				t.Fatal(recs, err)
			}
			return strings.TrimSuffix(fmt.Sprint(recs[0].Fields["qty"]), ".000")
		}
		for want, forms := range map[string][]string{
			"6": {formsLot, strings.ToUpper(formsLot), "{" + formsLot + "}", strings.ReplaceAll(formsLot, "-", "")},
			"1": {"yöq", `ab"c`, "a\nb", "urn:uuid:" + formsLot, "URN:UUID:" + formsLot, `"` + formsLot + `"`, "(" + formsLot + ")", "{" + formsLot, " " + formsLot},
		} {
			for _, key := range forms {
				for _, how := range []string{"get", "list"} {
					id := e.create("documents/Memo", body(how, key))
					if c, r := e.call("POST", "documents/Memo/"+id+"/post", map[string]any{}); c != 200 {
						t.Errorf("%s %q, ötkaziş: %d %v", how, key, c, r["error"])
						continue
					}
					e.is(how+" "+key, seen(id), want)
					if c, r := e.call("POST", "documents/Memo/"+id+"/repost", body(how, key)); c != 200 {
						t.Errorf("%s %q, tahrir: %d %v", how, key, c, r["error"])
						continue
					}
					e.is("tahrir, "+how+" "+key, seen(id), want)
				}
			}
		}
	})
}
