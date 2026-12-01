package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

func loadHS(t *testing.T, files map[string]string) (*SchemaRegistry, error) {
	t.Helper()
	fs := fstest.MapFS{}
	for k, v := range files {
		fs[k] = &fstest.MapFile{Data: []byte(v)}
	}
	return LoadFS(fs, ".")
}

const hsCatalog = "kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n"

func TestLoad_HTTPService(t *testing.T) {
	reg, err := loadHS(t, map[string]string{
		"catalogs/items.yaml": hsCatalog,
		"http_services/shop.yaml": `name: Shop
handlers:
  - {method: get, path: "/orders/{id}/", script_inline: "respond(200)"}
  - {method: GET, path: orders/new, script_inline: "respond(201)"}
  - {method: POST, path: orders, script_inline: "respond(201)"}
  - {method: GET, path: "", script_inline: "respond(200)"}
`,
		"roles/bot.yaml": "kind: role\nname: Bot\npermissions:\n  http_services: {Shop: [run]}\n",
	})
	if err != nil {
		t.Fatal(err)
	}
	h := reg.HTTPServices["Shop"]
	if h == nil || len(h.Handlers) != 4 || h.Handlers[0].Method != "GET" || h.Handlers[0].Path != "orders/{id}" {
		t.Fatalf("parse: %+v", h)
	}
	if !reg.Roles["Bot"].Can(PermHTTPServices, "Shop", ActionRun) {
		t.Error("rol ruxsati yo'q")
	}
	cases := []struct {
		m, p, want string
		params     string
		mismatch   bool
	}{
		{"GET", "orders/42", "orders/{id}", "id=42", false},
		{"GET", "orders/new", "orders/new", "", false}, // aniq bo'lak parametrdan ustun
		{"POST", "orders", "orders", "", false},
		{"GET", "", "", "", false},
		{"DELETE", "orders", "", "", true},
		{"GET", "orders/1/x", "", "", false},
	}
	for _, c := range cases {
		hd, ps, mm := h.Match(c.m, c.p)
		got := ""
		if hd != nil {
			got = hd.Path
		}
		if c.want == "" && c.m == "GET" && c.p == "" {
			if hd == nil {
				t.Errorf("%s /%s: ildiz topilmadi", c.m, c.p)
			}
			continue
		}
		if got != c.want || mm != c.mismatch {
			t.Errorf("%s /%s: %q mismatch=%v, kutilgan %q %v", c.m, c.p, got, mm, c.want, c.mismatch)
		}
		if c.params == "id=42" && ps["id"] != "42" {
			t.Errorf("params = %v", ps)
		}
	}
}

func TestLoad_HTTPService_Errors(t *testing.T) {
	for name, tc := range map[string]struct{ yaml, want string }{
		"no handlers": {"name: S\nhandlers: []\n", "kamida bitta"},
		"bad method":  {"name: S\nhandlers:\n  - {method: PATCH, path: a, script_inline: x}\n", "metod"},
		"bad segment": {"name: S\nhandlers:\n  - {method: GET, path: \"a b\", script_inline: x}\n", "yo'l bo'lagi"},
		"dup param":   {"name: S\nhandlers:\n  - {method: GET, path: \"{a}/{a}\", script_inline: x}\n", "takrorlangan"},
		"dup route":   {"name: S\nhandlers:\n  - {method: GET, path: \"o/{a}\", script_inline: x}\n  - {method: GET, path: \"o/{b}\", script_inline: y}\n", "takrorlangan"},
		"no script":   {"name: S\nhandlers:\n  - {method: GET, path: a}\n", "majburiy"},
		"both script": {"name: S\nhandlers:\n  - {method: GET, path: a, script: a.tengo, script_inline: x}\n", "birga"},
	} {
		_, err := loadHS(t, map[string]string{"catalogs/items.yaml": hsCatalog, "http_services/s.yaml": tc.yaml})
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v (kutilgan %q)", name, err, tc.want)
		}
	}
	// Rolda noma'lum servis.
	_, err := loadHS(t, map[string]string{"catalogs/items.yaml": hsCatalog, "roles/r.yaml": "kind: role\nname: R\npermissions:\n  http_services: {Nope: [run]}\n"})
	if err == nil {
		t.Error("noma'lum servis rolda qabul qilindi")
	}
}

// O5 (2026-12-01): tabel qismi nomi skript global'ini bekitmasin.
func TestLoad_SectionNameShadowsGlobal(t *testing.T) {
	_, err := loadHS(t, map[string]string{
		"catalogs/items.yaml": hsCatalog,
		"documents/d.yaml":    "kind: document\nname: D\nheader:\n  - {name: note, type: string, length: 10}\ntabular_sections:\n  period:\n    - {name: q, type: string, length: 10}\n",
	})
	if err == nil || !strings.Contains(err.Error(), "skript global") {
		t.Fatalf("kutilgan xato: %v", err)
	}
}
