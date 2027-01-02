package api

// Telegram botlari (2026-12-08, IRMOQ 0.29; metadata/telegram.go, businesslogic/telegram.go).
//
// Sxemada (`app.yaml telegram_bots`) faqat botning nomi va vazifasi; token - bazadagi sozlamada (`telegram_bot.<nom>`,
// API'da qaytarilmaydi). Xabarlar long polling bilan olinadi (getUpdates) - server oq IP va HTTPS'siz ishlaydi.
//
//   - Bog'lash: chat bir martalik kod bilan (`/start <kod>`) IRMOQ foydalanuvchisiga (link: users) yoki ma'lumotnoma
//     elementiga (link: Catalog.X) bog'lanadi. Kod: foydalanuvchi o'zi uchun (Telegram sahifasi) yoki skript
//     `telegram.link_code(bot, element)`. Bog'lanishlar `telegram_link/<bot>/<chat>` sozlamalarida.
//   - handler: assistant - xabar SI chatiga bog'langan foydalanuvchi nomidan (uning roli, asboblari); SI tayyorlagan
//     amal tagida "Tasdiqlash" / "Bekor" tugmalari. Ovoz - avval matnga (SI orqali), keyin chatga.
//   - handler: Processor.X - ishlov `message` va `reply` bilan, tizim nomidan (sxema kodi ishonchli, HTTP servis kabi).
//   - Yuborish (telegram.send, reply, SI javoblari, notify) - outbox navbati orqali (`telegram:<bot>` manzili): qayta
//     urinish, 429 da kutish, 403 (bot bloklangan) - bog'lanish "bloklangan" deb belgilanadi va unga yuborilmaydi.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"mime/multipart"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/internal/llm"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

const (
	settingTGBotPrefix    = "telegram_bot."
	settingTGLinkPrefix   = "telegram_link/"
	settingTGCodePrefix   = "telegram_code/"
	settingTGOffsetPrefix = "telegram_offset/"
	tgEndpointPrefix      = "telegram:"
	tgDefaultAPI          = "https://api.telegram.org"
	tgCodeTTL             = 7 * 24 * time.Hour
	tgPollTimeout         = 25 // soniya
	tgFileMax             = 10 << 20
	tgHistoryMax          = 10
	tgHistoryTTL          = 30 * time.Minute
	tgTextMax             = 4000
)

type tgBotConfig struct {
	Token    string `json:"token,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
	Username string `json:"username,omitempty"` // getMe natijasi (havola uchun)
	// Bot tillari (telegram_lang.go): yopilganlari va asosiysi ("" - eʼlondagi birinçi oçiq til).
	ClosedLangs []string `json:"closed_langs,omitempty"`
	MainLang    string   `json:"main_lang,omitempty"`
}

type tgLink struct {
	Bot      string    `json:"bot"`
	Chat     string    `json:"chat"`
	Target   string    `json:"target"`            // foydalanuvchi nomi (users) yoki element id'si
	Account  string    `json:"account,omitempty"` // users: hisob belgisi (UserEntry.ID), tgAccount
	Name     string    `json:"name,omitempty"`
	Username string    `json:"username,omitempty"`
	LinkedAt time.Time `json:"linked_at"`
	Blocked  bool      `json:"blocked,omitempty"`
	OptOut   bool      `json:"opt_out,omitempty"`
}

type tgCode struct {
	Bot     string    `json:"bot"`
	Target  string    `json:"target"`
	Account string    `json:"account,omitempty"` // tgLink.Account ga ötadi
	Expires time.Time `json:"expires"`
}

// tgState — pollerlar va SI suhbatlari (xotirada).
type tgState struct {
	mu      sync.Mutex
	root    context.Context
	loops   map[string]context.CancelFunc
	history map[string]*tgHistory // bot/chat -> so'nggi xabarlar (assistant)
	paced   map[string]time.Time  // bot -> so'nggi yuboriş (tgPace, telegram_broadcast.go)
}

type tgHistory struct {
	msgs []llm.Message
	at   time.Time
}

func (s *Server) tg() *tgState {
	s.tgInit.Do(func() { s.tgSt = &tgState{loops: map[string]context.CancelFunc{}, history: map[string]*tgHistory{}} })
	return s.tgSt
}

func (s *Server) tgAPI() string {
	if s.TelegramAPI != "" {
		return strings.TrimRight(s.TelegramAPI, "/")
	}
	if v := strings.TrimSpace(os.Getenv("IRMOQ_TELEGRAM_API")); v != "" {
		return strings.TrimRight(v, "/") // o'z Bot API serveri (telegram-bot-api) yoki sinov
	}
	return tgDefaultAPI
}

// ---- sozlamalar ----

func (s *Server) tgSettings() (storage.SettingsStore, bool) {
	ss, ok := s.Store.(storage.SettingsStore)
	return ss, ok
}

func (s *Server) tgConfig(ctx context.Context, bot string) (tgBotConfig, error) {
	var cfg tgBotConfig
	ss, ok := s.tgSettings()
	if !ok {
		return cfg, nil
	}
	raw, found, err := ss.Setting(ctx, settingTGBotPrefix+strings.ToLower(bot))
	if err != nil || !found || raw == "" {
		return cfg, err
	}
	return cfg, json.Unmarshal([]byte(raw), &cfg)
}

// tgUpdateConfig - sozlamani tranzaksiyada qayta öqib özgartiradi: ikki administrator (yoki ikki server) bir vaqtda saqlasa, biri
// ikkinçisining özgarişini eski nusxa bilan bosib ketmaydi. edit içida tarmoqqa murojaat bölmaydi.
func (s *Server) tgUpdateConfig(ctx context.Context, bot string, edit func(*tgBotConfig) error) (tgBotConfig, error) {
	var cfg tgBotConfig
	key := settingTGBotPrefix + strings.ToLower(bot)
	err := s.inTx(ctx, func(tx storage.Tx) error {
		ss, ok := tx.(storage.SettingsStore)
		if !ok {
			return fmt.Errorf("baza sozlamalarni saqlamaydi")
		}
		if err := tx.Lock(ctx, []storage.LockKey{{Register: key}}); err != nil {
			return err
		}
		raw, _, err := ss.Setting(ctx, key)
		if err != nil {
			return err
		}
		cfg = tgBotConfig{}
		if raw != "" {
			if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
				return err
			}
		}
		if err := edit(&cfg); err != nil {
			return err
		}
		out, _ := json.Marshal(cfg)
		return ss.SetSetting(ctx, key, string(out))
	})
	return cfg, err
}

func tgLinkKey(bot, chat string) string {
	return settingTGLinkPrefix + strings.ToLower(bot) + "/" + chat
}

func (s *Server) tgLinkGet(ctx context.Context, bot, chat string) (*tgLink, error) {
	ss, ok := s.tgSettings()
	if !ok {
		return nil, nil
	}
	raw, found, err := ss.Setting(ctx, tgLinkKey(bot, chat))
	if err != nil || !found || raw == "" {
		return nil, err
	}
	var l tgLink
	if err := json.Unmarshal([]byte(raw), &l); err != nil {
		return nil, err
	}
	return &l, nil
}

func (s *Server) tgLinkPut(ctx context.Context, l *tgLink) error {
	ss, ok := s.tgSettings()
	if !ok {
		return fmt.Errorf("baza sozlamalarni saqlamaydi")
	}
	raw, _ := json.Marshal(l)
	return ss.SetSetting(ctx, tgLinkKey(l.Bot, l.Chat), string(raw))
}

// tgLinks — botning (bot bo'sh - hamma botlarning) bog'lanishlari.
func (s *Server) tgLinks(ctx context.Context, bot string) ([]tgLink, error) {
	sl, ok := s.Store.(storage.SettingsLister)
	if !ok {
		return nil, nil
	}
	all, err := sl.AllSettings(ctx)
	if err != nil {
		return nil, err
	}
	prefix := settingTGLinkPrefix
	if bot != "" {
		prefix += strings.ToLower(bot) + "/"
	}
	var out []tgLink
	for k, v := range all {
		if !strings.HasPrefix(k, prefix) || v == "" {
			continue
		}
		var l tgLink
		if json.Unmarshal([]byte(v), &l) == nil {
			out = append(out, l)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LinkedAt.Before(out[j].LinkedAt) })
	return out, nil
}

// tgDropUser - öçirilgan foydalanuvçining bog'lanişlari va işlatilmagan kodlarini öçiradi (users.go, dropUserAccess).
// Mijoz botlarida (link: Catalog.X) target - element id'si, foydalanuvçi emas: ularga tegilmaydi.
func (s *Server) tgDropUser(ctx context.Context, name string) error {
	sl, ok := s.Store.(storage.SettingsLister)
	ss, ok2 := s.tgSettings()
	if !ok || !ok2 {
		return nil
	}
	all, err := sl.AllSettings(ctx)
	if err != nil {
		return err
	}
	for k, v := range all {
		if v == "" || (!strings.HasPrefix(k, settingTGLinkPrefix) && !strings.HasPrefix(k, settingTGCodePrefix)) {
			continue
		}
		var t struct { // tgLink va tgCode'ning umumiy qismi
			Bot    string `json:"bot"`
			Target string `json:"target"`
		}
		if json.Unmarshal([]byte(v), &t) != nil || t.Target != name {
			continue
		}
		if def := s.reg().TelegramBot(t.Bot); def != nil && def.LinkCatalog != "" {
			continue
		}
		if err := ss.SetSetting(ctx, k, ""); err != nil {
			return err
		}
	}
	return nil
}

// ---- bog'lash kodi ----

func tgRandomCode() (string, error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 10)
	for i := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			return "", err
		}
		b[i] = alphabet[n.Int64()]
	}
	return string(b), nil
}

// tgNewCode — bot va maqsad (foydalanuvchi nomi yoki element id'si) uchun kod va t.me havolasi.
func (s *Server) tgNewCode(ctx context.Context, bot, target string) (string, string, error) {
	def := s.reg().TelegramBot(bot)
	if def == nil {
		return "", "", fmt.Errorf("%w: %q boti app.yaml telegram_bots da yo'q", storage.ErrNotFound, bot)
	}
	if def.LinkCatalog != "" {
		if _, err := uuid.Parse(target); err != nil {
			return "", "", fmt.Errorf("%s elementining id'si kutilgan", def.Link)
		}
		recs, err := s.Store.Find(ctx, storage.Query{Table: postgres.CatalogTable(def.LinkCatalog), Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: target}}, Limit: 1})
		if err != nil {
			return "", "", err
		}
		if len(recs) == 0 {
			return "", "", fmt.Errorf("%w: %s elementi topilmadi", storage.ErrNotFound, def.Link)
		}
	}
	account := ""
	if def.LinkCatalog == "" { // xodim: kod hisobga beriladi, kod işlatilguniça nom boşqa odamga ötsa - yaroqsiz
		cfg, err := loadAuthConfig(s.authFile())
		if err != nil {
			return "", "", err
		}
		if cfg != nil {
			account = cfg.Users[target].ID
		}
	}
	code, err := tgRandomCode()
	if err != nil {
		return "", "", err
	}
	ss, ok := s.tgSettings()
	if !ok {
		return "", "", fmt.Errorf("baza sozlamalarni saqlamaydi")
	}
	raw, _ := json.Marshal(tgCode{Bot: def.Name, Target: target, Account: account, Expires: s.now().Add(tgCodeTTL)})
	if err := ss.SetSetting(ctx, settingTGCodePrefix+code, string(raw)); err != nil {
		return "", "", err
	}
	cfg, _ := s.tgConfig(ctx, def.Name)
	url := ""
	if cfg.Username != "" {
		url = "https://t.me/" + cfg.Username + "?start=" + code
	}
	return code, url, nil
}

// tgLinker — skriptdagi telegram.link_code.
type tgLinker struct {
	s   *Server
	ctx context.Context
}

func (s *Server) scriptTelegram(ctx context.Context) businesslogic.TelegramLinker {
	if len(s.reg().TelegramBots()) == 0 {
		return nil
	}
	return tgLinker{s: s, ctx: ctx}
}

func (l tgLinker) LinkCode(bot, target string) (string, error) {
	code, url, err := l.s.tgNewCode(l.ctx, bot, target)
	if err != nil {
		return "", err
	}
	if url == "" {
		return "", fmt.Errorf("bot hali tekshirilmagan (\"Система -> Telegram\" da \"Проверить\"), kod: %s", code)
	}
	return url, nil
}

// ---- yuborish: outbox ----

// tgPayload — outbox xabari tanasi (`telegram:<bot>` manzili).
type tgPayload struct {
	Chat    string                           `json:"chat"`
	Text    string                           `json:"text,omitempty"`
	Buttons [][]businesslogic.TelegramButton `json:"buttons,omitempty"`
	File    *tgFile                          `json:"file,omitempty"`
	Ad      bool                             `json:"ad,omitempty"`     // ommaviy reklama: /stop qilganga yuborilmaydi
	Shared  string                           `json:"shared,omitempty"` // ommaviy yuboriş fayli (telegram_bcfile/<id>)
	// 0.34: "telefonni yuboriş" klaviaturasi va uni yopiş (reply {contact_button | remove_keyboard}).
	ContactButton  string `json:"contact_button,omitempty"`
	RemoveKeyboard bool   `json:"remove_keyboard,omitempty"`
	// O227: köp tilli xabarning hamma tili navbatda turadi, kerakligi yuboriş paytida tanlanadi (tgLocalize). Text - asosiy tilda.
	TextLangs    map[string]string `json:"text_langs,omitempty"`
	ContactLangs map[string]string `json:"contact_langs,omitempty"`
	Lang         string            `json:"lang,omitempty"` // şu xabar uçun til (reply({lang}))
}

type tgFile struct {
	Name string `json:"name"`
	MIME string `json:"mime"`
	Data string `json:"data"` // base64
}

// tgOutbox — skript/SI xabarlarini bog'langan chatlarga outbox yozuvlariga aylantiradi. notes - topilmagan qabul
// qiluvchilar haqida (natija jurnaliga). Bot e'lon qilinmagan bo'lsa - xato.
func (s *Server) tgOutbox(ctx context.Context, sends []businesslogic.TelegramSend, recType, recID string) ([]storage.OutboxMessage, []string, error) {
	var out []storage.OutboxMessage
	var notes []string
	now := s.now()
	links := map[string]*tgAudience{}
	for _, m := range sends {
		def := s.reg().TelegramBot(m.Bot)
		if def == nil {
			return nil, nil, fmt.Errorf("telegram.send: %q boti app.yaml telegram_bots da yo'q", m.Bot)
		}
		var chats []string
		if strings.HasPrefix(m.To, "chat:") {
			chats = []string{strings.TrimPrefix(m.To, "chat:")}
		} else {
			if _, ok := links[def.Name]; !ok {
				ls, err := s.tgAudience(ctx, def)
				if err != nil {
					return nil, nil, err
				}
				links[def.Name] = ls
			}
			aud := links[def.Name]
			for _, l := range aud.list {
				if l.Blocked || aud.key(l.Target) != aud.key(m.To) {
					continue
				}
				chats = append(chats, l.Chat)
			}
			if len(chats) == 0 {
				notes = append(notes, fmt.Sprintf("Telegram (%s): %s bilan bog'langan chat yo'q - xabar yuborilmadi", def.Name, m.To))
				continue
			}
		}
		langs := tgLangSet{}
		if m.HasLangs() {
			langs = s.tgLangs(ctx, def)
		}
		for _, chat := range chats {
			p := tgPayloadOf(chat, m, langs)
			if m.File != nil {
				if len(m.File.Data) > tgFileMax {
					return nil, nil, fmt.Errorf("telegram.send: fayl %d MB dan katta", tgFileMax>>20)
				}
				p.File = &tgFile{Name: m.File.Name, MIME: m.File.MIME, Data: base64.StdEncoding.EncodeToString(m.File.Data)}
			}
			body, _ := json.Marshal(p)
			id, err := uuid.NewV7()
			if err != nil {
				return nil, nil, err
			}
			now = now.Add(time.Microsecond) // tartib saqlansin (created_at bo'yicha yuboriladi)
			out = append(out, storage.OutboxMessage{ID: id.String(), Endpoint: tgEndpointPrefix + def.Name, Method: http.MethodPost,
				Path: "/send", Body: string(body), RecorderType: recType, RecorderID: recID, NextAt: now, CreatedAt: now})
		}
	}
	return out, notes, nil
}

// tgEnqueue — tranzaksiyasiz (javoblar, SI, notify): o'z tranzaksiyasida outbox'ga yozadi va yuboruvchini uyg'otadi.
func (s *Server) tgEnqueue(ctx context.Context, msgs []storage.OutboxMessage) error {
	if len(msgs) == 0 {
		return nil
	}
	ob, ok := s.Store.(storage.OutboxStore)
	if !ok {
		return fmt.Errorf("baza xabar navbatini qo'llamaydi")
	}
	if err := ob.EnsureOutbox(ctx); err != nil {
		return err
	}
	if err := s.inTx(ctx, func(tx storage.Tx) error {
		otx, ok := tx.(storage.OutboxTx)
		if !ok {
			return fmt.Errorf("baza xabar navbatini qo'llamaydi")
		}
		_, err := otx.PutOutbox(ctx, msgs)
		return err
	}); err != nil {
		return err
	}
	s.StartOutbox(s.tgRoot())
	s.wakeOutbox()
	return nil
}

func (s *Server) tgRoot() context.Context {
	st := s.tg()
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.root != nil {
		return st.root
	}
	return context.Background()
}

// tgSend — outbox yuboruvchisidan: bitta xabar.
func (s *Server) tgSend(ctx context.Context, m storage.OutboxMessage) storage.OutboxResult {
	now := s.now()
	bot := strings.TrimPrefix(m.Endpoint, tgEndpointPrefix)
	failed := func(msg string, code int, body string) storage.OutboxResult {
		return storage.OutboxResult{Status: storage.OutboxFailed, NextAt: now, Error: msg, RespStatus: code, RespBody: body, At: now}
	}
	retry := func(msg string, code int, after time.Duration) storage.OutboxResult {
		if m.Attempts+1 >= outboxDefaultAttempts {
			return failed(msg+" (urinishlar tugadi)", code, "")
		}
		if after <= 0 {
			after = 30 * time.Second << min(m.Attempts, 8)
		}
		return storage.OutboxResult{Status: storage.OutboxPending, NextAt: now.Add(after), Error: msg, RespStatus: code, At: now}
	}
	cfg, err := s.tgConfig(ctx, bot)
	if err != nil {
		return retry(err.Error(), 0, 0)
	}
	if cfg.Token == "" {
		return retry("bot tokeni sozlanmagan - \"Система -> Telegram\"", 0, 5*time.Minute)
	}
	var p tgPayload
	if err := json.Unmarshal([]byte(m.Body), &p); err != nil || p.Chat == "" {
		return failed("xabar tanasi noto'g'ri", 0, "")
	}
	if l, _ := s.tgLinkGet(ctx, bot, p.Chat); l != nil && l.Blocked {
		return failed("foydalanuvchi botni bloklagan", 403, "")
	} else if l != nil && l.OptOut && p.Ad {
		return failed(tgOptOutErr, 0, "")
	}
	if p, err = s.tgLocalize(ctx, bot, cfg, p); err != nil {
		return retry(err.Error(), 0, 0)
	}
	var res *tgResult
	if p.Shared != "" { // ommaviy yuboriş fayli: birinçi marta yuklanadi, keyin file_id bilan
		f, ferr := s.tgBroadcastFile(ctx, p.Shared)
		if ferr != nil || f == nil {
			return retry("ommaviy yuboriş fayli hali saqlanmagan", 0, 5*time.Second)
		}
		s.tgPace(bot)
		if f.FileID != "" {
			body := map[string]any{"chat_id": p.Chat, "document": f.FileID}
			if p.Text != "" {
				body["caption"] = p.Text
			}
			if mk := tgPayloadMarkup(p); mk != nil {
				body["reply_markup"] = mk
			}
			res, err = s.tgCall(ctx, cfg.Token, "sendDocument", body)
		} else {
			data, derr := base64.StdEncoding.DecodeString(f.Data)
			if derr != nil {
				return failed("fayl noto'g'ri", 0, "")
			}
			p.File = &tgFile{Name: f.Name, MIME: f.MIME}
			res, err = s.tgUpload(ctx, cfg.Token, p, data)
			if err == nil && res.OK {
				s.tgBroadcastFileID(ctx, p.Shared, f, res)
			}
		}
	} else if p.File != nil {
		s.tgPace(bot)
		data, derr := base64.StdEncoding.DecodeString(p.File.Data)
		if derr != nil {
			return failed("fayl noto'g'ri", 0, "")
		}
		res, err = s.tgUpload(ctx, cfg.Token, p, data)
	} else {
		s.tgPace(bot)
		body := map[string]any{"chat_id": p.Chat, "text": p.Text}
		if mk := tgPayloadMarkup(p); mk != nil {
			body["reply_markup"] = mk
		}
		res, err = s.tgCall(ctx, cfg.Token, "sendMessage", body)
	}
	if err != nil {
		return retry(redactToken(err.Error(), cfg.Token), 0, 0)
	}
	switch {
	case res.OK:
		return storage.OutboxResult{Status: storage.OutboxSent, NextAt: now, RespStatus: 200, At: now}
	case res.Code == 429:
		return retry("Telegram: juda ko'p so'rov", 429, time.Duration(res.RetryAfter+1)*time.Second)
	case res.Code == 403:
		if l, _ := s.tgLinkGet(ctx, bot, p.Chat); l != nil {
			l.Blocked = true
			_ = s.tgLinkPut(ctx, l)
		}
		return failed("foydalanuvchi botni bloklagan: "+res.Description, 403, "")
	case res.Code >= 500:
		return retry("Telegram: "+res.Description, res.Code, 0)
	default:
		return failed("Telegram: "+res.Description, res.Code, "")
	}
}

// tgPayloadMarkup — xabar klaviaturasi: inline tugmalar, "telefonni yuboriş" (faqat egasining öz raqami - request_contact)
// yoki klaviaturani yopiş.
func tgPayloadMarkup(p tgPayload) map[string]any {
	switch {
	case p.ContactButton != "":
		return map[string]any{"keyboard": [][]map[string]any{{{"text": p.ContactButton, "request_contact": true}}},
			"resize_keyboard": true, "one_time_keyboard": true}
	case p.RemoveKeyboard:
		return map[string]any{"remove_keyboard": true}
	}
	return tgMarkup(p.Buttons)
}

func tgMarkup(rows [][]businesslogic.TelegramButton) map[string]any {
	if len(rows) == 0 {
		return nil
	}
	var kb [][]map[string]string
	for _, r := range rows {
		var line []map[string]string
		for _, b := range r {
			line = append(line, map[string]string{"text": b.Text, "callback_data": b.Data})
		}
		kb = append(kb, line)
	}
	return map[string]any{"inline_keyboard": kb}
}

func redactToken(s, token string) string {
	if token == "" {
		return s
	}
	return strings.ReplaceAll(s, token, "<token>")
}

// ---- Bot API ----

type tgResult struct {
	OK          bool            `json:"ok"`
	Result      json.RawMessage `json:"result"`
	Code        int             `json:"error_code"`
	Description string          `json:"description"`
	RetryAfter  int
}

func (s *Server) tgHTTP() *http.Client {
	if s.TelegramHTTP != nil {
		return s.TelegramHTTP
	}
	return &http.Client{Timeout: time.Duration(tgPollTimeout+15) * time.Second}
}

func (s *Server) tgCall(ctx context.Context, token, method string, body any) (*tgResult, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.tgAPI()+"/bot"+token+"/"+method, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	return s.tgDo(req, token)
}

func (s *Server) tgDo(req *http.Request, token string) (*tgResult, error) {
	resp, err := s.tgHTTP().Do(req)
	if err != nil {
		return nil, errors.New(redactToken(err.Error(), token))
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	var r struct {
		tgResult
		Parameters struct {
			RetryAfter int `json:"retry_after"`
		} `json:"parameters"`
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("Telegram javobi o'qilmadi (HTTP %d)", resp.StatusCode)
	}
	r.tgResult.RetryAfter = r.Parameters.RetryAfter
	if !r.OK && r.Code == 0 {
		r.Code = resp.StatusCode
	}
	return &r.tgResult, nil
}

func (s *Server) tgUpload(ctx context.Context, token string, p tgPayload, data []byte) (*tgResult, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("chat_id", p.Chat)
	if p.Text != "" {
		_ = w.WriteField("caption", p.Text)
	}
	if mk := tgPayloadMarkup(p); mk != nil {
		b, _ := json.Marshal(mk)
		_ = w.WriteField("reply_markup", string(b))
	}
	name := p.File.Name
	if name == "" {
		name = "file"
	}
	fw, err := w.CreateFormFile("document", name)
	if err != nil {
		return nil, err
	}
	if _, err := fw.Write(data); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.tgAPI()+"/bot"+token+"/sendDocument", &buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	return s.tgDo(req, token)
}

// tgDownload — getFile + yuklab olish (tgFileMax gacha).
func (s *Server) tgDownload(ctx context.Context, token, fileID string) ([]byte, error) {
	res, err := s.tgCall(ctx, token, "getFile", map[string]any{"file_id": fileID})
	if err != nil {
		return nil, err
	}
	if !res.OK {
		return nil, fmt.Errorf("Telegram: %s", res.Description)
	}
	var f struct {
		FilePath string `json:"file_path"`
		FileSize int64  `json:"file_size"`
	}
	if err := json.Unmarshal(res.Result, &f); err != nil || f.FilePath == "" {
		return nil, fmt.Errorf("Telegram fayl yo'li berilmadi")
	}
	if f.FileSize > tgFileMax {
		return nil, fmt.Errorf("fayl %d MB dan katta", tgFileMax>>20)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.tgAPI()+"/file/bot"+token+"/"+f.FilePath, nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.tgHTTP().Do(req)
	if err != nil {
		return nil, errors.New(redactToken(err.Error(), token))
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, tgFileMax+1))
	if err != nil {
		return nil, err
	}
	if len(data) > tgFileMax {
		return nil, fmt.Errorf("fayl %d MB dan katta", tgFileMax>>20)
	}
	return data, nil
}

// ---- qabul qilish (long polling) ----

// StartTelegram — sozlangan botlar uchun pollerlarni ishga tushiradi (ctx bekor qilinguncha). Token keyin
// saqlansa (PUT) shu botning poller'i qayta ishga tushadi. Bot yo'q bo'lsa - hech narsa.
func (s *Server) StartTelegram(ctx context.Context) {
	if len(s.reg().TelegramBots()) == 0 {
		return
	}
	st := s.tg()
	st.mu.Lock()
	st.root = ctx
	st.mu.Unlock()
	s.StartOutbox(ctx)
	for _, b := range s.reg().TelegramBots() {
		s.tgRestart(b.Name)
	}
}

func (s *Server) tgRestart(bot string) {
	st := s.tg()
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.root == nil {
		return // StartTelegram chaqirilmagan (test yoki ishlab turgan server emas)
	}
	key := strings.ToLower(bot)
	if cancel, ok := st.loops[key]; ok {
		cancel()
		delete(st.loops, key)
	}
	cfg, err := s.tgConfig(st.root, bot)
	if err != nil {
		slog.Warn("telegram: bot işga tuşmadi", "bot", bot, "err", err)
		return
	}
	if cfg.Token == "" || cfg.Disabled {
		return
	}
	ctx, cancel := context.WithCancel(st.root)
	st.loops[key] = cancel
	go s.tgPoll(ctx, bot, cfg.Token)
}

func (s *Server) tgPoll(ctx context.Context, bot, token string) {
	backoff := 5 * time.Second
	ss, _ := s.tgSettings()
	if def := s.reg().TelegramBot(bot); def != nil {
		go s.tgSyncCommands(ctx, def, token) // alohida: Telegram sekin bölsa xabar qabul qiliş kutmaydi
	}
	offsetKey := settingTGOffsetPrefix + strings.ToLower(bot)
	for ctx.Err() == nil {
		// Raqam öqilmasa 0 bilan söralmaydi: Telegram işlangan, lekin hali tasdiqlanmagan xabarlarni qayta berardi (O170).
		offset := int64(0)
		if ss != nil && !s.tgRetry(ctx, bot, "offset", func(ctx context.Context) error {
			v, ok, err := ss.Setting(ctx, offsetKey)
			if ok {
				offset, _ = strconv.ParseInt(v, 10, 64)
			}
			return err
		}) {
			return
		}
		var updates []tgUpdate
		res, err := s.tgCall(ctx, token, "getUpdates", map[string]any{"offset": offset, "timeout": tgPollTimeout, "allowed_updates": []string{"message", "callback_query"}})
		if err == nil && !res.OK {
			err = fmt.Errorf("Telegram: %s (%d)", res.Description, res.Code)
		}
		if err == nil {
			err = json.Unmarshal(res.Result, &updates)
		}
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Warn("telegram poll", "bot", bot, "err", redactToken(err.Error(), token))
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			backoff = min(backoff*2, time.Minute)
			continue
		}
		backoff = 5 * time.Second
		for _, u := range updates {
			s.tgHandle(ctx, bot, token, u)
			// Saqlanmaguniça keyingisi işlanmaydi: dastur şu payt yopilsa, qaytadan işlanadigan xabar bittadan oşmaydi.
			if ss != nil && !s.tgRetry(ctx, bot, "offset", func(ctx context.Context) error {
				return ss.SetSetting(ctx, offsetKey, strconv.FormatInt(u.UpdateID+1, 10))
			}) {
				return
			}
		}
	}
}

// tgRetry - bazaga murojaat bajarilguniça takrorlaydi (1 soniyadan 1 daqiqagaça kutib). Server töxtatilayotgan bölsa ham birinçi
// uriniş bajariladi: işlangan xabarning raqami yozilmay qolmasin. false - töxtatildi va bajarilmadi.
func (s *Server) tgRetry(ctx context.Context, bot, what string, f func(context.Context) error) bool {
	for wait := time.Second; ; wait = min(wait*2, time.Minute) {
		fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		err := f(fctx)
		cancel()
		if err == nil {
			return true
		}
		slog.Warn("telegram "+what, "bot", bot, "err", err)
		select {
		case <-ctx.Done():
			return false
		case <-time.After(wait):
		}
	}
}

type tgUser struct {
	ID        int64  `json:"id"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Username  string `json:"username"`
	Lang      string `json:"language_code"`
}

type tgFileRef struct {
	FileID   string `json:"file_id"`
	FileName string `json:"file_name"`
	MIME     string `json:"mime_type"`
	FileSize int64  `json:"file_size"`
}

type tgMessage struct {
	MessageID int64  `json:"message_id"`
	From      tgUser `json:"from"`
	Chat      struct {
		ID int64 `json:"id"`
	} `json:"chat"`
	Text     string      `json:"text"`
	Caption  string      `json:"caption"`
	Voice    *tgFileRef  `json:"voice"`
	Audio    *tgFileRef  `json:"audio"`
	Document *tgFileRef  `json:"document"`
	Photo    []tgFileRef `json:"photo"`
	Contact  *tgContact  `json:"contact"`
}

// tgContact — foydalanuvçi "telefonni yuboriş" tugmasi bilan (yoki boşqa kontaktni ulaşib) yuborgan kontakt.
// UserID == From.ID bo'lsa - bu yuboruvçining ÖZ raqami (Telegram tasdiqlagan); aks holda istalgan raqam bo'liši mumkin.
type tgContact struct {
	PhoneNumber string `json:"phone_number"`
	FirstName   string `json:"first_name"`
	LastName    string `json:"last_name"`
	UserID      int64  `json:"user_id"`
}

type tgUpdate struct {
	UpdateID int64      `json:"update_id"`
	Message  *tgMessage `json:"message"`
	Callback *struct {
		ID      string     `json:"id"`
		From    tgUser     `json:"from"`
		Message *tgMessage `json:"message"`
		Data    string     `json:"data"`
	} `json:"callback_query"`
}

// tgReply — shu chatga matn (outbox orqali).
func (s *Server) tgReply(ctx context.Context, bot, chat, text string, buttons [][]businesslogic.TelegramButton) {
	var sends []businesslogic.TelegramSend
	for _, part := range tgSplit(text) {
		sends = append(sends, businesslogic.TelegramSend{Bot: bot, To: "chat:" + chat, Text: part})
	}
	if len(sends) == 0 {
		return
	}
	sends[len(sends)-1].Buttons = buttons
	msgs, _, err := s.tgOutbox(ctx, sends, "telegram", chat)
	if err == nil {
		err = s.tgEnqueue(ctx, msgs)
	}
	if err != nil {
		slog.Warn("telegram reply", "bot", bot, "err", err)
	}
}

func tgSplit(text string) []string {
	r := []rune(strings.TrimSpace(text))
	var out []string
	for len(r) > tgTextMax {
		cut := tgTextMax
		for i := tgTextMax; i > tgTextMax-500; i-- {
			if r[i] == '\n' {
				cut = i
				break
			}
		}
		out = append(out, string(r[:cut]))
		r = r[cut:]
	}
	if len(r) > 0 {
		out = append(out, string(r))
	}
	return out
}

func (s *Server) tgHandle(ctx context.Context, bot, token string, u tgUpdate) {
	def := s.reg().TelegramBot(bot)
	if def == nil {
		return
	}
	defer func() {
		if rec := recover(); rec != nil {
			slog.Error("telegram update panic", "bot", bot, "panic", rec)
		}
	}()
	if u.Callback != nil {
		cb := u.Callback
		_, _ = s.tgCall(ctx, token, "answerCallbackQuery", map[string]any{"callback_query_id": cb.ID})
		if cb.Message == nil {
			return
		}
		chat := strconv.FormatInt(cb.Message.Chat.ID, 10)
		link, _ := s.tgLinkGet(ctx, bot, chat)
		if tag, ok := strings.CutPrefix(cb.Data, tgLangCallback); ok && len(def.Languages) > 0 {
			s.tgChooseLang(ctx, def, s.tgLangs(ctx, def), chat, link, cb.From, tag)
			return
		}
		if strings.HasPrefix(cb.Data, "ai:") && def.Handler == "assistant" {
			s.tgAIDecision(ctx, def, chat, link, cb.Data)
			return
		}
		if def.HandlerProcessor != "" {
			s.tgRunHandler(ctx, def, chat, link, cb.From, map[string]any{"callback": cb.Data, "text": ""})
		}
		return
	}
	m := u.Message
	if m == nil {
		return
	}
	chat := strconv.FormatInt(m.Chat.ID, 10)
	text := strings.TrimSpace(m.Text)
	if text == "" {
		text = strings.TrimSpace(m.Caption)
	}
	link, _ := s.tgLinkGet(ctx, bot, chat)
	langs := s.tgLangs(ctx, def)
	lang, langChosen := s.tgChatLang(ctx, def, langs, chat)
	if len(def.Languages) > 0 && (text == "/"+tgLangCommand || text == "/lang") {
		if langs.ask() {
			s.tgAskLang(ctx, def, langs, chat)
		} else {
			s.tgStart(ctx, def, langs, chat, link, m.From, "language")
		}
		return
	}
	// Bog'lanish buyruqlari.
	if cmd, arg, _ := strings.Cut(text, " "); strings.HasPrefix(cmd, "/start") {
		if arg = strings.TrimSpace(arg); arg != "" {
			s.tgLinkByCode(ctx, def, chat, m.From, arg)
			return
		}
		if langs.ask() {
			s.tgAskLang(ctx, def, langs, chat)
			return
		}
		if link == nil || def.HandlerProcessor == "" { // 0.34: register: contact - mijoz özi bog'lanadi, /start skriptga
			s.tgStart(ctx, def, langs, chat, link, m.From, "start")
			return
		}
	}
	if text == "/stop" && link != nil {
		link.OptOut = true
		_ = s.tgLinkPut(ctx, link)
		s.tgReply(ctx, bot, chat, s.tgTL(lang, "tg.stopped"), nil)
		return
	}
	if text == "/stop" {
		return
	}
	// Yangi mijoz /start siz yozdi: avval til. Boğlangan çatning xabari yöqolmaydi - asosiy tilda javob oladi.
	if link == nil && langs.ask() && !langChosen && m.Contact == nil {
		s.tgAskLang(ctx, def, langs, chat)
		return
	}
	fields := map[string]any{"text": text}
	if c := m.Contact; c != nil {
		fields["contact"] = map[string]any{"phone": tgPhone(c.PhoneNumber), "first_name": c.FirstName, "last_name": c.LastName,
			"own": c.UserID != 0 && c.UserID == m.From.ID}
	}
	// Ovoz va fayllar.
	var file *tgFileRef
	kind := ""
	switch {
	case m.Voice != nil:
		file, kind = m.Voice, "voice"
	case m.Audio != nil:
		file, kind = m.Audio, "audio"
	case m.Document != nil:
		file, kind = m.Document, "document"
	case len(m.Photo) > 0:
		p := m.Photo[len(m.Photo)-1]
		file, kind = &p, "photo"
	}
	if file != nil {
		if file.FileSize > tgFileMax {
			s.tgReply(ctx, bot, chat, s.tgTL(lang, "tg.file_too_big", "mb", strconv.Itoa(tgFileMax>>20)), nil)
			return
		}
		data, err := s.tgDownload(ctx, token, file.FileID)
		if err != nil {
			slog.Warn("telegram download", "bot", bot, "err", redactToken(err.Error(), token))
			s.tgReply(ctx, bot, chat, s.tgTL(lang, "tg.file_failed"), nil)
			return
		}
		name := file.FileName
		if name == "" {
			name = map[string]string{"voice": "voice.ogg", "photo": "photo.jpg", "audio": "audio.mp3"}[kind]
		}
		mime := file.MIME
		if mime == "" || kind == "photo" {
			mime = businesslogic.AIDetectMIME(name, data)
		}
		fields["file"] = map[string]any{"name": name, "mime": mime, "size": int64(len(data)), "bytes": data, "kind": kind}
		if kind == "voice" || kind == "audio" {
			vt, err := s.tgTranscribe(ctx, businesslogic.AIFile{Name: name, MIME: mime, Data: data})
			if err != nil {
				slog.Warn("telegram transcribe", "bot", bot, "err", err)
			} else {
				fields["voice_text"] = vt
				if text == "" {
					text = vt
				}
			}
		}
	}
	fields["text"] = text
	switch {
	case def.Handler == "assistant":
		s.tgAssistant(ctx, def, chat, link, text, fields)
	case def.HandlerProcessor != "":
		s.tgRunHandler(ctx, def, chat, link, m.From, fields)
	}
}

func (s *Server) tgLinkByCode(ctx context.Context, def *metadata.TelegramBotDef, chat string, from tgUser, code string) {
	ss, ok := s.tgSettings()
	if !ok {
		return
	}
	code = strings.ToUpper(strings.TrimSpace(code))
	langs := s.tgLangs(ctx, def)
	lang, langChosen := s.tgChatLang(ctx, def, langs, chat)
	raw, found, err := ss.Setting(ctx, settingTGCodePrefix+code)
	var c tgCode
	if err != nil || !found || raw == "" || json.Unmarshal([]byte(raw), &c) != nil || !strings.EqualFold(c.Bot, def.Name) || s.now().After(c.Expires) {
		s.tgReply(ctx, def.Name, chat, s.tgTL(lang, "tg.code_invalid"), nil)
		return
	}
	failed := func(err error) {
		slog.Warn("telegram link", "bot", def.Name, "err", err)
		s.tgReply(ctx, def.Name, chat, s.tgTL(lang, "tg.link_failed"), nil)
	}
	if err := ss.SetSetting(ctx, settingTGCodePrefix+code, ""); err != nil { // bir martalik: öçmasa boğlanmaydi
		failed(err)
		return
	}
	name := strings.TrimSpace(from.FirstName + " " + from.LastName)
	l := &tgLink{Bot: def.Name, Chat: chat, Target: c.Target, Account: c.Account, Name: name, Username: from.Username, LinkedAt: s.now()}
	if err := s.tgLinkPut(ctx, l); err != nil {
		if back := ss.SetSetting(ctx, settingTGCodePrefix+code, raw); back != nil { // qayta uriniş uçun kod qaytariladi
			err = errors.Join(err, back)
		}
		failed(err)
		return
	}
	who := c.Target
	if def.LinkCatalog != "" {
		who = s.tgElementTitle(ctx, def.LinkCatalog, c.Target)
	}
	slog.Info("telegram linked", "bot", def.Name, "chat", chat, "target", c.Target)
	s.tgReply(ctx, def.Name, chat, s.tgTL(lang, "tg.linked", "name", who), nil)
	if langs.ask() && !langChosen { // tanlangaç skript event "start" bilan işlaydi (tgChooseLang)
		s.tgAskLang(ctx, def, langs, chat)
		return
	}
	if def.HandlerProcessor != "" {
		s.tgRunHandler(ctx, def, chat, l, from, map[string]any{"text": "/start", "event": "linked"})
	}
}

func (s *Server) tgElementTitle(ctx context.Context, catalog, id string) string {
	recs, err := s.Store.Find(ctx, storage.Query{Table: postgres.CatalogTable(catalog), Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: id}}, Limit: 1})
	if err != nil || len(recs) == 0 {
		return id
	}
	for _, k := range []string{"title", "name", "description"} {
		if v, ok := recs[0].Fields[k].(string); ok && v != "" {
			return v
		}
	}
	return id
}

// tgTranscribe — ovozni matnga sozlangan SI bilan (Gemini ovozni to'g'ridan-to'g'ri tushunadi).
func (s *Server) tgTranscribe(ctx context.Context, f businesslogic.AIFile) (string, error) {
	r := s.scriptAI(ctx)
	if r == nil {
		return "", fmt.Errorf("SI sozlanmagan - ovoz matnga aylantirilmadi")
	}
	return r.Ask(businesslogic.AIRequest{Instruction: "Transcribe this voice message word for word in the language it is spoken (Uzbek, Russian or mixed). " +
		"Output only the transcript.", Files: []businesslogic.AIFile{f}})
}

// tgPrincipal — users bog'lanishidagi foydalanuvchi; ochiq rejimda (kirish o'chiq) nil (admin).
func (s *Server) tgPrincipal(link *tgLink) (*principal, bool) {
	cfg, err := loadAuthConfig(s.authFile())
	if err != nil {
		return nil, false
	}
	if !cfg.enabled() {
		return nil, true
	}
	return s.tgAccount(cfg, link)
}

func (s *Server) tgAssistant(ctx context.Context, def *metadata.TelegramBotDef, chat string, link *tgLink, text string, fields map[string]any) {
	lang, _ := s.tgChatLang(ctx, def, s.tgLangs(ctx, def), chat)
	if link == nil {
		s.tgReply(ctx, def.Name, chat, s.tgTL(lang, "tg.welcome_unlinked"), nil)
		return
	}
	p, ok := s.tgPrincipal(link)
	if !ok {
		s.tgReply(ctx, def.Name, chat, s.tgTL(lang, "tg.user_disabled"), nil)
		return
	}
	if !p.canSystem(metadata.SystemAI) {
		s.tgReply(ctx, def.Name, chat, s.tgTL(lang, "tg.no_ai"), nil)
		return
	}
	cfg, err := s.aiConfig(ctx)
	if err != nil || !cfg.Enabled || cfg.Validate() != nil {
		s.tgReply(ctx, def.Name, chat, s.tgTL(lang, "tg.ai_off"), nil)
		return
	}
	if strings.TrimSpace(text) == "" {
		s.tgReply(ctx, def.Name, chat, s.tgTL(lang, "tg.empty"), nil)
		return
	}
	if vt, ok := fields["voice_text"].(string); ok && vt != "" {
		s.tgReply(ctx, def.Name, chat, "🎤 "+vt, nil)
	}
	st := s.tg()
	key := strings.ToLower(def.Name) + "/" + chat
	st.mu.Lock()
	h := st.history[key]
	if h == nil || s.now().Sub(h.at) > tgHistoryTTL || text == "/new" {
		h = &tgHistory{}
		st.history[key] = h
	}
	msgs := append(append([]llm.Message{}, h.msgs...), llm.Message{Role: "user", Text: text})
	st.mu.Unlock()
	if text == "/new" {
		s.tgReply(ctx, def.Name, chat, s.tgTL(lang, "tg.new_chat"), nil)
		return
	}
	actx := s.withPrincipal(ctx, p, link.Target)
	out, err := s.aiRunChat(actx, cfg, p, lang, msgs)
	if err != nil {
		s.tgReply(ctx, def.Name, chat, s.tgTL(lang, "tg.ai_error")+" "+err.Error(), nil)
		return
	}
	answer := strings.TrimSpace(out.res.Text)
	if answer == "" {
		answer = s.tgTL(lang, "tg.no_answer")
	}
	st.mu.Lock()
	h.msgs = append(msgs, llm.Message{Role: "assistant", Text: answer})
	if len(h.msgs) > tgHistoryMax {
		h.msgs = h.msgs[len(h.msgs)-tgHistoryMax:]
	}
	for len(h.msgs) > 0 && h.msgs[0].Role != "user" {
		h.msgs = h.msgs[1:]
	}
	h.at = s.now()
	st.mu.Unlock()
	s.tgReply(ctx, def.Name, chat, tgPlain(answer), nil)
	for _, a := range out.session.actions {
		title := a.Title
		if a.Summary != "" {
			title += " - " + a.Summary
		}
		what := s.tgTL(lang, "tg.act_processor", "name", title)
		if a.Kind == "create" {
			what = s.tgTL(lang, "tg.act_create", "name", title)
		}
		s.tgReply(ctx, def.Name, chat, what, [][]businesslogic.TelegramButton{{
			{Text: "✓ " + s.tgTL(lang, "tg.confirm"), Data: "ai:" + a.ID + ":confirm"},
			{Text: "✕ " + s.tgTL(lang, "tg.cancel"), Data: "ai:" + a.ID + ":cancel"},
		}})
	}
}

// tgPlain — markdown belgilarini olib tashlaydi (Telegram'ga oddiy matn ketadi).
func tgPlain(s string) string {
	return strings.NewReplacer("**", "", "`", "").Replace(s)
}

func (s *Server) tgAIDecision(ctx context.Context, def *metadata.TelegramBotDef, chat string, link *tgLink, data string) {
	lang, _ := s.tgChatLang(ctx, def, s.tgLangs(ctx, def), chat)
	parts := strings.Split(data, ":")
	if link == nil || len(parts) != 3 {
		return
	}
	p, ok := s.tgPrincipal(link)
	if !ok {
		s.tgReply(ctx, def.Name, chat, s.tgTL(lang, "tg.user_disabled"), nil)
		return
	}
	a, _, err := s.decideAIAction(ctx, parts[1], p, parts[2])
	if err != nil {
		s.tgReply(ctx, def.Name, chat, s.tgTL(lang, "tg.act_error")+" "+err.Error(), nil)
		return
	}
	switch a.Status {
	case aiActionDone:
		s.tgReply(ctx, def.Name, chat, s.tgTL(lang, "tg.act_done", "name", a.Title), nil)
	case aiActionCanceled:
		s.tgReply(ctx, def.Name, chat, s.tgTL(lang, "tg.act_canceled"), nil)
	default:
		s.tgReply(ctx, def.Name, chat, s.tgTL(lang, "tg.act_error")+" "+a.Error, nil)
	}
}

type botMsgKey struct{}

// tgRunHandler — handler ishlovi: message va reply bilan, tizim nomidan; natija (javoblar, telegram.send) outbox'ga.
func (s *Server) tgRunHandler(ctx context.Context, def *metadata.TelegramBotDef, chat string, link *tgLink, from tgUser, fields map[string]any) {
	p, ok := s.reg().Processor(def.HandlerProcessor)
	if !ok {
		return
	}
	if link != nil && def.LinkCatalog == "" {
		if _, ok := s.tgPrincipal(link); !ok {
			link = nil // hisobi yöq yoki töxtatilgan: skript uni xodim deb bilmasin
		}
	}
	fields["chat_id"] = chat
	fields["from"] = map[string]any{"id": strconv.FormatInt(from.ID, 10), "name": strings.TrimSpace(from.FirstName + " " + from.LastName),
		"username": from.Username, "language": from.Lang}
	fields["linked"] = link != nil
	lang := s.tgLangFields(ctx, def, chat, fields)
	if link != nil {
		fields["target"] = link.Target
		fields["opt_out"] = link.OptOut
	}
	for _, k := range []string{"text", "callback", "voice_text"} {
		if _, ok := fields[k]; !ok {
			fields[k] = ""
		}
	}
	bm := &businesslogic.BotMessage{Bot: def.Name, ChatID: chat, Fields: fields}
	if c, ok := fields["contact"].(map[string]any); ok && def.Register == "contact" && c["own"] == true {
		bm.CanLink = true
	}
	bctx := context.WithValue(storage.WithAuditUser(ctx, "telegram:"+def.Name), botMsgKey{}, bm)
	if _, err := s.runProcessor(businesslogic.WithLang(bctx, lang, s.mainLang()), p, map[string]any{}, nil); err != nil {
		slog.Warn("telegram handler", "bot", def.Name, "processor", p.Name, "err", err)
		s.tgReply(ctx, def.Name, chat, s.tgTL(lang, "tg.handler_error"), nil)
		return
	}
	if bm.LinkTo != "" { // 0.34: register: contact - skript telegram.link_chat(id) bilan tanlagan element (ishlov yozilgandan keyin)
		s.tgLinkSelf(ctx, def, chat, from, bm.LinkTo)
	}
}

// tgLinkSelf — mijoz öz telefoni bilan bog'landi (register: contact): element mavjud bo'lsa chat unga bog'lanadi.
func (s *Server) tgLinkSelf(ctx context.Context, def *metadata.TelegramBotDef, chat string, from tgUser, id string) {
	recs, err := s.Store.Find(ctx, storage.Query{Table: postgres.CatalogTable(def.LinkCatalog), Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: id}}, Limit: 1})
	if err != nil || len(recs) == 0 {
		slog.Warn("telegram self-link: element topilmadi", "bot", def.Name, "id", id, "err", err)
		return
	}
	name := strings.TrimSpace(from.FirstName + " " + from.LastName)
	l := &tgLink{Bot: def.Name, Chat: chat, Target: id, Name: name, Username: from.Username, LinkedAt: s.now()}
	if err := s.tgLinkPut(ctx, l); err != nil {
		slog.Warn("telegram self-link", "bot", def.Name, "err", err)
		return
	}
	slog.Info("telegram linked (contact)", "bot", def.Name, "chat", chat, "target", id)
}

// tgPhone — telefon raqami "+" va raqamlar (Telegram ba'zan "+"siz yuboradi).
func tgPhone(p string) string {
	var b strings.Builder
	for _, r := range p {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return ""
	}
	return "+" + b.String()
}

// ---- notify -> Telegram ----

// tgNotify — notify(...) xabarlari `notify: true` botlarida bog'langan foydalanuvchilarga ham.
func (s *Server) tgNotify(ns []businesslogic.Notification) {
	if len(ns) == 0 {
		return
	}
	var bots []metadata.TelegramBotDef
	for _, b := range s.reg().TelegramBots() {
		if b.Notify {
			bots = append(bots, b)
		}
	}
	if len(bots) == 0 {
		return
	}
	ctx := context.Background()
	var sends []businesslogic.TelegramSend
	for _, b := range bots {
		aud, err := s.tgAudience(ctx, &b)
		if err != nil {
			slog.Warn("telegram notify", "bot", b.Name, "err", err)
			continue
		}
		for _, n := range ns {
			mine := aud.notifyFilter(n.To)
			for _, l := range aud.list {
				if l.Blocked || !mine(l) {
					continue
				}
				sends = append(sends, businesslogic.TelegramSend{Bot: b.Name, To: "chat:" + l.Chat, Text: "🔔 " + n.Message})
			}
		}
	}
	msgs, _, err := s.tgOutbox(ctx, sends, "notify", "")
	if err == nil {
		err = s.tgEnqueue(ctx, msgs)
	}
	if err != nil {
		slog.Warn("telegram notify", "err", err)
	}
}

// ---- matnlar ----

// tgTL — bot matni şu tilda (ui/i18n katalogidan, zaxira - en).
func (s *Server) tgTL(lang, key string, kv ...string) string {
	text := s.packCatalog(lang)[key]
	if text == "" {
		text = coreCatalog(lang)[key]
	}
	if text == "" {
		text = coreCatalog("en")[key]
	}
	if text == "" {
		text = key
	}
	for i := 0; i+1 < len(kv); i += 2 {
		text = strings.ReplaceAll(text, "{"+kv[i]+"}", kv[i+1])
	}
	return text
}
