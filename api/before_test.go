package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSQLite_StrictUpperBound(t *testing.T) { runStrictUpperBound(t, testServerSQLiteSavdo(t)) }
func TestIntegration_StrictUpperBound(t *testing.T) {
	runStrictUpperBound(t, testServerPostgresSavdo(t))
}

// Qatʼiy yuqori çegara: `date__before` va aylanmalardagi `before` kunning oxirgi soniyasi kasrini ham oladi, keyingi kunning
// 00:00:00 ini olmaydi; `date__to` va `to` avvalgidek ikkala çegarani kiritadi.
func runStrictUpperBound(t *testing.T, ts *httptest.Server) {
	e := newSavdoEnv(t, ts)
	for _, at := range []string{"2026-01-10T23:59:59Z", "2026-01-10T23:59:59.5Z", "2026-01-11T00:00:00Z"} {
		e.mustPost("Purchase", e.doc("Purchase", "1", "10.00"), at)
	}
	turnover := func(qs string) (int, string) {
		t.Helper()
		resp, rows := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/Stock/turnover?resources=quantity&"+qs, nil)
		if resp.StatusCode != http.StatusOK || len(rows) != 1 {
			return resp.StatusCode, fmt.Sprint(rows)
		}
		return resp.StatusCode, fmt.Sprint(rows[0]["receipt"])
	}
	for qs, want := range map[string]string{"before=2026-01-11T00:00:00Z": "map[quantity:2.000]", "to=2026-01-11T00:00:00Z": "map[quantity:3.000]", "to=2026-01-10T23:59:59Z": "map[quantity:1.000]"} {
		if code, got := turnover(qs); got != want {
			t.Errorf("turnover?%s: %d %s, kutilgan %s", qs, code, got, want)
		}
	}
	if code, _ := turnover("to=2026-01-11T00:00:00Z&before=2026-01-11T00:00:00Z"); code != http.StatusBadRequest {
		t.Errorf("to va before birga: %d, kutilgan 400", code)
	}
	for qs, want := range map[string]int{"date__before=2026-01-11T00:00:00Z": 2, "date__to=2026-01-11T00:00:00Z": 3} {
		resp, rows := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/documents/Purchase?"+qs, nil)
		if resp.StatusCode != http.StatusOK || len(rows) != want {
			t.Errorf("%s: %d, %d hujjat, kutilgan %d", qs, resp.StatusCode, len(rows), want)
		}
	}
}
