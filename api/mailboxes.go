package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/internal/mailrecv"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Kiruvçi poçta qutilari (2026-12-18; metadata/mailbox.go, internal/mailrecv).
//
// Sxema (`app.yaml mailboxes`) faqat nomni e'lon qiladi. Protokol, server, login va parol - bazadagi sozlamada
// (`mailbox.<nom>`; login va parolda `${env:NOM}`). Parol API javobida qaytarilmaydi. Işlov skripti
// `mail.receive(nom, ...)` bilan öqiydi. Sozlaş va tekşiriş - faqat administrator (authz: röyxatda yöq marşrut).

const settingMailboxPrefix = "mailbox."

type mailboxConfig struct {
	Protocol   string `json:"protocol"`
	Host       string `json:"host"`
	Port       int    `json:"port,omitempty"`
	Security   string `json:"security,omitempty"`
	User       string `json:"user"`
	Password   string `json:"password,omitempty"`
	Folder     string `json:"folder,omitempty"`
	TimeoutSec int    `json:"timeout_sec,omitempty"`
}

func (s *Server) mailboxConfig(ctx context.Context, name string) (mailboxConfig, error) {
	var cfg mailboxConfig
	ss, ok := s.Store.(storage.SettingsStore)
	if !ok {
		return cfg, nil
	}
	raw, found, err := ss.Setting(ctx, settingMailboxPrefix+strings.ToLower(name))
	if err != nil || !found || raw == "" {
		return cfg, err
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return mailboxConfig{}, fmt.Errorf("pochta qutisi sozlamasi noto'g'ri saqlangan: %w", err)
	}
	return cfg, nil
}

func (c mailboxConfig) profile() mailrecv.Profile {
	return mailrecv.Profile{Protocol: c.Protocol, Host: c.Host, Port: c.Port, Security: c.Security,
		User: envValue(c.User), Password: envValue(c.Password), Folder: c.Folder, Timeout: time.Duration(c.TimeoutSec) * time.Second}
}

func (s *Server) mailboxProfile(ctx context.Context, box *metadata.MailboxDef) (mailrecv.Profile, error) {
	cfg, err := s.mailboxConfig(ctx, box.Name)
	if err != nil {
		return mailrecv.Profile{}, err
	}
	if cfg.Host == "" {
		return mailrecv.Profile{}, fmt.Errorf("%q pochta qutisi sozlanmagan - administrator \"Настройки -> Почтовые ящики\" sahifasida kiritsin", box.Name)
	}
	return cfg.profile(), nil
}

// mailReader - skriptlarga beriladigan businesslogic.MailReader (joriy ctx bilan).
type mailReader struct {
	s   *Server
	ctx context.Context
	// SI asbobi (O143). peek - xat "öqilgan" deb belgilanmaydi, amal hali tasdiqlanmagan; readOnly - belgilaş soralsa xato: tasdiqlanadigan
	// amal ham bölmaydi, jim öqilsa asbob "belgiladim" deb öylardi.
	peek, readOnly bool
}

func (s *Server) scriptMail(ctx context.Context) businesslogic.MailReader {
	if len(s.reg().Mailboxes()) == 0 {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return mailReader{s: s, ctx: ctx}
}

func (m mailReader) Mailboxes() []string {
	var out []string
	for _, b := range m.s.reg().Mailboxes() {
		out = append(out, b.Name)
	}
	return out
}

func (m mailReader) Receive(name string, o businesslogic.MailOptions) ([]businesslogic.MailMessage, error) {
	box := m.s.reg().Mailbox(name)
	if box == nil {
		return nil, fmt.Errorf("%q qutisi app.yaml mailboxes da e'lon qilinmagan", name)
	}
	p, err := m.s.mailboxProfile(m.ctx, box)
	if err != nil {
		return nil, err
	}
	if m.readOnly && o.MarkSeen && strings.EqualFold(strings.TrimSpace(p.Protocol), "imap") {
		return nil, &businesslogic.ExternalRequestError{Target: "IMAP " + box.Name + " mark_seen", Request: "IMAP " + box.Name + " mark_seen"}
	}
	opts := mailrecv.Options{Max: o.Max, MaxSize: o.MaxSize, MarkSeen: o.MarkSeen && !m.peek, Skip: map[string]bool{}}
	for _, id := range o.Skip {
		opts.Skip[strings.TrimSpace(id)] = true
	}
	msgs, err := mailrecv.Receive(m.ctx, p, opts)
	if err != nil {
		return nil, err
	}
	out := make([]businesslogic.MailMessage, 0, len(msgs))
	for _, x := range msgs {
		mm := businesslogic.MailMessage{ID: x.ID, MessageID: x.MessageID, From: x.From, FromName: x.FromName, To: x.To,
			Subject: x.Subject, Text: x.Text, HTML: x.HTML}
		if x.HasDate {
			mm.Date = x.Date
		}
		for _, a := range x.Attachments {
			mm.Attachments = append(mm.Attachments, businesslogic.MailAttachment{Name: a.Name, ContentType: a.ContentType, Data: a.Data})
		}
		out = append(out, mm)
	}
	return out, nil
}

// ---- Boshqaruv API (faqat administrator) ----

func mailboxJSON(b metadata.MailboxDef, c mailboxConfig) map[string]any {
	return map[string]any{"name": b.Name, "synonyms": synJSON(b.Synonyms), "protocol": c.Protocol, "host": c.Host, "port": c.Port,
		"security": c.Security, "user": c.User, "folder": c.Folder, "timeout_sec": c.TimeoutSec, "password_set": c.Password != ""}
}

// GET /api/v1/mailboxes - parol qaytarilmaydi (faqat password_set).
func (s *Server) handleMailboxes(w http.ResponseWriter, r *http.Request) {
	out := []map[string]any{}
	for _, b := range s.reg().Mailboxes() {
		cfg, err := s.mailboxConfig(r.Context(), b.Name)
		if err != nil {
			writeError(w, err)
			return
		}
		out = append(out, mailboxJSON(b, cfg))
	}
	writeJSON(w, http.StatusOK, map[string]any{"mailboxes": out})
}

func (s *Server) mailboxFromPath(w http.ResponseWriter, r *http.Request) *metadata.MailboxDef {
	b := s.reg().Mailbox(r.PathValue("name"))
	if b == nil {
		writeError(w, fmt.Errorf("%w: %q qutisi app.yaml mailboxes da e'lon qilinmagan", storage.ErrNotFound, r.PathValue("name")))
	}
	return b
}

// PUT /api/v1/mailboxes/{name} {protocol, host, port, security, user, password: "..." | null (saqlansin) | "" (o'chirilsin), folder, timeout_sec}.
func (s *Server) handleMailboxPut(w http.ResponseWriter, r *http.Request) {
	b := s.mailboxFromPath(w, r)
	if b == nil {
		return
	}
	cur, err := s.mailboxConfig(r.Context(), b.Name)
	if err != nil {
		writeError(w, err)
		return
	}
	var req struct {
		mailboxConfig
		Password *string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	cfg := req.mailboxConfig
	cfg.Password = cur.Password
	if req.Password != nil {
		cfg.Password = *req.Password
	}
	cfg.Host, cfg.User, cfg.Folder = strings.TrimSpace(cfg.Host), strings.TrimSpace(cfg.User), strings.TrimSpace(cfg.Folder)
	if cfg.TimeoutSec < 0 || cfg.TimeoutSec > 300 {
		writeError(w, fmt.Errorf("timeout_sec 0..300 oralig'ida bo'lishi kerak"))
		return
	}
	if cfg.Host != "" { // bo'sh server - sozlama tozalanadi
		p := cfg.profile()
		p.User, p.Password = cfg.User, "x" // ${env:} qiymati tekshirilmaydi, faqat shakl
		if err := p.Normalize(); err != nil {
			writeError(w, err)
			return
		}
		cfg.Protocol, cfg.Security, cfg.Port, cfg.Folder = p.Protocol, p.Security, p.Port, p.Folder
		if cfg.Protocol == "pop3" {
			cfg.Folder = ""
		}
	}
	ss, ok := s.Store.(storage.SettingsStore)
	if !ok {
		writeError(w, fmt.Errorf("baza sozlamalarni saqlamaydi"))
		return
	}
	raw, _ := json.Marshal(cfg)
	if err := ss.SetSetting(r.Context(), settingMailboxPrefix+strings.ToLower(b.Name), string(raw)); err != nil {
		writeError(w, err)
		return
	}
	slog.Info("mailbox changed", "user", principalName(r), "mailbox", b.Name, "host", cfg.Host, "protocol", cfg.Protocol)
	writeJSON(w, http.StatusOK, mailboxJSON(*b, cfg))
}

// POST /api/v1/mailboxes/{name}/check - ulanish va kirişni tekşiradi, xatlar sonini qaytaradi (xatlar öqilmaydi).
func (s *Server) handleMailboxCheck(w http.ResponseWriter, r *http.Request) {
	b := s.mailboxFromPath(w, r)
	if b == nil {
		return
	}
	p, err := s.mailboxProfile(r.Context(), b)
	if err != nil {
		writeError(w, err)
		return
	}
	n, err := mailrecv.Check(r.Context(), p)
	if err != nil {
		writeError(w, fmt.Errorf("%s: %v", p.Host, err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": n})
}

func mailboxesMeta(list []metadata.MailboxDef) []map[string]any {
	out := make([]map[string]any, 0, len(list))
	for _, b := range list {
		out = append(out, map[string]any{"name": b.Name, "synonyms": synJSON(b.Synonyms)})
	}
	return out
}
