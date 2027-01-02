package api

import (
	"net/http"
	"strings"
	"testing"
)

// O166: boşqa sayt dastur sahifasini öz içiga joylaştirolmaydi.
func TestSQLite_PagesNotFramed(t *testing.T) {
	ts := testServerSQLiteDemoWith(t, nil, nil)
	for _, path := range []string{"/", "/configurator"} {
		resp, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Security-Policy"), "frame-ancestors 'self'") || resp.Header.Get("X-Frame-Options") != "SAMEORIGIN" {
			t.Errorf("%s: %d %v", path, resp.StatusCode, resp.Header)
		}
	}
}
