package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Hujjatlar bog'lanişi (2026-12-25): buyurtma -> sotuv -> tölov (tölovda sotuvga havola maydoni YÖQ).

// structureText — daraxt matni: "CustomerOrder(Sale*(CashIn))"; joriy hujjat "*", takror "~".
func structureText(nodes []any) string {
	parts := []string{}
	for _, x := range nodes {
		n := x.(map[string]any)
		s := n["document"].(string)
		if n["current"] == true {
			s += "*"
		}
		if n["repeated"] == true {
			s += "~"
		}
		if kids := n["children"].([]any); len(kids) > 0 {
			s += "(" + structureText(kids) + ")"
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, ", ")
}

func TestSQLite_DocStructure(t *testing.T)      { runDocStructure(t, testServerSQLiteSavdo(t)) }
func TestIntegration_DocStructure(t *testing.T) { runDocStructure(t, testServerPostgresSavdo(t)) }

func runDocStructure(t *testing.T, ts *httptest.Server) {
	mk := func(path string, body map[string]any) string {
		t.Helper()
		resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/"+path, body)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", path, resp.StatusCode, got)
		}
		return got["id"].(string)
	}
	unit := mk("catalogs/Units", map[string]any{"title": "dona"})
	item := mk("catalogs/Items", map[string]any{"title": "Daftar", "sku": "D-1", "unit": unit})
	wh := mk("catalogs/Warehouses", map[string]any{"title": "Ombor"})
	cp := mk("catalogs/Counterparties", map[string]any{"title": "Xaridor", "tin": "100000002"})
	kassa := mk("catalogs/CashAccounts", map[string]any{"title": "Kassa", "kind": "cash"})
	flow := mk("catalogs/CashFlowItems", map[string]any{"title": "Tushum", "kind": "settlements"})
	rows := map[string]any{"rows": []map[string]any{{"item": item, "quantity": "1", "price": "10.00", "amount": "10.00"}}}
	orderRows := map[string]any{"rows": []map[string]any{{"item": item, "quantity": "1", "price": "10.00", "amount": "10.00", "reserve": "1"}}}
	cashBody := func(based any) map[string]any {
		b := map[string]any{"header": map[string]any{"cash_account": kassa, "counterparty": cp, "flow_item": flow, "amount": "10.00", "comment": ""}}
		if based != nil {
			b["based_on"] = based
		}
		return b
	}

	order := mk("documents/CustomerOrder", map[string]any{"header": map[string]any{"date": "2026-01-01T09:00:00Z", "customer": cp, "warehouse": wh}, "sections": orderRows})
	sale := mk("documents/Sale", map[string]any{"header": map[string]any{"date": "2026-01-02T09:00:00Z", "customer": cp, "warehouse": wh, "customer_order": order}, "sections": rows})
	sale2 := mk("documents/Sale", map[string]any{"header": map[string]any{"date": "2026-01-05T09:00:00Z", "customer": cp, "warehouse": wh, "customer_order": order}, "sections": rows})
	mk("documents/Sale", map[string]any{"header": map[string]any{"customer": cp, "warehouse": wh}, "sections": rows}) // boşqa zanjir
	pay := mk("documents/CashIn", cashBody(map[string]any{"source": "Sale", "source_id": sale}))
	lone := mk("documents/CashIn", cashBody(nil))
	mk("documents/CustomerReturn", map[string]any{"header": map[string]any{"customer": cp, "warehouse": wh, "sale": sale2}, "sections": map[string]any{}})

	check := func(doc, id, want string) map[string]any {
		t.Helper()
		resp, got := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/"+doc+"/"+id+"/structure", nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s structure: %d %v", doc, resp.StatusCode, got)
		}
		if text := structureText(got["roots"].([]any)); text != want {
			t.Errorf("%s:\n  %s\nkutilgan\n  %s", doc, text, want)
		}
		return got
	}
	got := check("CashIn", pay, "CustomerOrder(Sale(CashIn*), Sale(CustomerReturn))")
	check("CustomerOrder", order, "CustomerOrder*(Sale(CashIn), Sale(CustomerReturn))")
	check("Sale", sale, "CustomerOrder(Sale*(CashIn), Sale(CustomerReturn))")
	check("CashIn", lone, "CashIn*")
	root := got["roots"].([]any)[0].(map[string]any)
	if root["id"] != order || root["posted"] != false || root["deleted"] != false || !strings.HasPrefix(fmt.Sprint(root["date"]), "2026-01-01T09:00:00") || fmt.Sprint(root["number"]) == "" || got["truncated"] != false {
		t.Errorf("ildiz: %v, truncated=%v", root, got["truncated"])
	}

	// Yaroqsiz asos belgisi hujjatni buzmaydi va bog'laniş yozilmaydi.
	for _, ref := range []map[string]any{{"source": "Purchase", "source_id": sale}, {"source": "Sale", "source_id": "00000000-0000-0000-0000-000000000000"}} {
		check("CashIn", mk("documents/CashIn", cashBody(ref)), "CashIn*")
	}
	if resp, _ := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/Sale/00000000-0000-0000-0000-000000000000/structure", nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("yöq hujjat: %d", resp.StatusCode)
	}

	// Butunlay öçirilgan tölov daraxtdan çiqadi.
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/CashIn/"+pay+"/deletion-mark", map[string]any{"deleted": true}); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("belgilaş: %d %v", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/trash/delete", map[string]any{"items": []map[string]any{{"kind": "document", "name": "CashIn", "id": pay}}}); resp.StatusCode != http.StatusOK {
		t.Fatalf("öçiriş: %d %v", resp.StatusCode, b)
	}
	check("Sale", sale, "CustomerOrder(Sale*, Sale(CustomerReturn))")
}

// Ruxsat: sotuvçi faqat öz xaridorining sotuvini köradi - boşqa sotuv ham, unga yopiq kirim ham körinmaydi.
func TestSQLite_DocStructure_RLS(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	runDocStructureRLS(t, testServerSQLiteDemoWith(t, nil, func(s *Server) { s.AuthPath = authPath }))
}

func TestIntegration_DocStructure_RLS(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	runDocStructureRLS(t, testServerPostgresDemoWith(t, nil, func(s *Server) { s.AuthPath = authPath }))
}

func runDocStructureRLS(t *testing.T, ts *httptest.Server) {
	base, pw := ts.URL, "correct-horse-1"
	rbacCall(t, "POST", base+"/api/v1/users", "", map[string]any{"name": "boss", "password": pw})
	admin := rbacLogin(t, base, "boss", pw)
	cpA, cpB := mkCounterparty(t, base, admin, "A"), mkCounterparty(t, base, admin, "B")
	if code, b := rbacCall(t, "POST", base+"/api/v1/users", admin, map[string]any{"name": "sellerA", "password": pw, "roles": []string{"RegionalSeller"}, "attrs": map[string]string{"customer": cpA}}); code != http.StatusCreated {
		t.Fatalf("user: %d %v", code, b)
	}
	create := func(doc string, body map[string]any) string {
		t.Helper()
		body["sections"] = map[string]any{}
		code, b := rbacCall(t, "POST", base+"/api/v1/documents/"+doc, admin, body)
		if code != http.StatusCreated {
			t.Fatalf("%s: %d %v", doc, code, b)
		}
		return b["id"].(string)
	}
	rec := create("Receipt", map[string]any{"header": map[string]any{"supplier": cpB}})
	link := map[string]any{"source": "Receipt", "source_id": rec}
	saleA := create("Sale", map[string]any{"header": map[string]any{"customer": cpA}, "based_on": link})
	saleB := create("Sale", map[string]any{"header": map[string]any{"customer": cpB}, "based_on": link})

	get := func(token, id string) (int, string) {
		code, b := rbacCall(t, "GET", base+"/api/v1/documents/Sale/"+id+"/structure", token, nil)
		if code != http.StatusOK {
			return code, ""
		}
		return code, structureText(b["roots"].([]any))
	}
	if code, text := get(admin, saleA); text != "Receipt(Sale*, Sale)" {
		t.Errorf("admin: %d %s", code, text)
	}
	seller := rbacLogin(t, base, "sellerA", pw)
	if code, text := get(seller, saleA); text != "Sale*" {
		t.Errorf("sotuvçi: %d %s", code, text)
	}
	if code, text := get(seller, saleB); code != http.StatusNotFound {
		t.Errorf("begona sotuv 404 bölişi kerak: %d %s", code, text)
	}
}

// Havola tabel qismida, bir hujjat ikki otadan (takror - bolalarisiz) va havolalar halqasi.
func TestSQLite_DocStructure_SectionsAndCycle(t *testing.T) {
	reg, err := metadata.LoadFS(fstest.MapFS{
		"documents/a.yaml": {Data: []byte("kind: document\nname: A\nheader:\n  - {name: note, type: string, length: 20}\n  - {name: prev, type: ref, ref: Document.A, optional: true}\n")},
		"documents/b.yaml": {Data: []byte("kind: document\nname: B\nheader:\n  - {name: note, type: string, length: 20}\ntabular_sections:\n  rows:\n    - {name: base, type: ref, ref: Document.A}\n")},
		"documents/c.yaml": {Data: []byte("kind: document\nname: C\nheader:\n  - {name: b, type: ref, ref: Document.B}\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	ts := testServerSQLiteReg(t, reg, nil, nil)
	call := func(method, path string, body map[string]any, want int) map[string]any {
		t.Helper()
		resp, got := doJSON(t, method, ts.URL+"/api/v1/documents/"+path, body)
		if resp.StatusCode != want {
			t.Fatalf("%s %s: %d %v", method, path, resp.StatusCode, got)
		}
		return got
	}
	mk := func(doc, date string, header map[string]any, sections map[string]any) string {
		t.Helper()
		if sections == nil {
			sections = map[string]any{}
		}
		header["date"] = date
		return call("POST", doc, map[string]any{"header": header, "sections": sections}, http.StatusCreated)["id"].(string)
	}
	a1 := mk("A", "2026-01-01T00:00:00Z", map[string]any{"note": "1"}, nil)
	a2 := mk("A", "2026-01-02T00:00:00Z", map[string]any{"note": "2"}, nil)
	b := mk("B", "2026-01-03T00:00:00Z", map[string]any{"note": "b"}, map[string]any{"rows": []map[string]any{{"base": a1}, {"base": a2}, {"base": a1}}})
	c := mk("C", "2026-01-04T00:00:00Z", map[string]any{"b": b}, nil)
	text := func(path string) string {
		t.Helper()
		return structureText(call("GET", path+"/structure", nil, http.StatusOK)["roots"].([]any))
	}
	if got := text("C/" + c); got != "A(B(C*)), A(B~)" {
		t.Errorf("ikki ota: %s", got)
	}
	call("PUT", "A/"+a1, map[string]any{"header": map[string]any{"prev": a2}, "sections": map[string]any{}}, http.StatusNoContent)
	call("PUT", "A/"+a2, map[string]any{"header": map[string]any{"prev": a1}, "sections": map[string]any{}}, http.StatusNoContent)
	if got := text("A/" + a1); got != "A*(A(A*~, B(C)), B~)" {
		t.Errorf("halqa: %s", got)
	}
}
