package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// Dashbord (2026-09-18): YAML tahlili va hisobotlarga havolalarni tekshirish.

func dashSchema(t *testing.T, dash string) (*SchemaRegistry, error) {
	t.Helper()
	return LoadFS(fstest.MapFS{
		"registers/stock.yaml": &fstest.MapFile{Data: []byte(reportBaseSchema)},
		"catalogs/items.yaml":  &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n")},
		"reports/plain.yaml":   &fstest.MapFile{Data: []byte("kind: report\nname: Plain\nsource: Register.Stock\n")},
		"reports/grouped.yaml": &fstest.MapFile{Data: []byte("kind: report\nname: Grouped\nsource: Register.Stock\ngroup_by: [item]\ntotals: [quantity]\nchart:\n  type: bar\n  label: item\n  value: quantity\n")},
		"dashboards/d.yaml":    &fstest.MapFile{Data: []byte(dash)},
	}, ".")
}

func TestLoadFS_Dashboard_OK(t *testing.T) {
	reg, err := dashSchema(t, `kind: dashboard
name: Main
title: Bosh panel
widgets:
  - report: Grouped
    view: chart
    title: Qoldiq
  - report: Grouped
    view: total
    value: quantity
  - report: Plain
`)
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	d := reg.Dashboards["Main"]
	if d == nil || len(d.Widgets) != 3 || d.Widgets[2].View != "table" {
		t.Fatalf("Dashboard: %+v", d)
	}
}

func TestLoadFS_Dashboard_Validation(t *testing.T) {
	cases := []struct{ name, body, want string }{
		{"vidjetsiz", "", "kamida bitta vidjet"},
		{"hisobot yo'q", "widgets:\n  - report: Nope\n", "Report.Nope topilmadi"},
		{"hisobot nomi bo'sh", "widgets:\n  - view: table\n", "report bo'sh"},
		{"noma'lum view", "widgets:\n  - report: Plain\n    view: pie\n", "noma'lum"},
		{"chart yo'q", "widgets:\n  - report: Plain\n    view: chart\n", "chart: yo'q"},
		{"total value", "widgets:\n  - report: Grouped\n    view: total\n    value: zzz\n", "totals'ida yo'q"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := dashSchema(t, "kind: dashboard\nname: D\n"+c.body)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("xato %q kutilgandi, olingani: %v", c.want, err)
			}
		})
	}
}

// view: actions (2026-12-01): tugmalar maqsadi tekshiriladi.
func TestLoad_DashboardActions(t *testing.T) {
	base := map[string]string{"catalogs/c.yaml": "kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 10}\n"}
	load := func(d string) error {
		files := map[string]string{"dashboards/d.yaml": d}
		for k, v := range base {
			files[k] = v
		}
		_, err := loadHS(t, files)
		return err
	}
	if err := load("kind: dashboard\nname: D\nwidgets:\n  - view: actions\n    actions:\n      - {open: Catalog.Items, synonyms: {ru: Товары}}\n"); err != nil {
		t.Fatalf("to'g'ri: %v", err)
	}
	for name, tc := range map[string]struct{ yaml, want string }{
		"topilmadi": {"kind: dashboard\nname: D\nwidgets:\n  - view: actions\n    actions:\n      - {open: Document.Nope}\n", "topilmadi"},
		"tur":       {"kind: dashboard\nname: D\nwidgets:\n  - view: actions\n    actions:\n      - {open: Foo.Bar}\n", "Document.X"},
		"bo'sh":     {"kind: dashboard\nname: D\nwidgets:\n  - view: actions\n", "kamida bitta tugma"},
		"report":    {"kind: dashboard\nname: D\nwidgets:\n  - view: actions\n    report: X\n    actions:\n      - {open: Catalog.Items}\n", "report bo'lmaydi"},
	} {
		if err := load(tc.yaml); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v (kutilgan %q)", name, err, tc.want)
		}
	}
}

// refresh (2026-12-01): 10..3600 soniya yoki 0.
func TestLoad_DashboardRefresh(t *testing.T) {
	base := map[string]string{"catalogs/c.yaml": "kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 10}\n"}
	load := func(d string) (*SchemaRegistry, error) {
		files := map[string]string{"dashboards/d.yaml": d}
		for k, v := range base {
			files[k] = v
		}
		return loadHS(t, files)
	}
	reg, err := load("kind: dashboard\nname: D\nrefresh: 60\nwidgets:\n  - view: actions\n    actions:\n      - {open: Catalog.Items}\n")
	if err != nil || reg.Dashboards["D"].Refresh != 60 {
		t.Fatalf("refresh: %v", err)
	}
	if _, err := load("kind: dashboard\nname: D\nrefresh: 5\nwidgets:\n  - view: actions\n    actions:\n      - {open: Catalog.Items}\n"); err == nil {
		t.Error("refresh 5 rad etilishi kerak edi")
	}
}

// O175: birinçi qadamlar - yozuvi bor-yöqligi bilinadigan obyekt yoki Users.
func TestLoad_DashboardSetup(t *testing.T) {
	head := "kind: dashboard\nname: Home\nwidgets:\n  - view: setup\n"
	reg, err := dashSchema(t, head+"    actions:\n      - {open: Catalog.Items, synonyms: {ru: \"Введите товары\"}}\n      - {open: Users}\n")
	if err != nil {
		t.Fatal(err)
	}
	a := reg.Dashboards["Home"].Widgets[0].Actions
	if len(a) != 2 || a[0].Kind != "catalog" || a[0].Synonyms["ru"] == "" || a[1].Kind != "users" {
		t.Fatalf("qadamlar: %+v", a)
	}
	if n := reg.NeededPlatform; n.Version != "0.71.0" {
		t.Errorf("min_platform: %+v", n)
	}
	for yml, want := range map[string]string{
		head: "kamida bitta tugma",
		head + "    actions: [{open: Report.X}]\n":                                               "view: setup qadami",
		head + "    actions: [{open: Catalog.Nope}]\n":                                           "topilmadi",
		head + "    report: X\n    actions: [{open: Users}]\n":                                   "report bo'lmaydi",
		"kind: dashboard\nname: Home\nwidgets:\n  - {view: actions, actions: [{open: Users}]}\n": "open \"Users\"",
	} {
		if _, err := dashSchema(t, yml); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v (kutilgan: %s)", yml, err, want)
		}
	}
}
