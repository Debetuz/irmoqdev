package uitest

import (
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
