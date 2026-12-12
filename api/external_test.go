package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// K1 (2026-12-12): post_external - ötkazişdan oldin taşqi tizim tasdiği. Soxta provayder Saraf Fiscal javob
// şaklida javob beradi. Ikkala backend.

type fakeProvider struct {
	mu    sync.Mutex
	mode  string // ok | error | hang | garbage
	calls atomic.Int32
	last  map[string]any
	srv   *httptest.Server
}

func newFakeProvider(t *testing.T) *fakeProvider {
	fp := &fakeProvider{mode: "ok"}
	fp.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fp.calls.Add(1)
		b, _ := io.ReadAll(r.Body)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		fp.mu.Lock()
		fp.last = m
		mode := fp.mode
		fp.mu.Unlock()
		switch mode {
		case "hang":
			time.Sleep(1500 * time.Millisecond)
			return
		case "garbage":
			_, _ = w.Write([]byte("<html>xato</html>"))
			return
		case "error":
			_, _ = w.Write([]byte(`{"error": true, "message": "EN: LICENSE_REQUIRED Ru: Лицензия не активирована"}`))
			return
		}
		n := fp.calls.Load()
		fmt.Fprintf(w, `{"error": false, "message": {"terminalId": "UZ1", "receiptSeq": "%d", "fiscalSign": "FS%d", "qrCodeURL": "https://ofd.soliq.uz/check?s=FS%d"}}`, n, n, n)
	}))
	t.Cleanup(fp.srv.Close)
	return fp
}

func (fp *fakeProvider) set(mode string) {
	fp.mu.Lock()
	fp.mode = mode
	fp.mu.Unlock()
}

const externalDocTpl = `kind: document
name: %s
header:
  - {name: title, type: string, length: 50}
  - {name: amount, type: decimal, precision: 15, scale: 2}
  - {name: fiscal_sign, type: string, length: 40, optional: true}
  - {name: fiscal_qr, type: string, length: 200, optional: true}
post_external:
  transport: %s
  timeout: 1s
  result_fields: [fiscal_sign, fiscal_qr]
  prepare: |
    request({url: "%s/api/v1/receipt", body: {method: "sale", orderNumber: id, sum: (object.amount * decimal("100")).to_int()}})
  finish: |
    j := response.json
    if j == undefined { unknown("JSON emas") }
    if j["error"] { reject(j.message) }
    result({fiscal_sign: j.message.fiscalSign, fiscal_qr: j.message.qrCodeURL})
script_inline: |
  if header.title == "blok" { reject("ötkazib bölmaydi") }
`

func externalSchema(t *testing.T, url string) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"documents/receipt.yaml":  &fstest.MapFile{Data: []byte(fmt.Sprintf(externalDocTpl, "Receipt", "server", url))},
		"documents/receiptc.yaml": &fstest.MapFile{Data: []byte(fmt.Sprintf(externalDocTpl, "ReceiptC", "client", url))},
		"documents/receiptt.yaml": &fstest.MapFile{Data: []byte(strings.Replace(fmt.Sprintf(externalDocTpl, "ReceiptT", "client", url),
			"request({url:", "result({fiscal_sign: \"TEST-\" + id})\n    x := ({url:", 1))},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_PostExternal(t *testing.T) {
	fp := newFakeProvider(t)
	runPostExternal(t, fp, testServerSQLiteReg(t, externalSchema(t, fp.srv.URL), nil, nil))
}

func TestIntegration_PostExternal(t *testing.T) {
	fp := newFakeProvider(t)
	runPostExternal(t, fp, testServerPostgresReg(t, externalSchema(t, fp.srv.URL), nil, nil))
}

func runPostExternal(t *testing.T, fp *fakeProvider, ts *httptest.Server) {
	base := ts.URL + "/api/v1/documents/"
	create := func(doc, title, amount string) string {
		t.Helper()
		code, b := rbacCall(t, "POST", base+doc, "", map[string]any{"header": map[string]any{"title": title, "amount": amount}})
		if code != http.StatusCreated {
			t.Fatalf("create %s: %d %v", doc, code, b)
		}
		return b["id"].(string)
	}
	post := func(doc, id string) (int, map[string]any) {
		return rbacCall(t, "POST", base+doc+"/"+id+"/post", "", map[string]any{})
	}
	state := func(doc, id string) map[string]any {
		_, b := rbacCall(t, "GET", base+doc+"/"+id+"/external", "", nil)
		return b
	}

	// 1. Muvaffaqiyat: provayder bir marta çaqiriladi, summa tiyinda butun son.
	id := create("Receipt", "a", "24000.50")
	if code, b := post("Receipt", id); code != http.StatusOK {
		t.Fatalf("post: %d %v", code, b)
	}
	if fp.calls.Load() != 1 {
		t.Fatalf("provayder çaqiruvlari %d", fp.calls.Load())
	}
	if sum, _ := fp.last["sum"].(float64); sum != 2400050 {
		t.Fatalf("sum = %v (2400050 tiyin kutilgan)", fp.last["sum"])
	}
	if st := state("Receipt", id); st["status"] != "done" || st["result"].(map[string]any)["fiscal_sign"] != "FS1" {
		t.Fatalf("holat: %v", st)
	}
	// Tahrir va bekor qiliş taqiqlanadi.
	if code, b := rbacCall(t, "PUT", base+"Receipt/"+id, "", map[string]any{"header": map[string]any{"title": "b"}}); code != http.StatusConflict || b["code"] != "external_locked" {
		t.Fatalf("put: %d %v", code, b)
	}
	if code, b := rbacCall(t, "POST", base+"Receipt/"+id+"/unpost", "", map[string]any{}); code != http.StatusConflict || b["code"] != "external_locked" {
		t.Fatalf("unpost: %d %v", code, b)
	}

	// 2. Provayder rad etdi: hujjat qoralama, qayta urinişda yana çaqiriladi.
	fp.set("error")
	id2 := create("Receipt", "b", "100")
	if code, b := post("Receipt", id2); code != http.StatusUnprocessableEntity || b["code"] != "external_failed" || !strings.Contains(fmt.Sprint(b["error"]), "LICENSE_REQUIRED") {
		t.Fatalf("rad: %d %v", code, b)
	}
	if st := state("Receipt", id2); st["status"] != "none" {
		t.Fatalf("rad etilgandan keyin holat: %v", st)
	}
	fp.set("ok")
	if code, b := post("Receipt", id2); code != http.StatusOK {
		t.Fatalf("qayta: %d %v", code, b)
	}

	// 3. Javob kelmadi: natija noma'lum, avtomatik qayta yuborilmaydi; reset dan keyin yuboriladi.
	fp.set("hang")
	id3 := create("Receipt", "c", "10")
	if code, b := post("Receipt", id3); code != http.StatusConflict || b["code"] != "external_unknown" {
		t.Fatalf("hang: %d %v", code, b)
	}
	if st := state("Receipt", id3); st["status"] != "pending" {
		t.Fatalf("pending kutilgan: %v", st)
	}
	before := fp.calls.Load()
	fp.set("ok")
	if code, b := post("Receipt", id3); code != http.StatusConflict || b["code"] != "external_unknown" {
		t.Fatalf("pending'da ötkaziş: %d %v", code, b)
	}
	if fp.calls.Load() != before {
		t.Fatal("pending holatida provayder qayta çaqirildi")
	}
	if code, b := rbacCall(t, "POST", base+"Receipt/"+id3+"/external/reset", "", map[string]any{}); code != http.StatusNoContent {
		t.Fatalf("reset: %d %v", code, b)
	}
	if code, b := post("Receipt", id3); code != http.StatusOK {
		t.Fatalf("resetdan keyin: %d %v", code, b)
	}

	// 4. Javob kelmadi, provayderda çek bor: natija qöl bilan, provayder çaqirilmaydi.
	fp.set("hang")
	id4 := create("Receipt", "d", "10")
	post("Receipt", id4)
	fp.set("ok")
	before = fp.calls.Load()
	if code, b := rbacCall(t, "POST", base+"Receipt/"+id4+"/external/result", "", map[string]any{"fiscal_sign": "QOL1", "bad": "x"}); code != http.StatusBadRequest {
		t.Fatalf("noma'lum maydon: %d %v", code, b)
	}
	if code, b := rbacCall(t, "POST", base+"Receipt/"+id4+"/external/result", "", map[string]any{"fiscal_sign": "QOL1"}); code != http.StatusOK {
		t.Fatalf("result: %d %v", code, b)
	}
	if code, b := post("Receipt", id4); code != http.StatusOK || fp.calls.Load() != before {
		t.Fatalf("qöl natijasi bilan ötkaziş: %d %v, çaqiruvlar %d->%d", code, b, before, fp.calls.Load())
	}

	// 5. Javob tahlil qilinmadi (reject emas): natija noma'lum.
	fp.set("garbage")
	id5 := create("Receipt", "e", "10")
	if code, b := post("Receipt", id5); code != http.StatusConflict || b["code"] != "external_unknown" {
		t.Fatalf("garbage: %d %v", code, b)
	}
	fp.set("ok")

	// 6. Taşqi tasdiq bor, ötkaziş skripti rad etdi: qayta urinişda provayder çaqirilmaydi.
	id6 := create("Receipt", "blok", "10")
	before = fp.calls.Load()
	if code, _ := post("Receipt", id6); code != http.StatusUnprocessableEntity {
		t.Fatalf("blok: %d", code)
	}
	post("Receipt", id6)
	if got := fp.calls.Load() - before; got != 1 {
		t.Fatalf("blok: provayder %d marta çaqirildi (1 kutilgan)", got)
	}

	// 7. client transport: server özi yubormaydi, brauzer so'rovni yetkazadi.
	idc := create("ReceiptC", "f", "5")
	if code, b := post("ReceiptC", idc); code != http.StatusConflict || b["code"] != "external_client" {
		t.Fatalf("client post: %d %v", code, b)
	}
	code, prep := rbacCall(t, "POST", base+"ReceiptC/"+idc+"/external/prepare", "", map[string]any{})
	if code != http.StatusOK {
		t.Fatalf("prepare: %d %v", code, prep)
	}
	req := prep["request"].(map[string]any)
	resp, err := http.Post(req["url"].(string), "application/json", strings.NewReader(req["body"].(string)))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if code, b := rbacCall(t, "POST", base+"ReceiptC/"+idc+"/external/finish", "", map[string]any{"status": resp.StatusCode, "body": string(body)}); code != http.StatusOK {
		t.Fatalf("finish: %d %v", code, b)
	}
	if code, b := post("ReceiptC", idc); code != http.StatusOK {
		t.Fatalf("client post: %d %v", code, b)
	}
	// Brauzer yubora olmadi: noma'lum.
	idc2 := create("ReceiptC", "g", "5")
	rbacCall(t, "POST", base+"ReceiptC/"+idc2+"/external/prepare", "", map[string]any{})
	if code, b := rbacCall(t, "POST", base+"ReceiptC/"+idc2+"/external/finish", "", map[string]any{"error": "Failed to fetch"}); code != http.StatusConflict || b["code"] != "external_unknown" {
		t.Fatalf("client error: %d %v", code, b)
	}
	if code, b := rbacCall(t, "POST", base+"ReceiptC/"+idc2+"/external/prepare", "", map[string]any{}); code != http.StatusConflict {
		t.Fatalf("pending'da qayta prepare: %d %v", code, b)
	}
}

func TestPostExternal_PrepareResult(t *testing.T) {
	fp := newFakeProvider(t)
	ts := testServerSQLiteReg(t, externalSchema(t, fp.srv.URL), nil, nil)
	base := ts.URL + "/api/v1/documents/ReceiptT"
	code, b := rbacCall(t, "POST", base, "", map[string]any{"header": map[string]any{"title": "t", "amount": "1"}})
	if code != http.StatusCreated {
		t.Fatalf("create: %d %v", code, b)
	}
	id := b["id"].(string)
	if code, b := rbacCall(t, "POST", base+"/"+id+"/external/prepare", "", map[string]any{}); code != http.StatusOK || b["done"] != true {
		t.Fatalf("prepare: %d %v", code, b)
	}
	if code, b := rbacCall(t, "POST", base+"/"+id+"/post", "", map[string]any{}); code != http.StatusOK {
		t.Fatalf("post: %d %v", code, b)
	}
	_, st := rbacCall(t, "GET", base+"/"+id+"/external", "", nil)
	if st["status"] != "done" || st["result"].(map[string]any)["fiscal_sign"] != "TEST-"+id || fp.calls.Load() != 0 {
		t.Fatalf("holat: %v, çaqiruvlar %d", st, fp.calls.Load())
	}
}

func TestPostExternalValidation(t *testing.T) {
	bad := []struct{ name, yaml, want string }{
		{"no result", "post_external: {prepare: \"x := 1\", finish: \"x := 1\"}", "natija maydoni"},
		{"not optional", "post_external: {result_fields: [title], prepare: \"x := 1\", finish: \"x := 1\"}", "optional"},
		{"transport", "post_external: {transport: browser, result_fields: [sign], prepare: \"x := 1\", finish: \"x := 1\"}", "transport"},
		{"timeout", "post_external: {timeout: 10m, result_fields: [sign], prepare: \"x := 1\", finish: \"x := 1\"}", "timeout"},
		{"no prepare", "post_external: {result_fields: [sign], finish: \"x := 1\"}", "prepare"},
	}
	for _, c := range bad {
		src := "kind: document\nname: D\nheader:\n  - {name: title, type: string, length: 10}\n  - {name: sign, type: string, length: 10, optional: true}\n" + c.yaml + "\n"
		_, err := metadata.LoadFS(fstest.MapFS{"documents/d.yaml": &fstest.MapFile{Data: []byte(src)}}, ".")
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: xato %v (%q kutilgan)", c.name, err, c.want)
		}
	}
}
