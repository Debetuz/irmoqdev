package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestUI_Routes — GET / veb-interfeys sahifasini (HTML), /ui/ fayllarini aniq
// Content-Type bilan, GET /api/v1 — endpoint ro'yxatini (JSON) qaytaradi;
// noma'lum yo'l va ruxsat etilmagan ui fayli — 404 (2026-09-14). DB'siz.
func TestUI_Routes(t *testing.T) {
	h := NewServer(nil, nil).Routes()
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, localReq(http.MethodGet, path, nil))
		return rec
	}

	rec := get("/")
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") || !strings.Contains(rec.Body.String(), "/ui/app.js") {
		t.Fatalf("GET / = %d %q, kutilgan HTML sahifa (/ui/app.js bilan)", rec.Code, rec.Header().Get("Content-Type"))
	}
	for path, ctype := range map[string]string{"/ui/app.js": "text/javascript", "/ui/style.css": "text/css"} {
		rec := get(path)
		if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), ctype) || rec.Body.Len() == 0 {
			t.Fatalf("GET %s = %d %q, kutilgan 200 %s", path, rec.Code, rec.Header().Get("Content-Type"), ctype)
		}
	}
	for _, path := range []string{"/ui/index.html", "/ui/yoq.js", "/yoq"} {
		if rec := get(path); rec.Code != http.StatusNotFound {
			t.Fatalf("GET %s status = %d, kutilgan 404", path, rec.Code)
		}
	}

	rec = get("/api/v1")
	var body struct {
		Name      string   `json:"name"`
		Endpoints []string `json:"endpoints"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusOK || body.Name == "" || len(body.Endpoints) == 0 {
		t.Fatalf("GET /api/v1 javobi noto'g'ri: %d %s (%v)", rec.Code, rec.Body.String(), err)
	}
}

// TestSameOrigin_CrossOriginWritesRejected — boshqa manbadan (sayt yoki shu
// kompyuterdagi boshqa port) kelgan o'zgartiruvchi so'rov 403; shu manbadan
// va brauzer bo'lmagan mijozdan kelgani — o'tadi; o'qish so'rovi har doim
// o'tadi (2026-09-14). DB'siz: sxemada yo'q catalog — middleware'dan o'tsa 404.
func TestSameOrigin_CrossOriginWritesRejected(t *testing.T) {
	h := NewServer(testAPISchema(t), nil).Routes()
	do := func(method string, hdr map[string]string) int {
		req := localReq(method, "/api/v1/catalogs/Yoq", strings.NewReader("{}"))
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}

	for _, hdr := range []map[string]string{
		{"Sec-Fetch-Site": "cross-site"},
		{"Sec-Fetch-Site": "same-site"},
		{"Origin": "http://evil.example"},
		{"Origin": "http://127.0.0.1:9999"},
		{"Origin": "null"},
	} {
		if code := do(http.MethodPost, hdr); code != http.StatusForbidden {
			t.Errorf("POST %v: status = %d, kutilgan 403", hdr, code)
		}
	}
	for _, hdr := range []map[string]string{
		nil,
		{"Sec-Fetch-Site": "same-origin", "Origin": "http://127.0.0.1:8080"}, // localReq manzili
		{"Sec-Fetch-Site": "none"},
	} {
		if code := do(http.MethodPost, hdr); code != http.StatusNotFound {
			t.Errorf("POST %v: status = %d, kutilgan 404 (middleware o'tkazishi kerak)", hdr, code)
		}
	}
	if code := do(http.MethodGet, map[string]string{"Sec-Fetch-Site": "cross-site"}); code != http.StatusNotFound {
		t.Errorf("GET cross-site: status = %d, kutilgan 404 (o'qish o'tkaziladi)", code)
	}
}
