package api

import (
	"net/http"
	"sort"
	"strings"
	"testing"
)

// Bog'lanişlar sxemasi (2026-12-26): har tur - kamida bitta haqiqiy obyekt bilan, diskdagi holat böyiça.
func TestConfigurator_Relations(t *testing.T) {
	base, _ := refsServer(t)
	for _, f := range []struct{ path, content string }{
		{"catalogs/batches.yaml", "kind: catalog\nname: Lots\nowner: Catalog.PriceItems\nattributes:\n  - {name: title, type: string, length: 50}\n"},
		{"documents/refund.yaml", "kind: document\nname: Refund\nheader:\n  - {name: sale, type: ref, ref: Document.Sale, optional: true}\nbased_on:\n  - {source: Sale, script_inline: \"header.sale = source.id\"}\n"},
		{"reports/by_query.yaml", "kind: report\nname: ByQuery\nquery: |\n  SELECT s.item.title AS title, s.quantity_balance AS quantity FROM register.stock.Balance(&AsOf) AS s\n"},
	} {
		if resp, b := doJSON(t, http.MethodPut, base+"/configurator/file?path="+f.path, map[string]any{"content": f.content}); resp.StatusCode >= 300 {
			t.Fatalf("%s: %d %v", f.path, resp.StatusCode, b)
		}
	}
	resp, b := doJSON(t, http.MethodGet, base+"/configurator/relations", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%d %v", resp.StatusCode, b)
	}
	var got []string
	for _, e := range b["edges"].([]any) {
		e := e.(map[string]any)
		from, to := e["from"].(map[string]any), e["to"].(map[string]any)
		s := from["name"].(string) + " " + e["type"].(string) + " " + to["kind"].(string) + "/" + to["name"].(string)
		if fields, ok := e["fields"].([]any); ok {
			for _, f := range fields {
				s += " " + f.(string)
			}
		}
		got = append(got, s)
	}
	sort.Strings(got)
	want := []string{
		"ByQuery source register/Stock",
		"Lots owner catalog/PriceItems",
		"Refund based_on document/Sale",
		"Refund ref document/Sale sale",
		"Sale ref catalog/PriceItems rows.item",
		"Sale writes register/Stock",
		"Stock ref catalog/PriceItems item",
		"StockNow source register/Stock",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("olindi:\n%s\nkutilgan:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
