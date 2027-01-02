package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/internal/llm"
	"github.com/Debetuz/irmoqdev/internal/sip"
	"github.com/Debetuz/irmoqdev/internal/vault"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Telefon roboti boşqaruvi (O148, phone.go):
//
//	GET  /api/v1/phone/lines               liniyalar, holati va sarfi (parol va kalit qaytarilmaydi) - admin
//	PUT  /api/v1/phone/lines/{name}        sozlama; password va key berilmasa - saqlangani qoladi - admin
//	POST /api/v1/phone/lines/{name}/test   SI ga ulanib köradi, suhbat boşlanmaydi - admin
//	GET  /api/v1/phone/lines/{name}/talk   WebSocket: mikrofon orqali sinov suhbati (phone_mic.go) - admin
//	GET  /api/v1/phone/calls               qönğiroqlar jurnali, matnsiz - system: [phone_calls]
//	GET  /api/v1/phone/calls/{id}          bitta qönğiroq, suhbat matni bilan - system: [phone_calls]

var errPhoneBusy = errors.New("liniyada suhbat ketyapti")

// badPhone - sozlamadagi notöğri qiymat; which - interfeys matnining kaliti (errmsg.phone_<which>).
func badPhone(w http.ResponseWriter, which, msg string) {
	writeJSON(w, http.StatusBadRequest, errorBody{Error: msg, Code: "invalid_request", Info: &errorInfo{Phone: which}})
}

// badSecrets - saqlangan sirlar oçilmadi.
func badSecrets(w http.ResponseWriter, err error) {
	which := "secrets"
	if phoneLost(err) == phoneKeyFile {
		which = "vault"
	}
	badPhone(w, which, err.Error())
}

func (s *Server) phoneDef(w http.ResponseWriter, r *http.Request) (*metadata.PhoneLineDef, storage.CallStore) {
	def := s.reg().PhoneLine(r.PathValue("name"))
	cs, ok := s.Store.(storage.CallStore)
	if def == nil || !ok {
		writeError(w, fmt.Errorf("%w: %q liniyasi app.yaml phone_lines da yöq", storage.ErrNotFound, r.PathValue("name")))
		return nil, nil
	}
	return def, cs
}

func (s *Server) handlePhoneLines(w http.ResponseWriter, r *http.Request) {
	out := []map[string]any{}
	cs, ok := s.Store.(storage.CallStore)
	for _, l := range s.reg().PhoneLines() {
		if !ok {
			break
		}
		one, err := s.phoneLineJSON(r.Context(), cs, &l)
		if err != nil {
			writeError(w, err)
			return
		}
		out = append(out, one)
	}
	writeJSON(w, http.StatusOK, map[string]any{"lines": out, "default_model": llm.DefaultLiveModel, "default_voice": llm.DefaultLiveVoice, "default_limits": phoneLimits{}.withDefaults()})
}

func (s *Server) phoneLineJSON(ctx context.Context, cs storage.CallStore, def *metadata.PhoneLineDef) (map[string]any, error) {
	cfg, err := s.phoneConfig(ctx, def.Name)
	if err != nil {
		return nil, err
	}
	use, err := cs.CallUsage(ctx, def.Name, nil, s.now().Add(-24*time.Hour))
	if err != nil {
		return nil, err
	}
	out := map[string]any{"name": def.Name, "synonyms": synJSON(def.Synonyms), "languages": s.phoneLangNames(def), "handler": def.Handler, "role": def.Role,
		"enabled": cfg.Enabled, "host": cfg.Host, "user": cfg.User, "password_set": cfg.Password != "", "key_set": cfg.Key != "", "own": append([]string{}, cfg.Own...),
		"model": cfg.Model, "voice": cfg.Voice, "limits": cfg.Limits.withDefaults(), "prices": cfg.Prices, "schema_prices": def.Prices, "notify_to": cfg.NotifyTo,
		"usage": map[string]any{"calls": use.Calls, "seconds": use.Seconds, "cost": use.Cost}}
	if cfg.Password != "" || cfg.Key != "" {
		_, _, err := s.phoneUnseal(def.Name, cfg)
		if out["secrets_lost"] = err != nil; err != nil { // qaytadan kiritiladi
			out["secrets_why"] = phoneLost(err)
		}
	}
	state, status, refused, talking := phoneOff, 0, "", false
	if l := s.phoneLine(def.Name); l != nil && cfg.Enabled {
		state, status, refused = l.state()
		talking = l.calls.Load() > 0
	}
	out["state"], out["status"], out["refused"], out["talking"] = state, status, refused, talking
	return out, nil
}

func (s *Server) phoneLangNames(def *metadata.PhoneLineDef) []string {
	out := []string{}
	for _, tag := range def.Languages {
		out = append(out, s.tgLangName(tag))
	}
	return out
}

// phonePut - PUT tanasi: berilmagan maydon özgarmaydi.
type phonePut struct {
	Enabled      *bool           `json:"enabled"`
	Host         *string         `json:"host"`
	User         *string         `json:"user"`
	Password     *string         `json:"password"`
	Key          *string         `json:"key"`
	Own          *[]string       `json:"own"`
	Model        *string         `json:"model"`
	Voice        *string         `json:"voice"`
	Limits       json.RawMessage `json:"limits"` // içidagi berilmagan maydon ham özgarmaydi
	Prices       json.RawMessage `json:"prices"`
	NotifyTo     *string         `json:"notify_to"`
	ConfirmPlace bool            `json:"confirm_place"` // boşqa bazada yoqilgan liniyani şu yerda yoqiş
}

func (s *Server) handlePhoneLinePut(w http.ResponseWriter, r *http.Request) {
	def, cs := s.phoneDef(w, r)
	if def == nil {
		return
	}
	var req phonePut
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	st := s.phone()
	st.putMu.Lock() // ikki administrator bir vaqtda saqlasa maydonlar aralaşmasin
	defer st.putMu.Unlock()
	old, err := s.phoneConfig(r.Context(), def.Name)
	if err != nil {
		writeError(w, err)
		return
	}
	cfg := old
	if req.Enabled != nil {
		cfg.Enabled = *req.Enabled
	}
	if which, msg := s.phoneApply(def, &cfg, &req); which != "" {
		badPhone(w, which, msg)
		return
	}
	password, key, lost := "", "", error(nil)
	if cfg.Password != "" || cfg.Key != "" {
		password, key, lost = s.phoneUnseal(def.Name, cfg)
	}
	if cfg.Enabled {
		switch {
		case lost != nil:
			badSecrets(w, lost)
			return
		case cfg.Host == "" || cfg.User == "" || password == "":
			badPhone(w, "need_login", "operator manzili, login yoki parol kiritilmagan")
			return
		case key == "":
			badPhone(w, "need_key", "SI kaliti kiritilmagan")
			return
		}
		place, err := cs.BasePlace(r.Context())
		if err != nil {
			writeError(w, err)
			return
		}
		if old.Enabled && old.Place != "" && old.Place != place && !req.ConfirmPlace {
			writeJSON(w, http.StatusConflict, errorBody{Error: "liniya boşqa bazada yoqilgan", Code: "confirm_required", Info: &errorInfo{Phone: "place"}})
			return
		}
		cfg.Place = place
	}
	// Ulanişga tegişli özgariş liniyani qayta ulaydi; qolgani (çeklov, narx, model) keyingi qönğiroqda öqiladi.
	again := !cfg.sameLink(old)
	l := s.phoneLine(def.Name)
	if again && cfg.Enabled && l != nil && l.calls.Load() > 0 {
		writeError(w, errPhoneBusy)
		return
	}
	if err := s.phoneSaveConfig(r.Context(), def.Name, cfg); err != nil {
		writeError(w, err)
		return
	}
	slog.Info("telefon liniyasi sozlandi", "user", principalName(r), "line", def.Name, "enabled", cfg.Enabled, "password_changed", req.Password != nil, "key_changed", req.Key != nil)
	if again || l != nil && !l.connected() {
		s.phoneRestart(def.Name)
	}
	out, err := s.phoneLineJSON(r.Context(), cs, def)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// phoneApply - sörovdagi maydonlar cfg ga; xato bölsa which - errmsg.phone_<which>.
func (s *Server) phoneApply(def *metadata.PhoneLineDef, cfg *phoneConfig, req *phonePut) (which, msg string) {
	set := func(dst, src *string) bool {
		if src == nil {
			return false
		}
		*dst = strings.TrimSpace(*src)
		return true
	}
	if set(&cfg.Host, req.Host) && cfg.Host != "" {
		if err := sip.CheckHost(cfg.Host); err != nil {
			return "host", err.Error()
		}
	}
	if set(&cfg.User, req.User) && (len(cfg.User) > 100 || strings.ContainsFunc(cfg.User, notPlain) || strings.ContainsAny(cfg.User, `"<>;,`)) {
		return "user", "SIP login notöğri"
	}
	if req.Own != nil {
		cfg.Own = nil
		for _, n := range *req.Own {
			if n = strings.Map(phoneDigit, n); n == "" {
				continue
			}
			if d := strings.TrimPrefix(n, "+"); len(d) < 3 || len(d) > 15 || strings.Contains(d, "+") || len(cfg.Own) == 50 {
				return "own", "raqam notöğri: " + n
			}
			cfg.Own = append(cfg.Own, n)
		}
	}
	for _, x := range []struct {
		dst, src *string
		name     string
	}{{&cfg.Model, req.Model, "model"}, {&cfg.Voice, req.Voice, "voice"}} {
		if set(x.dst, x.src) && (len(*x.dst) > 100 || strings.Trim(strings.ToLower(*x.dst), "abcdefghijklmnopqrstuvwxyz0123456789-._/") != "") {
			return x.name, x.name + " notöğri"
		}
	}
	if len(req.Limits) > 0 {
		l := cfg.Limits
		if err := phoneMerge(req.Limits, &l); err != nil {
			return "limits", err.Error()
		}
		for _, x := range []struct{ v, top int }{{l.CallMinutes, 60}, {l.DayMinutes, 1440}, {l.NumberMinutes, 1440}, {l.NumberCalls, 1000}, {l.HiddenMinutes, 1440}, {l.KeepDays, 3650}} {
			if x.v < 0 || x.v > x.top {
				return "limits", "çeklov qiymati ruxsat etilgan oraliqda emas"
			}
		}
		if l.DayCost = strings.TrimSpace(l.DayCost); l.DayCost != "" {
			if d, err := decimal.NewFromString(l.DayCost); metadata.DecimalTextOK(l.DayCost) != nil || err != nil || !d.IsPositive() {
				return "day_cost", "kunlik summa notöğri"
			}
		}
		cfg.Limits = l
	}
	if len(req.Prices) > 0 {
		p := cfg.Prices
		if err := phoneMerge(req.Prices, &p); err != nil {
			return "prices", err.Error()
		}
		for _, v := range []*string{&p.AudioIn, &p.TextIn, &p.AudioOut, &p.TextOut} {
			*v = strings.TrimSpace(*v)
		}
		if field, ok := p.Check(); !ok {
			return "prices", "narx notöğri: " + field
		}
		cfg.Prices = p
	}
	if p := cfg.prices(def); cfg.Limits.DayCost != "" && (p.AudioIn == "" || p.TextIn == "" || p.AudioOut == "" || p.TextOut == "") {
		return "need_prices", "kunlik summa çeklovi uçun narxlar kerak" // narxsiz sarf hisoblanmaydi, çeklov ham işlamaydi
	}
	if set(&cfg.NotifyTo, req.NotifyTo) && cfg.NotifyTo != "" && !s.phoneReceiver(cfg.NotifyTo) {
		return "notify_to", "bunday rol yoki foydalanuvçi yöq"
	}
	for _, x := range []struct {
		dst, src *string
		name     string
	}{{&cfg.Password, req.Password, "password"}, {&cfg.Key, req.Key, "key"}} {
		plain := ""
		if !set(&plain, x.src) {
			continue
		}
		if len(plain) > 1000 || strings.ContainsFunc(plain, func(c rune) bool { return c < ' ' || c == 0x7f }) {
			return x.name, x.name + " notöğri"
		}
		if *x.dst = ""; plain != "" {
			v, err := s.phoneVault(vault.Renew)
			if err != nil {
				slog.Warn("telefon sirlarining kaliti", "line", def.Name, "err", err)
				return "vault_save", err.Error()
			}
			*x.dst = v.Seal(phoneSecret(def.Name, x.name), plain)
		}
	}
	return "", ""
}

// phoneMerge - dst dagi qiymatlar ustiga faqat raw da bor maydonlar yoziladi.
func phoneMerge(raw json.RawMessage, dst any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	return d.Decode(dst)
}

func notPlain(c rune) bool { return c <= ' ' || c >= 0x7f }

// phoneDigit - strings.Map uçun: raqam va + qoladi.
func phoneDigit(c rune) rune {
	if c >= '0' && c <= '9' || c == '+' {
		return c
	}
	return -1
}

// phoneReceiver - bildirişnoma oluvçi: "role:<rol>" yoki login.
func (s *Server) phoneReceiver(to string) bool {
	if role, ok := strings.CutPrefix(to, "role:"); ok {
		_, ok := s.validRoles([]string{role})
		return ok
	}
	cfg, err := s.authView.load(s.authFile())
	if err != nil || cfg == nil {
		return false
	}
	_, ok := cfg.Users[to]
	return ok
}

// handlePhoneTest - kalit, model va ovoz qabul qilinişini tekşiradi. Javob: {ok} yoki {ok: false, kind, error}.
func (s *Server) handlePhoneTest(w http.ResponseWriter, r *http.Request) {
	def, _ := s.phoneDef(w, r)
	if def == nil {
		return
	}
	cfg, err := s.phoneConfig(r.Context(), def.Name)
	if err != nil {
		writeError(w, err)
		return
	}
	if cfg.Key == "" {
		badPhone(w, "need_key", "SI kaliti kiritilmagan")
		return
	}
	key, err := s.phoneKey(def.Name, cfg)
	if err != nil {
		badSecrets(w, err)
		return
	}
	sess, err := llm.DialLive(r.Context(), llm.LiveConfig{APIKey: key, Model: cfg.Model, Voice: cfg.Voice, Language: def.SpeechLanguage, System: "Connection test.",
		Tools: phoneTools(s.reg(), def), BaseURL: s.phone().liveURL})
	if err != nil {
		kind := "network"
		if e := (*llm.Error)(nil); errors.As(err, &e) {
			kind = e.Kind
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "kind": kind, "error": err.Error()})
		return
	}
	sess.Close()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---- jurnal ----

const phonePageMax = 200

func (s *Server) handlePhoneCalls(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := storage.PhoneCallFilter{Line: q.Get("line"), Phone: strings.TrimPrefix(strings.Map(phoneDigit, q.Get("phone")), "+"), Limit: 50}
	for _, x := range []struct {
		name string
		dst  *time.Time
	}{{"from", &f.From}, {"to", &f.To}} {
		if v := q.Get(x.name); v != "" {
			at, err := time.Parse(time.RFC3339, v)
			if err != nil {
				badRequest(w, x.name+": RFC3339 vaqt kerak")
				return
			}
			*x.dst = at
		}
	}
	for _, x := range []struct {
		name string
		dst  *int
		top  int
	}{{"limit", &f.Limit, phonePageMax}, {"offset", &f.Offset, 10_000_000}} {
		if v := q.Get(x.name); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 || n > x.top || x.name == "limit" && n == 0 {
				badRequest(w, x.name+" notöğri")
				return
			}
			*x.dst = n
		}
	}
	list := []storage.PhoneCallRecord{}
	more := false
	if cs, ok := s.Store.(storage.CallStore); ok {
		size := f.Limit
		f.Limit++ // keyingi sahifa bormi
		got, err := cs.ListCalls(r.Context(), f)
		if err != nil {
			writeError(w, err)
			return
		}
		if more = len(got) > size; more {
			got = got[:size]
		}
		list = append(list, got...)
	}
	writeJSON(w, http.StatusOK, map[string]any{"calls": list, "more": more})
}

func (s *Server) handlePhoneCall(w http.ResponseWriter, r *http.Request) {
	cs, ok := s.Store.(storage.CallStore)
	if !ok {
		writeError(w, storage.ErrNotFound)
		return
	}
	c, err := cs.GetCall(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	detail := json.RawMessage(c.Detail)
	if c.Detail == "" || !json.Valid(detail) { // muddati ötgan matn tozalangan
		detail = json.RawMessage("null")
	}
	c.Detail = ""
	writeJSON(w, http.StatusOK, map[string]any{"call": c, "detail": detail})
}

func phoneLinesMeta(list []metadata.PhoneLineDef) []map[string]any {
	out := make([]map[string]any, 0, len(list))
	for _, l := range list {
		out = append(out, map[string]any{"name": l.Name, "synonyms": synJSON(l.Synonyms)})
	}
	return out
}
