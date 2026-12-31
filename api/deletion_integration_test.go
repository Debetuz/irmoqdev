package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// O'chirish belgisi (2026-09-18) — demo sxema ustida, ikkala backend'da.

func TestSQLite_DeletionMark(t *testing.T) { runDeletionMark(t, testServerSQLiteDemo(t, fixedNow)) }

func TestIntegration_DeletionMark(t *testing.T) {
	runDeletionMark(t, testServerPostgresDemo(t, fixedNow))
}

func runDeletionMark(t *testing.T, ts *httptest.Server) {
	mark := func(path string, deleted any) (int, map[string]any) {
		t.Helper()
		body := map[string]any{}
		if deleted != nil {
			body["deleted"] = deleted
		}
		resp, got := doJSON(t, http.MethodPost, ts.URL+path+"/deletion-mark", body)
		return resp.StatusCode, got
	}
	listIDs := func(path string) map[string]bool {
		t.Helper()
		resp, rows := doJSONArray(t, http.MethodGet, ts.URL+path, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s: %d %v", path, resp.StatusCode, rows)
		}
		out := map[string]bool{}
		for _, r := range rows {
			out[r["id"].(string)] = r["deleted"] == true
		}
		return out
	}

	// ---- Spravochnik elementi ----
	resp, unit := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("unit: %d %v", resp.StatusCode, unit)
	}
	unitID := unit["id"].(string)
	unitPath := "/api/v1/catalogs/Units/" + unitID

	code, got := mark(unitPath, true)
	if code != http.StatusOK || got["deleted"] != true {
		t.Fatalf("belgilash: %d %v", code, got)
	}
	if _, ok := listIDs("/api/v1/catalogs/Units")[unitID]; ok {
		t.Error("belgilangan element standart ro'yxatda ko'rinmasligi kerak")
	}
	if del, ok := listIDs("/api/v1/catalogs/Units?include_deleted=true")[unitID]; !ok || !del {
		t.Errorf("include_deleted=true bilan belgilangan element (deleted=true) kutilgandi: ok=%v del=%v", ok, del)
	}
	if code, got := mark(unitPath, true); code != http.StatusOK || got["deleted"] != true {
		t.Errorf("takroriy belgilash xato bo'lmasligi kerak: %d %v", code, got)
	}
	if code, got := mark(unitPath, false); code != http.StatusOK || got["deleted"] != false {
		t.Fatalf("belgini olib tashlash: %d %v", code, got)
	}
	if _, ok := listIDs("/api/v1/catalogs/Units")[unitID]; !ok {
		t.Error("belgi olib tashlangach element ro'yxatga qaytishi kerak")
	}
	if code, got := mark(unitPath, nil); code != http.StatusBadRequest {
		t.Errorf("`deleted`siz tana: 400 kutilgandi, %d %v", code, got)
	}
	if code, _ := mark("/api/v1/catalogs/Units/00000000-0000-4000-8000-000000000000", true); code != http.StatusNotFound {
		t.Errorf("noma'lum element: 404 kutilgandi, %d", code)
	}

	// ---- Hujjat ----
	resp, item := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": "Daftar", "unit": unitID, "price": "5000.00"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("item: %d %v", resp.StatusCode, item)
	}
	itemID := item["id"].(string)
	cp := demoCounterparty(t, ts, "Kontragent")
	createDoc := func(doc string, qty string) string {
		t.Helper()
		row := map[string]any{"item": itemID, "quantity": qty, "price": "5000.00"}
		hdr := map[string]any{"supplier": cp}
		if doc == "Sale" {
			row["price"] = "6000.00"
			hdr = map[string]any{"customer": cp}
		}
		resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+doc, map[string]any{
			"header": hdr, "sections": map[string]any{"rows": []map[string]any{row}},
		})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", doc, resp.StatusCode, body)
		}
		return body["id"].(string)
	}
	post := func(doc, id, period string) (int, map[string]any) {
		t.Helper()
		resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+doc+"/"+id+"/post", map[string]any{"period": period})
		return resp.StatusCode, body
	}
	header := func(doc, id string) map[string]any {
		t.Helper()
		_, got := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/"+doc+"/"+id, nil)
		h, _ := got["header"].(map[string]any)
		return h
	}

	// O'tkazilgan hujjatni belgilash — 1C'dagidek avval o'tkazishdan chiqariladi.
	rcp := createDoc("Receipt", "10")
	if code, body := post("Receipt", rcp, "2026-09-01T09:00:00Z"); code != http.StatusOK {
		t.Fatalf("Receipt post: %d %v", code, body)
	}
	rcpPath := "/api/v1/documents/Receipt/" + rcp
	// 0.67: mijoz uni hali qoralama deb körib turibdi - bildirmay bekor qilinmaydi.
	resp, stale := doJSON(t, http.MethodPost, ts.URL+rcpPath+"/deletion-mark", map[string]any{"deleted": true, "posted": false})
	if h := header("Receipt", rcp); resp.StatusCode != http.StatusConflict || stale["code"] != "stale_state" || h["deleted"] != false || h["posted"] != true {
		t.Errorf("eskirgan holat bilan belgilaş: %d %v, hujjat %v", resp.StatusCode, stale, h)
	}
	if code, body := mark(rcpPath, true); code != http.StatusNoContent {
		t.Fatalf("o'tkazilgan hujjatni belgilash: %d %v", code, body)
	}
	if h := header("Receipt", rcp); h["deleted"] != true || h["posted"] != false {
		t.Errorf("belgilangan hujjat: deleted=true, posted=false kutilgandi: %v", h)
	}
	if n := countRows(t, ts, "/api/v1/registers/Stock", rcp); n != 0 {
		t.Errorf("belgilangan hujjat harakatlari o'chirilishi kerak edi: %d", n)
	}
	if _, ok := listIDs("/api/v1/documents/Receipt")[rcp]; ok {
		t.Error("belgilangan hujjat standart ro'yxatda ko'rinmasligi kerak")
	}
	if del, ok := listIDs("/api/v1/documents/Receipt?include_deleted=true")[rcp]; !ok || !del {
		t.Error("include_deleted=true bilan belgilangan hujjat ko'rinishi kerak")
	}

	// Belgilangan hujjatni o'tkazib bo'lmaydi.
	code, body := post("Receipt", rcp, "2026-09-01T09:00:00Z")
	if code != http.StatusConflict || !strings.Contains(body["error"].(string), "o'chirishga belgilangan") {
		t.Fatalf("belgilangan hujjatni o'tkazish: 409 kutilgandi, %d %v", code, body)
	}

	// Belgini olib tashlab — yana o'tkazish mumkin.
	if code, body := mark(rcpPath, false); code != http.StatusNoContent {
		t.Fatalf("belgini olib tashlash: %d %v", code, body)
	}
	if code, body := post("Receipt", rcp, "2026-09-01T09:00:00Z"); code != http.StatusOK {
		t.Fatalf("belgisiz qayta o'tkazish: %d %v", code, body)
	}

	// Keyingi hujjat bloklasa — belgilash rad etiladi va HECH NARSA o'zgarmaydi.
	sale := createDoc("Sale", "3")
	if code, body := post("Sale", sale, "2026-09-02T09:00:00Z"); code != http.StatusOK {
		t.Fatalf("Sale post: %d %v", code, body)
	}
	code, body = mark(rcpPath, true)
	if code != http.StatusConflict || !strings.Contains(body["error"].(string), sale) {
		t.Fatalf("bloklangan belgilash: 409 va bloklovchi id kutilgandi, %d %v", code, body)
	}
	if h := header("Receipt", rcp); h["deleted"] != false || h["posted"] != true {
		t.Errorf("rad etilgan belgilashdan keyin hujjat o'zgarmasligi kerak: %v", h)
	}
	if n := countRows(t, ts, "/api/v1/registers/Stock", rcp); n != 1 {
		t.Errorf("harakatlar saqlanishi kerak edi: %d", n)
	}

	// O'tkazilmagan hujjatni belgilash — oddiy belgi.
	draft := createDoc("Sale", "1")
	if code, body := mark("/api/v1/documents/Sale/"+draft, true); code != http.StatusNoContent {
		t.Fatalf("qoralamani belgilash: %d %v", code, body)
	}
	if h := header("Sale", draft); h["deleted"] != true || h["posted"] != false {
		t.Errorf("qoralama: %v", h)
	}

	// include_deleted — noto'g'ri qiymat va belgisi yo'q ro'yxat.
	if resp, _ := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Units?include_deleted=ha", nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("include_deleted=ha: 400 kutilgandi, %d", resp.StatusCode)
	}
	if resp, _ := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/Stock?include_deleted=true", nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("registr ro'yxatida include_deleted: 400 kutilgandi, %d", resp.StatusCode)
	}
}
