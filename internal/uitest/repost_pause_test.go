package uitest

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Qayta ötkaziş ketayotganda (0.59): hamma foydalanuvçi eslatmani sahifani yangilamasdan köradi, guruhlab ötkaziş birinçi
// raddayoq töxtaydi, tugagaç eslatma özi ketadi.
func TestUI_RepostPause(t *testing.T) {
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
	a.receipt(r, "10")
	for range 3 {
		a.create("/documents/Sale", map[string]any{"header": map[string]any{"customer": r.partner},
			"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": "1", "price": "5000.00"}}}})
	}
	at, goOn := make(chan struct{}), make(chan struct{})
	a.srv.RepostPause = func() { close(at); <-goOn }
	resume := func() { goOn <- struct{}{} }

	p := newPage(t, a.url)
	p.expectError("409")
	p.open("/#/document/Sale")
	p.until("röyxat", `document.querySelectorAll("main tbody tr").length === 3`)
	p.until("jonli oqim ulandi", `live.connectedOnce`)
	if err := p.eval(`state.meta.me = { admin: false }`, nil); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		a.call("POST", "/repost", map[string]any{"from": "2020-01-01T00:00:00Z"}, nil)
	}()
	select {
	case <-at:
	case <-time.After(15 * time.Second):
		t.Fatal("qayta ötkaziş boşlanmadi")
	}
	notice := `document.getElementById("repost-notice")`
	p.until("eslatma özi çiqdi", notice+`?.offsetParent && `+notice+`.textContent === t("repost.paused")`)
	p.click("hammasini belgilaş", `document.querySelector("main thead input[type=checkbox]")`)
	p.click("tanlanganlarni ötkaziş", byText("main button", `t("doc.group_post")`))
	p.until("bitta rad, qolganlariga tegilmadi", fmt.Sprintf(`document.querySelectorAll("#group-result .group-failed li").length === 1 &&
	  document.querySelector("#group-result .group-reason").textContent === t("err.repost_running") && document.querySelector("#group-result .group-stopped")?.textContent === t(%q)`, "doc.group_stopped"))
	p.screenshot("paused")
	resume()
	<-done
	p.until("eslatma ketdi", notice+`.hidden`)
	p.until("hammasi belgilangan holda qolgan", `[...document.querySelectorAll("main input[type=checkbox]")].filter((e) => e.closest("table")).every((e) => e.checked)`)
	p.click("tanlanganlarni ötkaziş", byText("main button", `t("doc.group_post")`))
	p.until("tugagaç hammasi ötdi", `!document.getElementById("toast").hidden && document.getElementById("toast").textContent === t("doc.group_ok_post", { n: 3 }) && !document.getElementById("group-result")`)

	p.open("/#/")
	p.open("/#/repost")
	p.until("hammasi belgisi", `document.getElementById("repost-all")?.offsetParent && document.querySelector("main").textContent.includes(t("repost.all_hint"))`)
	p.screenshot("page")
}
