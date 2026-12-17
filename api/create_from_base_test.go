package api

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
)

// `interactive_create: false` (2026-12-17): Sale faqat Receipt asosida yaratiladi; qölda yaratiş -
// rolida `create` bo'lgan foydalanuvçi yoki administrator.

func createFromBaseSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	dir := filepath.Join(testutil.TempDir(t), "schema")
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("..", "cmd", "irmoqdemo", "schema"))); err != nil {
		t.Fatal(err)
	}
	sale := filepath.Join(dir, "documents", "sale.yaml")
	b, err := os.ReadFile(sale)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sale, append(b, []byte("\ninteractive_create: false\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	roles := map[string]string{
		"sales_clerk.yaml":   "kind: role\nname: SalesClerk\npermissions:\n  documents:\n    Sale: [read, write, post]\n    Receipt: [read]\n",
		"sales_manager.yaml": "kind: role\nname: SalesManager\npermissions:\n  documents:\n    Sale: [read, write, post, create]\n    Receipt: [read]\n",
	}
	for f, src := range roles {
		if err := os.WriteFile(filepath.Join(dir, "roles", f), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	reg, err := metadata.LoadDir(dir)
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	if d, _ := reg.Document("Sale"); d.InteractiveCreate {
		t.Fatal("Sale.InteractiveCreate false bo'lishi kerak")
	}
	if d, _ := reg.Document("Receipt"); !d.InteractiveCreate {
		t.Fatal("Receipt.InteractiveCreate standart true")
	}
	return reg
}

func TestCreateFromBase(t *testing.T) {
	authPath := filepath.Join(testutil.TempDir(t), "auth.json")
	ts := testServerSQLiteReg(t, createFromBaseSchema(t), fixedNow, func(s *Server) { s.AuthPath = authPath })
	base := ts.URL
	const pw = "correct-horse-1"

	// Ochiq rejimda (administrator kabi) hamma narsa mumkin - avval maʼlumot tayyorlanadi.
	_, unit := doJSON(t, http.MethodPost, base+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	_, item := doJSON(t, http.MethodPost, base+"/api/v1/catalogs/Items", map[string]any{"title": "A", "unit": unit["id"], "price": "10.00"})
	cp := demoCounterparty(t, ts, "Alfa")
	resp, rec := doJSON(t, http.MethodPost, base+"/api/v1/documents/Receipt", map[string]any{
		"header":   map[string]any{"supplier": cp},
		"sections": map[string]any{"rows": []map[string]any{{"item": item["id"], "quantity": "2.000", "price": "10.00"}}},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("Receipt: %d %v", resp.StatusCode, rec)
	}
	recID := rec["id"].(string)

	for _, u := range []map[string]any{
		{"name": "boss", "password": pw},
		{"name": "clerk", "password": pw, "roles": []string{"SalesClerk"}},
		{"name": "manager", "password": pw, "roles": []string{"SalesManager"}},
	} {
		tok := ""
		if u["name"] != "boss" {
			tok = rbacLogin(t, base, "boss", pw)
		}
		if code, b := rbacCall(t, "POST", base+"/api/v1/users", tok, u); code != http.StatusCreated {
			t.Fatalf("foydalanuvçi %v: %d %v", u["name"], code, b)
		}
	}
	admin, clerk, manager := rbacLogin(t, base, "boss", pw), rbacLogin(t, base, "clerk", pw), rbacLogin(t, base, "manager", pw)

	saleBody := func(extra map[string]any) map[string]any {
		b := map[string]any{
			"header":   map[string]any{"customer": cp},
			"sections": map[string]any{"rows": []map[string]any{{"item": item["id"], "quantity": "1.000", "price": "10.00"}}},
		}
		for k, v := range extra {
			b[k] = v
		}
		return b
	}
	create := func(tok string, extra map[string]any, want int, wantCode string) {
		t.Helper()
		code, b := rbacCall(t, "POST", base+"/api/v1/documents/Sale", tok, saleBody(extra))
		if code != want || (wantCode != "" && b["code"] != wantCode) {
			t.Errorf("Sale yaratiş %v: %d %v (kutilgan %d %s)", extra, code, b, want, wantCode)
		}
	}

	// Qölda: clerk - yo'q, manager va admin - bor.
	create(clerk, nil, http.StatusForbidden, "create_from_base")
	create(manager, nil, http.StatusCreated, "")
	create(admin, nil, http.StatusCreated, "")
	// Asos belgisi bilan clerk ham yaratadi.
	create(clerk, map[string]any{"based_on": map[string]any{"source": "Receipt", "source_id": recID}}, http.StatusCreated, "")
	// Notöğri belgi: mavjud bo'lmagan manba, e'lon qilinmagan tur, bo'ş id.
	create(clerk, map[string]any{"based_on": map[string]any{"source": "Receipt", "source_id": "11111111-1111-1111-1111-111111111111"}}, http.StatusForbidden, "create_from_base")
	create(clerk, map[string]any{"based_on": map[string]any{"source": "Sale", "source_id": recID}}, http.StatusForbidden, "create_from_base")
	create(clerk, map[string]any{"based_on": map[string]any{"source": "Receipt"}}, http.StatusForbidden, "create_from_base")
	create(clerk, map[string]any{"based_on": "Receipt"}, http.StatusBadRequest, "")

	// /metadata: can_create.
	canCreate := func(tok string) any {
		_, m := rbacCall(t, "GET", base+"/api/v1/metadata", tok, nil)
		for _, d := range m["documents"].([]any) {
			if dm := d.(map[string]any); dm["name"] == "Sale" {
				return dm["can_create"]
			}
		}
		return nil
	}
	if canCreate(clerk) != false || canCreate(manager) != true || canCreate(admin) != true {
		t.Errorf("can_create: clerk=%v manager=%v admin=%v", canCreate(clerk), canCreate(manager), canCreate(admin))
	}
}
