package metadata

import (
	"slices"
	"strconv"
	"strings"
)

// Telegram botlari (2026-12-08, IRMOQ 0.29). `kind: app` da:
//
//	telegram_bots:
//	  - name: staff                     # ходимлар: Telegram chati IRMOQ foydalanuvchisiga bog'lanadi, uning roli amal qiladi
//	    link: users
//	    handler: assistant              # xabar SI yordamchiga (asboblar, tasdiq tugmalari)
//	    notify: true                    # notify(...) xabarlari bog'langan foydalanuvchilarga Telegram'ga ham ketadi
//	  - name: clients                   # mijozlar: chat ma'lumotnoma elementiga (kontakt) bog'lanadi
//	    link: Catalog.ClientContacts
//	    handler: Processor.ClientBot    # xabarni konfiguratsiya skripti qayta ishlaydi (message, reply)
//	    register: contact               # 0.34: mijoz özi bog'lanadi - "telefonni yuboriş" tugmasi (reply contact_button),
//	                                    # Telegram yuborgan ÖZ raqami (message.contact.own) bilan skript elementni topadi yoki
//	                                    # yaratadi va telegram.link_chat(id) çaqiradi; /start ham skriptga keladi
//	    languages: [uz-Cyrl, ru]        # O124: platforma /start da tilni söraydi va saqlaydi, administrator keraksizini yopadi
//
// Sxema faqat botning NOMINI va vazifasini e'lon qiladi; token administrator sozlamasida (bazada). Chatni
// bog'lash - bir martalik kod (`/start <kod>`), kodni IRMOQ beradi (foydalanuvchi o'zi uchun yoki skript
// `telegram.link_code(bot, element)`).

// TelegramBotDef — bitta bot.
type TelegramBotDef struct {
	Name     string
	Synonyms LocalizedString
	// Link — "users" yoki "Catalog.<Nom>".
	Link string
	// LinkCatalog — Link "Catalog.X" bo'lsa ma'lumotnoma nomi.
	LinkCatalog string
	// Handler — "assistant" (faqat link: users) yoki "Processor.<Nom>".
	Handler string
	// HandlerProcessor — Handler "Processor.X" bo'lsa ishlov nomi.
	HandlerProcessor string
	Notify           bool
	// Register — "contact" (0.34): bog'lanmagan mijoz telefon raqami orqali özi bog'lanadi (link: Catalog.X va
	// handler: Processor.X bilan); "" - faqat bir martalik kod.
	Register string
	// Languages - bot skripti yoza oladigan tillar (O124), birinçisi asosiy; böş - til tanlanmaydi (bot dastur tilida).
	Languages []string
}

type rawTelegramBot struct {
	Name     string            `yaml:"name"`
	Synonyms map[string]string `yaml:"synonyms"`
	Link     string            `yaml:"link"`
	Handler  string            `yaml:"handler"`
	Notify   bool              `yaml:"notify"`
	Register string            `yaml:"register"`

	Languages []string `yaml:"languages"`
}

func parseTelegramBots(el errorList, raw []rawTelegramBot) []TelegramBotDef {
	var out []TelegramBotDef
	seen := map[string]bool{}
	for i, r := range raw {
		name := strings.TrimSpace(r.Name)
		path := "telegram_bots[" + strconv.Itoa(i) + "]"
		if !oneCSourceNameRe.MatchString(name) {
			el.addf(path+".name", "App: telegram_bots[%d].name %q - lotin harf bilan boshlanadigan identifikator bo'lishi kerak (masalan staff)", i, r.Name)
			continue
		}
		if seen[strings.ToLower(name)] {
			el.addf(path+".name", "App: telegram_bots: %q nomi takrorlanmoqda", name)
			continue
		}
		seen[strings.ToLower(name)] = true
		b := TelegramBotDef{Name: name, Synonyms: parseSynonyms(el, path+".synonyms", "App", r.Synonyms), Link: strings.TrimSpace(r.Link),
			Handler: strings.TrimSpace(r.Handler), Notify: r.Notify, Register: strings.TrimSpace(r.Register)}
		switch {
		case b.Link == "users":
		case strings.HasPrefix(b.Link, "Catalog."):
			b.LinkCatalog = strings.TrimPrefix(b.Link, "Catalog.")
		default:
			el.addf(path+".link", "App: telegram_bots.%s: link %q - users yoki Catalog.<Nom>", name, r.Link)
		}
		switch {
		case b.Handler == "" && b.Link == "users":
			b.Handler = "assistant"
		case b.Handler == "assistant":
			if b.Link != "users" {
				el.addf(path+".handler", "App: telegram_bots.%s: handler: assistant faqat link: users bilan (SI foydalanuvchi huquqi bilan ishlaydi)", name)
			}
		case strings.HasPrefix(b.Handler, "Processor."):
			b.HandlerProcessor = strings.TrimPrefix(b.Handler, "Processor.")
		default:
			el.addf(path+".handler", "App: telegram_bots.%s: handler %q - assistant yoki Processor.<Nom>", name, r.Handler)
		}
		switch {
		case b.Register == "":
		case b.Register != "contact":
			el.addf(path+".register", "App: telegram_bots.%s: register %q - faqat contact", name, r.Register)
		case b.LinkCatalog == "" || b.HandlerProcessor == "":
			el.addf(path+".register", "App: telegram_bots.%s: register: contact faqat link: Catalog.<Nom> va handler: Processor.<Nom> bilan", name)
		}
		for _, l := range r.Languages {
			l = strings.TrimSpace(l)
			switch {
			case !synonymLangRe.MatchString(l):
				el.addf(path+".languages", "App: telegram_bots.%s: languages - til belgisi noto'g'ri: %q (masalan uz-Cyrl, uz-Latn, ru, en)", name, l)
			case slices.Contains(b.Languages, l):
				el.addf(path+".languages", "App: telegram_bots.%s: languages - %q takrorlanmoqda", name, l)
			default:
				b.Languages = append(b.Languages, l)
			}
		}
		if b.Notify && b.Link != "users" {
			el.addf(path+".notify", "App: telegram_bots.%s: notify faqat link: users bilan", name)
		}
		out = append(out, b)
	}
	return out
}

// linkTelegramBots — havola qilingan ma'lumotnoma va ishlov mavjudligi; ishlov parametrsiz bo'lishi kerak.
func linkTelegramBots(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	if reg.App == nil {
		return
	}
	fel := el.withFile(fileOf["App.app"])
	for _, b := range reg.App.TelegramBots {
		if b.LinkCatalog != "" {
			if _, ok := reg.Catalog(b.LinkCatalog); !ok {
				fel.addf("telegram_bots", "App: telegram_bots.%s: link %q - bunday ma'lumotnoma yo'q", b.Name, b.Link)
			}
		}
		if b.HandlerProcessor != "" {
			p, ok := reg.Processor(b.HandlerProcessor)
			switch {
			case !ok:
				fel.addf("telegram_bots", "App: telegram_bots.%s: handler %q - bunday ishlov yo'q", b.Name, b.Handler)
			case len(p.Params) > 0 || len(p.Result) > 0 || p.Background:
				fel.addf("telegram_bots", "App: telegram_bots.%s: handler ishlovi parametrsiz, natija jadvalisiz va fonsiz bo'lishi kerak (xabar `message` orqali keladi)", b.Name)
			}
		}
	}
}

// TelegramBot — e'lon qilingan bot (katta-kichik harfga sezgir emas); yo'q bo'lsa nil.
func (r *SchemaRegistry) TelegramBot(name string) *TelegramBotDef {
	if r == nil || r.App == nil {
		return nil
	}
	for i := range r.App.TelegramBots {
		if strings.EqualFold(r.App.TelegramBots[i].Name, name) {
			return &r.App.TelegramBots[i]
		}
	}
	return nil
}

// BotOfHandler — shu işlov qaysi Telegram botining ishlovçisi (handler: Processor.X); yo'q bo'lsa nil. Bunday işlov
// menyuda körsatilmaydi va qöl bilan işga tuşirilmaydi: `message` faqat bot xabari kelganda bor (0.35.1).
func (r *SchemaRegistry) BotOfHandler(processor string) *TelegramBotDef {
	for i, b := range r.TelegramBots() {
		if b.HandlerProcessor != "" && strings.EqualFold(b.HandlerProcessor, processor) {
			return &r.App.TelegramBots[i]
		}
	}
	return nil
}

// TelegramBots — e'lon qilingan barcha botlar.
func (r *SchemaRegistry) TelegramBots() []TelegramBotDef {
	if r == nil || r.App == nil {
		return nil
	}
	return r.App.TelegramBots
}
