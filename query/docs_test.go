package query

import (
	"os"
	"strings"
	"testing"
)

// readDocsBlocks — docs/query_examples.md dagi barcha ```irmoq bloklari.
func readDocsBlocks(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile("../docs/query_examples.md")
	if err != nil {
		t.Skipf("hujjat topilmadi: %v", err)
	}
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	var blocks, cur []string
	in := false
	for _, ln := range lines {
		switch {
		case !in && strings.TrimSpace(ln) == "```irmoq":
			in, cur = true, nil
		case in && strings.TrimSpace(ln) == "```":
			in = false
			blocks = append(blocks, strings.Join(cur, "\n"))
		case in:
			cur = append(cur, ln)
		}
	}
	return blocks
}

// Hujjatdagi barcha irmoq bloklari parser bilan o'qilishi kerak — hujjat va til bir-biridan uzoqlashib ketmasligi uchun.
func TestDocsExamplesParse(t *testing.T) {
	blocks := readDocsBlocks(t)
	for _, src := range blocks {
		q, err := Parse(src)
		if err != nil {
			t.Errorf("query_examples.md bloki o'qilmadi: %v\n%s", err, src)
			continue
		}
		if _, err := Parse(Format(q)); err != nil {
			t.Errorf("blok Format'dan keyin o'qilmadi: %v", err)
		}
	}
	if len(blocks) < 4 {
		t.Errorf("hujjatda kamida 4 ta irmoq bloki bo'lishi kerak, topildi %d", len(blocks))
	}
}
