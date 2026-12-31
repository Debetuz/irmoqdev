package xlsx

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

func sheetOf(t *testing.T, data []byte) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if f.Name == "xl/worksheets/sheet1.xml" {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			defer rc.Close()
			b, _ := io.ReadAll(rc)
			return string(b)
		}
	}
	t.Fatal("sheet1.xml yöq")
	return ""
}

// Excel sonda 15 ta maʼnoli raqamni saqlaydi, qolganini 0 ga aylantiradi: undan uzun son matn bölib çiqadi.
func TestLongNumberIsText(t *testing.T) {
	cases := []struct {
		text string
		num  bool // varaqda son bölib qoladi
	}{
		{"12345678901234567.89", false},
		{"-1234567890123456", false},
		{"0.1234567890123456", false},
		{"123456789012345", true},
		{"-1234567890123.45", true},
		{"0.000000123456789012345", true},
		{"12345678901234.500000", true}, // oxirgi nollar aniqlikka taʼsir qilmaydi
		{"100000000000000000000", true},
		{"1" + strings.Repeat("0", 400), false}, // Excel çegarasi ~1e308
		{"0", true}, {"0.00", true}, {"", false}, {"abc", false},
		{"NaN", false}, {"Inf", false}, {"0x10", false}, {"1_000", false}, // ParseFloat qabul qiladi, Excel - yöq
	}
	for _, c := range cases {
		if got := excelNumber(c.text); got != c.num {
			t.Errorf("excelNumber(%q) = %v, kutilgan %v", c.text, got, c.num)
		}
	}
	var buf bytes.Buffer
	if err := Write(&buf, "T", []string{"Summa"}, [][]Cell{{{Text: "12345678901234567.89", Num: true, Scale: 2}}}); err != nil {
		t.Fatal(err)
	}
	if sh := sheetOf(t, buf.Bytes()); strings.Contains(sh, "<v>") || !strings.Contains(sh, `>12345678901234567.89</t>`) {
		t.Errorf("Write: %s", sh)
	}
	out, err := Fill(testTemplate(t), TemplateData{Scalars: map[string]Value{"sum:rows.amount": {Text: "12345678901234567.89", Num: true}}})
	if err != nil {
		t.Fatal(err)
	}
	if sh := sheetOf(t, out); strings.Contains(sh, "<v>12345678901234567.89") || !strings.Contains(sh, `>12345678901234567.89</t>`) {
		t.Errorf("Fill: %s", sh)
	}
}

// Katakdagi matn çegarasi - 32 767 UTF-16 birligi: undan uzuni bilan Excel faylni buzilgan deb oçadi.
func TestCellTextLimit(t *testing.T) {
	write := func(s string) error {
		return Write(io.Discard, "T", []string{"Nomi", "Izoh"}, [][]Cell{{{Text: "a"}, {Text: "b"}}, {{Text: "c"}, {Text: s}}})
	}
	fill := func(s string) error {
		_, err := Fill(testTemplate(t), TemplateData{Sections: map[string][]map[string]Value{"rows": {{"item": {Text: "a"}}, {"item": {Text: s}}}}})
		return err
	}
	for _, ok := range []string{strings.Repeat("ў", MaxCellText), strings.Repeat("😀", MaxCellText/2)} {
		if err := errors.Join(write(ok), fill(ok)); err != nil {
			t.Errorf("çegaradagi matn rad etildi: %v", err)
		}
	}
	for _, long := range []string{strings.Repeat("ў", MaxCellText+1), strings.Repeat("😀", MaxCellText/2+1)} {
		var e *CellTextError
		if err := write(long); !errors.As(err, &e) || e.Ref != "B3" || e.Column != "Izoh" || e.Row != 3 {
			t.Errorf("Write: %v", err)
		}
		e = nil
		if err := fill(long); !errors.As(err, &e) || e.Ref != "B6" || e.Row != 6 {
			t.Errorf("Fill: %v", err)
		}
	}
	var buf bytes.Buffer
	if err := Write(&buf, "T", []string{strings.Repeat("a", MaxCellText+1)}, nil); err == nil || buf.Len() > 0 {
		t.Errorf("uzun sarlavha: err=%v, yozilgan %d bayt", err, buf.Len())
	}
}
