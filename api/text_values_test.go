package api

import (
	"net/http"
	"testing"
	"testing/fstest"
)

// C-F28, C-F29, C-F30: matn va son qoidalari ikkala bazada bir xil.
func TestValues_NULSpacesRounding(t *testing.T) {
	reg := rvLoad(t, fstest.MapFS{
		"catalogs/goods.yaml": rvFile("kind: catalog\nname: Goods\nattributes:\n  - {name: title, type: string, length: 50}\n" +
			"  - {name: note, type: string, length: 50, optional: true}\n  - {name: price, type: decimal, precision: 15, scale: 2}\n"),
		"documents/inv.yaml": rvFile("kind: document\nname: Inv\nheader:\n  - {name: comment, type: string, length: 50}\ntabular_sections:\n  rows:\n" +
			"    - {name: item, type: string, length: 20}\n    - {name: quantity, type: decimal, precision: 15, scale: 3}\n"),
	})
	for _, b := range rvBackends() {
		t.Run(b.name, func(t *testing.T) {
			u := b.open(t, reg, nil).URL + "/api/v1/"
			for _, c := range []struct {
				name string
				body map[string]any
				code string
			}{
				{"NUL", map[string]any{"title": "a\x00b", "price": "1"}, ""},
				{"ixtiyoriyda NUL", map[string]any{"title": "a", "note": "\x00", "price": "1"}, ""},
				{"faqat böş joy", map[string]any{"title": " \t ", "price": "1"}, "required"},
			} {
				resp, body := doJSON(t, http.MethodPost, u+"catalogs/Goods", c.body)
				if resp.StatusCode != http.StatusBadRequest {
					t.Errorf("%s: %d %v", c.name, resp.StatusCode, body)
				}
				info, _ := body["info"].(map[string]any)
				if f, _ := info["field"].(map[string]any); c.code != "" && f["reason"] != c.code {
					t.Errorf("%s: maydon izohi %v, kutilgan %q", c.name, body, c.code)
				}
			}
			for sent, want := range map[string]string{"10.555": "10.56", "-10.555": "-10.56", "7": "7.00", "1.004": "1.00"} {
				resp, made := doJSON(t, http.MethodPost, u+"catalogs/Goods", map[string]any{"title": "x", "note": "  ", "price": sent})
				if resp.StatusCode != http.StatusCreated {
					t.Fatalf("%s: %d %v", sent, resp.StatusCode, made)
				}
				_, got := doJSON(t, http.MethodGet, u+"catalogs/Goods/"+made["id"].(string), nil)
				if made["price"] != want || got["price"] != want {
					t.Errorf("%s: javobda %v, bazada %v, kutilgan %s", sent, made["price"], got["price"], want)
				}
				if resp, body := doJSON(t, http.MethodPut, u+"catalogs/Goods/"+made["id"].(string), map[string]any{"title": "  ", "version": got["version"]}); resp.StatusCode != http.StatusBadRequest {
					t.Errorf("tahrirda böş joy: %d %v", resp.StatusCode, body)
				}
			}
			row := func(item string) map[string]any {
				return map[string]any{"header": map[string]any{"comment": "c"}, "sections": map[string]any{"rows": []any{map[string]any{"item": item, "quantity": "1"}}}}
			}
			for item, code := range map[string]int{"   ": 400, "a\x00": 400, "a": 201} {
				if resp, body := doJSON(t, http.MethodPost, u+"documents/Inv", row(item)); resp.StatusCode != code {
					t.Errorf("hujjat qatori %q: %d %v, kutilgan %d", item, resp.StatusCode, body, code)
				}
			}
		})
	}
}
