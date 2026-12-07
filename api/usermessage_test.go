package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// user_message(...) (2026-12-07): xabar javob sarlavhasida (X-Irmoq-Messages) va o'tkazish/ishlov javobida.

func userMsgSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\n" +
			"before_write: |\n  if object.title == \"Eski\" { user_message(\"Nom eskirgan, lekin saqlandi\") }\n")},
		"registers/stock.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: Stock\ntype: balance\ndimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\n" +
			"lock_order: [item]\nresources:\n  - name: quantity\n    type: decimal\n    precision: 18\n    scale: 3\n")},
		"documents/in.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: In\nheader:\n  - name: memo\n    type: string\n    length: 20\n" +
			"tabular_sections:\n  rows:\n    - name: item\n      type: ref\n      ref: Catalog.Items\n    - name: quantity\n      type: decimal\n      precision: 18\n      scale: 3\n" +
			"post_registers: [Stock]\nscript_inline: |\n  for r in rows {\n    movements.Stock.add({movement_kind: \"receipt\", item: r.item, quantity: decimal(r.quantity)})\n" +
			"    if decimal(r.quantity) > decimal(\"100\") { user_message(\"Katta miqdor: \" + r.quantity) }\n  }\n" +
			"  if header.memo == \"bad\" { reject(\"rad\") }\n")},
		"processors/hello.yaml": &fstest.MapFile{Data: []byte("kind: processor\nname: Hello\nscript_inline: |\n  user_message(\"Salom\")\n  log(\"ok\")\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_UserMessage(t *testing.T) {
	runUserMessage(t, testServerSQLiteReg(t, userMsgSchema(t), nil, nil))
}
func TestIntegration_UserMessage(t *testing.T) {
	runUserMessage(t, testServerPostgresReg(t, userMsgSchema(t), nil, nil))
}

func headerMsgs(t *testing.T, resp *http.Response) []string {
	t.Helper()
	raw := resp.Header.Get("X-Irmoq-Messages")
	if raw == "" {
		return nil
	}
	s, err := url.QueryUnescape(raw)
	if err != nil {
		t.Fatalf("sarlavha: %v", err)
	}
	var out []string
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		t.Fatalf("sarlavha JSON: %v", err)
	}
	return out
}

func runUserMessage(t *testing.T, ts *httptest.Server) {
	// before_write: yozish o'tadi, xabar sarlavhada.
	resp, item := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": "Eski"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("item: %d %v", resp.StatusCode, item)
	}
	if m := headerMsgs(t, resp); len(m) != 1 || m[0] != "Nom eskirgan, lekin saqlandi" {
		t.Fatalf("before_write xabari = %v", m)
	}
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": "Yangi"})
	if m := headerMsgs(t, resp); m != nil {
		t.Errorf("xabar bo'lmasligi kerak: %v", m)
	}

	// O'tkazish: xabar Commit'dan keyin; rad etilsa - yo'q.
	mk := func(memo string) string {
		resp, d := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/In", map[string]any{
			"header": map[string]any{"memo": memo}, "sections": map[string]any{"rows": []map[string]any{{"item": item["id"], "quantity": "150"}}}})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("doc: %d %v", resp.StatusCode, d)
		}
		return d["id"].(string)
	}
	resp, res := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/In/"+mk("ok")+"/post", map[string]any{"period": "2026-12-01T09:00:00Z"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("post: %d %v", resp.StatusCode, res)
	}
	if m := headerMsgs(t, resp); len(m) != 1 || !strings.HasPrefix(m[0], "Katta miqdor: 150") {
		t.Errorf("post sarlavhasi = %v", m)
	}
	if b, _ := json.Marshal(res["messages"]); !strings.Contains(string(b), "Katta miqdor") {
		t.Errorf("post javobi messages = %v", res["messages"])
	}
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/In/"+mk("bad")+"/post", map[string]any{"period": "2026-12-01T09:00:00Z"})
	if resp.StatusCode != http.StatusUnprocessableEntity || headerMsgs(t, resp) != nil {
		t.Errorf("rad etilgan o'tkazish: %d, xabar %v", resp.StatusCode, headerMsgs(t, resp))
	}

	// Ishlov.
	resp, pr := doJSON(t, http.MethodPost, ts.URL+"/api/v1/processors/Hello/run", map[string]any{"params": map[string]any{}})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("processor: %d %v", resp.StatusCode, pr)
	}
	if m := headerMsgs(t, resp); len(m) != 1 || m[0] != "Salom" {
		t.Errorf("ishlov xabari = %v", m)
	}
}
