package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// idemDo - Idempotency-Key bilan POST; holat, tana va "takror" belgisi.
func idemDo(t *testing.T, url, key, body string) (int, map[string]any, bool) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, url, bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set(idemHeader, key)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", url, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	var got map[string]any
	_ = json.Unmarshal(data, &got)
	return resp.StatusCode, got, resp.Header.Get(idemReplayHeader) == "true"
}

func countList(t *testing.T, url string) int {
	t.Helper()
	_, list := doJSONArray(t, http.MethodGet, url, nil)
	return len(list)
}

func TestSQLite_Idempotency(t *testing.T) { runIdempotency(t, testServerSQLiteDemo(t, fixedNow)) }
func TestIntegration_Idempotency(t *testing.T) {
	runIdempotency(t, testServerPostgresDemo(t, fixedNow))
}

// B59: bir kalit - bitta yozuv; boshqa tana - 422; muvaffaqiyatsiz so'rov kalitni band qilmaydi; parallel so'rovlar.
func runIdempotency(t *testing.T, ts *httptest.Server) {
	base := ts.URL + "/api/v1"
	units := base + "/catalogs/Units"

	// Ma'lumotnoma: ikki marta bir kalit -> bitta element, ikkinchisi takror deb belgilangan.
	c1, b1, rep1 := idemDo(t, units, "u-1", `{"title":"dona"}`)
	c2, b2, rep2 := idemDo(t, units, "u-1", `{"title":"dona"}`)
	if c1 != http.StatusCreated || c2 != http.StatusCreated || rep1 || !rep2 || b1["id"] != b2["id"] || b1["id"] == nil {
		t.Fatalf("takror element: %d %v %v / %d %v %v", c1, b1, rep1, c2, b2, rep2)
	}
	if n := countList(t, units); n != 1 {
		t.Fatalf("elementlar soni %d, kutilgan 1", n)
	}
	// Shu kalit, boshqa tana -> 422; hech narsa yozilmaydi.
	if c, b, _ := idemDo(t, units, "u-1", `{"title":"kg"}`); c != http.StatusUnprocessableEntity || b["code"] != "idempotency_mismatch" {
		t.Fatalf("boshqa tana: %d %v", c, b)
	}
	// Kalitsiz - avvalgidek, har safar yangi.
	idemDo(t, units, "", `{"title":"kg"}`)
	idemDo(t, units, "", `{"title":"kg"}`)
	if n := countList(t, units); n != 3 {
		t.Fatalf("kalitsiz elementlar: %d, kutilgan 3", n)
	}
	// Muvaffaqiyatsiz so'rov kalitni band qilmaydi: tuzatilgan tana bilan shu kalit ishlaydi.
	if c, _, _ := idemDo(t, units, "u-2", `{"nomalum":"x"}`); c != http.StatusBadRequest {
		t.Fatalf("noto'g'ri tana: %d", c)
	}
	if c, _, rep := idemDo(t, units, "u-2", `{"title":"litr"}`); c != http.StatusCreated || rep {
		t.Fatalf("xatodan keyin qayta urinish: %d %v", c, rep)
	}
	// Noto'g'ri kalit (bo'sh joy) -> 400.
	if c, _, _ := idemDo(t, units, "a b", `{"title":"x"}`); c != http.StatusBadRequest {
		t.Fatalf("noto'g'ri kalit: %d", c)
	}

	// Hujjat: bir kalit ikki marta -> bitta hujjat va bir xil raqam.
	_, unit := doJSON(t, http.MethodPost, units, map[string]any{"title": "dona2"})
	_, item := doJSON(t, http.MethodPost, base+"/catalogs/Items", map[string]any{"title": "Daftar", "unit": unit["id"], "price": "5000.00"})
	cp := demoCounterparty(t, ts, "Kontragent")
	raw, _ := json.Marshal(map[string]any{"header": map[string]any{"supplier": cp},
		"sections": map[string]any{"rows": []map[string]any{{"item": item["id"], "quantity": "2", "price": "10.00"}}}})
	docs := base + "/documents/Receipt"
	c1, d1, _ := idemDo(t, docs, "d-1", string(raw))
	c2, d2, rep2 := idemDo(t, docs, "d-1", string(raw))
	if c1 != http.StatusCreated || c2 != http.StatusCreated || !rep2 || d1["id"] != d2["id"] {
		t.Fatalf("takror hujjat: %v / %v", d1, d2)
	}
	if n := countList(t, docs); n != 1 {
		t.Fatalf("hujjatlar soni %d, kutilgan 1", n)
	}
	// Boshqa yo'l, shu kalit (u-1 ma'lumotnoma uchun ishlatilgan) -> 422.
	if c, _, _ := idemDo(t, docs, "u-1", string(raw)); c != http.StatusUnprocessableEntity {
		t.Fatalf("boshqa yo'l: %d", c)
	}

	// Parallel: 6 ta bir xil so'rov bir vaqtda -> bitta hujjat, hammasi bir xil id oladi.
	var wg sync.WaitGroup
	ids := make([]any, 6)
	codes := make([]int, 6)
	for i := range ids {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			c, d, _ := idemDo(t, docs, "d-par", string(raw))
			codes[i], ids[i] = c, d["id"]
		}(i)
	}
	wg.Wait()
	for i := range ids {
		if codes[i] != http.StatusCreated || ids[i] != ids[0] || ids[0] == nil {
			t.Fatalf("parallel %d: %d %v (birinchi %v)", i, codes[i], ids[i], ids[0])
		}
	}
	if n := countList(t, docs); n != 2 {
		t.Fatalf("parallel so'rovlardan keyin hujjatlar %d, kutilgan 2", n)
	}
}

// HTTP servis (Savdo Shop): bir kalit bilan buyurtma ikki marta -> bitta buyurtma, javob bir xil.
func TestSQLite_IdempotencyHTTPService(t *testing.T) {
	ts := testServerSQLiteSavdo(t)
	mk := func(cat string, body map[string]any) string {
		t.Helper()
		resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/"+cat, body)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", cat, resp.StatusCode, got)
		}
		return got["id"].(string)
	}
	unit := mk("Units", map[string]any{"title": "dona"})
	mk("Items", map[string]any{"title": "Daftar", "sku": "D-001", "unit": unit})
	wh := mk("Warehouses", map[string]any{"title": "Ombor"})
	mk("Counterparties", map[string]any{"title": "Xaridor", "tin": "100000200"})
	doJSON(t, http.MethodPut, ts.URL+"/api/v1/constants", map[string]any{"values": map[string]any{"main_warehouse": wh}, "version": 1})
	order := `{"customer_tin": "100000200", "rows": [{"sku": "D-001", "quantity": "2", "price": "15000.50"}]}`
	c1, b1, _ := idemDo(t, ts.URL+"/hs/Shop/orders", "ord-77", order)
	c2, b2, rep := idemDo(t, ts.URL+"/hs/Shop/orders", "ord-77", order)
	if c1 != http.StatusCreated || c2 != c1 || !rep {
		t.Fatalf("hs takror: %d %v / %d %v %v", c1, b1, c2, b2, rep)
	}
	id1 := b1["created"].([]any)[0].(map[string]any)["id"]
	id2 := b2["created"].([]any)[0].(map[string]any)["id"]
	if id1 != id2 {
		t.Fatalf("hs javoblari farq qiladi: %v / %v", id1, id2)
	}
	if n := countList(t, ts.URL+"/api/v1/documents/CustomerOrder"); n != 1 {
		t.Fatalf("buyurtmalar soni %d, kutilgan 1", n)
	}
	// Manzildagi parametrlarni skript öqiydi (request.query): boşqa parametr - boşqa sörov, eski javob qaytarilmaydi (O59).
	if c, b, rep := idemDo(t, ts.URL+"/hs/Shop/orders?branch=2", "ord-77", order); c != http.StatusUnprocessableEntity || rep {
		t.Fatalf("parametri boşqa sörov: %d %v %v", c, b, rep)
	}
	c3, b3, _ := idemDo(t, ts.URL+"/hs/Shop/orders?branch=2", "ord-78", order)
	c4, b4, rep := idemDo(t, ts.URL+"/hs/Shop/orders?branch=2", "ord-78", order)
	if c3 != http.StatusCreated || c4 != c3 || !rep || fmt.Sprint(b3) != fmt.Sprint(b4) {
		t.Fatalf("parametrli takror: %d %v / %d %v %v", c3, b3, c4, b4, rep)
	}
}
