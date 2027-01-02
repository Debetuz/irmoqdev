package businesslogic

import (
	"fmt"
	"strings"

	"github.com/d5/tengo/v2"
)

// Telegram (2026-12-08, IRMOQ 0.29; metadata/telegram.go): ishlov skriptida
//
//	telegram.send("clients", contactId, "Obunangiz 12 yanvarda tugaydi")
//	telegram.send("clients", contactId, {text: "...", buttons: [["Hisob-faktura", "invoice:" + id]], file: f})
//	url := telegram.link_code("clients", contactId)    // bir martalik t.me/<bot>?start=<kod> havola
//
// Bot ishlovchisida (app.yaml telegram_bots handler: Processor.X) yana `message` (kelgan xabar) va
// `reply(matn | {text, buttons, file})` bor. Xabarlar BUFERGA yoziladi: ishlov muvaffaqiyatli tugagach
// chaqiruvchi (api) ularni bog'langan chatlarga outbox navbati orqali yuboradi (qayta urinish, tartib); xato
// bo'lsa hech narsa ketmaydi. `to` - ma'lumotnoma elementi id'si (link: Catalog.X), foydalanuvchi nomi
// (link: users) yoki aniq chat ("chat:<id>").

// TelegramButton — inline tugma: Data - bot ishlovchisiga `message.callback` bo'lib qaytadi (64 baytgacha).
type TelegramButton struct {
	Text string `json:"text"`
	Data string `json:"data"`
	// TextLangs - til -> matn (telegram_lang.go); yuborişdan oldin In() bitta matnni qoldiradi.
	TextLangs map[string]string `json:"text_langs,omitempty"`
}

// TelegramSend — yuboriladigan xabar.
type TelegramSend struct {
	Bot     string             `json:"bot"`
	To      string             `json:"to"`
	Text    string             `json:"text"`
	Buttons [][]TelegramButton `json:"buttons,omitempty"`
	File    *AIFile            `json:"-"`
	// ContactButton — "telefonni yuboriş" tugmasi matni (0.34; Telegram klaviaturasi, request_contact).
	ContactButton string `json:"contact_button,omitempty"`
	// RemoveKeyboard — oldingi klaviaturani (contact_button) yopiş.
	RemoveKeyboard bool `json:"remove_keyboard,omitempty"`
	// TextLangs, ContactLangs - til -> matn; Lang - çat tili örniga şu xabar uçun til (oçiq bölmasa hisobga olinmaydi).
	TextLangs    map[string]string `json:"-"`
	ContactLangs map[string]string `json:"-"`
	Lang         string            `json:"-"`
}

// TelegramLinker — bog'lash kodi (api amalga oshiradi).
type TelegramLinker interface {
	LinkCode(bot, target string) (string, error)
}

const telegramMaxSends = 1000

// TelegramTextMax - bitta xabar matni, belgida (Telegram çegarasi 4096).
const TelegramTextMax = 4000

func parseTelegramPayload(o tengo.Object) (TelegramSend, error) {
	var t TelegramSend
	if s, ok := o.(*tengo.String); ok {
		t.Text = s.Value
		return t, nil
	}
	var m map[string]tengo.Object
	switch x := o.(type) {
	case *tengo.Map:
		m = x.Value
	case *tengo.ImmutableMap:
		m = x.Value
	default:
		return t, fmt.Errorf("xabar matn yoki {text, buttons, file, contact_button, remove_keyboard} bo'lishi kerak")
	}
	var err error
	for k, v := range m {
		switch k {
		case "text":
			if t.Text, t.TextLangs, err = langText(v); err != nil {
				return t, fmt.Errorf("text: %w", err)
			}
		case "lang":
			t.Lang, _ = tengo.ToString(v)
		case "buttons":
			rows, ok := v.(*tengo.Array)
			if !ok {
				return t, fmt.Errorf("buttons - qatorlar ro'yxati: [[\"matn\", \"ma'lumot\"], ...]")
			}
			for _, r := range rows.Value {
				row, ok := r.(*tengo.Array)
				if !ok || len(row.Value) == 0 {
					return t, fmt.Errorf("buttons qatori - [\"matn\", \"ma'lumot\"] yoki shunday juftlar ro'yxati")
				}
				var line []TelegramButton
				// [\"matn\", \"ma'lumot\"] - bitta tugmali qator; [[..],[..]] - bir nechta tugma.
				if _, nested := row.Value[0].(*tengo.Array); !nested {
					row = &tengo.Array{Value: []tengo.Object{row}}
				}
				for _, b := range row.Value {
					pair, ok := b.(*tengo.Array)
					if !ok || len(pair.Value) != 2 {
						return t, fmt.Errorf("tugma - [\"matn\", \"ma'lumot\"]")
					}
					txt, langs, err := langText(pair.Value[0])
					if err != nil {
						return t, fmt.Errorf("tugma: %w", err)
					}
					data, _ := tengo.ToString(pair.Value[1])
					if txt == "" || data == "" || len(data) > 64 {
						return t, fmt.Errorf("tugma matni bo'sh emas, ma'lumoti 1..64 bayt bo'lishi kerak")
					}
					line = append(line, TelegramButton{Text: txt, Data: data, TextLangs: langs})
				}
				t.Buttons = append(t.Buttons, line)
			}
		case "file":
			f, err := aiFile(v)
			if err != nil {
				return t, err
			}
			t.File = &f
		case "contact_button":
			if t.ContactButton, t.ContactLangs, err = langText(v); err != nil {
				return t, fmt.Errorf("contact_button: %w", err)
			}
			if strings.TrimSpace(t.ContactButton) == "" {
				return t, fmt.Errorf("contact_button - tugma matni (bo'ş emas)")
			}
		case "remove_keyboard":
			t.RemoveKeyboard = !v.IsFalsy()
		default:
			return t, fmt.Errorf("noma'lum kalit %q (text, buttons, file, contact_button, remove_keyboard, lang)", k)
		}
	}
	if strings.TrimSpace(t.Text) == "" && t.File == nil {
		return t, fmt.Errorf("xabar bo'sh")
	}
	if t.ContactButton != "" && (len(t.Buttons) > 0 || t.RemoveKeyboard) {
		return t, fmt.Errorf("contact_button bilan buttons yoki remove_keyboard birga bo'lmaydi (Telegram bitta klaviatura oladi)")
	}
	if len([]rune(t.Text)) > TelegramTextMax {
		return t, fmt.Errorf("xabar %d belgidan uzun", TelegramTextMax)
	}
	for l, s := range t.TextLangs {
		if len([]rune(s)) > TelegramTextMax {
			return t, fmt.Errorf("xabar %d belgidan uzun (%s)", TelegramTextMax, l)
		}
	}
	return t, nil
}

func newTelegramGlobal(list *[]TelegramSend, linker TelegramLinker, casts *[]TelegramBroadcast, bot *BotMessage) *tengo.ImmutableMap {
	return &tengo.ImmutableMap{Value: map[string]tengo.Object{
		// link_chat(element) - 0.34, register: contact boti: shu chatni ma'lumotnoma elementiga bog'laş. Faqat mijoz shu
		// xabarda ÖZ telefonini yuborganda (message.contact.own); bog'laş ishlov muvaffaqiyatli tugagach bajariladi.
		"link_chat": &tengo.UserFunction{Name: "link_chat", Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("telegram.link_chat(element) 1 argument talab qiladi")
			}
			id, _ := tengo.ToString(args[0])
			if strings.TrimSpace(id) == "" {
				return nil, fmt.Errorf("telegram.link_chat: element id bo'ş")
			}
			if bot == nil || !bot.CanLink {
				return nil, fmt.Errorf("telegram.link_chat: faqat register: contact botida, mijoz öz telefonini yuborganda (message.contact.own)")
			}
			bot.LinkTo = id
			return tengo.UndefinedValue, nil
		}},
		"broadcast": newBroadcastFunction(casts),
		"send": &tengo.UserFunction{Name: "send", Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 3 {
				return nil, fmt.Errorf("telegram.send(bot, to, xabar) 3 argument talab qiladi")
			}
			bot, ok1 := tengo.ToString(args[0])
			to, ok2 := tengo.ToString(args[1])
			if !ok1 || !ok2 || bot == "" || to == "" {
				return nil, fmt.Errorf("telegram.send: bot va to bo'sh bo'lmagan matn bo'lishi kerak")
			}
			t, err := parseTelegramPayload(args[2])
			if err != nil {
				return nil, fmt.Errorf("telegram.send: %w", err)
			}
			if len(*list) >= telegramMaxSends {
				return nil, fmt.Errorf("telegram.send: bitta ishlovda %d tadan ortiq xabar", telegramMaxSends)
			}
			t.Bot, t.To = bot, to
			*list = append(*list, t)
			return tengo.UndefinedValue, nil
		}},
		"link_code": &tengo.UserFunction{Name: "link_code", Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 2 {
				return nil, fmt.Errorf("telegram.link_code(bot, element) 2 argument talab qiladi")
			}
			bot, _ := tengo.ToString(args[0])
			target, _ := tengo.ToString(args[1])
			if linker == nil {
				return nil, fmt.Errorf("telegram.link_code: bu kontekstda mavjud emas")
			}
			url, err := linker.LinkCode(bot, target)
			if err != nil {
				return nil, fmt.Errorf("telegram.link_code: %w", err)
			}
			return &tengo.String{Value: url}, nil
		}},
	}}
}

func newReplyFunction(list *[]TelegramSend, bot, chat string) *tengo.UserFunction {
	return &tengo.UserFunction{Name: "reply", Value: func(args ...tengo.Object) (tengo.Object, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("reply(xabar) 1 argument talab qiladi")
		}
		t, err := parseTelegramPayload(args[0])
		if err != nil {
			return nil, fmt.Errorf("reply: %w", err)
		}
		if len(*list) >= telegramMaxSends {
			return nil, fmt.Errorf("reply: xabarlar juda ko'p")
		}
		t.Bot, t.To = bot, "chat:"+chat
		*list = append(*list, t)
		return tengo.UndefinedValue, nil
	}}
}

// BotMessage — bot ishlovchisiga kelgan xabar (`message` global'i).
type BotMessage struct {
	Bot    string
	ChatID string
	// Fields — skriptga beriladigan qiymat: {chat_id, text, voice_text, callback, from: {id, name, username, language},
	// linked (bool), target (ma'lumotnoma elementi id'si yoki undefined), file: {name, mime, size, bytes} | undefined,
	// event ("start" | "linked" | "language" | undefined), lang, languages, lang_buttons (O124), contact: {phone, first_name, last_name, own} | undefined}.
	Fields map[string]interface{}
	// CanLink — shu xabarda mijoz öz telefonini yuborgan va bot register: contact (telegram.link_chat ruxsati).
	CanLink bool
	// LinkTo — skript telegram.link_chat(id) bilan tanlagan element (api ishlovdan keyin bog'laydi).
	LinkTo string
}
