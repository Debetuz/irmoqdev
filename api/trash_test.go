package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// B39 (2026-12-01): savat va belgilanganlarni o'chirish (havolalar tekshiruvi bilan).

func TestSQLite_Trash(t *testing.T)      { runTrash(t, testServerSQLiteSavdo(t)) }
func TestIntegration_Trash(t *testing.T) { runTrash(t, testServerPostgresSavdo(t)) }

func runTrash(t *testing.T, ts *httptest.Server) {
	mk := func(cat string, body map[string]any) string {
		t.Helper()
		resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/"+cat, body)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", cat, resp.StatusCode, got)
		}
		return got["id"].(string)
	}
	mark := func(kind, name, id string) {
		t.Helper()
		if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/"+kind+"/"+name+"/"+id+"/deletion-mark", map[string]any{"deleted": true}); resp.StatusCode >= 300 {
			t.Fatalf("mark %s: %d %v", name, resp.StatusCode, b)
		}
	}
	unit := mk("Units", map[string]any{"title": "dona"})
	unused := mk("Units", map[string]any{"title": "kg"})
	item := mk("Items", map[string]any{"title": "Daftar", "sku": "D", "unit": unit})
	wh := mk("Warehouses", map[string]any{"title": "Asosiy"})
	sup := mk("Counterparties", map[string]any{"title": "T", "tin": "100000001"})
	resp, p := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Purchase", map[string]any{
		"header": map[string]any{"supplier": sup, "warehouse": wh}, "sections": map[string]any{"rows": []map[string]any{{"item": item, "quantity": "1", "price": "10.00", "amount": "10.00"}}}})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("Purchase: %d %v", resp.StatusCode, p)
	}
	doc := p["id"].(string)

	mark("catalogs", "Units", unit)
	mark("catalogs", "Units", unused)
	mark("catalogs", "Items", item)
	_, list := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/trash", nil)
	if len(list) != 3 {
		t.Fatalf("savat: %v", list)
	}

	del := func(items ...map[string]any) map[string]any {
		t.Helper()
		resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/trash/delete", map[string]any{"items": items})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("delete: %d %v", resp.StatusCode, got)
		}
		return got
	}
	it := func(kind, name, id string) map[string]any {
		return map[string]any{"kind": kind, "name": name, "id": id}
	}

	// Birlik: tovar havola qiladi (tovar ham belgilangan), tovarga hujjat qatori havola qiladi -> ikkalasi qoladi;
	// ishlatilmagan birlik o'chadi.
	got := del(it("catalog", "Units", unit), it("catalog", "Units", unused), it("catalog", "Items", item))
	if n := len(got["deleted"].([]any)); n != 1 {
		t.Fatalf("o'chirilgan = %v", got)
	}
	blocked := got["blocked"].([]any)
	if len(blocked) != 2 {
		t.Fatalf("bloklangan = %v", blocked)
	}
	for _, b := range blocked {
		if refs, _ := b.(map[string]any)["refs"].([]any); len(refs) == 0 {
			t.Errorf("havola ko'rsatilmadi: %v", b)
		}
	}
	// Hujjatni belgilab o'chirsak - tovar va birlik bir so'rovda ketma-ket o'chadi.
	mark("documents", "Purchase", doc)
	got = del(it("document", "Purchase", doc), it("catalog", "Units", unit), it("catalog", "Items", item))
	if n := len(got["deleted"].([]any)); n != 3 {
		t.Fatalf("zanjir o'chirilmadi: %v", got)
	}
	if resp, _ := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/Purchase/"+doc, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("hujjat qoldi: %d", resp.StatusCode)
	}
	// Belgilanmagan obyekt o'chirilmaydi.
	got = del(it("catalog", "Warehouses", wh))
	if len(got["deleted"].([]any)) != 0 || len(got["blocked"].([]any)) != 1 {
		t.Errorf("belgilanmagan: %v", got)
	}
	if _, list = doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/trash", nil); len(list) != 0 {
		t.Errorf("savat bo'sh emas: %v", list)
	}
}
