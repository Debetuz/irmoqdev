package api

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
)

// T4 (O169): interfeys fayllari va tarjima katalogi siqilgan keladi, özgarmagan bölsa qayta yuborilmaydi (304).
func TestAssets_CompressedAndNotModified(t *testing.T) {
	ts := testServerSQLiteReg(t, msgLangSchema(t), nil, nil)
	get := func(path string, head map[string]string) (*http.Response, []byte) {
		t.Helper()
		req, _ := http.NewRequest("GET", ts.URL+path, nil)
		req.Header.Set("Accept-Encoding", "identity")
		for k, v := range head {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultTransport.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp, b
	}
	total, sent := 0, 0
	for _, path := range []string{"/", "/configurator", "/ui/app.js", "/ui/style.css", "/ui/configurator.js", "/api/v1/i18n/ru.json", "/api/v1/i18n/uz-Latn.json"} {
		plain, want := get(path, nil)
		if plain.StatusCode != 200 || plain.Header.Get("Content-Encoding") != "" || len(want) == 0 {
			t.Fatalf("%s: %d %q", path, plain.StatusCode, plain.Header.Get("Content-Encoding"))
		}
		packed, raw := get(path, map[string]string{"Accept-Encoding": "deflate, gzip;q=0.8, br"})
		if packed.Header.Get("Content-Encoding") != "gzip" || packed.Header.Get("Content-Type") != plain.Header.Get("Content-Type") || !strings.Contains(packed.Header.Get("Vary"), "Accept-Encoding") {
			t.Errorf("%s: siqilmagan: %v", path, packed.Header)
			continue
		}
		zr, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		if got, err := io.ReadAll(zr); err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s: oçilgan matn boşqa (%v)", path, err)
		}
		total, sent = total+len(want), sent+len(raw)
		if r, _ := get(path, map[string]string{"Accept-Encoding": "gzip;q=0"}); r.Header.Get("Content-Encoding") != "" {
			t.Errorf("%s: gzip rad etilgan edi", path)
		}
		tag := packed.Header.Get("ETag")
		if tag == "" {
			t.Fatalf("%s: ETag yöq", path)
		}
		for _, inm := range []string{tag, `"boshqa", ` + tag, strings.TrimPrefix(tag, "W/"), "*"} {
			if r, b := get(path, map[string]string{"If-None-Match": inm, "Accept-Encoding": "gzip"}); r.StatusCode != http.StatusNotModified || len(b) != 0 || r.Header.Get("ETag") != tag {
				t.Errorf("%s If-None-Match %s: %d, %d bayt", path, inm, r.StatusCode, len(b))
			}
		}
		if r, b := get(path, map[string]string{"If-None-Match": `"eski"`}); r.StatusCode != 200 || !bytes.Equal(b, want) {
			t.Errorf("%s: eski ETag: %d", path, r.StatusCode)
		}
	}
	if sent*3 > total {
		t.Errorf("siqilgani %d bayt, aslida %d", sent, total)
	}
	// Jonli xabarlar oqimi siqilmaydi: aks holda xabar bufer tölguniça kutib qoladi.
	req, _ := http.NewRequest("GET", ts.URL+"/api/v1/events", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.Header.Get("Content-Encoding") != "" || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		t.Errorf("events: %v", resp.Header)
	}
}

// Tarjima paketi özgarsa (Konfiguratorda ▶) ETag ham özgaradi: brauzer eski matnda qolmaydi.
func TestAssets_CatalogFollowsPack(t *testing.T) {
	pack := fstest.MapFS{"i18n/ru.json": {Data: []byte(`{"app.title": "Bir"}`)}}
	s := &Server{PackFS: pack}
	first := s.catalogAsset("ru")
	if again := s.catalogAsset("ru"); again != first {
		t.Error("özgarmagan katalog qayta siqildi")
	}
	pack["i18n/ru.json"] = &fstest.MapFile{Data: []byte(`{"app.title": "Ikki"}`)}
	if second := s.catalogAsset("ru"); second.etag == first.etag || !bytes.Contains(second.data, []byte("Ikki")) {
		t.Errorf("eski katalog: %s", second.etag)
	}
	if s.catalogAsset("xx") != nil {
		t.Error("yöq til")
	}
}
