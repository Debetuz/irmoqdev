package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// app.yaml `ui:` - rang sxemasi va hujjat tugmalari joyi (2026-12-06).
func TestLoad_AppUI(t *testing.T) {
	load := func(app string) (*SchemaRegistry, error) {
		return LoadFS(fstest.MapFS{"app.yaml": &fstest.MapFile{Data: []byte(app)}}, ".")
	}

	// ui: yo'q - standart (eski sxemalar o'zgarmaydi).
	reg, err := load("kind: app\n")
	if err != nil {
		t.Fatalf("yuklash: %v", err)
	}
	if got := reg.UI(); got != (AppUIDef{Theme: "default", FormActions: "bottom", NumberZeros: "hide", NavStyle: "sidebar", Density: "normal"}) {
		t.Errorf("standart ui = %+v", got)
	}

	// app.yaml umuman yo'q - baribir standart.
	if got := (&SchemaRegistry{}).UI(); got.Theme != "default" || got.FormActions != "bottom" {
		t.Errorf("app.yaml'siz ui = %+v", got)
	}

	for _, th := range AppThemes {
		for _, fa := range AppFormActions {
			reg, err := load("kind: app\nui:\n  theme: " + th + "\n  form_actions: " + fa + "\n")
			if err != nil {
				t.Fatalf("%s/%s: %v", th, fa, err)
			}
			if got := reg.UI(); got.Theme != th || got.FormActions != fa {
				t.Errorf("%s/%s: ui = %+v", th, fa, got)
			}
		}
	}

	// Faqat bittasi berilsa ikkinchisi standart.
	reg, err = load("kind: app\nui: {form_actions: top}\n")
	if err != nil {
		t.Fatalf("yuklash: %v", err)
	}
	if got := reg.UI(); got.Theme != "default" || got.FormActions != "top" {
		t.Errorf("faqat form_actions: %+v", got)
	}

	// Sonlar ko'rinishi (2026-12-07).
	reg, err = load("kind: app\nui: {number_group: apostrophe, number_decimal: dot, number_zeros: show}\n")
	if err != nil {
		t.Fatalf("yuklash: %v", err)
	}
	if got := reg.UI(); got.NumberGroup != "apostrophe" || got.NumberDecimal != "dot" || got.NumberZeros != "show" {
		t.Errorf("sonlar: %+v", got)
	}

	// Menyu uslubi (2026-12-07).
	for _, ns := range AppNavStyles {
		reg, err = load("kind: app\nui: {nav_style: " + ns + "}\n")
		if err != nil {
			t.Fatalf("nav_style %s: %v", ns, err)
		}
		if got := reg.UI(); got.NavStyle != ns || got.Theme != "default" {
			t.Errorf("nav_style %s: %+v", ns, got)
		}
	}

	// Zichlik (2026-12-08).
	for _, d := range AppDensities {
		reg, err = load("kind: app\nui: {density: " + d + "}\n")
		if err != nil {
			t.Fatalf("density %s: %v", d, err)
		}
		if got := reg.UI(); got.Density != d || got.NavStyle != "sidebar" {
			t.Errorf("density %s: %+v", d, got)
		}
	}
}

func TestLoad_AppUI_Errors(t *testing.T) {
	cases := []struct{ app, want string }{
		{"kind: app\nui: {theme: purple}\n", "ui.theme"},
		{"kind: app\nui: {form_actions: left}\n", "ui.form_actions"},
		{"kind: app\nui: {number_group: tab}\n", "ui.number_group"},
		{"kind: app\nui: {number_decimal: space}\n", "ui.number_decimal"},
		{"kind: app\nui: {number_zeros: always}\n", "ui.number_zeros"},
		{"kind: app\nui: {nav_style: tabs}\n", "ui.nav_style"},
		{"kind: app\nui: {density: tight}\n", "ui.density"},
		{"kind: app\nui: {number_group: comma, number_decimal: comma}\n", "bir xil"},
		{"kind: app\nui: {form_action: top}\n", "form_action"}, // noma'lum kalit (qat'iy YAML)
	}
	for _, c := range cases {
		_, err := LoadFS(fstest.MapFS{"app.yaml": &fstest.MapFile{Data: []byte(c.app)}}, ".")
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: xato = %v, %q kutilgan edi", c.app, err, c.want)
		}
	}
}

// app.yaml `onec_sources` (2026-12-06): faqat nom va sinonim; manzil sxemada emas.
func TestLoad_OneCSources(t *testing.T) {
	reg, err := LoadFS(fstest.MapFS{"app.yaml": &fstest.MapFile{Data: []byte("kind: app\nonec_sources:\n  - name: buh\n    synonyms: {ru: \"1С:Бухгалтерия\"}\n  - name: zup\n")}}, ".")
	if err != nil {
		t.Fatal(err)
	}
	if s := reg.OneCSource("BUH"); s == nil || s.Name != "buh" || s.Synonyms["ru"] != "1С:Бухгалтерия" || len(reg.OneCSources()) != 2 {
		t.Errorf("onec_sources = %+v", reg.OneCSources())
	}
	if reg.OneCSource("yoq") != nil || (&SchemaRegistry{}).OneCSource("buh") != nil {
		t.Error("mavjud bo'lmagan ulanish topildi")
	}
	for _, bad := range []string{
		"kind: app\nonec_sources: [{name: \"1buh\"}]\n",
		"kind: app\nonec_sources: [{name: buh}, {name: Buh}]\n",
		"kind: app\nonec_sources: [{name: buh, url: \"http://x\"}]\n", // manzil sxemada emas
	} {
		if _, err := LoadFS(fstest.MapFS{"app.yaml": &fstest.MapFile{Data: []byte(bad)}}, "."); err == nil {
			t.Errorf("xatosiz o'tdi: %q", bad)
		}
	}
}
