// Package ws - WebSocket (RFC 6455) faqat standart kutubxonada (O148): mijoz - SI bilan jonli ovozli aloqa, server - sozlama
// oynasidagi mikrofon sinovi. Siqiş (permessage-deflate) va proksi yöq.
package ws

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const guid = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

// DefaultLimit - bitta xabarning eng katta hajmi.
const DefaultLimit = 16 << 20

const (
	opCont   = 0x0
	opText   = 0x1
	opBinary = 0x2
	opClose  = 0x8
	opPing   = 0x9
	opPong   = 0xA
)

// Yopiliş kodlari.
const (
	CodeNormal     = 1000
	CodeProtocol   = 1002
	CodeNoStatus   = 1005
	CodeBadPayload = 1007
	CodeTooBig     = 1009
)

// CloseError - narigi tomon ulanişni kod bilan yopdi.
type CloseError struct {
	Code   int
	Reason string
}

func (e *CloseError) Error() string {
	return strings.TrimSpace(fmt.Sprintf("ulaniş yopildi (%d) %s", e.Code, e.Reason))
}

// StatusError - server WebSocket örniga oddiy HTTP javob berdi.
type StatusError struct {
	Code int
	Body string
}

func (e *StatusError) Error() string {
	return strings.TrimSpace(fmt.Sprintf("HTTP %d %s", e.Code, e.Body))
}

// Conn - bitta ulaniş. Read ni bitta goroutine çaqiradi, Write ni istagança.
type Conn struct {
	c      net.Conn
	br     *bufio.Reader
	client bool
	limit  int64

	wmu    sync.Mutex
	closed bool // yopiliş kadri yuborilgan (wmu ostida)
}

// SetLimit - xabar hajmi çegarasi; birinçi Read dan oldin.
func (c *Conn) SetLimit(n int64) { c.limit = n }

func acceptKey(key string) string {
	h := sha1.Sum([]byte(key + guid))
	return base64.StdEncoding.EncodeToString(h[:])
}

// Dial - ws:// yoki wss:// manziliga ulanadi. ctx faqat ulaniş davriga tegişli.
func Dial(ctx context.Context, rawURL string, h http.Header) (*Conn, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, errors.New("manzil notöğri") // url.Error matnida kalit turişi mumkin
	}
	port := u.Port()
	switch {
	case u.Hostname() == "" || u.Scheme != "ws" && u.Scheme != "wss":
		return nil, errors.New("manzil ws:// yoki wss:// bilan boşlanişi kerak")
	case port == "" && u.Scheme == "wss":
		port = "443"
	case port == "":
		port = "80"
	}
	addr := net.JoinHostPort(u.Hostname(), port)
	var nc net.Conn
	if u.Scheme == "wss" {
		nc, err = (&tls.Dialer{Config: &tls.Config{ServerName: u.Hostname(), NextProtos: []string{"http/1.1"}, MinVersion: tls.VersionTLS12}}).DialContext(ctx, "tcp", addr)
	} else {
		nc, err = (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { nc.SetDeadline(time.Unix(1, 0)) })
	c, err := handshake(nc, u, h)
	if !stop() && err == nil {
		err = ctx.Err()
	}
	if err != nil {
		nc.Close()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	return c, nil
}

func handshake(nc net.Conn, u *url.URL, h http.Header) (*Conn, error) {
	raw := make([]byte, 16)
	rand.Read(raw)
	key := base64.StdEncoding.EncodeToString(raw)
	req := &http.Request{Method: http.MethodGet, URL: &url.URL{Path: u.Path, RawPath: u.RawPath, RawQuery: u.RawQuery}, Host: u.Host, Header: http.Header{}}
	for k, v := range h {
		req.Header[k] = v
	}
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Sec-WebSocket-Version", "13")
	req.Header.Set("Sec-WebSocket-Key", key)
	if err := req.Write(nc); err != nil {
		return nil, err
	}
	br := bufio.NewReader(nc)
	resp, err := http.ReadResponse(br, req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1000))
		resp.Body.Close()
		return nil, &StatusError{Code: resp.StatusCode, Body: strings.ToValidUTF8(string(bytes.TrimSpace(b)), "")}
	}
	if !strings.EqualFold(resp.Header.Get("Upgrade"), "websocket") || resp.Header.Get("Sec-WebSocket-Accept") != acceptKey(key) {
		return nil, errors.New("server WebSocket kelişuvini tasdiqlamadi")
	}
	return &Conn{c: nc, br: br, client: true, limit: DefaultLimit}, nil
}

// Accept - brauzer sörovini WebSocket'ga ötkazadi. Boşqa saytdan kelgan sörov (Origin) rad etiladi. Xatoda javob yozilgan.
func Accept(w http.ResponseWriter, r *http.Request) (*Conn, error) {
	fail := func(code int, text string) (*Conn, error) {
		http.Error(w, text, code)
		return nil, errors.New(text)
	}
	o, err := url.Parse(r.Header.Get("Origin"))
	if err != nil || o.Host == "" || !strings.EqualFold(o.Host, r.Host) {
		return fail(http.StatusForbidden, "origin")
	}
	key := r.Header.Get("Sec-WebSocket-Key")
	if k, err := base64.StdEncoding.DecodeString(key); err != nil || len(k) != 16 || r.Method != http.MethodGet ||
		!strings.EqualFold(r.Header.Get("Upgrade"), "websocket") || !hasToken(r.Header.Get("Connection"), "upgrade") || r.Header.Get("Sec-WebSocket-Version") != "13" {
		return fail(http.StatusBadRequest, "websocket")
	}
	nc, rw, err := http.NewResponseController(w).Hijack()
	if err != nil {
		return fail(http.StatusInternalServerError, "hijack")
	}
	nc.SetDeadline(time.Time{})
	if _, err := io.WriteString(nc, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: "+acceptKey(key)+"\r\n\r\n"); err != nil {
		nc.Close()
		return nil, err
	}
	return &Conn{c: nc, br: rw.Reader, limit: DefaultLimit}, nil
}

func hasToken(v, token string) bool {
	for _, p := range strings.Split(v, ",") {
		if strings.EqualFold(strings.TrimSpace(p), token) {
			return true
		}
	}
	return false
}

// Read - navbatdagi xabar (text yoki ikkilik). ctx bekor bölsa ulaniş yaroqsiz böladi.
func (c *Conn) Read(ctx context.Context) (text bool, data []byte, err error) {
	if ctx.Err() != nil {
		return false, nil, ctx.Err()
	}
	stop := context.AfterFunc(ctx, func() { c.c.SetReadDeadline(time.Unix(1, 0)) })
	defer func() {
		if !stop() && err != nil {
			err = ctx.Err()
		}
	}()
	return c.read()
}

func (c *Conn) read() (text bool, data []byte, err error) {
	var msg bytes.Buffer
	open := false
	for {
		f, err := readHeader(c.br)
		if err != nil {
			return false, nil, err
		}
		if f.masked == c.client { // server niqoblamaydi, mijoz niqoblaşi şart
			return false, nil, c.fail(CodeProtocol, "niqob notöğri")
		}
		if f.op >= opClose {
			p := make([]byte, f.size) // 125 baytdan oşmaydi (readHeader)
			if _, err := io.ReadFull(c.br, p); err != nil {
				return false, nil, err
			}
			f.unmask(p)
			switch f.op {
			case opPing:
				if err := c.frame(opPong, p, 5*time.Second); err != nil {
					return false, nil, err
				}
			case opClose:
				ce := &CloseError{Code: CodeNoStatus}
				if len(p) >= 2 {
					ce.Code, ce.Reason = int(binary.BigEndian.Uint16(p)), strings.ToValidUTF8(string(p[2:]), "")
				}
				c.Close(CodeNormal, "")
				return false, nil, ce
			}
			continue
		}
		if (f.op == opCont) != open {
			return false, nil, c.fail(CodeProtocol, "bölak tartibi notöğri")
		}
		if f.op != opCont {
			text, open = f.op == opText, true
		}
		if f.size > c.limit-int64(msg.Len()) {
			return false, nil, c.fail(CodeTooBig, "xabar juda katta")
		}
		at := msg.Len()
		if _, err := io.CopyN(&msg, c.br, f.size); err != nil { // eʼlon qilingan hajmga oldindan xotira ajratilmaydi
			return false, nil, err
		}
		f.unmask(msg.Bytes()[at:])
		if !f.fin {
			continue
		}
		if text && !utf8.Valid(msg.Bytes()) {
			return false, nil, c.fail(CodeBadPayload, "matn UTF-8 emas")
		}
		return text, msg.Bytes(), nil
	}
}

func (c *Conn) fail(code int, text string) error {
	c.Close(code, "")
	return errors.New("WebSocket: " + text)
}

type header struct {
	fin, masked bool
	op          byte
	size        int64
	key         [4]byte
}

func (h *header) unmask(p []byte) {
	if h.masked {
		for i := range p {
			p[i] ^= h.key[i&3]
		}
	}
}

func readHeader(r io.Reader) (*header, error) {
	var b [8]byte
	if _, err := io.ReadFull(r, b[:2]); err != nil {
		return nil, err
	}
	h := &header{fin: b[0]&0x80 != 0, op: b[0] & 0x0F, masked: b[1]&0x80 != 0, size: int64(b[1] & 0x7F)}
	if b[0]&0x70 != 0 || h.op > opBinary && h.op < opClose || h.op > opPong {
		return nil, errors.New("WebSocket: nomaʼlum kadr")
	}
	if h.op >= opClose && (!h.fin || h.size > 125) {
		return nil, errors.New("WebSocket: boşqaruv kadri notöğri")
	}
	switch h.size {
	case 126:
		if _, err := io.ReadFull(r, b[:2]); err != nil {
			return nil, err
		}
		h.size = int64(binary.BigEndian.Uint16(b[:2]))
	case 127:
		if _, err := io.ReadFull(r, b[:8]); err != nil {
			return nil, err
		}
		n := binary.BigEndian.Uint64(b[:8])
		if n>>63 != 0 {
			return nil, errors.New("WebSocket: kadr hajmi notöğri")
		}
		h.size = int64(n)
	}
	if h.masked {
		if _, err := io.ReadFull(r, h.key[:]); err != nil {
			return nil, err
		}
	}
	return h, nil
}

// Write - bitta xabar yuboradi; ctx muddati yoziş muddati böladi (yöq bölsa 10 soniya).
func (c *Conn) Write(ctx context.Context, text bool, data []byte) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	limit := 10 * time.Second
	if d, ok := ctx.Deadline(); ok {
		limit = min(limit, time.Until(d))
	}
	op := byte(opBinary)
	if text {
		op = opText
	}
	return c.frame(op, data, limit)
}

func (c *Conn) frame(op byte, data []byte, limit time.Duration) error {
	buf := make([]byte, 0, len(data)+14)
	buf = append(buf, 0x80|op)
	mask := byte(0)
	if c.client {
		mask = 0x80
	}
	switch n := len(data); {
	case n <= 125:
		buf = append(buf, mask|byte(n))
	case n <= 0xFFFF:
		buf = binary.BigEndian.AppendUint16(append(buf, mask|126), uint16(n))
	default:
		buf = binary.BigEndian.AppendUint64(append(buf, mask|127), uint64(n))
	}
	if c.client {
		h := header{masked: true}
		rand.Read(h.key[:])
		buf = append(buf, h.key[:]...)
		at := len(buf)
		buf = append(buf, data...)
		h.unmask(buf[at:])
	} else {
		buf = append(buf, data...)
	}
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if c.closed {
		return net.ErrClosed
	}
	c.closed = op == opClose
	c.c.SetWriteDeadline(time.Now().Add(limit))
	_, err := c.c.Write(buf)
	return err
}

// Close - yopiliş kadrini yuborib ulanişni yopadi.
func (c *Conn) Close(code int, reason string) {
	p := binary.BigEndian.AppendUint16(nil, uint16(code))
	if len(reason) > 120 {
		reason = strings.ToValidUTF8(reason[:120], "")
	}
	c.frame(opClose, append(p, reason...), 2*time.Second)
	c.c.Close()
}

// CloseNow - kadrsiz yopadi.
func (c *Conn) CloseNow() { c.c.Close() }
