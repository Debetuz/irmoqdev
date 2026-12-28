package uitest

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// «Санагача» maydoni va belgini sabab bilan olib taşlaş (0.59).
func TestUI_RepostToAndClear(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		path := filepath.Join(dir, "registers", "stock.yaml")
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(raw, "\nsequence: true\n"...), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	r := a.seed()
	doc := func(name, side, date string) {
		t.Helper()
		id := a.create("/documents/"+name, map[string]any{"header": map[string]any{side: r.partner, "date": date},
			"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": "2", "price": "4000.00"}}}})
		a.call("POST", "/documents/"+name+"/"+id+"/post", map[string]any{}, nil)
	}
	doc("Receipt", "supplier", "2026-01-05T09:00:00Z")
	doc("Sale", "customer", "2026-02-10T09:00:00Z")
	doc("Receipt", "supplier", "2026-01-02T09:00:00Z") // orqa sana: belgi

	p := newPage(t, a.url)
	p.open("/#/repost")
	status := `document.getElementById("repost-status").textContent`
	p.until("belgi", status+` === t("repost.broken", { date: wall("2026-01-02T09:00:00Z") })`)
	p.until("sana qöyildi", `(() => { const e = document.getElementById("repost-to"); if (!e) return false; e.value = "2026-01-31"; return true; })()`)
	p.click("qayta ötkaziş", byText("main button", `t("repost.run")`))
	p.until("yanvar oxirigaça", `document.querySelector("main .alert.info")?.textContent === t("repost.done_to", { n: 2, date: wallDate("2026-01-31") })`)
	p.until("belgi fevralga surildi", status+` === t("repost.broken", { date: wall("2026-02-10T09:00:00Z") })`)
	p.until("keyingi bosiş davom ettiradi", `document.getElementById("repost-to").value === "" && document.querySelector("main input[type=datetime-local]").value.startsWith("2026-02-10T09:00")`)
	p.screenshot("to")

	p.click("olib taşlaş bölimi", `document.querySelector("#repost-clear summary")`)
	p.click("sababsiz", byText("#repost-clear button", `t("repost.clear")`))
	p.until("sabab söraldi", `document.querySelector("main .alert.err")?.textContent.includes(t("repost.clear_why")) && document.activeElement.id === "repost-clear-why"`)
	p.fill("sabab", `document.getElementById("repost-clear-why")`, "Farq qabul qilindi")
	p.click("olib taşlaş", byText("#repost-clear button", `t("repost.clear")`))
	p.until("belgi olindi", status+` === t("repost.ok") && document.getElementById("repost-clear").hidden && document.getElementById("repost-notice").hidden`)
	p.until("izi qoldi", `document.getElementById("repost-cleared").textContent.includes("Farq qabul qilindi")`)
	p.screenshot("cleared")
}

// Töxtagan «Санагача» navbat (0.62): hujjat keyingi oyga köçirilgan. Sahifa sababni sana bilan aytadi (4 tilda), çegara
// maydonda turadi va «Davom etiş» uni uzaytiradi.
func TestUI_RepostExtend(t *testing.T) {
	a := startApp(t)
	r := a.seed()
	doc := func(name, side, date string, post bool) string {
		t.Helper()
		id := a.create("/documents/"+name, map[string]any{"header": map[string]any{side: r.partner, "date": date},
			"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": "2", "price": "4000.00"}}}})
		if post {
			a.call("POST", "/documents/"+name+"/"+id+"/post", map[string]any{}, nil)
		}
		return id
	}
	doc("Receipt", "supplier", "2026-01-05T09:00:00Z", true)
	sale := doc("Sale", "customer", "2026-02-15T09:00:00Z", false)
	queue := fmt.Sprintf(`{"from":"2026-01-01T00:00:00Z","to":"2026-01-31T23:59:59.999999Z","items":[{"doc":"Sale","id":%q,"period":"2026-01-10T09:00:00Z","date":"2026-01-10T09:00:00Z"}]}`, sale)
	if err := a.eng.SetSetting(t.Context(), "repost_queue", queue); err != nil {
		t.Fatal(err)
	}

	p := newPage(t, a.url)
	cont := byText("main button", `t("repost.continue")`)
	to := `document.getElementById("repost-to")`
	p.open("/#/repost")
	p.until("çegara maydonda", cont+` && `+to+`.value === "2026-01-31"`)
	p.click("davom etiş", cont)
	reason := `document.querySelector("#repost-failed .group-reason")?.textContent`
	for lang, want := range map[string]string{
		"uz-Cyrl": "Ҳужжат санаси (15.02.2026) қайта ўтказиш даври тугашидан (31.01.2026) кейин. «Санагача» майдонида кейинроқ кунни кўрсатиб, «Давом этиш»ни босинг",
		"uz-Latn": "Hujjat sanasi (15.02.2026) qayta ötkaziş davri tugaşidan (31.01.2026) keyin. «Sanagaça» maydonida keyinroq kunni körsatib, «Davom etiş»ni bosing",
		"en":      `after the end date of the repost`,
		"ru":      "Дата документа 15.02.2026 позже даты окончания перепроведения (31.01.2026). Укажите в поле «По дату» более поздний день и нажмите «Продолжить»",
	} {
		if err := p.eval(`localStorage.setItem("irmoq_lang", `+js(lang)+`); initI18n().then(() => render())`, nil); err != nil {
			t.Fatal(err)
		}
		p.until("sabab "+lang, `i18n.lang === `+js(lang)+` && `+reason+`?.includes(`+js(want)+`)`)
		p.screenshot("beyond", lang)
	}
	p.until("çegara joyida", to+`.value === "2026-01-31"`)
	if err := p.eval(to+`.value = "2026-02-28"`, nil); err != nil {
		t.Fatal(err)
	}
	p.click("uzaytirib davom etiş", cont)
	p.until("tugadi", `document.querySelector("main .alert.info")?.textContent.includes(wallDate("2026-02-28")) && !document.getElementById("repost-failed")`)
	var d struct {
		Header struct {
			Posted bool   `json:"posted"`
			Date   string `json:"date"`
		} `json:"header"`
	}
	a.call("GET", "/documents/Sale/"+sale, nil, &d)
	if !d.Header.Posted || d.Header.Date != "2026-02-15T09:00:00Z" {
		t.Errorf("hujjat: %+v", d.Header)
	}
}
