package printdoc

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

func testLayout() *metadata.LayoutDef {
	return &metadata.LayoutDef{
		Page:     metadata.LayoutPage{Size: "A4", Width: 210, Height: 297, Margins: [4]float64{10, 10, 10, 10}},
		Columns:  []float64{10, 100, 30, 40},
		FontSize: 9,
		Areas: []metadata.LayoutArea{
			{Name: "head", Rows: []metadata.LayoutRow{{Cells: []metadata.LayoutCell{{Text: "Hujjat № {number}", Span: 4, Bold: true, Size: 14, Align: "center"}}}}},
			{Name: "row", Each: "rows", Rows: []metadata.LayoutRow{{Cells: []metadata.LayoutCell{
				{Text: "{n}", Span: 1, Border: "all"}, {Text: "{item}", Span: 1, Border: "all"}, {Text: "{qty}", Span: 1, Border: "all", Align: "right"}, {Text: "{x}", Span: 1, Border: "TB", Fill: "#eeeeee"}}}}},
		},
	}
}

func TestBuildAndPDF(t *testing.T) {
	l := testLayout()
	puts := Declarative(l, map[string]string{"number": "SAL-1"}, map[string][]map[string]string{"rows": {
		{"item": "Şakar ğalla ö ç ʼ", "qty": "1 234,50"}, {"item": "Қовун ўрик ғишт ҳа", "qty": "2"}}})
	if len(puts) != 3 || puts[2].Params["n"] != "2" || puts[1].Params["number"] != "SAL-1" {
		t.Fatalf("puts = %+v", puts)
	}
	s, err := Build(l, append(puts, Put{NewPage: true}, Put{Area: "head", Params: map[string]string{"number": "2"}}), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Rows) != 4 || s.Rows[0].Cells[0].Text != "Hujjat № SAL-1" || s.Rows[2].Cells[1].Text != "Қовун ўрик ғишт ҳа" || s.Rows[2].Cells[3].Text != "" || !s.Rows[3].PageBreak {
		t.Fatalf("sheet = %+v", s.Rows)
	}
	if _, err := Build(l, []Put{{Area: "nope"}}, nil); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Fatalf("noma'lum soha: %v", err)
	}
	// Uzun matn ko'p qatorga bo'linadi, sahifa oxirida yangi sahifa.
	var many []Put
	for i := 0; i < 120; i++ {
		many = append(many, Put{Area: "row", Params: map[string]string{"item": strings.Repeat("uzun matn ", 30)}})
	}
	s2, _ := Build(l, many, nil)
	var buf bytes.Buffer
	if err := PDF(s2, &buf); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(buf.Bytes(), []byte("%PDF-")) || bytes.Count(buf.Bytes(), []byte("/Type /Page\n")) < 5 {
		t.Fatalf("pdf: %d bayt, sahifalar %d", buf.Len(), bytes.Count(buf.Bytes(), []byte("/Type /Page\n")))
	}
	buf.Reset()
	if err := PDF(s, &buf); err != nil {
		t.Fatal(err)
	}
	if p := os.Getenv("IRMOQ_PDF_OUT"); p != "" {
		_ = os.WriteFile(p, buf.Bytes(), 0o644)
	}
}
