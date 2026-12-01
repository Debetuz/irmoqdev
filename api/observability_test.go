package api

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// /metrics va log maskalash (2026-12-01, B7).
func TestSQLite_Metrics(t *testing.T) {
	ts := testServerSQLiteSavdo(t)
	for i := 0; i < 3; i++ {
		resp, _ := http.Get(ts.URL + "/api/v1/catalogs/Counterparties?q=secret-search")
		resp.Body.Close()
	}
	resp, _ := http.Get(ts.URL + "/api/v1/catalogs/Yoq")
	resp.Body.Close()
	resp, err := http.Get(ts.URL + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	body := string(b)
	for _, want := range []string{
		`irmoq_http_requests_total{route="GET /api/v1/catalogs/{name}",status="200"}`,
		`irmoq_http_requests_total{route="GET /api/v1/catalogs/{name}",status="404"}`, // metrikalar jarayon bo'yicha global — aniq son boshqa testlarga bog'liq
		`irmoq_http_request_duration_seconds_count{route="GET /api/v1/catalogs/{name}"}`,
		"irmoq_info{version=",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrikada %q yo'q", want)
		}
	}
	if strings.Contains(body, "secret-search") {
		t.Errorf("so'rov parametri metrikaga tushdi")
	}
}

func TestRedact(t *testing.T) {
	in := "x irmq_ab12cd34_0011aabb y host=db password=S3cr3t user=a"
	got := redact(in)
	if strings.Contains(got, "S3cr3t") || strings.Contains(got, "0011aabb") || !strings.Contains(got, "password=***") {
		t.Errorf("redact: %s", got)
	}
}
