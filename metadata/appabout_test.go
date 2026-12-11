package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

const aboutApp = "kind: app\nvendor: FINSOFT XK\nversion: \"1.0.0\"\ncopyright: \"(c) FINSOFT XK, 2026\"\nwebsite: https://example.org\nedition: {ru: \"Стандарт\", en: Standard}\n"

// "Dastur haqida" maydonlari va app_edition almashtirishi (B44).
func TestLoad_AppAbout(t *testing.T) {
	reg, err := LoadFS(fstest.MapFS{"app.yaml": &fstest.MapFile{Data: []byte(aboutApp)}}, ".")
	if err != nil {
		t.Fatalf("yuklash: %v", err)
	}
	a := reg.App
	if a.Vendor != "FINSOFT XK" || a.Version != "1.0.0" || a.Website != "https://example.org" || a.Edition["en"] != "Standard" || a.Copyright == "" {
		t.Errorf("app = %+v", a)
	}

	// app_edition nashr nomi va relizni almashtiradi (fayl nomi/joyi ahamiyatsiz).
	reg, err = LoadFS(fstest.MapFS{
		"app.yaml":         &fstest.MapFile{Data: []byte(aboutApp)},
		"app_edition.yaml": &fstest.MapFile{Data: []byte("kind: app_edition\nedition: {ru: \"Управленческий учет\"}\nversion: \"1.2.3.4\"\n")},
	}, ".")
	if err != nil {
		t.Fatalf("yuklash: %v", err)
	}
	a = reg.App
	if a.Version != "1.2.3.4" || a.Edition["ru"] != "Управленческий учет" || a.Edition["en"] != "" || a.Vendor != "FINSOFT XK" {
		t.Errorf("app_edition qo'llanmadi: %+v", a)
	}

	// Faqat version ko'rsatilsa nashr nomi o'zgarmaydi.
	reg, err = LoadFS(fstest.MapFS{
		"app.yaml":         &fstest.MapFile{Data: []byte(aboutApp)},
		"app_edition.yaml": &fstest.MapFile{Data: []byte("kind: app_edition\nversion: \"2.0\"\n")},
	}, ".")
	if err != nil {
		t.Fatalf("yuklash: %v", err)
	}
	if reg.App.Version != "2.0" || reg.App.Edition["en"] != "Standard" {
		t.Errorf("faqat version: %+v", reg.App)
	}
}

func TestLoad_AppAbout_Errors(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"version harf", map[string]string{"app.yaml": "kind: app\nversion: \"1.x\"\n"}, "noto'g'ri"},
		{"version bitta raqam", map[string]string{"app.yaml": "kind: app\nversion: \"1\"\n"}, "noto'g'ri"},
		{"version 5 qism", map[string]string{"app.yaml": "kind: app\nversion: \"1.2.3.4.5\"\n"}, "noto'g'ri"},
		{"website sxemasiz", map[string]string{"app.yaml": "kind: app\nwebsite: example.org\n"}, "http://"},
		{"edition til belgisi", map[string]string{"app.yaml": "kind: app\nedition: {\"!!\": x}\n"}, "til belgisi"},
		{"edition version noto'g'ri", map[string]string{"app.yaml": "kind: app\n", "e.yaml": "kind: app_edition\nversion: abc\n"}, "noto'g'ri"},
		{"edition bo'sh", map[string]string{"app.yaml": "kind: app\n", "e.yaml": "kind: app_edition\n"}, "edition yoki version"},
		{"edition app'siz", map[string]string{"e.yaml": "kind: app_edition\nversion: \"1.0\"\n"}, "kind: app fayli kerak"},
		{"ikkita edition", map[string]string{"app.yaml": "kind: app\n", "e1.yaml": "kind: app_edition\nversion: \"1.0\"\n", "e2.yaml": "kind: app_edition\nversion: \"1.1\"\n"}, "faqat bitta"},
	}
	for _, c := range cases {
		fs := fstest.MapFS{}
		for n, d := range c.files {
			fs[n] = &fstest.MapFile{Data: []byte(d)}
		}
		if _, err := LoadFS(fs, "."); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %q kutilgandi, olingani %v", c.name, c.want, err)
		}
	}
}

// B44: logo/icon - nisbiy .svg/.png va sxemada mavjud fayl.
func TestApp_LogoIcon(t *testing.T) {
	base := "kind: app\nsynonyms: {ru: \"X\"}\n"
	load := func(extra string, files map[string]string) error {
		fsys := fstest.MapFS{"app.yaml": &fstest.MapFile{Data: []byte(base + extra)}}
		for p, c := range files {
			fsys[p] = &fstest.MapFile{Data: []byte(c)}
		}
		_, err := LoadFS(fsys, ".")
		return err
	}
	if err := load("logo: assets/l.svg\nicon: assets/i.png\n", map[string]string{"assets/l.svg": "<svg/>", "assets/i.png": "x"}); err != nil {
		t.Fatalf("to'g'ri logo: %v", err)
	}
	for extra, want := range map[string]string{
		"logo: assets/yoq.svg\n": "topilmadi",
		"logo: ../l.svg\n":       "nisbiy",
		"logo: assets/l.gif\n":   "nisbiy",
		"icon: /etc/i.png\n":     "nisbiy",
	} {
		if err := load(extra, map[string]string{"assets/l.svg": "<svg/>"}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: xato = %v, kutilgan %q", extra, err, want)
		}
	}
}

// B51b: min_platform - konfiguratsiya yangiroq IRMOQ talab qilsa yuklash rad etiladi; nashr qatlami
// asosnikidan yuqori talabni qo'yishi mumkin.
func TestLoad_MinPlatform(t *testing.T) {
	load := func(files map[string]string) error {
		fs := fstest.MapFS{}
		for k, v := range files {
			fs[k] = &fstest.MapFile{Data: []byte(v)}
		}
		_, err := LoadFS(fs, ".")
		return err
	}
	if err := load(map[string]string{"app.yaml": aboutApp + "min_platform: \"0.1\"\n"}); err != nil {
		t.Fatalf("0.1: %v", err)
	}
	if err := load(map[string]string{"app.yaml": aboutApp + "min_platform: \"99.0\"\n"}); err == nil || !strings.Contains(err.Error(), "IRMOQ 99.0") {
		t.Fatalf("99.0: %v", err)
	}
	if err := load(map[string]string{"app.yaml": aboutApp + "min_platform: \"0.1\"\n", "app_edition.yaml": "kind: app_edition\nmin_platform: \"98.1\"\n"}); err == nil || !strings.Contains(err.Error(), "IRMOQ 98.1") {
		t.Fatalf("nashr qatlami: %v", err)
	}
	if err := load(map[string]string{"app.yaml": aboutApp + "min_platform: \"x\"\n"}); err == nil {
		t.Fatal("noto'g'ri min_platform xato berishi kerak")
	}
}

// `category:` - dastur sohasi (2026-12-12, anonim statistika).
func TestLoad_AppCategory(t *testing.T) {
	reg, err := LoadFS(fstest.MapFS{"app.yaml": &fstest.MapFile{Data: []byte("kind: app\ncategory: kochmas_mulk\n")}}, ".")
	if err != nil || reg.App.Category != "kochmas_mulk" {
		t.Fatalf("category: %v %+v", err, reg)
	}
	for _, bad := range []string{"Savdo", "a", "savdo-1", "сотув"} {
		_, err := LoadFS(fstest.MapFS{"app.yaml": &fstest.MapFile{Data: []byte("kind: app\ncategory: " + bad + "\n")}}, ".")
		if err == nil || !strings.Contains(err.Error(), "category") {
			t.Errorf("%q rad etilishi kerak: %v", bad, err)
		}
	}
}
