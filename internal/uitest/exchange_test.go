package uitest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Sinxronlaş natijasi: band hujjat ham, ötmagan hujjatlar ham, narigi baza qabul qilmagani ham körinadi.
func TestUI_ExchangeSyncBusy(t *testing.T) {
	a := startAppWith(t, func(schema string) {
		if err := os.WriteFile(filepath.Join(schema, "zz_exchange.yaml"), []byte("kind: exchange_plan\nname: Branches\ncontent: [Document.Sale]\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	a.call("PUT", "/exchange/Branches/self", map[string]any{"code": "B1"}, nil)
	a.call("PUT", "/exchange/Branches/nodes/HQ", map[string]any{"url": "http://127.0.0.1:1"}, nil)
	p := newPage(t, a.url)
	reply := map[string]any{"sent": []any{},
		"received": []any{map[string]any{"applied": 1, "errors": []any{}, "post_errors": []any{map[string]any{"document": "Sale", "number": "7", "error": "davr yopiq"}}}},
		"busy":     map[string]any{"code": "exchange_busy", "error": "x", "info": map[string]any{"document": map[string]any{"name": "Sale", "id": "1", "number": "5"}}}}
	for _, lang := range []string{"uz-Cyrl", "uz-Latn", "ru", "en"} {
		p.open("/#/exchange")
		p.do(`localStorage.setItem("irmoq_lang", ` + js(lang) + `)`)
		p.open("/#/")
		p.open("/#/exchange")
		p.until("til "+lang, `i18n.lang === `+js(lang))
		p.do(`(() => { const real = window.fetch; window.alert = (s) => { window.shown = s; }; window.fetch = async (u, o) => String(u).endsWith("/sync")
		  ? new Response(JSON.stringify(` + js(reply) + `), { status: 200, headers: { "Content-Type": "application/json" } }) : real(u, o); })()`)
		p.click("sinxronlaş", byText("main button", `t("exchange.sync")`))
		p.until("natija", `window.shown`)
		lines := strings.Split(p.str(`window.shown`), "\n")
		want := p.str(`t("errmsg.exchange_busy", { doc: docRefText({ name: "Sale", id: "1", number: "5" }) })`)
		if len(lines) != 2 || lines[0] != want || !strings.Contains(lines[0], "5") || !strings.Contains(lines[1], "7: davr yopiq") {
			t.Errorf("%s: %q", lang, lines)
		}
		p.do(`(() => { const real = window.fetch; window.shown = ""; window.fetch = async (u, o) => String(u).endsWith("/sync")
		  ? new Response(JSON.stringify({ sent: [], received: [], busy: { code: "exchange_undelivered", error: "x", info: {} } }), { status: 200, headers: { "Content-Type": "application/json" } }) : real(u, o); })()`)
		p.click("sinxronlaş", byText("main button:not([disabled])", `t("exchange.sync")`))
		p.until("qabul qilinmadi", `window.shown`)
		if got := p.str(`window.shown`); got != p.str(`t("err.exchange_undelivered")`) || strings.HasPrefix(got, "err.") {
			t.Errorf("%s: %q", lang, got)
		}
	}
}
