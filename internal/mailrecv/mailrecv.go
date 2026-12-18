// Package mailrecv - kiruvchi pochtani POP3 (RFC 1939) va IMAP4rev1 (RFC 3501) orqali o'qish (2026-12-18).
//
// Xatlar serverdan HECH QACHON o'chirilmaydi (POP3 da DELE, IMAP da EXPUNGE yuborilmaydi). "Yangi"ligini chaqiruvchi
// xat identifikatori (POP3 - UIDL, IMAP - "UIDVALIDITY:UID") bo'yicha yuritadi va olinganlarini Options.Skip da beradi.
// IMAP xatni BODY.PEEK[] bilan o'qiydi - MarkSeen berilmaguncha xat o'qilmagan bo'lib qoladi.
//
// Protokol qismi OneBase (github.com/ivanarama/onebase, MIT litsenziyasi, internal/dsl/interpreter/mail_*.go) dan
// moslashtirilgan; ilovalar (vlojeniya) qo'shilgan. Faqat standart kutubxona va golang.org/x/text/encoding/charmap.
package mailrecv

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

// Chegaralar.
const (
	DefaultMax     = 50
	MaxMessages    = 500
	DefaultMaxSize = 10 << 20
	MaxSize        = 50 << 20
	DefaultTimeout = 30 * time.Second
	maxLine        = 64 << 10
)

// Profile - pochta qutisiga ulanish.
type Profile struct {
	Protocol string // "pop3" | "imap"
	Host     string
	Port     int // 0 - standart (995/993 TLS bilan, 110/143 aks holda)
	User     string
	Password string
	Security string // "tls" (standart) | "starttls" | "none"
	Folder   string // IMAP papkasi, standart INBOX
	Timeout  time.Duration
}

// Options - o'qish parametrlari.
type Options struct {
	Skip     map[string]bool // avval olingan xatlar identifikatorlari
	Max      int             // 0 - DefaultMax; MaxMessages dan oshmaydi
	MaxSize  int64           // 0 - DefaultMaxSize; MaxSize dan oshmaydi; undan katta xat o'tkazib yuboriladi
	MarkSeen bool            // IMAP: olingan xatga \Seen belgisi
}

// Message - o'qilgan xat.
type Message struct {
	ID          string // UIDL (POP3) yoki UIDVALIDITY:UID (IMAP)
	MessageID   string
	From        string
	FromName    string
	To          []string
	Subject     string
	Date        time.Time
	HasDate     bool
	Text        string
	HTML        string
	Attachments []Attachment
}

// Attachment - xatga ilova qilingan fayl.
type Attachment struct {
	Name        string
	ContentType string
	Data        []byte
}

// TLSConfig - pochta serveriga TLS ulanish sozlamasi. Sertifikat doim tekshiriladi; o'zgaruvchi faqat test o'z
// ildiz sertifikatini qo'yishi uchun.
var TLSConfig = func(host string) *tls.Config {
	return &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
}

// Normalize - profilni tekshiradi va standart qiymatlarni qo'yadi.
func (p *Profile) Normalize() error {
	p.Protocol = strings.ToLower(strings.TrimSpace(p.Protocol))
	switch p.Protocol {
	case "pop3", "pop":
		p.Protocol = "pop3"
	case "imap", "imap4", "":
		p.Protocol = "imap"
	default:
		return fmt.Errorf("protokol %q noma'lum (pop3 yoki imap)", p.Protocol)
	}
	switch strings.ToLower(strings.TrimSpace(p.Security)) {
	case "", "tls", "ssl":
		p.Security = "tls"
	case "starttls", "stls":
		p.Security = "starttls"
	case "none":
		p.Security = "none"
	default:
		return fmt.Errorf("himoya %q noma'lum (tls, starttls yoki none)", p.Security)
	}
	p.Host = strings.TrimSpace(p.Host)
	p.User = strings.TrimSpace(p.User)
	if p.Host == "" || strings.ContainsAny(p.Host, " /\r\n") {
		return errors.New("server ko'rsatilmagan")
	}
	if p.User == "" {
		return errors.New("login ko'rsatilmagan")
	}
	if strings.ContainsAny(p.User+p.Password+p.Folder, "\r\n") {
		return errors.New("login, parol yoki papkada qator ko'chishi bo'lmasin")
	}
	if p.Port < 0 || p.Port > 65535 {
		return fmt.Errorf("port %d noto'g'ri", p.Port)
	}
	if p.Port == 0 {
		switch {
		case p.Protocol == "pop3" && p.Security == "tls":
			p.Port = 995
		case p.Protocol == "pop3":
			p.Port = 110
		case p.Security == "tls":
			p.Port = 993
		default:
			p.Port = 143
		}
	}
	if p.Timeout <= 0 {
		p.Timeout = DefaultTimeout
	}
	if strings.TrimSpace(p.Folder) == "" {
		p.Folder = "INBOX"
	}
	return nil
}

func (o *Options) normalize() {
	if o.Max <= 0 {
		o.Max = DefaultMax
	}
	if o.Max > MaxMessages {
		o.Max = MaxMessages
	}
	if o.MaxSize <= 0 {
		o.MaxSize = DefaultMaxSize
	}
	if o.MaxSize > MaxSize {
		o.MaxSize = MaxSize
	}
	if o.Skip == nil {
		o.Skip = map[string]bool{}
	}
}

// Receive - qutidan xatlarni o'qiydi. Xato matnida parol bo'lmaydi (server javobi LOGIN/PASS ga qo'shilmaydi).
func Receive(ctx context.Context, p Profile, opts Options) ([]Message, error) {
	if err := p.Normalize(); err != nil {
		return nil, err
	}
	opts.normalize()
	if p.Protocol == "pop3" {
		return receivePOP3(ctx, p, opts, false)
	}
	return receiveIMAP(ctx, p, opts, false)
}

// Check - ulanish va kirishni tekshiradi, qutidagi xatlar sonini qaytaradi (xatlar o'qilmaydi).
func Check(ctx context.Context, p Profile) (int, error) {
	if err := p.Normalize(); err != nil {
		return 0, err
	}
	opts := Options{}
	opts.normalize()
	var msgs []Message
	var err error
	if p.Protocol == "pop3" {
		msgs, err = receivePOP3(ctx, p, opts, true)
	} else {
		msgs, err = receiveIMAP(ctx, p, opts, true)
	}
	return len(msgs), err
}

// conn - satrli ulanish, har amalda yangilanadigan muddat bilan.
type conn struct {
	c       net.Conn
	r       *bufio.Reader
	timeout time.Duration
	ctx     context.Context
	stop    func() bool
}

func dial(ctx context.Context, p Profile) (*conn, error) {
	dctx, cancel := context.WithTimeout(ctx, p.Timeout)
	defer cancel()
	d := net.Dialer{Timeout: p.Timeout}
	raw, err := d.DialContext(dctx, "tcp", net.JoinHostPort(p.Host, strconv.Itoa(p.Port)))
	if err != nil {
		return nil, fmt.Errorf("ulanib bo'lmadi: %w", err)
	}
	stop := context.AfterFunc(ctx, func() { _ = raw.Close() })
	c := &conn{c: raw, timeout: p.Timeout, ctx: ctx, stop: stop}
	if p.Security == "tls" {
		tc := tls.Client(raw, TLSConfig(p.Host))
		if err := tc.HandshakeContext(dctx); err != nil {
			c.close()
			return nil, fmt.Errorf("TLS ulanishi o'rnatilmadi: %w", err)
		}
		c.c = tc
	}
	c.r = bufio.NewReaderSize(c.c, 32<<10)
	return c, nil
}

func (c *conn) startTLS(host string) error {
	tc := tls.Client(c.c, TLSConfig(host))
	if err := c.touch(); err != nil {
		return err
	}
	if err := tc.HandshakeContext(c.ctx); err != nil {
		return fmt.Errorf("STARTTLS: %w", err)
	}
	c.c = tc
	c.r = bufio.NewReaderSize(tc, 32<<10)
	return nil
}

func (c *conn) touch() error {
	if err := c.ctx.Err(); err != nil {
		return err
	}
	dl := time.Now().Add(c.timeout)
	if lim, ok := c.ctx.Deadline(); ok && lim.Before(dl) {
		dl = lim
	}
	return c.c.SetDeadline(dl)
}

func (c *conn) close() {
	c.stop()
	_ = c.c.Close()
}

func (c *conn) writeLine(s string) error {
	if err := c.touch(); err != nil {
		return err
	}
	_, err := io.WriteString(c.c, s+"\r\n")
	return err
}

func (c *conn) readLine() (string, error) {
	if err := c.touch(); err != nil {
		return "", err
	}
	var buf []byte
	for {
		chunk, more, err := c.r.ReadLine()
		if err != nil {
			return "", err
		}
		buf = append(buf, chunk...)
		if len(buf) > maxLine {
			return "", errors.New("server javobining qatori juda uzun")
		}
		if !more {
			return string(buf), nil
		}
	}
}

func (c *conn) readN(n int64) ([]byte, error) {
	if err := c.touch(); err != nil {
		return nil, err
	}
	buf := make([]byte, n)
	_, err := io.ReadFull(c.r, buf)
	return buf, err
}

// serverText - server javobi xato matni uchun (boshqaruv belgilarisiz, 200 belgigacha).
func serverText(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 {
			return ' '
		}
		return r
	}, s)
	if len(s) > 200 {
		s = s[:200]
	}
	return strings.TrimSpace(s)
}
