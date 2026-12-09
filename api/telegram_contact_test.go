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

// 0.34, register: contact - mijoz botda özi bog'lanadi: /start skriptga keladi, "telefonni yuboriş" tugmasi,
// boşqa odamning kontakti bilan bog'lanmaydi, öz raqami bilan - element topiladi yoki yaratiladi va chat bog'lanadi.

var tgContactFS = fstest.MapFS{
	"app.yaml": &fstest.MapFile{Data: []byte(`kind: app
telegram_bots:
  - {name: clients, link: Catalog.Contacts, handler: Processor.ShopBot, register: contact}
`)},
	"catalogs/contacts.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Contacts\nattributes:\n  - {name: title, type: string, length: 100}\n  - {name: phone, type: string, length: 20, optional: true}\n")},
	"processors/shop_bot.yaml": &fstest.MapFile{Data: []byte(`kind: processor
name: ShopBot
script_inline: |
  c := message.contact
  if message.linked {
    reply("Salom " + message.target)
  } else if c != undefined && c.own {
    rows := query.run("SELECT x.id AS id FROM Catalog.Contacts AS x WHERE x.phone = &p", {p: c.phone})
    id := ""
    if len(rows) > 0 {
      id = rows[0].id
    } else {
      id = catalogs.Contacts.add({title: c.first_name, phone: c.phone})
    }
    telegram.link_chat(id)
    reply({text: "Boglandingiz", remove_keyboard: true})
  } else if c != undefined {
    reply("Faqat oz raqamingiz")
  } else {
    reply({text: "Telefon raqamingizni yuboring", contact_button: "Telefonni yuborish"})
  }
`)},
}

func tgContactMsg(chat, owner int64, phone string) map[string]any {
	return map[string]any{"message": map[string]any{"message_id": 2, "chat": map[string]any{"id": chat},
		"from":    map[string]any{"id": chat, "first_name": "Vali"},
		"contact": map[string]any{"phone_number": phone, "first_name": "Vali", "user_id": owner}}}
}

func TestSQLite_TelegramContactRegister(t *testing.T) {
	reg, err := metadata.LoadFS(tgContactFS, ".")
	if err != nil {
		t.Fatal(err)
	}
	fake := newTGFake(t)
	var srv *Server
	ts := testServerSQLiteReg(t, reg, time.Now, func(s *Server) { s.TelegramAPI = fake.srv.URL; srv = s })
	base := ts.URL + "/api/v1"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if resp, got := doJSON(t, http.MethodPut, base+"/telegram/bots/clients", map[string]any{"token": "CLIENTS"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("token: %v", got)
	}
	srv.StartTelegram(ctx)

	// /start bog'lanmagan chatdan - skriptga keladi, telefon tugmasi (request_contact).
	fake.push("CLIENTS", tgMsg(501, "/start"))
	m := fake.waitSent(t, "501", "Telefon raqamingizni")
	if s := fmt.Sprint(m["reply_markup"]); !strings.Contains(s, "request_contact:true") {
		t.Fatalf("telefon tugmasi yo'q: %v", m["reply_markup"])
	}
	// Boşqa odamning kontakti - bog'lanmaydi.
	fake.push("CLIENTS", tgContactMsg(501, 999, "+998 90 111 22 33"))
	fake.waitSent(t, "501", "Faqat oz raqamingiz")
	// Öz raqami - element yaratiladi, chat bog'lanadi, klaviatura yopiladi.
	fake.push("CLIENTS", tgContactMsg(501, 501, "998901112233"))
	m = fake.waitSent(t, "501", "Boglandingiz")
	if s := fmt.Sprint(m["reply_markup"]); !strings.Contains(s, "remove_keyboard:true") {
		t.Fatalf("klaviatura yopilmadi: %v", m["reply_markup"])
	}
	var links []map[string]any
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		_, links = doJSONArray(t, http.MethodGet, base+"/telegram/links?bot=clients", nil)
		if len(links) == 1 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(links) != 1 {
		t.Fatalf("bog'lanish: %v", links)
	}
	_, items := doJSONArray(t, http.MethodGet, base+"/catalogs/Contacts", nil)
	if len(items) != 1 || items[0]["phone"] != "+998901112233" || items[0]["id"] != links[0]["target"] {
		t.Fatalf("element: %v, link: %v", items, links)
	}
	// Bog'langan chat - oddiy xabar.
	fake.push("CLIENTS", tgMsg(501, "salom"))
	fake.waitSent(t, "501", "Salom "+fmt.Sprint(items[0]["id"]))
	// Şu raqamli ikkinçi chat - yangi element yaratilmaydi, mavjudiga bog'lanadi.
	fake.push("CLIENTS", tgContactMsg(502, 502, "+998901112233"))
	fake.waitSent(t, "502", "Boglandingiz")
	if _, items = doJSONArray(t, http.MethodGet, base+"/catalogs/Contacts", nil); len(items) != 1 {
		t.Fatalf("ikkinçi element yaratildi: %v", items)
	}
}
