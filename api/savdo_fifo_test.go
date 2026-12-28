package api

import (
	"context"
	"github.com/shopspring/decimal"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// "Savdo" konfiguratsiyasi (configs/savdo), 1-bosqich: FIFO tannarx
// (2026-12-01; OneBase examples/trade СписатьТоварыФИФО namunasi).
// `balances.Batches.list(...)` + `lock_by: [item, warehouse]` platformada.

func savdoSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadDir(filepath.Join("..", "configs", "savdo"))
	if err != nil {
		t.Fatalf("savdo sxema: %v", err)
	}
	return reg
}

func testServerSQLiteSavdo(t *testing.T) *httptest.Server {
	t.Helper()
	return testServerSQLiteSavdoWith(t, nil)
}

// testServerSQLiteSavdoWith — mod (nil bo'lmasa) Routes() dan oldin Server'ni sozlaydi (masalan AuthPath).
func testServerSQLiteSavdoWith(t *testing.T, mod func(*Server)) *httptest.Server {
	t.Helper()
	reg := savdoSchema(t)
	eng, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "savdo.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	t.Cleanup(func() { _ = eng.Close() })
	ddl, err := sqlite.GenerateDDL(reg)
	if err != nil {
		t.Fatalf("GenerateDDL: %v", err)
	}
	if err := sqlite.ApplyDDL(context.Background(), eng.DB(), ddl.Statements()); err != nil {
		t.Fatalf("ApplyDDL: %v", err)
	}
	if err := eng.ConfigureTotals(reg); err != nil {
		t.Fatalf("ConfigureTotals: %v", err)
	}
	seedMainOrg(t, NewServer(reg, eng))
	srv := NewServer(reg, eng)
	if mod != nil {
		mod(srv)
	}
	ts := httptest.NewServer(srv.Routes())
	t.Cleanup(ts.Close)
	return ts
}

// seedMainOrg - dasturda migratsiya 2.0.0 yaratadigan asosiy taşkilot va narx turi (Savdo 2.0); ikkala bazada ham API bilan.
// Şundan keyin konstantalar versiyasi 1.
func seedMainOrg(t *testing.T, srv *Server) {
	t.Helper()
	ts := httptest.NewServer(srv.Routes())
	defer ts.Close()
	resp, org := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Organizations", map[string]any{"title": "Asosiy taşkilot"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("taşkilot: %d %v", resp.StatusCode, org)
	}
	resp, pt := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/PriceTypes", map[string]any{"title": "Çakana narx"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("narx turi: %d %v", resp.StatusCode, pt)
	}
	if resp, b := doJSON(t, http.MethodPut, ts.URL+"/api/v1/constants",
		map[string]any{"values": map[string]any{"main_organization": org["id"], "main_price_type": pt["id"]}, "version": 0}); resp.StatusCode != http.StatusOK {
		t.Fatalf("boşlang'iç konstantalar: %d %v", resp.StatusCode, b)
	}
	setTaxRegime(t, ts.URL+"/api/v1", "turnover", "2020-01-01T00:00:00Z")
}

// setTaxRegime - "Soliq rejimini belgilaş" hujjati bilan asosiy taşkilotning rejimi (Savdo 2.1): rejimsiz kirim va sotuv ötmaydi.
func setTaxRegime(t *testing.T, base, regime, period string) {
	t.Helper()
	resp, d := doJSON(t, http.MethodPost, base+"/documents/TaxRegimeSetup", map[string]any{"header": map[string]any{"regime": regime}})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("TaxRegimeSetup: %d %v", resp.StatusCode, d)
	}
	if resp, b := doJSON(t, http.MethodPost, base+"/documents/TaxRegimeSetup/"+d["id"].(string)+"/post", map[string]any{"period": period}); resp.StatusCode != http.StatusOK {
		t.Fatalf("TaxRegimeSetup post: %d %v", resp.StatusCode, b)
	}
}

// setPrice - "Narxlarni belgilaş" hujjati bilan asosiy turdagi narx.
func setPrice(t *testing.T, base, item, price, period string) {
	t.Helper()
	resp, d := doJSON(t, http.MethodPost, base+"/documents/PriceSetup", map[string]any{"header": map[string]any{},
		"sections": map[string]any{"rows": []map[string]any{{"item": item, "price": price}}}})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("PriceSetup: %d %v", resp.StatusCode, d)
	}
	if resp, b := doJSON(t, http.MethodPost, base+"/documents/PriceSetup/"+d["id"].(string)+"/post", map[string]any{"period": period}); resp.StatusCode != http.StatusOK {
		t.Fatalf("PriceSetup post: %d %v", resp.StatusCode, b)
	}
}

func testServerPostgresSavdo(t *testing.T) *httptest.Server {
	t.Helper()
	return testServerPostgresSavdoWith(t, nil)
}

// testServerPostgresSavdoWith — mod (nil bo'lmasa) Routes() dan oldin Server'ni sozlaydi.
func testServerPostgresSavdoWith(t *testing.T, mod func(*Server)) *httptest.Server {
	t.Helper()
	db := testDB(t)
	reg := savdoSchema(t)
	freshSchema(t, db, reg)
	eng := postgres.NewEngine(db)
	eng.ConfigureTotals(reg)
	seedMainOrg(t, NewServer(reg, eng))
	srv := NewServer(reg, eng)
	if mod != nil {
		mod(srv)
	}
	ts := httptest.NewServer(srv.Routes())
	t.Cleanup(ts.Close)
	return ts
}

func TestSQLite_Savdo_FIFO(t *testing.T)      { runSavdoFIFO(t, testServerSQLiteSavdo(t)) }
func TestIntegration_Savdo_FIFO(t *testing.T) { runSavdoFIFO(t, testServerPostgresSavdo(t)) }

// savdoEnv — test uchun ma'lumotnomalar va hujjat yordamchilari.
type savdoEnv struct {
	t       *testing.T
	ts      *httptest.Server
	item    string
	wh      string
	partner string
}

func newSavdoEnv(t *testing.T, ts *httptest.Server) *savdoEnv {
	t.Helper()
	mk := func(cat string, body map[string]any) string {
		t.Helper()
		resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/"+cat, body)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", cat, resp.StatusCode, got)
		}
		return got["id"].(string)
	}
	unit := mk("Units", map[string]any{"title": "dona"})
	return &savdoEnv{
		t: t, ts: ts,
		item:    mk("Items", map[string]any{"title": "Daftar", "sku": "D-1", "unit": unit}),
		wh:      mk("Warehouses", map[string]any{"title": "Asosiy ombor"}),
		partner: mk("Counterparties", map[string]any{"title": "Kontragent", "tin": "123456789"}),
	}
}

// doc — hujjat yaratadi (bitta qator) va id qaytaradi.
func (e *savdoEnv) doc(name, qty, price string) string {
	e.t.Helper()
	header := map[string]any{"warehouse": e.wh}
	if name == "Purchase" {
		header["supplier"] = e.partner
	} else {
		header["customer"] = e.partner
	}
	resp, body := doJSON(e.t, http.MethodPost, e.ts.URL+"/api/v1/documents/"+name, map[string]any{
		"header":   header,
		"sections": map[string]any{"rows": []map[string]any{{"item": e.item, "quantity": qty, "price": price, "amount": savdoAmount(qty, price)}}},
	})
	if resp.StatusCode != http.StatusCreated {
		e.t.Fatalf("%s yaratilmadi: %d %v", name, resp.StatusCode, body)
	}
	return body["id"].(string)
}

func (e *savdoEnv) post(name, id, period string) (int, map[string]any) {
	e.t.Helper()
	resp, body := doJSON(e.t, http.MethodPost, e.ts.URL+"/api/v1/documents/"+name+"/"+id+"/post", map[string]any{"period": period})
	return resp.StatusCode, body
}

func (e *savdoEnv) mustPost(name, id, period string) {
	e.t.Helper()
	if code, body := e.post(name, id, period); code != http.StatusOK {
		e.t.Fatalf("%s post: %d %v", name, code, body)
	}
}

// batches — partiyalar qoldig'i: partiya sanasi (YYYY-MM-DD) -> "miqdor/summa" (nolmaslari).
func (e *savdoEnv) batches() map[string]string {
	e.t.Helper()
	resp, rows := doJSONArray(e.t, http.MethodGet, e.ts.URL+"/api/v1/registers/Batches/balances?hide_zero=true", nil)
	if resp.StatusCode != http.StatusOK {
		e.t.Fatalf("Batches balances: %d %v", resp.StatusCode, rows)
	}
	out := map[string]string{}
	for _, r := range rows {
		key := r["key"].(map[string]any)
		res := r["resources"].(map[string]any)
		out[key["batch_date"].(string)[:10]] = trimDec(res["quantity"].(string)) + "/" + trimDec(res["amount"].(string))
	}
	return out
}

// profit — GrossProfit harakatlari (hujjat bo'yicha): "miqdor/tushum/tannarx".
func (e *savdoEnv) profit(docID string) []string {
	e.t.Helper()
	resp, rows := doJSONArray(e.t, http.MethodGet, e.ts.URL+"/api/v1/registers/GrossProfit?recorder_id="+docID, nil)
	if resp.StatusCode != http.StatusOK {
		e.t.Fatalf("GrossProfit: %d %v", resp.StatusCode, rows)
	}
	var out []string
	for _, r := range rows {
		out = append(out, trimDec(r["quantity"].(string))+"/"+trimDec(r["revenue"].(string))+"/"+trimDec(r["cost"].(string)))
	}
	return out
}

func runSavdoFIFO(t *testing.T, ts *httptest.Server) {
	e := newSavdoEnv(t, ts)

	// Ikki partiya: R1 = 2 x 100, R2 = 3 x 110.
	const d1, d2 = "2026-01-05", "2026-01-09"
	r1 := e.doc("Purchase", "2", "100.00")
	e.mustPost("Purchase", r1, "2026-01-05T09:00:00Z")
	r2 := e.doc("Purchase", "3", "110.00")
	e.mustPost("Purchase", r2, "2026-01-09T09:00:00Z")
	if got := e.batches(); got[d1] != "2/200" || got[d2] != "3/330" || len(got) != 2 {
		t.Fatalf("kirimdan keyin partiyalar = %v", got)
	}

	// Sotuv 3 dona x 150: R1'dan 2 (200), R2'dan 1 (330/3 = 110) -> tannarx 310.
	s1 := e.doc("Sale", "3", "150.00")
	e.mustPost("Sale", s1, "2026-01-10T09:00:00Z")
	if got := e.batches(); len(got) != 1 || got[d2] != "2/220" {
		t.Errorf("sotuvdan keyin partiyalar = %v, kutilgan faqat R2 = 2/220", got)
	}
	if got := e.profit(s1); len(got) != 1 || got[0] != "3/450/310" {
		t.Errorf("yalpi foyda = %v, kutilgan 3/450/310", got)
	}

	// Qoldiq yetmaydi (2 bor, 5 kerak) — 422, xabar tovar nomi bilan, hech narsa yozilmaydi.
	s2 := e.doc("Sale", "5", "150.00")
	code, body := e.post("Sale", s2, "2026-01-11T09:00:00Z")
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("yetmaslik: 422 kutilgandi, %d %v", code, body)
	}
	if msg, _ := body["error"].(string); !strings.Contains(msg, "Daftar") || !strings.Contains(msg, "kerak 5") {
		t.Errorf("xabar: %v", body)
	}
	if got := e.profit(s2); len(got) != 0 {
		t.Errorf("rad etilgan sotuv yozdi: %v", got)
	}

	// Qisman partiya, yaxlitlash: 1 dona R2'dan (220/2 = 110).
	s3 := e.doc("Sale", "1", "120.00")
	e.mustPost("Sale", s3, "2026-01-12T09:00:00Z")
	if got := e.batches(); got[d2] != "1/110" {
		t.Errorf("s3'dan keyin R2 = %v", got[d2])
	}

	// Oxirgi s3'ni bekor qilish — partiya qaytadi; keyin s1 ham.
	for _, id := range []string{s3, s1} {
		resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale/"+id+"/unpost", nil)
		if resp.StatusCode != http.StatusNoContent {
			t.Fatalf("unpost: %d %v", resp.StatusCode, b)
		}
	}
	if got := e.batches(); got[d1] != "2/200" || got[d2] != "3/330" || len(got) != 2 {
		t.Errorf("bekor qilishdan keyin partiyalar = %v", got)
	}

	// Asosida kiritish: kirimdan sotuv hujjati to'ldiriladi.
	resp, fill := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale/based-on", map[string]any{"source": "Purchase", "source_id": r1})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("based-on: %d %v", resp.StatusCode, fill)
	}
	if h, _ := fill["header"].(map[string]any); h["warehouse"] != e.wh {
		t.Errorf("based-on header: %v", fill)
	}
}

// TestIntegration_Savdo_FIFO_Concurrent — parallel sotuvlar bitta partiyani ikki marta
// hisobdan chiqarmaydi: 5 dona bor, 5 ta hujjat har biri 2 dona — aniq 2 tasi o'tadi.
// lock_by: [item, warehouse] bo'lmasa, qulf kalitlari partiya darajasida bo'lib, bu
// test qoldiqni manfiyga tushirishi mumkin edi. Faqat PostgreSQL (SQLite — bitta yozuvchi).
func TestIntegration_Savdo_FIFO_Concurrent(t *testing.T) {
	ts := testServerPostgresSavdo(t)
	e := newSavdoEnv(t, ts)
	p := e.doc("Purchase", "5", "100.00")
	e.mustPost("Purchase", p, "2026-01-05T09:00:00Z")

	const n = 5
	ids := make([]string, n)
	for i := range ids {
		ids[i] = e.doc("Sale", "2", "150.00")
	}
	codes := make([]int, n)
	var wg sync.WaitGroup
	for i := range ids {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/documents/Sale/"+ids[i]+"/post", strings.NewReader(`{"period":"2026-01-10T09:00:00Z"}`))
			req.Header.Set("Content-Type", "application/json")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Errorf("post: %v", err)
				return
			}
			_ = resp.Body.Close()
			codes[i] = resp.StatusCode
		}(i)
	}
	wg.Wait()
	ok := 0
	for _, c := range codes {
		switch c {
		case http.StatusOK:
			ok++
		case http.StatusUnprocessableEntity:
		default:
			t.Errorf("kutilmagan status %d (%v)", c, codes)
		}
	}
	if ok != 2 {
		t.Errorf("o'tgan sotuvlar = %d, kutilgan 2 (5 dona / 2): %v", ok, codes)
	}
	if got := e.batches(); got["2026-01-05"] != "1/100" {
		t.Errorf("partiya qoldig'i = %v, kutilgan 1/100", got)
	}
}

// savdoAmount — qator summasi = miqdor x narx, 2 xonagacha (Purchase/Sale skripti tekshiradi).
func savdoAmount(qty, price string) string {
	return decimal.RequireFromString(qty).Mul(decimal.RequireFromString(price)).Round(2).StringFixed(2)
}
