package api

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/xlsx"
	"github.com/Debetuz/irmoqdev/metadata"
)

// Çop şakli va Excel'dagi havola nomi foydalanuvçining öz huquqi bilan olinadi (Codex topilmasi, 2026-12-27). Avval nomlar
// butun jadvaldan tekşiruvsiz öqilardi: hujjatni öqiy oladigan odam öziga yopiq maʼlumotnoma, qator, yaşirin nom maydoni,
// hujjat raqami yoki hisob nomini çop etib bilib olardi.
func refLabelReg(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	var tpl bytes.Buffer
	if err := xlsx.Write(&tpl, "Blank", []string{"X"}, [][]xlsx.Cell{{{Text: "xitem={item}"}, {Text: "xacc={account}"}, {Text: "xbase={base}"}, {Text: "xrow={rows.item}"}}}); err != nil {
		t.Fatal(err)
	}
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	role := func(name, perms, extra string) *fstest.MapFile {
		return f("kind: role\nname: " + name + "\npermissions:\n  documents:\n    Sale: [read]\n" + perms + "  reports: {\"*\": [run]}\n  registers: {Stock: [read]}\n" + extra)
	}
	all := "    Order: [read]\n  catalogs:\n    Items: [read]\n  charts:\n    Main: [read]\n"
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/items.yaml": f("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: code, type: string, length: 20}\n" +
			"  - {name: region, type: string, length: 20}\n"),
		"charts/main.yaml":     f("kind: chart_of_accounts\nname: Main\naccounts:\n  - {name: cash, code: \"5010\", title: \"Kassa\"}\n"),
		"documents/order.yaml": f("kind: document\nname: Order\nheader:\n  - {name: item, type: ref, ref: Catalog.Items}\nnumbering:\n  prefix: \"ORD-\"\n"),
		"registers/stock.yaml": f("kind: register\nname: Stock\ntype: balance\nlock_order: [item]\ndimensions:\n  - {name: item, type: ref, ref: Catalog.Items}\nresources:\n  - {name: quantity, type: decimal, precision: 15, scale: 3}\n"),
		"reports/now.yaml":     f("kind: report\nname: StockNow\nsource: Register.Stock\ncolumns: [item, quantity]\n"),
		"reports/turn.yaml": f("kind: report\nname: StockTurn\nsource: RegisterTurnover.Stock\nperiod: month\ngroup_by: [item, period]\ntotals: [quantity_receipt]\n" +
			"pivot: {field: item, value: quantity_receipt}\n"),
		"templates/x.xlsx": {Data: tpl.Bytes()},
		"documents/sale.yaml": f("kind: document\nname: Sale\nheader:\n  - {name: item, type: ref, ref: Catalog.Items}\n  - {name: account, type: ref, ref: ChartOfAccounts.Main}\n" +
			"  - {name: base, type: ref, ref: Document.Order}\ntabular_sections:\n  rows:\n    - {name: item, type: ref, ref: Catalog.Items}\n" +
			"post_registers: [Stock]\nscript_inline: |\n  movements.Stock.add({item: header.item, quantity: decimal(\"1\"), movement_kind: \"receipt\"})\n" +
			"print_forms:\n  - name: Blank\n    template: templates/x.xlsx\n  - name: Page\n    html: \"<p>hitem={{.Header.item}};hacc={{.Header.account}};hbase={{.Header.base}};</p>\"\n" +
			"  - name: Sheet\n    layout:\n      columns: [60, 60, 60]\n      areas:\n        - name: a\n          rows:\n" +
			"            - cells: [{text: \"sitem={item}\"}, {text: \"sacc={account}\"}, {text: \"sbase={base}\"}]\n"),
		"roles/full.yaml":   role("Full", all, ""),
		"roles/noread.yaml": role("NoRead", "", ""),
		"roles/rowed.yaml":  role("Rowed", all, "row_access:\n  catalogs:\n    Items:\n      - {field: region, user_attr: region}\n"),
		"roles/masked.yaml": role("Masked", all, "hidden_fields:\n  catalogs:\n    Items: [title]\n"),
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_RefLabelAccess(t *testing.T) {
	path := filepath.Join(t.TempDir(), "auth.json")
	runRefLabelAccess(t, testServerSQLiteReg(t, refLabelReg(t), nil, func(s *Server) { s.AuthPath = path }))
}

func TestIntegration_RefLabelAccess(t *testing.T) {
	path := filepath.Join(t.TempDir(), "auth.json")
	runRefLabelAccess(t, testServerPostgresReg(t, refLabelReg(t), nil, func(s *Server) { s.AuthPath = path }))
}

func runRefLabelAccess(t *testing.T, ts *httptest.Server) {
	base := ts.URL + "/api/v1/"
	const pw = "correct-horse-1"
	call := func(method, token, path string, body map[string]any) map[string]any {
		t.Helper()
		code, m := rbacCall(t, method, base+path, token, body)
		if code/100 != 2 {
			t.Fatalf("%s %s: %d %v", method, path, code, m)
		}
		return m
	}
	call("POST", "", "auth/setup", map[string]any{"username": "lblboss", "password": pw})
	admin := rbacLogin(t, ts.URL, "lblboss", pw)
	item := call("POST", admin, "catalogs/Items", map[string]any{"title": "Maxfiynom", "code": "K-77", "region": "south"})["id"].(string)
	_, chart := rbacCallList(t, base+"charts/Main", admin)
	order := call("POST", admin, "documents/Order", map[string]any{"header": map[string]any{"item": item}})["id"].(string)
	number := call("GET", admin, "documents/Order/"+order, nil)["header"].(map[string]any)["number"].(string)
	sale := call("POST", admin, "documents/Sale", map[string]any{"header": map[string]any{"item": item, "account": chart[0]["id"], "base": order},
		"sections": map[string]any{"rows": []map[string]any{{"item": item}}}})["id"].(string)
	call("POST", admin, "documents/Sale/"+sale+"/post", map[string]any{})

	raw := func(token, path string) []byte {
		t.Helper()
		req, _ := http.NewRequest("GET", base+path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %s", path, resp.StatusCode, b)
		}
		return b
	}
	excel := func(token, path string) string {
		t.Helper()
		grid, err := xlsx.Read(raw(token, path), 100)
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprint(grid)
	}
	short := "…" + item[len(item)-8:]
	for _, c := range []struct {
		role              string
		label, acc, order string // çop etilgan nom; böş - yopiq
	}{
		{"", "Maxfiynom", "5010 Kassa", number},
		{"Full", "Maxfiynom", "5010 Kassa", number},
		{"NoRead", "", "", ""},
		{"Rowed", "", "5010 Kassa", number},
		{"Masked", "K-77", "5010 Kassa", number}, // ekrandagi kabi: nom yaşirin bölsa keyingi matn maydoni
	} {
		tok := admin
		if c.role != "" {
			call("POST", admin, "users", map[string]any{"name": "lbl" + c.role, "password": pw, "roles": []string{c.role}, "attrs": map[string]string{"region": "north"}})
			tok = rbacLogin(t, ts.URL, "lbl"+c.role, pw)
		}
		page := string(raw(tok, "documents/Sale/"+sale+"/print.html?form=Page"))
		sheet := string(raw(tok, "documents/Sale/"+sale+"/print-sheet?form=Sheet"))
		blank := excel(tok, "documents/Sale/"+sale+"/print/Blank")
		for what, x := range map[string][2]string{
			"html":  {page, "hitem=" + c.label + ";hacc=" + c.acc + ";hbase=" + c.order + ";"},
			"maket": {sheet, `"sitem=` + c.label + `"`}, "maket hisob": {sheet, `"sacc=` + c.acc + `"`}, "maket hujjat": {sheet, `"sbase=` + c.order + `"`},
			"excel blanki": {blank, "xitem=" + c.label + " xacc=" + c.acc + " xbase=" + c.order + " xrow=" + c.label},
		} {
			if !strings.Contains(x[0], x[1]) {
				t.Errorf("%q, %s: %q kutilgan: %s", c.role, what, x[1], x[0])
			}
		}
		// Excel'ga eksport: yopiq havola ekrandagi kabi qisqa id bilan.
		inTable := c.label
		if inTable == "" {
			inTable = short
		}
		list := excel(tok, "documents/Sale?format=xlsx")
		out := map[string]string{"röyxat": list}
		if c.role != "Rowed" && c.role != "Masked" { // sörovli hisobot çeklangan foydalanuvçiga umuman berilmaydi
			out["hisobot"] = excel(tok, "reports/StockNow?format=xlsx")
		}
		for what, x := range out {
			if !strings.Contains(x, inTable) || (c.label != "Maxfiynom" && strings.Contains(x, "Maxfiynom")) {
				t.Errorf("%q, %s: %q kutilgan: %s", c.role, what, inTable, x)
			}
		}
		// Yoyma (pivot) hisobotda nom ustun sarlavhasiga çiqadi: huquq u yerda ham boşqa joylardagi kabi.
		const pivot = "?_group=item,movement_kind&_totals=quantity&_pivot=item"
		for what, x := range map[string]string{"yoyma ekranda": string(raw(tok, "reports/StockNow"+pivot)), "yoyma Excel": excel(tok, "reports/StockNow"+pivot+"&format=xlsx"),
			"davr yoymasi": string(raw(tok, "reports/StockTurn"))} {
			if !strings.Contains(x, inTable) || (c.label != "Maxfiynom" && strings.Contains(x, "Maxfiynom")) {
				t.Errorf("%q, %s: sarlavhada %q kutilgan: %s", c.role, what, inTable, x)
			}
		}
		if c.acc == "" && (strings.Contains(list, "Kassa") || strings.Contains(list, number)) {
			t.Errorf("%q: röyxatda yopiq hisob yoki hujjat raqami: %s", c.role, list)
		}
	}
}
