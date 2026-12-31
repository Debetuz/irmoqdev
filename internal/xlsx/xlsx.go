// Package xlsx — minimal .xlsx yozuvchi (2026-12-01, B3: hisobotni Excel'ga eksport).
// Bitta varaq, sarlavha qatori (qalin), matn va son kataklari; son formati shkala bo'yicha
// ("#,##0.00"). Tashqi bog'liqlik yo'q (Office Open XML: zip + XML). Son qiymati XML'ga
// MATN holida yoziladi (decimal aniqligi o'zgarmaydi; Excel uni o'zi o'qiydi). Excel'ning çegaralari - limits.go:
// 15 raqamdan uzun son matn bölib yoziladi, katakka siğmagan matn esa *CellTextError beradi.
package xlsx

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

// Cell — katak: Num=true bo'lsa Text son ("-1234.50"), Scale — kasr xonalari soni (format uchun).
type Cell struct {
	Text  string
	Num   bool
	Scale int
	Bold  bool
}

const maxScale = 6

// Write — bitta varaqli kitob. header — ustun sarlavhalari (qalin); rows — qatorlar. *CellTextError bölsa hech narsa yozilmaydi.
func Write(w io.Writer, sheet string, header []string, rows [][]Cell) error {
	body, err := sheetXML(header, rows)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(w)
	files := []struct{ name, body string }{
		{"[Content_Types].xml", contentTypes},
		{"_rels/.rels", rootRels},
		{"xl/workbook.xml", fmt.Sprintf(workbook, esc(sheetName(sheet)))},
		{"xl/_rels/workbook.xml.rels", workbookRels},
		{"xl/styles.xml", styles()},
		{"xl/worksheets/sheet1.xml", body},
	}
	for _, f := range files {
		fw, err := zw.Create(f.name)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(fw, f.body); err != nil {
			return err
		}
	}
	return zw.Close()
}

// sheetName — Excel varaq nomi: 31 belgigacha, []:*?/\ taqiqlangan.
func sheetName(s string) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`[]:*?/\`, r) {
			return '_'
		}
		return r
	}, s)
	if r := []rune(s); len(r) > 31 {
		s = string(r[:31])
	}
	if s == "" {
		s = "Sheet1"
	}
	return s
}

func esc(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func colName(i int) string {
	s := ""
	for i++; i > 0; i = (i - 1) / 26 {
		s = string(rune('A'+(i-1)%26)) + s
	}
	return s
}

// style indeksi: 0 — oddiy, 1 — qalin matn, 2+scale — son (scale 0..6), 9+scale — qalin son.
func styleOf(c Cell) int {
	sc := c.Scale
	if sc < 0 {
		sc = 0
	}
	if sc > maxScale {
		sc = maxScale
	}
	switch {
	case c.Num && c.Bold:
		return 9 + sc
	case c.Num:
		return 2 + sc
	case c.Bold:
		return 1
	}
	return 0
}

func cellXML(ref string, c Cell) string {
	if c.Num && excelNumber(c.Text) {
		return fmt.Sprintf(`<c r="%s" s="%d"><v>%s</v></c>`, ref, styleOf(c), c.Text)
	}
	if c.Text == "" {
		return ""
	}
	return fmt.Sprintf(`<c r="%s" s="%d" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, ref, styleOf(Cell{Bold: c.Bold}), esc(c.Text))
}

func sheetXML(header []string, rows [][]Cell) (string, error) {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)
	b.WriteString(`<sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews>`)
	b.WriteString(`<cols>`)
	for i, h := range header {
		width := 12
		if n := len([]rune(h)) + 4; n > width {
			width = n
		}
		for _, r := range rows {
			if i < len(r) {
				if n := len([]rune(r[i].Text)) + 2; n > width {
					width = n
				}
			}
		}
		if width > 60 {
			width = 60
		}
		fmt.Fprintf(&b, `<col min="%d" max="%d" width="%d" customWidth="1"/>`, i+1, i+1, width)
	}
	b.WriteString(`</cols><sheetData>`)
	b.WriteString(`<row r="1">`)
	for i, h := range header {
		if !textFits(h) {
			return "", &CellTextError{Ref: colName(i) + "1", Row: 1}
		}
		b.WriteString(cellXML(colName(i)+"1", Cell{Text: h, Bold: true}))
	}
	b.WriteString(`</row>`)
	for ri, r := range rows {
		fmt.Fprintf(&b, `<row r="%d">`, ri+2)
		for ci, c := range r {
			ref := fmt.Sprintf("%s%d", colName(ci), ri+2)
			if !textFits(c.Text) {
				e := &CellTextError{Ref: ref, Row: ri + 2}
				if ci < len(header) {
					e.Column = header[ci]
				}
				return "", e
			}
			b.WriteString(cellXML(ref, c))
		}
		b.WriteString(`</row>`)
	}
	b.WriteString(`</sheetData></worksheet>`)
	return b.String(), nil
}

func styles() string {
	var nf, xf strings.Builder
	for sc := 0; sc <= maxScale; sc++ {
		code := "#,##0"
		if sc > 0 {
			code += "." + strings.Repeat("0", sc)
		}
		fmt.Fprintf(&nf, `<numFmt numFmtId="%d" formatCode="%s"/>`, 164+sc, code)
	}
	xf.WriteString(`<xf numFmtId="0" fontId="0" fillId="0" borderId="0"/><xf numFmtId="0" fontId="1" fillId="0" borderId="0" applyFont="1"/>`)
	for _, bold := range []int{0, 1} {
		for sc := 0; sc <= maxScale; sc++ {
			fmt.Fprintf(&xf, `<xf numFmtId="%d" fontId="%d" fillId="0" borderId="0" applyNumberFormat="1" applyFont="1"/>`, 164+sc, bold)
		}
	}
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
		fmt.Sprintf(`<numFmts count="%d">%s</numFmts>`, maxScale+1, nf.String()) +
		`<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts>` +
		`<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills>` +
		`<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>` +
		`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
		fmt.Sprintf(`<cellXfs count="%d">%s</cellXfs>`, 2+2*(maxScale+1), xf.String()) +
		`<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles>` +
		`</styleSheet>`
}

const contentTypes = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/><Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/></Types>`

const rootRels = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`

const workbook = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="%s" sheetId="1" r:id="rId1"/></sheets></workbook>`

const workbookRels = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/></Relationships>`
