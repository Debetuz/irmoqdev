package api

import (
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

// Hisobotda maydon şartlari (O127). Har şart ikkala bazada bir xil qatorlarni berişi kerak: kutilgani bitta jadvalda.
func TestReportFilter_Conditions(t *testing.T) {
	for _, b := range rvBackends() {
		t.Run(b.name, func(t *testing.T) {
			reg := rvLoad(t, fstest.MapFS{
				"catalogs/items.yaml": rvFile("kind: catalog\nname: Items\nhierarchical: true\nattributes:\n  - {name: title, type: string, length: 50}\n" +
					"  - {name: grade, type: enum, values: [a, b], optional: true}\n  - {name: note, type: string, length: 50, optional: true}\n" +
					"  - {name: price, type: decimal, precision: 15, scale: 2, optional: true}\n  - {name: size, type: int, optional: true}\n" +
					"  - {name: secret, type: string, length: 50, optional: true}\n"),
				"registers/stock.yaml": rvFile("kind: register\nname: Stock\ntype: balance\ndimensions:\n  - {name: item, type: ref, ref: Catalog.Items}\n" +
					"  - {name: batch, type: string, length: 20, optional: true}\nlock_order: [item, batch]\nresources:\n  - {name: qty, type: decimal, precision: 15, scale: 3}\n"),
				"documents/move.yaml": rvFile("kind: document\nname: Move\nheader:\n  - {name: kind, type: enum, values: [receipt, expense]}\ntabular_sections:\n  rows:\n" +
					"    - {name: item, type: ref, ref: Catalog.Items}\n    - {name: batch, type: string, length: 20, optional: true}\n    - {name: qty, type: decimal, precision: 15, scale: 3}\n" +
					"post_registers: [Stock]\nscript_inline: |\n  for r in rows { movements.Stock.add({movement_kind: header.kind, item: r.item, batch: r.batch, qty: decimal(r.qty)}) }\n"),
				"reports/list.yaml":  rvFile("kind: report\nname: List\nsource: Catalog.Items\ncolumns: [title, price]\n"),
				"reports/moves.yaml": rvFile("kind: report\nname: Moves\nsource: Register.Stock\ncolumns: [item, batch, qty]\n"),
				"reports/sum.yaml":   rvFile("kind: report\nname: Sum\nsource: Register.Stock\ngroup_by: [item]\ntotals: [qty]\n"),
				"reports/turn.yaml": rvFile("kind: report\nname: Turn\nsource: RegisterTurnover.Stock\nperiod: month\nbalances: true\n" +
					"columns: [item, batch, qty_opening, qty_receipt, qty_expense, qty_closing]\n"),
				"constants/c.yaml": rvFile("kind: constants\nconstants:\n  - name: use_secret\n    type: bool\n    default: false\n    feature:\n      hides: [Catalog.Items.secret]\n"),
				"roles/clerk.yaml": rvFile("kind: role\nname: Clerk\npermissions:\n  catalogs: {\"*\": [read]}\n  registers: {\"*\": [read]}\n  reports: {\"*\": [run]}\n" +
					"hidden_fields:\n  catalogs:\n    Items: [price]\n"),
			})
			auth := filepath.Join(testutil.TempDir(t), "auth.json")
			ts := b.open(t, reg, func(s *Server) { s.AuthPath = auth })
			const pw = "correct-horse-1"
			if code, m := rbacCall(t, "POST", ts.URL+"/api/v1/users", "", map[string]any{"name": "rfboss", "password": pw}); code != http.StatusCreated {
				t.Fatalf("admin: %d %v", code, m)
			}
			admin := rbacLogin(t, ts.URL, "rfboss", pw)
			if code, m := rbacCall(t, "POST", ts.URL+"/api/v1/users", admin, map[string]any{"name": "rfclerk", "password": pw, "roles": []string{"Clerk"}}); code != http.StatusCreated {
				t.Fatalf("xodim: %d %v", code, m)
			}
			clerk := rbacLogin(t, ts.URL, "rfclerk", pw)
			ids := map[string]string{}
			mk := func(title string, f map[string]any) {
				t.Helper()
				f["title"] = title
				if p, ok := f["parent"].(string); ok {
					f["parent"] = ids[p]
				}
				code, m := rbacCall(t, "POST", ts.URL+"/api/v1/catalogs/Items", admin, f)
				if code != http.StatusCreated {
					t.Fatalf("%s: %d %v", title, code, m)
				}
				ids[title] = m["id"].(string)
			}
			type m = map[string]any
			mk("G", m{"is_group": true})
			mk("GG", m{"is_group": true, "parent": "G"})
			mk("Olma", m{"parent": "GG", "grade": "a", "note": "Qizil, kuzgi", "price": "9.50", "size": 2, "secret": "x"})
			mk("Nok", m{"parent": "G", "grade": "b", "note": "sariq", "price": "10.00", "size": 10})
			mk("Uzum", m{"price": "-3.00"})
			move := func(kind, at string, rows ...m) {
				t.Helper()
				code, d := rbacCall(t, "POST", ts.URL+"/api/v1/documents/Move", admin, m{"header": m{"kind": kind}, "sections": m{"rows": rows}})
				if code != http.StatusCreated {
					t.Fatalf("hujjat: %d %v", code, d)
				}
				if code, d = rbacCall(t, "POST", ts.URL+"/api/v1/documents/Move/"+d["id"].(string)+"/post", admin, m{"period": at}); code != http.StatusOK {
					t.Fatalf("ötkaziş: %d %v", code, d)
				}
			}
			move("receipt", "2026-01-10T10:00:00Z", m{"item": ids["Olma"], "batch": "A1", "qty": "10"}, m{"item": ids["Nok"], "batch": "", "qty": "7"}, m{"item": ids["Uzum"], "batch": "B-2", "qty": "5"})
			move("expense", "2026-02-10T10:00:00Z", m{"item": ids["Olma"], "batch": "A1", "qty": "4"}, m{"item": ids["Nok"], "batch": "", "qty": "7"})

			names := map[string]string{}
			for n, id := range ids {
				names[id] = n
			}
			run := func(token, report, cond string) (int, string) {
				t.Helper()
				vals := url.Values{}
				for _, p := range strings.Split(cond, " & ") {
					if k, v, ok := strings.Cut(p, "="); ok {
						parts := strings.Split(v, "|")
						for i, x := range parts {
							if id := ids[strings.TrimPrefix(x, "@")]; strings.HasPrefix(x, "@") {
								parts[i] = id
							}
						}
						sep := ","
						if strings.HasPrefix(k, "note") || strings.HasPrefix(k, "batch") || strings.HasPrefix(k, "title") {
							sep = "\n"
						}
						vals.Set(k, strings.Join(parts, sep))
					}
				}
				code, body := rbacCall(t, "GET", ts.URL+"/api/v1/reports/"+report+"?"+vals.Encode(), token, nil)
				if code != http.StatusOK {
					return code, fmt.Sprint(body["error"])
				}
				var out []string
				list, _ := body["rows"].([]any)
				for _, r := range list {
					c := r.(map[string]any)["cells"].(map[string]any)
					switch report {
					case "List":
						out = append(out, fmt.Sprint(c["title"]))
					case "Moves", "Sum":
						out = append(out, names[fmt.Sprint(c["item"])]+c["qty"].(string))
					default:
						out = append(out, fmt.Sprint(names[fmt.Sprint(c["item"])], c["qty_opening"], "+", c["qty_receipt"], "-", c["qty_expense"], "=", c["qty_closing"]))
					}
				}
				sort.Strings(out)
				return code, strings.Join(out, " ")
			}
			for _, c := range []struct{ report, cond, want string }{
				{"List", "", "G GG Nok Olma Uzum"},
				// eski köriniş özgarmagan
				{"List", "title=Nok", "Nok"},
				{"List", "parent=@G", "GG Nok"},
				{"List", "parent__in=@GG", "Olma"},
				{"List", "size__from=3", "Nok"},
				// matn
				{"List", "note__ne=sariq", "G GG Olma Uzum"},
				{"List", "title__in=Nok|Uzum|yöq", "Nok Uzum"},
				{"List", "note__in=Qizil, kuzgi|boşqa", "Olma"},
				{"List", "note__has=QIZ", "Olma"},
				{"List", "note__has=%", ""},
				{"List", "note__empty=true", "G GG Uzum"},
				{"List", "note__filled=true", "Nok Olma"},
				// röyxat (enum)
				{"List", "grade__ne=a", "G GG Nok Uzum"},
				{"List", "grade__in=a|b", "Nok Olma"},
				{"List", "grade__empty=true", "G GG Uzum"},
				{"List", "grade__filled=true", "Nok Olma"},
				// pul: matn tartibi emas, son tartibi
				{"List", "price__gt=9.5", "Nok"},
				{"List", "price__lt=10", "Olma Uzum"},
				{"List", "price__eq=10", "Nok"},
				{"List", "price__ne=10", "G GG Olma Uzum"},
				{"List", "price__in=-3|9.5", "Olma Uzum"},
				{"List", "price__empty=true", "G GG"},
				// butun son
				{"List", "size__gt=2", "Nok"},
				{"List", "size__lt=10", "Olma"},
				{"List", "size__ne=10", "G GG Olma Uzum"},
				{"List", "size__in=2|10", "Nok Olma"},
				{"List", "size__filled=true", "Nok Olma"},
				// guruh
				{"List", "parent__eq=@G", "GG Nok Olma"},
				{"List", "parent__ne=@G", "G Uzum"},
				{"List", "parent__empty=true", "G Uzum"},
				{"List", "parent__eq=@G & price__gt=9.6", "Nok"},
				// registr: çiqim manfiy körinadi, şart ham körinadigan qiymatga
				{"Moves", "item__eq=@G", "Nok-7.000 Nok7.000 Olma-4.000 Olma10.000"},
				{"Moves", "item__ne=@GG", "Nok-7.000 Nok7.000 Uzum5.000"},
				{"Moves", "item__in=@GG|@Uzum", "Olma-4.000 Olma10.000 Uzum5.000"},
				{"Moves", "qty__gt=5", "Nok7.000 Olma10.000"},
				{"Moves", "qty__lt=0", "Nok-7.000 Olma-4.000"},
				{"Moves", "qty__eq=-7", "Nok-7.000"},
				{"Moves", "batch__empty=true", "Nok-7.000 Nok7.000"},
				{"Moves", "batch__ne=A1", "Nok-7.000 Nok7.000 Uzum5.000"},
				// guruhlangan: yiğindi bazada hisoblanadi (O145), son şarti esa guruhga emas, har bir harakatga tegişli
				{"Sum", "", "Nok0.000 Olma6.000 Uzum5.000"},
				{"Sum", "qty__lt=0", "Nok-7.000 Olma-4.000"},
				{"Sum", "qty__gt=5", "Nok7.000 Olma10.000"},
				{"Sum", "qty__in=-4|5", "Olma-4.000 Uzum5.000"},
				{"Sum", "item__eq=@GG", "Olma6.000"},
				{"Sum", "item__ne=@GG", "Nok0.000 Uzum5.000"},
				{"Sum", "batch__in=A1|yöq", "Olma6.000"},
				{"Sum", "batch__in=a1", ""},
				{"Sum", "batch__in=", ""},
				{"Sum", "batch__ne=A1", "Nok0.000 Uzum5.000"},
				{"Sum", "batch__empty=true", "Nok0.000"},
				{"Sum", "batch__has=-", "Uzum5.000"},
				{"Sum", "period__gt=2026-02-01T00:00:00Z", "Nok-7.000 Olma-4.000"},
				{"Sum", "movement_kind__eq=expense & batch=A1", "Olma-4.000"},
				// aylanma va qoldiq (jamlanma yöli bilan ham)
				{"Turn", "item__eq=@GG & moment__from=2026-02-01T00:00:00Z", "Olma10.000+0.000-4.000=6.000"},
				{"Turn", "batch__has=-", "Uzum0.000+5.000-0.000=5.000"},
				{"Turn", "item__ne=@G", "Uzum0.000+5.000-0.000=5.000"},
				{"Turn", "item=@Uzum & batch__filled=true", "Uzum0.000+5.000-0.000=5.000"},
				{"Turn", "item=@Uzum & batch__empty=true", ""},
			} {
				code, got := run(admin, c.report, c.cond)
				if code != http.StatusOK || got != c.want {
					t.Errorf("%s %q: %d %q, kutilgan %q", c.report, c.cond, code, got, c.want)
				}
			}
			for _, c := range []struct{ report, cond string }{
				{"List", "grade__in=a|z"}, {"List", "grade__has=a"}, {"List", "parent__eq=abc"}, {"List", "title__gt=a"}, {"List", "price__gt=x"},
				{"List", "yoq__ne=1"}, {"List", "note__empty=false"}, {"Turn", "qty__gt=1"}, {"Turn", "qty_closing__gt=1"},
				{"List", "secret__has=x"}, {"List", "secret__ne=x"}, // öçiq opsiya yaşirgan maydon
			} {
				if code, got := run(admin, c.report, c.cond); code != http.StatusBadRequest {
					t.Errorf("%s %q: 400 kutilgandi: %d %s", c.report, c.cond, code, got)
				}
			}
			// Roldan yaşirin maydon: qiymatini şart bilan taxminlab topib bölmaydi.
			for _, cond := range []string{"price__gt=9", "price__empty=true", "price__ne=1", "price=10"} {
				if code, got := run(clerk, "List", cond); code != http.StatusForbidden {
					t.Errorf("yaşirin maydon %q: 403 kutilgandi: %d %s", cond, code, got)
				}
			}
			if code, got := run(clerk, "Moves", "item__eq=@GG"); code != http.StatusOK || got != "Olma-4.000 Olma10.000" {
				t.Errorf("xodimda guruh: %d %s", code, got)
			}
		})
	}
}

// Hisoblar rejasida guruh hisob tanlansa - ostidagi hisoblar provodkalari; eski `debit_account=` tenglik bölib qoladi.
func TestReportFilter_AccountGroup(t *testing.T) {
	for _, b := range rvBackends() {
		t.Run(b.name, func(t *testing.T) {
			ts := b.open(t, demoSchema(t), nil)
			_, unit := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
			_, item := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": "Non", "unit": unit["id"], "price": "1.00"})
			_, doc := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Receipt", map[string]any{"header": map[string]any{"supplier": demoCounterparty(t, ts, "Ali")},
				"sections": map[string]any{"rows": []map[string]any{{"item": item["id"], "quantity": "2", "price": "5.00"}}}})
			if resp, m := doJSON(t, http.MethodPost, fmt.Sprintf("%s/api/v1/documents/Receipt/%v/post", ts.URL, doc["id"]), map[string]any{}); resp.StatusCode != http.StatusOK {
				t.Fatalf("ötkaziş: %d %v", resp.StatusCode, m)
			}
			_, accs := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/charts/"+demoSchema(t).AccountingRegisters["Journal"].ChartName, nil)
			byID, leaf := map[string]map[string]any{}, map[string]any(nil)
			for _, a := range accs {
				byID[a["id"].(string)] = a
				if a["code"] == "2910" {
					leaf = a
				}
			}
			top := leaf
			for p, ok := byID[fmt.Sprint(top["parent_id"])]; ok; p, ok = byID[fmt.Sprint(top["parent_id"])] {
				top = p
			}
			if leaf == nil || top["id"] == leaf["id"] {
				t.Fatalf("2910 ning guruhi topilmadi: %v", leaf)
			}
			for cond, want := range map[string]int{"debit_account__eq=%v": 1, "debit_account__ne=%v": 0, "credit_account__in=%v": 0, "debit_account=%v": 0} {
				_, m := doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/JournalByDebit?"+fmt.Sprintf(cond, top["id"]), nil)
				if rows, _ := m["rows"].([]any); len(rows) != want || m["error"] != nil {
					t.Errorf("%s: %d qator, kutilgan %d: %v", cond, len(rows), want, m["error"])
				}
			}
		})
	}
}
