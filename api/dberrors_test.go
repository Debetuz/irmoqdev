package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
)

// C-F27: bir xil notöğri sörovga ikkala baza bir xil javob beradi va drayver matni ("pq: ...", "SQLITE_...") mijozga
// çiqmaydi.
func TestDBErrors_SameOnBothBackends(t *testing.T) {
	reg := rvLoad(t, fstest.MapFS{
		"catalogs/goods.yaml": rvFile("kind: catalog\nname: Goods\nhistory: true\nattributes:\n  - {name: title, type: string, length: 50}\n" +
			"  - {name: n, type: int, optional: true}\n  - {name: price, type: decimal, precision: 15, scale: 2, optional: true}\n"),
		"catalogs/sub.yaml": rvFile("kind: catalog\nname: Sub\nowner: Goods\nattributes:\n  - {name: title, type: string, length: 50}\n"),
		"registers/stock.yaml": rvFile("kind: register\nname: Stock\ntype: balance\ndimensions:\n  - {name: good, type: ref, ref: Catalog.Goods}\nresources:\n" +
			"  - {name: qty, type: decimal, precision: 15, scale: 3}\nlock_order: [good]\n"),
		"information_registers/price.yaml": rvFile("kind: information_register\nname: Price\nperiodic: true\ndimensions:\n  - {name: good, type: ref, ref: Catalog.Goods}\nfields:\n  - {name: v, type: int}\n"),
		"documents/inv.yaml": rvFile("kind: document\nname: Inv\nheader:\n  - {name: good, type: ref, ref: Catalog.Goods}\n  - {name: n, type: int}\npost_registers: [Stock]\n" +
			"script_inline: |\n  movements.Stock.add({movement_kind: \"receipt\", good: header.good, qty: decimal(\"1\")})\n"),
	})
	const bad = "yoq-bunday"
	const absent = "018f0000-0000-7000-8000-000000000001"
	const big = "99999999999999999999999"
	type answer struct {
		status int
		code   string
		text   string
	}
	got := map[string]map[string]answer{}
	var order []string
	for _, b := range rvBackends() {
		t.Run(b.name, func(t *testing.T) {
			u := b.open(t, reg, nil).URL + "/api/v1/"
			_, g := doJSON(t, http.MethodPost, u+"catalogs/Goods", map[string]any{"title": "a"})
			good := g["id"].(string)
			ask := func(name, method, path string, body any) {
				resp, out := doJSON(t, method, u+path, body)
				code, _ := out["code"].(string)
				text := fmt.Sprint(out)
				if got[name] == nil {
					got[name] = map[string]answer{}
					order = append(order, name)
				}
				got[name][b.name] = answer{resp.StatusCode, code, text}
				for _, raw := range []string{"pq:", "SQLITE", "sqlite:", "postgres:", "constraint failed"} {
					if strings.Contains(text, raw) {
						t.Errorf("%s: drayver matni (%s) çiqdi: %s", name, raw, text)
					}
				}
			}
			for _, id := range []string{bad, absent} {
				ask("catalog get "+id, "GET", "catalogs/Goods/"+id, nil)
				ask("catalog put "+id, "PUT", "catalogs/Goods/"+id, map[string]any{"title": "b", "version": 1})
				ask("catalog mark "+id, "POST", "catalogs/Goods/"+id+"/deletion-mark", map[string]any{"deleted": true})
				ask("catalog history "+id, "GET", "history/catalog/Goods/"+id, nil)
				ask("catalog versions "+id, "GET", "history/catalog/Goods/"+id+"/versions", nil)
				ask("document get "+id, "GET", "documents/Inv/"+id, nil)
				ask("document put "+id, "PUT", "documents/Inv/"+id, map[string]any{"header": map[string]any{"good": good, "n": 1}, "sections": map[string]any{}, "version": 1})
				ask("document post "+id, "POST", "documents/Inv/"+id+"/post", map[string]any{"period": "2026-03-01T00:00:00Z"})
				ask("document unpost "+id, "POST", "documents/Inv/"+id+"/unpost", map[string]any{})
				ask("document structure "+id, "GET", "documents/Inv/"+id+"/structure", nil)
				ask("document mark "+id, "POST", "documents/Inv/"+id+"/deletion-mark", map[string]any{"deleted": true})
				ask("document unpost-log "+id, "GET", "documents/Inv/"+id+"/unpost-log", nil)
				ask("document new ref "+id, "POST", "documents/Inv", map[string]any{"header": map[string]any{"good": id, "n": 1}})
				ask("sub new owner "+id, "POST", "catalogs/Sub", map[string]any{"title": "s", "owner": id})
				ask("sub list owner "+id, "GET", "catalogs/Sub?owner="+id, nil)
				ask("register filter "+id, "GET", "registers/Stock?good="+id, nil)
				ask("balances filter "+id, "GET", "registers/Stock/balances?good="+id, nil)
				ask("balances keys "+id, "POST", "registers/Stock/balances", map[string]any{"keys": []any{map[string]any{"good": id}}, "resources": []any{"qty"}})
				ask("turnover "+id, "GET", "registers/Stock/turnover?from=2026-01-01T00:00:00Z&to=2026-12-31T00:00:00Z&good="+id, nil)
				ask("period turnover "+id, "GET", "registers/Stock/period-turnover?period=month&good="+id, nil)
				ask("rate slice "+id, "POST", "info-registers/Price/slice-last", map[string]any{"keys": []any{map[string]any{"good": id}}})
				ask("rate write "+id, "POST", "info-registers/Price", map[string]any{"good": id, "period": "2026-01-01T00:00:00Z", "v": 1})
				ask("rate list "+id, "GET", "info-registers/Price?good="+id, nil)
				ask("journal links "+id, "GET", "documents/Inv?good="+id, nil)
				ask("query ref "+id, "POST", "query", map[string]any{"query": "SELECT g.title FROM Catalog.Goods AS g WHERE g.id = &x", "params": map[string]any{"x": id}})
			}
			ask("decimal big", "POST", "catalogs/Goods", map[string]any{"title": "b", "price": big})
			ask("list offset big", "GET", "catalogs/Goods?limit=10&offset="+big, nil)
			ask("list offset int64", "GET", "catalogs/Goods?limit=9223372036854775807&offset=9223372036854775807", nil)
			ask("query overflow", "POST", "query", map[string]any{"query": "SELECT 9223372036854775807 + 1 AS x FROM Catalog.Goods AS g"})
			ask("query sum overflow", "POST", "query", map[string]any{"query": "SELECT g.n * 9223372036854775807 * 3 AS x FROM Catalog.Goods AS g WHERE g.n = 5"})
			ask("query zero", "POST", "query", map[string]any{"query": "SELECT 1 / 0 AS x FROM Catalog.Goods AS g"})
			ask("query limit big", "POST", "query", map[string]any{"query": "SELECT g.title FROM Catalog.Goods AS g LIMIT " + big})
			ask("filter int big", "GET", "catalogs/Goods?n="+big, nil)
			ask("filter int text", "GET", "catalogs/Goods?n=abc", nil)
			ask("filter decimal text", "GET", "catalogs/Goods?price=abc", nil)
			ask("document date far", "POST", "documents/Inv", map[string]any{"header": map[string]any{"good": good, "n": 1, "date": "9999-12-31T00:00:00Z"}})
			ask("version big", "PUT", "catalogs/Goods/"+good, map[string]any{"title": "b", "version": 9223372036854775807})
		})
	}
	for _, name := range order {
		s, okS := got[name]["sqlite"]
		p, okP := got[name]["postgres"]
		if okS && okP && (s.status != p.status || s.code != p.code) {
			t.Errorf("%s: SQLite %d %q, PostgreSQL %d %q\n  %.200s\n  %.200s", name, s.status, s.code, p.status, p.code, s.text, p.text)
		} else if okS {
			t.Logf("%s: %d %s %.120s", name, s.status, s.code, s.text)
		}
	}
}
