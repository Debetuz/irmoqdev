package api

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

// Hodisani öqimayotgan (sekin) mijozga yozuv tarmoq buferi tölgaç turib qoladi (Codex topilmasi, 2026-12-27). Avval bunday
// yozuv çeksiz kutardi: kiriş bekor qilinsa ham oqim yopilmas, mijoz keyin öqiy boşlasa oldingi hodisani olardi.
func TestSQLite_LiveStreamSlowClient(t *testing.T) {
	path := filepath.Join(testutil.TempDir(t), "auth.json")
	var srv *Server
	testServerSQLiteReg(t, liveSchema(t), nil, func(s *Server) { srv, s.AuthPath = s, path })
	left := make(chan struct{}, 8) // oqim handler'i tugadi
	routes := srv.Routes()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		routes.ServeHTTP(w, r)
		if strings.HasSuffix(r.URL.Path, "/events") {
			left <- struct{}{}
		}
	}))
	t.Cleanup(ts.Close)
	const pw = "correct-horse-1"
	call := func(method, p, token string, body any, want int) map[string]any {
		t.Helper()
		code, m := rbacCall(t, method, ts.URL+"/api/v1/"+p, token, body)
		if code != want {
			t.Fatalf("%s %s: %d %v, kutilgan %d", method, p, code, m, want)
		}
		return m
	}
	call("POST", "users", "", map[string]any{"name": "slboss", "password": pw}, http.StatusCreated)
	ended := func(what string, within time.Duration) {
		t.Helper()
		select {
		case <-left:
		case <-time.After(within):
			t.Errorf("%s: oqim %v içida tugamadi", what, within)
		}
	}

	const size = 1 << 20
	stuck := func(token string) net.Conn { // oqimni oçadi, "ready" ni oladi va öqimay qöyadi
		t.Helper()
		c, err := net.Dial("tcp", strings.TrimPrefix(ts.URL, "http://"))
		if err != nil {
			t.Fatal(err)
		}
		_ = c.(*net.TCPConn).SetReadBuffer(4096)
		fmt.Fprintf(c, "GET /api/v1/events HTTP/1.1\r\nHost: x\r\nAuthorization: Bearer %s\r\n\r\n", token)
		buf := make([]byte, 1)
		for got := ""; !strings.Contains(got, "ready"); got += string(buf) {
			if _, err := c.Read(buf); err != nil {
				t.Fatal(err)
			}
		}
		for range liveBuffer / 2 { // hodisalar bufer va navbatdan köp
			srv.live.publish(liveEvent{Type: "notify", Data: map[string]any{"message": strings.Repeat("x", size)}})
		}
		time.Sleep(300 * time.Millisecond)
		return c
	}

	// 1. Kiriş bekor qilindi: turib qolgan yozuv ham darhol uziladi.
	token := rbacLogin(t, ts.URL, "slboss", pw)
	c := stuck(token)
	defer c.Close()
	call("POST", "auth/logout", token, nil, http.StatusOK)
	ended("bekor qilingan kiriş", 3*time.Second)
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	got, _ := io.Copy(io.Discard, c)
	if got > int64(liveBuffer/2)*size*3/4 {
		t.Errorf("bekor qilingandan keyin deyarli hammasi keldi: %d bayt", got)
	}

	// 2. Kiriş joyida, lekin mijoz öqimaydi: yozuv muddati tugaydi.
	srv.live.mu.Lock()
	srv.live.writeWait = 500 * time.Millisecond
	srv.live.mu.Unlock()
	token = rbacLogin(t, ts.URL, "slboss", pw)
	c2 := stuck(token)
	defer c2.Close()
	ended("öqimaydigan mijoz", 5*time.Second)

	// 3. Öqiydigan mijoz: muddat navbatdagi yozuvga ham, oqimdan keyin şu ulanişda kelgan sörovga ham xalaqit bermaydi.
	hc := &http.Client{Transport: &http.Transport{MaxConnsPerHost: 1}}
	defer hc.CloseIdleConnections()
	get := func(p, token string) *http.Response {
		t.Helper()
		req, _ := http.NewRequest("GET", ts.URL+"/api/v1/"+p, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := hc.Do(req)
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		return resp
	}
	other := rbacLogin(t, ts.URL, "slboss", pw)
	token = rbacLogin(t, ts.URL, "slboss", pw)
	stream := get("events", token)
	time.Sleep(700 * time.Millisecond)
	srv.live.publish(liveEvent{Type: "notify", Data: map[string]any{"message": "keçikkan"}})
	time.Sleep(100 * time.Millisecond)
	call("POST", "auth/logout", token, nil, http.StatusOK)
	raw, err := io.ReadAll(stream.Body)
	if err != nil || !strings.Contains(string(raw), "keçikkan") {
		t.Errorf("öqiydigan mijoz oqimi toza tugaşi kerak: %q %v", raw, err)
	}
	ended("öqiydigan mijoz", time.Second)
	time.Sleep(700 * time.Millisecond)
	if resp := get("auth/me", other); resp.StatusCode != http.StatusOK {
		t.Errorf("şu ulanişdagi keyingi sörov: %d", resp.StatusCode)
	}
}
