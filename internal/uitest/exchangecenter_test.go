package uitest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Almaşuv sahifasi: markaz belgisi, uçinçi baza rad etilişi va uçraşgan tahrirlar röyxati (maʼlumotnoma va jadval qismli hujjat).
func TestUI_ExchangeCenter(t *testing.T) {
	a := startAppWith(t, func(schema string) {
		plan := "kind: exchange_plan\nname: Branches\ncontent: [Catalog.Units, Document.Receipt]\n"
		if err := os.WriteFile(filepath.Join(schema, "zz_exchange.yaml"), []byte(plan), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	r := a.seed()
	doc := a.receiptID(r, "5", true)
	a.call("PUT", "/exchange/Branches/self", map[string]any{"code": "HQ"}, nil)
	a.call("PUT", "/exchange/Branches/nodes/B1", map[string]any{"title": "Filial"}, nil)

	p := newPage(t, a.url)
	p.open("/#/exchange")
	p.until("markaz haqida ogohlantiriş", `document.querySelector("#main .exchange-nocenter, main .exchange-nocenter")`)
	addNode := func(code string) {
		p.click("tugun qöşiş", byText("main button", `t("exchange.add_node")`))
		p.fill("tugun kodi", `[...document.querySelectorAll("main .card .card input")][0]`, code)
		p.click("saqlaş", `[...document.querySelectorAll("main .card .card button")].at(-1)`)
	}
	p.expectError("409")
	addNode("B2")
	p.toast("err.exchange_no_center")
	p.click("markaz belgisi", `document.querySelector("main input[name=center]")`)
	p.click("saqlaş", `document.querySelector("main input[name=center]").closest(".actions-bar").querySelector("button")`)
	p.until("belgi saqlandi", `!document.querySelector("main .exchange-nocenter") && document.querySelector("main input[name=center]")?.checked`)
	addNode("B2")
	p.until("uçinçi baza qöşildi", `[...document.querySelectorAll("main table.grid b")].some((e) => e.textContent === "B2")`)

	// Filialning xabari: şu yozuvlar u yerda boşqaça.
	var msg map[string]any
	a.call("GET", "/exchange/Branches/nodes/B1/export", nil, &msg)
	msg["from"], msg["to"], msg["center"], msg["upto"] = "B1", "HQ", false, 1
	var objects []any
	for _, x := range msg["objects"].([]any) {
		o := x.(map[string]any)
		f := o["fields"].(map[string]any)
		switch {
		case o["id"] == doc:
			f["date"] = "2026-01-05T09:00:00Z"
			for _, rows := range o["sections"].(map[string]any) {
				for _, row := range rows.([]any) {
					row.(map[string]any)["quantity"] = "7.000"
				}
			}
		case o["object"] == "Units":
			f["title"] = "filial ölçovi"
		default:
			continue
		}
		o["seq"] = 1
		objects = append(objects, o)
	}
	msg["objects"] = objects
	var res map[string]any
	a.call("POST", "/exchange/Branches/nodes/B1/import", msg, &res)
	if len(objects) != 2 || res["met"] != float64(len(objects)) || res["applied"] != float64(0) {
		t.Fatalf("qabul: %d ta, %v", len(objects), res)
	}

	for _, lang := range []string{"en", "ru", "uz-Cyrl", "uz-Latn"} {
		p.do(`localStorage.setItem("irmoq_lang", ` + js(lang) + `)`)
		p.open("/#/")
		p.open("/#/exchange")
		p.until(lang, `i18n.lang === `+js(lang)+` && document.querySelectorAll("main .exchange-met details").length === `+fmt.Sprint(len(objects)))
		p.do(`document.querySelectorAll("main .exchange-met details").forEach((d) => { d.open = true; })`)
		text := p.str(`document.querySelector("main .exchange-met").innerText`)
		for _, want := range []string{"filial ölçovi", "B1", "HQ"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s: röyxatda %q yöq:\n%s", lang, want, text)
			}
		}
		if qty := p.str(`document.querySelector("main .exchange-met .ver-sec .ver-old").innerText`); !strings.HasPrefix(qty, "7") {
			t.Errorf("%s: jadval qismidagi yengilgan miqdor: %q", lang, qty)
		}
		if strings.Contains(text, "exchange.") || strings.Contains(text, "undefined") || strings.Contains(text, "[object") {
			t.Errorf("%s: matn buzuq:\n%s", lang, text)
		}
		p.screenshot(lang)
	}
	// Sxemadan olib taşlangan maʼlumotnomaning yozuvi sahifani buzmaydi, jadval qatoridagi hujjat havolasi - havola.
	p.do(`(async () => {
		const at = "2026-01-05T09:00:00Z", box = document.createElement("div");
		box.id = "sinov";
		box.append(await metBlock({ met: [{ id: "x", kind: "catalog", object: "Yoq", object_id: "0123456789", kept: "HQ", lost: "B1", at, fields: [{ name: "a", old: "bir", new: "ikki" }], sections: [] }] }, "", () => {}));
		const meta = { fields: [], header: [], sections: [{ name: "S", fields: [{ name: "r", type: "ref", ref_kind: "document", ref_name: "Receipt" }] }] };
		box.append(await versionsBlock("document", meta, [{ version: 1, at, fields: [], sections: [{ name: "S", added: [{ line_no: 1, r: "` + doc + `" }], removed: [], changed: [] }] }]));
		document.body.append(box);
	})()`)
	p.until("qöşimça körinişlar", `document.querySelector("#sinov .ver-add a") && document.querySelector("#sinov .exchange-met .ver-old")`)
	if text := p.str(`document.querySelector("#sinov").textContent`); !strings.Contains(text, "bir") || strings.Contains(text, "[object") {
		t.Errorf("qöşimça körinişlar: %s", text)
	}
	p.do(`document.querySelector("#sinov").remove()`)
	p.click("bittasi körib çiqildi", `document.querySelector("main [data-cmd=met-seen]")`)
	p.until("röyxat qisqardi", `document.querySelectorAll("main .exchange-met details").length === `+fmt.Sprint(len(objects)-1))
	p.click("qolgani körib çiqildi", `document.querySelector("main [data-cmd=met-seen]")`)
	p.until("röyxat böş", `!document.querySelector("main .exchange-met") && document.querySelector("main input[name=center]")`)
}
