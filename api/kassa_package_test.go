package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

// packages/kassa + packages/fiscal (Saraf adapteri) examples/kassa-mini ustida: so'rov docs.saraf.uz/fiscal
// formatida (tiyin, mingdan bir, QQS, refundInfo), javob tahlili, rad etish va noma'lum javob.

type fakeSaraf struct {
	mu   sync.Mutex
	mode string
	got  []map[string]any
	srv  *httptest.Server
}

func newFakeSaraf(t *testing.T) *fakeSaraf {
	f := &fakeSaraf{mode: "ok"}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m map[string]any
		dec := json.NewDecoder(r.Body)
		dec.UseNumber()
		_ = dec.Decode(&m)
		f.mu.Lock()
		f.got = append(f.got, m)
		mode := f.mode
		f.mu.Unlock()
		switch mode {
		case "license":
			_, _ = w.Write([]byte(`{"error": true, "message": "EN: LICENSE_REQUIRED Ru: Лицензия не активирована"}`))
		case "garbage":
			_, _ = w.Write([]byte(`<html>502</html>`))
		default:
			if m["method"] == "closeZreport" {
				_, _ = w.Write([]byte(`{"error": false, "message": "OK"}`))
				return
			}
			_, _ = w.Write([]byte(`{"error": false, "message": {"terminalId": "UZ210317185582", "receiptSeq": "15", "dateTime": "20261027164109", "fiscalSign": "751226676752", "qrCodeURL": "https://ofd.soliq.uz/check?t=UZ210317185582&r=15&c=20261027164109&s=751226676752", "chequeNumber": "1"}}`))
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeSaraf) set(mode string) {
	f.mu.Lock()
	f.mode = mode
	f.mu.Unlock()
}

func (f *fakeSaraf) last() map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.got[len(f.got)-1]
}

func TestSQLite_KassaPackage_Saraf(t *testing.T) {
	reg, err := metadata.LoadDir("../examples/kassa-mini")
	if err != nil {
		t.Fatal(err)
	}
	if len(reg.Packages) != 2 {
		t.Fatalf("paketlar: %+v", reg.Packages)
	}
	fs := newFakeSaraf(t)
	ts := testServerSQLiteReg(t, reg, nil, nil)
	api := ts.URL + "/api/v1/"
	call := func(method, path string, body any) (int, map[string]any) {
		t.Helper()
		return rbacCall(t, method, api+path, "", body)
	}
	create := func(path string, body any) string {
		t.Helper()
		code, b := call("POST", path, body)
		if code != http.StatusCreated {
			t.Fatalf("%s: %d %v", path, code, b)
		}
		return b["id"].(string)
	}
	wh := create("catalogs/Warehouses", map[string]any{"title": "Do'kon"})
	milk := create("catalogs/Items", map[string]any{"title": "Moloko 1 l", "ikpu": "02001001001000000", "package_code": "1209885", "vat_rate": "12", "price": "12000"})
	term := create("catalogs/PosTerminals", map[string]any{"title": "Kassa 1", "warehouse": wh, "provider": "saraf",
		"fiscal_url": fs.srv.URL + "/api/v1/receipt", "fiscal_token": "tok", "company_name": "OOO Market", "company_inn": "123456789"})
	if code, b := call("POST", "info-registers/Barcodes", map[string]any{"barcode": "4780011678660", "item": milk}); code >= 300 {
		t.Fatalf("barcode: %d %v", code, b)
	}
	// Brauzer bajaradigan ish: prepare -> provayderga yuborish -> finish.
	browser := func(doc, id string) (int, map[string]any) {
		t.Helper()
		code, prep := call("POST", "documents/"+doc+"/"+id+"/external/prepare", map[string]any{})
		if code != http.StatusOK {
			return code, prep
		}
		req := prep["request"].(map[string]any)
		resp, err := http.Post(req["url"].(string), "application/json", bytes.NewBufferString(req["body"].(string)))
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return call("POST", "documents/"+doc+"/"+id+"/external/finish", map[string]any{"status": resp.StatusCode, "body": string(body)})
	}

	// Sotuv: 2 x 12000 = 24000, naqd 20000 + karta 4000 (Saraf misolidagi summa).
	r := create("documents/PosReceipt", map[string]any{"header": map[string]any{"terminal": term, "cash": "20000", "card": "4000"},
		"sections": map[string]any{"rows": []any{map[string]any{"item": milk, "quantity": "2", "price": "12000"}}}})
	if code, b := browser("PosReceipt", r); code != http.StatusOK {
		t.Fatalf("sotuv: %d %v", code, b)
	}
	got := fs.last()
	if got["method"] != "sale" || got["token"] != "tok" || got["companyINN"] != "123456789" || got["companyName"] != "OOO Market" || !strings.HasPrefix(got["orderNumber"].(string), "K-") {
		t.Fatalf("so'rov sarlavhasi: %v", got)
	}
	params := got["params"].(map[string]any)
	it := params["items"].([]any)[0].(map[string]any)
	want := map[string]string{"amount": "2000", "price": "2400000", "discount": "0", "vatPercent": "12", "vat": "257143"}
	for k, v := range want {
		if n, _ := it[k].(json.Number); n.String() != v {
			t.Errorf("items[0].%s = %v (%s kutilgan)", k, it[k], v)
		}
	}
	if it["classCode"] != "02001001001000000" || it["packageCode"] != "1209885" || it["barcode"] != "4780011678660" || it["name"] != "Moloko 1 l" {
		t.Errorf("tovar maydonlari: %v", it)
	}
	if params["receivedCash"].(json.Number).String() != "2000000" || params["receivedCard"].(json.Number).String() != "400000" {
		t.Errorf("tölov: %v %v", params["receivedCash"], params["receivedCard"])
	}
	if code, b := call("POST", "documents/PosReceipt/"+r+"/post", map[string]any{}); code != http.StatusOK {
		t.Fatalf("ötkaziş: %d %v", code, b)
	}
	_, doc := call("GET", "documents/PosReceipt/"+r, nil)
	h := doc["header"].(map[string]any)
	if h["fiscal_sign"] != "751226676752" || h["fiscal_terminal"] != "UZ210317185582" || h["fiscal_seq"] != "15" || !strings.Contains(h["fiscal_qr"].(string), "ofd.soliq.uz") {
		t.Fatalf("fiskal maydonlar: %v", h)
	}

	// Qaytariş: refundInfo asl çekdan.
	ret := create("documents/PosReturn", map[string]any{"header": map[string]any{"receipt": r, "terminal": term, "cash": "12000", "card": "0"},
		"sections": map[string]any{"rows": []any{map[string]any{"item": milk, "quantity": "1", "price": "12000"}}}})
	if code, b := browser("PosReturn", ret); code != http.StatusOK {
		t.Fatalf("qaytariş: %d %v", code, b)
	}
	got = fs.last()
	ri, _ := got["refundInfo"].(map[string]any)
	if got["method"] != "refund" || ri["fiscalSign"] != "751226676752" || ri["receiptSeq"] != "15" || ri["terminalId"] != "UZ210317185582" || ri["dateTime"] != "20261027164109" {
		t.Fatalf("refundInfo: %v", got)
	}

	// Saraf rad etdi (litsenziya): çek qoralama, holat - none (qayta yuboriş xavfsiz).
	fs.set("license")
	r2 := create("documents/PosReceipt", map[string]any{"header": map[string]any{"terminal": term, "cash": "12000", "card": "0"},
		"sections": map[string]any{"rows": []any{map[string]any{"item": milk, "quantity": "1", "price": "12000"}}}})
	if code, b := browser("PosReceipt", r2); code != http.StatusUnprocessableEntity || !strings.Contains(b["error"].(string), "LICENSE_REQUIRED") {
		t.Fatalf("litsenziya: %d %v", code, b)
	}
	if _, st := call("GET", "documents/PosReceipt/"+r2+"/external", nil); st["status"] != "none" {
		t.Fatalf("rad etilgandan keyin: %v", st)
	}
	// Tuşunarsiz javob: natija noma'lum.
	fs.set("garbage")
	if code, b := browser("PosReceipt", r2); code != http.StatusConflict || b["code"] != "external_unknown" {
		t.Fatalf("garbage: %d %v", code, b)
	}
	if _, st := call("GET", "documents/PosReceipt/"+r2+"/external", nil); st["status"] != "pending" {
		t.Fatalf("noma'lum: %v", st)
	}

	// Smena yopiş: closeZreport.
	fs.set("ok")
	z := create("documents/ShiftClose", map[string]any{"header": map[string]any{"terminal": term, "amount": "8000"}})
	if code, b := browser("ShiftClose", z); code != http.StatusOK {
		t.Fatalf("Z: %d %v", code, b)
	}
	if fs.last()["method"] != "closeZreport" {
		t.Fatalf("Z so'rov: %v", fs.last())
	}
	if code, b := call("POST", "documents/ShiftClose/"+z+"/post", map[string]any{}); code != http.StatusOK {
		t.Fatalf("Z ötkaziş: %d %v", code, b)
	}
}
