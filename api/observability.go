package api

import (
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Debetuz/irmoqdev/version"
)

// Kuzatuvchanlik (2026-12-01, B7; OneBase techdebt-observability): `slog` tuzilgan log va
// Prometheus matn formatidagi metrikalar.
//
//	GET /metrics (faqat admin; Prometheus uchun API token: Authorization: Bearer irmq_...)
//
// Log va metrika yorlig'ida faqat marshrut NAQSHI (masalan "GET /api/v1/documents/{name}/{id}")
// — id'lar, so'rov parametrlari (token, qidiruv matni) yozilmaydi.

var durationBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

type routeStats struct {
	counts  map[int]uint64 // status -> soni
	buckets []uint64
	sum     float64
	n       uint64
}

type httpMetrics struct {
	mu     sync.Mutex
	routes map[string]*routeStats
	start  time.Time
}

var metrics = &httpMetrics{routes: map[string]*routeStats{}, start: time.Now()}

func (m *httpMetrics) observe(route string, status int, d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rs := m.routes[route]
	if rs == nil {
		rs = &routeStats{counts: map[int]uint64{}, buckets: make([]uint64, len(durationBuckets))}
		m.routes[route] = rs
	}
	rs.counts[status]++
	sec := d.Seconds()
	for i, b := range durationBuckets {
		if sec <= b {
			rs.buckets[i]++
		}
	}
	rs.sum += sec
	rs.n++
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

// Unwrap - oqimli javob (live.go) ulanişga http.ResponseController orqali yetadi: Flush xatosi ham, yozuv muddati ham.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// logMiddleware — har so'rov: slog qatori (metod, naqsh, status, ms) va metrika.
func logMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(sw, r)
		if sw.status == 0 {
			sw.status = http.StatusOK
		}
		route := r.Pattern // ServeMux mos naqshni shu so'rovga yozadi
		if route == "" {
			route = r.Method + " (boshqa)"
		}
		d := time.Since(start)
		metrics.observe(route, sw.status, d)
		level := slog.LevelInfo
		if sw.status >= 500 {
			level = slog.LevelError
		} else if sw.status >= 400 {
			level = slog.LevelWarn
		}
		slog.Log(r.Context(), level, "http", "method", r.Method, "path", redact(r.URL.Path), "route", route, "status", sw.status, "ms", d.Milliseconds())
	})
}

var secretRe = regexp.MustCompile(`irmq_[0-9a-f]+_[0-9a-f]+|(?i)(password|passwd|pwd)=[^\s&]+`)

// redact — matndagi API token va "password=..." qiymatlarini yashiradi (log uchun).
func redact(s string) string {
	return secretRe.ReplaceAllStringFunc(s, func(m string) string {
		if strings.HasPrefix(m, "irmq_") {
			return "irmq_***"
		}
		k, _, _ := strings.Cut(m, "=")
		return k + "=***"
	})
}

func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	var b strings.Builder
	metrics.mu.Lock()
	routes := make([]string, 0, len(metrics.routes))
	for k := range metrics.routes {
		routes = append(routes, k)
	}
	sort.Strings(routes)
	fmt.Fprintf(&b, "# HELP irmoq_info IRMOQ platforma va sxema versiyasi.\n# TYPE irmoq_info gauge\nirmoq_info{version=%q,schema=%q} 1\n", version.Version, s.reg().Version)
	fmt.Fprintf(&b, "# HELP irmoq_uptime_seconds Ishga tushgandan beri.\n# TYPE irmoq_uptime_seconds gauge\nirmoq_uptime_seconds %.0f\n", time.Since(metrics.start).Seconds())
	b.WriteString("# HELP irmoq_http_requests_total HTTP so'rovlar soni (marshrut naqshi va status bo'yicha).\n# TYPE irmoq_http_requests_total counter\n")
	for _, rt := range routes {
		rs := metrics.routes[rt]
		codes := make([]int, 0, len(rs.counts))
		for c := range rs.counts {
			codes = append(codes, c)
		}
		sort.Ints(codes)
		for _, c := range codes {
			fmt.Fprintf(&b, "irmoq_http_requests_total{route=%q,status=\"%d\"} %d\n", rt, c, rs.counts[c])
		}
	}
	b.WriteString("# HELP irmoq_http_request_duration_seconds So'rov davomiyligi.\n# TYPE irmoq_http_request_duration_seconds histogram\n")
	for _, rt := range routes {
		rs := metrics.routes[rt]
		for i, le := range durationBuckets {
			fmt.Fprintf(&b, "irmoq_http_request_duration_seconds_bucket{route=%q,le=\"%g\"} %d\n", rt, le, rs.buckets[i])
		}
		fmt.Fprintf(&b, "irmoq_http_request_duration_seconds_bucket{route=%q,le=\"+Inf\"} %d\n", rt, rs.n)
		fmt.Fprintf(&b, "irmoq_http_request_duration_seconds_sum{route=%q} %g\n", rt, rs.sum)
		fmt.Fprintf(&b, "irmoq_http_request_duration_seconds_count{route=%q} %d\n", rt, rs.n)
	}
	metrics.mu.Unlock()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	fmt.Fprintf(&b, "# HELP go_goroutines Goroutinalar soni.\n# TYPE go_goroutines gauge\ngo_goroutines %d\n", runtime.NumGoroutine())
	fmt.Fprintf(&b, "# HELP go_memstats_heap_alloc_bytes Heap xotira.\n# TYPE go_memstats_heap_alloc_bytes gauge\ngo_memstats_heap_alloc_bytes %d\n", ms.HeapAlloc)
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	_, _ = w.Write([]byte(b.String()))
}
