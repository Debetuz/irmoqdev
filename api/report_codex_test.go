package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
)

// O126 va O127 tekşiruvidagi topilmalar: guruh tarkibi huquqsiz körinmaydi, butun son ham çiqimda manfiy, hisoblanadigan
// körsatkiçga şart yöq, `maydon:şart` yozuvi, maʼlumotlar registridagi yaşirin maydon.
func TestReportFilter_Codex(t *testing.T) {
	const item = "{name: item, type: ref, ref: Catalog.Items}"
	for _, b := range rvBackends() {
		t.Run(b.name, func(t *testing.T) {
			reg := rvLoad(t, fstest.MapFS{
				"catalogs/items.yaml": rvFile("kind: catalog\nname: Items\nhierarchical: true\nattributes:\n  - {name: title, type: string, length: 50}\n" +
					"  - {name: Region, type: string, length: 10, optional: true}\n  - {name: grade, type: string, length: 10, optional: true}\n" +
					"  - {name: grade__ne, type: string, length: 10, optional: true}\n  - {name: cost, type: int, optional: true}\n  - {name: price, type: int, optional: true}\n"),
				"registers/stock.yaml":            rvFile("kind: register\nname: Stock\ntype: balance\ndimensions:\n  - " + item + "\nlock_order: [item]\nresources:\n  - {name: pcs, type: int}\n"),
				"information_registers/tags.yaml": rvFile("kind: information_register\nname: Tags\nperiodic: true\nrecorder: true\ndimensions:\n  - " + item + "\n  - {name: ch, type: string, length: 10}\nfields:\n  - {name: v, type: string, length: 5}\n"),
				"documents/move.yaml": rvFile("kind: document\nname: Move\nheader:\n  - {name: kind, type: enum, values: [receipt, expense]}\ntabular_sections:\n  rows:\n" +
					"    - " + item + "\n    - {name: pcs, type: int}\npost_registers: [Stock]\nscript_inline: |\n  for r in rows { movements.Stock.add({movement_kind: header.kind, item: r.item, pcs: r.pcs}) }\n"),
				"reports/moves.yaml": rvFile("kind: report\nname: Moves\nsource: Register.Stock\ncolumns: [item, pcs]\n"),
				"reports/sum.yaml":   rvFile("kind: report\nname: Sum\nsource: Register.Stock\ngroup_by: [item]\ntotals: [pcs]\n"),
				"reports/turn.yaml":  rvFile("kind: report\nname: Turn\nsource: RegisterTurnover.Stock\nperiod: month\ncolumns: [item, pcs_receipt, pcs_expense]\n"),
				"reports/list.yaml": rvFile("kind: report\nname: List\nsource: Catalog.Items\ngroup_by: [title]\ntotals: [cost, price]\n" +
					"calculated:\n  - {name: margin, expr: \"price - cost\", scale: 2}\n"),
				"reports/tags.yaml":  rvFile("kind: report\nname: TagList\nsource: InformationRegister.Tags\ncolumns: [item, ch, v]\n"),
				"constants/c.yaml":   rvFile("kind: constants\nconstants:\n  - name: use_ch\n    type: bool\n    default: false\n    feature:\n      hides: [InformationRegister.Tags.ch]\n"),
				"roles/north.yaml":   rvFile("kind: role\nname: North\npermissions:\n  catalogs: {\"*\": [read]}\n  registers: {\"*\": [read]}\n  reports: {\"*\": [run]}\nrow_access:\n  catalogs:\n    Items:\n      - {field: Region, value: N}\n"),
				"roles/blind.yaml":   rvFile("kind: role\nname: Blind\npermissions:\n  registers: {\"*\": [read]}\n  reports: {\"*\": [run]}\n"),
				"roles/auditor.yaml": rvFile("kind: role\nname: Auditor\npermissions:\n  catalogs: {\"*\": [read]}\n  registers: {\"*\": [read]}\n  reports: {\"*\": [run]}\n"),
			})
			auth := filepath.Join(testutil.TempDir(t), "auth.json")
			ts := b.open(t, reg, func(s *Server) { s.AuthPath = auth })
			const pw = "correct-horse-1"
			if code, m := rbacCall(t, "POST", ts.URL+"/api/v1/users", "", map[string]any{"name": "rcboss", "password": pw}); code != http.StatusCreated {
				t.Fatalf("admin: %d %v", code, m)
			}
			tok := map[string]string{"admin": rbacLogin(t, ts.URL, "rcboss", pw)}
			for _, role := range []string{"North", "Blind", "Auditor"} {
				if code, m := rbacCall(t, "POST", ts.URL+"/api/v1/users", tok["admin"], map[string]any{"name": "rc" + role, "password": pw, "roles": []string{role}}); code != http.StatusCreated {
					t.Fatalf("%s: %d %v", role, code, m)
				}
				tok[role] = rbacLogin(t, ts.URL, "rc"+role, pw)
			}
			type m = map[string]any
			ids, names := map[string]string{}, map[string]string{}
			for _, it := range []struct {
				title, parent, region string
				f                     m
			}{
				{"G", "", "N", m{"is_group": true}}, {"GS", "", "S", m{"is_group": true}}, {"Mid", "G", "S", m{"is_group": true}},
				{"A", "G", "N", m{"grade": "a", "grade__ne": "b"}}, {"B", "G", "S", m{"grade": "b", "grade__ne": "a", "price": 7, "cost": 5}},
				{"C", "GS", "N", m{}}, {"D", "Mid", "N", m{}},
			} {
				it.f["title"], it.f["Region"] = it.title, it.region
				if it.parent != "" {
					it.f["parent"] = ids[it.parent]
				}
				code, r := rbacCall(t, "POST", ts.URL+"/api/v1/catalogs/Items", tok["admin"], it.f)
				if code != http.StatusCreated {
					t.Fatalf("%s: %d %v", it.title, code, r)
				}
				ids[it.title] = r["id"].(string)
				names[ids[it.title]] = it.title
			}
			for _, kind := range []string{"receipt", "expense"} {
				rows := []m{{"item": ids["A"], "pcs": 10}, {"item": ids["B"], "pcs": 5}, {"item": ids["C"], "pcs": 6}, {"item": ids["D"], "pcs": 7}}
				if kind == "expense" {
					rows = []m{{"item": ids["A"], "pcs": 4}}
				}
				code, d := rbacCall(t, "POST", ts.URL+"/api/v1/documents/Move", tok["admin"], m{"header": m{"kind": kind}, "sections": m{"rows": rows}})
				if code != http.StatusCreated {
					t.Fatalf("hujjat: %d %v", code, d)
				}
				if code, d = rbacCall(t, "POST", ts.URL+"/api/v1/documents/Move/"+d["id"].(string)+"/post", tok["admin"], m{}); code != http.StatusOK {
					t.Fatalf("ötkaziş: %d %v", code, d)
				}
			}
			run := func(who, report, cond string) (int, string) {
				t.Helper()
				vals := url.Values{}
				if k, v, ok := strings.Cut(cond, "="); ok {
					if id := ids[strings.TrimPrefix(v, "@")]; strings.HasPrefix(v, "@") {
						v = id
					}
					vals.Set(k, v)
				}
				code, body := rbacCall(t, "GET", ts.URL+"/api/v1/reports/"+report+"?"+vals.Encode(), tok[who], nil)
				if code != http.StatusOK {
					return code, fmt.Sprint(body["error"])
				}
				var out []string
				list, _ := body["rows"].([]any)
				for _, r := range list {
					c := r.(m)["cells"].(m)
					s := fmt.Sprint(c["title"])
					if c["item"] != nil {
						s = names[fmt.Sprint(c["item"])]
					}
					if c["pcs"] != nil {
						s += fmt.Sprint(c["pcs"])
					}
					out = append(out, s)
				}
				sort.Strings(out)
				return code, strings.Join(out, " ")
			}
			for _, c := range []struct{ who, report, cond, want string }{
				{"Auditor", "Moves", "item__eq=@G", "A-4 A10 B5 D7"},
				// qator çeklovi: körinmaydigan element ham, körinmaydigan guruh orqali topilgani ham çiqmaydi
				{"North", "Moves", "item__eq=@G", "A-4 A10"},
				{"North", "Moves", "item__eq=@GS", ""},
				{"North", "Moves", "item__ne=@G", "B5 C6 D7"},
				{"North", "Moves", "item__eq=@B", "B5"}, // elementning özi: hisobot qatorida baribir körinadi
				{"North", "Turn", "item__eq=@G", "A"},
				// maʼlumotnomaga huquq yöq: guruh oçilmaydi
				{"Blind", "Moves", "item__eq=@G", ""},
				{"Blind", "Moves", "item__eq=@A", "A-4 A10"},
				// butun resurs ham çiqimda manfiy
				{"admin", "Moves", "", "A-4 A10 B5 C6 D7"},
				{"admin", "Moves", "pcs__lt=0", "A-4"},
				{"admin", "Moves", "pcs__gt=6", "A10 D7"},
				{"admin", "Moves", "pcs__eq=-4", "A-4"},
				{"admin", "Moves", "pcs=4", "A-4"}, // eski tenglik: bazadagi qiymat böyiça, avvalgidek
				{"admin", "Sum", "item=@A", "A6"},
				// `grade__ne` degan maydon bor: teng emas `grade:ne` bilan
				{"admin", "List", "grade:ne=a", "B C D G GS Mid"},
				{"admin", "List", "grade__ne=a", "B"},
				{"admin", "List", "grade__ne:eq=a", "B"},
			} {
				if code, got := run(c.who, c.report, c.cond); code != http.StatusOK || got != c.want {
					t.Errorf("%s %s %q: %d %q, kutilgan %q", c.who, c.report, c.cond, code, got, c.want)
				}
			}
			for _, c := range []struct{ report, cond string }{
				{"List", "margin__empty=true"}, {"List", "margin__gt=1"}, // hisoblanadigan körsatkiç: şart undan oldin iş köradi
				{"Turn", "pcs_receipt__gt=1"}, {"TagList", "ch__empty=true"}, {"TagList", "ch__ne=x"},
			} {
				if code, got := run("admin", c.report, c.cond); code != http.StatusBadRequest {
					t.Errorf("%s %q: 400 kutilgandi: %d %s", c.report, c.cond, code, got)
				}
			}
			_, meta := rbacCall(t, "GET", ts.URL+"/api/v1/metadata", tok["admin"], nil)
			for _, x := range meta["reports"].([]any) {
				r := x.(m)
				for _, y := range r["filters"].([]any) {
					f := y.(m)
					if f["name"] == "ch" {
						t.Errorf("%v: öçiq opsiya maydoni filtrda", r["name"])
					}
					if want := r["name"] == "Turn" && strings.HasPrefix(f["name"].(string), "pcs_"); (f["computed"] == true) != want {
						t.Errorf("%v.%v: computed = %v", r["name"], f["name"], f["computed"])
					}
				}
			}
		})
	}
}

// Hisoblar rejasini öqiş huquqi bölmasa guruh hisob ostidagilar oçilmaydi.
func TestReportFilter_ChartRead(t *testing.T) {
	reg := demoSchema(t)
	s := &Server{Reg: reg}
	f, ok := reg.Reports["JournalByDebit"].Field("debit_account")
	if !ok {
		t.Fatal("debit_account yöq")
	}
	req := func(p *principal) *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		return r.WithContext(context.WithValue(r.Context(), principalKey{}, p))
	}
	if _, ok := s.refTree(req(&principal{Name: "x", defs: []*metadata.RoleDef{}}), f); ok {
		t.Error("huquqsiz foydalanuvçiga hisoblar daraxti oçildi")
	}
	if _, ok := s.refTree(req(nil), f); !ok {
		t.Error("oçiq rejimda daraxt kerak")
	}
}
