package uitest

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const richForm = `print_forms:
  - name: Rich
    title: Boy maket
    layout:
      columns: [15, 95, 40, 40]
      areas:
        - name: head
          rows:
            - cells: [{text: "Hisob {note}", span: 4, bold: true, size: 14, align: center}]
        - name: cap
          rows:
            - cells: [{text: "№", border: all, fill: "#eeeeee"}, {text: "Nomi", border: all, fill: "#eeeeee", bold: true}, {text: "Miqdor", span: 2, border: all, align: center}]
            - cells: [{text: "", border: all}, {text: "", border: all}, {text: "dona", border: all}, {text: "jami", border: all}]
        - name: row
          each: goods
          rows:
            - cells: [{text: "{n}", border: all}, {text: "Uzun nomli tovar, u ikki qatorga siğadi va kataklar balandligi özgaradi - {n}", border: all}, {text: "{quantity}", border: all, align: right}, {text: "", border: all}]
        - name: total
          rows:
            - cells: [{text: "Jami", span: 2, bold: true}, {text: "{sum:goods.quantity}", span: 2, bold: true, align: right}]
`

var pdfPageRe = regexp.MustCompile(`/Type\s*/Page[^s]`)

// O108: muharrirda rasm, pastga birlaştiriş va takrorlanadigan şapka; brauzer va PDF sahifalari bir xil.
func TestUI_PrintSheet(t *testing.T) {
	a := errAppWith(t, nil)
	file := filepath.Join(a.schema, "documents", "opened.yaml")
	if err := os.WriteFile(file, []byte(openedDoc+richForm), 0o644); err != nil {
		t.Fatal(err)
	}
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
	var goods []map[string]any
	for i := 0; i < 70; i++ {
		goods = append(goods, map[string]any{"quantity": "1.500"})
	}
	var doc struct{ ID string }
	a.call("POST", "/documents/Opened", map[string]any{"header": map[string]any{"note": "yanvar"}, "sections": map[string]any{"goods": goods}}, &doc)

	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("daraxt yuklandi", `document.querySelectorAll("#tree .tl").length > 5 && !!state.meta`)
	p.do(`openObject("document", "Opened", "templates", "Rich")`)
	const areas = `document.querySelectorAll(".lay-area")`
	cell := func(area, row, col string) string {
		return areas + `[` + area + `].querySelectorAll("tr")[` + row + `].cells[` + col + `]`
	}
	btn := func(id string) string { return `document.querySelector('[data-lay="` + id + `"]')` }
	const model = `ow.edit.print_forms[0].layout.areas`

	// № va Nomi - ikki qatorli.
	p.click("№", cell("1", "0", "0"))
	p.click("pastga birlaştiriş", btn("down"))
	p.until("№ ikki qator", cell("1", "0", "0")+`.rowSpan === 2 && `+cell("1", "1", "0")+`.cellIndex === 0 && `+model+`[1].rows[1].cells.length === 3`)
	p.click("Nomi", cell("1", "0", "1"))
	p.click("pastga birlaştiriş", btn("down"))
	p.until("Nomi ikki qator", model+`[1].rows[1].cells.length === 2 && `+btn("down")+`.disabled && !`+btn("up")+`.disabled`)
	// Ajratiş va qaytariş: katak öz ustuniga qaytadi.
	p.click("ajratiş", btn("up"))
	p.until("ajraldi", model+`[1].rows[1].cells.length === 3 && !`+model+`[1].rows[0].cells[1].rowspan`)
	p.click("yana birlaştiriş", btn("down"))
	p.until("birlaşdi", model+`[1].rows[1].cells.length === 2`)
	p.click("şapka", `[...`+areas+`][1].querySelector('[data-lay="repeat"]')`)
	p.until("takrorlanadi", model+`[1].repeat === true && [...`+areas+`][2].querySelector('[data-lay="repeat"]').disabled`)

	// Rasm fayli yuklanadi va katakka qöyiladi.
	p.do(`(async () => { const c = document.createElement("canvas"); c.width = 300; c.height = 90; const g = c.getContext("2d"); g.fillStyle = "#1a7f37"; g.fillRect(0, 0, 300, 90); g.fillStyle = "#fff"; g.font = "60px sans-serif"; g.fillText("LOGO", 60, 66);
		const b = await new Promise((r) => c.toBlob(r)); window.asset = await uploadAsset(new File([b], "Bizning logo.png")); })()`)
	p.until("fayl yuklandi", `window.asset === "templates/Bizning_logo.png"`)
	p.click("sarlavha", cell("0", "0", "0"))
	p.fill("rasm", btn("image"), "templates/Bizning_logo.png")
	p.do(btn("image") + `.dispatchEvent(new Event("change"))`)
	p.until("rasm katakda", cell("0", "0", "0")+`.textContent.includes("Bizning_logo.png") && !`+model+`[0].rows[0].cells[0].text`)
	p.screenshot("editor")

	// Saqlanmagan maket körinişda.
	p.click("köriş", `document.querySelector('[data-pv="toggle"]')`)
	p.until("körinişda", `document.querySelector(".pf-frame")?.contentDocument?.querySelectorAll(".print-sheet-page .ps-img").length === 1`)
	p.click("saqlaş", `document.querySelector(".ow-save")`)
	p.until("saqlandi", `!ow.mainDirty && document.querySelector(".ow-save")?.disabled`)
	yaml, _ := os.ReadFile(file)
	for _, want := range []string{"repeat: true", "rowspan: 2", "image: templates/Bizning_logo.png"} {
		if !strings.Contains(string(yaml), want) {
			t.Errorf("faylda %q yöq:\n%s", want, yaml)
		}
	}
	a.call("POST", "/configurator/reload", map[string]any{}, nil)

	p.open("/#/print/Opened/" + doc.ID + "/Rich")
	p.until("varaq", `document.querySelectorAll(".print-sheet-page").length > 1 && document.fonts.status === "loaded"`)
	var pages int
	if err := p.eval(`document.querySelectorAll(".print-sheet-page").length`, &pages); err != nil {
		t.Fatal(err)
	}
	// Har sahifada şapka bor, hamma qator joyida, mazmun sahifadan çiqmaydi va matn katakdan oşmaydi.
	if got := p.str(`(() => {
		const bad = [], n = [];
		document.querySelectorAll(".print-sheet-page").forEach((pg, i) => {
			const box = pg.getBoundingClientRect(), t = [...pg.querySelectorAll(".ps-text")];
			if (!t.some((e) => e.textContent === "Nomi")) bad.push("şapkasiz " + (i + 1));
			for (const e of t) {
				const b = e.getBoundingClientRect();
				if (b.bottom > box.bottom - 30 || b.right > box.right - 30) bad.push("çegara: " + e.textContent);
				if (e.scrollHeight > e.clientHeight + 1 || e.scrollWidth > e.clientWidth + 1) bad.push("siğmadi: " + e.textContent + " " + [e.scrollWidth, e.clientWidth, e.scrollHeight, e.clientHeight]);
				if (/^\d+$/.test(e.textContent)) n.push(+e.textContent);
			}
		});
		if (n.length !== 70 || n.some((x, i) => x !== i + 1)) bad.push("qatorlar: " + n);
		return bad.slice(0, 5).join("; ");
	})()`); got != "" {
		t.Error(got)
	}
	p.screenshot("sheet")
	browser := p.pdf()
	resp, err := http.Get(a.url + "/api/v1/documents/Opened/" + doc.ID + "/print.pdf?form=Rich&lang=uz-Latn")
	if err != nil {
		t.Fatal(err)
	}
	server, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if dir := os.Getenv("IRMOQ_UITEST_ARTIFACTS"); dir != "" {
		_ = os.WriteFile(filepath.Join(dir, "browser.pdf"), browser, 0o644)
		_ = os.WriteFile(filepath.Join(dir, "server.pdf"), server, 0o644)
	}
	b, s := len(pdfPageRe.FindAll(browser, -1)), bytes.Count(server, []byte("/Type /Page\n"))
	if b != pages || s != pages {
		t.Errorf("sahifalar: ekran %d, brauzer çop etişi %d, PDF %d", pages, b, s)
	}
}
