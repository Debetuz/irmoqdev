package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/internal/onec"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// 1C bazasi bilan ulanish (2026-12-06, docs/onec_bux_reja_2026-12-06.md, 2-bosqich):
//
//	GET  /api/v1/onec/sources               - e'lon qilingan ulanishlar va ularning sozlamasi (parolsiz) - admin
//	PUT  /api/v1/onec/sources/{name}         {url, user, password?, clear_password?, timeout_sec?} - admin
//	POST /api/v1/onec/sources/{name}/check   - ulanishni tekshirish: {ok, url, entities, count} yoki {ok:false, kind, error} - admin
//
// Ulanish NOMI sxemada (app.yaml onec_sources), manzil/login/parol - bazada (`irmoq_settings`,
// kalit "onec_source.<nom>"), chunki ular o'rnatishga xos. Parol API javobida qaytarilmaydi;
// "${env:NOM}" - muhit o'zgaruvchisidan. Skriptlar `onec.<nom>.list/get` orqali faqat O'QIYDI.

const settingOneCPrefix = "onec_source."

// oneCConfig - bazada saqlanadigan sozlama.
type oneCConfig struct {
	URL        string `json:"url"`
	User       string `json:"user"`
	Password   string `json:"password,omitempty"`
	TimeoutSec int    `json:"timeout_sec,omitempty"`
}

var errOneCNotConfigured = errors.New("1C ulanishi sozlanmagan")

func (c oneCConfig) resolvedPassword() string {
	p := c.Password
	if strings.HasPrefix(p, "${env:") && strings.HasSuffix(p, "}") {
		return os.Getenv(p[len("${env:") : len(p)-1])
	}
	return p
}

func (s *Server) oneCConfig(ctx context.Context, name string) (oneCConfig, error) {
	var cfg oneCConfig
	ss, ok := s.Store.(storage.SettingsStore)
	if !ok {
		return cfg, nil
	}
	raw, found, err := ss.Setting(ctx, settingOneCPrefix+strings.ToLower(name))
	if err != nil || !found || raw == "" {
		return cfg, err
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return oneCConfig{}, fmt.Errorf("1C ulanishi sozlamasi noto'g'ri saqlangan: %w", err)
	}
	return cfg, nil
}

// oneCClient - e'lon qilingan ulanish uchun mijoz.
func (s *Server) oneCClient(ctx context.Context, name string) (*onec.Client, error) {
	src := s.reg().OneCSource(name)
	if src == nil {
		return nil, fmt.Errorf("%w: %q ulanishi app.yaml onec_sources da e'lon qilinmagan", storage.ErrNotFound, name)
	}
	cfg, err := s.oneCConfig(ctx, src.Name)
	if err != nil {
		return nil, err
	}
	if cfg.URL == "" {
		return nil, fmt.Errorf("%w: %q - administrator \"Система -> Подключение к 1С\" sahifasida manzil va loginni kiritsin", errOneCNotConfigured, src.Name)
	}
	return onec.New(onec.Config{URL: cfg.URL, User: cfg.User, Password: cfg.resolvedPassword(), Timeout: time.Duration(cfg.TimeoutSec) * time.Second}, s.OneCHTTP)
}

func oneCSourceJSON(name string, syn any, cfg oneCConfig) map[string]any {
	return map[string]any{
		"name": name, "synonyms": syn, "url": cfg.URL, "user": cfg.User, "timeout_sec": cfg.TimeoutSec,
		"has_password":      cfg.Password != "",
		"password_from_env": strings.HasPrefix(cfg.Password, "${env:"),
		"configured":        cfg.URL != "",
	}
}

func (s *Server) handleOneCSources(w http.ResponseWriter, r *http.Request) {
	out := []map[string]any{}
	for _, src := range s.reg().OneCSources() {
		cfg, err := s.oneCConfig(r.Context(), src.Name)
		if err != nil {
			writeError(w, err)
			return
		}
		out = append(out, oneCSourceJSON(src.Name, synJSON(src.Synonyms), cfg))
	}
	_, supported := s.Store.(storage.SettingsStore)
	writeJSON(w, http.StatusOK, map[string]any{"sources": out, "supported": supported})
}

func (s *Server) handleOneCSourcePut(w http.ResponseWriter, r *http.Request) {
	src := s.reg().OneCSource(r.PathValue("name"))
	if src == nil {
		writeError(w, fmt.Errorf("%w: %q ulanishi e'lon qilinmagan", storage.ErrNotFound, r.PathValue("name")))
		return
	}
	ss, ok := s.Store.(storage.SettingsStore)
	if !ok {
		writeError(w, fmt.Errorf("baza sozlamalarni saqlamaydi"))
		return
	}
	var req struct {
		URL           string  `json:"url"`
		User          string  `json:"user"`
		Password      *string `json:"password"`
		ClearPassword bool    `json:"clear_password"`
		TimeoutSec    int     `json:"timeout_sec"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	cur, err := s.oneCConfig(r.Context(), src.Name)
	if err != nil {
		writeError(w, err)
		return
	}
	cfg := oneCConfig{URL: strings.TrimSpace(req.URL), User: strings.TrimSpace(req.User), Password: cur.Password, TimeoutSec: req.TimeoutSec}
	switch {
	case req.ClearPassword:
		cfg.Password = ""
	case req.Password != nil && *req.Password != "":
		cfg.Password = *req.Password
	}
	if cfg.TimeoutSec < 0 || cfg.TimeoutSec > 600 {
		writeError(w, fmt.Errorf("timeout_sec 0..600 oralig'ida bo'lishi kerak"))
		return
	}
	if cfg.URL != "" {
		if _, err := onec.ServiceURL(cfg.URL); err != nil {
			writeError(w, err)
			return
		}
	}
	raw, _ := json.Marshal(cfg)
	if err := ss.SetSetting(r.Context(), settingOneCPrefix+strings.ToLower(src.Name), string(raw)); err != nil {
		writeError(w, err)
		return
	}
	slog.Info("onec source changed", "user", principalName(r), "source", src.Name, "url", cfg.URL, "login", cfg.User)
	writeJSON(w, http.StatusOK, oneCSourceJSON(src.Name, synJSON(src.Synonyms), cfg))
}

// handleOneCCheck - ulanishni tekshiradi. 1C xatosi HTTP xatosi emas: javob {ok:false, kind, error},
// sahifa uni foydalanuvchiga maslahat bilan ko'rsatadi.
func (s *Server) handleOneCCheck(w http.ResponseWriter, r *http.Request) {
	c, err := s.oneCClient(r.Context(), r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	info, err := c.Ping(ctx)
	if err != nil {
		out := map[string]any{"ok": false, "url": c.BaseURL(), "error": err.Error(), "kind": "connect"}
		var oe *onec.Error
		if errors.As(err, &oe) {
			out["kind"] = string(oe.Kind)
			out["status"] = oe.Status
		}
		writeJSON(w, http.StatusOK, out)
		return
	}
	sample := info.Entities
	if len(sample) > 200 {
		sample = sample[:200]
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "url": info.URL, "count": len(info.Entities), "entities": sample})
}

// oneCReader - skriptlarga beriladigan o'quvchi (businesslogic.OneCReader); so'rov joriy ctx bilan.
type oneCReader struct {
	s       *Server
	ctx     context.Context
	clients map[string]*onec.Client
}

func (s *Server) scriptOneC(ctx context.Context) businesslogic.OneCReader {
	if len(s.reg().OneCSources()) == 0 {
		return nil
	}
	return &oneCReader{s: s, ctx: ctx, clients: map[string]*onec.Client{}}
}

func (o *oneCReader) Sources() []string {
	var out []string
	for _, src := range o.s.reg().OneCSources() {
		out = append(out, src.Name)
	}
	return out
}

func (o *oneCReader) client(name string) (*onec.Client, error) {
	if c := o.clients[name]; c != nil {
		return c, nil
	}
	c, err := o.s.oneCClient(o.ctx, name)
	if err != nil {
		return nil, err
	}
	o.clients[name] = c
	return c, nil
}

func (o *oneCReader) List(source, entity string, opt businesslogic.OneCListOptions) ([]map[string]interface{}, error) {
	c, err := o.client(source)
	if err != nil {
		return nil, err
	}
	return c.List(o.ctx, entity, onec.ListOptions{Filter: opt.Filter, Select: opt.Select, OrderBy: opt.OrderBy, Expand: opt.Expand,
		Top: opt.Top, Skip: opt.Skip, All: opt.All})
}

func (o *oneCReader) Get(source, entity, key, expand string) (map[string]interface{}, error) {
	c, err := o.client(source)
	if err != nil {
		return nil, err
	}
	m, err := c.Get(o.ctx, entity, key, expand)
	if onec.IsNotFound(err) {
		var oe *onec.Error
		if errors.As(err, &oe) && oe.Hint == "" { // element yo'q (obyekt OData tarkibida bor)
			return nil, nil
		}
	}
	return m, err
}

// oneCSourcesMeta - ulanişlar nomi; configured (O196) - manzili kiritilgan: kiritilmaguniça UI 1C tugmalarini körsatmaydi. Sozlama
// öqilmasa tugma qoladi, sababini amalning özi aytadi.
func (s *Server) oneCSourcesMeta(ctx context.Context, list []metadata.OneCSourceDef) []map[string]any {
	out := make([]map[string]any, 0, len(list))
	for _, src := range list {
		cfg, err := s.oneCConfig(ctx, src.Name)
		out = append(out, map[string]any{"name": src.Name, "synonyms": synJSON(src.Synonyms), "configured": err != nil || cfg.URL != ""})
	}
	return out
}
