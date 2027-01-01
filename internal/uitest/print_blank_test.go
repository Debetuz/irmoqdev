package uitest

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"archive/zip"
	"bytes"
)

// uiBlank - kiçik Excel blank: birlaşgan sarlavha, çegarali jadval qatori, jami va köçmaydigan formula.
func uiBlank(t *testing.T) []byte {
	t.Helper()
	cell := func(ref, style, text string) string {
		return `<c r="` + ref + `" s="` + style + `" t="inlineStr"><is><t>` + text + `</t></is></c>`
	}
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for name, body := range map[string]string{
		"[Content_Types].xml": `<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/></Types>`,
		"xl/workbook.xml":     `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"/>`,
		"xl/styles.xml": `<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><fonts><font><sz val="11"/></font><font><b/><sz val="16"/></font></fonts><fills><fill/></fills>
<borders><border/><border><left style="thin"/><right style="thin"/><top style="thin"/><bottom style="thin"/></border></borders><cellXfs><xf/><xf fontId="1"><alignment horizontal="center"/></xf><xf borderId="1"/></cellXfs></styleSheet>`,
		"xl/worksheets/sheet1.xml": `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><cols><col min="1" max="1" width="6"/><col min="2" max="2" width="40"/><col min="3" max="3" width="14"/></cols><sheetData>
<row r="1">` + cell("A1", "1", "Hisob: {note}") + `</row><row r="2">` + cell("A2", "2", "№") + cell("B2", "2", "Nomi") + cell("C2", "2", "Miqdor") + `</row>
<row r="3">` + cell("A3", "2", "{goods.#}") + cell("B3", "2", "Tovar") + cell("C3", "2", "{goods.quantity}") + `</row>
<row r="4">` + cell("A4", "0", "Jami") + `<c r="B4"><f>SUM(C3:C3)</f><v>1</v></c>` + cell("C4", "0", "{sum:goods.quantity}") + `</row></sheetData><mergeCells><mergeCell ref="A1:C1"/></mergeCells></worksheet>`,
	} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprint(w, body)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// O109: Excel blank Konfiguratordan yuklanadi, undan maket yasaladi, blank va uning şakli qoladi; köçmagani röyxatda.
func TestUI_PrintBlank(t *testing.T) {
	a := errAppWith(t, nil)
	file := filepath.Join(a.schema, "documents", "opened.yaml")
	if err := os.WriteFile(file, []byte(openedDoc+"print_forms:\n  - {name: Bill, title: Hisob, fields: [note]}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
	a.call("POST", "/documents/Opened", map[string]any{"header": map[string]any{"note": "yanvar"}, "sections": map[string]any{"goods": []map[string]any{{"quantity": "1.500"}, {"quantity": "2"}}}}, nil)

	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("daraxt yuklandi", `document.querySelectorAll("#tree .tl").length > 5 && !!state.meta`)
	p.do(`openObject("document", "Opened", "templates", "Bill")`)
	p.until("şakl", `document.querySelector('[data-pf-kind] option[value="excel"]')`)
	p.do(fmt.Sprintf(`ow.loadXlsx(new File([Uint8Array.from(atob(%q), (c) => c.charCodeAt(0))], "Hisob blanki.xlsx"))`, base64.StdEncoding.EncodeToString(uiBlank(t))))
	p.until("blank ulandi", `ow.edit.print_forms[0].template === "templates/Hisob_blanki.xlsx" && !ow.edit.print_forms[0].fields && document.querySelector("[data-pf-kind]").value === "excel"`)
	// Maket kelgunça yaroqsiz fayl tanlandi: u rad etiladi, amaldagi blankning maketi esa qöşiladi.
	p.expectError("400")
	p.do(`(() => { window.real = window.fetch; window.fetch = async (u, o) => { const r = await real(u, o);
	  if (String(u).includes("/print-layout/")) await new Promise((go) => { window.held = go; }); return r; }; })()`)
	p.click("maket yasaş", `document.querySelector('[data-pf-xlsx="layout"]')`)
	p.until("javob uşlandi", `!!window.held`)
	p.do(`ow.loadXlsx(new File(["buzuq"], "buzuq.xlsx"))`)
	p.do(`window.fetch = real, held()`)
	p.until("maket", `document.querySelectorAll(".lay-area").length === 3 && ow.edit.print_forms.length === 2 && ow.edit.print_forms[1].name === "BillLayout"`)
	if got := p.str(`document.querySelector('[data-pf-xlsx="notes"]').textContent`); !strings.Contains(got, "B4 =SUM(C3:C3)") || strings.Contains(got, "cfg.") {
		t.Errorf("köçmaganlar: %q", got)
	}
	p.click("köriş", `document.querySelector('[data-pv="toggle"]')`)
	p.until("körinişda", `(document.querySelector(".pf-frame")?.contentDocument?.querySelector(".print-sheet-page")?.textContent || "").replace(/\u00a0/g, " ").includes("3,500")`)
	p.screenshot("blank")
	p.click("saqlaş", `document.querySelector(".ow-save")`)
	p.until("saqlandi", `!ow.mainDirty && document.querySelector(".ow-save")?.disabled`)
	p.until("röyxat saqlangandan keyin ham turadi", `document.querySelector('[data-pf-xlsx="notes"]')?.textContent.includes("B4 =SUM(C3:C3)")`)
	yaml, _ := os.ReadFile(file)
	for _, want := range []string{"template: templates/Hisob_blanki.xlsx", "name: BillLayout", "each: goods", `{sum:goods.quantity}`} {
		if !strings.Contains(string(yaml), want) {
			t.Errorf("faylda %q yöq:\n%s", want, yaml)
		}
	}
	if _, err := os.Stat(filepath.Join(a.schema, "templates", "Hisob_blanki.xlsx")); err != nil {
		t.Error(err)
	}
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
}
