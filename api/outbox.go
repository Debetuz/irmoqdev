package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Tashqi tizimlarga xabar navbati (outbox, 2026-12-07; storage/outbox.go, metadata/outbox.go).
//
// Hujjat o'tkazilganda skript `outbox.send(...)` bilan qo'ygan xabarlar o'tkazish tranzaksiyasida `irmoq_outbox` ga
// yoziladi. Bu fayldagi yuboruvchi Commit'dan KEYIN ularni oladi va manzil sozlamasidagi URL'ga yuboradi:
//   - 2xx - yuborildi (sent);
//   - tarmoq xatosi, 408/425/429/5xx - keyinroq qayta urinish (30 s, 1 daq, 2 daq, ... 1 soatgacha), urinishlar tugasa failed;
//   - boshqa javob (400, 401, 404, 3xx ...) - failed (qayta urinish foyda bermaydi; administrator tuzatib "Qayta yuborish").
// Har so'rovda `Idempotency-Key` (skriptdagi `key` yoki xabar id'si) - tashqi tizim takrorni tanishi uchun.
// Manzil, kalit va sarlavhalar sxemada EMAS, bazadagi sozlamada (`outbox_endpoint.<nom>`; qiymatda `${env:NOM}`).

const (
	settingOutboxPrefix   = "outbox_endpoint."
	outboxDefaultAttempts = 10
	outboxLease           = 2 * time.Minute
	outboxBatch           = 20
	outboxPoll            = 5 * time.Second
	outboxMaxBackoff      = time.Hour
	outboxRespRead        = 4096 // saqlanadigani - 4000 baytgaça, harf çegarasida (storage/outboxsql)
)

type outboxConfig struct {
	URL         string            `json:"url"`
	Headers     map[string]string `json:"headers,omitempty"`
	TimeoutSec  int               `json:"timeout_sec,omitempty"`
	MaxAttempts int               `json:"max_attempts,omitempty"`
}

var errOutboxNotConfigured = errors.New("manzil sozlanmagan")

func envValue(v string) string {
	if strings.HasPrefix(v, "${env:") && strings.HasSuffix(v, "}") {
		return os.Getenv(v[len("${env:") : len(v)-1])
	}
	return v
}

func (s *Server) outboxConfig(ctx context.Context, name string) (outboxConfig, error) {
	var cfg outboxConfig
	ss, ok := s.Store.(storage.SettingsStore)
	if !ok {
		return cfg, nil
	}
	raw, found, err := ss.Setting(ctx, settingOutboxPrefix+strings.ToLower(name))
	if err != nil || !found || raw == "" {
		return cfg, err
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return outboxConfig{}, fmt.Errorf("outbox manzili sozlamasi noto'g'ri saqlangan: %w", err)
	}
	return cfg, nil
}

// outboxState — yuboruvchi holati (bitta jarayonda bitta yuborish sikli).
type outboxState struct {
	once sync.Once
	wake chan struct{}
	mu   sync.Mutex // bir vaqtda bitta deliverOutbox
}

func (s *Server) outboxSt() *outboxState {
	s.outboxInit.Do(func() { s.outbox = &outboxState{wake: make(chan struct{}, 1)} })
	return s.outbox
}

// wakeOutbox — yuboruvchini darhol uyg'otadi (o'tkazishdan keyin; bloklamaydi).
func (s *Server) wakeOutbox() {
	select {
	case s.outboxSt().wake <- struct{}{}:
	default:
	}
}

// StartOutbox — yuboruvchini fonda ishga tushiradi (ctx bekor qilinguncha). Sxemada outbox_endpoints bo'lmasa - hech narsa.
func (s *Server) StartOutbox(ctx context.Context) {
	if len(s.reg().OutboxEndpoints()) == 0 && len(s.reg().TelegramBots()) == 0 {
		return
	}
	if _, ok := s.Store.(storage.OutboxStore); !ok {
		return
	}
	st := s.outboxSt()
	st.once.Do(func() {
		go func() {
			t := time.NewTicker(outboxPoll)
			defer t.Stop()
			for {
				if _, err := s.deliverOutbox(ctx); err != nil && ctx.Err() == nil {
					slog.Warn("outbox", "error", err)
				}
				select {
				case <-ctx.Done():
					return
				case <-t.C:
				case <-st.wake:
				}
			}
		}()
	})
}

// deliverOutbox — vaqti kelgan barcha xabarlarni yuboradi; qaytaradi: urinishlar soni.
func (s *Server) deliverOutbox(ctx context.Context) (int, error) {
	ob, ok := s.Store.(storage.OutboxStore)
	if !ok {
		return 0, nil
	}
	st := s.outboxSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	total := 0
	for ctx.Err() == nil {
		batch, err := ob.ClaimOutbox(ctx, s.now(), outboxBatch, outboxLease)
		if err != nil {
			return total, err
		}
		if len(batch) == 0 {
			return total, nil
		}
		for _, c := range batch {
			// Navbat uzoq: oldingilari yuborilguniça bu xabar bekor qilingan yoki matni almaşgan (qayta ötkazilgan) bölişi mumkin.
			now, err := ob.GetOutbox(ctx, c.ID)
			if errors.Is(err, storage.ErrNotFound) {
				continue
			}
			if err != nil {
				return total, err
			}
			m := *now
			if m.Status != storage.OutboxSending {
				if err := ob.FinishOutbox(ctx, m.ID, storage.OutboxResult{Status: storage.OutboxCanceled, NextAt: s.now()}); err != nil { // yuborilmaydi
					return total, err
				}
				continue
			}
			r := s.sendOutbox(ctx, m)
			r.Path, r.Body = m.Path, m.Body
			if err := ob.FinishOutbox(ctx, m.ID, r); err != nil {
				// Natija yozilmasa xabar ijara tugagaç qayta yuborilardi: taşqi matnsiz yana bir uriniladi. Bu ham yozilmasa baza işlamayapti -
				// navbatdagilar yuborilmaydi.
				slog.Warn("outbox: natija yozilmadi", "id", m.ID, "error", err)
				r.RespBody, r.Error = "", ""
				if err := ob.FinishOutbox(ctx, m.ID, r); err != nil {
					return total, err
				}
			}
			total++
		}
	}
	return total, ctx.Err()
}

// sendOutbox — bitta urinish; natija holati (sent / pending qayta urinish bilan / failed).
func (s *Server) sendOutbox(ctx context.Context, m storage.OutboxMessage) storage.OutboxResult {
	if strings.HasPrefix(m.Endpoint, tgEndpointPrefix) { // 2026-12-08: Telegram botlari (telegram.go)
		return s.tgSend(ctx, m)
	}
	now := s.now()
	cfg, err := s.outboxConfig(ctx, m.Endpoint)
	maxAttempts := cfg.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = outboxDefaultAttempts
	}
	retry := func(msg string, status int, body string) storage.OutboxResult {
		if m.Attempts+1 >= maxAttempts {
			return storage.OutboxResult{Status: storage.OutboxFailed, NextAt: now, Error: msg + fmt.Sprintf(" (urinishlar tugadi: %d)", m.Attempts+1), RespStatus: status, RespBody: body, At: now}
		}
		backoff := 30 * time.Second << min(m.Attempts, 10)
		if backoff > outboxMaxBackoff {
			backoff = outboxMaxBackoff
		}
		return storage.OutboxResult{Status: storage.OutboxPending, NextAt: now.Add(backoff), Error: msg, RespStatus: status, RespBody: body, At: now}
	}
	if err != nil {
		return retry(err.Error(), 0, "")
	}
	if cfg.URL == "" {
		return retry(errOutboxNotConfigured.Error()+" - administrator \"Система -> Исходящие сообщения\" sahifasida manzilni kiritsin", 0, "")
	}
	if isMailURL(cfg.URL) || m.Method == businesslogic.EmailMethod { // B73: pochta
		if !isMailURL(cfg.URL) {
			return storage.OutboxResult{Status: storage.OutboxFailed, NextAt: now, Error: "xat uçun manzil smtp:// yoki smtps:// bo'lishi kerak", At: now}
		}
		return s.sendMail(ctx, m, cfg, retry)
	}
	u := strings.TrimRight(cfg.URL, "/") + m.Path
	var body io.Reader
	if m.Body != "" {
		body = strings.NewReader(m.Body)
	}
	timeout := time.Duration(cfg.TimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	rctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(rctx, m.Method, u, body)
	if err != nil {
		return storage.OutboxResult{Status: storage.OutboxFailed, NextAt: now, Error: err.Error(), At: now}
	}
	if b := strings.TrimSpace(m.Body); strings.HasPrefix(b, "{") || strings.HasPrefix(b, "[") {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("User-Agent", "IRMOQ-outbox")
	for k, v := range m.Headers {
		req.Header.Set(k, v)
	}
	for k, v := range cfg.Headers {
		req.Header.Set(k, envValue(v))
	}
	key := m.Key
	if key == "" {
		key = m.ID
	}
	req.Header.Set("Idempotency-Key", key)
	client := s.OutboxHTTP
	if client == nil {
		client = &http.Client{}
	}
	c := *client
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse } // manzil sozlamada - yo'naltirishga ergashilmaydi
	resp, err := c.Do(req)
	if err != nil {
		return retry(err.Error(), 0, "")
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, outboxRespRead))
	switch code := resp.StatusCode; {
	case code >= 200 && code < 300:
		return storage.OutboxResult{Status: storage.OutboxSent, NextAt: now, RespStatus: code, RespBody: string(raw), At: now}
	case code == 408 || code == 425 || code == 429 || code >= 500:
		return retry(fmt.Sprintf("HTTP %d", code), code, string(raw))
	default:
		return storage.OutboxResult{Status: storage.OutboxFailed, NextAt: now, Error: fmt.Sprintf("HTTP %d - qayta urinish foyda bermaydi, xabarni tekshiring", code), RespStatus: code, RespBody: string(raw), At: now}
	}
}

// ---- Boshqaruv API (faqat administrator) ----

func outboxEndpointJSON(name string, syn any, cfg outboxConfig) map[string]any {
	headers := []map[string]any{}
	for k, v := range cfg.Headers {
		headers = append(headers, map[string]any{"name": k, "from_env": strings.HasPrefix(v, "${env:")})
	}
	return map[string]any{"name": name, "synonyms": syn, "url": cfg.URL, "timeout_sec": cfg.TimeoutSec, "max_attempts": cfg.MaxAttempts,
		"headers": headers, "configured": cfg.URL != ""}
}

// GET /api/v1/outbox/endpoints — sarlavha QIYMATLARI qaytarilmaydi (kalitlar).
func (s *Server) handleOutboxEndpoints(w http.ResponseWriter, r *http.Request) {
	out := []map[string]any{}
	for _, ep := range s.reg().OutboxEndpoints() {
		cfg, err := s.outboxConfig(r.Context(), ep.Name)
		if err != nil {
			writeError(w, err)
			return
		}
		out = append(out, outboxEndpointJSON(ep.Name, synJSON(ep.Synonyms), cfg))
	}
	writeJSON(w, http.StatusOK, map[string]any{"endpoints": out})
}

// PUT /api/v1/outbox/endpoints/{name} {url, headers: {Nom: "qiymat" | null (saqlansin)}, timeout_sec, max_attempts}.
// headers'da yo'q sarlavha o'chiriladi.
func (s *Server) handleOutboxEndpointPut(w http.ResponseWriter, r *http.Request) {
	ep := s.reg().OutboxEndpoint(r.PathValue("name"))
	if ep == nil {
		writeError(w, fmt.Errorf("%w: %q manzili app.yaml outbox_endpoints da e'lon qilinmagan", storage.ErrNotFound, r.PathValue("name")))
		return
	}
	ss, ok := s.Store.(storage.SettingsStore)
	if !ok {
		writeError(w, fmt.Errorf("baza sozlamalarni saqlamaydi"))
		return
	}
	cur, err := s.outboxConfig(r.Context(), ep.Name)
	if err != nil {
		writeError(w, err)
		return
	}
	cfg, err := decodeEndpointConfig(r, cur, true)
	if err != nil {
		writeError(w, err)
		return
	}
	raw, _ := json.Marshal(cfg)
	if err := ss.SetSetting(r.Context(), settingOutboxPrefix+strings.ToLower(ep.Name), string(raw)); err != nil {
		writeError(w, err)
		return
	}
	slog.Info("outbox endpoint changed", "user", principalName(r), "endpoint", ep.Name, "url", cfg.URL)
	if ob, ok := s.Store.(storage.OutboxStore); ok && cfg.URL != "" {
		if _, err := ob.ExpediteOutbox(r.Context(), ep.Name, s.now()); err != nil {
			writeError(w, err)
			return
		}
		s.wakeOutbox() // manzil sozlandi - kutayotganlar darhol
	}
	writeJSON(w, http.StatusOK, outboxEndpointJSON(ep.Name, synJSON(ep.Synonyms), cfg))
}

// GET /api/v1/outbox?status=&endpoint=&recorder_type=&recorder_id=&limit=&offset=
func (s *Server) handleOutboxList(w http.ResponseWriter, r *http.Request) {
	ob, ok := s.Store.(storage.OutboxStore)
	if !ok {
		writeJSON(w, http.StatusOK, []any{})
		return
	}
	q := r.URL.Query()
	f := storage.OutboxFilter{Status: q.Get("status"), Endpoint: q.Get("endpoint"), RecorderType: q.Get("recorder_type"), RecorderID: q.Get("recorder_id")}
	for _, p := range []struct {
		name string
		dst  *int
	}{{"limit", &f.Limit}, {"offset", &f.Offset}} {
		if v := q.Get(p.name); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				writeError(w, fmt.Errorf("%s - manfiy bo'lmagan butun son", p.name))
				return
			}
			*p.dst = n
		}
	}
	list, err := ob.ListOutbox(r.Context(), f)
	if err != nil {
		writeError(w, err)
		return
	}
	if list == nil {
		list = []storage.OutboxMessage{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleOutboxGet(w http.ResponseWriter, r *http.Request) {
	ob, ok := s.Store.(storage.OutboxStore)
	if !ok {
		writeError(w, storage.ErrNotFound)
		return
	}
	m, err := ob.GetOutbox(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

// POST /api/v1/outbox/{id}/retry | /cancel
func (s *Server) handleOutboxAction(w http.ResponseWriter, r *http.Request) {
	ob, ok := s.Store.(storage.OutboxStore)
	if !ok {
		writeError(w, storage.ErrNotFound)
		return
	}
	id := r.PathValue("id")
	var err error
	switch r.PathValue("action") {
	case "retry":
		err = ob.RetryOutbox(r.Context(), id, s.now())
	case "cancel":
		err = ob.CancelOutbox(r.Context(), id)
	default:
		err = storage.ErrNotFound
	}
	if err != nil {
		writeError(w, err)
		return
	}
	slog.Info("outbox message", "action", r.PathValue("action"), "id", id, "user", principalName(r))
	s.wakeOutbox()
	m, err := ob.GetOutbox(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

// POST /api/v1/outbox/deliver — kutayotgan barcha xabarlarni hozir yuborish (navbatdagi urinish vaqtini kutmasdan).
func (s *Server) handleOutboxDeliver(w http.ResponseWriter, r *http.Request) {
	if ob, ok := s.Store.(storage.OutboxStore); ok {
		if _, err := ob.ExpediteOutbox(r.Context(), "", s.now()); err != nil {
			writeError(w, err)
			return
		}
	}
	n, err := s.deliverOutbox(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"attempts": n})
}

func outboxEndpointsMeta(list []metadata.OutboxEndpointDef) []map[string]any {
	out := make([]map[string]any, 0, len(list))
	for _, ep := range list {
		out = append(out, map[string]any{"name": ep.Name, "synonyms": synJSON(ep.Synonyms)})
	}
	return out
}
