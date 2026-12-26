package uitest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Ketma-ketlik ölçov böyiça (`sequence_by`, 0.59): sahifa nima buzilganini nomi bilan aytadi (texnik nomsiz, 4 tilda) va
// qayta ötkaziş boşqa tovar hujjatlariga tegmaydi.
func TestUI_RepostGroups(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		path := filepath.Join(dir, "registers", "stock.yaml")
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(raw, "\nsequence: true\nsequence_by: [item]\n"...), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	r := a.seed()
	unit := a.create("/catalogs/Units", map[string]any{"title": "kg"})
	other := a.create("/catalogs/Items", map[string]any{"title": "Anor", "unit": unit, "price": "5000.00"})
	doc := func(name, side, item, qty, date string) string {
		t.Helper()
		id := a.create("/documents/"+name, map[string]any{
			"header":   map[string]any{side: r.partner, "date": date},
			"sections": map[string]any{"rows": []any{map[string]any{"item": item, "quantity": qty, "price": "4000.00"}}},
		})
		a.call("POST", "/documents/"+name+"/"+id+"/post", map[string]any{}, nil)
		return id
	}
	for _, item := range []string{r.item, other} {
		doc("Receipt", "supplier", item, "50", "2026-01-02T09:00:00Z")
	}
	mine, theirs := doc("Sale", "customer", r.item, "1", "2026-01-10T09:00:00Z"), doc("Sale", "customer", other, "1", "2026-01-10T09:00:00Z")
	version := func(id string) (v float64) {
		t.Helper()
		var d struct {
			Header map[string]any `json:"header"`
		}
		a.call("GET", "/documents/Sale/"+id, nil, &d)
		v, _ = d.Header["version"].(float64)
		return v
	}
	doc("Sale", "customer", r.item, "2", "2026-01-05T09:00:00Z")
	was, wasOther := version(mine), version(theirs)

	p := newPage(t, a.url)
	p.open("/#/repost")
	groups := `document.getElementById("repost-groups")`
	p.until("sahifa", `document.querySelectorAll("#repost-groups li").length === 1`)
	for _, lang := range []string{"uz-Cyrl", "uz-Latn", "en", "ru"} {
		if err := p.eval(`localStorage.setItem("irmoq_lang", `+js(lang)+`); initI18n().then(() => render())`, nil); err != nil {
			t.Fatal(err)
		}
		p.until("guruh nomi "+lang, `i18n.lang === `+js(lang)+` && document.querySelectorAll("#repost-groups li").length === 1 && `+groups+`.textContent.includes(t("repost.groups_hint"))`)
		if got := p.str(groups + `.querySelector("li").textContent`); !strings.HasSuffix(got, ": Olma") || strings.Contains(got, r.item) {
			t.Errorf("%s: guruh = %q", lang, got)
		}
		p.screenshot("page", lang)
	}
	p.click("qayta ötkaziş", byText("main button", `t("repost.run")`))
	p.until("tugadi", `document.getElementById("repost-status").textContent === t("repost.ok")`)
	if version(mine) == was {
		t.Error("Olma sotuvi qayta ötkazilmadi")
	}
	if got := version(theirs); got != wasOther {
		t.Errorf("Anor sotuviga tegildi: %v -> %v", wasOther, got)
	}
}
