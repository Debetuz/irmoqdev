package api

import (
	"net/http"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// "Еще больше возможностей" (2026-12-12): öçiq opsiya yaşirgan obyekt va maydonlar /metadata'da yöq,
// yoqilgandan keyin bor; API obyektning özini rad etmaydi.
func TestSQLite_Features_HideAndShow(t *testing.T) {
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/c.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Chars\nattributes:\n  - {name: title, type: string, length: 50}\n")},
		"documents/d.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: Sale\nheader:\n" +
			"  - {name: note, type: string, length: 20, optional: true}\n  - {name: total, type: string, length: 20}\n" +
			"form:\n  groups:\n    - {title: Main, fields: [note, total]}\n" +
			"tabular_sections:\n  rows:\n    - {name: ch, type: ref, ref: Catalog.Chars, optional: true}\n    - {name: qty, type: decimal, precision: 10, scale: 2}\n")},
		"constants/c.yaml": &fstest.MapFile{Data: []byte("kind: constants\nconstants:\n  - name: use_chars\n    type: bool\n    default: false\n" +
			"    feature:\n      group: {ru: \"Товары\"}\n      hides: [Catalog.Chars, Document.Sale.rows.ch, Document.Sale.note]\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	ts := testServerSQLiteReg(t, reg, nil, nil)
	base := ts.URL + "/api/v1"
	look := func() (catalogs int, header, rows []string, groupFields []any, feat map[string]any) {
		t.Helper()
		_, m := doJSON(t, http.MethodGet, base+"/metadata", nil)
		catalogs = len(m["catalogs"].([]any))
		d := m["documents"].([]any)[0].(map[string]any)
		for _, f := range d["header"].([]any) {
			header = append(header, f.(map[string]any)["name"].(string))
		}
		for _, f := range d["sections"].([]any)[0].(map[string]any)["fields"].([]any) {
			rows = append(rows, f.(map[string]any)["name"].(string))
		}
		groupFields = d["form"].(map[string]any)["groups"].([]any)[0].(map[string]any)["fields"].([]any)
		feat = m["features"].([]any)[0].(map[string]any)
		return
	}
	c, hdr, rows, gf, feat := look()
	if c != 0 || len(hdr) != 1 || hdr[0] != "total" || len(rows) != 1 || rows[0] != "qty" || len(gf) != 1 || feat["value"] != false {
		t.Fatalf("öçiq: catalogs=%d header=%v rows=%v form=%v feat=%v", c, hdr, rows, gf, feat)
	}
	// Faqat interfeys: ma'lumotnoma API orqali işlaydi.
	if resp, b := doJSON(t, http.MethodPost, base+"/catalogs/Chars", map[string]any{"title": "Qizil"}); resp.StatusCode != http.StatusCreated {
		t.Fatalf("API: %d %v", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodPut, base+"/constants", map[string]any{"values": map[string]any{"use_chars": true}, "version": 0}); resp.StatusCode != http.StatusOK {
		t.Fatalf("yoqiş: %d %v", resp.StatusCode, b)
	}
	c, hdr, rows, gf, feat = look()
	if c != 1 || len(hdr) != 2 || len(rows) != 2 || len(gf) != 2 || feat["value"] != true {
		t.Fatalf("yoqiq: catalogs=%d header=%v rows=%v form=%v feat=%v", c, hdr, rows, gf, feat)
	}
}
