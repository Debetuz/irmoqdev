package ws

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func serve(t *testing.T, f func(*Conn)) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := Accept(w, r)
		if err != nil {
			return
		}
		defer c.CloseNow()
		f(c)
	}))
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http")
}

func dial(t *testing.T, u string) *Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	c, err := Dial(ctx, u+"/a%20b?key=x", http.Header{"Origin": {"http" + strings.TrimPrefix(u, "ws")}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.CloseNow)
	return c
}

func TestEcho(t *testing.T) {
	u := serve(t, func(c *Conn) {
		for {
			text, b, err := c.Read(context.Background())
			if err != nil {
				return
			}
			c.Write(context.Background(), text, b)
		}
	})
	c := dial(t, u)
	for _, n := range []int{0, 1, 125, 126, 65535, 65536, 300000} {
		for _, text := range []bool{true, false} {
			in := bytes.Repeat([]byte("a"), n)
			if err := c.Write(t.Context(), text, in); err != nil {
				t.Fatal(err)
			}
			gotText, out, err := c.Read(t.Context())
			if err != nil || gotText != text || !bytes.Equal(in, out) {
				t.Fatalf("n=%d text=%v: %v %d %v", n, text, gotText, len(out), err)
			}
		}
	}
}

// Bölaklangan xabar va orasidagi ping: bitta xabar böladi, pong qaytadi.
func TestFragmentsAndPing(t *testing.T) {
	pong := make(chan []byte, 1)
	u := serve(t, func(c *Conn) {
		c.c.Write([]byte{opText, 2, 'a', 'b', 0x80 | opPing, 1, 'p', 0x80 | opCont, 1, 'c'})
		h, err := readHeader(c.br)
		if err != nil || h.op != opPong {
			return
		}
		p := make([]byte, h.size)
		io.ReadFull(c.br, p)
		h.unmask(p)
		pong <- p
	})
	c := dial(t, u)
	if _, b, err := c.Read(t.Context()); err != nil || string(b) != "abc" {
		t.Fatalf("%q %v", b, err)
	}
	if p := <-pong; string(p) != "p" {
		t.Fatalf("pong %q", p)
	}
}

func TestCloseCode(t *testing.T) {
	u := serve(t, func(c *Conn) { c.Close(CodeBadPayload, "language") })
	_, _, err := dial(t, u).Read(t.Context())
	var ce *CloseError
	if !errors.As(err, &ce) || ce.Code != CodeBadPayload || ce.Reason != "language" {
		t.Fatalf("%v", err)
	}
}

func TestReadCancel(t *testing.T) {
	u := serve(t, func(c *Conn) { c.Read(context.Background()) })
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, _, err := dial(t, u).Read(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("%v", err)
	}
}

func TestLimitAndMask(t *testing.T) {
	// 1 TB deb eʼlon qilingan kadr xotira olmaydi, darhol rad etiladi.
	u := serve(t, func(c *Conn) {
		c.c.Write([]byte{0x80 | opBinary, 127, 0, 0, 1, 0, 0, 0, 0, 0})
		c.Read(context.Background())
	})
	if _, _, err := dial(t, u).Read(t.Context()); err == nil || !strings.Contains(err.Error(), "juda katta") {
		t.Fatalf("%v", err)
	}
	u = serve(t, func(c *Conn) {
		c.c.Write([]byte{0x80 | opText, 0x81, 1, 2, 3, 4, 'a' ^ 1})
		c.Read(context.Background())
	})
	if _, _, err := dial(t, u).Read(t.Context()); err == nil || !strings.Contains(err.Error(), "niqob") {
		t.Fatalf("%v", err)
	}
}

func TestDialErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "API key not valid", 403) }))
	defer srv.Close()
	_, err := Dial(t.Context(), "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	var se *StatusError
	if !errors.As(err, &se) || se.Code != 403 || !strings.Contains(se.Body, "API key") {
		t.Fatalf("%v", err)
	}
	if _, err := Dial(t.Context(), "http://x?key=SECRET\x7f", nil); err == nil || strings.Contains(err.Error(), "SECRET") {
		t.Fatalf("%v", err)
	}
	l, _ := net.Listen("tcp", "127.0.0.1:0") // ulanadi, javob bermaydi
	defer l.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := Dial(ctx, "ws://"+l.Addr().String(), nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("%v", err)
	}
}

func TestAcceptOrigin(t *testing.T) {
	u := serve(t, func(*Conn) {})
	for _, o := range []string{"", "http://yomon.example"} {
		h := http.Header{}
		if o != "" {
			h.Set("Origin", o)
		}
		var se *StatusError
		if _, err := Dial(t.Context(), u, h); !errors.As(err, &se) || se.Code != 403 {
			t.Fatalf("origin %q: %v", o, err)
		}
	}
}

func FuzzRead(f *testing.F) {
	f.Add([]byte{0x81, 1, 'a'})
	f.Add([]byte{0x01, 1, 'a', 0x80, 0})
	f.Add([]byte{0x88, 2, 3, 0xE8})
	f.Add([]byte{0x82, 127, 0xFF, 0, 0, 0, 0, 0, 0, 1})
	f.Fuzz(func(t *testing.T, b []byte) {
		c := &Conn{c: nullConn{}, br: bufio.NewReader(bytes.NewReader(b)), client: true, limit: 1 << 16}
		for {
			_, d, err := c.read()
			if err != nil {
				return
			}
			if len(d) > 1<<16 {
				t.Fatal("çegaradan katta")
			}
		}
	})
}

type nullConn struct{ net.Conn }

func (nullConn) Write(b []byte) (int, error)       { return len(b), nil }
func (nullConn) Close() error                      { return nil }
func (nullConn) SetWriteDeadline(time.Time) error  { return nil }
func (nullConn) SetReadDeadline(t time.Time) error { return nil }
