package api

import (
	"net/http"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Ixtiyoriy (optional: true) parametr berilmasa ishlov ishlaydi: matn - "", qolganlari - qiymatsiz. Majburiy parametr
// yo'qligi avvalgidek 400 (C-F47, 2026-12-27).
func TestProcessor_OptionalParams(t *testing.T) {
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/goods.yaml": rvFile("kind: catalog\nname: Goods\nattributes:\n  - {name: title, type: string, length: 200}\n"),
		"processors/p.yaml": rvFile("kind: processor\nname: P\nparams:\n  - {name: must, type: string, length: 50}\n" +
			"  - {name: note, type: string, length: 50, optional: true}\n  - {name: n, type: int, optional: true}\n" +
			"  - {name: good, type: ref, ref: Catalog.Goods, optional: true}\n  - {name: file, type: file, optional: true}\n" +
			"script_inline: |\n  log(params.must + \"|\" + params.note + \"|\" + string(is_undefined(params.n)) + \"|\" + string(is_undefined(params.good)) + \"|\" + string(is_undefined(params.file)))\n"),
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	ts := testServerSQLiteReg(t, reg, nil, nil)
	url := ts.URL + "/api/v1/processors/P/run"
	run := func(params map[string]any) (int, any) {
		resp, out := doJSON(t, http.MethodPost, url, map[string]any{"params": params})
		if l, _ := out["log"].([]any); len(l) == 1 {
			return resp.StatusCode, l[0]
		}
		return resp.StatusCode, out
	}
	if code, l := run(map[string]any{"must": "a"}); code != http.StatusOK || l != "a||true|true|true" {
		t.Errorf("ixtiyoriylarsiz: %d %v", code, l)
	}
	if code, l := run(map[string]any{"must": "a", "note": nil, "n": nil, "good": nil, "file": nil}); code != http.StatusOK || l != "a||true|true|true" {
		t.Errorf("null bilan: %d %v", code, l)
	}
	if code, l := run(map[string]any{"must": "a", "note": "b", "n": 5}); code != http.StatusOK || l != "a|b|false|true|true" {
		t.Errorf("qiymat bilan: %d %v", code, l)
	}
	if code, l := run(map[string]any{"note": "b"}); code != http.StatusBadRequest {
		t.Errorf("majburiy parametr yo'q: %d %v", code, l)
	}
}
