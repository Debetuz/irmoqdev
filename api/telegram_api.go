package api

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Telegram boshqaruvi (2026-12-08, telegram.go):
//
//	GET    /api/v1/telegram/bots                 botlar, holati (token qaytarilmaydi) - admin
//	PUT    /api/v1/telegram/bots/{name}          {token?, disabled, languages?: [oçiq tillar], main_lang?} - admin; token berilsa getMe bilan tekshiriladi
//	POST   /api/v1/telegram/bots/{name}/test     getMe - admin
//	GET    /api/v1/telegram/links?bot=           bog'lanishlar - admin
//	DELETE /api/v1/telegram/links/{bot}/{chat}   bog'lanishni o'chirish - admin
//	POST   /api/v1/telegram/link-code            {bot, target} - admin (istalgan maqsad uchun kod)
//	GET    /api/v1/telegram/me                   link: users botlar va mening bog'lanishlarim - har kim
//	POST   /api/v1/telegram/me/link-code         {bot} - o'z chatini bog'lash kodi - har kim

func (s *Server) handleTGBots(w http.ResponseWriter, r *http.Request) {
	out := []map[string]any{}
	for _, b := range s.reg().TelegramBots() {
		cfg, err := s.tgConfig(r.Context(), b.Name)
		if err != nil {
			writeError(w, err)
			return
		}
		st := s.tg()
		st.mu.Lock()
		_, polling := st.loops[strings.ToLower(b.Name)]
		st.mu.Unlock()
		langs := s.tgLangsOf(&b, cfg)
		list := []map[string]any{}
		for _, tag := range b.Languages {
			list = append(list, map[string]any{"tag": tag, "name": s.tgLangName(tag), "open": langs.has(tag)})
		}
		out = append(out, map[string]any{"name": b.Name, "synonyms": synJSON(b.Synonyms), "languages": list, "main_lang": langs.main, "link": b.Link, "handler": b.Handler, "notify": b.Notify, "register": b.Register,
			"configured": cfg.Token != "", "disabled": cfg.Disabled, "username": cfg.Username, "polling": polling})
	}
	writeJSON(w, http.StatusOK, map[string]any{"bots": out})
}

func (s *Server) handleTGBotPut(w http.ResponseWriter, r *http.Request) {
	def := s.reg().TelegramBot(r.PathValue("name"))
	if def == nil {
		writeError(w, fmt.Errorf("%w: %q boti app.yaml telegram_bots da yo'q", storage.ErrNotFound, r.PathValue("name")))
		return
	}
	var req struct {
		Token     *string   `json:"token"`
		Disabled  bool      `json:"disabled"`
		Languages *[]string `json:"languages"`
		MainLang  *string   `json:"main_lang"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	cfg, err := s.tgConfig(r.Context(), def.Name)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := tgSetLangs(def, &cfg, req.Languages, req.MainLang); err != nil { // notöğri sozlama Telegram'ga murojaatsiz rad etiladi
		writeError(w, err)
		return
	}
	token := cfg.Token
	if req.Token != nil {
		token = strings.TrimSpace(*req.Token)
		if strings.ContainsAny(token, " /\r\n") {
			writeError(w, fmt.Errorf("token noto'g'ri ko'rinishda"))
			return
		}
	}
	username := cfg.Username
	if token != cfg.Token || username == "" {
		username = ""
		if token != "" {
			if username, err = s.tgGetMe(r, token); err != nil {
				writeError(w, err)
				return
			}
		}
	}
	cfg, err = s.tgUpdateConfig(r.Context(), def.Name, func(c *tgBotConfig) error {
		c.Disabled = req.Disabled
		if req.Token != nil {
			c.Token = token
		}
		if c.Token == token { // token şu orada boşqa odam almaştirgan bölsa, nomi ham uniki
			c.Username = username
		}
		return tgSetLangs(def, c, req.Languages, req.MainLang)
	})
	if err != nil {
		writeError(w, err)
		return
	}
	slog.Info("telegram bot changed", "user", principalName(r), "bot", def.Name, "disabled", cfg.Disabled, "username", cfg.Username)
	s.tgRestart(def.Name)
	writeJSON(w, http.StatusOK, map[string]any{"name": def.Name, "configured": cfg.Token != "", "disabled": cfg.Disabled, "username": cfg.Username})
}

func (s *Server) tgGetMe(r *http.Request, token string) (string, error) {
	res, err := s.tgCall(r.Context(), token, "getMe", map[string]any{})
	if err != nil {
		return "", fmt.Errorf("Telegram'ga ulanib bo'lmadi: %v", err)
	}
	if !res.OK {
		return "", fmt.Errorf("Telegram tokenni qabul qilmadi: %s", res.Description)
	}
	var me struct {
		Username string `json:"username"`
	}
	_ = json.Unmarshal(res.Result, &me)
	if me.Username == "" {
		return "", fmt.Errorf("Telegram bot nomini qaytarmadi")
	}
	return me.Username, nil
}

func (s *Server) handleTGBotTest(w http.ResponseWriter, r *http.Request) {
	def := s.reg().TelegramBot(r.PathValue("name"))
	if def == nil {
		writeError(w, storage.ErrNotFound)
		return
	}
	cfg, err := s.tgConfig(r.Context(), def.Name)
	if err != nil {
		writeError(w, err)
		return
	}
	if cfg.Token == "" {
		writeError(w, fmt.Errorf("token kiritilmagan"))
		return
	}
	u, err := s.tgGetMe(r, cfg.Token)
	if err != nil {
		writeError(w, err)
		return
	}
	if _, err := s.tgUpdateConfig(r.Context(), def.Name, func(c *tgBotConfig) error {
		if c.Token == cfg.Token {
			c.Username = u
		}
		return nil
	}); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "username": u})
}

func (s *Server) tgLinkJSON(r *http.Request, l tgLink) map[string]any {
	title := l.Target
	if def := s.reg().TelegramBot(l.Bot); def != nil && def.LinkCatalog != "" {
		title = s.tgElementTitle(r.Context(), def.LinkCatalog, l.Target)
	}
	return map[string]any{"bot": l.Bot, "chat": l.Chat, "target": l.Target, "target_title": title, "name": l.Name, "username": l.Username,
		"linked_at": l.LinkedAt, "blocked": l.Blocked, "opt_out": l.OptOut}
}

func (s *Server) handleTGLinks(w http.ResponseWriter, r *http.Request) {
	links, err := s.tgLinks(r.Context(), r.URL.Query().Get("bot"))
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(links))
	for _, l := range links {
		out = append(out, s.tgLinkJSON(r, l))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleTGLinkDelete(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.tgSettings()
	if !ok {
		writeError(w, storage.ErrNotFound)
		return
	}
	l, err := s.tgLinkGet(r.Context(), r.PathValue("bot"), r.PathValue("chat"))
	if err != nil {
		writeError(w, err)
		return
	}
	if l == nil {
		writeError(w, storage.ErrNotFound)
		return
	}
	if err := ss.SetSetting(r.Context(), tgLinkKey(l.Bot, l.Chat), ""); err != nil {
		writeError(w, err)
		return
	}
	slog.Info("telegram unlinked", "user", principalName(r), "bot", l.Bot, "chat", l.Chat)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleTGLinkCode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Bot    string `json:"bot"`
		Target string `json:"target"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	code, url, err := s.tgNewCode(r.Context(), req.Bot, strings.TrimSpace(req.Target))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"code": code, "url": url})
}

// GET /api/v1/telegram/me — link: users botlar va shu foydalanuvchining bog'lanishlari.
func (s *Server) handleTGMe(w http.ResponseWriter, r *http.Request) {
	me := &principal{} // oçiq rejim: nomsiz bog'laniş
	if p := principalOf(r); p != nil {
		me = p
	}
	out := []map[string]any{}
	for _, b := range s.reg().TelegramBots() {
		if b.Link != "users" {
			continue
		}
		cfg, _ := s.tgConfig(r.Context(), b.Name)
		links, err := s.tgLinks(r.Context(), b.Name)
		if err != nil {
			writeError(w, err)
			return
		}
		mine := []map[string]any{}
		for _, l := range links {
			if me.isAccount(l.Target, l.Account) {
				mine = append(mine, s.tgLinkJSON(r, l))
			}
		}
		out = append(out, map[string]any{"name": b.Name, "synonyms": synJSON(b.Synonyms), "username": cfg.Username, "ready": cfg.Token != "" && !cfg.Disabled, "links": mine})
	}
	writeJSON(w, http.StatusOK, map[string]any{"bots": out})
}

// POST /api/v1/telegram/me/link-code {bot} — faqat link: users bot va faqat o'zi uchun.
func (s *Server) handleTGMeLinkCode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Bot string `json:"bot"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	def := s.reg().TelegramBot(req.Bot)
	if def == nil || def.Link != "users" {
		writeError(w, fmt.Errorf("%w: foydalanuvchilar uchun %q boti yo'q", storage.ErrNotFound, req.Bot))
		return
	}
	code, url, err := s.tgNewCode(r.Context(), def.Name, principalName(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"code": code, "url": url})
}

func telegramBotsMeta(list []metadata.TelegramBotDef) []map[string]any {
	out := make([]map[string]any, 0, len(list))
	for _, b := range list {
		out = append(out, map[string]any{"name": b.Name, "synonyms": synJSON(b.Synonyms), "link": b.Link})
	}
	return out
}
