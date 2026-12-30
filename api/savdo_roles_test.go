package api

import (
	"net/http"
	"path/filepath"
	"testing"
	"time"
)

// "Savdo" rollari (2026-12-01): sotuvchi sotadi, lekin tannarx/foydani ko'rmaydi;
// rahbar hammasini o'qiydi, hujjat kiritmaydi.
func TestSQLite_Savdo_Roles(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	ts := testServerSQLiteSavdoWith(t, func(s *Server) { s.AuthPath = authPath })
	base := ts.URL
	const pw = "correct-horse-1"
	if code, b := rbacCall(t, "POST", base+"/api/v1/users", "", map[string]any{"name": "boss", "password": pw}); code != http.StatusCreated {
		t.Fatalf("admin: %d %v", code, b)
	}
	admin := rbacLogin(t, base, "boss", pw)
	for name, role := range map[string]string{"sotuvchi": "Seller", "rahbar": "Manager", "omborchi": "Storekeeper"} {
		if code, b := rbacCall(t, "POST", base+"/api/v1/users", admin, map[string]any{"name": name, "password": pw, "roles": []string{role}}); code != http.StatusCreated {
			t.Fatalf("%s: %d %v", name, code, b)
		}
	}
	seller := rbacLogin(t, base, "sotuvchi", pw)
	manager := rbacLogin(t, base, "rahbar", pw)
	keeper := rbacLogin(t, base, "omborchi", pw)

	mk := func(token, cat string, body map[string]any) string {
		t.Helper()
		code, b := rbacCall(t, "POST", base+"/api/v1/catalogs/"+cat, token, body)
		if code != http.StatusCreated {
			t.Fatalf("%s: %d %v", cat, code, b)
		}
		return b["id"].(string)
	}
	unit := mk(admin, "Units", map[string]any{"title": "dona"})
	item := mk(admin, "Items", map[string]any{"title": "Daftar", "sku": "D", "unit": unit})
	wh := mk(admin, "Warehouses", map[string]any{"title": "Ombor"})
	sup := mk(admin, "Counterparties", map[string]any{"title": "Ta'minotchi", "tin": "100000001"})
	cus := mk(seller, "Counterparties", map[string]any{"title": "Xaridor", "tin": "100000002"}) // sotuvchi kontragent qo'sha oladi

	rows := func(qty, price, amount string) map[string]any {
		return map[string]any{"rows": []map[string]any{{"item": item, "quantity": qty, "price": price, "amount": amount}}}
	}
	// Omborchi (post_only, 0.64.0) faqat bugungi yoki keyingi sana bilan ötkazadi; bekor qiliş, tahrir va orqa sana - 403.
	purchase := map[string]any{"header": map[string]any{"supplier": sup, "warehouse": wh}, "sections": rows("5", "100.00", "500.00")}
	keeps := func(what, path string, body map[string]any, want int) map[string]any {
		t.Helper()
		code, b := rbacCall(t, "POST", base+"/api/v1/documents/Purchase"+path, keeper, body)
		if code != want {
			t.Fatalf("omborçi, %s: %d %v, kutilgan %d", what, code, b, want)
		}
		return b
	}
	old := "/" + keeps("kirim", "", purchase, http.StatusCreated)["id"].(string)
	keeps("orqa sana", old+"/post", map[string]any{"period": "2026-01-05T09:00:00Z"}, http.StatusForbidden)
	today := "/" + keeps("ikkinçi kirim", "", purchase, http.StatusCreated)["id"].(string)
	keeps("bugungi sana", today+"/post", map[string]any{}, http.StatusOK)
	later := "/" + keeps("uçinçi kirim", "", purchase, http.StatusCreated)["id"].(string)
	keeps("ertangi sana", later+"/post", map[string]any{"period": time.Now().AddDate(0, 0, 1).UTC().Format(time.RFC3339)}, http.StatusOK)
	keeps("bekor qiliş", today+"/unpost", map[string]any{}, http.StatusForbidden)
	keeps("ötkazilganni tahrirlaş", today+"/repost", purchase, http.StatusForbidden)
	keeps("öçirişga belgilaş", today+"/deletion-mark", map[string]any{"deleted": true}, http.StatusForbidden)
	if code, b := rbacCall(t, "POST", base+"/api/v1/documents/Purchase"+old+"/post", admin, map[string]any{"period": "2026-01-05T09:00:00Z"}); code != http.StatusOK {
		t.Fatalf("administrator orqa sana: %d %v", code, b)
	}
	// Sotuvchi sotadi (o'tkazish ichida partiyalar va tannarx — server skripti, ruxsat kerak emas).
	code, s := rbacCall(t, "POST", base+"/api/v1/documents/Sale", seller, map[string]any{"header": map[string]any{"customer": cus, "warehouse": wh}, "sections": rows("2", "150.00", "300.00")})
	if code != http.StatusCreated {
		t.Fatalf("sotuvchi sotuv: %d %v", code, s)
	}
	if code, b := rbacCall(t, "POST", base+"/api/v1/documents/Sale/"+s["id"].(string)+"/post", seller, map[string]any{"period": "2026-01-06T09:00:00Z"}); code != http.StatusOK {
		t.Fatalf("sotuvchi o'tkazish: %d %v", code, b)
	}
	// Qaytariş (1.7.0, interactive_create: false): sotuvchi uni faqat sotuv asosida yaratadi.
	ret := map[string]any{"header": map[string]any{"customer": cus, "warehouse": wh, "sale": s["id"]}, "sections": map[string]any{"rows": []map[string]any{{"item": item, "quantity": "1", "price": "150.00", "amount": "150.00"}}}}
	if code, b := rbacCall(t, "POST", base+"/api/v1/documents/CustomerReturn", seller, ret); code != http.StatusForbidden || b["code"] != "create_from_base" {
		t.Errorf("sotuvchi qaytarişni asossiz yaratdi: %d %v", code, b)
	}
	code, fill := rbacCall(t, "POST", base+"/api/v1/documents/CustomerReturn/based-on", seller, map[string]any{"source": "Sale", "source_id": s["id"]})
	if code != http.StatusOK {
		t.Fatalf("based-on: %d %v", code, fill)
	}
	fill["based_on"] = map[string]any{"source": "Sale", "source_id": s["id"]}
	if code, b := rbacCall(t, "POST", base+"/api/v1/documents/CustomerReturn", seller, fill); code != http.StatusCreated {
		t.Errorf("sotuvchi qaytarişni sotuv asosida yarata olmadi: %d %v", code, b)
	}
	// Sotuvchi tannarx/foydani ko'rmaydi, kirim qila olmaydi.
	for _, u := range []string{"/api/v1/registers/GrossProfit", "/api/v1/registers/Batches", "/api/v1/reports/KpiGrossProfit"} {
		if code, _ := rbacCall(t, "GET", base+u, seller, nil); code != http.StatusForbidden {
			t.Errorf("sotuvchi %s: 403 kutilgandi, %d", u, code)
		}
	}
	if code, _ := rbacCall(t, "POST", base+"/api/v1/documents/Purchase", seller, map[string]any{}); code != http.StatusForbidden {
		t.Errorf("sotuvchi kirim yaratdi: %d", code)
	}
	if m := metaNames(t, base, seller, "registers"); m["GrossProfit"] || !m["Stock"] {
		t.Errorf("sotuvchi registrlari: %v", m)
	}
	// Rahbar hamma narsani o'qiydi, lekin hujjat kiritmaydi.
	if code, _ := rbacCall(t, "GET", base+"/api/v1/registers/GrossProfit", manager, nil); code != http.StatusOK {
		t.Errorf("rahbar GrossProfit: %d", code)
	}
	if code, _ := rbacCall(t, "POST", base+"/api/v1/documents/Sale", manager, map[string]any{}); code != http.StatusForbidden {
		t.Errorf("rahbar hujjat yaratdi: %d", code)
	}
	if code, b := rbacCall(t, "GET", base+"/api/v1/reports/KpiGrossProfit", manager, nil); code != http.StatusOK {
		t.Errorf("rahbar KPI: %d %v", code, b)
	}
}
