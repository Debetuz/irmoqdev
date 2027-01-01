package api

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// O123: dizaynerga drill nişonlari (jurnal va hisobotlar) filtrlari bilan beriladi.
func TestConfiguratorReport_DrillTargets(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	for rel, text := range map[string]string{
		"journals/jr.yaml":   "kind: journal\nname: Jr\ndocuments: [Receipt, Sale]\nfilters: [customer]\n",
		"reports/dq.yaml":    "kind: report\nname: Dq\nquery: SELECT i.title AS title FROM Catalog.Items AS i WHERE i.title = &Title\n",
		"reports/ds.yaml":    "kind: report\nname: Ds\nsource: Register.Stock\n",
		"registers/cnt.yaml": "kind: register\nname: Cnt\ntype: balance\nlock_order: [item, lot]\ndimensions:\n  - {name: item, type: ref, ref: Catalog.Items}\n  - {name: lot, type: int, optional: true}\nresources:\n  - {name: pcs, type: int}\n",
		"reports/dt.yaml":    "kind: report\nname: Dt\nsource: RegisterTurnover.Cnt\nperiod: month\n",
	} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, rel)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, rel), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	resp, got := doJSON(t, http.MethodGet, ts.URL+"/api/v1/configurator/reports/Yangi", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET: %d %v", resp.StatusCode, got)
	}
	fields := map[string][]string{}
	list, _ := got["targets"].([]any)
	for _, x := range list {
		m := x.(map[string]any)
		names := []string{}
		for _, f := range m["fields"].([]any) {
			names = append(names, f.(map[string]any)["name"].(string))
		}
		fields[m["open"].(string)] = names
	}
	if !slices.Contains(fields["Journal.Jr"], "customer") || !slices.Equal(fields["Report.Dq"], []string{"Title"}) {
		t.Errorf("nişonlar: %v", fields)
	}
	if !slices.Equal(fields["Report.Dt"], []string{"item", "lot"}) { // pcs_receipt - hisob natijasi, server uni filtrda rad etadi
		t.Errorf("Dt filtrlari: %v", fields["Report.Dt"])
	}
	// Manbali hisobot nişonida timestamp yöq: bitta qiymat oraliq filtriga tuşmaydi.
	if ds := fields["Report.Ds"]; len(ds) == 0 || slices.Contains(ds, "period") {
		t.Errorf("Ds filtrlari: %v", ds)
	}
}

// O123: drill va diagramma saqlanganda izohlar va yozilişi qoladi; özgarmagani qayta yozilmaydi.
func TestConfiguratorReport_DrillChartKeepComments(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	url := ts.URL + "/api/v1/configurator/reports/Dr"
	file := filepath.Join(dir, "reports", "dr.yaml")
	for rel, text := range map[string]string{
		"dq.yaml": "kind: report\nname: Dq\nquery: SELECT i.title AS title FROM Catalog.Items AS i WHERE i.title = &title\n",
		"dr.yaml": `kind: report
name: Dr
source: Catalog.Items
columns: [title, price]
drill: {column: title, open: Report.Dq, filter: {title: title}} # tafsilot
chart:
  # diagramma izohi
  type: bar
  label: title
  series:
    - {value: price} # narx qatori
`,
	} {
		if err := os.WriteFile(filepath.Join(dir, "reports", rel), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	save := func(set func(map[string]any)) string {
		t.Helper()
		resp, got := doJSON(t, http.MethodGet, url, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET: %d %v", resp.StatusCode, got)
		}
		rep := got["report"].(map[string]any)
		rep["rev"] = got["rev"]
		set(rep)
		if resp, b := doJSON(t, http.MethodPut, url, rep); resp.StatusCode != http.StatusOK {
			t.Fatalf("PUT: %d %v", resp.StatusCode, b)
		}
		out, _ := os.ReadFile(file)
		return string(out)
	}
	before, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	keep := []string{"# tafsilot", "# diagramma izohi", "# narx qatori", "drill: {column: title, open: Report.Dq, filter: {title: title}}", "- {value: price}"}
	has := func(out string, want []string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(out, w) {
				t.Errorf("faylda %q yöq:\n%s", w, out)
			}
		}
	}
	has(save(func(map[string]any) {}), keep)
	// Ikkinçi qoida: birinçisi izohi va yozilişi bilan röyxatga ötadi, yana bitta qolsa ham izohi joyida.
	out := save(func(r map[string]any) {
		r["drill"] = append(r["drill"].([]any), map[string]any{"column": "price", "open": "Report.Dq", "filter": map[string]any{"title": "title"}})
	})
	has(out, []string{"- {column: title, open: Report.Dq, filter: {title: title}} # tafsilot", "column: price"})
	if err := os.WriteFile(file, before, 0o644); err != nil {
		t.Fatal(err)
	}
	out = save(func(r map[string]any) {
		c := r["chart"].(map[string]any)
		c["y_label"] = "Soʼm"
		c["series"] = append(c["series"].([]any), map[string]any{"value": "price2", "type": "line", "axis": "right"})
		r["columns"] = []any{"title", "price", "price2"}
		r["calculated"] = []any{map[string]any{"name": "price2", "expr": "price * 2"}}
	})
	has(out, append(keep, "y_label: Soʼm", "- {value: price2, type: line, axis: right}"))
}
