package xlsx

import (
	"archive/zip"
	"bytes"
	"reflect"
	"strings"
	"testing"
)

// testTemplate - Excel saqlagandek kitob: sharedStrings, inlineStr, birlashtirilgan kataklar, calcChain.
func testTemplate(t *testing.T) []byte {
	t.Helper()
	files := map[string]string{
		"[Content_Types].xml":        `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/><Override PartName="/xl/sharedStrings.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sharedStrings+xml"/><Override PartName="/xl/calcChain.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.calcChain+xml"/></Types>`,
		"_rels/.rels":                `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`,
		"xl/workbook.xml":            `<?xml version="1.0" encoding="UTF-8"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Blank" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/sharedStrings" Target="sharedStrings.xml"/><Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/calcChain" Target="calcChain.xml"/></Relationships>`,
		"xl/sharedStrings.xml":       `<?xml version="1.0" encoding="UTF-8"?><sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" count="6" uniqueCount="6"><si><t>Накладная № {number}</t></si><si><t>Поставщик:</t></si><si><t>{supplier}</t></si><si><r><t>{rows.</t></r><r><t>item}</t></r></si><si><t>Итого:</t></si><si><t>{sum:rows.amount}</t></si></sst>`,
		"xl/calcChain.xml":           `<calcChain xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><c r="E5" i="1"/></calcChain>`,
		"xl/worksheets/sheet1.xml": `<?xml version="1.0" encoding="UTF-8"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><dimension ref="A1:D7"/><sheetData>` +
			`<row r="1" spans="1:4"><c r="A1" s="1" t="s"><v>0</v></c></row>` +
			`<row r="2"><c r="A2" t="s"><v>1</v></c><c r="B2" s="2" t="s"><v>2</v></c></row>` +
			`<row r="5"><c r="A5" t="inlineStr"><is><t>{rows.#}</t></is></c><c r="B5" s="3" t="s"><v>3</v></c><c r="C5" t="inlineStr"><is><t>{rows.quantity}</t></is></c><c r="D5" s="4" t="inlineStr"><is><t>{rows.amount}</t></is></c><c r="E5" s="5"/></row>` +
			`<row r="7"><c r="C7" t="s"><v>4</v></c><c r="D7" t="s"><v>5</v></c></row>` +
			`</sheetData><mergeCells count="2"><mergeCell ref="A1:C1"/><mergeCell ref="A7:B7"/></mergeCells></worksheet>`,
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, n := range []string{"[Content_Types].xml", "_rels/.rels", "xl/workbook.xml", "xl/_rels/workbook.xml.rels", "xl/sharedStrings.xml", "xl/calcChain.xml", "xl/worksheets/sheet1.xml"} {
		w, _ := zw.Create(n)
		_, _ = w.Write([]byte(files[n]))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestTemplatePlaceholders(t *testing.T) {
	got, err := Placeholders(testTemplate(t))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"number", "rows.#", "rows.amount", "rows.item", "rows.quantity", "sum:rows.amount", "supplier"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Placeholders = %v", got)
	}
}

func TestTemplateFill(t *testing.T) {
	d := TemplateData{
		Scalars: map[string]Value{"number": {Text: "KR-2026-000007"}, "supplier": {Text: "Ta'minotchi <MChJ> & Co"}, "sum:rows.amount": {Text: "350.50", Num: true}},
		Sections: map[string][]map[string]Value{"rows": {
			{"item": {Text: "Daftar"}, "quantity": {Text: "2", Num: true}, "amount": {Text: "100.00", Num: true}},
			{"item": {Text: "Ruchka"}, "quantity": {Text: "5", Num: true}, "amount": {Text: "50.50", Num: true}},
			{"item": {Text: "Qalam"}, "quantity": {Text: "10", Num: true}, "amount": {Text: "200.00", Num: true}},
		}},
	}
	out, err := Fill(testTemplate(t), d)
	if err != nil {
		t.Fatal(err)
	}
	grid, err := Read(out, 100)
	if err != nil {
		t.Fatal(err)
	}
	cell := func(r, c int) string {
		if r < len(grid) && c < len(grid[r]) {
			return grid[r][c]
		}
		return ""
	}
	// Read bo'sh qatorlarni (3, 4, 8) o'tkazib yuboradi: grid qatorlari - 1, 2, 5, 6, 7, 9.
	checks := map[[2]int]string{
		{0, 0}: "Накладная № KR-2026-000007", {1, 1}: "Ta'minotchi <MChJ> & Co",
		{2, 0}: "1", {2, 1}: "Daftar", {2, 3}: "100.00",
		{3, 0}: "2", {3, 1}: "Ruchka", {3, 2}: "5",
		{4, 0}: "3", {4, 1}: "Qalam", {4, 3}: "200.00",
		{5, 2}: "Итого:", {5, 3}: "350.50",
	}
	for rc, want := range checks {
		if got := cell(rc[0], rc[1]); got != want && !(strings.TrimRight(got, "0") == strings.TrimRight(want, "0")) {
			t.Errorf("katak [%d,%d] = %q, kutilgan %q", rc[0]+1, rc[1]+1, got, want)
		}
	}
	zr, _ := zip.NewReader(bytes.NewReader(out), int64(len(out)))
	var sheet, ct string
	for _, f := range zr.File {
		rc, _ := f.Open()
		b := new(bytes.Buffer)
		_, _ = b.ReadFrom(rc)
		rc.Close()
		switch f.Name {
		case "xl/worksheets/sheet1.xml":
			sheet = b.String()
		case "[Content_Types].xml":
			ct = b.String()
		case "xl/calcChain.xml":
			t.Error("calcChain olib tashlanishi kerak edi")
		}
	}
	for _, want := range []string{`<mergeCell ref="A1:C1"/>`, `<mergeCell ref="A9:B9"/>`, `<c r="D6" s="4"><v>50.50</v></c>`, `<c r="B5" s="3" t="inlineStr">`, `<c r="E7" s="5"/>`, `<row r="9">`} {
		if !strings.Contains(sheet, want) {
			t.Errorf("varaqda %q yo'q:\n%s", want, sheet)
		}
	}
	if strings.Contains(sheet, "<dimension") || strings.Contains(ct, "calcChain") {
		t.Error("dimension/calcChain qoldi")
	}

	// Bo'sh bo'lim - blok qatori yo'qoladi, keyingilari yuqoriga suriladi.
	d.Sections["rows"] = nil
	out, err = Fill(testTemplate(t), d)
	if err != nil {
		t.Fatal(err)
	}
	grid, _ = Read(out, 100)
	if len(grid) != 3 || grid[2][2] != "Итого:" {
		t.Errorf("bo'sh bo'lim: %v", grid)
	}
}

// Bir katakda bir neçta örinbosar: böş qiymat ortiqça probel qoldirmaydi, qiymat içidagi probel saqlanadi.
func TestCellOut_EmptyPlaceholders(t *testing.T) {
	vals := map[string]string{"a": "Çoy", "b": "", "c": "Quti  12"}
	lookup := func(k string) (Value, bool) { v, ok := vals[k]; return Value{Text: v}, ok }
	for in, want := range map[string]string{
		"{a} {b} {c}": "Çoy Quti  12", "{a} {b} {b}": "Çoy", "{b} {a}": "Çoy", "Izoh: {b}": "Izoh:", "{a}{b}, {c}": "Çoy, Quti  12",
	} {
		if got, err := cellOut(tplCell{col: "A", text: in}, 1, lookup); err != nil || !strings.Contains(got, ">"+want+"</t>") {
			t.Errorf("%q: %s, kutilgan %q", in, got, want)
		}
	}
}
