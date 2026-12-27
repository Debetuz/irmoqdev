package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// B28 (2026-12-01): reglament ishlari - qo'lda bajarish, tarix, yoqish/o'chirish va jadval bo'yicha ishga tushish.

func TestSQLite_ScheduledJobs(t *testing.T) {
	var srv *Server
	clock := &atomic.Value{}
	clock.Store(time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local))
	ts := testServerSQLiteDemoWith(t, func() time.Time { return clock.Load().(time.Time) }, func(s *Server) { srv = s })
	runScheduledJobs(t, ts, srv, clock)
}

func TestIntegration_ScheduledJobs(t *testing.T) {
	var srv *Server
	clock := &atomic.Value{}
	clock.Store(time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local))
	ts := testServerPostgresDemoWith(t, func() time.Time { return clock.Load().(time.Time) }, func(s *Server) { srv = s })
	runScheduledJobs(t, ts, srv, clock)
}

func runScheduledJobs(t *testing.T, ts *httptest.Server, srv *Server, clock *atomic.Value) {
	base := ts.URL + "/api/v1/jobs"
	units := func() int {
		_, rows := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Units", nil)
		return len(rows)
	}

	_, list := doJSONArray(t, http.MethodGet, base, nil)
	if len(list) != 1 || list[0]["name"] != "NightlyUnitCheck" || list[0]["enabled"] != true || list[0]["last_run"] != nil {
		t.Fatalf("ro'yxat: %v", list)
	}
	if next, _ := list[0]["next_run"].(string); !strings.Contains(next, "2026-12-02T02:30:00") {
		t.Fatalf("next_run: %v", list[0]["next_run"])
	}

	// Qo'lda: birinchi marta yaratadi, ikkinchi marta "bor".
	resp, run := doJSON(t, http.MethodPost, base+"/NightlyUnitCheck/run", nil)
	if resp.StatusCode != http.StatusOK || run["ok"] != true || run["created"] != float64(1) || run["trigger"] != "manual" {
		t.Fatalf("run: %d %v", resp.StatusCode, run)
	}
	_, run = doJSON(t, http.MethodPost, base+"/NightlyUnitCheck/run", nil)
	if run["created"] != float64(0) || !strings.Contains(strings.Join(anyStrings(run["log"]), ";"), "dona: bor") {
		t.Fatalf("ikkinchi run: %v", run)
	}
	if units() != 1 {
		t.Fatalf("birlik bitta bo'lishi kerak: %d", units())
	}
	_, one := doJSON(t, http.MethodGet, base+"/NightlyUnitCheck", nil)
	if runs, _ := one["runs"].([]any); len(runs) != 2 {
		t.Fatalf("tarix: %v", one["runs"])
	}

	// O'chirish: jadval vaqti kelsa ham bajarilmaydi, next_run yo'q.
	if resp, b := doJSON(t, http.MethodPut, base+"/NightlyUnitCheck", map[string]any{"enabled": false}); resp.StatusCode != http.StatusOK || b["enabled"] != false || b["next_run"] != nil {
		t.Fatalf("o'chirish: %d %v", resp.StatusCode, b)
	}
	clock.Store(time.Date(2026, 12, 2, 2, 30, 10, 0, time.Local))
	srv.tickJobs(context.Background()).Wait()
	if _, one = doJSON(t, http.MethodGet, base+"/NightlyUnitCheck", nil); len(one["runs"].([]any)) != 2 {
		t.Fatal("o'chirilgan ish bajarilmasligi kerak edi")
	}

	// Yoqish: shu daqiqada bir marta bajariladi (ikkinchi tick takrorlamaydi).
	doJSON(t, http.MethodPut, base+"/NightlyUnitCheck", map[string]any{"enabled": true})
	clock.Store(time.Date(2026, 12, 3, 2, 30, 5, 0, time.Local))
	srv.tickJobs(context.Background()).Wait()
	clock.Store(time.Date(2026, 12, 3, 2, 30, 45, 0, time.Local))
	srv.tickJobs(context.Background()).Wait()
	_, one = doJSON(t, http.MethodGet, base+"/NightlyUnitCheck", nil)
	runs := one["runs"].([]any)
	if len(runs) != 3 || runs[0].(map[string]any)["trigger"] != "schedule" {
		t.Fatalf("jadval bo'yicha bitta bajarilish kutilgan: %v", runs)
	}
	// Jadvalga mos kelmagan daqiqa - hech narsa.
	clock.Store(time.Date(2026, 12, 3, 2, 31, 0, 0, time.Local))
	srv.tickJobs(context.Background()).Wait()
	if _, one = doJSON(t, http.MethodGet, base+"/NightlyUnitCheck", nil); len(one["runs"].([]any)) != 3 {
		t.Fatal("02:31 da bajarilmasligi kerak edi")
	}

	if resp, _ := doJSON(t, http.MethodPost, base+"/Yoq/run", nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("noma'lum ish: %d", resp.StatusCode)
	}
	if resp, _ := doJSON(t, http.MethodPut, base+"/NightlyUnitCheck", map[string]any{}); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("enabled'siz PUT: %d", resp.StatusCode)
	}
}

func anyStrings(v any) []string {
	var out []string
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

func TestResolveJobParams(t *testing.T) {
	now := time.Date(2026, 12, 15, 14, 7, 9, 0, time.Local)
	got, err := resolveJobParams(nil, map[string]any{
		"a": "{{today}}", "b": "{{now}}", "c": "{{ today | minus_days:20 }}", "d": "{{today|start_of_month}}", "e": "oddiy", "f": 12, "g": 1.5,
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"a": "2026-12-15T00:00:00Z", "b": "2026-12-15T14:07:09Z", "c": "2026-11-25T00:00:00Z", "d": "2026-12-01T00:00:00Z", "e": "oddiy", "f": "12", "g": "1.5"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %v, kutilgan %v", k, got[k], v)
		}
	}
	if _, err := resolveJobParams(nil, map[string]any{"x": "{{yesterday}}"}, now); err == nil {
		t.Error("noma'lum shablon xato berishi kerak")
	}
}
