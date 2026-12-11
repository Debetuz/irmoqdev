package api

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/storage"
)

// fakeSMTP - eng oddiy SMTP server (AUTH PLAIN, STARTTLS'siz): qabul qilingan xatlarni yozib boradi.
type fakeSMTP struct {
	addr     string
	mu       sync.Mutex
	got      []string
	rcpt     []string
	auth     string
	rejectTo string // şu oluvçiga 550
	tempFail bool   // MAIL FROM ga 451
}

func newFakeSMTP(t *testing.T) *fakeSMTP {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeSMTP{addr: ln.Addr().String()}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go f.serve(c)
		}
	}()
	return f
}

func (f *fakeSMTP) serve(c net.Conn) {
	defer c.Close()
	r := bufio.NewReader(c)
	w := func(s string) { _, _ = c.Write([]byte(s + "\r\n")) }
	w("220 fake")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		cmd := strings.TrimSpace(line)
		up := strings.ToUpper(cmd)
		switch {
		case strings.HasPrefix(up, "EHLO"):
			w("250-fake")
			w("250 AUTH PLAIN")
		case strings.HasPrefix(up, "AUTH PLAIN"):
			f.mu.Lock()
			f.auth = strings.TrimSpace(cmd[len("AUTH PLAIN"):])
			f.mu.Unlock()
			w("235 ok")
		case strings.HasPrefix(up, "MAIL FROM"):
			if f.tempFail {
				w("451 try later")
				continue
			}
			w("250 ok")
		case strings.HasPrefix(up, "RCPT TO"):
			if f.rejectTo != "" && strings.Contains(cmd, f.rejectTo) {
				w("550 no such user")
				continue
			}
			f.mu.Lock()
			f.rcpt = append(f.rcpt, cmd)
			f.mu.Unlock()
			w("250 ok")
		case up == "DATA":
			w("354 go")
			var b strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" {
					break
				}
				b.WriteString(l)
			}
			f.mu.Lock()
			f.got = append(f.got, b.String())
			f.mu.Unlock()
			w("250 queued")
		case up == "QUIT":
			w("221 bye")
			return
		default:
			w("250 ok")
		}
	}
}

func TestSendMail(t *testing.T) {
	f := newFakeSMTP(t)
	s := &Server{Now: func() time.Time { return time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC) }}
	body, _ := json.Marshal(businesslogic.EmailMessage{To: []string{"a@b.uz"}, Cc: []string{"c@d.uz"}, Subject: "Счёт №1", Text: "Salom, hisob ilova qilindi."})
	msg := storage.OutboxMessage{ID: "m1", Endpoint: "pochta", Method: businesslogic.EmailMethod, Body: string(body), Key: "inv-1"}
	cfg := outboxConfig{URL: "smtp://shop@" + f.addr, Headers: map[string]string{"Password": "secret", "From": "Do'kon <shop@x.uz>"}}
	retry := func(e string, code int, b string) storage.OutboxResult {
		return storage.OutboxResult{Status: storage.OutboxPending, Error: e, RespStatus: code}
	}
	res := s.sendMail(context.Background(), msg, cfg, retry)
	if res.Status != storage.OutboxSent {
		t.Fatalf("yuborilmadi: %+v", res)
	}
	f.mu.Lock()
	got, rcpt, auth := f.got, f.rcpt, f.auth
	f.mu.Unlock()
	if len(got) != 1 || len(rcpt) != 2 {
		t.Fatalf("xat: %d, oluvçilar: %v", len(got), rcpt)
	}
	if a, _ := base64.StdEncoding.DecodeString(auth); string(a) != "\x00shop\x00secret" {
		t.Fatalf("auth: %q", a)
	}
	m := got[0]
	if !strings.Contains(m, "Subject: =?UTF-8?b?") || !strings.Contains(m, "To: a@b.uz") || !strings.Contains(m, "Cc: c@d.uz") ||
		!strings.Contains(m, "Message-ID: <inv-1.") || !strings.Contains(m, base64.StdEncoding.EncodeToString([]byte("Salom, hisob ilova qilindi."))[:20]) {
		t.Fatalf("xat matni:\n%s", m)
	}

	// 550 - qayta uriniş foydasiz: failed; 451 - keyinroq.
	f.rejectTo = "a@b.uz"
	if res := s.sendMail(context.Background(), msg, cfg, retry); res.Status != storage.OutboxFailed || !strings.Contains(res.Error, "550") {
		t.Fatalf("550: %+v", res)
	}
	f.rejectTo, f.tempFail = "", true
	if res := s.sendMail(context.Background(), msg, cfg, retry); res.Status != storage.OutboxPending || res.RespStatus != 451 {
		t.Fatalf("451: %+v", res)
	}
	// HTTP xabari pochta manziliga - failed.
	if res := s.sendMail(context.Background(), storage.OutboxMessage{Method: "POST", Body: "{}"}, cfg, retry); res.Status != storage.OutboxFailed {
		t.Fatalf("http xabar: %+v", res)
	}
}
