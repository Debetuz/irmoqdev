package printdoc

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

type (
	lcell = metadata.LayoutCell
	lrow  = metadata.LayoutRow
	larea = metadata.LayoutArea
)

// small - balandligi 100 mm (foydali 80), ikki ustun 40 mm.
func small(areas ...larea) *metadata.LayoutDef {
	return &metadata.LayoutDef{Page: metadata.LayoutPage{Width: 100, Height: 100, Margins: [4]float64{10, 10, 10, 10}}, Columns: []float64{40, 40}, FontSize: 10, Areas: areas}
}

func table(rows int) map[string][]map[string]string {
	var out []map[string]string
	for i := 1; i <= rows; i++ {
		out = append(out, map[string]string{"v": fmt.Sprint("q", i)})
	}
	return map[string][]map[string]string{"rows": out}
}

// view - varaqning qisqa körinişi: sahifalar "/" bilan, takrorlangan qator "*" bilan.
func view(s *Sheet) string {
	var b strings.Builder
	for i, r := range s.Rows {
		if r.PageBreak {
			b.WriteString(" /")
		}
		if i > 0 {
			b.WriteByte(' ')
		}
		if r.Repeated {
			b.WriteByte('*')
		}
		for k, c := range r.Cells {
			if k > 0 {
				b.WriteByte('|')
			}
			b.WriteString(strings.ReplaceAll(c.Text, "\n", "~"))
		}
	}
	return b.String()
}

// check - har sahifa çegarada, kataklar bir-birini yopmaydi, PDF sahifalari soni varaqdagidek.
func check(t *testing.T, s *Sheet) {
	t.Helper()
	pages := s.pages()
	bottom := s.Page.Height - s.Page.Margins[2]
	for p, page := range pages {
		for i, b := range page {
			if b.y+b.h > bottom+0.05 {
				t.Errorf("%d-sahifa: %q katagi çegaradan çiqdi: %.2f > %.2f", p+1, b.c.Text, b.y+b.h, bottom)
			}
			if h := b.c.textHeight(s.FontSize); len(b.c.Lines) > 0 && h > b.h+0.05 {
				t.Errorf("%d-sahifa: %q matni katakka siğmadi: %.2f > %.2f", p+1, b.c.Text, h, b.h)
			}
			for _, o := range page[:i] {
				if b.x < o.x+o.w-0.01 && o.x < b.x+b.w-0.01 && b.y < o.y+o.h-0.01 && o.y < b.y+b.h-0.01 {
					t.Errorf("%d-sahifa: %q va %q ustma-ust", p+1, o.c.Text, b.c.Text)
				}
			}
		}
	}
	var buf bytes.Buffer
	if err := PDF(s, &buf); err != nil {
		t.Fatal(err)
	}
	if n := bytes.Count(buf.Bytes(), []byte("/Type /Page\n")); n != len(pages) {
		t.Errorf("PDF %d sahifa, varaq %d", n, len(pages))
	}
}

func build(t *testing.T, l *metadata.LayoutDef, puts []Put) *Sheet {
	t.Helper()
	s, err := Build(l, puts, nil)
	if err != nil {
		t.Fatal(err)
	}
	check(t, s)
	return s
}

func TestRepeatHeader(t *testing.T) {
	head := larea{Name: "cap", Repeat: true, Rows: []lrow{{Height: 10, Cells: []lcell{{Text: "CAP"}}}}}
	row := larea{Name: "row", Each: "rows", Rows: []lrow{{Height: 20, Cells: []lcell{{Text: "{v}"}}}}}
	title := larea{Name: "title", Rows: []lrow{{Height: 30, Cells: []lcell{{Text: "T"}}}}}
	sign := larea{Name: "sign", Rows: []lrow{{Height: 20, Cells: []lcell{{Text: "S"}}}}}

	if got := view(build(t, small(title, head, row, sign), Declarative(small(title, head, row, sign), nil, table(5)))); got != "T CAP q1 q2 / *CAP q3 q4 q5 / S" {
		t.Errorf("şapka: %s", got)
	}
	// Imzo yangi sahifada: şapka takrorlanmaydi; jadval bir sahifaga siğsa ham takrorlanmaydi.
	if got := view(build(t, small(head, row), Declarative(small(head, row), nil, table(2)))); got != "CAP q1 q2" {
		t.Errorf("bir sahifa: %s", got)
	}
	// Şapka sahifa oxirida yolğiz qolmaydi.
	tall := title
	tall.Rows = []lrow{{Height: 60, Cells: []lcell{{Text: "T"}}}}
	if got := view(build(t, small(tall, head, row), Declarative(small(tall, head, row), nil, table(1)))); got != "T / CAP q1" {
		t.Errorf("yolğiz şapka: %s", got)
	}
	// Ikki jadval - har biriga öz şapkasi; birinçi jadvaldan keyingi soha uning şapkasini töxtatadi.
	head2 := larea{Name: "cap2", Repeat: true, Rows: []lrow{{Height: 10, Cells: []lcell{{Text: "CAP2"}}}}}
	row2 := larea{Name: "row2", Each: "rows", Rows: row.Rows}
	l := small(head, row, head2, row2)
	if got := view(build(t, l, Declarative(l, nil, table(4)))); got != "CAP q1 q2 q3 / *CAP q4 CAP2 q1 q2 / *CAP2 q3 q4" {
		t.Errorf("ikki jadval: %s", got)
	}
	l = small(head, row, sign, row2)
	if got := view(build(t, l, Declarative(l, nil, table(3)))); got != "CAP q1 q2 q3 / S q1 q2 q3" {
		t.Errorf("jadval tugagan: %s", got)
	}
	// Ketma-ket ikki takrorlanadigan soha birga; skript yangi sahifa söraganda ham takrorlanadi.
	l = small(head, head2, row)
	l.Script = "x"
	puts := []Put{{Area: "cap"}, {Area: "cap2"}, {Area: "row", Params: map[string]string{"v": "a"}}, {NewPage: true}, {Area: "row", Params: map[string]string{"v": "b"}}}
	if got := view(build(t, l, puts)); got != "CAP CAP2 a / *CAP *CAP2 b" {
		t.Errorf("skript: %s", got)
	}
	// Yarim sahifadan baland şapka takrorlanmaydi.
	big := head
	big.Rows = []lrow{{Height: 45, Cells: []lcell{{Text: "BIG"}}}}
	if got := view(build(t, small(big, row), Declarative(small(big, row), nil, table(3)))); got != "BIG q1 / q2 q3" {
		t.Errorf("baland şapka: %s", got)
	}
}

func TestRowSpan(t *testing.T) {
	cap2 := larea{Name: "cap", Repeat: true, Rows: []lrow{
		{Cells: []lcell{{Text: "A", RowSpan: 2, Border: "all"}, {Text: "B", Border: "all"}}},
		{Cells: []lcell{{Text: "C", Border: "all"}}}}}
	s := build(t, small(cap2), []Put{{Area: "cap"}})
	if c := s.Rows[1].Cells[0]; c.Col != 1 || c.Text != "C" {
		t.Fatalf("rowspan ostidagi katak: %+v", c)
	}
	// Uzun rowspan matni oxirgi qatorni balandlaştiradi.
	long := larea{Name: "a", Rows: []lrow{{Cells: []lcell{{Text: strings.Repeat("uzun ", 60), RowSpan: 2}, {Text: "1"}}}, {Cells: []lcell{{Text: "2"}}}}}
	if s = build(t, small(long), []Put{{Area: "a"}}); s.Rows[1].Height < 3*s.Rows[0].Height {
		t.Errorf("balandliklar: %.1f %.1f", s.Rows[0].Height, s.Rows[1].Height)
	}
	// Boğlangan qatorlar bir sahifada qoladi.
	pair := larea{Name: "p", Rows: []lrow{{Height: 25, Cells: []lcell{{Text: "P", RowSpan: 2}, {Text: "1"}}}, {Height: 25, Cells: []lcell{{Text: "2"}}}}}
	if got := view(build(t, small(pair), []Put{{Area: "p"}, {Area: "p"}})); got != "P|1 2 / P|1 2" {
		t.Errorf("blok: %s", got)
	}
	// Sahifadan baland blok: katak davomi keyingi sahifada, matn yöqolmaydi.
	var rows []lrow
	words := ""
	for i := 0; i < 12; i++ {
		r := lrow{Height: 20, Cells: []lcell{{Text: fmt.Sprint("r", i)}}}
		if i == 0 {
			for k := 0; k < 90; k++ {
				words += fmt.Sprintf("w%d ", k)
			}
			r.Cells = []lcell{{Text: strings.TrimSpace(words), RowSpan: 12, Border: "all"}, {Text: "r0"}}
		}
		rows = append(rows, r)
	}
	s = build(t, small(larea{Name: "big", Rows: rows}), []Put{{Area: "big"}})
	if n := len(s.pages()); n != 3 {
		t.Errorf("baland blok %d sahifa", n)
	}
	var all []string
	for _, r := range s.Rows {
		for _, c := range r.Cells {
			if c.Col == 0 {
				all = append(all, c.Lines...)
			}
		}
	}
	if strings.Join(all, " ") != strings.TrimSpace(words) {
		t.Errorf("davomli katak matni: %q", all)
	}
}

func TestTallRow(t *testing.T) {
	var words []string
	for i := 0; i < 400; i++ {
		words = append(words, fmt.Sprint("so'z", i))
	}
	text := strings.Join(words, " ")
	head := larea{Name: "cap", Repeat: true, Rows: []lrow{{Height: 10, Cells: []lcell{{Text: "CAP"}}}}}
	row := larea{Name: "row", Each: "rows", Rows: []lrow{{Cells: []lcell{{Text: "{v}", Border: "all"}, {Text: "x"}}}}}
	l := small(head, row)
	s := build(t, l, Declarative(l, nil, map[string][]map[string]string{"rows": {{"v": "qisqa"}, {"v": text}, {"v": "oxiri"}}}))
	var got []string
	for _, r := range s.Rows {
		if c := r.Cells[0]; !r.Repeated && len(c.Lines) > 0 && strings.HasPrefix(c.Text, "so'z") {
			got = append(got, c.Lines...)
		}
	}
	if strings.Join(got, " ") != text {
		t.Error("baland qator matni yöqoldi")
	}
	for i, r := range s.Rows {
		if r.PageBreak && !r.Repeated {
			t.Errorf("%d-qator: sahifa şapkasiz boşlandi", i)
		}
	}
	// Rowspan katak baland qatorni kesib ötadi.
	mix := small(larea{Name: "m", Rows: []lrow{{Cells: []lcell{{Text: "S", RowSpan: 2, Border: "all"}, {Text: text}}}, {Cells: []lcell{{Text: "keyin"}}}}})
	build(t, mix, []Put{{Area: "m"}})
	build(t, small(larea{Name: "h", Rows: []lrow{{Height: 300, Cells: []lcell{{Text: "baland"}}}}}), []Put{{Area: "h"}})
}

func TestSplitText(t *testing.T) {
	for _, c := range []struct {
		text  string
		width float64
		want  string
	}{
		{"", 40, ""}, {"bir ikki", 40, "bir ikki"}, {"a\n\nb\r\nc", 40, "a~~b~c"}, {"bir ikki", 9, "bir~ikki"},
		{"WWWWWW", 8, "WW~WW~WW"}, {"WW", 0.1, "W~W"}, {"\u00e9\xff", 40, "é\ufffd"},
	} {
		if got := strings.Join(splitText(c.text, false, false, 10, c.width), "~"); got != c.want {
			t.Errorf("%q (%.1f) = %q, %q kutilgandi", c.text, c.width, got, c.want)
		}
	}
	// Emoji (U+FFFF dan yuqori) ilgari PDF'ni yiqitardi.
	s := build(t, small(larea{Name: "a", Rows: []lrow{{Cells: []lcell{{Text: "Sovğa 🎁 qutisi"}}}}}), []Put{{Area: "a"}})
	if s.Rows[0].Cells[0].Lines[0] != "Sovğa 🎁 qutisi" {
		t.Errorf("emoji: %q", s.Rows[0].Cells[0].Lines)
	}
}

func testPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		m.Set(x, 0, color.NRGBA{200, 0, 0, 128})
	}
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestImages(t *testing.T) {
	files := map[string][]byte{"wide.png": testPNG(t, 2000, 500), "bad.png": []byte("salom"), "id1": testPNG(t, 20, 200)}
	load := func(ref string) []byte { return files[ref] }
	l := small(larea{Name: "a", Rows: []lrow{
		{Cells: []lcell{{Image: "wide.png"}, {Image: "{photo}", Align: "center"}}},
		{Height: 15, Cells: []lcell{{Image: "wide.png"}, {Image: "bad.png"}}},
		{Height: 15, Cells: []lcell{{Image: "{none}"}}}}})
	s, err := Build(l, []Put{{Area: "a", Params: map[string]string{"photo": "id1"}}}, load)
	if err != nil {
		t.Fatal(err)
	}
	check(t, s)
	if len(s.Images) != 2 {
		t.Fatalf("%d rasm, 2 kutilgandi (bir fayl bir marta)", len(s.Images))
	}
	c := s.Rows[0].Cells
	if c[0].ImageKey == "" || c[0].ImageKey != s.Rows[1].Cells[0].ImageKey || c[1].ImageKey == "" || c[0].Image != "" {
		t.Errorf("rasm kalitlari: %+v", c)
	}
	if s.Rows[1].Cells[1].ImageKey != "" || s.Rows[2].Cells[0].ImageKey != "" {
		t.Error("öqilmagan yoki böş rasm böş katak bölişi kerak")
	}
	if w := s.Images[c[0].ImageKey].W; w != 449 { // 38 mm, 300 dpi
		t.Errorf("kiçraytirilgan en %d", w)
	}
	if h := s.Rows[0].Height; h != autoImageHeight+2*cellPad {
		t.Errorf("avto balandlik %.2f", h)
	}
	if s.Rows[1].Height != 15 {
		t.Errorf("berilgan balandlik özgardi: %.2f", s.Rows[1].Height)
	}
}

func TestJPEGOrientation(t *testing.T) {
	m := image.NewNRGBA(image.Rect(0, 0, 40, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 40; x++ {
			m.Set(x, y, color.NRGBA{uint8(255 * (x / 20)), 0, 0, 255}) // öng yarmi qizil
		}
	}
	var b bytes.Buffer
	_ = jpeg.Encode(&b, m, nil)
	exif := []byte("Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00")
	seg := binary.BigEndian.AppendUint16([]byte{0xFF, 0xE1}, uint16(len(exif)+2))
	data := append(append(append([]byte{}, b.Bytes()[:2]...), append(seg, exif...)...), b.Bytes()[2:]...)
	img, err := prepareImage(data, 1000)
	if err != nil || img.W != 20 || img.H != 40 {
		t.Fatalf("burilgan ölçam: %+v %v", img, err)
	}
	out, _ := jpeg.Decode(bytes.NewReader(img.Data))
	if r, _, _, _ := out.At(10, 35).RGBA(); r < 0x8000 {
		t.Error("6-yönaliş: öng tomon pastga tuşişi kerak")
	}
	for _, cut := range [][]byte{data[:12], data[:24], data[:30], {0xFF, 0xD8}, nil} {
		_ = jpegOrientation(cut)
	}
}
