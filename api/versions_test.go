package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// O'zgarishlar tarixi - to'liq versiyalar (2026-12-07): demo Items va Sale `history: true`.

func TestSQLite_Versions(t *testing.T) { runVersions(t, testServerSQLiteDemo(t, nil)) }

func TestIntegration_Versions(t *testing.T) { runVersions(t, testServerPostgresDemo(t, nil)) }

func runVersions(t *testing.T, ts *httptest.Server) {
	versions := func(kind, name, id string) (bool, []map[string]any) {
		t.Helper()
		resp, out := doJSON(t, http.MethodGet, ts.URL+"/api/v1/history/"+kind+"/"+name+"/"+id+"/versions", nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("versions: %d %v", resp.StatusCode, out)
		}
		list, _ := out["versions"].([]any)
		vs := make([]map[string]any, len(list))
		for i, x := range list {
			vs[i] = x.(map[string]any)
		}
		return out["enabled"] == true, vs
	}
	field := func(v map[string]any, name string) map[string]any {
		for _, x := range v["fields"].([]any) {
			if m := x.(map[string]any); m["name"] == name {
				return m
			}
		}
		return nil
	}

	_, unit := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	_, cp := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Counterparties", map[string]any{"title": "Xaridor", "tin": "123456789"})

	// Ma'lumotnoma: yaratish va narxni o'zgartirish -> 2 versiya, eng yangisi birinchi.
	_, item := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": "Daftar", "unit": unit["id"], "price": "10.00"})
	itemID := item["id"].(string)
	_, cur := doJSON(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Items/"+itemID, nil)
	if resp, b := doJSON(t, http.MethodPut, ts.URL+"/api/v1/catalogs/Items/"+itemID, map[string]any{"price": "12.50", "version": cur["version"]}); resp.StatusCode/100 != 2 {
		t.Fatalf("PUT: %d %v", resp.StatusCode, b)
	}
	on, vs := versions("catalog", "Items", itemID)
	if !on || len(vs) != 2 || vs[0]["version"] != float64(2) || vs[1]["created"] != true {
		t.Fatalf("Items versiyalari: %v", vs)
	}
	if f := field(vs[0], "price"); f == nil || f["old"] != "10.00" || f["new"] != "12.50" || len(vs[0]["fields"].([]any)) != 1 {
		t.Errorf("narx farqi: %v", vs[0]["fields"])
	}
	if f := field(vs[1], "title"); f == nil || f["new"] != "Daftar" {
		t.Errorf("birinchi versiya maydonlari: %v", vs[1]["fields"])
	}

	// Tarixsiz obyekt: enabled=false, bo'sh ro'yxat.
	if on, vs := versions("catalog", "Units", unit["id"].(string)); on || len(vs) != 0 {
		t.Errorf("Units: %v %v", on, vs)
	}

	// Hujjat: yaratish (2 qator), qatorlarni o'zgartirish, o'tkazish -> 3 versiya.
	_, rec := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Receipt", map[string]any{"header": map[string]any{"supplier": cp["id"]},
		"sections": map[string]any{"rows": []any{map[string]any{"item": itemID, "quantity": "10", "price": "10.00"}}}})
	doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Receipt/"+rec["id"].(string)+"/post", map[string]any{})
	_, sale := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale", map[string]any{"header": map[string]any{"customer": cp["id"]},
		"sections": map[string]any{"rows": []any{
			map[string]any{"item": itemID, "quantity": "1", "price": "15.00"},
			map[string]any{"item": itemID, "quantity": "2", "price": "15.00"}}}})
	saleID := sale["id"].(string)
	if resp, b := doJSON(t, http.MethodPut, ts.URL+"/api/v1/documents/Sale/"+saleID, map[string]any{"sections": map[string]any{"rows": []any{
		map[string]any{"item": itemID, "quantity": "3", "price": "15.00"}}}}); resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		t.Fatalf("PUT hujjat: %d %v", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale/"+saleID+"/post", map[string]any{}); resp.StatusCode != http.StatusOK {
		t.Fatalf("post: %d %v", resp.StatusCode, b)
	}
	_, vs = versions("document", "Sale", saleID)
	if len(vs) != 3 {
		t.Fatalf("Sale versiyalari 3 ta bo'lishi kerak: %v", vs)
	}
	if f := field(vs[0], "posted"); f == nil || f["old"] != false || f["new"] != true {
		t.Errorf("o'tkazish versiyasi: %v", vs[0]["fields"])
	}
	secs, _ := vs[1]["sections"].([]any)
	if len(secs) != 1 {
		t.Fatalf("qatorlar farqi: %v", vs[1])
	}
	sd := secs[0].(map[string]any)
	changed, _ := sd["changed"].([]any)
	removed, _ := sd["removed"].([]any)
	if sd["name"] != "rows" || len(changed) != 1 || len(removed) != 1 {
		t.Errorf("1-qator o'zgardi, 2-qator o'chirildi bo'lishi kerak: %v", sd)
	}
	if added, _ := vs[2]["sections"].([]any)[0].(map[string]any)["added"].([]any); len(added) != 2 {
		t.Errorf("yaratilganda 2 qator qo'shilgan: %v", vs[2]["sections"])
	}

	// Bitta versiyaning to'liq holati.
	resp, one := doJSON(t, http.MethodGet, ts.URL+"/api/v1/history/document/Sale/"+saleID+"/versions/1", nil)
	if rows, _ := one["sections"].(map[string]any)["rows"].([]any); resp.StatusCode != http.StatusOK || len(rows) != 2 {
		t.Errorf("1-versiya: %d %v", resp.StatusCode, one)
	}
	if resp, _ := doJSON(t, http.MethodGet, ts.URL+"/api/v1/history/document/Sale/"+saleID+"/versions/9", nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("yo'q versiya: %d", resp.StatusCode)
	}
}

// Yashirin maydon versiyalardan ham olib tashlanadi; created_at farqlarga kirmaydi.
func TestDecodeVersion_Hidden(t *testing.T) {
	d, err := versionTarget{hidden: map[string]bool{"cost": true}, scope: unrestrictedScope}.decode([]byte(`{"fields":{"title":"A","cost":"5.00","created_at":"x"},"sections":{}}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := d.Fields["cost"]; ok {
		t.Errorf("yashirin maydon qoldi: %v", d.Fields)
	}
	if _, ok := d.Fields["created_at"]; ok || d.Fields["title"] != "A" {
		t.Errorf("maydonlar: %v", d.Fields)
	}
	ch := diffFields([]string{"title"}, map[string]any{"title": "A"}, map[string]any{"title": "B", "z": true}, false)
	if len(ch) != 2 || ch[0].Name != "title" || ch[1].Name != "z" {
		t.Errorf("tartib va farqlar: %+v", ch)
	}
}
