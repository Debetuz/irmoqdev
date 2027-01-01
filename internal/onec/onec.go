// Package onec - 1C:Enterprise standart OData interfeysi uchun FAQAT O'QIYDIGAN mijoz
// (2026-12-06, docs/onec_bux_reja_2026-12-06.md, 2-bosqich).
//
// Paket 1C konfiguratsiyasini bilmaydi: obyekt nomlari (Catalog_Номенклатура,
// Document_РеализацияТоваровУслуг) chaqiruvchidan keladi. U faqat protokolni biladi:
//
//	<baza>/odata/standard.odata/<Obyekt>?$format=json&$filter=...&$select=...&$top=...&$skip=...
//	<baza>/odata/standard.odata/<Obyekt>(guid'...')?$format=json
//
// Qoidalar:
//   - faqat GET; 1C'ga hech narsa yozilmaydi;
//   - JSON sonlari float64 ga AYLANMAYDI: json.Number -> decimal.Decimal (eksponenta ham aniq);
//   - obyekt nomi va kalit qat'iy tekshiriladi (manzilga boshqa yo'l qo'shib bo'lmaydi);
//   - yo'naltirish (redirect) boshqa xostga o'tkazilmaydi;
//   - parol xato matnlariga va jurnalga tushmaydi.
package onec

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

const (
	// ServicePath - 1C standart OData interfeysining yo'li.
	ServicePath = "/odata/standard.odata"
	// DefaultTimeout - bitta so'rov vaqti.
	DefaultTimeout = 30 * time.Second
	// MaxBodyBytes - bitta javobning eng katta hajmi.
	MaxBodyBytes = 32 << 20
	// PageSize - List(All) da bitta so'rovdagi qatorlar.
	PageSize = 500
	// DefaultMaxRows - List(All) ning standart chegarasi (cheksiz o'qish bo'lmasin).
	DefaultMaxRows = 50000
)

// Config - bitta 1C bazasiga ulanish.
type Config struct {
	URL      string        // http://server/Baza yoki to'liq .../odata/standard.odata
	User     string        // 1C foydalanuvchisi (OData huquqi bilan)
	Password string        // ochiq parol (saqlash va ${env:...} - chaqiruvchining ishi)
	Timeout  time.Duration // 0 - DefaultTimeout
}

// Client - OData mijozi. Bir nechta goroutine'dan bir vaqtda ishlatish mumkin.
type Client struct {
	base     *url.URL // .../odata/standard.odata (oxirida "/"siz)
	user     string
	password string
	hc       *http.Client
}

// ErrorKind - xato turi (UI maslahatni shunga qarab beradi).
type ErrorKind string

const (
	KindConnect     ErrorKind = "connect"      // server javob bermadi
	KindAuth        ErrorKind = "auth"         // 401/403
	KindNotFound    ErrorKind = "not_found"    // obyekt OData tarkibida yo'q yoki element topilmadi
	KindNoService   ErrorKind = "no_service"   // OData yoqilmagan / baza vebda e'lon qilinmagan
	KindBadRequest  ErrorKind = "bad_request"  // $filter va boshqalarda xato
	KindServer      ErrorKind = "server"       // 1C ichki xatosi
	KindBadResponse ErrorKind = "bad_response" // javob JSON emas yoki juda katta
)

// Error - 1C/OData xatosi: tur, HTTP holati, 1C xabari va foydalanuvchiga maslahat.
type Error struct {
	Kind    ErrorKind
	Status  int
	Entity  string
	Message string // 1C qaytargan matn (bo'lsa)
	Hint    string // nima qilish kerak
}

func (e *Error) Error() string {
	var b strings.Builder
	b.WriteString("1C")
	if e.Entity != "" {
		b.WriteString(" ")
		b.WriteString(e.Entity)
	}
	b.WriteString(": ")
	switch e.Kind {
	case KindConnect:
		b.WriteString("serverga ulanib bo'lmadi")
	case KindAuth:
		b.WriteString("kirish rad etildi")
	case KindNotFound:
		b.WriteString("topilmadi")
	case KindNoService:
		b.WriteString("OData interfeysi topilmadi")
	case KindBadRequest:
		b.WriteString("so'rov noto'g'ri")
	case KindBadResponse:
		b.WriteString("javobni o'qib bo'lmadi")
	default:
		b.WriteString("server xatosi")
	}
	if e.Status != 0 {
		fmt.Fprintf(&b, " (HTTP %d)", e.Status)
	}
	if e.Message != "" {
		b.WriteString(": ")
		b.WriteString(e.Message)
	}
	if e.Hint != "" {
		b.WriteString(". ")
		b.WriteString(e.Hint)
	}
	return b.String()
}

// Maslahatlar (o'zbek lotin - boshqa server xabarlari kabi; UI ularni Kind bo'yicha tarjima qiladi).
const (
	hintPublish  = "1C bazasi vebda e'lon qilinganini va manzilni tekshiring (Конфигуратор -> Администрирование -> Публикация на веб-сервере, \"Публиковать стандартный интерфейс OData\")"
	hintAuth     = "1C foydalanuvchisi nomi va parolini tekshiring; foydalanuvchida OData uchun huquq (masalan \"Удаленный доступ: стандартный интерфейс OData\") bo'lishi kerak"
	hintComposit = "obyektni 1C'da \"Настройка стандартного интерфейса OData\" ishlovida (Администрирование -> Синхронизация данных) belgilang"
)

var (
	// entityRe - OData obyekt nomi: Catalog_Номенклатура, Document_X_Товары, AccumulationRegister_Y_RecordType.
	entityRe = regexp.MustCompile(`^[\p{L}_][\p{L}\p{N}_]{0,250}$`)
	guidRe   = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

// EmptyRef - 1C bo'sh havolasi.
const EmptyRef = "00000000-0000-0000-0000-000000000000"

// ValidEntity - OData obyekt nomi qoidaga mosmi.
func ValidEntity(name string) bool { return entityRe.MatchString(name) }

// ValidGUID - 1C GUID ko'rinishi.
func ValidGUID(s string) bool { return guidRe.MatchString(s) }

// New - mijoz. hc nil bo'lsa ichki http.Client (Timeout bilan, boshqa xostga yo'naltirishsiz).
func New(cfg Config, hc *http.Client) (*Client, error) {
	base, err := ServiceURL(cfg.URL)
	if err != nil {
		return nil, err
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	if hc == nil {
		host := base.Host
		hc = &http.Client{Timeout: timeout, CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("yo'naltirishlar soni 5 dan oshdi")
			}
			if req.URL.Host != host {
				return fmt.Errorf("boshqa serverga yo'naltirish rad etildi: %s", req.URL.Host)
			}
			return nil
		}}
	}
	return &Client{base: base, user: cfg.User, password: cfg.Password, hc: hc}, nil
}

// ServiceURL - foydalanuvchi bergan manzildan OData xizmati manzili:
// "http://srv/Baza" -> "http://srv/Baza/odata/standard.odata".
func ServiceURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("1C manzili noto'g'ri: %q (masalan http://server/Baza)", raw)
	}
	if u.User != nil {
		return nil, errors.New("1C manzilida login/parol yozilmaydi - ular alohida maydonlarda")
	}
	u.RawQuery, u.Fragment = "", ""
	p := strings.TrimRight(u.Path, "/")
	low := strings.ToLower(p)
	if strings.HasSuffix(low, "/odata/standard.odata") {
		p = p[:len(p)-len(ServicePath)]
	}
	u.Path = p + ServicePath
	u.RawPath = ""
	return u, nil
}

// BaseURL - xizmat manzili (parolsiz; ko'rsatish uchun).
func (c *Client) BaseURL() string { return c.base.String() }

// ListOptions - $filter va boshqalar. 1C OData v3 sintaksisi chaqiruvchidan keladi.
type ListOptions struct {
	Filter  string
	Select  string
	OrderBy string
	Expand  string
	Top     int  // 0 - chegarasiz (All bilan) yoki 1C standarti
	Skip    int  //
	All     bool // sahifalab hammasini o'qish ($top/$skip), MaxRows gacha
	MaxRows int  // All uchun chegara; 0 - DefaultMaxRows. Oshsa - xato (jim kesilmaydi)
}

// List - obyekt to'plami (Catalog_X, Document_X, Document_X_Товары ...).
func (c *Client) List(ctx context.Context, entity string, o ListOptions) ([]map[string]any, error) {
	if !ValidEntity(entity) {
		return nil, fmt.Errorf("1C: obyekt nomi noto'g'ri: %q", entity)
	}
	if o.Top < 0 || o.Skip < 0 || o.MaxRows < 0 {
		return nil, errors.New("1C: $top/$skip manfiy bo'lishi mumkin emas")
	}
	if !o.All {
		return c.page(ctx, entity, o, o.Top, o.Skip)
	}
	maxRows := o.MaxRows
	if maxRows == 0 {
		maxRows = DefaultMaxRows
	}
	if o.OrderBy == "" {
		o.OrderBy = "Ref_Key" // sahifalar orasida tartib barqaror bo'lsin (katalog va hujjatlarda bor)
	}
	var out []map[string]any
	skip := o.Skip
	for {
		size := PageSize
		if o.Top > 0 && o.Top-len(out) < size {
			size = o.Top - len(out)
		}
		rows, err := c.page(ctx, entity, o, size, skip)
		if err != nil {
			return nil, err
		}
		out = append(out, rows...)
		if len(out) > maxRows {
			return nil, fmt.Errorf("1C %s: %d qatordan ko'p - filtr bering yoki chegarani oshiring", entity, maxRows)
		}
		if len(rows) < size || (o.Top > 0 && len(out) >= o.Top) {
			return out, nil
		}
		skip += len(rows)
	}
}

func (c *Client) page(ctx context.Context, entity string, o ListOptions, top, skip int) ([]map[string]any, error) {
	q := url.Values{}
	q.Set("$format", "json")
	set := func(k, v string) {
		if v = strings.TrimSpace(v); v != "" {
			q.Set(k, v)
		}
	}
	set("$filter", o.Filter)
	set("$select", o.Select)
	set("$orderby", o.OrderBy)
	set("$expand", o.Expand)
	if top > 0 {
		q.Set("$top", strconv.Itoa(top))
	}
	if skip > 0 {
		q.Set("$skip", strconv.Itoa(skip))
	}
	v, err := c.get(ctx, entity, entity, q)
	if err != nil {
		return nil, err
	}
	m, _ := v.(map[string]any)
	arr, ok := m["value"].([]any)
	if !ok {
		return nil, &Error{Kind: KindBadResponse, Entity: entity, Message: "\"value\" massivi yo'q"}
	}
	out := make([]map[string]any, 0, len(arr))
	for _, r := range arr {
		if rm, ok := r.(map[string]any); ok {
			delete(rm, "odata.metadata")
			out = append(out, rm)
		}
	}
	return out, nil
}

// Get - bitta element GUID bo'yicha (Catalog_X(guid'...')). Topilmasa - Error{Kind: KindNotFound}.
func (c *Client) Get(ctx context.Context, entity, key string, expand string) (map[string]any, error) {
	if !ValidEntity(entity) {
		return nil, fmt.Errorf("1C: obyekt nomi noto'g'ri: %q", entity)
	}
	if !ValidGUID(key) {
		return nil, fmt.Errorf("1C: kalit GUID bo'lishi kerak: %q", key)
	}
	q := url.Values{}
	q.Set("$format", "json")
	if expand = strings.TrimSpace(expand); expand != "" {
		q.Set("$expand", expand)
	}
	v, err := c.get(ctx, entity, entity+"(guid'"+strings.ToLower(key)+"')", q)
	if err != nil {
		return nil, err
	}
	out, ok := v.(map[string]any)
	if !ok {
		return nil, &Error{Kind: KindBadResponse, Entity: entity, Message: "obyekt kutilgan edi"}
	}
	delete(out, "odata.metadata")
	return out, nil
}

// ServiceInfo - xizmat hujjati: OData tarkibida e'lon qilingan obyektlar.
type ServiceInfo struct {
	URL      string
	Entities []string
}

// Ping - ulanishni tekshiradi va e'lon qilingan obyektlar ro'yxatini qaytaradi.
func (c *Client) Ping(ctx context.Context) (*ServiceInfo, error) {
	q := url.Values{}
	q.Set("$format", "json")
	v, err := c.get(ctx, "", "", q)
	if err != nil {
		return nil, err
	}
	info := &ServiceInfo{URL: c.BaseURL()}
	m, _ := v.(map[string]any)
	arr, ok := m["value"].([]any)
	if !ok {
		return nil, &Error{Kind: KindNoService, Message: "xizmat hujjati emas", Hint: hintPublish}
	}
	for _, it := range arr {
		e, _ := it.(map[string]any)
		n, _ := e["name"].(string)
		if n == "" {
			n, _ = e["url"].(string)
		}
		if n != "" {
			info.Entities = append(info.Entities, n)
		}
	}
	return info, nil
}

func (c *Client) get(ctx context.Context, entity, path string, q url.Values) (any, error) {
	u := *c.base
	if path != "" {
		u.Path = c.base.Path + "/" + path
	} else {
		u.Path = c.base.Path + "/"
	}
	// Bo'sh joy %20 bilan (url.Values.Encode "+" beradi): 1C "+"ni bo'sh joy deb o'qimaydi va $filter
	// jimgina noto'g'ri natija qaytaradi (2026-12-07, Reliz_65.1). Qiymatdagi haqiqiy "+" baribir %2B bo'ladi.
	u.RawQuery = strings.ReplaceAll(q.Encode(), "+", "%20")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("1C: so'rov tuzilmadi: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if c.user != "" {
		req.SetBasicAuth(c.user, c.password)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &Error{Kind: KindConnect, Entity: entity, Message: scrub(err.Error(), c.password), Hint: hintPublish}
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, MaxBodyBytes+1))
	if err != nil {
		// Javob yarmida bekor bölgan: 1C xatosi emas. Transport bekor qiliş sababini (context.Cause) ham qaytarişi mumkin.
		if ctx.Err() != nil && (errors.Is(err, ctx.Err()) || errors.Is(err, context.Cause(ctx))) {
			return nil, ctx.Err()
		}
		return nil, &Error{Kind: KindConnect, Entity: entity, Status: resp.StatusCode, Message: err.Error()}
	}
	if len(raw) > MaxBodyBytes {
		return nil, &Error{Kind: KindBadResponse, Entity: entity, Status: resp.StatusCode, Message: fmt.Sprintf("javob %d MB dan katta", MaxBodyBytes>>20), Hint: "filtr yoki $select bering"}
	}
	if resp.StatusCode >= 300 {
		return nil, classify(resp.StatusCode, entity, strings.Contains(path, "("), raw)
	}
	v, err := decode(raw)
	if err != nil {
		hint := ""
		if looksHTML(raw) {
			hint = hintPublish
		}
		return nil, &Error{Kind: KindBadResponse, Entity: entity, Status: resp.StatusCode, Message: "JSON emas", Hint: hint}
	}
	return v, nil
}

// classify - HTTP holati va 1C xato matnidan Error. keyed - bitta element so'ralgan (Catalog_X(guid'...')):
// unda 404 elementning yo'qligi, OData tarkibi haqidagi maslahat berilmaydi.
func classify(status int, entity string, keyed bool, raw []byte) *Error {
	msg := odataMessage(raw)
	e := &Error{Status: status, Entity: entity, Message: msg}
	low := strings.ToLower(msg)
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		e.Kind, e.Hint = KindAuth, hintAuth
	case status == http.StatusNotFound && entity == "":
		e.Kind, e.Hint = KindNoService, hintPublish
	case status == http.StatusNotFound || strings.Contains(low, "не найден") || strings.Contains(low, "not found"):
		e.Kind = KindNotFound
		if entity != "" && !keyed { // to'plam topilmadi - obyekt OData tarkibida yo'q
			e.Hint = hintComposit
		}
	case status >= 500:
		e.Kind = KindServer
	default:
		e.Kind = KindBadRequest
	}
	if e.Message == "" && looksHTML(raw) && e.Kind != KindAuth {
		e.Hint = hintPublish
	}
	return e
}

// odataMessage - {"odata.error":{"code":"..","message":{"lang":"ru","value":".."}}} dan matn.
func odataMessage(raw []byte) string {
	var body struct {
		Err struct {
			Code    string `json:"code"`
			Message struct {
				Value string `json:"value"`
			} `json:"message"`
		} `json:"odata.error"`
	}
	if json.Unmarshal(raw, &body) == nil && body.Err.Message.Value != "" {
		return strings.TrimSpace(body.Err.Message.Value)
	}
	return ""
}

func looksHTML(raw []byte) bool {
	t := bytes.TrimSpace(raw)
	return bytes.HasPrefix(t, []byte("<"))
}

func scrub(s, secret string) string {
	if secret == "" {
		return s
	}
	return strings.ReplaceAll(s, secret, "***")
}

// decode - JSON -> any; sonlar decimal.Decimal bo'ladi (float64 hech qachon).
func decode(raw []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	return Normalize(v)
}

// Normalize - json.Number -> decimal.Decimal (eksponenta bilan ham aniq), qolganlari o'zgarishsiz.
func Normalize(v any) (any, error) {
	switch x := v.(type) {
	case json.Number:
		d, err := decimal.NewFromString(x.String())
		if err != nil {
			return nil, fmt.Errorf("son o'qilmadi: %q", x.String())
		}
		return d, nil
	case map[string]any:
		for k, val := range x {
			nv, err := Normalize(val)
			if err != nil {
				return nil, err
			}
			x[k] = nv
		}
		return x, nil
	case []any:
		for i, val := range x {
			nv, err := Normalize(val)
			if err != nil {
				return nil, err
			}
			x[i] = nv
		}
		return x, nil
	default:
		return v, nil
	}
}

// IsNotFound - element yoki obyekt topilmadi.
func IsNotFound(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Kind == KindNotFound
}
