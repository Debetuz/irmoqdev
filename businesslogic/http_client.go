package businesslogic

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/d5/tengo/v2"
)

const (
	httpClientTimeout = 15 * time.Second
	httpMaxBodyBytes  = 2 * 1024 * 1024 // 2 MB
)

// newHTTPGlobal — P1 (2026-12-02): ishlov (processor) skriptlari uchun tashqi HTTP mijoz.
// Faqat `app.yaml` dagi `http_allowed_domains` ro'yxatidagi domenlarga so'rov yuboradi.
func newHTTPGlobal(allowedDomains []string) *tengo.ImmutableMap {
	// Yo'naltirish (redirect) ham ruxsat ro'yxati bo'yicha tekshiriladi (2026-12-06, ko'rib chiqishda topilgan):
	// aks holda ruxsat etilgan domendagi yo'naltirish so'rovni istalgan (ichki tarmoqdagi ham) manzilga olib borardi.
	client := &http.Client{Timeout: httpClientTimeout, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return fmt.Errorf("http: yo'naltirishlar soni 5 dan oshdi")
		}
		if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
			return fmt.Errorf("http: yo'naltirish noto'g'ri sxemaga: %q", req.URL.Scheme)
		}
		if h := strings.ToLower(req.URL.Hostname()); !isDomainAllowed(h, allowedDomains) {
			return fmt.Errorf("http: yo'naltirish domeni %q app.yaml http_allowed_domains ro'yxatida ruxsat etilmagan", h)
		}
		return nil
	}}

	doReq := func(method, rawURL, bodyStr string, headers map[string]string) (tengo.Object, error) {
		u, err := url.Parse(rawURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
			return nil, fmt.Errorf("http: noto'g'ri URL %q", rawURL)
		}
		host := strings.ToLower(u.Hostname())
		if !isDomainAllowed(host, allowedDomains) {
			return nil, fmt.Errorf("http: domen %q app.yaml http_allowed_domains ro'yxatida ruxsat etilmagan", host)
		}
		var bodyReader io.Reader
		if bodyStr != "" {
			bodyReader = strings.NewReader(bodyStr)
		}
		req, err := http.NewRequest(method, rawURL, bodyReader)
		if err != nil {
			return nil, fmt.Errorf("http: so'rov tuzishda xato: %w", err)
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("http: %s %s xatosi: %w", method, host, err)
		}
		defer resp.Body.Close()
		raw, err := io.ReadAll(io.LimitReader(resp.Body, httpMaxBodyBytes+1))
		if err != nil {
			return nil, fmt.Errorf("http: javobni o'qishda xato: %w", err)
		}
		if len(raw) > httpMaxBodyBytes {
			return nil, fmt.Errorf("http: %s javobi %d MB dan katta", host, httpMaxBodyBytes>>20)
		}
		resMap := map[string]tengo.Object{
			"status": &tengo.Int{Value: int64(resp.StatusCode)},
			"body":   &tengo.String{Value: string(raw)},
			"json":   tengo.UndefinedValue,
		}
		if len(bytes.TrimSpace(raw)) > 0 {
			var parsed interface{}
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.UseNumber()
			if err := dec.Decode(&parsed); err == nil {
				if obj, err := goToTengoSafe(normalizeJSONNumbers(parsed)); err == nil {
					resMap["json"] = obj
				}
			}
		}
		return &tengo.ImmutableMap{Value: resMap}, nil
	}

	return &tengo.ImmutableMap{
		Value: map[string]tengo.Object{
			"get": &tengo.UserFunction{
				Name: "get",
				Value: func(args ...tengo.Object) (tengo.Object, error) {
					if len(args) < 1 || len(args) > 2 {
						return nil, tengo.ErrWrongNumArguments
					}
					u, ok := tengo.ToString(args[0])
					if !ok {
						return nil, tengo.ErrInvalidArgumentType{Name: "url", Expected: "string", Found: args[0].TypeName()}
					}
					var hdrs map[string]string
					if len(args) == 2 {
						hdrs = extractStringMap(args[1])
					}
					return doReq(http.MethodGet, u, "", hdrs)
				},
			},
			"post": &tengo.UserFunction{
				Name: "post",
				Value: func(args ...tengo.Object) (tengo.Object, error) {
					if len(args) < 2 || len(args) > 3 {
						return nil, tengo.ErrWrongNumArguments
					}
					u, ok := tengo.ToString(args[0])
					if !ok {
						return nil, tengo.ErrInvalidArgumentType{Name: "url", Expected: "string", Found: args[0].TypeName()}
					}
					var bodyStr string
					if s, ok := tengo.ToString(args[1]); ok {
						bodyStr = s
					} else if m := tengo.ToInterface(args[1]); m != nil {
						if b, err := json.Marshal(m); err == nil {
							bodyStr = string(b)
						}
					}
					hdrs := map[string]string{"Content-Type": "application/json"}
					if len(args) == 3 {
						for k, v := range extractStringMap(args[2]) {
							hdrs[k] = v
						}
					}
					return doReq(http.MethodPost, u, bodyStr, hdrs)
				},
			},
		},
	}
}

func isDomainAllowed(host string, allowed []string) bool {
	for _, d := range allowed {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

func extractStringMap(o tengo.Object) map[string]string {
	raw, ok := tengo.ToInterface(o).(map[string]interface{})
	if !ok {
		return nil
	}
	out := make(map[string]string, len(raw))
	for k, v := range raw {
		out[k] = fmt.Sprint(v)
	}
	return out
}

// normalizeJSONNumbers — JSON raqamlarini int64 yoki aniq matn ko'rinishiga keltiradi (float64 yo'q).
func normalizeJSONNumbers(v interface{}) interface{} {
	switch x := v.(type) {
	case json.Number:
		if i, err := x.Int64(); err == nil {
			return i
		}
		return x.String()
	case map[string]interface{}:
		out := make(map[string]interface{}, len(x))
		for k, val := range x {
			out[k] = normalizeJSONNumbers(val)
		}
		return out
	case []interface{}:
		out := make([]interface{}, len(x))
		for i, val := range x {
			out[i] = normalizeJSONNumbers(val)
		}
		return out
	default:
		return v
	}
}

func goToTengoSafe(v interface{}) (tengo.Object, error) {
	return tengo.FromInterface(v)
}
