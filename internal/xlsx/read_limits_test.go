package xlsx

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"testing"
)

func book(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for name, text := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func sheet(rows string) string { return `<worksheet><sheetData>` + rows + `</sheetData></worksheet>` }

// Kiçik fayl server xotirasini töldirmaydi (X2): har qator eng kengi bilan tenglaştirilardi, çeklov esa faqat hajm va qatorga edi.
func TestRead_TooLarge(t *testing.T) {
	const rows = 20000
	long := strings.Repeat("m", 30_000)
	refs := func(n int, cell string) string { return strings.Repeat(`<row>`+cell+`</row>`, n) }
	for name, c := range map[string]struct {
		data []byte
		csv  bool
	}{
		"CSV: bitta keng qator":              {[]byte(strings.Repeat(",", 10_000) + "a\n" + strings.Repeat("b\n", 10_000)), true},
		"xlsx: bitta uzoq katak":             {book(t, map[string]string{"xl/worksheets/sheet1.xml": sheet(`<row><c r="XFD1" t="str"><v>a</v></c></row>` + refs(2000, `<c t="str"><v>b</v></c>`))}), false},
		"xlsx: millionlab böş katak":         {book(t, map[string]string{"xl/worksheets/sheet1.xml": sheet(`<row>` + strings.Repeat(`<c/>`, 6_000_000) + `</row>`)}), false},
		"xlsx: millionlab satr":              {book(t, map[string]string{"xl/sharedStrings.xml": "<sst>" + strings.Repeat(`<si/>`, 6_000_000) + "</sst>", "xl/worksheets/sheet1.xml": sheet("")}), false},
		"xlsx: bitta uzun satrga köp havola": {book(t, map[string]string{"xl/sharedStrings.xml": "<sst><si><t>" + long + "</t></si></sst>", "xl/worksheets/sheet1.xml": sheet(refs(5000, `<c t="s"><v>0</v></c>`))}), false},
		"xlsx: JSON'da uzayadigan matn":      {book(t, map[string]string{"xl/sharedStrings.xml": "<sst><si><t>" + strings.Repeat("&amp;", 30_000) + "</t></si></sst>", "xl/worksheets/sheet1.xml": sheet(refs(500, `<c t="s"><v>0</v></c>`))}), false},
		"xlsx: qatorlar":                     {book(t, map[string]string{"xl/worksheets/sheet1.xml": sheet(refs(rows+1, `<c t="str"><v>b</v></c>`))}), false},
	} {
		t.Run(name, func(t *testing.T) {
			if len(c.data) > 200<<10 {
				t.Fatalf("test fayli %d bayt: kiçik bölişi kerak", len(c.data))
			}
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			var err error
			if c.csv {
				_, err = ReadCSV(c.data, rows)
			} else {
				_, err = Read(c.data, rows)
			}
			runtime.ReadMemStats(&after)
			if !errors.As(err, new(*TooLargeError)) {
				t.Errorf("xato: %v", err)
			}
			if mb := (after.TotalAlloc - before.TotalAlloc) >> 20; mb > 1500 && !strings.Contains(name, "millionlab") {
				t.Errorf("%d MB ajratildi", mb)
			}
		})
	}
}

// Oddiy katta fayllar ötadi; oxiridagi böş (faqat formatlangan) kataklar va ustunlar hisobga olinmaydi.
func TestRead_LargeButFine(t *testing.T) {
	var csv strings.Builder
	for i := range 20000 {
		fmt.Fprintf(&csv, "%d%s\n", i, strings.Repeat(";x", 60))
	}
	if out, err := ReadCSV([]byte(csv.String()), 20000); err != nil || len(out) != 20000 || len(out[0]) != 61 {
		t.Errorf("CSV: %d qator, %v", len(out), err)
	}
	styled := sheet(`<row><c r="A1" t="str"><v>a</v></c><c r="B1" t="str"><v>b</v></c><c r="XFD1" s="1"/></row>` + strings.Repeat(`<row><c t="str"><v>1</v></c></row>`, 5000))
	out, err := Read(book(t, map[string]string{"xl/worksheets/sheet1.xml": styled}), 20000)
	if err != nil || len(out) != 5001 || len(out[0]) != 2 || len(out[9]) != 2 || out[9][1] != "" {
		t.Errorf("formatlangan böş kataklar: %d qator, %v", len(out), err)
	}
}

// Keng maydon faqat formatlangan (kataklari böş): jadval kiçik, fayl oçiladi.
func TestRead_StyledBlanks(t *testing.T) {
	rows := `<row><c t="str"><v>nom</v></c><c t="str"><v>narx</v></c></row>` + strings.Repeat(`<row>`+strings.Repeat(`<c s="1"/>`, 1000)+`</row>`, 300)
	out, err := ReadLimit(book(t, map[string]string{"xl/worksheets/sheet1.xml": sheet(rows)}), 100, 1000)
	if err != nil || len(out) != 1 || len(out[0]) != 2 {
		t.Errorf("%v %v", out, err)
	}
}

// Kataklar faqat sheetData dan, satrlar faqat sst > si dan olinadi: kengaytmadagi öxşaş nomli elementlar jadvalga qöşilmaydi.
func TestRead_IgnoresExtensions(t *testing.T) {
	ext := `<extLst><ext><sheetData><row><c t="str"><v>begona</v></c></row></sheetData><row><c t="str"><v>begona</v></c></row></ext></extLst>`
	data := book(t, map[string]string{
		"xl/sharedStrings.xml":     `<sst><extLst><si><t>begona</t></si></extLst><si><t>a</t><rPh><si><t>begona</t></si></rPh></si><si><r><t>b</t></r><r><t>c</t></r></si></sst>`,
		"xl/worksheets/sheet1.xml": `<worksheet><cols><c/></cols><sheetData><row><c t="s"><v>0</v></c><extLst><c t="str"><v>begona</v></c></extLst><c t="s"><v>1</v></c></row><row><c><v>5</v></c></row></sheetData>` + ext + `</worksheet>`})
	out, err := Read(data, 100)
	if err != nil || fmt.Sprint(out) != "[[a bc] [5 ]]" {
		t.Errorf("%v %v", out, err)
	}
}

// Oxiridagi minglab böş katak taşlangaç ularning xotirasi ham böşaydi.
func TestReadCSV_FreesTrailingBlanks(t *testing.T) {
	data := []byte(strings.Repeat("a"+strings.Repeat(",", 20_000)+"\n", 500)) // 10 mln maydon, 160 MB
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	out, err := ReadCSV(data, 1000)
	runtime.GC()
	runtime.ReadMemStats(&after)
	if err != nil || len(out) != 500 || len(out[0]) != 1 {
		t.Fatalf("%d qator, %v", len(out), err)
	}
	if mb := (int64(after.HeapAlloc) - int64(before.HeapAlloc)) >> 20; mb > 10 {
		t.Errorf("%d MB uşlab turilibdi", mb)
	}
	runtime.KeepAlive(out)
	if _, err := ReadCSV(bytes.Repeat([]byte(","), maxScanCells+1), 1000); !errors.As(err, new(*TooLargeError)) {
		t.Errorf("juda keng qator: %v", err)
	}
}
