package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// flakySettings - sozlamani öqiş va yozişni test istagan payt buzadigan baza.
type flakySettings struct {
	*sqlite.Engine
	mu    sync.Mutex
	read  func(key string) error
	write func(key, value string) error
}

func (f *flakySettings) Setting(ctx context.Context, key string) (string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.read != nil {
		if err := f.read(key); err != nil {
			return "", false, err
		}
	}
	return f.Engine.Setting(ctx, key)
}

func (f *flakySettings) SetSetting(ctx context.Context, key, value string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.write != nil {
		if err := f.write(key, value); err != nil {
			return err
		}
	}
	return f.Engine.SetSetting(ctx, key, value)
}

func (f *flakySettings) set(read func(string) error, write func(string, string) error) {
	f.mu.Lock()
	f.read, f.write = read, write
	f.mu.Unlock()
}

// A5 (O170): baza bir lahza javob bermasa ham mijoz xabari ikki marta işlanmaydi, bir martalik kod ikki marta işlamaydi.
func TestSQLite_TelegramOffsetNotLost(t *testing.T) {
	reg, err := metadata.LoadFS(tgFS, ".")
	if err != nil {
		t.Fatal(err)
	}
	fake := newTGFake(t)
	var srv *Server
	var db *flakySettings
	ts := testServerSQLiteReg(t, reg, time.Now, func(s *Server) {
		s.TelegramAPI = fake.srv.URL
		db = &flakySettings{Engine: s.Store.(*sqlite.Engine)}
		s.Store, srv = db, s
	})
	base := ts.URL + "/api/v1"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if resp, got := doJSON(t, http.MethodPut, base+"/telegram/bots/clients", map[string]any{"token": "CLIENTS"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("token: %v", got)
	}
	_, c := doJSON(t, http.MethodPost, base+"/catalogs/Contacts", map[string]any{"title": "Nur Savdo"})
	code := func() string {
		t.Helper()
		_, out := doJSON(t, http.MethodPost, base+"/processors/Remind/run", map[string]any{"params": map[string]any{"contact": c["id"]}})
		for _, l := range out["log"].([]any) {
			if _, s, ok := strings.Cut(l.(string), "?start="); ok {
				return s
			}
		}
		t.Fatalf("kod yöq: %v", out)
		return ""
	}
	count := func(chat, text string) int {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		n := 0
		for _, m := range fake.sent {
			if s, _ := m["text"].(string); fmt.Sprint(m["chat_id"]) == chat && strings.Contains(s, text) {
				n++
			}
		}
		return n
	}
	offset := func(key string) bool { return strings.HasPrefix(key, settingTGOffsetPrefix) }
	busy := errors.New("database is locked")
	srv.StartTelegram(ctx)

	// Kod öçmasa chat bog'lanmaydi (aks holda u ikkinçi marta ham işlardi), mijozga sabab aytiladi; baza tiklangaç öşa kod işlaydi.
	link := code()
	db.set(nil, func(key, value string) error {
		if strings.HasPrefix(key, settingTGCodePrefix) && value == "" {
			return busy
		}
		return nil
	})
	fake.push("CLIENTS", tgMsg(555, "/start "+link))
	fake.waitSent(t, "555", "Не удалось привязать")
	if n := count("555", "Nur Savdo"); n != 0 {
		t.Fatalf("kod saqlanib qoldi, chat esa boğlandi: %d", n)
	}
	db.set(nil, nil)
	fake.push("CLIENTS", tgMsg(555, "/start "+link))
	fake.waitSent(t, "555", "Nur Savdo")

	// Yoziş bir marta yiqiladi.
	failed := false
	db.set(nil, func(key, _ string) error {
		if offset(key) && !failed {
			failed = true
			return busy
		}
		return nil
	})
	fake.push("CLIENTS", tgMsg(555, "birinçi"))
	fake.push("CLIENTS", tgMsg(555, "ikkinçi"))
	fake.waitSent(t, "555", "Siz: ikkinçi")

	// Öqiş yiqiladi: raqam nomaʼlum payt Telegram'dan söralmaydi (0 bilan söralsa oxirgi xabar qayta kelardi).
	written, reads := false, 0
	db.set(func(key string) error {
		if offset(key) && written && reads < 1 {
			reads++
			return busy
		}
		return nil
	}, func(key, _ string) error {
		written = written || offset(key)
		return nil
	})
	fake.push("CLIENTS", tgMsg(555, "uçinçi"))
	fake.waitSent(t, "555", "Siz: uçinçi")
	fake.push("CLIENTS", tgMsg(555, "törtinçi"))
	fake.waitSent(t, "555", "Siz: törtinçi")

	// Bot töxtatilyapti (server yopilişi yoki token almaşişi): işlangan xabarning raqami baribir yoziladi, qayta işga tuşganda u
	// ikkinçi marta işlanmaydi.
	st := srv.tg()
	st.mu.Lock()
	stop := st.loops["clients"]
	st.mu.Unlock()
	done := make(chan struct{})
	db.set(nil, func(key, _ string) error {
		if offset(key) {
			stop()
			select {
			case <-done:
			default:
				close(done)
			}
		}
		return nil
	})
	fake.push("CLIENTS", tgMsg(555, "beşinçi"))
	select {
	case <-done:
	case <-time.After(8 * time.Second):
		t.Fatal("raqam yozilmadi")
	}
	db.set(nil, nil)
	srv.tgRestart("clients")
	fake.push("CLIENTS", tgMsg(555, "oltinçi"))
	fake.waitSent(t, "555", "Siz: oltinçi")
	for _, m := range []string{"birinçi", "ikkinçi", "uçinçi", "törtinçi", "beşinçi", "oltinçi"} {
		if n := count("555", "Siz: "+m); n != 1 {
			t.Errorf("%q %d marta işlandi", m, n)
		}
	}
}
