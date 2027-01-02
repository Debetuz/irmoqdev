package uitest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Tugunning avtomatik sinxronlaş jadvali: daqiqa, soat, har kuni, oçilganda; saqlangani qayta oçilganda öz birligida körinadi.
func TestUI_ExchangeAuto(t *testing.T) {
	a := startAppWith(t, func(schema string) {
		if err := os.WriteFile(filepath.Join(schema, "zz_exchange.yaml"), []byte("kind: exchange_plan\nname: Branches\ncontent: [Document.Sale]\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	a.call("PUT", "/exchange/Branches/self", map[string]any{"code": "B1"}, nil)
	a.call("PUT", "/exchange/Branches/nodes/HQ", map[string]any{"url": "http://127.0.0.1:1"}, nil)
	saved := func() string {
		var out struct {
			Plans []struct {
				Nodes []struct {
					Auto *struct {
						Every   int      `json:"every"`
						Times   []string `json:"times"`
						OnStart bool     `json:"on_start"`
					} `json:"auto"`
				} `json:"nodes"`
			} `json:"plans"`
		}
		a.call("GET", "/exchange", nil, &out)
		x := out.Plans[0].Nodes[0].Auto
		if x == nil {
			return "-"
		}
		s := strings.Join(x.Times, ",")
		if x.Every > 0 {
			s = strings.TrimSpace(strings.Repeat("|", x.Every/60) + strings.Repeat(".", x.Every%60))
		}
		if x.OnStart {
			s += "+"
		}
		return s
	}
	p := newPage(t, a.url)
	p.open("/#/exchange")
	part := func(name string) string { return `document.querySelector('.sync-auto [data-auto="` + name + `"]')` }
	edit := func() {
		t.Helper()
		p.click("tahrirlaş", byText("main td button", `t("users.edit")`))
		p.until("jadval maydonlari", part("mode"))
	}
	choose := func(name, v string) {
		t.Helper()
		p.do(`(() => { const e = ` + part(name) + `; e.value = ` + js(v) + `; e.dispatchEvent(new Event("change", { bubbles: true })); })()`)
	}
	save := func(what, want, text string) {
		t.Helper()
		p.click("saqlaş", byText("main .card .card button", `t("common.save")`))
		p.until(what+": dialog yopildi", `!document.querySelector(".sync-auto") && document.querySelector("main .sync-when")`)
		if got := saved(); got != want {
			t.Errorf("%s: saqlangani %q, kutilgan %q", what, got, want)
		}
		if got := p.str(`document.querySelector("main .sync-when").textContent`); !strings.HasPrefix(got, p.str(text)) {
			t.Errorf("%s: jadvalda %q", what, got)
		}
	}
	p.until("standart: faqat tugma", `document.querySelector("main .sync-when")?.textContent === t("exchange.auto_manual")`)

	edit()
	if p.str(`String(document.querySelector(".auto-every").hidden && document.querySelector(".auto-daily").hidden)`) != "true" {
		t.Error("tanlanmagan jadval maydonlari körinib turibdi")
	}
	choose("mode", "every")
	choose("n", "0")
	p.click("saqlaş", byText("main .card .card button", `t("common.save")`))
	p.toast("exchange.auto_bad_every")
	choose("n", "20")
	save("20 daqiqa", strings.Repeat(".", 20), `t("exchange.auto_every_min", { n: 20 })`)

	edit()
	choose("n", "10")
	choose("unit", "60")
	p.do(part("start") + `.checked = true`)
	save("10 soat", strings.Repeat("|", 10)+"+", `t("exchange.auto_every_hour", { n: 10 }) + "; " + t("exchange.auto_start")`)
	edit()
	if got := p.str(part("n") + `.value + "/" + ` + part("unit") + `.value + "/" + ` + part("start") + `.checked`); got != "10/60/true" {
		t.Errorf("qayta oçilganda: %q", got)
	}
	choose("mode", "daily")
	p.click("vaqt qöşiş", part("add"))
	p.do(`document.querySelectorAll('.sync-auto [data-auto="time"]')[1].value = "18:30"`)
	p.do(part("start") + `.checked = false`)
	save("har kuni", "09:00,18:30", `t("exchange.auto_daily_at", { times: "09:00, 18:30" })`)
	edit()
	choose("mode", "manual")
	save("faqat tugma", "-", `t("exchange.auto_manual")`)
}
