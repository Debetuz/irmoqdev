package api

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/smtp"
	"net/textproto"
	"net/url"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/storage"
)

// Pochta (B73, 2026-12-12): `outbox.email(manzil, {to, subject, text})` xatlari xuddi şu navbatdan SMTP orqali ketadi.
// Manzil sozlamasi ("Система -> Исходящие сообщения"):
//
//	URL:  smtp://login@smtp.example.uz:587   (STARTTLS, server qöllasa)  yoki  smtps://login@smtp.example.uz:465 (TLS)
//	Sarlavhalar: Password - SMTP paroli (`${env:SMTP_PASS}` mumkin), From - jönatuvçi (bo'lmasa login).
//
// Javob 4xx va tarmoq xatosi - keyinroq qayta uriniş; 5xx (manzil yo'q, rad etildi) - failed.

func isMailURL(u string) bool {
	l := strings.ToLower(u)
	return strings.HasPrefix(l, "smtp://") || strings.HasPrefix(l, "smtps://")
}

func (s *Server) sendMail(ctx context.Context, m storage.OutboxMessage, cfg outboxConfig, retry func(string, int, string) storage.OutboxResult) storage.OutboxResult {
	now := s.now()
	failed := func(msg string) storage.OutboxResult {
		return storage.OutboxResult{Status: storage.OutboxFailed, NextAt: now, Error: msg, At: now}
	}
	if m.Method != businesslogic.EmailMethod {
		return failed("bu manzil pochta (smtp://) - unga outbox.send emas, outbox.email bilan yuboriladi")
	}
	var mail businesslogic.EmailMessage
	if err := json.Unmarshal([]byte(m.Body), &mail); err != nil || len(mail.To) == 0 {
		return failed("xat noto'g'ri saqlangan")
	}
	u, err := url.Parse(cfg.URL)
	if err != nil || u.Hostname() == "" {
		return failed("pochta manzili noto'g'ri: smtp://login@server:587 yoki smtps://login@server:465")
	}
	secure := strings.EqualFold(u.Scheme, "smtps")
	port := u.Port()
	if port == "" {
		port = "587"
		if secure {
			port = "465"
		}
	}
	host := u.Hostname()
	user := u.User.Username()
	pass := ""
	from := user
	for k, v := range cfg.Headers {
		switch strings.ToLower(k) {
		case "password":
			pass = envValue(v)
		case "from":
			from = envValue(v)
		}
	}
	if from == "" {
		return failed("jönatuvçi yo'q: URL'da login yoki From sarlavhasi bo'lsin")
	}
	timeout := time.Duration(cfg.TimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	dctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	d := net.Dialer{}
	conn, err := d.DialContext(dctx, "tcp", net.JoinHostPort(host, port))
	if err != nil {
		return retry(err.Error(), 0, "")
	}
	if dl, ok := dctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	if secure {
		conn = tls.Client(conn, &tls.Config{ServerName: host})
	}
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		conn.Close()
		return mailErr(err, retry, failed)
	}
	defer c.Close()
	if err := c.Hello("irmoq"); err != nil {
		return mailErr(err, retry, failed)
	}
	if !secure {
		if ok, _ := c.Extension("STARTTLS"); ok {
			if err := c.StartTLS(&tls.Config{ServerName: host}); err != nil {
				return mailErr(err, retry, failed)
			}
		}
	}
	if user != "" && pass != "" {
		if err := c.Auth(smtp.PlainAuth("", user, pass, host)); err != nil {
			return mailErr(err, retry, failed)
		}
	}
	if err := c.Mail(from); err != nil {
		return mailErr(err, retry, failed)
	}
	for _, rcpt := range append(append([]string{}, mail.To...), mail.Cc...) {
		if err := c.Rcpt(rcpt); err != nil {
			return mailErr(err, retry, failed)
		}
	}
	w, err := c.Data()
	if err != nil {
		return mailErr(err, retry, failed)
	}
	key := m.Key
	if key == "" {
		key = m.ID
	}
	if _, err := w.Write(buildMail(from, mail, key, host, now)); err != nil {
		return retry(err.Error(), 0, "")
	}
	if err := w.Close(); err != nil {
		return mailErr(err, retry, failed)
	}
	_ = c.Quit()
	return storage.OutboxResult{Status: storage.OutboxSent, NextAt: now, RespStatus: 250, At: now}
}

// mailErr - SMTP javob kodi 5xx - qayta uriniş foyda bermaydi (failed); 4xx va boşqa xatolar - qayta uriniş.
func mailErr(err error, retry func(string, int, string) storage.OutboxResult, failed func(string) storage.OutboxResult) storage.OutboxResult {
	var te *textproto.Error
	if errors.As(err, &te) {
		if te.Code >= 500 {
			return failed(fmt.Sprintf("SMTP %d: %s", te.Code, te.Msg))
		}
		return retry(fmt.Sprintf("SMTP %d: %s", te.Code, te.Msg), te.Code, "")
	}
	return retry(err.Error(), 0, "")
}

// buildMail - matnli xat (UTF-8, base64), sarlavhalar RFC 2047 bilan.
func buildMail(from string, m businesslogic.EmailMessage, key, host string, now time.Time) []byte {
	var b strings.Builder
	hdr := func(k, v string) { b.WriteString(k + ": " + v + "\r\n") }
	hdr("From", from)
	hdr("To", strings.Join(m.To, ", "))
	if len(m.Cc) > 0 {
		hdr("Cc", strings.Join(m.Cc, ", "))
	}
	hdr("Subject", mime.BEncoding.Encode("UTF-8", m.Subject))
	hdr("Date", now.Format(time.RFC1123Z))
	id := make([]byte, 4)
	_, _ = rand.Read(id)
	sum := hex.EncodeToString(id)
	clean := strings.Map(func(r rune) rune {
		if r < 33 || r > 126 || r == '<' || r == '>' || r == '@' {
			return '-'
		}
		return r
	}, key)
	hdr("Message-ID", "<"+clean+"."+sum+"@irmoq."+host+">")
	hdr("MIME-Version", "1.0")
	hdr("Content-Type", "text/plain; charset=UTF-8")
	hdr("Content-Transfer-Encoding", "base64")
	b.WriteString("\r\n")
	enc := base64.StdEncoding.EncodeToString([]byte(m.Text))
	for len(enc) > 76 {
		b.WriteString(enc[:76] + "\r\n")
		enc = enc[76:]
	}
	b.WriteString(enc + "\r\n")
	return []byte(b.String())
}
