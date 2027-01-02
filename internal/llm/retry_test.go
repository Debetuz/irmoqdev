package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	gmOK   = `{"candidates":[{"content":{"role":"model","parts":[{"text":"tayyor"}]},"finishReason":"STOP"}]}`
	oaOK   = `{"choices":[{"message":{"role":"assistant","content":"tayyor"},"finish_reason":"stop"}]}`
	gmCall = `{"candidates":[{"content":{"role":"model","parts":[{"functionCall":{"name":"lookup","args":{"q":"narx"}}}]},"finishReason":"STOP"}]}`
)

// retryServer - navbatdagi javoblarni beradigan soxta provayder; javoblar tugasa oxirgisi takrorlanadi.
func retryServer(t *testing.T, replies ...func(w http.ResponseWriter, r *http.Request)) (string, *atomic.Int32) {
	t.Helper()
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i := int(n.Add(1)) - 1
		replies[min(i, len(replies)-1)](w, r)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, &n
}

// reply - holat kodi va tana; headers - juft-juft sarlavhalar.
func reply(status int, body string, headers ...string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) {
		for i := 0; i+1 < len(headers); i += 2 {
			w.Header().Set(headers[i], headers[i+1])
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
}

// dropped - server javob bermay aloqani uzadi.
func dropped(w http.ResponseWriter, _ *http.Request) {
	conn, _, err := w.(http.Hijacker).Hijack()
	if err == nil {
		_ = conn.Close()
	}
}

func retryRun(ctx context.Context, protocol, url string, tools ...Tool) (*Result, error) {
	c, err := New(Config{Protocol: protocol, BaseURL: url, Model: "m", APIKey: "k"})
	if err != nil {
		return nil, err
	}
	return c.Run(ctx, Request{Messages: []Message{{Role: "user", Text: "savol"}}, Tools: tools})
}

// Server bir lahza band bölsa, sörov özi takrorlanadi va foydalanuvçi javobni oladi (O214).
func TestRetry_BusyThenOK(t *testing.T) {
	t.Parallel()
	soon := []string{"Retry-After-Ms", "1"}
	for _, p := range []struct{ protocol, ok string }{{ProtocolGemini, gmOK}, {ProtocolOpenAI, oaOK}} {
		for _, status := range []int{408, 409, 429, 500, 503, 529} {
			url, n := retryServer(t, reply(status, `{"error":{"message":"band"}}`, soon...), reply(status, `band`, soon...), reply(200, p.ok))
			res, err := retryRun(context.Background(), p.protocol, url)
			if err != nil || res.Text != "tayyor" || n.Load() != 3 {
				t.Errorf("%s %d: %+v %v, sörovlar %d", p.protocol, status, res, err, n.Load())
			}
		}
	}
}

// Aloqa javobsiz uzilsa ham takrorlanadi; sarlavhasiz kutiş - birinçisi 1 soniyadan oşmaydi.
func TestRetry_DroppedConnection(t *testing.T) {
	t.Parallel()
	for _, p := range []struct{ protocol, ok string }{{ProtocolGemini, gmOK}, {ProtocolOpenAI, oaOK}} {
		t.Run(p.protocol, func(t *testing.T) {
			t.Parallel()
			url, n := retryServer(t, dropped, reply(200, p.ok))
			res, err := retryRun(context.Background(), p.protocol, url)
			if err != nil || res.Text != "tayyor" || n.Load() != 2 {
				t.Fatalf("%+v %v, sörovlar %d", res, err, n.Load())
			}
		})
	}
}

// Takrorlaş foyda bermaydigan xatolar birinçi javobdayoq aytiladi.
func TestRetry_NotForFinalErrors(t *testing.T) {
	t.Parallel()
	perDay := `{"error":{"code":429,"message":"q","status":"RESOURCE_EXHAUSTED","details":[` +
		`{"@type":"type.googleapis.com/google.rpc.QuotaFailure","violations":[{"quotaId":"GenerateRequestsPerDayPerProjectPerModel-FreeTier"}]},` +
		`{"@type":"type.googleapis.com/google.rpc.RetryInfo","retryDelay":"1s"}]}}`
	longWait := `{"error":{"code":429,"message":"q","details":[{"@type":"type.googleapis.com/google.rpc.RetryInfo","retryDelay":"34.07s"}]}}`
	for name, c := range map[string]struct {
		protocol string
		reply    func(http.ResponseWriter, *http.Request)
		kind     string
	}{
		"kalit":              {ProtocolGemini, reply(401, `{}`), "auth"},
		"sörov xato":         {ProtocolGemini, reply(400, `{}`), "bad_request"},
		"model yöq":          {ProtocolOpenAI, reply(404, `{}`), "bad_request"},
		"kunlik çegara":      {ProtocolGemini, reply(429, perDay), "rate_limit"},
		"uzoq kutiş, tana":   {ProtocolGemini, reply(429, longWait), "rate_limit"},
		"uzoq kutiş, sarlav": {ProtocolOpenAI, reply(429, `{}`, "Retry-After", "60"), "rate_limit"},
		"pul tugagan":        {ProtocolOpenAI, reply(429, `{"error":{"type":"insufficient_quota","code":"insufficient_quota"}}`), "rate_limit"},
		"hisob çegarasi":     {ProtocolOpenAI, reply(429, `{"error":{"type":"x","code":"project_spend_limit_exceeded"}}`), "rate_limit"},
		"server töxtatgan":   {ProtocolOpenAI, reply(503, `{}`, "X-Should-Retry", "false"), "unavailable"},
	} {
		url, n := retryServer(t, c.reply)
		_, err := retryRun(context.Background(), c.protocol, url)
		var le *Error
		if !errors.As(err, &le) || le.Kind != c.kind || n.Load() != 1 {
			t.Errorf("%s: %v, sörovlar %d", name, err, n.Load())
		}
	}
}

// Server uzoq band bölsa: jami 3 sörov, keyin tuşunarli xato.
func TestRetry_GivesUp(t *testing.T) {
	t.Parallel()
	url, n := retryServer(t, reply(503, `{}`, "Retry-After", "0"))
	_, err := retryRun(context.Background(), ProtocolGemini, url)
	var le *Error
	if !errors.As(err, &le) || le.Kind != "unavailable" || n.Load() != 3 {
		t.Fatalf("%v, sörovlar %d", err, n.Load())
	}
}

// Agent tsiklida faqat uzilgan qadam takrorlanadi: bajarilgan asbob ikkinçi marta çaqirilmaydi.
func TestRetry_ToolNotRepeated(t *testing.T) {
	t.Parallel()
	url, n := retryServer(t, reply(200, gmCall), reply(503, `{}`, "Retry-After-Ms", "1"), func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Contents []json.RawMessage }
		_ = json.NewDecoder(r.Body).Decode(&b)
		if len(b.Contents) != 3 { // savol, asbob çaqiruvi, asbob natijasi
			t.Errorf("takror sörov tanasi: %d qism", len(b.Contents))
		}
		_, _ = io.WriteString(w, gmOK)
	})
	var calls []string
	res, err := retryRun(context.Background(), ProtocolGemini, url, echoTool(&calls))
	if err != nil || res.Text != "tayyor" || len(calls) != 1 || n.Load() != 3 {
		t.Fatalf("%+v %v, asbob %v, sörovlar %d", res, err, calls, n.Load())
	}
}

// Foydalanuvçi kutişni bekor qilsa - darhol; umumiy muddat kutişga yetmasa - kutmasdan asl sabab aytiladi.
func TestRetry_ContextWins(t *testing.T) {
	t.Parallel()
	wait := reply(503, `{}`, "Retry-After", "5")
	url, n := retryServer(t, wait)
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	start := time.Now()
	if _, err := retryRun(ctx, ProtocolGemini, url); !errors.Is(err, context.Canceled) || n.Load() != 1 {
		t.Errorf("bekor qiliş: %v, sörovlar %d", err, n.Load())
	}
	url, n = retryServer(t, wait)
	ctx, cancel = context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err := retryRun(ctx, ProtocolOpenAI, url)
	var le *Error
	if !errors.As(err, &le) || le.Kind != "unavailable" || n.Load() != 1 {
		t.Errorf("muddat: %v, sörovlar %d", err, n.Load())
	}
	if d := time.Since(start); d > 2500*time.Millisecond {
		t.Errorf("kutib qoldi: %v", d)
	}
}

// Kutiş vaqti: server aytgani ustun, aks holda 1 va 2 soniya atrofida (tarqatilgan, hamma mijoz bir vaqtda urilmasin).
func TestRetryDelay(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	r := func(status int, body string, h ...string) *httpReply {
		out := &httpReply{status: status, header: http.Header{}, body: []byte(body)}
		for i := 0; i+1 < len(h); i += 2 {
			out.header.Set(h[i], h[i+1])
		}
		return out
	}
	for name, c := range map[string]struct {
		reply    *httpReply
		attempt  int
		min, max time.Duration
		ok       bool
		spent    time.Duration
	}{
		"aloqa uzildi":      {nil, 0, 750 * time.Millisecond, time.Second, true, 0},
		"ikkinçi uriniş":    {nil, 1, 1500 * time.Millisecond, 2 * time.Second, true, 0},
		"soniya":            {r(429, "", "Retry-After", "3"), 0, 3 * time.Second, 3 * time.Second, true, 0},
		"sana":              {r(503, "", "Retry-After", now.Add(4*time.Second).Format(http.TimeFormat)), 0, 4 * time.Second, 4 * time.Second, true, 0},
		"ötgan sana":        {r(503, "", "Retry-After", now.Add(-time.Hour).Format(http.TimeFormat)), 0, 0, 0, true, 0},
		"tana":              {r(429, `{"error":{"code":429,"details":[{"retryDelay":"2.5s"}]}}`), 0, 2500 * time.Millisecond, 2500 * time.Millisecond, true, 0},
		"manfiy, tuşunarsz": {r(503, "", "Retry-After", "-5"), 0, 750 * time.Millisecond, time.Second, true, 0},
		"juda katta son":    {r(503, "", "Retry-After", "99999999999999"), 0, 0, 0, false, 0},
		"xato matn":         {r(500, `{"error":"model yuklanmagan"}`), 0, 750 * time.Millisecond, time.Second, true, 0},
		"server sörasa":     {r(400, "", "X-Should-Retry", "true"), 0, 750 * time.Millisecond, time.Second, true, 0},
		"oddiy rad":         {r(403, ""), 0, 0, 0, false, 0},
		"uçinçi yöq":        {nil, 2, 0, 0, false, 0},
		"uzoq kutilgan":     {nil, 0, 0, 0, false, 31 * time.Second},
		"muvaffaqiyat":      {r(200, ""), 0, 0, 0, false, 0},
	} {
		d, ok := retryDelay(c.reply, c.attempt, now.Add(-c.spent), now)
		if ok != c.ok || (ok && (d < c.min || d > c.max)) {
			t.Errorf("%s: %v %v", name, d, ok)
		}
	}
}

// Manzil boşqa joyga yönaltirsa (307), sörov tanasi bilan birga ergaşadi; muvaffaqiyatli javob heç qaçon takrorlanmaydi.
func TestRetry_RedirectKeepsBody(t *testing.T) {
	t.Parallel()
	target, n := retryServer(t, func(w http.ResponseWriter, r *http.Request) {
		if raw, _ := io.ReadAll(r.Body); !strings.Contains(string(raw), "savol") {
			t.Errorf("tana yöqoldi: %q", raw)
		}
		w.Header().Set("X-Should-Retry", "true")
		_, _ = io.WriteString(w, oaOK)
	})
	from, _ := retryServer(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target+r.URL.Path, http.StatusTemporaryRedirect)
	})
	res, err := retryRun(context.Background(), ProtocolOpenAI, from)
	if err != nil || res.Text != "tayyor" || n.Load() != 1 {
		t.Fatalf("%+v %v, sörovlar %d", res, err, n.Load())
	}
}

// Xato matnida kalit körinmaydi - takrorlangandan keyin ham.
func TestRetry_KeyNotInError(t *testing.T) {
	t.Parallel()
	c, _ := New(Config{Protocol: ProtocolOpenAI, BaseURL: "http://127.0.0.1:1", Model: "m", APIKey: "sk-maxfiy"})
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	_, err := c.Run(ctx, Request{Messages: []Message{{Role: "user", Text: "x"}}})
	var le *Error
	if !errors.As(err, &le) || le.Kind != "network" || strings.Contains(err.Error(), "sk-maxfiy") {
		t.Fatalf("%v", err)
	}
}
