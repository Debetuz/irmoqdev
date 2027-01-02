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
// gate - SI asbobining tasdiqlaş nazorati (aitool_external.go).
func newHTTPGlobal(allowedDomains []string, endpoints HTTPEndpointCaller, gate *externalGate) *tengo.ImmutableMap {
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
		if err := gate.check(method, host, "", false); err != nil {
			return nil, err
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
		return httpResponseObject(resp.StatusCode, raw), nil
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
					bodyStr, err := httpPostBody(args[1])
					if err != nil {
						return nil, fmt.Errorf("http.post: %w", err)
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
			"call": newHTTPCallFunction(endpoints, gate),
		},
	}
}

// httpPostBody (O146) - http.post tanasi: lug'at va röyxat JSON böladi, matn va oddiy qiymat matn bölib ketadi. JSON bölmaydigan
// qiymat (funksiya, obyekt) - xato: ilgari uning Tengo yozuvi yuborilardi.
func httpPostBody(o tengo.Object) (string, error) {
	switch o.(type) {
	case *tengo.Undefined:
		return "", nil
	case *tengo.String, *tengo.Bytes, *tengo.Int, *tengo.Float, *tengo.Bool, *tengo.Char, *tengo.Time, *Decimal:
		s, _ := tengo.ToString(o)
		return s, nil
	}
	return httpJSON(o)
}

// httpJSON - qiymat JSON matni: decimal - matn, qolgan turlar json.Marshal qoidasida (bayt - base64, sana - RFC 3339).
func httpJSON(o tengo.Object) (string, error) {
	v, err := decimalsToText(tengo.ToInterface(o))
	if err != nil {
		return "", fmt.Errorf("body JSON qilinmadi: %w", err)
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "", fmt.Errorf("body JSON qilinmadi: %w", err)
	}
	return string(b), nil
}

func decimalsToText(v any) (any, error) {
	switch x := v.(type) {
	case *Decimal:
		return x.Value.String(), nil
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			n, err := decimalsToText(e)
			if err != nil {
				return nil, err
			}
			out[i] = n
		}
		return out, nil
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			n, err := decimalsToText(e)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", k, err)
			}
			out[k] = n
		}
		return out, nil
	case tengo.Object:
		return nil, fmt.Errorf("%s qiymati JSON bölmaydi", x.TypeName())
	case error:
		return nil, fmt.Errorf("xato qiymati: %w", x)
	}
	return v, nil
}

// HTTPEndpointCaller — nomli tashqi manzilga so'rov (2026-12-08, app.yaml http_endpoints). businesslogic tarmoqni va
// sozlamani bilmaydi: manzil, kalit va sarlavhalarni chaqiruvchi (api) qo'shadi. path - "/" bilan boshlanadi
// (so'rov qatori bilan bo'lishi mumkin); headers - skript bergan qo'shimcha sarlavhalar (sozlamadagilar ustun).
type HTTPEndpointCaller interface {
	// Check - manzil eʼlon qilingan va sozlanganmi (tarmoqsiz).
	Check(name string) error
	// ChangesData - manzilga har qanday sörov (GET ham) taşqi tizimni özgartiradi (app.yaml http_endpoints, changes_data).
	ChangesData(name string) bool
	Call(name, method, path, body string, headers map[string]string) (status int, respBody []byte, err error)
}

// httpResponseObject — http.get/post/call javobi: {status, body, json}.
func httpResponseObject(status int, raw []byte) tengo.Object {
	resMap := map[string]tengo.Object{
		"status": &tengo.Int{Value: int64(status)},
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
	return &tengo.ImmutableMap{Value: resMap}
}

// newHTTPCallFunction — `http.call(nom, method, path[, body[, headers]])`: body - matn yoki xarita (JSON qilinadi).
func newHTTPCallFunction(endpoints HTTPEndpointCaller, gate *externalGate) *tengo.UserFunction {
	return &tengo.UserFunction{Name: "call", Value: func(args ...tengo.Object) (tengo.Object, error) {
		if len(args) < 3 || len(args) > 5 {
			return nil, fmt.Errorf("http.call(nom, method, path[, body[, headers]]) 3-5 ta argument talab qiladi, %d ta berildi", len(args))
		}
		var str [3]string
		for i := 0; i < 3; i++ {
			v, ok := args[i].(*tengo.String)
			if !ok {
				return nil, fmt.Errorf("http.call: %d-argument matn bo'lishi kerak", i+1)
			}
			str[i] = v.Value
		}
		name, method, path := str[0], strings.ToUpper(strings.TrimSpace(str[1])), str[2]
		switch method {
		case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		default:
			return nil, fmt.Errorf("http.call: metod %q noto'g'ri (GET, POST, PUT, PATCH, DELETE)", str[1])
		}
		if !strings.HasPrefix(path, "/") || strings.Contains(path, "://") || strings.ContainsAny(path, "\r\n#") {
			return nil, fmt.Errorf("http.call: path %q - \"/\" bilan boshlanadigan nisbiy yo'l bo'lishi kerak (manzil sozlamada)", path)
		}
		var body string
		hdrs := map[string]string{}
		if len(args) >= 4 && args[3] != tengo.UndefinedValue {
			if s, ok := args[3].(*tengo.String); ok {
				body = s.Value
			} else {
				var err error
				if body, err = httpJSON(args[3]); err != nil {
					return nil, fmt.Errorf("http.call: %w", err)
				}
				hdrs["Content-Type"] = "application/json"
			}
		}
		if len(args) == 5 {
			for k, v := range extractStringMap(args[4]) {
				hdrs[k] = v
			}
		}
		if endpoints == nil {
			return nil, fmt.Errorf("http.call: bu kontekstda nomli manzillar mavjud emas")
		}
		if gate.preparing { // yuborib bölmaydigan sörov tasdiqqa taklif qilinmaydi
			if err := endpoints.Check(name); err != nil {
				return nil, fmt.Errorf("http.call(%q): %w", name, err)
			}
		}
		if err := gate.check(method, name, path, endpoints.ChangesData(name)); err != nil {
			return nil, err
		}
		status, raw, err := endpoints.Call(name, method, path, body, hdrs)
		if err != nil {
			return nil, fmt.Errorf("http.call(%q): %w", name, err)
		}
		return httpResponseObject(status, raw), nil
	}}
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
