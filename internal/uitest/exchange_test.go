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
		// Oliş ham yiqilgan: ikkalasi ham aytiladi; jadvaldagi saqlangan xato ham tanlangan tilda.
		p.do(`(() => { const real = window.fetch; window.shown = "";
		  window.saved = { last_error: "texnik; HTTP 500", send_error: { code: "exchange_undelivered", error: "texnik", info: {} }, receive_error: { code: "invalid_request", error: "HTTP 500", info: {} } };
		  window.fetch = async (u, o) => {
		  if (String(u).endsWith("/sync")) return new Response(JSON.stringify({ sent: [], received: [], busy: { code: "exchange_undelivered", error: "x", info: {} },
		    receive_error: { code: "exchange_busy", error: "y", info: {} } }), { status: 200, headers: { "Content-Type": "application/json" } });
		  const res = await real(u, o);
		  if (!String(u).endsWith("/api/v1/exchange")) return res;
		  const d = await res.json(); Object.assign(d.plans[0].nodes[0], window.saved);
		  return new Response(JSON.stringify(d), { status: 200, headers: { "Content-Type": "application/json" } }); }; })()`)
		p.click("sinxronlaş", byText("main button:not([disabled])", `t("exchange.sync")`))
		p.until("ikkala xato", `window.shown`)
		wantBoth := p.str(`t("err.exchange_undelivered") + "\n" + t("exchange.receive_failed", { error: t("err.exchange_busy") })`)
		if got := p.str(`window.shown`); got != wantBoth {
			t.Errorf("%s: %q", lang, got)
		}
		// Jadvalda ham: matn tanlangan tilda, texnik xato faqat «Batafsil» ostida.
		p.do(`window.cells = () => [...document.querySelectorAll("main td .err")].map((e) => [e.firstChild.textContent, e.querySelector("details .small")?.textContent].join("|")).join("\n")`)
		p.until("jadvaldagi xato", `window.cells() === [t("err.exchange_undelivered") + "|texnik", t("exchange.receive_failed", { error: t("errmsg.unknown") }) + "|HTTP 500"].join("\n")`)
		// Faqat oliş yiqilgan: yuboriş xatosi deb körsatilmaydi. Sababi yozilmagan eski xato ham xom çiqmaydi.
		p.do(`(() => { const real = window.fetch; window.shown = ""; window.saved = { last_error: "y", receive_error: { code: "exchange_unreachable", error: "y", info: {} } };
		  window.fetch = async (u, o) => String(u).endsWith("/sync") ? new Response(JSON.stringify({ sent: [], received: [{ applied: 0, errors: [], post_errors: [{ document: "Sale", number: "7", error: "davr yopiq" }] }],
		    receive_error: { code: "exchange_busy", error: "y", info: {} } }), { status: 200, headers: { "Content-Type": "application/json" } }) : real(u, o); })()`)
		p.click("sinxronlaş", byText("main button:not([disabled])", `t("exchange.sync")`))
		p.until("faqat oliş xatosi", `window.shown`)
		if got, want := p.str(`window.shown`), p.str(`t("exchange.receive_failed", { error: t("err.exchange_busy") }) + "\n"`); !strings.HasPrefix(got, want) || !strings.Contains(got, "davr yopiq") {
			t.Errorf("%s: %q", lang, got)
		}
		p.until("jadvalda faqat oliş xatosi", `window.cells() === t("exchange.receive_failed", { error: t("err.exchange_unreachable") }) + "|y"`)
		p.do(`window.saved = { last_error: "eski matn" }; render()`)
		p.until("sababsiz eski xato", `window.cells() === t("errmsg.unknown") + "|eski matn"`)
	}
}
