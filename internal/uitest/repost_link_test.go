package uitest

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Oy yopiş "ketma-ketlik buzilgan" deb rad etilsa: administratorga qayta ötkaziş sahifasi havolasi, sana töldirilgan (0.59).
func TestUI_MonthEndRepostLink(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		path := filepath.Join(dir, "registers", "stock.yaml")
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for name, text := range map[string]string{
			path: string(raw) + "\nsequence: true\n",
			filepath.Join(dir, "documents", "monthend.yaml"): "kind: document\nname: MonthEnd\nsynonyms: {ru: \"Закрытие месяца\", uz-Cyrl: \"Ой ёпиш\", uz-Latn: \"Oy yopiş\", en: \"Month end\"}\n" +
				"closes_period: true\nheader:\n  - {name: note, type: string, length: 50, optional: true}\n",
		} {
			if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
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
	doc("Receipt", "supplier", "2026-01-02T09:00:00Z")
	end := a.create("/documents/MonthEnd", map[string]any{"header": map[string]any{"date": "2026-01-31T23:59:00Z"}})

	p := newPage(t, a.url)
	p.expectError("409")
	p.open("/#/document/MonthEnd/" + end)
	link := `document.querySelector("main .alert.err a.err-action")`
	p.click("ötkaziş", cmd("post"))
	p.until("sabab va havola", fmt.Sprintf(`%s?.textContent === t("nav.repost") && document.querySelector("main .alert.err .err-text").textContent.includes(wall("2026-01-02T09:00:00Z"))`, link))
	p.screenshot("link")
	p.click("qayta ötkazişga", link)
	p.until("sanalar tayyor", `document.getElementById("repost-to")?.value === "2026-01-31" && document.querySelector("main input[type=datetime-local]").value.startsWith("2026-01-02T09:00")`)
	p.click("qayta ötkaziş", byText("main button", `t("repost.run")`))
	p.until("tayyor", `document.querySelector("main .alert.info")`)
	p.open("/#/")
	p.open("/#/document/MonthEnd/" + end)
	p.click("yana ötkaziş", cmd("post"))
	p.until("oy yopildi", `document.querySelector('main [data-cmd="unpost"]')`)

	// Administrator bölmagan foydalanuvçiga havola yöq, kimga murojaat qiliş aytiladi.
	p.until("oddiy foydalanuvçi", `(async () => { const me = state.meta.me; state.meta.me = { admin: false };
	  const e = await apiError({ code: "sequence_broken", error: "x", info: { sequence_from: "2026-01-02T09:00:00Z", sequence_to: "2026-01-31" } }, 409); const box = errorBox(e); state.meta.me = me;
	  return !box.querySelector("a") && box.textContent.includes(t("errmsg.ask_admin")); })()`)
}
