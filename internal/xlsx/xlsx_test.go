package xlsx

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestWrite(t *testing.T) {
	var buf bytes.Buffer
	rows := [][]Cell{{{Text: "Daftar <A&B>"}, {Text: "1234567.50", Num: true, Scale: 2}}, {{Text: "Jami", Bold: true}, {Text: "-0.5", Num: true, Scale: 2, Bold: true}}}
	if err := Write(&buf, "Tovarlar/qoldiq", []string{"Tovar", "Summa"}, rows); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		got[f.Name] = string(b)
	}
	sh := got["xl/worksheets/sheet1.xml"]
	for _, want := range []string{`<v>1234567.50</v>`, `Daftar &lt;A&amp;B&gt;`, `<v>-0.5</v>`, `r="B3"`} {
		if !strings.Contains(sh, want) {
			t.Errorf("varaqda %q yo'q", want)
		}
	}
	if !strings.Contains(got["xl/workbook.xml"], `name="Tovarlar_qoldiq"`) {
		t.Errorf("varaq nomi: %s", got["xl/workbook.xml"])
	}
	if colName(0) != "A" || colName(25) != "Z" || colName(26) != "AA" {
		t.Errorf("ustun nomlari: %s %s %s", colName(0), colName(25), colName(26))
	}
}
