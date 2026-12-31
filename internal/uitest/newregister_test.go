package uitest

import (
	"os"
	"path/filepath"
	"testing"
)

// Jamğariş registrlari guruhida öng tugma: «+ New register» nom söraydi, faylni yozadi va muharrirda oçadi.
func TestUI_ConfiguratorNewRegister(t *testing.T) {
	a := startApp(t)
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("til", `(i18n.lang === "en" || (localStorage.setItem("irmoq_lang", "en"), location.reload(), false))`)
	p.until("daraxt yuklandi", `document.querySelectorAll("#tree .tl").length > 5`)
	p.until("öng tugma", `(() => {
		const e = [...document.querySelectorAll("#tree .tl")].find((e) => e.textContent === "Accumulation registers");
		if (!e) return false;
		window.prompt = () => "ZzStock";
		e.dispatchEvent(new MouseEvent("contextmenu", {bubbles: true, cancelable: true, clientX: 120, clientY: 300}));
		return true;
	})()`)
	p.click("menyu bandi", `[...document.querySelectorAll(".mi")].find((e) => e.offsetParent && e.textContent === "+ New register")`)
	p.until("fayl muharrirda", `editor && editor.getModel() && editor.getModel().getValue().includes("name: ZzStock")`)
	p.until("daraxtda", `[...document.querySelectorAll("#tree .tc")].length > 0 && state.tree && JSON.stringify(state.tree).includes("ZzStock")`)
	if _, err := os.Stat(filepath.Join(a.schema, "registers", "ZzStock.yaml")); err != nil {
		t.Error(err)
	}
}
