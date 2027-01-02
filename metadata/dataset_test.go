package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// BI-1 (0.30): nusxa dataset e'loni va dataset qator qoidalari.
func dsFS(ds string, extra map[string]string) fstest.MapFS {
	fs := fstest.MapFS{
		"app.yaml":              &fstest.MapFile{Data: []byte("kind: app\nhttp_endpoints:\n  - {name: shop}\n  - {name: pay, changes_data: true}\nonec_sources:\n  - {name: buh}\n")},
		"catalogs/clients.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Clients\nattributes:\n  - {name: title, type: string, length: 50}\n")},
		"datasets/d.yaml":       &fstest.MapFile{Data: []byte(ds)},
	}
	for k, v := range extra {
		fs[k] = &fstest.MapFile{Data: []byte(v)}
	}
	return fs
}

func TestDatasetSnapshot_OK(t *testing.T) {
	reg, err := LoadFS(dsFS(`kind: dataset
name: D
source: http
http: {endpoint: shop, path: /x, rows: data}
refresh: "0 6 * * *"
date_field: date
fields:
  - {name: date, type: timestamp}
  - {name: client, type: ref, ref: Catalog.Clients, from: Client_Key}
  - {name: amount, type: decimal, precision: 18, scale: 2, from: sum.value}
`, map[string]string{"roles/r.yaml": "kind: role\nname: R\npermissions:\n  datasets: {D: [read]}\nrow_access:\n  datasets:\n    D: [{field: client, user_attr: c}]\n"}), ".")
	if err != nil {
		t.Fatal(err)
	}
	d := reg.Datasets["D"]
	if !d.Snapshot() || d.Cron == nil || d.HTTP.Rows != "data" || len(d.Columns) != 3 || d.Columns[1].From != "Client_Key" || d.Columns[0].From != "date" {
		t.Fatalf("dataset: %+v", d)
	}
	if f, _ := d.Field("client"); f.RefTarget != "Catalog.Clients" {
		t.Errorf("havola: %+v", f)
	}
}

func TestDatasetSnapshot_Validation(t *testing.T) {
	f1 := "fields:\n  - {name: a, type: string, length: 5}\n"
	cases := []struct{ name, body, want string }{
		{"manba", "source: ftp\n" + f1, "source \"ftp\""},
		{"ustunsiz", "source: excel\n", "fields (ustunlar) majburiy"},
		{"query nusxada", "source: excel\nquery: SELECT 1\n" + f1, "query faqat source: query"},
		{"fields jonli", "query: |\n  SELECT c.title AS t FROM Catalog.Clients AS c\n" + f1, "ustunlar so'rovdan"},
		{"onec bo'limsiz", "source: onec\n" + f1, "onec: {source, object}"},
		{"http yöl", "source: http\nhttp: {endpoint: shop, path: x}\n" + f1, "path: /..."},
		{"refresh excel", "source: excel\nrefresh: \"0 6 * * *\"\n" + f1, "refresh faqat onec va http"},
		{"cron", "source: http\nhttp: {endpoint: shop, path: /x}\nrefresh: \"99 * * * *\"\n" + f1, "refresh:"},
		{"lookup turi", "source: excel\nfields:\n  - {name: a, type: string, length: 36, lookup: onec}\n", "lookup: onec faqat ref"},
		{"lookup kalitsiz", "source: excel\nfields:\n  - {name: a, type: ref, ref: Catalog.Clients, lookup: onec}\n", "onec: kaliti"},
		{"1C ulanişi", "source: onec\nonec: {source: nope, object: X}\n" + f1, "app.yaml onec_sources"},
		{"endpoint", "source: http\nhttp: {endpoint: nope, path: /x}\n" + f1, "app.yaml http_endpoints"},
		{"özgartiradigan manzil", "source: http\nhttp: {endpoint: pay, path: /x}\n" + f1, "changes_data"},
		{"havola nişoni", "source: excel\nfields:\n  - {name: a, type: ref, ref: Catalog.Nope}\n", "Catalog.Nope topilmadi"},
		{"date_field", "source: excel\ndate_field: a\n" + f1, "date_field"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := LoadFS(dsFS("kind: dataset\nname: D\n"+c.body, nil), ".")
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("%q kutilgan, olingan: %v", c.want, err)
			}
		})
	}
	role := func(rule string) string {
		return "kind: role\nname: R\npermissions:\n  datasets: {D: [read]}\nrow_access:\n  datasets:\n    D: [" + rule + "]\n"
	}
	ds := "kind: dataset\nname: D\nsource: excel\nfields:\n  - {name: a, type: string, length: 5}\n  - {name: n, type: decimal, precision: 10, scale: 2}\n"
	for rule, want := range map[string]string{"{field: zz, value: x}": "\"zz\" ustuni yo'q", "{field: n, value: x}": "tenglik cheklovi"} {
		if _, err := LoadFS(dsFS(ds, map[string]string{"roles/r.yaml": role(rule)}), "."); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %q kutilgan, olingan: %v", rule, want, err)
		}
	}
}

// Körsatkiçlar `<<` bilan ham qöşiladi (Codex Y2): bir xil hisob bir neça töplamda takror yozilmaydi.
func TestDatasetMeasures_Merge(t *testing.T) {
	body := func(measures string) map[string]string {
		return map[string]string{"datasets/d.yaml": "kind: dataset\nname: D\nsource: excel\nfields:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n" + measures}
	}
	for _, m := range []string{
		"measures:\n  n: {expr: \"COUNT(*)\"}\n  total: {expr: SUM(amount), scale: 2}\n",
		"measures: {<<: {n: {expr: \"COUNT(*)\"}}, total: {expr: SUM(amount), scale: 2}}\n",
		"measures: {<<: [{n: \"COUNT(*)\"}, {n: \"MAX(amount)\", total: {<<: {scale: 2}, expr: SUM(amount)}}]}\n",
		"measures: {total: {expr: SUM(amount), scale: 2}, <<: {total: \"MAX(amount)\", n: \"COUNT(*)\"}}\n",
	} {
		reg, err := loadFiles(body(m))
		if err != nil {
			t.Errorf("%s: %v", m, err)
			continue
		}
		got := map[string]string{}
		for _, x := range reg.Datasets["D"].Measures {
			got[x.Name] = x.Expr
			if x.Name == "total" && (x.Scale == nil || *x.Scale != 2) {
				t.Errorf("%s: scale %v", m, x.Scale)
			}
		}
		if len(got) != 2 || got["n"] != "COUNT(*)" || got["total"] != "SUM(amount)" {
			t.Errorf("%s: %v", m, got)
		}
	}
	for _, m := range []string{"measures:\n  n: \"COUNT(*)\"\n  n: SUM(amount)\n", "measures:\n  n: \"COUNT(*)\"\n  N: SUM(amount)\n"} {
		if _, err := loadFiles(body(m)); err == nil || !strings.Contains(err.Error(), "takror") {
			t.Errorf("takror körsatkiç: %v", err)
		}
	}
}
