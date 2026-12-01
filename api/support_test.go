package api

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

// B47 (2026-12-01): xato kodlari va "Сообщить об ошибке" uchun muhit ma'lumoti.

func TestSQLite_SupportReport(t *testing.T)      { runSupportReport(t, testServerSQLiteSavdo(t)) }
func TestIntegration_SupportReport(t *testing.T) { runSupportReport(t, testServerPostgresSavdo(t)) }

var incidentRe = regexp.MustCompile(`^E-[0-9A-F]{6}$`)

func runSupportReport(t *testing.T, ts *httptest.Server) {
	// Mavjud bo'lmagan havola - xato javobida kod bo'ladi.
	resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{
		"title": "x", "sku": "1", "unit": "00000000-0000-0000-0000-000000000001"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("kutilgan 400: %d %v", resp.StatusCode, body)
	}
	code, _ := body["incident"].(string)
	if !incidentRe.MatchString(code) {
		t.Fatalf("xato kodi yo'q yoki noto'g'ri: %v", body)
	}

	// Kod bo'yicha tafsilot va muhit.
	resp, info := doJSON(t, http.MethodGet, ts.URL+"/api/v1/support/info?incident="+code, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("support/info: %d %v", resp.StatusCode, info)
	}
	if info["support"] != "FINSOFT XK, тел. +998 97 747 41 52" {
		t.Fatalf("app.yaml support: %v", info["support"])
	}
	if !strings.HasSuffix(info["issues_url"].(string), "/issues/new") || info["platform_version"] == "" || info["os"] == "" {
		t.Fatalf("muhit: %v", info)
	}
	inc, ok := info["incident"].(map[string]any)
	if !ok || inc["code"] != code || inc["error_code"] != "bad_reference" || !strings.Contains(inc["message"].(string), "catalog_units") {
		t.Fatalf("incident: %v", info["incident"])
	}

	// Noma'lum kod - incident null, xato emas.
	if _, info2 := doJSON(t, http.MethodGet, ts.URL+"/api/v1/support/info?incident=E-000000", nil); info2["incident"] != nil {
		t.Fatalf("noma'lum kod: %v", info2["incident"])
	}

	// "Dastur haqida" ham aloqani beradi.
	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	app := meta["about"].(map[string]any)["app"].(map[string]any)
	if app["support"] != "FINSOFT XK, тел. +998 97 747 41 52" {
		t.Fatalf("about.app.support: %v", app["support"])
	}
}

// Har xil xatolar har xil kod oladi; ro'yxat chegaralangan; panic stek bilan yoziladi.
func TestIncidentCodes(t *testing.T) {
	a := incidents.add(incident{Status: 500, Message: "a"})
	b := incidents.add(incident{Status: 500, Message: "b", Stack: "goroutine 1"})
	if a == b || !incidentRe.MatchString(a) || !incidentRe.MatchString(b) {
		t.Fatalf("kodlar: %s %s", a, b)
	}
	if in, ok := incidents.get(b); !ok || in.Stack != "goroutine 1" || in.Time.IsZero() {
		t.Fatalf("get: %+v %v", in, ok)
	}
	for i := 0; i < incidentLimit+5; i++ {
		incidents.add(incident{Status: 400})
	}
	if _, ok := incidents.get(a); ok {
		t.Fatal("eski kod chegaradan keyin o'chishi kerak edi")
	}
	if len(incidents.items) != incidentLimit {
		t.Fatalf("ro'yxat hajmi: %d", len(incidents.items))
	}

	// Panic - 500, kod va stek.
	rec := httptest.NewRecorder()
	recoverMiddleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") })).
		ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("panic status: %d", rec.Code)
	}
	m := regexp.MustCompile(`"incident":"(E-[0-9A-F]{6})"`).FindStringSubmatch(rec.Body.String())
	if m == nil {
		t.Fatalf("panic javobida kod yo'q: %s", rec.Body.String())
	}
	if in, _ := incidents.get(m[1]); !strings.Contains(in.Stack, "goroutine") {
		t.Fatalf("panic stek yozilmadi: %+v", in)
	}

}
