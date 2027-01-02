package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/storage"
)

// Ommaviy yuboriş (0.30, buyurtma 4): `telegram.broadcast(...)` skriptda yoki "Рассылки" sahifasida.
//
//   - Qabul qiluvçilar yuboriş yaratilgan paytdagi bog'langan chatlar: bloklaganlar o'tkazib yuboriladi, `kind: ad`
//     da /stop qilganlar ham (yuboriş paytida yana tekşiriladi). Bir chatga bitta xabar.
//   - Har chat - bitta outbox xabari (`telegram:<bot>`, recorder `telegram_broadcast/<id>`): qayta uriniş, 429 da
//     kutiş, 403 - "bloklagan" belgisi. Xabarlar vaqt böyiça yoyiladi (tgBroadcastGap) va jarayon içida ham bot
//     böyiça tezlik çegarasi bor (tgPace) - boşqa xabarlar (xodimlarga bildiriş) navbatda qolib ketmaydi.
//   - Fayl bir marta saqlanadi: birinçi yuboriluvda Telegram'ga yuklanadi, keyingilari file_id bilan.
//   - Holat (yuborildi / kutmoqda / xato / bloklagan / obunadan çiqqan) outbox'dan hisoblanadi.
//
// API (faqat admin): GET/POST /api/v1/telegram/broadcasts, GET .../{id}, POST .../{id}/cancel, POST .../{id}/retry.

const (
	tgBroadcastRecType          = "telegram_broadcast"
	settingTGBroadcastPrefix    = "telegram_broadcast/"
	settingTGBroadcastFilePrefx = "telegram_bcfile/"
	// tgBroadcastGap — xabarlar orasidagi rejadagi oraliq (~25 xabar/soniya; Telegram bot uçun ~30/s).
	tgBroadcastGap = 40 * time.Millisecond
	tgOptOutErr    = "obunadan chiqqan (/stop)"
)

type tgBroadcast struct {
	ID             string    `json:"id"`
	Bot            string    `json:"bot"`
	Kind           string    `json:"kind"`
	Text           string    `json:"text"`
	File           string    `json:"file,omitempty"`
	At             time.Time `json:"at"`
	CreatedAt      time.Time `json:"created_at"`
	CreatedBy      string    `json:"created_by,omitempty"`
	Source         string    `json:"source,omitempty"`
	All            bool      `json:"all,omitempty"`
	Targets        int       `json:"targets"`
	Queued         int       `json:"queued"`
	SkippedOptOut  int       `json:"skipped_opt_out"`
	SkippedBlocked int       `json:"skipped_blocked"`
	NoChat         int       `json:"no_chat"`
	Canceled       bool      `json:"canceled,omitempty"`
}

type tgBcFile struct {
	Name   string `json:"name"`
	MIME   string `json:"mime"`
	Data   string `json:"data"` // base64
	FileID string `json:"file_id,omitempty"`
}

// tgBroadcastPlan — yuboriş yozuvi va outbox xabarlari (hali yozilmagan). Fayl alohida qaytariladi (bir marta saqlanadi).
func (s *Server) tgBroadcastPlan(ctx context.Context, b businesslogic.TelegramBroadcast, source string) ([]storage.OutboxMessage, *tgBroadcast, *tgBcFile, error) {
	def := s.reg().TelegramBot(b.Bot)
	if def == nil {
		return nil, nil, nil, fmt.Errorf("telegram.broadcast: %q boti app.yaml telegram_bots da yo'q", b.Bot)
	}
	if b.ID == "" {
		id, err := uuid.NewV7()
		if err != nil {
			return nil, nil, nil, err
		}
		b.ID = id.String()
	}
	if b.Kind == "" {
		b.Kind = businesslogic.BroadcastAd
	}
	now := s.now()
	at := b.At
	if at.IsZero() || at.Before(now) {
		at = now
	}
	rec := &tgBroadcast{ID: b.ID, Bot: def.Name, Kind: b.Kind, Text: b.Message.Text, At: at, CreatedAt: now,
		CreatedBy: storage.AuditUser(ctx), Source: source, All: b.All, Targets: len(b.To)}
	var file *tgBcFile
	if f := b.Message.File; f != nil {
		if len(f.Data) > tgFileMax {
			return nil, nil, nil, fmt.Errorf("telegram.broadcast: fayl %d MB dan katta", tgFileMax>>20)
		}
		rec.File = f.Name
		file = &tgBcFile{Name: f.Name, MIME: f.MIME, Data: base64.StdEncoding.EncodeToString(f.Data)}
	}
	aud, err := s.tgAudience(ctx, def)
	if err != nil {
		return nil, nil, nil, err
	}
	var langs tgLangSet
	if b.Message.HasLangs() {
		langs = s.tgLangs(ctx, def)
		rec.Text = b.Message.In(langs.main, "", langs.closed...).Text // röyxatda asosiy tildagi matn
	}
	want := map[string]bool{}
	for _, t := range b.To {
		want[aud.key(t)] = true
	}
	matched := map[string]bool{}
	seenChat := map[string]bool{}
	var msgs []storage.OutboxMessage
	for _, l := range aud.list {
		key := aud.key(l.Target)
		if !b.All && !want[key] {
			continue
		}
		matched[key] = true
		switch {
		case l.Blocked:
			rec.SkippedBlocked++
			continue
		case l.OptOut && b.Kind == businesslogic.BroadcastAd:
			rec.SkippedOptOut++
			continue
		case seenChat[l.Chat]:
			continue
		}
		seenChat[l.Chat] = true
		p := tgPayloadOf(l.Chat, b.Message, langs)
		p.Ad = b.Kind == businesslogic.BroadcastAd
		if file != nil {
			p.Shared = rec.ID
		}
		body, _ := json.Marshal(p)
		id, err := uuid.NewV7()
		if err != nil {
			return nil, nil, nil, err
		}
		next := at.Add(time.Duration(len(msgs)) * tgBroadcastGap)
		msgs = append(msgs, storage.OutboxMessage{ID: id.String(), Endpoint: tgEndpointPrefix + def.Name, Method: http.MethodPost,
			Path: "/send", Body: string(body), RecorderType: tgBroadcastRecType, RecorderID: rec.ID, NextAt: next, CreatedAt: now})
	}
	if !b.All {
		rec.NoChat = len(want) - len(matched)
	}
	rec.Queued = len(msgs)
	return msgs, rec, file, nil
}

// tgBroadcastSave — yozuv va fayl (xabarlar yozilgandan keyin; yuboruvçi faylni topmasa qisqa kutib qayta uriniladi).
func (s *Server) tgBroadcastSave(ctx context.Context, rec *tgBroadcast, file *tgBcFile) error {
	ss, ok := s.tgSettings()
	if !ok {
		return fmt.Errorf("baza sozlamalarni qo'llamaydi")
	}
	if file != nil {
		raw, _ := json.Marshal(file)
		if err := ss.SetSetting(ctx, settingTGBroadcastFilePrefx+rec.ID, string(raw)); err != nil {
			return err
		}
	}
	raw, _ := json.Marshal(rec)
	return ss.SetSetting(ctx, settingTGBroadcastPrefix+rec.ID, string(raw))
}

func (s *Server) tgBroadcastGet(ctx context.Context, id string) (*tgBroadcast, error) {
	ss, ok := s.tgSettings()
	if !ok {
		return nil, storage.ErrNotFound
	}
	v, found, err := ss.Setting(ctx, settingTGBroadcastPrefix+id)
	if err != nil {
		return nil, err
	}
	if !found || v == "" {
		return nil, fmt.Errorf("%w: yuboriş %s", storage.ErrNotFound, id)
	}
	var rec tgBroadcast
	if err := json.Unmarshal([]byte(v), &rec); err != nil {
		return nil, err
	}
	return &rec, nil
}

// tgBroadcastFile — yuboruvçi uçun umumiy fayl; file_id ma'lum bo'lsa qayta yuklanmaydi.
func (s *Server) tgBroadcastFile(ctx context.Context, id string) (*tgBcFile, error) {
	ss, ok := s.tgSettings()
	if !ok {
		return nil, nil
	}
	v, found, err := ss.Setting(ctx, settingTGBroadcastFilePrefx+id)
	if err != nil || !found || v == "" {
		return nil, err
	}
	var f tgBcFile
	if err := json.Unmarshal([]byte(v), &f); err != nil {
		return nil, err
	}
	return &f, nil
}

func (s *Server) tgBroadcastFileID(ctx context.Context, id string, f *tgBcFile, res *tgResult) {
	var msg struct {
		Document struct {
			FileID string `json:"file_id"`
		} `json:"document"`
	}
	if json.Unmarshal(res.Result, &msg) != nil || msg.Document.FileID == "" {
		return
	}
	f.FileID = msg.Document.FileID
	if ss, ok := s.tgSettings(); ok {
		raw, _ := json.Marshal(f)
		_ = ss.SetSetting(ctx, settingTGBroadcastFilePrefx+id, string(raw))
	}
}

// ---- tezlik çegarasi ----

var tgPaceMu sync.Mutex

// tgPace — bot böyiça xabarlar orasida kamida tgBroadcastGap (jarayon içida; Telegram 429 qaytarsa - retry_after).
func (s *Server) tgPace(bot string) {
	st := s.tg()
	tgPaceMu.Lock()
	if st.paced == nil {
		st.paced = map[string]time.Time{}
	}
	next := st.paced[bot].Add(tgBroadcastGap)
	now := time.Now()
	wait := next.Sub(now)
	if wait < 0 {
		wait = 0
	}
	st.paced[bot] = now.Add(wait)
	tgPaceMu.Unlock()
	if wait > 0 {
		time.Sleep(wait)
	}
}

// ---- holat ----

type tgBroadcastStats struct {
	Sent     int `json:"sent"`
	Pending  int `json:"pending"`
	Failed   int `json:"failed"`
	Blocked  int `json:"blocked"`
	OptedOut int `json:"opted_out"`
	Canceled int `json:"canceled"`
}

type tgBroadcastError struct {
	Chat  string    `json:"chat"`
	Error string    `json:"error"`
	At    time.Time `json:"at"`
}

func (s *Server) tgBroadcastStatus(ctx context.Context, id string) (tgBroadcastStats, []tgBroadcastError, []storage.OutboxMessage, error) {
	var st tgBroadcastStats
	var errs []tgBroadcastError
	var all []storage.OutboxMessage
	ob, ok := s.Store.(storage.OutboxStore)
	if !ok {
		return st, nil, nil, nil
	}
	for off := 0; ; off += 1000 {
		page, err := ob.ListOutbox(ctx, storage.OutboxFilter{RecorderType: tgBroadcastRecType, RecorderID: id, Limit: 1000, Offset: off})
		if err != nil {
			return st, nil, nil, err
		}
		all = append(all, page...)
		if len(page) < 1000 {
			break
		}
	}
	for _, m := range all {
		switch m.Status {
		case storage.OutboxSent:
			st.Sent++
		case storage.OutboxPending, storage.OutboxSending:
			st.Pending++
		case storage.OutboxCanceled:
			st.Canceled++
		case storage.OutboxFailed:
			switch {
			case m.RespStatus == http.StatusForbidden:
				st.Blocked++
			case strings.HasPrefix(m.LastError, tgOptOutErr):
				st.OptedOut++
			default:
				st.Failed++
				if len(errs) < 20 {
					var p tgPayload
					_ = json.Unmarshal([]byte(m.Body), &p)
					errs = append(errs, tgBroadcastError{Chat: p.Chat, Error: m.LastError, At: m.CreatedAt})
				}
			}
		}
	}
	return st, errs, all, nil
}

// ---- API ----

func (s *Server) handleTGBroadcasts(w http.ResponseWriter, r *http.Request) {
	out := []tgBroadcast{}
	if sl, ok := s.Store.(storage.SettingsLister); ok {
		all, err := sl.AllSettings(r.Context())
		if err != nil {
			writeError(w, err)
			return
		}
		for k, v := range all {
			if !strings.HasPrefix(k, settingTGBroadcastPrefix) || v == "" {
				continue
			}
			var rec tgBroadcast
			if json.Unmarshal([]byte(v), &rec) == nil {
				out = append(out, rec)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleTGBroadcastGet(w http.ResponseWriter, r *http.Request) {
	rec, err := s.tgBroadcastGet(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	st, errs, _, err := s.tgBroadcastStatus(r.Context(), rec.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	if errs == nil {
		errs = []tgBroadcastError{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"broadcast": rec, "stats": st, "errors": errs})
}

// tgBroadcastText - sörovdagi matn: oddiy matn yoki til -> matn jadvali (O228), tillari botda eʼlon qilinganlardan.
func (s *Server) tgBroadcastText(bot string, raw json.RawMessage) (m businesslogic.TelegramSend, err error) {
	if json.Unmarshal(raw, &m.Text) != nil && json.Unmarshal(raw, &m.TextLangs) != nil {
		return m, fmt.Errorf("text - matn yoki {\"ru\": \"...\", ...} jadvali")
	}
	check := func(text string) (string, error) {
		if text = strings.TrimSpace(text); text == "" {
			return "", fmt.Errorf("xabar matni bo'sh")
		}
		if utf8.RuneCountInString(text) > businesslogic.TelegramTextMax {
			return "", fmt.Errorf("xabar %d belgidan uzun", businesslogic.TelegramTextMax)
		}
		return text, nil
	}
	if len(m.TextLangs) == 0 {
		m.TextLangs = nil
		m.Text, err = check(m.Text)
		return m, err
	}
	def := s.reg().TelegramBot(bot)
	for tag, text := range m.TextLangs {
		if def != nil && !slices.Contains(def.Languages, tag) {
			return m, fmt.Errorf("%q tili %s botining languages röyxatida yöq", tag, def.Name)
		}
		if m.TextLangs[tag], err = check(text); err != nil {
			return m, fmt.Errorf("%s: %w", tag, err)
		}
	}
	return m, nil
}

// POST /api/v1/telegram/broadcasts {bot, text: "..." | {til: "..."}, kind, at, to: "all" | [id...]} — skriptsiz yuboriş (administrator).
func (s *Server) handleTGBroadcastCreate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Bot  string          `json:"bot"`
		Text json.RawMessage `json:"text"`
		Kind string          `json:"kind"`
		At   string          `json:"at"`
		To   json.RawMessage `json:"to"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	msg, err := s.tgBroadcastText(body.Bot, body.Text)
	if err != nil {
		writeError(w, err)
		return
	}
	b := businesslogic.TelegramBroadcast{Bot: body.Bot, Kind: body.Kind, Message: msg}
	switch body.Kind {
	case "", businesslogic.BroadcastAd:
		b.Kind = businesslogic.BroadcastAd
	case businesslogic.BroadcastService:
	default:
		writeError(w, fmt.Errorf("kind \"ad\" yoki \"service\""))
		return
	}
	if body.At != "" {
		t, err := time.Parse(time.RFC3339, body.At)
		if err != nil {
			writeError(w, fmt.Errorf("at RFC3339 vaqt bo'lishi kerak"))
			return
		}
		b.At = t.UTC()
	}
	var all string
	if json.Unmarshal(body.To, &all) == nil && all == "all" {
		b.All = true
	} else if err := json.Unmarshal(body.To, &b.To); err != nil || len(b.To) == 0 {
		writeError(w, fmt.Errorf("to - \"all\" yoki id'lar röyxati"))
		return
	}
	rec, err := s.tgBroadcastEnqueue(r.Context(), b, "")
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

// tgBroadcastEnqueue — o'z tranzaksiyasida navbatga qo'yadi va yozuvni saqlaydi (skriptsiz yo'l).
func (s *Server) tgBroadcastEnqueue(ctx context.Context, b businesslogic.TelegramBroadcast, source string) (*tgBroadcast, error) {
	msgs, rec, file, err := s.tgBroadcastPlan(ctx, b, source)
	if err != nil {
		return nil, err
	}
	if err := s.tgEnqueue(ctx, msgs); err != nil {
		return nil, err
	}
	if err := s.tgBroadcastSave(ctx, rec, file); err != nil {
		return nil, err
	}
	return rec, nil
}

func (s *Server) handleTGBroadcastAction(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rec, err := s.tgBroadcastGet(ctx, r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	ob, ok := s.Store.(storage.OutboxStore)
	if !ok {
		writeError(w, storage.ErrNotFound)
		return
	}
	n := 0
	switch r.PathValue("action") {
	case "cancel":
		err = s.inTx(ctx, func(tx storage.Tx) error {
			otx, ok := tx.(storage.OutboxTx)
			if !ok {
				return fmt.Errorf("baza xabar navbatini qo'llamaydi")
			}
			n, err = otx.CancelOutboxFor(ctx, tgBroadcastRecType, rec.ID)
			return err
		})
		if err == nil {
			rec.Canceled = true
			err = s.tgBroadcastSave(ctx, rec, nil)
		}
	case "retry":
		var all []storage.OutboxMessage
		if _, _, all, err = s.tgBroadcastStatus(ctx, rec.ID); err == nil {
			for _, m := range all {
				if m.Status != storage.OutboxFailed || m.RespStatus == http.StatusForbidden || strings.HasPrefix(m.LastError, tgOptOutErr) {
					continue
				}
				if err = ob.RetryOutbox(ctx, m.ID, s.now()); err != nil {
					break
				}
				n++
			}
			s.wakeOutbox()
		}
	default:
		err = storage.ErrNotFound
	}
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"affected": n})
}
