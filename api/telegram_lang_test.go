package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// O124: bot tillari - /start da tanlaş, /til va tugma bilan almaştiriş, telefonsiz çatda saqlaniş, xabar va ommaviy yuborişning
// mijoz tilida ketişi, administrator yopgan til.

var tgLangFS = fstest.MapFS{
	"app.yaml": &fstest.MapFile{Data: []byte(`kind: app
telegram_bots:
  - {name: clients, link: Catalog.Contacts, handler: Processor.ShopBot, register: contact, languages: [uz-Cyrl, ru]}
  - {name: staff, link: Catalog.Contacts, handler: Processor.PlainBot, register: contact}
`)},
	"catalogs/contacts.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Contacts\nattributes:\n  - {name: title, type: string, length: 100}\n")},
	"processors/shop_bot.yaml": &fstest.MapFile{Data: []byte(`kind: processor
name: ShopBot
script_inline: |
  if message.contact != undefined {
    telegram.link_chat(catalogs.Contacts.add({title: message.contact.first_name}))
  }
  e := "-"
  if message.event != undefined { e = message.event }
  if message.text == "xato" { x := 1 / 0 }
  b := [[{"uz-Cyrl": "Нарх", ru: "Цена"}, "price"]]
  for l in message.lang_buttons { b = append(b, l) }
  reply({text: {"uz-Cyrl": "Салом ", ru: "Привет "}[message.lang] + e + " " + message.text + " " + string(len(message.languages)), buttons: b})
  if message.text == "boshqa til" { reply({text: {"uz-Cyrl": "гап", ru: "речь"}, lang: "ru"}) }
`)},
	"processors/plain_bot.yaml": &fstest.MapFile{Data: []byte(`kind: processor
name: PlainBot
script_inline: |
  reply("oddiy " + message.text + message.callback + " " + string(len(message.lang_buttons)))
`)},
	"processors/remind.yaml": &fstest.MapFile{Data: []byte(`kind: processor
name: Remind
script_inline: |
  for c in query.run("SELECT x.id AS id FROM Catalog.Contacts AS x", {}) {
    telegram.send("clients", c.id, {text: {"uz-Cyrl": "Эслатма", ru: "Напоминание"}})
    telegram.send("clients", c.id, {text: {ru: "yopiq-send", tr: "oçiq-send"}})
  }
  telegram.broadcast("clients", {to: "all", text: {"uz-Cyrl": "Чегирма", ru: "Скидка"}, buttons: [[{"uz-Cyrl": "Кўриш", ru: "Смотреть"}, "s"]]})
  telegram.broadcast("clients", {to: "all", text: {ru: "yopiq-hammaga", tr: "oçiq-hammaga"}})
`)},
}

// count - şu çatga ketgan, matni mos xabarlar soni.
func (f *tgFake) count(chat, contains string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, m := range f.sent {
		if fmt.Sprint(m["chat_id"]) == chat && strings.Contains(fmt.Sprint(m["text"]), contains) {
			n++
		}
	}
	return n
}

func (f *tgFake) reset() {
	f.mu.Lock()
	f.sent = nil
	f.mu.Unlock()
}

func TestSQLite_TelegramLanguages(t *testing.T) {
	reg, err := metadata.LoadFS(tgLangFS, ".")
	if err != nil {
		t.Fatal(err)
	}
	fake := newTGFake(t)
	fake.commands["CLIENTS"] = []any{map[string]any{"command": "aksiya", "description": "Aksiyalar"}}
	var srv *Server
	ts := testServerSQLiteReg(t, reg, time.Now, func(s *Server) { s.TelegramAPI = fake.srv.URL; srv = s })
	base := ts.URL + "/api/v1"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	put := func(bot string, body map[string]any, want int) {
		t.Helper()
		if resp, got := doJSON(t, http.MethodPut, base+"/telegram/bots/"+bot, body); resp.StatusCode != want {
			t.Fatalf("%s %v: %d %v", bot, body, resp.StatusCode, got)
		}
	}
	put("clients", map[string]any{"token": "CLIENTS"}, 200)
	put("staff", map[string]any{"token": "STAFF"}, 200)
	srv.StartTelegram(ctx)
	commands := func() string {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		return fmt.Sprint(fake.commands["CLIENTS"])
	}
	waitCmd := func(ok func(string) bool) {
		t.Helper()
		for end := time.Now().Add(8 * time.Second); !ok(commands()); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("buyruqlar: %s", commands())
			}
		}
	}
	// "Menyu"da /til, administratorning öz buyrug'i saqlanadi.
	waitCmd(func(s string) bool { return strings.Contains(s, "command:til") && strings.Contains(s, "aksiya") })

	// Telegram ilovasi rusça: baribir til söraladi, skript hali işlamaydi. /start siz yozilgan birinçi xabar ham şunday.
	start := tgMsg(701, "/start")
	start["message"].(map[string]any)["from"].(map[string]any)["language_code"] = "ru"
	fake.push("CLIENTS", start)
	m := fake.waitSent(t, "701", "Тилни танланг\nВыберите язык")
	if s := fmt.Sprint(m["reply_markup"]); !strings.Contains(s, "lang:uz-Cyrl") || !strings.Contains(s, "lang:ru") || !strings.Contains(s, "Ўзбекча") {
		t.Fatalf("til tugmalari: %s", s)
	}
	fake.push("CLIENTS", tgMsg(702, "narx?"))
	fake.waitSent(t, "702", "Тилни танланг")
	if fake.count("701", "Салом")+fake.count("701", "Привет")+fake.count("702", "Салом") != 0 {
		t.Fatal("til tanlanmasdan skript işladi")
	}
	// Tanlangan til skriptda, tugmalarda va platforma xabarlarida; telefonsiz çatda ham saqlanadi.
	fake.push("CLIENTS", tgCallback(701, "lang:ru"))
	m = fake.waitSent(t, "701", "Привет start /start 2")
	if s := fmt.Sprint(m["reply_markup"]); !strings.Contains(s, "Цена") || !strings.Contains(s, "lang:uz-Cyrl") || strings.Contains(s, "lang:ru") {
		t.Fatalf("menyu: %s", s)
	}
	fake.push("CLIENTS", tgMsg(701, "salom"))
	fake.waitSent(t, "701", "Привет - salom")
	fake.push("CLIENTS", tgMsg(701, "xato"))
	fake.waitSent(t, "701", "Не удалось обработать")
	// Almaştiriş: /til, keyin tugma.
	fake.reset()
	fake.push("CLIENTS", tgMsg(701, "/til"))
	fake.waitSent(t, "701", "Тилни танланг")
	fake.push("CLIENTS", tgCallback(701, "lang:uz-Cyrl"))
	fake.waitSent(t, "701", "Тил: Ўзбекча")
	fake.waitSent(t, "701", "Салом language /start")
	// Bitta xabar boşqa tilda (mijoz rusça gapirdi), çat tili özgarmaydi.
	fake.push("CLIENTS", tgMsg(701, "boshqa til"))
	fake.waitSent(t, "701", "речь")
	fake.waitSent(t, "701", "Салом - boshqa til")

	// Ikki mijoz, ikki til: telegram.send va broadcast har kimga öz tilida.
	fake.push("CLIENTS", tgContactMsg(701, 701, "998901112233"))
	fake.waitSent(t, "701", "Салом -  2")
	fake.push("CLIENTS", tgCallback(702, "lang:ru"))
	fake.waitSent(t, "702", "Привет start")
	fake.push("CLIENTS", tgContactMsg(702, 702, "998901112244"))
	fake.waitSent(t, "702", "Привет -  2")
	waitLinks := func() {
		t.Helper()
		for end := time.Now().Add(8 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			if _, l := doJSONArray(t, http.MethodGet, base+"/telegram/links?bot=clients", nil); len(l) == 2 {
				return
			}
			if time.Now().After(end) {
				t.Fatal("çatlar boğlanmadi")
			}
		}
	}
	waitLinks()
	remind := func() {
		t.Helper()
		if resp, out := doJSON(t, http.MethodPost, base+"/processors/Remind/run", map[string]any{"params": map[string]any{}}); resp.StatusCode != 200 {
			t.Fatalf("remind: %v", out)
		}
	}
	remind()
	fake.waitSent(t, "701", "Эслатма")
	fake.waitSent(t, "702", "Напоминание")
	fake.waitSent(t, "701", "Чегирма")
	if s := fmt.Sprint(fake.waitSent(t, "702", "Скидка")["reply_markup"]); !strings.Contains(s, "Смотреть") {
		t.Fatalf("ommaviy xabar tugmasi: %s", s)
	}

	// Skriptsiz yuboriş («Рассылки» sahifasi, O228): matn til böyiça, har kimga öz tilida.
	post := func(bot string, text any, want int) map[string]any {
		t.Helper()
		resp, out := doJSON(t, http.MethodPost, base+"/telegram/broadcasts", map[string]any{"bot": bot, "text": text, "kind": "service", "to": "all"})
		if resp.StatusCode != want {
			t.Fatalf("yuboriş %v: %d %v", text, resp.StatusCode, out)
		}
		return out
	}
	if rec := post("clients", map[string]any{"uz-Cyrl": " Эълон ", "ru": "Объявление"}, 201); rec["text"] != "Эълон" {
		t.Errorf("röyxatda asosiy tildagi matn emas: %v", rec["text"])
	}
	fake.waitSent(t, "701", "Эълон")
	fake.waitSent(t, "702", "Объявление")
	post("clients", map[string]any{"uz-Cyrl": "Фақат кирилл"}, 201)
	fake.waitSent(t, "702", "Фақат кирилл")
	long := strings.Repeat("ш", 4001)
	for _, text := range []any{map[string]any{}, map[string]any{"ru": "  "}, map[string]any{"en": "Sale"}, map[string]any{"ru": long}, long, map[string]any{"ru": 5}, 5, nil} {
		post("clients", text, 400)
	}
	post("staff", map[string]any{"ru": "Речь"}, 400) // botda til eʼlon qilinmagan

	// Sozlama: notöğri qiymatlar rad etiladi.
	put("clients", map[string]any{"languages": []string{}}, 400)
	put("clients", map[string]any{"languages": []string{"en"}}, 400)
	put("clients", map[string]any{"languages": []string{"uz-Cyrl"}, "main_lang": "ru"}, 400)
	// Asosiy til rusça: hali tanlamagan, lekin boğlangan yoki kontakt yuborgan mijoz rusça javob oladi.
	put("clients", map[string]any{"main_lang": "ru"}, 200)
	fake.push("CLIENTS", tgContactMsg(703, 703, "998901112255"))
	fake.waitSent(t, "703", "Привет")
	// Rusça yopildi: söralmaydi, tugma yöq, rusça tanlagan mijoz asosiy tilda, eski tugma tilni qaytarmaydi, /til menyudan çiqadi.
	put("clients", map[string]any{"languages": []string{"uz-Cyrl"}, "main_lang": "uz-Cyrl"}, 200)
	waitCmd(func(s string) bool { return !strings.Contains(s, "command:til") && strings.Contains(s, "aksiya") })
	fake.reset()
	fake.push("CLIENTS", tgMsg(704, "/start"))
	m = fake.waitSent(t, "704", "Салом start /start 1")
	if s := fmt.Sprint(m["reply_markup"]); strings.Contains(s, "lang:") {
		t.Fatalf("bitta tilda til tugmasi: %s", s)
	}
	fake.push("CLIENTS", tgCallback(702, "lang:ru"))
	fake.waitSent(t, "702", "Салом")
	fake.push("CLIENTS", tgMsg(702, "boshqa til"))
	fake.waitSent(t, "702", "гап")
	remind()
	fake.waitSent(t, "702", "Чегирма")
	fake.waitSent(t, "702", "oçiq-send") // matn asosiy tilda yöq: yopilgani emas, qolgani (O206)
	fake.waitSent(t, "702", "oçiq-hammaga")
	if fake.count("704", "Тилни танланг") != 0 || fake.count("702", "Скидка")+fake.count("702", "речь")+fake.count("702", "yopiq") != 0 {
		t.Fatal("yopilgan til işlatildi")
	}
	_, got := doJSON(t, http.MethodGet, base+"/telegram/bots", nil)
	b := got["bots"].([]any)[0].(map[string]any)
	if s := fmt.Sprint(b["languages"]); b["main_lang"] != "uz-Cyrl" || !strings.Contains(s, "open:false tag:ru") && !strings.Contains(s, "name:Русский open:false") {
		t.Fatalf("sozlama: %v", b)
	}
	// Qayta oçilsa mijozning eski tanlovi tiklanadi.
	put("clients", map[string]any{"languages": []string{"ru", "uz-Cyrl"}}, 200)
	fake.push("CLIENTS", tgMsg(702, "yana"))
	fake.waitSent(t, "702", "Привет - yana")

	// languages yöq bot: avvalgidek, "lang:" tugmasi va /til skriptga boradi.
	fake.push("STAFF", tgMsg(801, "/start"))
	fake.waitSent(t, "801", "oddiy /start 0")
	fake.push("STAFF", tgCallback(801, "lang:ru"))
	fake.waitSent(t, "801", "oddiy lang:ru 0")
	fake.push("STAFF", tgMsg(801, "/til"))
	fake.waitSent(t, "801", "oddiy /til 0")
}
