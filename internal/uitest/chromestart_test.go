package uitest

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeChromeEnv - test dasturining özi Chrome örnida işlaydi (TestMain). Qiymati - fayl: undagi belgilar soniça
// işga tuşiş xato bilan tugaydi, fayl böşagaç DevTools porti oçiladi.
const fakeChromeEnv = "IRMOQ_UITEST_FAKE_CHROME"

func fakeChrome(state string) int {
	left, err := os.ReadFile(state)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 4
	}
	if len(left) > 0 {
		if err := os.WriteFile(state, left[1:], 0o600); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 4
		}
		fmt.Fprintln(os.Stderr, "soxta Chrome: ekran topilmadi")
		return 3
	}
	var dir string
	for _, a := range os.Args {
		if d, ok := strings.CutPrefix(a, "--user-data-dir="); ok {
			dir = d
		}
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 4
	}
	port := fmt.Sprintf("%d\n/devtools/browser/soxta", ln.Addr().(*net.TCPAddr).Port)
	if err := os.WriteFile(filepath.Join(dir, "DevToolsActivePort"), []byte(port), 0o600); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 4
	}
	c, err := ln.Accept()
	if err != nil {
		return 4
	}
	r := bufio.NewReader(c)
	if _, err := http.ReadRequest(r); err != nil {
		return 4
	}
	fmt.Fprint(c, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n")
	_, _ = io.ReadFull(r, make([]byte, 1)) // birinçi buyruq (Browser.close) yoki uzilgan ulaniş
	_ = c.Close()
	return 0
}

// startFake - failures marta yiqiladigan Chrome bilan startChrome; left - işlatilmay qolgan xatolar soni.
func startFake(t *testing.T, failures int) (b *chrome, left int, err error) {
	t.Helper()
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(t.TempDir(), "holat")
	if err := os.WriteFile(state, []byte(strings.Repeat("x", failures)), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakeChromeEnv, state)
	b, err = startChrome(bin)
	rest, readErr := os.ReadFile(state)
	if readErr != nil {
		t.Fatal(readErr)
	}
	return b, len(rest), err
}

// 2027-01-02: CI runner'ida Chrome bir marta işga tuşmadi va brauzer testlarining hammasi yurmay qoldi.
func TestStartChrome_SecondTry(t *testing.T) {
	b, left, err := startFake(t, 1)
	if err != nil {
		t.Fatalf("ikkinçi urinişda oçilişi kerak edi: %v", err)
	}
	b.stop()
	if left != 0 {
		t.Fatalf("birinçi uriniş yiqilmagan, tekşiruv böş: %d", left)
	}
	if _, err := os.Stat(b.dir); !os.IsNotExist(err) {
		t.Errorf("profil papkasi qolib ketdi: %s (%v)", b.dir, err)
	}
}

// Umuman işga tuşmaydigan Chrome - xato, sababi bilan: çiqiş kodi va Chrome'ning öz xabari.
func TestStartChrome_Broken(t *testing.T) {
	b, left, err := startFake(t, 5)
	if err == nil {
		b.stop()
		t.Fatal("işga tuşmaydigan Chrome xato bermadi")
	}
	if left != 5-chromeTries {
		t.Errorf("urinişlar soni: %d, kutilgan %d", 5-left, chromeTries)
	}
	for _, want := range []string{"exit status 3", "soxta Chrome: ekran topilmadi"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("xatoda %q yöq: %v", want, err)
		}
	}
}

// Chrome portni oçdi, lekin javob bermadi: uriniş xato bilan tugaydi, abadiy kutmaydi. Javob bergan ulanişda esa muddat qolmaydi.
func TestWSDial_Handshake(t *testing.T) {
	old := wsHandshake
	wsHandshake = 300 * time.Millisecond
	defer func() { wsHandshake = old }()
	for _, answers := range []bool{false, true} {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = l.Close() }()
		go func() {
			c, err := l.Accept()
			if err != nil || !answers {
				return // ulaniş oçiq qoladi, javob yöq
			}
			if _, err := http.ReadRequest(bufio.NewReader(c)); err != nil {
				return
			}
			_, _ = io.WriteString(c, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n")
			time.Sleep(2 * wsHandshake)
			_, _ = c.Write([]byte{0x81, 2, '{', '}'})
		}()
		type reply struct {
			text string
			err  error
		}
		got := make(chan reply, 1)
		go func() {
			w, err := wsDial("ws://" + l.Addr().String() + "/devtools")
			if err != nil {
				got <- reply{err: err}
				return
			}
			b, err := w.read()
			got <- reply{string(b), err}
		}()
		select {
		case r := <-got:
			if answers != (r.err == nil && r.text == "{}") {
				t.Errorf("javob beradi=%v: %q %v", answers, r.text, r.err)
			}
		case <-time.After(5 * time.Second):
			t.Errorf("javob beradi=%v: urindi, qaytmadi", answers)
		}
	}
}
