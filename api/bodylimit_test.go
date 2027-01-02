package api

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/selfupdate"
	"github.com/Debetuz/irmoqdev/metadata"
)

// Çegaradan katta tana - 413 va aniq kod, katta yuklaşga ruxsat bor yöllar esa umumiy çegaradan keyin ham işlaydi.
func TestSQLite_BodyLimit(t *testing.T) {
	ts := testServerSQLiteReg(t, liveSchema(t), nil, nil)
	post := func(path string, size int, headers ...string) (int, string) {
		t.Helper()
		body := io.MultiReader(strings.NewReader(`{"x":"`), strings.NewReader(strings.Repeat("a", size)), strings.NewReader(`"}`))
		req, _ := http.NewRequest("POST", ts.URL+path, body)
		req.Header.Set("Content-Type", "application/json")
		for i := 0; i+1 < len(headers); i += 2 {
			req.Header.Set(headers[i], headers[i+1])
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	for _, p := range []string{"/api/v1/query", "/api/v1/catalogs/Goods"} {
		if code, b := post(p, bodyLimit); code != http.StatusRequestEntityTooLarge || !strings.Contains(b, `"request_too_large"`) {
			t.Errorf("%s, 16 MB dan katta: %d %.200s", p, code, b)
		}
		if code, b := post(p, 1<<20); code == http.StatusRequestEntityTooLarge {
			t.Errorf("%s, 1 MB: %d %.200s", p, code, b)
		}
	}
	if code, b := post("/api/v1/catalogs/Goods", idemMaxBody+1, "Idempotency-Key", "k1"); code != http.StatusRequestEntityTooLarge {
		t.Errorf("Idempotency-Key bilan 10 MB dan katta: %d %.200s", code, b)
	}
	if code, b := post("/api/v1/catalogs/Goods/import", bodyLimit+1<<20); code == http.StatusRequestEntityTooLarge {
		t.Errorf("import qatorlari 17 MB: %d %.200s", code, b)
	}
}

func TestBodyLimitFor(t *testing.T) {
	for path, want := range map[string]int64{
		"/api/v1/query":                              bodyLimit,
		"/hs/savdo/orders":                           bodyLimit,
		"/api/v1/exchange/filial/nodes/01/import":    exchangeBodyLimit,
		"/api/v1/configurator/layer/import":          layerArchiveMax + 1<<20,
		"/api/v1/documents/sale/some-id/attachments": maxAttachmentSize + 1<<20,
		"/api/v1/documents/sale/import-rows":         bodyLimitImport,
		"/api/v1/external-processors":                processorFileMax*4/3 + 1<<20,
		"/api/v1/update/upload":                      selfupdate.MaxUpload,
	} {
		if got := bodyLimitFor(path); got < want {
			t.Errorf("%s: çegara %d, kamida %d kerak", path, got, want)
		}
	}
}

// Tanada bitta JSON qiymat bölişi kerak: davomi yoki çegaradan oşgani jimgina taşlab ketilmaydi.
func TestSQLite_BodyEnd(t *testing.T) {
	reg, err := metadata.LoadFS(biChartFS, ".")
	if err != nil {
		t.Fatal(err)
	}
	send := func(url, body string) (int, string) {
		t.Helper()
		resp, err := http.Post(url, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	goods := testServerSQLiteReg(t, liveSchema(t), nil, nil).URL + "/api/v1/catalogs/Goods"
	bi := testServerSQLiteReg(t, reg, nil, nil).URL + "/api/v1/bi/charts/preview"
	conf, _ := testConfiguratorServer(t)
	versions := conf.URL + "/api/v1/configurator/versions"
	chart := `{"kind":"chart","name":"X","dataset":"Sales","type":"kpi","measures":["revenue"]}`
	for _, c := range []struct {
		name, url, body string
		want            int
	}{
		{"ikkinçi qiymat", goods, `{"title":"a"}{"title":"b"}`, http.StatusBadRequest},
		{"ortiqça belgi", goods, `{"title":"a"}]`, http.StatusBadRequest},
		{"çegaradan oşgan davomi", goods, `{"title":"a"}` + strings.Repeat(" ", bodyLimit), http.StatusRequestEntityTooLarge},
		{"oxirida qator", goods, "{\"title\":\"c\"}\r\n ", http.StatusCreated},
		{"qoldiq sörovi", strings.Replace(goods, "catalogs/Goods", "registers/Stock/balances", 1), `{}{}`, http.StatusBadRequest},
		{"diagramma 256 KB dan katta", bi, chart + strings.Repeat(" ", 256<<10), http.StatusRequestEntityTooLarge},
		{"diagramma (nusxa hali yöq)", bi, chart, http.StatusConflict},
		{"versiya: uzun izoh", versions, `{"note":"` + strings.Repeat("a", 5000) + `"}`, http.StatusRequestEntityTooLarge},
		{"versiya: buzuq tana", versions, `{"note":`, http.StatusBadRequest},
	} {
		if code, b := send(c.url, c.body); code != c.want {
			t.Errorf("%s: %d, kerak %d: %.200s", c.name, code, c.want, b)
		}
	}
	if _, rows := doJSONArray(t, "GET", goods, nil); len(rows) != 1 {
		t.Errorf("rad etilgan sörovdan yozuv qoldi: %v", rows)
	}
	if _, v := doJSONArray(t, "GET", versions, nil); len(v) != 0 {
		t.Errorf("rad etilgan sörovdan versiya qoldi: %v", v)
	}
	if code, b := send(versions, ""); code != http.StatusOK {
		t.Errorf("tanasiz versiya: %d %s", code, b)
	}
}
