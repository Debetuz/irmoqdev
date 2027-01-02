package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Nomli tashqi HTTP manzillar (2026-12-08, IRMOQ 0.29; metadata/httpendpoint.go).
//
// Sxema (`app.yaml http_endpoints`) faqat nomni e'lon qiladi. Manzil, kalit sarlavhalari va vaqt chegarasi - bazadagi
// sozlamada (`http_endpoint.<nom>`, outbox manzillari bilan bir xil shakl; qiymatda `${env:NOM}`). Ishlov skripti
// `http.call(nom, method, path, ...)` bilan chaqiradi: kalit skriptga ham, konfiguratsiyaga ham kirmaydi.
// Yo'naltirishga ergashilmaydi (manzil sozlamada aniq), javob 2 MB gacha.

const (
	settingHTTPEndpointPrefix = "http_endpoint."
	httpEndpointMaxBody       = 2 << 20
)

func (s *Server) httpEndpointConfig(ctx context.Context, name string) (outboxConfig, error) {
	var cfg outboxConfig
	ss, ok := s.Store.(storage.SettingsStore)
	if !ok {
		return cfg, nil
	}
	raw, found, err := ss.Setting(ctx, settingHTTPEndpointPrefix+strings.ToLower(name))
	if err != nil || !found || raw == "" {
		return cfg, err
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return outboxConfig{}, fmt.Errorf("http manzili sozlamasi noto'g'ri saqlangan: %w", err)
	}
	return cfg, nil
}

// endpointCaller — skriptlarga beriladigan businesslogic.HTTPEndpointCaller (so'rov joriy ctx bilan).
type endpointCaller struct {
	s   *Server
	ctx context.Context
}

func (s *Server) scriptEndpoints(ctx context.Context) businesslogic.HTTPEndpointCaller {
	return endpointCaller{s: s, ctx: ctx}
}

func (c endpointCaller) find(name string) (ep *metadata.HTTPEndpointDef, cfg outboxConfig, err error) {
	if ep = c.s.reg().HTTPEndpoint(name); ep == nil {
		return nil, cfg, fmt.Errorf("%q manzili app.yaml http_endpoints da e'lon qilinmagan", name)
	}
	if cfg, err = c.s.httpEndpointConfig(c.ctx, ep.Name); err == nil && cfg.URL == "" {
		err = fmt.Errorf("%q manzili sozlanmagan - administrator \"Система -> Внешние сервисы\" sahifasida kiritsin", ep.Name)
	}
	return ep, cfg, err
}

func (c endpointCaller) Check(name string) error {
	_, _, err := c.find(name)
	return err
}

func (c endpointCaller) ChangesData(name string) bool {
	ep := c.s.reg().HTTPEndpoint(name)
	return ep != nil && ep.ChangesData
}

func (c endpointCaller) Call(name, method, path, body string, headers map[string]string) (int, []byte, error) {
	ep, cfg, err := c.find(name)
	if err != nil {
		return 0, nil, err
	}
	timeout := time.Duration(cfg.TimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	ctx := c.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	rctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var rb io.Reader
	if body != "" {
		rb = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(rctx, method, strings.TrimRight(cfg.URL, "/")+path, rb)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("User-Agent", "IRMOQ")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	for k, v := range cfg.Headers { // sozlamadagi sarlavhalar (kalitlar) skriptnikidan ustun
		req.Header.Set(k, envValue(v))
	}
	client := c.s.OutboxHTTP
	if client == nil {
		client = &http.Client{}
	}
	cl := *client
	cl.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := cl.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("%s %s: %v", method, ep.Name, redactURL(err, cfg.URL))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, httpEndpointMaxBody+1))
	if err != nil {
		return 0, nil, err
	}
	if len(raw) > httpEndpointMaxBody {
		return 0, nil, fmt.Errorf("%s javobi %d MB dan katta", ep.Name, httpEndpointMaxBody>>20)
	}
	return resp.StatusCode, raw, nil
}

// redactURL — xato matnidan sozlamadagi manzilning so'rov/yo'l qismini olib tashlaydi (manzilda kalit bo'lishi mumkin).
func redactURL(err error, base string) string {
	msg := err.Error()
	if u, perr := url.Parse(base); perr == nil && u.Host != "" {
		msg = strings.ReplaceAll(msg, strings.TrimRight(base, "/"), u.Scheme+"://"+u.Host+"/...")
	}
	return msg
}

// ---- Boshqaruv API (faqat administrator) ----

// GET /api/v1/http-endpoints — sarlavha QIYMATLARI qaytarilmaydi; changes_data - har sörov taşqi tizimni özgartiradi (sxemadan).
func (s *Server) handleHTTPEndpoints(w http.ResponseWriter, r *http.Request) {
	out := []map[string]any{}
	for _, ep := range s.reg().HTTPEndpoints() {
		cfg, err := s.httpEndpointConfig(r.Context(), ep.Name)
		if err != nil {
			writeError(w, err)
			return
		}
		m := outboxEndpointJSON(ep.Name, synJSON(ep.Synonyms), cfg)
		m["changes_data"] = ep.ChangesData
		out = append(out, m)
	}
	writeJSON(w, http.StatusOK, map[string]any{"endpoints": out})
}

// PUT /api/v1/http-endpoints/{name} {url, headers: {Nom: "qiymat" | null (saqlansin)}, timeout_sec}.
func (s *Server) handleHTTPEndpointPut(w http.ResponseWriter, r *http.Request) {
	ep := s.reg().HTTPEndpoint(r.PathValue("name"))
	if ep == nil {
		writeError(w, fmt.Errorf("%w: %q manzili app.yaml http_endpoints da e'lon qilinmagan", storage.ErrNotFound, r.PathValue("name")))
		return
	}
	cur, err := s.httpEndpointConfig(r.Context(), ep.Name)
	if err != nil {
		writeError(w, err)
		return
	}
	cfg, err := decodeEndpointConfig(r, cur, false)
	if err != nil {
		writeError(w, err)
		return
	}
	ss, ok := s.Store.(storage.SettingsStore)
	if !ok {
		writeError(w, fmt.Errorf("baza sozlamalarni saqlamaydi"))
		return
	}
	raw, _ := json.Marshal(cfg)
	if err := ss.SetSetting(r.Context(), settingHTTPEndpointPrefix+strings.ToLower(ep.Name), string(raw)); err != nil {
		writeError(w, err)
		return
	}
	slog.Info("http endpoint changed", "user", principalName(r), "endpoint", ep.Name, "url", cfg.URL)
	writeJSON(w, http.StatusOK, outboxEndpointJSON(ep.Name, synJSON(ep.Synonyms), cfg))
}

// decodeEndpointConfig — PUT tanasi: url (so'rov qatorisiz), sarlavhalar (null - eski qiymat saqlanadi, yo'q - o'chiriladi),
// timeout_sec 0..300, max_attempts (faqat withAttempts) 0..100.
func decodeEndpointConfig(r *http.Request, cur outboxConfig, withAttempts bool) (outboxConfig, error) {
	var req struct {
		URL         string             `json:"url"`
		Headers     map[string]*string `json:"headers"`
		TimeoutSec  int                `json:"timeout_sec"`
		MaxAttempts int                `json:"max_attempts"`
	}
	if err := decodeJSON(r, &req); err != nil {
		return outboxConfig{}, err
	}
	cfg := outboxConfig{URL: strings.TrimSpace(req.URL), TimeoutSec: req.TimeoutSec}
	if withAttempts {
		cfg.MaxAttempts = req.MaxAttempts
	}
	if cfg.URL != "" && withAttempts && isMailURL(cfg.URL) { // B73: outbox manzili - pochta serveri
		pu, err := url.Parse(cfg.URL)
		if err != nil || pu.Hostname() == "" || (pu.Path != "" && pu.Path != "/") || pu.RawQuery != "" || pu.Fragment != "" {
			return outboxConfig{}, fmt.Errorf("pochta manzili - smtp://login@server:587 yoki smtps://login@server:465 ko'rinishida")
		}
		if _, has := pu.User.Password(); has {
			return outboxConfig{}, fmt.Errorf("parolni URL'ga emas, Password sarlavhasiga yozing (u qaytarilmaydi)")
		}
	} else if cfg.URL != "" {
		pu, err := url.Parse(cfg.URL)
		if err != nil || (pu.Scheme != "http" && pu.Scheme != "https") || pu.Host == "" || pu.RawQuery != "" || pu.Fragment != "" {
			return outboxConfig{}, fmt.Errorf("url - http(s)://xost/yo'l ko'rinishida bo'lishi kerak (so'rov qatori va # siz)")
		}
	}
	if cfg.TimeoutSec < 0 || cfg.TimeoutSec > 300 || cfg.MaxAttempts < 0 || cfg.MaxAttempts > 100 {
		return outboxConfig{}, fmt.Errorf("timeout_sec 0..300, max_attempts 0..100 oralig'ida bo'lishi kerak")
	}
	for k, v := range req.Headers {
		k = strings.TrimSpace(k)
		if k == "" || strings.ContainsAny(k, " :\r\n") || strings.EqualFold(k, "Idempotency-Key") || strings.EqualFold(k, "Host") {
			return outboxConfig{}, fmt.Errorf("sarlavha nomi %q noto'g'ri", k)
		}
		if cfg.Headers == nil {
			cfg.Headers = map[string]string{}
		}
		switch {
		case v == nil:
			if old, ok := cur.Headers[k]; ok {
				cfg.Headers[k] = old
			}
		case strings.ContainsAny(*v, "\r\n"):
			return outboxConfig{}, fmt.Errorf("sarlavha %q qiymatida qator ko'chishi bo'lmasin", k)
		default:
			cfg.Headers[k] = *v
		}
	}
	return cfg, nil
}

func httpEndpointsMeta(list []metadata.HTTPEndpointDef) []map[string]any {
	out := make([]map[string]any, 0, len(list))
	for _, ep := range list {
		out = append(out, map[string]any{"name": ep.Name, "synonyms": synJSON(ep.Synonyms)})
	}
	return out
}
