package mailrecv

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	"math/big"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const mailPlain = "From: =?UTF-8?B?0JjQstCw0L0=?= <ivan@example.com>\r\n" +
	"To: orders@shop.uz, Bob <bob@shop.uz>\r\n" +
	"Subject: =?windows-1251?B?yuDr7uw=?=\r\n" +
	"Message-Id: <m1@example.com>\r\n" +
	"Date: Fri, 18 Dec 2026 10:30:00 +0500\r\n" +
	"Content-Type: text/plain; charset=koi8-r\r\n" +
	"\r\n" +
	"\xf0\xd2\xc9\xd7\xc5\xd4\r\n" +
	".leading dot\r\n"

const mailMultipart = "From: shop@example.com\r\n" +
	"Subject: Order 7\r\n" +
	"Message-Id: <m2@example.com>\r\n" +
	"MIME-Version: 1.0\r\n" +
	"Content-Type: multipart/mixed; boundary=XX\r\n" +
	"\r\n" +
	"--XX\r\n" +
	"Content-Type: multipart/alternative; boundary=YY\r\n" +
	"\r\n" +
	"--YY\r\n" +
	"Content-Type: text/plain; charset=utf-8\r\n" +
	"Content-Transfer-Encoding: quoted-printable\r\n" +
	"\r\n" +
	"Salom =D0=BC=D0=B8=D1=80\r\n" +
	"--YY\r\n" +
	"Content-Type: text/html; charset=utf-8\r\n" +
	"\r\n" +
	"<b>Salom</b>\r\n" +
	"--YY--\r\n" +
	"--XX\r\n" +
	"Content-Type: text/csv; name=\"order.csv\"\r\n" +
	"Content-Disposition: attachment; filename*=UTF-8''%D0%B7%D0%B0%D0%BA%D0%B0%D0%B7.csv\r\n" +
	"Content-Transfer-Encoding: base64\r\n" +
	"\r\n" +
	"aXRlbTtxdHkKQTsy\r\n" +
	"--XX--\r\n"

func TestParse(t *testing.T) {
	m, err := Parse([]byte(mailPlain))
	if err != nil {
		t.Fatal(err)
	}
	if m.From != "ivan@example.com" || m.FromName != "Иван" {
		t.Fatalf("sarlavhalar: %+v", m)
	}
	if m.Subject != "Калом" {
		t.Fatalf("mavzu: %q", m.Subject)
	}
	if len(m.To) != 2 || m.To[1] != "bob@shop.uz" || m.MessageID != "m1@example.com" || !m.HasDate {
		t.Fatalf("to/id/date: %+v", m)
	}
	if !strings.HasPrefix(m.Text, "Привет") {
		t.Fatalf("koi8-r matn: %q", m.Text)
	}
	m, err = Parse([]byte(mailMultipart))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(m.Text) != "Salom мир" || strings.TrimSpace(m.HTML) != "<b>Salom</b>" {
		t.Fatalf("matn: %q html: %q", m.Text, m.HTML)
	}
	if len(m.Attachments) != 1 || m.Attachments[0].Name != "заказ.csv" || m.Attachments[0].ContentType != "text/csv" ||
		string(m.Attachments[0].Data) != "item;qty\nA;2" {
		t.Fatalf("ilova: %+v", m.Attachments)
	}
}

// ---- soxta serverlar ----

type fakeBox struct {
	mu       sync.Mutex
	user     string
	pass     string
	mails    []string // UID = indeks + 1
	seen     map[int]bool
	deleted  bool
	commands []string
}

func (b *fakeBox) log(cmd string) {
	b.mu.Lock()
	b.commands = append(b.commands, cmd)
	b.mu.Unlock()
}

func dotStuff(s string) string {
	lines := strings.Split(strings.TrimSuffix(s, "\r\n"), "\r\n")
	for i, l := range lines {
		if strings.HasPrefix(l, ".") {
			lines[i] = "." + l
		}
	}
	return strings.Join(lines, "\r\n") + "\r\n"
}

func servePOP3(b *fakeBox, c net.Conn) {
	defer c.Close()
	r := bufio.NewReader(c)
	fmt.Fprint(c, "+OK ready\r\n")
	auth := false
	user := ""
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		b.log(line)
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		switch strings.ToUpper(f[0]) {
		case "USER":
			user = f[1]
			fmt.Fprint(c, "+OK\r\n")
		case "PASS":
			if user == b.user && len(f) > 1 && f[1] == b.pass {
				auth = true
				fmt.Fprint(c, "+OK\r\n")
			} else {
				fmt.Fprint(c, "-ERR bad password "+strings.Join(f[1:], " ")+"\r\n")
			}
		case "UIDL", "LIST":
			if !auth {
				fmt.Fprint(c, "-ERR auth\r\n")
				continue
			}
			fmt.Fprint(c, "+OK\r\n")
			for i, m := range b.mails {
				if f[0] == "UIDL" {
					fmt.Fprintf(c, "%d uid-%d\r\n", i+1, i+1)
				} else {
					fmt.Fprintf(c, "%d %d\r\n", i+1, len(m))
				}
			}
			fmt.Fprint(c, ".\r\n")
		case "RETR":
			n, _ := strconv.Atoi(f[1])
			fmt.Fprint(c, "+OK\r\n"+dotStuff(b.mails[n-1])+".\r\n")
		case "DELE":
			b.deleted = true
			fmt.Fprint(c, "+OK\r\n")
		case "QUIT":
			fmt.Fprint(c, "+OK bye\r\n")
			return
		default:
			fmt.Fprint(c, "-ERR unknown\r\n")
		}
	}
}

func serveIMAP(b *fakeBox, c net.Conn) {
	defer c.Close()
	r := bufio.NewReader(c)
	fmt.Fprint(c, "* OK IMAP ready\r\n")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		b.log(line)
		tag, rest, _ := strings.Cut(line, " ")
		up := strings.ToUpper(rest)
		switch {
		case strings.HasPrefix(up, "LOGIN"):
			want := fmt.Sprintf("LOGIN %q %q", b.user, b.pass)
			if rest == want {
				fmt.Fprintf(c, "%s OK logged in\r\n", tag)
			} else {
				fmt.Fprintf(c, "%s NO bad %s\r\n", tag, rest)
			}
		case strings.HasPrefix(up, "SELECT"):
			fmt.Fprintf(c, "* %d EXISTS\r\n* OK [UIDVALIDITY 77] ok\r\n%s OK [READ-WRITE] done\r\n", len(b.mails), tag)
		case strings.HasPrefix(up, "UID SEARCH"):
			var ids []string
			for i := len(b.mails); i >= 1; i-- { // teskari tartib - mijoz o'zi saralaydi
				ids = append(ids, strconv.Itoa(i))
			}
			fmt.Fprintf(c, "* SEARCH %s\r\n%s OK\r\n", strings.Join(ids, " "), tag)
		case strings.HasPrefix(up, "UID FETCH") && strings.Contains(up, "RFC822.SIZE"):
			n, _ := strconv.Atoi(strings.Fields(rest)[2])
			fmt.Fprintf(c, "* %d FETCH (UID %d RFC822.SIZE %d)\r\n%s OK\r\n", n, n, len(b.mails[n-1]), tag)
		case strings.HasPrefix(up, "UID FETCH"):
			n, _ := strconv.Atoi(strings.Fields(rest)[2])
			m := b.mails[n-1]
			fmt.Fprintf(c, "* %d FETCH (UID %d BODY[] {%d}\r\n%s)\r\n%s OK\r\n", n, n, len(m), m, tag)
		case strings.HasPrefix(up, "UID STORE"):
			n, _ := strconv.Atoi(strings.Fields(rest)[2])
			b.mu.Lock()
			b.seen[n] = true
			b.mu.Unlock()
			fmt.Fprintf(c, "%s OK\r\n", tag)
		case strings.HasPrefix(up, "EXPUNGE"):
			b.deleted = true
			fmt.Fprintf(c, "%s OK\r\n", tag)
		case strings.HasPrefix(up, "LOGOUT"):
			fmt.Fprintf(c, "* BYE\r\n%s OK\r\n", tag)
			return
		default:
			fmt.Fprintf(c, "%s BAD unknown\r\n", tag)
		}
	}
}

func listen(t *testing.T, tlsCfg *tls.Config, serve func(net.Conn)) int {
	t.Helper()
	var ln net.Listener
	var err error
	if tlsCfg != nil {
		ln, err = tls.Listen("tcp", "127.0.0.1:0", tlsCfg)
	} else {
		ln, err = net.Listen("tcp", "127.0.0.1:0")
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go serve(c)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

func newBox() *fakeBox {
	return &fakeBox{user: "orders", pass: `p"ss\word`, mails: []string{mailPlain, mailMultipart}, seen: map[int]bool{}}
}

func TestPOP3(t *testing.T) {
	b := newBox()
	port := listen(t, nil, func(c net.Conn) { servePOP3(b, c) })
	p := Profile{Protocol: "pop3", Host: "127.0.0.1", Port: port, Security: "none", User: "orders", Password: b.pass}
	got, err := Receive(context.Background(), p, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != "uid-1" || got[1].Subject != "Order 7" || !strings.Contains(got[0].Text, ".leading dot") {
		t.Fatalf("natija: %+v", got)
	}
	got, err = Receive(context.Background(), p, Options{Skip: map[string]bool{"uid-1": true}})
	if err != nil || len(got) != 1 || got[0].ID != "uid-2" {
		t.Fatalf("skip: %v %+v", err, got)
	}
	got, err = Receive(context.Background(), p, Options{MaxSize: int64(len(mailPlain)) + 1})
	if err != nil || len(got) != 1 || got[0].ID != "uid-1" {
		t.Fatalf("max_size: %v %d", err, len(got))
	}
	n, err := Check(context.Background(), p)
	if err != nil || n != 2 {
		t.Fatalf("check: %v %d", err, n)
	}
	p.Password = "wrong-secret"
	_, err = Receive(context.Background(), p, Options{})
	if err == nil || strings.Contains(err.Error(), "wrong-secret") {
		t.Fatalf("noto'g'ri parol xatosi parolsiz bo'lishi kerak: %v", err)
	}
	if b.deleted {
		t.Fatal("xat o'chirilmasligi kerak")
	}
}

func TestIMAP(t *testing.T) {
	b := newBox()
	port := listen(t, nil, func(c net.Conn) { serveIMAP(b, c) })
	p := Profile{Protocol: "imap", Host: "127.0.0.1", Port: port, Security: "none", User: "orders", Password: b.pass}
	got, err := Receive(context.Background(), p, Options{Max: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "77:1" || got[0].FromName != "Иван" {
		t.Fatalf("max 1: %+v", got)
	}
	if len(b.seen) != 0 {
		t.Fatal("MarkSeen'siz \\Seen qo'yilmasligi kerak")
	}
	got, err = Receive(context.Background(), p, Options{Skip: map[string]bool{"77:1": true}, MarkSeen: true})
	if err != nil || len(got) != 1 || got[0].ID != "77:2" || len(got[0].Attachments) != 1 || !b.seen[2] {
		t.Fatalf("skip/seen: %v %+v %v", err, got, b.seen)
	}
	n, err := Check(context.Background(), p)
	if err != nil || n != 2 {
		t.Fatalf("check: %v %d", err, n)
	}
	p.Password = "wrong-secret"
	if _, err := Receive(context.Background(), p, Options{}); err == nil || strings.Contains(err.Error(), "wrong-secret") {
		t.Fatalf("noto'g'ri parol: %v", err)
	}
	if b.deleted {
		t.Fatal("xat o'chirilmasligi kerak")
	}
}

func TestIMAP_TLSVerifiesCertificate(t *testing.T) {
	cert, pool := selfSigned(t)
	b := newBox()
	port := listen(t, &tls.Config{Certificates: []tls.Certificate{cert}}, func(c net.Conn) { serveIMAP(b, c) })
	p := Profile{Protocol: "imap", Host: "127.0.0.1", Port: port, User: "orders", Password: b.pass, Timeout: 5 * time.Second}
	if _, err := Receive(context.Background(), p, Options{}); err == nil {
		t.Fatal("ishonchsiz sertifikat rad etilishi kerak")
	}
	old := TLSConfig
	TLSConfig = func(host string) *tls.Config {
		return &tls.Config{ServerName: host, RootCAs: pool, MinVersion: tls.VersionTLS12}
	}
	defer func() { TLSConfig = old }()
	got, err := Receive(context.Background(), p, Options{})
	if err != nil || len(got) != 2 {
		t.Fatalf("tls: %v %d", err, len(got))
	}
}

func TestProfileNormalize(t *testing.T) {
	cases := []struct {
		p    Profile
		port int
		ok   bool
	}{
		{Profile{Protocol: "POP3", Host: "h", User: "u"}, 995, true},
		{Profile{Protocol: "pop3", Security: "none", Host: "h", User: "u"}, 110, true},
		{Profile{Host: "h", User: "u"}, 993, true},
		{Profile{Security: "starttls", Host: "h", User: "u"}, 143, true},
		{Profile{Protocol: "smtp", Host: "h", User: "u"}, 0, false},
		{Profile{Host: "", User: "u"}, 0, false},
		{Profile{Host: "h", User: "u", Password: "a\r\nb"}, 0, false},
	}
	for i, c := range cases {
		err := c.p.Normalize()
		if (err == nil) != c.ok || (c.ok && c.p.Port != c.port) {
			t.Errorf("%d: err=%v port=%d", i, err, c.p.Port)
		}
	}
	if imapMailboxName("Входящие") != "&BBIERQQ+BDQETwRJBDgENQ-" {
		t.Errorf("modified UTF-7: %s", imapMailboxName("Входящие"))
	}
}

func selfSigned(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(c)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pool
}
