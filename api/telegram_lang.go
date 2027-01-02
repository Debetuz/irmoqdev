package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
)

// Bot tillari (O124): `telegram_bots: - languages: [uz-Cyrl, ru]`. Platforma /start da tilni söraydi, tanlovni har çat
// uçun saqlaydi (telefonini yubormagan çat uçun ham), /til buyrug'i va `message.lang_buttons` bilan almaştiradi.
// Administrator işlatilmaydigan tilni Система -> Telegram da yopadi; bitta til qolsa heç narsa söralmaydi.
// Telegram ilovasining tili hisobga olinmaydi: özbek mijozlarning köpida u rusça.

const (
	settingTGLangPrefix = "telegram_lang/"
	tgLangCallback      = "lang:" // languages eʼlon qilingan botda band: bu tugma skriptga bormaydi
	tgLangCommand       = "til"
)

// tgLangSet - botning oçiq tillari va asosiysi.
type tgLangSet struct {
	open, closed []string
	main         string
}

func (l tgLangSet) has(tag string) bool { return slices.Contains(l.open, tag) }

// ask - tanlaş kerak: kamida ikki til oçiq.
func (l tgLangSet) ask() bool { return len(l.open) > 1 }

// tgLangsOf - eʼlon qilingan tillardan yopilganlari olib taşlanadi. Yopilgani saqlanadi, oçig'i emas: yangilanişda qöşilgan til
// özi oçiq keladi. Eʼlon özgarib hammasi yopiq çiqsa - hammasi oçiq (bot tilsiz qolmaydi).
func (s *Server) tgLangsOf(def *metadata.TelegramBotDef, cfg tgBotConfig) tgLangSet {
	if len(def.Languages) == 0 {
		return tgLangSet{main: s.mainLang()}
	}
	var l tgLangSet
	for _, tag := range def.Languages {
		if !slices.Contains(cfg.ClosedLangs, tag) {
			l.open = append(l.open, tag)
		} else {
			l.closed = append(l.closed, tag)
		}
	}
	if len(l.open) == 0 {
		l.open, l.closed = slices.Clone(def.Languages), nil
	}
	l.main = l.open[0]
	if l.has(cfg.MainLang) {
		l.main = cfg.MainLang
	}
	return l
}

func (s *Server) tgLangs(ctx context.Context, def *metadata.TelegramBotDef) tgLangSet {
	cfg, err := s.tgConfig(ctx, def.Name)
	if err != nil {
		slog.Warn("telegram languages", "bot", def.Name, "err", err)
	}
	return s.tgLangsOf(def, cfg)
}

func tgLangKey(bot, chat string) string {
	return settingTGLangPrefix + strings.ToLower(bot) + "/" + chat
}

// tgChatChoice - çat tanlagan til, keyin yopilgan bölsa ham; hali tanlamagan - böş.
func (s *Server) tgChatChoice(ctx context.Context, def *metadata.TelegramBotDef, chat string) (string, error) {
	ss, ok := s.tgSettings()
	if !ok || len(def.Languages) == 0 {
		return "", nil
	}
	v, _, err := ss.Setting(ctx, tgLangKey(def.Name, chat))
	return v, err
}

// tgChatLang - çat tili va u tanlanganmi. Tanlangan til keyin yopilgan bölsa - asosiy til.
func (s *Server) tgChatLang(ctx context.Context, def *metadata.TelegramBotDef, langs tgLangSet, chat string) (string, bool) {
	v, err := s.tgChatChoice(ctx, def, chat)
	if err != nil {
		slog.Warn("telegram chat language", "bot", def.Name, "err", err)
	}
	if langs.has(v) {
		return v, true
	}
	return langs.main, false
}

// tgPayloadOf - navbatga yoziladigan xabar. Köp tilli bölsa hamma tili birga ketadi: xabar ertaga yoki qayta urinişda yuborilsa,
// til öşa paytdagi tanlov va oçiq tillar böyiça olinadi (tgLocalize). Text da hozirgi asosiy til turadi.
func tgPayloadOf(chat string, m businesslogic.TelegramSend, langs tgLangSet) tgPayload {
	p := tgPayload{Chat: chat, Text: m.Text, Buttons: m.Buttons, ContactButton: m.ContactButton, RemoveKeyboard: m.RemoveKeyboard}
	if !m.HasLangs() {
		return p
	}
	in := m.In(m.Lang, langs.main, langs.closed...)
	p.Text, p.ContactButton = in.Text, in.ContactButton
	p.TextLangs, p.ContactLangs, p.Lang = m.TextLangs, m.ContactLangs, m.Lang
	for i, r := range in.Buttons {
		for j := range r {
			r[j].TextLangs = m.Buttons[i][j].TextLangs
		}
	}
	p.Buttons = in.Buttons
	return p
}

// tgLocalize - yuboriş paytida xabar tili: şu xabarga berilgani, çat tanlagani yoki asosiysi; yopilgan til işlatilmaydi.
func (s *Server) tgLocalize(ctx context.Context, bot string, cfg tgBotConfig, p tgPayload) (tgPayload, error) {
	m := businesslogic.TelegramSend{Text: p.Text, Buttons: p.Buttons, ContactButton: p.ContactButton, TextLangs: p.TextLangs, ContactLangs: p.ContactLangs}
	def := s.reg().TelegramBot(bot)
	if def == nil || !m.HasLangs() {
		return p, nil
	}
	langs := s.tgLangsOf(def, cfg)
	lang := p.Lang
	if !langs.has(lang) {
		var err error
		if lang, err = s.tgChatChoice(ctx, def, p.Chat); err != nil {
			return p, err
		}
		if !langs.has(lang) {
			lang = langs.main
		}
	}
	m = m.In(lang, langs.main, langs.closed...)
	p.Text, p.Buttons, p.ContactButton = m.Text, m.Buttons, m.ContactButton
	return p, nil
}

func (s *Server) tgLangName(tag string) string {
	for _, l := range s.languages() {
		if l.Tag == tag {
			return l.Name
		}
	}
	return tag
}

// tgAskLang - savol hamma oçiq tilda yoziladi, tugmada tilning öz nomi.
func (s *Server) tgAskLang(ctx context.Context, def *metadata.TelegramBotDef, langs tgLangSet, chat string) {
	var text []string
	var row []businesslogic.TelegramButton
	for _, tag := range langs.open {
		if q := s.tgTL(tag, "tg.lang_ask"); !slices.Contains(text, q) {
			text = append(text, q)
		}
		row = append(row, businesslogic.TelegramButton{Text: s.tgLangName(tag), Data: tgLangCallback + tag})
	}
	rows := [][]businesslogic.TelegramButton{row}
	if len(row) > 3 {
		rows = nil
		for _, b := range row {
			rows = append(rows, []businesslogic.TelegramButton{b})
		}
	}
	s.tgReply(ctx, def.Name, chat, strings.Join(text, "\n"), rows)
}

// tgChooseLang - til tugmasi bosildi. Birinçi tanlovda suhbat boşidan (event "start"), keyin esa menyu yangi tilda (event "language").
func (s *Server) tgChooseLang(ctx context.Context, def *metadata.TelegramBotDef, langs tgLangSet, chat string, link *tgLink, from tgUser, tag string) {
	// Baza bir lahza javob bermasa kutiladi: tanlov yöqolsa, mijoz eski tilda javob olardi va qayta bosişni bilmasdi.
	var before string
	if !s.tgRetry(ctx, def.Name, "chat language", func(ctx context.Context) (err error) {
		before, err = s.tgChatChoice(ctx, def, chat)
		return err
	}) {
		return
	}
	event := "start"
	if ss, ok := s.tgSettings(); ok && langs.has(tag) { // aks holda eski xabardagi tugma: bu til yopilgan, bot asosiy tilda davom etadi
		if !s.tgRetry(ctx, def.Name, "chat language", func(ctx context.Context) error { return ss.SetSetting(ctx, tgLangKey(def.Name, chat), tag) }) {
			return
		}
	}
	if before != "" { // ilgari tanlagan, u til keyin yopilgan bölsa ham: suhbat boşidan boşlanmaydi
		event = "language"
		lang, _ := s.tgChatLang(ctx, def, langs, chat)
		s.tgReply(ctx, def.Name, chat, s.tgTL(lang, "tg.lang_set", "name", s.tgLangName(lang)), nil)
	}
	s.tgStart(ctx, def, langs, chat, link, from, event)
}

// tgStart - /start dan keyingi birinçi javob. Boğlanmagan çat skriptga faqat register: contact botida yetadi.
func (s *Server) tgStart(ctx context.Context, def *metadata.TelegramBotDef, langs tgLangSet, chat string, link *tgLink, from tgUser, event string) {
	lang, _ := s.tgChatLang(ctx, def, langs, chat)
	switch {
	case link == nil && def.Register != "contact":
		s.tgReply(ctx, def.Name, chat, s.tgTL(lang, "tg.welcome_unlinked"), nil)
	case def.HandlerProcessor == "":
		s.tgReply(ctx, def.Name, chat, s.tgTL(lang, "tg.welcome", "name", link.Name), nil)
	default:
		s.tgRunHandler(ctx, def, chat, link, from, map[string]any{"text": "/start", "event": event})
	}
}

// tgLangFields - skript uçun message.lang, languages va lang_buttons (boşqa oçiq tillar; bitta til bölsa böş).
func (s *Server) tgLangFields(ctx context.Context, def *metadata.TelegramBotDef, chat string, fields map[string]any) string {
	langs := s.tgLangs(ctx, def)
	lang, _ := s.tgChatLang(ctx, def, langs, chat)
	open, buttons := []any{}, []any{}
	for _, tag := range langs.open {
		open = append(open, tag)
		if tag != lang {
			buttons = append(buttons, []any{s.tgLangName(tag), tgLangCallback + tag})
		}
	}
	fields["lang"], fields["languages"], fields["lang_buttons"] = lang, open, buttons
	return lang
}

type tgCommand struct {
	Command     string `json:"command"`
	Description string `json:"description"`
}

// tgSyncCommands - Telegram'ning "Menyu" tugmasida /til. Administrator BotFather'da yozgan boşqa buyruqlar saqlanadi. Sxemadan
// languages olib taşlansa, platforma qöygan /til ham menyudan olinadi (tavsifidan taniladi: öz /til i bölgan botga tegilmaydi).
func (s *Server) tgSyncCommands(ctx context.Context, def *metadata.TelegramBotDef, token string) {
	res, err := s.tgCall(ctx, token, "getMyCommands", map[string]any{})
	var have []tgCommand
	if err != nil || !res.OK || json.Unmarshal(res.Result, &have) != nil {
		slog.Warn("telegram commands", "bot", def.Name, "err", redactToken(fmt.Sprint(err), token))
		return
	}
	langs := s.tgLangs(ctx, def)
	ours := func(c tgCommand) bool {
		return len(def.Languages) > 0 || slices.ContainsFunc(s.languages(), func(l languageJSON) bool { return s.tgTL(l.Tag, "tg.cmd_lang") == c.Description })
	}
	want := slices.DeleteFunc(slices.Clone(have), func(c tgCommand) bool { return c.Command == tgLangCommand && ours(c) })
	if langs.ask() {
		if len(want) == 0 {
			want = append(want, tgCommand{"start", s.tgTL(langs.main, "tg.cmd_start")})
		}
		want = append(want, tgCommand{tgLangCommand, s.tgTL(langs.main, "tg.cmd_lang")})
	}
	if slices.Equal(have, want) {
		return
	}
	if res, err = s.tgCall(ctx, token, "setMyCommands", map[string]any{"commands": want}); err != nil || !res.OK {
		slog.Warn("telegram commands", "bot", def.Name, "err", redactToken(fmt.Sprint(err), token))
	}
}

// tgSetLangs - administrator sozlamasi: oçiq tillar (nil - özgarmaydi) va asosiy til.
func tgSetLangs(def *metadata.TelegramBotDef, cfg *tgBotConfig, open *[]string, main *string) error {
	if open != nil {
		for _, tag := range *open {
			if !slices.Contains(def.Languages, tag) {
				return fmt.Errorf("%q tili %s botida yo'q", tag, def.Name)
			}
		}
		if len(*open) == 0 && len(def.Languages) > 0 {
			return fmt.Errorf("kamida bitta til oçiq turişi kerak")
		}
		cfg.ClosedLangs = nil
		for _, tag := range def.Languages {
			if !slices.Contains(*open, tag) {
				cfg.ClosedLangs = append(cfg.ClosedLangs, tag)
			}
		}
	}
	if main != nil {
		if *main != "" && (!slices.Contains(def.Languages, *main) || slices.Contains(cfg.ClosedLangs, *main)) {
			return fmt.Errorf("asosiy til oçiq tillardan biri bo'lishi kerak")
		}
		cfg.MainLang = *main
	}
	return nil
}
