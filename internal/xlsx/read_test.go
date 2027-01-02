package xlsx

import (
	"archive/zip"
	"bytes"
	"reflect"
	"testing"
)

func TestRead_RoundTrip(t *testing.T) {
	var buf bytes.Buffer
	if err := Write(&buf, "S", []string{"title", "price"}, [][]Cell{
		{{Text: "Daftar"}, {Text: "1234.50", Num: true, Scale: 2}},
		{{Text: "Ruchka & qalam"}, {Text: "0.10", Num: true, Scale: 2}},
	}); err != nil {
		t.Fatal(err)
	}
	rows, err := Read(buf.Bytes(), 0)
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"title", "price"}, {"Daftar", "1234.50"}, {"Ruchka & qalam", "0.10"}}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("rows = %q", rows)
	}
	if _, err := Read(buf.Bytes(), 2); err == nil {
		t.Error("maxRows oshdi — xato kutilgandi")
	}
}

// Excel'ning odatiy fayli: sharedStrings, bo'sh kataklar, sana uslubi, bool.
func TestRead_SharedStringsDatesGaps(t *testing.T) {
	files := map[string]string{
		"xl/workbook.xml":            `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="A" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="x" Target="worksheets/data.xml"/></Relationships>`,
		"xl/sharedStrings.xml":       `<sst><si><t>Nomi</t></si><si><r><t>Sa</t></r><r><t>na</t></r></si><si><t>Олма</t></si></sst>`,
		"xl/styles.xml":              `<styleSheet><numFmts><numFmt numFmtId="170" formatCode="dd/mm/yyyy"/></numFmts><cellXfs><xf numFmtId="0"/><xf numFmtId="14"/><xf numFmtId="170"/><xf numFmtId="4"/></cellXfs></styleSheet>`,
		"xl/worksheets/data.xml": `<worksheet><sheetData>
<row r="1"><c r="A1" t="s"><v>0</v></c><c r="C1" t="s"><v>1</v></c></row>
<row r="2"></row>
<row r="3"><c r="A3" t="s"><v>2</v></c><c r="B3" t="b"><v>1</v></c><c r="C3" s="1"><v>46023</v></c><c r="D3" s="3"><v>1234.5</v></c></row>
<row r="4"><c r="C4" s="2"><v>46023.5</v></c></row>
</sheetData></worksheet>`,
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for n, body := range files {
		w, _ := zw.Create(n)
		_, _ = w.Write([]byte(body))
	}
	_ = zw.Close()
	rows, err := Read(buf.Bytes(), 0)
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"Nomi", "", "Sana", ""},
		{"Олма", "true", "2026-01-01", "1234.5"},
		{"", "", "2026-01-01T12:00:00", ""},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("rows = %q", rows)
	}
	if _, err := Read([]byte("not a zip"), 0); err == nil {
		t.Error("zip emas — xato kutilgandi")
	}
}

func TestReadCSV(t *testing.T) {
	rows, err := ReadCSV([]byte("\xef\xbb\xbfnomi;narx\nDaftar;\"1 234,50\"\n\n;;\nRuchka;10\n"), 0)
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"nomi", "narx"}, {"Daftar", "1 234,50"}, {"Ruchka", "10"}}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("rows = %q", rows)
	}
	rows, _ = ReadCSV([]byte("a,b\n1,2\n"), 0)
	if !reflect.DeepEqual(rows, [][]string{{"a", "b"}, {"1", "2"}}) {
		t.Errorf("vergul: %q", rows)
	}
	if _, err := ReadCSV([]byte{0xff, 0xfe, 'a'}, 0); err == nil {
		t.Error("UTF-8 emas — xato kutilgandi")
	}
}

// readSheet - bitta varaqli kitob: workbookPr va kataklar; B uslubi (s="1") - sana.
func readSheet(t *testing.T, workbookPr, cells string) [][]string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for n, body := range map[string]string{
		"xl/workbook.xml":          `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">` + workbookPr + `<sheets><sheet name="A" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/styles.xml":            `<styleSheet><cellXfs><xf numFmtId="0"/><xf numFmtId="14"/></cellXfs></styleSheet>`,
		"xl/worksheets/sheet1.xml": `<worksheet><sheetData><row r="1">` + cells + `</row></sheetData></worksheet>`,
	} {
		w, _ := zw.Create(n)
		_, _ = w.Write([]byte(body))
	}
	_ = zw.Close()
	rows, err := Read(buf.Bytes(), 0)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// O182: "1904 sana tizimi" belgilangan kitobda (eski Mac Excel) sana raqami 1462 kunga kam.
func TestRead_Date1904(t *testing.T) {
	for pr, want := range map[string]string{
		"":                              "2026-01-01",
		`<workbookPr date1904="0"/>`:    "2026-01-01",
		`<workbookPr date1904="1"/>`:    "2030-01-02",
		`<workbookPr date1904="true"/>`: "2030-01-02",
	} {
		if got := readSheet(t, pr, `<c r="A1" s="1"><v>46023</v></c>`)[0][0]; got != want {
			t.Errorf("%s: %s, kutilgan %s", pr, got, want)
		}
	}
}

// O183: Excel kiçik va katta sonni "1.2E-2" deb saqlaydi; matn katagi özgarmaydi.
func TestRead_Exponent(t *testing.T) {
	got := readSheet(t, "", `<c r="A1"><v>1.2E-2</v></c><c r="B1"><v>-4.6001234567890004E+12</v></c><c r="C1" t="str"><v>1E5</v></c><c r="D1"><v>1E+21</v></c>`)[0]
	if want := []string{"0.012", "-4600123456789.0004", "1E5", "1000000000000000000000"}; !reflect.DeepEqual(got, want) {
		t.Errorf("%q, kutilgan %q", got, want)
	}
	for in, want := range map[string]string{
		"1.2E-2": "0.012", "1e-05": "0.00001", "1.50E+1": "15", "12.345E1": "123.45", "-0E5": "0", "0.5E0": "0.5", "+1E2": "100",
		"1.2": "1.2", "E5": "E5", "1E": "1E", "1E9999": "1E9999", "1,2E-2": "1,2E-2", "": "",
	} {
		if got := PlainNumber(in); got != want {
			t.Errorf("%q: %q, kutilgan %q", in, got, want)
		}
	}
}
