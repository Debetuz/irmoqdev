package uitest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Zaxiradan tiklangan baza (O128): almaşuv sahifasi nima kutilayotganini aytadi, raqami almaşgan hujjat esa sinxronlaş natijasida körinadi.
func TestUI_ExchangeRestored(t *testing.T) {
	a := startAppWith(t, func(schema string) {
		if err := os.WriteFile(filepath.Join(schema, "zz_exchange.yaml"), []byte("kind: exchange_plan\nname: Branches\ncontent: [Document.Sale]\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	a.call("PUT", "/exchange/Branches/self", map[string]any{"code": "B1"}, nil)
	a.call("PUT", "/exchange/Branches/nodes/HQ", map[string]any{"url": "http://127.0.0.1:1"}, nil)
	p := newPage(t, a.url)
	badge := `[...document.querySelectorAll("main td .badge")].find((e) => e.textContent === t("exchange.restored"))`
	p.open("/#/exchange")
	p.until("sahifa", byText("main button", `t("exchange.sync")`)+` && !`+badge)

	// Markaz bu baza bilmaydigan raqamgaça tasdiq olganini aytdi.
	var msg map[string]any
	a.call("GET", "/exchange/Branches/nodes/HQ/export", nil, &msg)
	msg["from"], msg["to"], msg["full"], msg["after"], msg["upto"] = "HQ", "B1", false, 5, 6
	a.call("POST", "/exchange/Branches/nodes/HQ/import", msg, nil)

	// Raqamni qaysi tomon almaştirgan bölsa ham (sinxronlaşni soğ' baza boşlasa tiklangani "sent" javobida aytadi).
	side := func(id, was, now string) []any {
		return []any{map[string]any{"applied": 1, "errors": []any{}, "post_errors": []any{}, "renumbered": []any{map[string]any{"document": "Sale", "id": id, "old": was, "new": now}}}}
	}
	reply := map[string]any{"sent": side("2", "S-000010", "S-000011"), "received": side("1", "S-000007", "S-000009")}
	for _, lang := range []string{"uz-Cyrl", "uz-Latn", "ru", "en"} {
		p.do(`localStorage.setItem("irmoq_lang", ` + js(lang) + `)`)
		p.open("/#/")
		p.open("/#/exchange")
		p.until(lang+": belgi", `i18n.lang === `+js(lang)+` && `+badge+`?.title.includes("HQ")`)
		p.do(`(() => { const real = window.fetch; window.alert = (s) => { window.shown = s; }; window.fetch = async (u, o) => String(u).endsWith("/sync")
		  ? new Response(JSON.stringify(` + js(reply) + `), { status: 200, headers: { "Content-Type": "application/json" } }) : real(u, o); })()`)
		p.click(lang+": sinxronlaş", byText("main button", `t("exchange.sync")`))
		p.until(lang+": natija", `window.shown`)
		if s := p.str(`window.shown`); !strings.Contains(s, "S-000007") || !strings.Contains(s, "S-000009") || !strings.Contains(s, "S-000010") || strings.Contains(s, "exchange.") || strings.Contains(s, "{") {
			t.Errorf("%s: %q", lang, s)
		}
	}
}
