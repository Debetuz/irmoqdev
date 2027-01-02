package uitest

import (
	"testing"
	"time"
)

// 1C tugmalari faqat ulaniş sozlangan bazada (O196): ilgari "Из 1С: ..." hamma bazada, 1C yöq joyda ham turardi.
func TestUI_OneCButtonsHiddenUntilConnected(t *testing.T) {
	a := startSavdo(t)
	p := savdoPage(t, a)
	buttons := `[...document.querySelectorAll("main button")].filter((b) => /1[CС]/.test(b.textContent)).map((b) => b.textContent.trim()).join("|")`
	list := func(path, want string) {
		t.Helper()
		p.open(path)
		p.until("röyxat "+path, `document.querySelector("main .page-head, main h1") && !document.querySelector("main .loading")`)
		time.Sleep(200 * time.Millisecond)
		if got := p.str(buttons); got != want {
			t.Errorf("%s: 1C tugmalari %q, kutilgan %q", path, got, want)
		}
	}
	list("/#/document/Sale", "")
	list("/#/catalog/Counterparties", "")

	// Administrator ulanişni sozladi: sahifani yangilamasdan tugmalar çiqadi.
	p.open("/#/onec")
	p.fill("manzil", `document.querySelector("main input[type=text]")`, "http://127.0.0.1:9/Buh")
	p.click("saqlaş", byText("main button", `t("common.save")`))
	p.toast("common.saved")
	list("/#/document/Sale", p.str(`t("onec.fill_short") + "|" + t("onec.sync_button")`))
	list("/#/catalog/Counterparties", p.str(`t("onec.sync_button")`))
}
