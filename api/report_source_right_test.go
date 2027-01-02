package api

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

// O240: `query:` hisoboti har manbasiga öqiş huquqi bor foydalanuvçigagina oçiladi. Ilgari `reports: run` yetarli edi: manbasi
// yopiq odam registr qatorlarini JSON'da ham, Excel'da ham, boşqaruv panelida ham körardi.
func TestQueryReport_SourceRight(t *testing.T) {
	const item = "{name: item, type: ref, ref: Catalog.Items}"
	query := func(name, text string) *fstest.MapFile {
		return rvFile("kind: report\nname: " + name + "\nquery: |\n  " + text + "\n")
	}
	role := func(name, perms string) *fstest.MapFile {
		return rvFile("kind: role\nname: " + name + "\npermissions:\n  reports: {\"*\": [run]}\n  dashboards: {\"*\": [run]}\n" + perms)
	}
	// Hisobot -> manbalari; rol -> öqiy oladigani.
	opens := map[string][]string{
		"Moves":  {"Registers"},            // registrning özi
		"Left":   {"Registers"},            // virtual jadval
		"Titles": {"Everything"},           // havola böyiça ötiş: Items ham öqiladi
		"Used":   {"Everything"},           // ichki sörov
		"Live":   {"Datasets"},             // jonli dataset: uning öz huquqi, içidagi manbalar emas
		"Mixed":  {"Nobody but the admin"}, // dataset va registr birga
	}
	opens["Moves"], opens["Left"] = append(opens["Moves"], "Everything"), append(opens["Left"], "Everything")
	roles := []string{"Runner", "Writer", "Registers", "Everything", "Datasets"}
	for _, b := range rvBackends() {
		t.Run(b.name, func(t *testing.T) {
			reg := rvLoad(t, fstest.MapFS{
				"catalogs/items.yaml":  rvFile("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n"),
				"registers/stock.yaml": rvFile("kind: register\nname: Stock\ntype: balance\ndimensions:\n  - " + item + "\nlock_order: [item]\nresources:\n  - {name: pcs, type: int}\n"),
				"documents/move.yaml": rvFile("kind: document\nname: Move\nheader:\n  - {name: note, type: string, length: 50, optional: true}\ntabular_sections:\n  rows:\n    - " + item + "\n    - {name: pcs, type: int}\n" +
					"post_registers: [Stock]\nscript_inline: |\n  for r in rows { movements.Stock.add({movement_kind: \"receipt\", item: r.item, pcs: r.pcs}) }\n"),
				"datasets/d.yaml":       rvFile("kind: dataset\nname: StockData\nquery: |\n  SELECT s.item AS item, s.pcs AS pcs FROM Register.Stock AS s\nmeasures:\n  total: SUM(pcs)\n"),
				"reports/moves.yaml":    query("Moves", "SELECT s.item AS item, s.pcs AS pcs FROM Register.Stock AS s"),
				"reports/left.yaml":     query("Left", "SELECT b.item AS item, b.pcs_balance AS pcs FROM Register.Stock.Balance(NULL) AS b"),
				"reports/titles.yaml":   query("Titles", "SELECT s.item.title AS title, s.pcs AS pcs FROM Register.Stock AS s"),
				"reports/used.yaml":     query("Used", "SELECT i.title AS title, 5 AS pcs FROM Catalog.Items AS i WHERE i.id IN (SELECT s.item FROM Register.Stock AS s)"),
				"reports/live.yaml":     query("Live", "SELECT d.item AS item, d.pcs AS pcs FROM Dataset.StockData AS d"),
				"reports/mixed.yaml":    query("Mixed", "SELECT d.item AS item, d.pcs AS pcs FROM Dataset.StockData AS d WHERE d.item IN (SELECT s.item FROM Register.Stock AS s)"),
				"dashboards/main.yaml":  rvFile("kind: dashboard\nname: Main\nwidgets:\n  - {report: Moves, view: kpi, value: pcs}\n"),
				"roles/runner.yaml":     role("Runner", ""),
				"roles/writer.yaml":     role("Writer", "  catalogs: {\"*\": [write]}\n"),
				"roles/registers.yaml":  role("Registers", "  registers: {Stock: [read]}\n"),
				"roles/everything.yaml": role("Everything", "  registers: {\"*\": [read]}\n  catalogs: {Items: [read]}\n"),
				"roles/datasets.yaml":   role("Datasets", "  datasets: {StockData: [read]}\n"),
			})
			auth := filepath.Join(testutil.TempDir(t), "auth.json")
			ts := b.open(t, reg, func(s *Server) { s.AuthPath = auth })
			api := ts.URL + "/api/v1/"
			const pw = "correct-horse-1"
			type m = map[string]any
			if code, r := rbacCall(t, "POST", api+"users", "", m{"name": "boss", "password": pw}); code != http.StatusCreated {
				t.Fatalf("admin: %d %v", code, r)
			}
			admin := rbacLogin(t, ts.URL, "boss", pw)
			must := func(want int, method, path string, body any) m {
				t.Helper()
				code, r := rbacCall(t, method, api+path, admin, body)
				if code != want {
					t.Fatalf("%s %s: %d %v", method, path, code, r)
				}
				return r
			}
			id := must(http.StatusCreated, "POST", "catalogs/Items", m{"title": "Olma"})["id"]
			doc := must(http.StatusCreated, "POST", "documents/Move", m{"header": m{}, "sections": m{"rows": []m{{"item": id, "pcs": 5}}}})["id"].(string)
			must(http.StatusOK, "POST", "documents/Move/"+doc+"/post", m{})

			check := func(who, tok string, open func(report string) bool) {
				t.Helper()
				_, meta := rbacCall(t, "GET", api+"metadata", tok, nil)
				listed := map[string]bool{}
				for _, r := range meta["reports"].([]any) {
					listed[r.(m)["name"].(string)] = true
				}
				_, oa := rbacCall(t, "GET", api+"openapi.json", tok, nil)
				paths, _ := oa["paths"].(m)
				for rep := range opens {
					want := open(rep)
					if listed[rep] != want {
						t.Errorf("%s: %s röyxatda %v, kutilgan %v", who, rep, listed[rep], want)
					}
					if _, ok := paths["/api/v1/reports/"+rep]; ok != want {
						t.Errorf("%s: %s OpenAPI'da %v, kutilgan %v", who, rep, ok, want)
					}
					wantCode := http.StatusForbidden
					if want {
						wantCode = http.StatusOK
					}
					code, r := rbacCall(t, "GET", api+"reports/"+rep, tok, nil)
					if code != wantCode || want && len(r["rows"].([]any)) != 1 || !want && (r["code"] != "forbidden" || r["rows"] != nil) {
						t.Errorf("%s: %s: %d %v", who, rep, code, r)
					}
					// Manba nomi huquqsiz foydalanuvçiga aytilmaydi.
					if text, _ := r["error"].(string); !want && who == "Runner" && strings.Contains(text, "Stock") {
						t.Errorf("%s: %s: javobda manba nomi bor: %s", who, rep, text)
					}
					if code, _ = rbacCall(t, "GET", api+"reports/"+rep+"?format=xlsx", tok, nil); code != wantCode {
						t.Errorf("%s: %s Excel: %d, kutilgan %d", who, rep, code, wantCode)
					}
					code, r = rbacCall(t, "POST", api+"reports/"+rep+"/export", tok, nil)
					if code != http.StatusAccepted {
						t.Errorf("%s: %s fon eksporti: %d %v", who, rep, code, r)
						continue
					}
					job, state := "background/"+r["job"].(string), ""
					for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
						_, r = rbacCall(t, "GET", api+job, tok, nil)
						if state, _ = r["state"].(string); state == "done" || state == "failed" {
							break
						}
					}
					if (state == "done") != want || state != "done" && state != "failed" {
						t.Errorf("%s: %s fon eksporti: %v", who, rep, r)
					}
					if code, _ = rbacCall(t, "GET", api+job+"/file", tok, nil); (code == http.StatusOK) != want {
						t.Errorf("%s: %s eksport fayli: %d", who, rep, code)
					}
				}
				code, k := rbacCall(t, "GET", api+"dashboards/Main/widgets/0", tok, nil)
				if want := open("Moves"); want && (code != http.StatusOK || k["value"] != "5") || !want && (code != http.StatusForbidden || k["value"] != nil) {
					t.Errorf("%s: panel: %d %v", who, code, k)
				} else if text, _ := k["error"].(string); who == "Runner" && strings.Contains(text, "Stock") {
					t.Errorf("%s: panel javobida manba nomi bor: %s", who, text)
				}
			}
			check("admin", admin, func(string) bool { return true })
			for _, name := range roles {
				must(http.StatusCreated, "POST", "users", m{"name": "u" + name, "password": pw, "roles": []string{name}})
				check(name, rbacLogin(t, ts.URL, "u"+name, pw), func(rep string) bool {
					for _, x := range opens[rep] {
						if x == name {
							return true
						}
					}
					return false
				})
			}
		})
	}
}
