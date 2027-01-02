package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/internal/llm"
	"github.com/Debetuz/irmoqdev/metadata"
)

// Telegram botlari (2026-12-08): soxta Bot API serveri bilan - token, bog'lash kodi, handler ishlovi (message, reply,
// tugmalar, callback), ovoz -> matn, telegram.send, SI ходимлар boti va tasdiq tugmasi, notify, 403 - bloklangan.

type tgFake struct {
	mu      sync.Mutex
	updates map[string][]map[string]any // token -> navbat
	next    int64
	sent    []map[string]any // sendMessage / sendDocument
	block   map[string]bool  // shu chatlarga 403
	srv     *httptest.Server
	// commands - "Menyu" buyruqlari (getMyCommands / setMyCommands), token böyiça.
	commands map[string][]any
	before   func(method string) // javobdan oldin (test sörovni uşlab turişi uçun)
}

func newTGFake(t *testing.T) *tgFake {
	f := &tgFake{commands: map[string][]any{}, block: map[string]bool{}, updates: map[string][]map[string]any{}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasPrefix(r.URL.Path, "/file/bot") {
			_, _ = w.Write([]byte("OGGDATA"))
			return
		}
		rest := strings.TrimPrefix(r.URL.Path, "/bot")
		token, method, _ := strings.Cut(rest, "/")
		if token != "CLIENTS" && token != "STAFF" {
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"ok":false,"error_code":401,"description":"Unauthorized"}`))
			return
		}
		body := map[string]any{}
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
			_ = r.ParseMultipartForm(1 << 20)
			for k, v := range r.MultipartForm.Value {
				body[k] = v[0]
			}
			if fh := r.MultipartForm.File["document"]; len(fh) > 0 {
				body["document"] = fh[0].Filename
			}
		} else {
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &body)
		}
		ok := func(res any) {
			b, _ := json.Marshal(map[string]any{"ok": true, "result": res})
			_, _ = w.Write(b)
		}
		f.mu.Lock()
		before := f.before
		f.mu.Unlock()
		if before != nil {
			before(method)
		}
		switch method {
		case "getMe":
			ok(map[string]any{"id": 1, "is_bot": true, "username": "irmoq_test_bot"})
		case "getUpdates":
			deadline := time.Now().Add(150 * time.Millisecond)
			for {
				f.mu.Lock()
				// Haqiqiy Telegram kabi: yangilanişlar offset bilan tasdiqlanguniça qayta beriladi (qayta ulanişda yöqolmaydi).
				off, _ := body["offset"].(float64)
				var ups []map[string]any
				for _, u := range f.updates[token] {
					if float64(u["update_id"].(int64)) >= off {
						ups = append(ups, u)
					}
				}
				f.updates[token] = ups
				if len(ups) > 0 {
					f.mu.Unlock()
					ok(ups)
					return
				}
				f.mu.Unlock()
				if time.Now().After(deadline) {
					ok([]any{})
					return
				}
				time.Sleep(20 * time.Millisecond)
			}
		case "getFile":
			ok(map[string]any{"file_id": body["file_id"], "file_path": "voice/1.oga", "file_size": 7})
		case "getMyCommands":
			f.mu.Lock()
			list := append([]any{}, f.commands[token]...)
			f.mu.Unlock()
			ok(list)
		case "setMyCommands":
			f.mu.Lock()
			f.commands[token], _ = body["commands"].([]any)
			f.mu.Unlock()
			ok(true)
		case "answerCallbackQuery":
			ok(true)
		case "sendMessage", "sendDocument":
			chat := fmt.Sprint(body["chat_id"])
			f.mu.Lock()
			blocked := f.block[chat]
			if !blocked {
				body["_method"] = method
				f.sent = append(f.sent, body)
			}
			f.mu.Unlock()
			if blocked {
				w.WriteHeader(403)
				_, _ = w.Write([]byte(`{"ok":false,"error_code":403,"description":"Forbidden: bot was blocked by the user"}`))
				return
			}
			if method == "sendDocument" {
				ok(map[string]any{"message_id": 1, "document": map[string]any{"file_id": "DOC1"}})
				return
			}
			ok(map[string]any{"message_id": 1})
		default:
			ok(true)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *tgFake) push(token string, u map[string]any) {
	f.mu.Lock()
	f.next++
	u["update_id"] = f.next
	f.updates[token] = append(f.updates[token], u)
	f.mu.Unlock()
}

func tgMsg(chat int64, text string) map[string]any {
	return map[string]any{"message": map[string]any{"message_id": 1, "chat": map[string]any{"id": chat}, "from": map[string]any{"id": chat, "first_name": "Ali", "username": "ali"}, "text": text}}
}

func (f *tgFake) waitSent(t *testing.T, chat string, contains string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		f.mu.Lock()
		for _, m := range f.sent {
			if fmt.Sprint(m["chat_id"]) == chat && (strings.Contains(fmt.Sprint(m["text"]), contains) || strings.Contains(fmt.Sprint(m["caption"]), contains)) {
				f.mu.Unlock()
				return m
			}
		}
		f.mu.Unlock()
		time.Sleep(30 * time.Millisecond)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	t.Fatalf("chat %s ga %q yuborilmadi; yuborilganlar: %v", chat, contains, f.sent)
	return nil
}

// tgAI - SI soxtasi: asbobsiz so'rov (ovoz -> matn) - "ovozli matn"; asbobli (chat) - berilgan chaqiruvlar.
type tgAI struct{ scripted *scriptedAI }

func (a *tgAI) Run(ctx context.Context, req llm.Request) (*llm.Result, error) {
	if len(req.Tools) == 0 {
		return &llm.Result{Text: "ovozli matn"}, nil
	}
	return a.scripted.Run(ctx, req)
}

var tgFS = fstest.MapFS{
	"app.yaml": &fstest.MapFile{Data: []byte(`kind: app
telegram_bots:
  - {name: staff, link: users, notify: true}
  - {name: clients, link: Catalog.Contacts, handler: Processor.ClientBot}
`)},
	"catalogs/contacts.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Contacts\nattributes:\n  - {name: title, type: string, length: 100}\n")},
	"processors/client_bot.yaml": &fstest.MapFile{Data: []byte(`kind: processor
name: ClientBot
script_inline: |
  if message.text == "/start" {
    reply("Xush kelibsiz")
  } else if message.callback != "" {
    reply("cb " + message.callback)
  } else {
    reply({text: "Siz: " + message.text + (message.voice_text != "" ? " [ovoz]" : "") + (message.linked ? " [bog'langan]" : ""), buttons: [["Ha", "yes"]]})
  }
`)},
	"processors/remind.yaml": &fstest.MapFile{Data: []byte(`kind: processor
name: Remind
params:
  - {name: contact, type: ref, ref: Catalog.Contacts}
script_inline: |
  telegram.send("clients", params.contact, "Eslatma: tolov muddati")
  log(telegram.link_code("clients", params.contact))
`)},
	"processors/ping.yaml": &fstest.MapFile{Data: []byte("kind: processor\nname: Ping\nscript_inline: |\n  notify(\"*\", \"Salom hammaga\")\n")},
}

func TestSQLite_Telegram(t *testing.T) {
	reg, err := metadata.LoadFS(tgFS, ".")
	if err != nil {
		t.Fatal(err)
	}
	fake := newTGFake(t)
	ai := &tgAI{scripted: &scriptedAI{}}
	var srv *Server
	ts := testServerSQLiteReg(t, reg, time.Now, func(s *Server) {
		s.TelegramAPI = fake.srv.URL
		s.AIClient = func(llm.Config) (llm.Client, error) { return ai, nil }
		srv = s
	})
	base := ts.URL + "/api/v1"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Token: noto'g'ri - rad; to'g'ri - getMe bilan tekshiriladi, ro'yxatda qaytarilmaydi.
	if resp, _ := doJSON(t, http.MethodPut, base+"/telegram/bots/clients", map[string]any{"token": "WRONG"}); resp.StatusCode == http.StatusOK {
		t.Fatal("noto'g'ri token qabul qilindi")
	}
	for b, tok := range map[string]string{"clients": "CLIENTS", "staff": "STAFF"} {
		if resp, got := doJSON(t, http.MethodPut, base+"/telegram/bots/"+b, map[string]any{"token": tok}); resp.StatusCode != http.StatusOK || got["username"] != "irmoq_test_bot" {
			t.Fatalf("token %s: %v", b, got)
		}
	}
	_, bots := doJSON(t, http.MethodGet, base+"/telegram/bots", nil)
	if raw, _ := json.Marshal(bots); strings.Contains(string(raw), "CLIENTS") {
		t.Fatalf("token qaytarildi: %s", raw)
	}
	if resp, b := doJSON(t, http.MethodPut, base+"/ai/settings", map[string]any{"enabled": true, "protocol": "gemini", "model": "g", "api_key": "k"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("ai: %v", b)
	}
	srv.StartTelegram(ctx)

	// Mijoz: bog'lanmagan holda yuborish - eslatma jurnalda; havola getMe nomi bilan.
	_, c := doJSON(t, http.MethodPost, base+"/catalogs/Contacts", map[string]any{"title": "Nur Savdo"})
	contact := c["id"].(string)
	resp, out := doJSON(t, http.MethodPost, base+"/processors/Remind/run", map[string]any{"params": map[string]any{"contact": contact}})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("remind: %v", out)
	}
	logs := fmt.Sprint(out["log"])
	if !strings.Contains(logs, "https://t.me/irmoq_test_bot?start=") || !strings.Contains(logs, "bog'langan chat yo'q") {
		t.Fatalf("remind log: %v", logs)
	}
	url := ""
	for _, l := range out["log"].([]any) {
		if s := l.(string); strings.HasPrefix(s, "https://") {
			url = s
		}
	}
	code := strings.TrimPrefix(url, "https://t.me/irmoq_test_bot?start=")

	// /start <kod> - bog'lanadi, handler /start bilan ishlaydi.
	fake.push("CLIENTS", tgMsg(555, "/start "+code))
	fake.waitSent(t, "555", "Nur Savdo")
	fake.waitSent(t, "555", "Xush kelibsiz")
	// Kod bir martalik.
	fake.push("CLIENTS", tgMsg(556, "/start "+code))
	fake.waitSent(t, "556", "")
	// Endi telegram.send bog'langan chatga yetadi.
	if resp, out := doJSON(t, http.MethodPost, base+"/processors/Remind/run", map[string]any{"params": map[string]any{"contact": contact}}); resp.StatusCode != http.StatusOK {
		t.Fatalf("remind2: %v", out)
	}
	fake.waitSent(t, "555", "Eslatma")
	// Matn -> handler javobi tugma bilan; callback.
	fake.push("CLIENTS", tgMsg(555, "salom"))
	m := fake.waitSent(t, "555", "Siz: salom [bog'langan]")
	if raw, _ := json.Marshal(m["reply_markup"]); !strings.Contains(string(raw), `"callback_data":"yes"`) {
		t.Fatalf("tugma: %v", m)
	}
	fake.push("CLIENTS", map[string]any{"callback_query": map[string]any{"id": "cb1", "from": map[string]any{"id": 555}, "data": "yes", "message": map[string]any{"chat": map[string]any{"id": 555}}}})
	fake.waitSent(t, "555", "cb yes")
	// Ovoz: fayl yuklab olinadi, SI matnga aylantiradi.
	fake.push("CLIENTS", map[string]any{"message": map[string]any{"chat": map[string]any{"id": 555}, "from": map[string]any{"id": 555}, "voice": map[string]any{"file_id": "V1", "mime_type": "audio/ogg", "file_size": 7}}})
	fake.waitSent(t, "555", "Siz: ovozli matn [ovoz]")

	// Bloklangan chat: 403 - bog'lanish "bloklangan", keyingi yuborishda tashlab ketiladi.
	fake.mu.Lock()
	fake.block["555"] = true
	fake.mu.Unlock()
	doJSON(t, http.MethodPost, base+"/processors/Remind/run", map[string]any{"params": map[string]any{"contact": contact}})
	deadline := time.Now().Add(8 * time.Second)
	for {
		_, links := doJSONArray(t, http.MethodGet, base+"/telegram/links?bot=clients", nil)
		if len(links) == 1 && links[0]["blocked"] == true {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("bloklangan belgilanmadi: %v", links)
		}
		time.Sleep(50 * time.Millisecond)
	}
	fake.mu.Lock()
	fake.block["555"] = false
	fake.mu.Unlock()

	// Ходимлар boti (ochiq rejim): o'z chatini bog'lash, SI javobi, tasdiq tugmasi, notify.
	resp, lc := doJSON(t, http.MethodPost, base+"/telegram/me/link-code", map[string]any{"bot": "staff"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("me link-code: %v", lc)
	}
	fake.push("STAFF", tgMsg(900, "/start "+lc["code"].(string)))
	fake.waitSent(t, "900", "")
	ai.scripted.calls = [][2]string{{"create_draft", `{"object": "Catalog.Contacts", "fields": {"title": "Yangi mijoz"}}`}}
	fake.push("STAFF", tgMsg(900, "Yangi mijoz qo'sh"))
	btn := fake.waitSent(t, "900", "Contacts")
	raw, _ := json.Marshal(btn["reply_markup"])
	var mk struct {
		InlineKeyboard [][]struct {
			Data string `json:"callback_data"`
		} `json:"inline_keyboard"`
	}
	_ = json.Unmarshal(raw, &mk)
	if len(mk.InlineKeyboard) != 1 || !strings.HasSuffix(mk.InlineKeyboard[0][0].Data, ":confirm") {
		t.Fatalf("tasdiq tugmasi: %s", raw)
	}
	_, list := doJSONArray(t, http.MethodGet, base+"/catalogs/Contacts", nil)
	if len(list) != 1 {
		t.Fatalf("tasdiqsiz yozildi: %v", list)
	}
	fake.push("STAFF", map[string]any{"callback_query": map[string]any{"id": "cb2", "from": map[string]any{"id": 900}, "data": mk.InlineKeyboard[0][0].Data, "message": map[string]any{"chat": map[string]any{"id": 900}}}})
	fake.waitSent(t, "900", "Contacts")
	deadline = time.Now().Add(8 * time.Second)
	for {
		_, list = doJSONArray(t, http.MethodGet, base+"/catalogs/Contacts", nil)
		if len(list) == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("tasdiqdan keyin yozilmadi: %v", list)
		}
		time.Sleep(50 * time.Millisecond)
	}
	// notify -> notify: true bot.
	if resp, out := doJSON(t, http.MethodPost, base+"/processors/Ping/run", map[string]any{"params": map[string]any{}}); resp.StatusCode != http.StatusOK {
		t.Fatalf("ping: %v", out)
	}
	fake.waitSent(t, "900", "Salom hammaga")
	// Mening bog'lanişlarim (faqat link: users bot) va token tekşiruvi.
	if resp, me := doJSON(t, http.MethodGet, base+"/telegram/me", nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("me: %v", me)
	} else if list := me["bots"].([]any); len(list) != 1 || list[0].(map[string]any)["name"] != "staff" || list[0].(map[string]any)["ready"] != true || len(list[0].(map[string]any)["links"].([]any)) != 1 {
		t.Errorf("me: %v", me)
	}
	if resp, got := doJSON(t, http.MethodPost, base+"/telegram/bots/clients/test", nil); resp.StatusCode != http.StatusOK || got["username"] != "irmoq_test_bot" {
		t.Errorf("bot test: %d %v", resp.StatusCode, got)
	}
	if resp, _ := doJSON(t, http.MethodPost, base+"/telegram/bots/yoq/test", nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("yöq bot: %d", resp.StatusCode)
	}
	// Bog'lanishni o'chirish.
	if resp, _ := doJSON(t, http.MethodDelete, base+"/telegram/links/staff/900", nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("unlink: %d", resp.StatusCode)
	}
}

func TestLoad_TelegramBots(t *testing.T) {
	load := func(app string) error {
		fs := fstest.MapFS{"app.yaml": &fstest.MapFile{Data: []byte(app)}, "processors/p.yaml": &fstest.MapFile{Data: []byte("kind: processor\nname: P\nparams: [{name: x, type: string, length: 5}]\nscript_inline: |\n  log(1)\n")}}
		_, err := metadata.LoadFS(fs, ".")
		return err
	}
	for app, want := range map[string]string{
		"kind: app\ntelegram_bots: [{name: a, link: clients}]\n":                           "link",
		"kind: app\ntelegram_bots: [{name: a, link: Catalog.Yoq, handler: Processor.P}]\n": "ma'lumotnoma yo'q",
		"kind: app\ntelegram_bots: [{name: a, link: users, handler: Processor.P}]\n":       "parametrsiz",
		"kind: app\ntelegram_bots: [{name: a, link: Catalog.X, handler: assistant}]\n":     "assistant faqat",
		"kind: app\ntelegram_bots: [{name: a, link: users}, {name: A, link: users}]\n":     "takrorlanmoqda",
		"kind: app\ntelegram_bots: [{name: a, link: users, register: contact}]\n":          "register: contact faqat",
		"kind: app\ntelegram_bots: [{name: a, link: users, register: phone}]\n":            "faqat contact",
		"kind: app\ntelegram_bots: [{name: a, link: users, languages: [o'zbek]}]\n":        "til belgisi",
		"kind: app\ntelegram_bots: [{name: a, link: users, languages: [ru, ru]}]\n":        "takrorlanmoqda",
	} {
		if err := load(app); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v (%q kutilgan)", app, err, want)
		}
	}
}
