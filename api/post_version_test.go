package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/posting"
	"github.com/Debetuz/irmoqdev/storage"
)

// 2026-12-19: (a) faqat tabel qismi tahrirlanganda ham hujjat versiyasi oşadi; (b) ötkaziş hujjat mazmuni öqilgan
// versiyaga bog'lanadi - öqiş va ötkaziş orasidagi tahrir eski mazmunni ötkazib yubormaydi.
func postVersionFS() fstest.MapFS {
	return fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n")},
		"registers/stock.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: Stock\ntype: balance\ndimensions:\n  - {name: item, type: ref, ref: Catalog.Items}\n" +
			"lock_order: [item]\nresources:\n  - {name: quantity, type: decimal, precision: 18, scale: 3}\n")},
		"documents/receipt.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: Receipt\nheader:\n  - {name: note, type: string, length: 50, optional: true}\n" +
			"tabular_sections:\n  rows:\n    - {name: item, type: ref, ref: Catalog.Items}\n    - {name: quantity, type: decimal, precision: 18, scale: 3}\n" +
			"post_registers: [Stock]\nscript_inline: |\n  for row in rows {\n      movements.Stock.add({movement_kind: \"receipt\", item: row.item, quantity: decimal(row.quantity)})\n  }\n")},
	}
}

func TestSQLite_PostBoundToReadVersion(t *testing.T) {
	reg, err := metadata.LoadFS(postVersionFS(), ".")
	if err != nil {
		t.Fatal(err)
	}
	var srv *Server
	ts := testServerSQLiteReg(t, reg, nil, func(s *Server) { srv = s })
	runPostBoundToReadVersion(t, ts, srv)
}

func TestIntegration_PostBoundToReadVersion(t *testing.T) {
	reg, err := metadata.LoadFS(postVersionFS(), ".")
	if err != nil {
		t.Fatal(err)
	}
	var srv *Server
	ts := testServerPostgresReg(t, reg, nil, func(s *Server) { srv = s })
	runPostBoundToReadVersion(t, ts, srv)
}

func runPostBoundToReadVersion(t *testing.T, ts *httptest.Server, srv *Server) {
	api := ts.URL + "/api/v1/"
	ctx := context.Background()
	resp, b := doJSON(t, http.MethodPost, api+"catalogs/Items", map[string]any{"title": "Noutbuk"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("item: %d %v", resp.StatusCode, b)
	}
	item := b["id"].(string)
	rows := func(qty string) map[string]any {
		return map[string]any{"rows": []map[string]any{{"item": item, "quantity": qty}}}
	}
	resp, b = doJSON(t, http.MethodPost, api+"documents/Receipt", map[string]any{"header": map[string]any{}, "sections": rows("5.000")})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("hujjat: %d %v", resp.StatusCode, b)
	}
	id := b["id"].(string)
	doc := srv.reg().Documents["Receipt"]
	version := func() int64 {
		t.Helper()
		h, _, err := srv.fetchDocument(ctx, doc, id)
		if err != nil {
			t.Fatal(err)
		}
		return recordVersion(h)
	}

	// (a) Faqat tabel qismi tahriri ham versiyani oshiradi.
	v1 := version()
	staleHeader, staleSections, err := srv.fetchDocument(ctx, doc, id) // "o'tkazish" mazmunni shu yerda o'qidi (5.000)
	if err != nil {
		t.Fatal(err)
	}
	if resp, b := doJSON(t, http.MethodPut, api+"documents/Receipt/"+id, map[string]any{"sections": rows("8.000")}); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("tahrir: %d %v", resp.StatusCode, b)
	}
	if v2 := version(); v2 <= v1 {
		t.Fatalf("faqat tabel qismi tahrirlanganda versiya oshishi kerak: %d -> %d", v1, v2)
	}

	// (b) Eski mazmun bilan o'tkazish rad etiladi, hech narsa yozilmaydi.
	hv := map[string]any{}
	for k, v := range staleHeader.Fields {
		hv[k] = v
	}
	sv := map[string][]map[string]any{}
	for k, r := range staleSections {
		sv[k] = r
	}
	period := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)
	_, err = posting.PostDocument(ctx, srv.reg(), srv.Store, posting.Input{
		Document: doc, DocumentID: id, Period: period, Header: hv, Sections: sv, ExpectVersion: recordVersion(staleHeader),
	})
	if !errors.Is(err, storage.ErrStaleState) {
		t.Fatalf("eskirgan mazmun bilan o'tkazish ErrStaleState berishi kerak, olingani: %v", err)
	}
	h, _, _ := srv.fetchDocument(ctx, doc, id)
	if posted, _ := h.Fields["posted"].(bool); posted {
		t.Fatal("hujjat o'tkazilmagan qolishi kerak")
	}
	if resp, list := doJSONArray(t, http.MethodGet, api+"registers/Stock", nil); resp.StatusCode != http.StatusOK || len(list) != 0 {
		t.Fatalf("harakat yozilmasligi kerak: %d %v", resp.StatusCode, list)
	}

	// Odatdagi yo'l: API o'zi o'qib o'tkazadi - registrga JORIY mazmun (8.000) tushadi.
	if resp, b := doJSON(t, http.MethodPost, api+"documents/Receipt/"+id+"/post", map[string]any{"period": "2026-09-01T10:00:00Z"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("o'tkazish: %d %v", resp.StatusCode, b)
	}
	resp2, list := doJSONArray(t, http.MethodGet, api+"registers/Stock", nil)
	if resp2.StatusCode != http.StatusOK || len(list) != 1 || list[0]["quantity"] != "8.000" {
		t.Fatalf("registrda joriy mazmun bo'lishi kerak: %v", list)
	}
	// O'tkazilgan hujjatni (faqat tabel qismini ham) tahrirlab bo'lmaydi.
	if resp, _ := doJSON(t, http.MethodPut, api+"documents/Receipt/"+id, map[string]any{"sections": rows("9.000")}); resp.StatusCode != http.StatusConflict {
		t.Fatalf("o'tkazilgan hujjat tahriri 409 bo'lishi kerak: %d", resp.StatusCode)
	}
}
