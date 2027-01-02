package launcher

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// Launcher interfeysi tillari (2026-09-19): api/ui/i18n bilan bir xil qoidalar,
// lekin alohida (kichik) kataloglar — Launcher api paketini import qilmaydi.

var launcherLangs = []string{"en", "ru", "uz-Cyrl", "uz-Latn"}

var placeholderRe = regexp.MustCompile(`\{[^}]*\}`)

func loadLauncherCatalog(t *testing.T, tag string) map[string]string {
	t.Helper()
	data, err := uiFiles.ReadFile("ui/i18n/" + tag + ".json")
	if err != nil {
		t.Fatalf("%s: %v", tag, err)
	}
	m := map[string]string{}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("%s: JSON: %v", tag, err)
	}
	return m
}

func TestLauncherI18n_Parity(t *testing.T) {
	en := loadLauncherCatalog(t, "en")
	for _, tag := range launcherLangs {
		cat := loadLauncherCatalog(t, tag)
		for k, enV := range en {
			v, ok := cat[k]
			if !ok || strings.TrimSpace(v) == "" {
				t.Errorf("%s: %q kaliti yo'q yoki bo'sh", tag, k)
				continue
			}
			a, b := placeholderRe.FindAllString(enV, -1), placeholderRe.FindAllString(v, -1)
			sort.Strings(a)
			sort.Strings(b)
			if strings.Join(a, ",") != strings.Join(b, ",") {
				t.Errorf("%s: %q o'rinbosarlari en bilan mos emas: %v != %v", tag, k, b, a)
			}
		}
		for k := range cat {
			if _, ok := en[k]; !ok {
				t.Errorf("%s: %q kaliti en'da yo'q (en — manba)", tag, k)
			}
		}
	}
}

// uz-Latn — yangi alifbo (ş ç ö ğ); uz-Cyrl'da lotin harflari yo'q
// (til belgilarini o'zgarmas tokenlar — Launcher, Backend, sqlite, db — bundan mustasno).
func TestLauncherI18n_UzAlphabets(t *testing.T) {
	bad := regexp.MustCompile(`(?i)(sh|ch|o'|g')`)
	keepLatn := regexp.MustCompile(`Launcher|\{[^}]*\}`) // o'zgarmas atamalar ("ch" — Launcher ichida)
	for k, v := range loadLauncherCatalog(t, "uz-Latn") {
		if bad.MatchString(keepLatn.ReplaceAllString(v, "")) {
			t.Errorf("uz-Latn %q eski digraf: %q", k, v)
		}
	}
	latin := regexp.MustCompile(`[A-Za-z]{2,}`)
	keep := regexp.MustCompile(`Launcher|Backend|sqlite|postgres|irmoq|host|dbname|db|\{[^}]*\}`)
	for k, v := range loadLauncherCatalog(t, "uz-Cyrl") {
		if m := latin.FindString(keep.ReplaceAllString(v, "")); m != "" {
			t.Errorf("uz-Cyrl %q ichida lotin harflari: %q", k, v)
		}
	}
}

func TestLauncherI18n_Endpoint(t *testing.T) {
	h := (&Server{}).Routes()
	for _, tag := range launcherLangs {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/ui/i18n/"+tag+".json", nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
			t.Errorf("%s: status=%d ct=%q", tag, rec.Code, rec.Header().Get("Content-Type"))
		}
	}
	for _, bad := range []string{"xx.json", "..%2Fapp.js", "ru.txt", "ru"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/ui/i18n/"+bad, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%q: status=%d (404 kutilgan)", bad, rec.Code)
		}
	}
}
