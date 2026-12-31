package uitest

import "testing"

// Radio tugma öz yozuvi yonida turadi (2026-12-31): umumiy `input { width: 100% }` tugmani kengaytirib, "Örtaça narx"
// kabi ikki sözli yozuvni uzoqqa surar va ikki qatorga bölardi.
func TestUI_RadioNextToItsLabel(t *testing.T) {
	a := visApp(t)
	a.seed()
	p := newPage(t, a.url)
	p.open("/#/document/VisLayout/new")
	p.until("forma", `!!document.querySelector("main select[name=op], main select")`)
	p.eval(`(() => { const s = [...document.querySelectorAll("main select")].find((e) => [...e.options].some((o) => o.value === "b")); s.value = "b"; s.dispatchEvent(new Event("change", { bubbles: true })); })()`, nil)
	p.until("radio körindi", `[...document.querySelectorAll("main .field-radio input[type=radio]")].filter((e) => e.offsetParent).length >= 2`)
	p.screenshot("radio")
	if n := p.str(`String([...document.querySelectorAll("main .field-radio input[type=radio]")].filter((e) => e.offsetParent && e.parentElement.textContent.trim().includes(" ")).length)`); n != "1" {
		t.Fatalf("ikki sözli yozuvli radio: %s ta, kutilgan 1", n)
	}
	if bad := p.str(`[...document.querySelectorAll("main .field-radio input[type=radio]")].map((e) => Math.round(e.getBoundingClientRect().width)).filter((w) => w > 20).join(",")`); bad != "" {
		t.Errorf("radio tugma kengligi %s px: yozuvidan uzoqlaşgan", bad)
	}
}
