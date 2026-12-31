package query

import (
	"context"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/storage"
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

// Hujjat "bajarib köradi" deydi - bloklar demo sxemada ikkala backend'da haqiqatan bajariladi va natija bir xil.
func TestDocsExamplesRun(t *testing.T) {
	reg := demoReg(t)
	backends := setupBackends(t, reg)
	all := map[string]any{"MinPrice": "10.50", "AsOf": "2026-09-30T23:59:59Z", "From": "2026-01-01T00:00:00Z", "To": "2026-12-31T00:00:00Z",
		"Rows": []any{map[string]any{"item": itemID(1), "qty": "1000000"}, map[string]any{"item": itemID(2), "qty": "0"}}}
	for _, src := range readDocsBlocks(t) {
		plan, err := Prepare(src, reg)
		if err != nil {
			t.Errorf("%v\n%s", err, src)
			continue
		}
		args := map[string]any{}
		for _, p := range plan.Params {
			args[p.Name] = all[p.Name]
		}
		var first string
		for i, b := range backends {
			res, err := RunPlan(context.Background(), b.eng, plan, args, storage.QueryOptions{})
			if err != nil {
				t.Errorf("%s: %v\n%s", b.name, err, src)
				continue
			}
			lines := strings.Split(dumpRows(&storage.QueryResult{Columns: res.Columns, Rows: res.Rows}), "\n")
			sort.Strings(lines[1:]) // ORDER BY'siz sörovda qatorlar tartibi belgilanmagan
			got := strings.Join(lines, "\n")
			if i == 0 {
				first = got
			} else if got != first {
				t.Errorf("backend'lar farq qiladi:\n%s\n%s\n%s", src, first, got)
			}
		}
	}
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
