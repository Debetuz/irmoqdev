package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Bot tillari, 0.70.0 ning Codex tekşiruvi T1, T3-T5, T7 (O227).

func tgLangReg(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(tgLangFS, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

// T1: navbatdagi xabar yuborilayotgan paytdagi tilda ketadi - mijoz tilni almaştirgan yoki administrator uni yopgan bölsa ham.
func TestTelegram_LangAtDelivery(t *testing.T) {
	fake := newTGFake(t)
	var srv *Server
	ts := testServerSQLiteReg(t, tgLangReg(t), time.Now, func(s *Server) { s.TelegramAPI = fake.srv.URL; srv = s })
	ctx := context.Background()
	bots := ts.URL + "/api/v1/telegram/bots/clients"
	put := func(body map[string]any) {
		t.Helper()
		if resp, got := doJSON(t, http.MethodPut, bots, body); resp.StatusCode != 200 {
			t.Fatalf("%v: %v", body, got)
		}
	}
	put(map[string]any{"token": "CLIENTS"})
	_, c := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Contacts", map[string]any{"title": "Nur"})
	id := c["id"].(string)
	if err := srv.tgLinkPut(ctx, &tgLink{Bot: "clients", Chat: "901", Target: id, LinkedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	choose := func(tag string) {
		t.Helper()
		if err := srv.Store.(storage.SettingsStore).SetSetting(ctx, tgLangKey("clients", "901"), tag); err != nil {
			t.Fatal(err)
		}
	}
	choose("ru")
	text := map[string]string{"uz-Cyrl": "Чегирма", "ru": "Скидка"}
	msg := businesslogic.TelegramSend{Bot: "clients", To: id, Text: "Скидка", TextLangs: text,
		Buttons: [][]businesslogic.TelegramButton{{{Text: "Смотреть", Data: "s", TextLangs: map[string]string{"uz-Cyrl": "Кўриш", "ru": "Смотреть"}}, {Text: "1", Data: "one"}}}}
	plan, _, _, err := srv.tgBroadcastPlan(ctx, businesslogic.TelegramBroadcast{Bot: "clients", All: true, Message: msg, At: time.Now().Add(24 * time.Hour)}, "")
	if err != nil || len(plan) != 1 {
		t.Fatalf("reja: %v %v", plan, err)
	}
	direct, _, err := srv.tgOutbox(ctx, []businesslogic.TelegramSend{msg}, "processor", "x")
	if err != nil || len(direct) != 1 {
		t.Fatalf("xabar: %v %v", direct, err)
	}
	one := msg
	one.Lang = "ru" // şu xabarning özi rusça söralgan: çat tilidan ustun
	forced, _, err := srv.tgOutbox(ctx, []businesslogic.TelegramSend{one}, "processor", "x")
	if err != nil {
		t.Fatal(err)
	}
	send := func(what string, m storage.OutboxMessage, want, button string) {
		t.Helper()
		fake.reset()
		if res := srv.tgSend(ctx, m); res.Status != storage.OutboxSent {
			t.Fatalf("%s: %+v", what, res)
		}
		fake.mu.Lock()
		defer fake.mu.Unlock()
		if got := fmt.Sprint(fake.sent[0]["text"]); got != want || !strings.Contains(fmt.Sprint(fake.sent[0]["reply_markup"]), button) ||
			!strings.Contains(fmt.Sprint(fake.sent[0]["reply_markup"]), "one") {
			t.Errorf("%s: %v, kutilgan %q va %q", what, fake.sent[0], want, button)
		}
	}
	send("rusça", plan[0], "Скидка", "Смотреть")
	choose("uz-Cyrl")
	send("mijoz almaştirdi: ommaviy", plan[0], "Чегирма", "Кўриш")
	send("mijoz almaştirdi: telegram.send", direct[0], "Чегирма", "Кўриш")
	send("xabarning öz tili", forced[0], "Скидка", "Смотреть")
	choose("ru")
	put(map[string]any{"languages": []string{"uz-Cyrl"}, "main_lang": "uz-Cyrl"})
	send("rusça yopildi: ommaviy", plan[0], "Чегирма", "Кўриш")
	send("rusça yopildi: telegram.send", direct[0], "Чегирма", "Кўриш")
	send("rusça yopildi: xabarning öz tili", forced[0], "Чегирма", "Кўриш")
	// Navbat röyxatida asosiy tildagi matn körinadi.
	var p tgPayload
	if err := json.Unmarshal([]byte(plan[0].Body), &p); err != nil || p.Text != "Чегирма" {
		t.Errorf("navbatdagi matn: %q %v", p.Text, err)
	}
}

// T3: «Tekşiriş» Telegram javobini kutayotgan payt boşqa administrator tilni yopsa, u qayta oçilib qolmaydi; sozlamalar ham şunday.
func TestTelegram_ConfigNotOverwritten(t *testing.T) {
	eachStore(t, tgLangReg, func(t *testing.T, e *repostEnv, pg bool) {
		fake := newTGFake(t)
		e.srv.TelegramAPI = fake.srv.URL
		put := func(body map[string]any) map[string]any {
			t.Helper()
			return e.ok("PUT", "telegram/bots/clients", body)
		}
		put(map[string]any{"token": "CLIENTS"})
		asked, release := make(chan struct{}), make(chan struct{})
		var once sync.Once
		hold := func(method string) {
			if method == "getMe" {
				once.Do(func() { close(asked); <-release })
			}
		}
		state := func() tgBotConfig {
			t.Helper()
			cfg, err := e.srv.tgConfig(context.Background(), "clients")
			if err != nil {
				t.Fatal(err)
			}
			return cfg
		}
		during := func(what string, first func(), second map[string]any) {
			t.Helper()
			asked, release, once = make(chan struct{}), make(chan struct{}), sync.Once{}
			fake.mu.Lock()
			fake.before = hold
			fake.mu.Unlock()
			done := make(chan struct{})
			go func() { defer close(done); first() }()
			select {
			case <-asked:
			case <-time.After(10 * time.Second):
				t.Fatalf("%s: getMe söralmadi", what)
			}
			put(second)
			close(release)
			<-done
		}
		call := func(method, path string, body any) func() {
			return func() { callCtx(context.Background(), method, e.ts.URL+"/api/v1/"+path, body) }
		}
		during("tekşiriş", call("POST", "telegram/bots/clients/test", nil), map[string]any{"languages": []string{"uz-Cyrl"}, "main_lang": "uz-Cyrl"})
		if c := state(); fmt.Sprint(c.ClosedLangs) != "[ru]" || c.Username != "irmoq_test_bot" {
			t.Errorf("tekşirişdan keyin: %+v", c)
		}
		put(map[string]any{"languages": []string{"uz-Cyrl", "ru"}})
		// Yangi token saqlanyapti, şu payt til yopildi: ikkalasi ham qoladi.
		during("token", call("PUT", "telegram/bots/clients", map[string]any{"token": "STAFF"}), map[string]any{"languages": []string{"ru"}, "main_lang": "ru"})
		if c := state(); c.Token != "STAFF" || fmt.Sprint(c.ClosedLangs) != "[uz-Cyrl]" || c.MainLang != "ru" {
			t.Errorf("token bilan birga: %+v", c)
		}
	})
}

// tgLangBot - clients boti işlab turgan server; put - administrator sozlamasi, db - xatosi testdan boşqariladigan baza.
func tgLangBot(t *testing.T) (fake *tgFake, db *flakySettings, put func(map[string]any)) {
	t.Helper()
	fake = newTGFake(t)
	var srv *Server
	ts := testServerSQLiteReg(t, tgLangReg(t), time.Now, func(s *Server) {
		s.TelegramAPI = fake.srv.URL
		db = &flakySettings{Engine: s.Store.(*sqlite.Engine)}
		s.Store, srv = db, s
	})
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	put = func(body map[string]any) {
		t.Helper()
		if resp, got := doJSON(t, http.MethodPut, ts.URL+"/api/v1/telegram/bots/clients", body); resp.StatusCode != 200 {
			t.Fatalf("%v: %v", body, got)
		}
	}
	put(map[string]any{"token": "CLIENTS"})
	srv.StartTelegram(ctx)
	return fake, db, put
}

// T4: baza bir lahza javob bermay til tanlovi yozilmasa, bot eski tilda davom etmaydi - yozilguniça kutadi.
func TestTelegram_LangChoiceNotLost(t *testing.T) {
	fake, db, _ := tgLangBot(t)
	fake.push("CLIENTS", tgMsg(901, "/start"))
	fake.waitSent(t, "901", "Тилни танланг")
	var fails atomic.Int32
	db.set(nil, func(key, _ string) error {
		if strings.HasPrefix(key, settingTGLangPrefix) && fails.CompareAndSwap(0, 1) {
			return errors.New("database is locked")
		}
		return nil
	})
	fake.push("CLIENTS", tgCallback(901, "lang:ru"))
	fake.waitSent(t, "901", "Привет start /start 2")
	if fails.Load() != 1 || fake.count("901", "Салом") != 0 {
		t.Fatalf("tanlov yöqoldi: xato %d marta", fails.Load())
	}
}

// T5: tili yopilgan mijoz yangisini tanlasa, suhbat boşidan boşlanmaydi: u yangi mijoz emas.
func TestTelegram_LangClosedThenChosen(t *testing.T) {
	fake, _, put := tgLangBot(t)
	fake.push("CLIENTS", tgCallback(901, "lang:ru"))
	fake.waitSent(t, "901", "Привет start /start 2")
	put(map[string]any{"languages": []string{"uz-Cyrl"}, "main_lang": "uz-Cyrl"})
	fake.reset()
	fake.push("CLIENTS", tgCallback(901, "lang:uz-Cyrl"))
	fake.waitSent(t, "901", "Салом language /start")
	if fake.count("901", "Тил: Ўзбекча") != 1 || fake.count("901", "start /start") != 0 {
		t.Error("suhbat boşidan boşlandi")
	}
}

// T7: sxemadan languages olib taşlansa, platforma qöygan /til menyudan olinadi; botning öz /til i va boşqa buyruqlari qoladi.
func TestTelegram_StaleLangCommand(t *testing.T) {
	fake := newTGFake(t)
	var srv *Server
	testServerSQLiteReg(t, tgLangReg(t), time.Now, func(s *Server) { s.TelegramAPI = fake.srv.URL; srv = s })
	def := srv.reg().TelegramBot("staff")
	cmd := func(name, text string) any { return map[string]any{"command": name, "description": text} }
	for _, c := range []struct {
		til  string
		gone bool
	}{{"Тилни алмаштириш", true}, {"Change language", true}, {"Muloqot tili (öz buyruğimiz)", false}} {
		fake.mu.Lock()
		fake.commands["STAFF"] = []any{cmd("aksiya", "Aksiyalar"), cmd("til", c.til)}
		fake.mu.Unlock()
		srv.tgSyncCommands(context.Background(), def, "STAFF")
		fake.mu.Lock()
		got := fmt.Sprint(fake.commands["STAFF"])
		fake.mu.Unlock()
		if !strings.Contains(got, "aksiya") || strings.Contains(got, "command:til") == c.gone {
			t.Errorf("%q: %s", c.til, got)
		}
	}
}
