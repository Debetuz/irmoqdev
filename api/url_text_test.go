package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Buzuq belgi (NUL yoki notöğri UTF-8) manzil yoki qidiruvda - 400 va tuşunarli sabab, 500 emas; ikkala bazada bir xil
// (0.60.2 töliq sinovi, 3.1 № 4). Avval PostgreSQL xatosi 500 bölib çiqardi, SQLite esa 404 yoki böş röyxat berardi.
func TestSQLite_BrokenTextInURL(t *testing.T) {
	runBrokenTextInURL(t, testServerSQLiteReg(t, hiddenFilterReg(t), nil, func(*Server) {}))
}

func TestIntegration_BrokenTextInURL(t *testing.T) {
	runBrokenTextInURL(t, testServerPostgresReg(t, hiddenFilterReg(t), nil, func(*Server) {}))
}

func runBrokenTextInURL(t *testing.T, ts *httptest.Server) {
	call := func(method, path string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(method, ts.URL+"/api/v1/"+path, strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	for _, bad := range []string{"%00", "a%00b", "%FF%FE", "%ED%A0%80"} {
		for _, c := range [][2]string{
			{"GET", "catalogs/Items?q=" + bad}, {"GET", "catalogs/Items?title=" + bad}, {"GET", "documents/Sale?q=" + bad},
			{"GET", "documents/Sale/counts?note=" + bad}, {"GET", "info-registers/Prices?code=" + bad}, {"GET", "catalogs/Items?" + bad + "=1"},
			{"GET", "catalogs/Items/" + bad}, {"PUT", "catalogs/Items/" + bad}, {"GET", "documents/Sale/" + bad},
			{"POST", "documents/Sale/" + bad + "/post"}, {"POST", "documents/Sale/" + bad + "/unpost"}, {"GET", "documents/Sale/" + bad + "/structure"},
		} {
			code, body := call(c[0], c[1])
			if code != http.StatusBadRequest || !strings.Contains(body, "invalid_request") || !strings.Contains(body, "belgi") {
				t.Errorf("%s %s: %d %s", c[0], c[1], code, body)
			}
		}
	}
	// Bitta parametr noto'g'ri kodlangan bölsa qolganlari tekşiruvsiz ötib ketmasin (Codex topilmasi, 2026-12-27); buzuq
	// parametrning özi ham jim taşlab yuborilmaydi - filtr hisobga olinmagan töliq röyxat javob bölib qolardi.
	for _, q := range []string{"q=%00&x=%zz", "x=%zz&title=%FF%FE", "q=%FF&%zz=1", "title=%zz", "q=abc&x=%", "q=a;b", "title=%ED%A0%80&q=ok;x"} {
		for _, path := range []string{"catalogs/Items?", "documents/Sale?", "documents/Sale/counts?", "info-registers/Prices?"} {
			if code, body := call("GET", path+q); code != http.StatusBadRequest || !strings.Contains(body, "invalid_request") || !strings.Contains(body, "belgi") {
				t.Errorf("GET %s%s: %d %.200s", path, q, code, body)
			}
		}
	}
	// Oddiy matn (kirill, emoji, foiz belgisi) va UUID bölmagan id avvalgidek.
	for path, want := range map[string]int{
		"catalogs/Items?q=%D0%9E%D0%BB%D0%BC%D0%B0": 200, "catalogs/Items?title=100%25": 200, "catalogs/Items?q=%F0%9F%8D%8E": 200,
		"catalogs/Items?q=a%3Bb+c&title=": 200, "catalogs/Items?": 200, "catalogs/Items?&q=a&": 200,
		"catalogs/Items/abc": 404, "documents/Sale/%D0%B0": 404,
	} {
		if code, body := call("GET", path); code != want {
			t.Errorf("GET %s: %d, kutilgan %d: %s", path, code, want, body)
		}
	}
}

// Boşqa yöl bilan bazagaça yetgan buzuq belgi ham maʼlumot xatosi, baza nosozligi emas.
func TestIntegration_BrokenTextIsValueError(t *testing.T) {
	eng := postgres.NewEngine(testDB(t))
	if _, _, err := eng.Setting(t.Context(), "jadval yaratilsin"); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"a\x00b", "\xff\xfe"} {
		_, err := eng.Find(t.Context(), storage.Query{Table: "irmoq_settings", Where: []storage.Condition{{Column: "key", Op: storage.OpEq, Value: bad}}})
		if err == nil {
			t.Fatalf("%q: xato kutilgan edi", bad)
		}
		if code := statusFor(err); code != http.StatusBadRequest || strings.Contains(err.Error(), "pq:") {
			t.Errorf("%q: %d %v", bad, code, err)
		}
	}
}
