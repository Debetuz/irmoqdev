package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// `non_negative: true` (2026-12-19): qoldiq registri resursi manfiy bölmasin - platforma ötkazişda ham, bekor
// qilişda ham tekşiradi (skriptda qöl bilan yozilgan tekşiruvsiz). Asosiy holat: orqa sanali sotuv - kirim 10-sanada,
// sotuv 5-sanada; kirimni bekor qiliş "keyingi hujjat" şartiga körinmaydi, lekin qoldiqni manfiy qiladi.
func nonNegativeFS(flag string) fstest.MapFS {
	doc := func(name, kind string) string {
		return "kind: document\nname: " + name + "\nheader:\n  - {name: note, type: string, length: 50, optional: true}\n" +
			"tabular_sections:\n  rows:\n    - {name: item, type: ref, ref: Catalog.Items}\n    - {name: quantity, type: decimal, precision: 18, scale: 3}\n" +
			"post_registers: [Stock]\nscript_inline: |\n  for row in rows {\n      movements.Stock.add({movement_kind: \"" + kind + "\", item: row.item, quantity: decimal(row.quantity)})\n  }\n"
	}
	return fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n")},
		"registers/stock.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: Stock\ntype: balance\ndimensions:\n  - {name: item, type: ref, ref: Catalog.Items}\n" +
			"lock_order: [item]\nsequence: true\nresources:\n  - {name: quantity, type: decimal, precision: 18, scale: 3" + flag + "}\n")},
		"documents/receipt.yaml": &fstest.MapFile{Data: []byte(doc("Receipt", "receipt"))},
		"documents/sale.yaml":    &fstest.MapFile{Data: []byte(doc("Sale", "expense"))},
	}
}

func TestSQLite_NonNegative(t *testing.T) {
	for _, flag := range []string{", non_negative: true", ""} {
		reg, err := metadata.LoadFS(nonNegativeFS(flag), ".")
		if err != nil {
			t.Fatal(err)
		}
		runNonNegative(t, testServerSQLiteReg(t, reg, nil, nil), flag != "")
	}
}

func TestIntegration_NonNegative(t *testing.T) {
	for _, flag := range []string{", non_negative: true", ""} {
		reg, err := metadata.LoadFS(nonNegativeFS(flag), ".")
		if err != nil {
			t.Fatal(err)
		}
		runNonNegative(t, testServerPostgresReg(t, reg, nil, nil), flag != "")
	}
}

func runNonNegative(t *testing.T, ts *httptest.Server, declared bool) {
	api := ts.URL + "/api/v1/"
	resp, b := doJSON(t, http.MethodPost, api+"catalogs/Items", map[string]any{"title": "Daftar"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("item: %d %v", resp.StatusCode, b)
	}
	item := b["id"].(string)
	create := func(doc, qty string) string {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, api+"documents/"+doc, map[string]any{
			"header": map[string]any{}, "sections": map[string]any{"rows": []map[string]any{{"item": item, "quantity": qty}}},
		})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", doc, resp.StatusCode, b)
		}
		return b["id"].(string)
	}
	post := func(doc, id, period string) (int, map[string]any) {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, api+"documents/"+doc+"/"+id+"/post", map[string]any{"period": period})
		return resp.StatusCode, b
	}
	unpost := func(doc, id string) (int, map[string]any) {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, api+"documents/"+doc+"/"+id+"/unpost", nil)
		return resp.StatusCode, b
	}
	balance := func() string {
		t.Helper()
		resp, rows := doJSONArray(t, http.MethodGet, api+"registers/Stock/balances", nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("balances: %d", resp.StatusCode)
		}
		if len(rows) == 0 {
			return "0"
		}
		return trimDec(rows[0]["resources"].(map[string]any)["quantity"].(string))
	}

	receipt := create("Receipt", "10")
	if code, b := post("Receipt", receipt, "2026-03-10T10:00:00Z"); code != http.StatusOK {
		t.Fatalf("kirim: %d %v", code, b)
	}
	// Orqa sanali sotuv (5-sana): jorij qoldiq 10 - ötadi.
	sale := create("Sale", "10")
	if code, b := post("Sale", sale, "2026-03-05T10:00:00Z"); code != http.StatusOK {
		t.Fatalf("orqa sanali sotuv: %d %v", code, b)
	}

	code, body := unpost("Receipt", receipt)
	if !declared {
		// Eʼlon qilinmagan: avvalgi xatti-harakat - bekor qilinadi, qoldiq manfiy.
		if code != http.StatusNoContent || balance() != "-10" {
			t.Fatalf("eʼlonsiz: %d %v, qoldiq %s", code, body, balance())
		}
		return
	}
	if code != http.StatusUnprocessableEntity || body["code"] != "insufficient_stock" || !strings.Contains(body["error"].(string), "non_negative") {
		t.Fatalf("kirimni bekor qiliş qoldiqni manfiy qilmasligi kerak: %d %v", code, body)
	}
	if balance() != "10" && balance() != "0" {
		t.Fatalf("rad etilgan bekor qilişdan keyin qoldiq özgardi: %s", balance())
	}

	// Ötkazişda ham: qoldiqdan ortiq sotuv skriptda tekşiruvsiz ham rad etiladi.
	over := create("Sale", "1")
	if code, b := post("Sale", over, "2026-03-11T10:00:00Z"); code != http.StatusUnprocessableEntity || b["code"] != "insufficient_stock" {
		t.Fatalf("qoldiqdan ortiq sotuv: %d %v", code, b)
	}

	// Sotuvni (5-sana) bekor qiliş: undan keyin kirim (10-sana) bor, lekin bekor qiliş qoldiqni faqat OŞIRADI -
	// keyingi hujjat töşmaydi (aks holda ikkala hujjat bir-birini töşib qolardi), ketma-ketlik buzilgan deb
	// belgilanadi (FIFO tannarxi uçun qayta ötkaziş kerak).
	if code, b := unpost("Sale", sale); code != http.StatusNoContent {
		t.Fatalf("sotuvni bekor qiliş: %d %v", code, b)
	}
	resp, st := doJSON(t, http.MethodGet, api+"repost", nil)
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(fmt.Sprint(st["sequence_from"]), "2026-03-05") {
		t.Fatalf("ketma-ketlik belgisi qöyilmadi: %d %v", resp.StatusCode, st)
	}
	if code, b := unpost("Receipt", receipt); code != http.StatusNoContent {
		t.Fatalf("kirimni bekor qiliş: %d %v", code, b)
	}
	if got := balance(); got != "0" {
		t.Fatalf("yakuniy qoldiq %s", got)
	}
}
