package onec

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
)

const testPass = "Sirli-Parol-77"

// fakeOData - 1C standart OData interfeysining sun'iy nusxasi (haqiqiy mijoz ma'lumoti yo'q).
func fakeOData(t *testing.T, items int) (*httptest.Server, *[]string) {
	t.Helper()
	var calls []string
	mux := http.NewServeMux()
	mux.HandleFunc("/Baza/odata/standard.odata/", func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.URL.Path+"?"+r.URL.RawQuery)
		u, p, ok := r.BasicAuth()
		if !ok || u != "Админ" || p != testPass {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Query().Get("$format") != "json" {
			t.Errorf("$format=json yo'q: %s", r.URL.RawQuery)
		}
		name := strings.TrimPrefix(r.URL.Path, "/Baza/odata/standard.odata/")
		w.Header().Set("Content-Type", "application/json")
		switch {
		case name == "":
			_, _ = w.Write([]byte(`{"odata.metadata":"x","value":[{"name":"Catalog_Номенклатура","url":"Catalog_Номенклатура"},{"name":"Document_РеализацияТоваровУслуг","url":"Document_РеализацияТоваровУслуг"}]}`))
		case name == "Catalog_Номенклатура":
			top, _ := strconv.Atoi(r.URL.Query().Get("$top"))
			skip, _ := strconv.Atoi(r.URL.Query().Get("$skip"))
			if top == 0 {
				top = items
			}
			var rows []string
			for i := skip; i < items && i < skip+top; i++ {
				rows = append(rows, fmt.Sprintf(`{"Ref_Key":"%08d-0000-0000-0000-000000000000","Code":"%05d","Description":"Товар %d"}`, i, i, i))
			}
			_, _ = fmt.Fprintf(w, `{"odata.metadata":"x","value":[%s]}`, strings.Join(rows, ","))
		case name == "Document_РеализацияТоваровУслуг(guid'0a0b0c0d-1111-2222-3333-444455556666')":
			_, _ = w.Write([]byte(`{"odata.metadata":"x","Ref_Key":"0a0b0c0d-1111-2222-3333-444455556666","Number":"0000-000123",
				"Date":"2026-11-30T15:04:05","СуммаДокумента":123456789012345.67,"Posted":true,
				"Товары":[{"LineNumber":"1","Количество":1.234567,"Цена":15000.5,"Сумма":1E+3,"Большое":12345678901234567890}]}`))
		case strings.HasPrefix(name, "Document_РеализацияТоваровУслуг(guid'"):
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"odata.error":{"code":"-1","message":{"lang":"ru","value":"Объект не найден"}}}`))
		case name == "Catalog_Html":
			_, _ = w.Write([]byte("<html>login</html>"))
		case name == "Catalog_Xato":
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"odata.error":{"code":"1","message":{"lang":"ru","value":"Ошибка СУБД"}}}`))
		case name == "Catalog_Filtr":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"odata.error":{"code":"6","message":{"lang":"ru","value":"Неправильный синтаксис"}}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"odata.error":{"code":"14","message":{"lang":"ru","value":"Не найден ресурс: ` + name + `"}}}`))
		}
	})
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return ts, &calls
}

func newTestClient(t *testing.T, ts *httptest.Server, pass string) *Client {
	t.Helper()
	c, err := New(Config{URL: ts.URL + "/Baza/", User: "Админ", Password: pass}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestServiceURL(t *testing.T) {
	cases := map[string]string{
		"http://srv/Baza":  "http://srv/Baza/odata/standard.odata",
		"http://srv/Baza/": "http://srv/Baza/odata/standard.odata",
		" https://srv:8443/Reliz_65.1/odata/standard.odata/ ": "https://srv:8443/Reliz_65.1/odata/standard.odata",
		"http://srv/Baza/ODATA/Standard.odata?x=1#y":          "http://srv/Baza/odata/standard.odata",
	}
	for in, want := range cases {
		u, err := ServiceURL(in)
		if err != nil || u.String() != want {
			t.Errorf("ServiceURL(%q) = %v, %v; kutilgan %s", in, u, err, want)
		}
	}
	for _, bad := range []string{"", "srv/Baza", "ftp://srv/Baza", "http://user:pass@srv/Baza"} {
		if _, err := ServiceURL(bad); err == nil {
			t.Errorf("ServiceURL(%q) xatosiz o'tdi", bad)
		}
	}
}

func TestPing(t *testing.T) {
	ts, _ := fakeOData(t, 3)
	info, err := newTestClient(t, ts, testPass).Ping(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(info.Entities) != 2 || info.Entities[0] != "Catalog_Номенклатура" {
		t.Errorf("entities = %v", info.Entities)
	}
}

func TestGet_DecimalsAreExact(t *testing.T) {
	ts, calls := fakeOData(t, 0)
	c := newTestClient(t, ts, testPass)
	doc, err := c.Get(context.Background(), "Document_РеализацияТоваровУслуг", "0A0B0C0D-1111-2222-3333-444455556666", "")
	if err != nil {
		t.Fatal(err)
	}
	want := func(v any, s string) {
		t.Helper()
		d, ok := v.(decimal.Decimal)
		if !ok || d.String() != s {
			t.Errorf("qiymat %v (%T), kutilgan %s", v, v, s)
		}
	}
	want(doc["СуммаДокумента"], "123456789012345.67")
	rows, _ := doc["Товары"].([]any)
	if len(rows) != 1 {
		t.Fatalf("Товары = %v", doc["Товары"])
	}
	r := rows[0].(map[string]any)
	want(r["Количество"], "1.234567")
	want(r["Цена"], "15000.5")
	want(r["Сумма"], "1000")
	want(r["Большое"], "12345678901234567890")
	if doc["Posted"] != true || doc["Number"] != "0000-000123" || doc["odata.metadata"] != nil {
		t.Errorf("doc = %v", doc)
	}
	if !strings.Contains((*calls)[0], "(guid'0a0b0c0d-1111-2222-3333-444455556666')") {
		t.Errorf("kalit kichik harfda yuborilmadi: %s", (*calls)[0])
	}
}

func TestList_Paging(t *testing.T) {
	ts, calls := fakeOData(t, 1203)
	c := newTestClient(t, ts, testPass)
	rows, err := c.List(context.Background(), "Catalog_Номенклатура", ListOptions{All: true, Filter: "DeletionMark eq false"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1203 || rows[1202]["Description"] != "Товар 1202" {
		t.Fatalf("qatorlar = %d", len(rows))
	}
	if len(*calls) != 3 || !strings.Contains((*calls)[1], "%24skip=500") || !strings.Contains((*calls)[0], "%24orderby=Ref_Key") {
		t.Errorf("so'rovlar = %v", *calls)
	}
	// Bo'sh joy %20 bilan: 1C "+"ni bo'sh joy deb o'qimaydi va filtrni jimgina noto'g'ri bajaradi.
	if q := (*calls)[0]; !strings.Contains(q, "DeletionMark%20eq%20false") || strings.Contains(q, "+") {
		t.Errorf("filtr kodlanishi: %s", q)
	}
	// Top bilan: 700 ta (2 sahifa).
	rows, err = c.List(context.Background(), "Catalog_Номенклатура", ListOptions{All: true, Top: 700})
	if err != nil || len(rows) != 700 {
		t.Errorf("Top 700: %d %v", len(rows), err)
	}
	// Chegara oshsa - jim kesilmaydi, xato.
	if _, err := c.List(context.Background(), "Catalog_Номенклатура", ListOptions{All: true, MaxRows: 1000}); err == nil {
		t.Error("MaxRows oshdi, lekin xato yo'q")
	}
	// Bitta sahifa.
	rows, err = c.List(context.Background(), "Catalog_Номенклатура", ListOptions{Top: 5, Skip: 10})
	if err != nil || len(rows) != 5 || rows[0]["Code"] != "00010" {
		t.Errorf("Top/Skip: %v %v", rows, err)
	}
}

func TestErrors(t *testing.T) {
	ts, _ := fakeOData(t, 1)
	ctx := context.Background()
	kind := func(err error) ErrorKind {
		var e *Error
		if !errors.As(err, &e) {
			return ""
		}
		return e.Kind
	}

	_, err := newTestClient(t, ts, "notogri").Ping(ctx)
	if kind(err) != KindAuth || !strings.Contains(err.Error(), "OData") {
		t.Errorf("401: %v", err)
	}
	c := newTestClient(t, ts, testPass)
	_, err = c.List(ctx, "Catalog_Нет", ListOptions{})
	if kind(err) != KindNotFound || !strings.Contains(err.Error(), "Настройка стандартного интерфейса OData") || !strings.Contains(err.Error(), "Не найден ресурс") {
		t.Errorf("tarkibda yo'q obyekt: %v", err)
	}
	_, err = c.Get(ctx, "Document_РеализацияТоваровУслуг", "11111111-2222-3333-4444-555555555555", "")
	if !IsNotFound(err) || strings.Contains(err.Error(), "Настройка") {
		t.Errorf("element topilmadi: %v", err)
	}
	if _, err = c.List(ctx, "Catalog_Html", ListOptions{}); kind(err) != KindBadResponse || !strings.Contains(err.Error(), "e'lon") {
		t.Errorf("HTML: %v", err)
	}
	if _, err = c.List(ctx, "Catalog_Xato", ListOptions{}); kind(err) != KindServer || !strings.Contains(err.Error(), "Ошибка СУБД") {
		t.Errorf("500: %v", err)
	}
	if _, err = c.List(ctx, "Catalog_Filtr", ListOptions{Filter: "x"}); kind(err) != KindBadRequest {
		t.Errorf("400: %v", err)
	}
	// Baza e'lon qilinmagan (boshqa yo'l) - 404 xizmat darajasida.
	bad, _ := New(Config{URL: ts.URL + "/Boshqa", User: "Админ", Password: testPass}, nil)
	if _, err = bad.Ping(ctx); kind(err) != KindNoService {
		t.Errorf("xizmat yo'q: %v", err)
	}
	// Server ishlamayapti - parol xatoda ko'rinmaydi.
	ts.Close()
	_, err = c.Ping(ctx)
	if kind(err) != KindConnect || strings.Contains(err.Error(), testPass) {
		t.Errorf("ulanish: %v", err)
	}
}

func TestValidation(t *testing.T) {
	ts, calls := fakeOData(t, 1)
	c := newTestClient(t, ts, testPass)
	for _, bad := range []string{"", "Catalog_X/../$metadata", "Catalog_X?$top=1", "Catalog X", "Catalog_X(guid'1')"} {
		if _, err := c.List(context.Background(), bad, ListOptions{}); err == nil {
			t.Errorf("noto'g'ri nom o'tdi: %q", bad)
		}
	}
	if _, err := c.Get(context.Background(), "Catalog_X", "1') or (", ""); err == nil {
		t.Error("noto'g'ri kalit o'tdi")
	}
	if _, err := c.List(context.Background(), "Catalog_X", ListOptions{Top: -1}); err == nil {
		t.Error("manfiy $top o'tdi")
	}
	if len(*calls) != 0 {
		t.Errorf("noto'g'ri so'rovlar serverga ketdi: %v", *calls)
	}
}

// Normalize float yaratmaydi (AGENTS.md qoida 1).
func TestNormalize_NoFloat(t *testing.T) {
	v, err := decode([]byte(`{"a":[0.1,2,{"b":-3.50}]}`))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(v)
	if string(b) != `{"a":["0.1","2",{"b":"-3.5"}]}` {
		t.Errorf("normalize = %s", b)
	}
}

// cancelBody - birinçi öqişdayoq sörovni bekor qiladigan javob tanasi; err - transport qaytaradigan xato.
type cancelBody struct {
	cancel func()
	err    error
}

func (b cancelBody) Read([]byte) (int, error) { b.cancel(); return 0, b.err }
func (b cancelBody) Close() error             { return nil }

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Javob tanasi öqilayotganda bekor bölsa, bu 1C xatosi emas: çaqiruvçi uni bekor qilişdan ajrata olsin. Transport ctx xatosini
// ham, bekor qiliş sababini ham qaytarişi mumkin; boşqa öqiş xatosi esa bekor bölgandan keyin ham 1C xatosi bölib qoladi.
func TestList_CanceledWhileReadingBody(t *testing.T) {
	stopping, broken := errors.New("server töxtayapti"), errors.New("uzilgan ulaniş")
	for _, tc := range []struct {
		name     string
		read     error
		canceled bool
	}{{"ctx xatosi", context.Canceled, true}, {"bekor qiliş sababi", stopping, true}, {"boşqa xato", broken, false}} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancelCause(t.Context())
			defer cancel(nil)
			hc := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Request: r, Body: cancelBody{func() { cancel(stopping) }, tc.read}}, nil
			})}
			c, err := New(Config{URL: "http://127.0.0.1/Baza"}, hc)
			if err != nil {
				t.Fatal(err)
			}
			_, err = c.List(ctx, "Catalog_X", ListOptions{})
			var e *Error
			if errors.Is(err, context.Canceled) != tc.canceled || errors.As(err, &e) == tc.canceled {
				t.Errorf("xato: %v", err)
			}
		})
	}
}
