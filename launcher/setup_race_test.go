package launcher

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// Parolni birinçi marta bir vaqtda ikki kişi qöysa, bittasi yutadi va aynan uning paroli işlaydi. Ilgari ikkalasiga ham
// "qöyildi" deyilar, kirişga esa oxirgi yozilgani yarar edi.
func TestLauncherSetup_Race(t *testing.T) {
	s := loginTestServer(t)
	if err := os.Remove(authFile(t)); err != nil {
		t.Fatal(err)
	}
	h := []http.Handler{s.Routes(), (&Server{}).Routes()} // Launcher ikki nusxada oçiq: qulf har birida öziniki, fayl bitta
	const n = 6
	codes := make([]int, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/api/auth/setup", strings.NewReader(`{"password":"`+setupPass(i)+`"}`))
			rec := httptest.NewRecorder()
			h[i%2].ServeHTTP(rec, req)
			codes[i] = rec.Code
		}()
	}
	close(start)
	wg.Wait()
	winner := -1
	for i, c := range codes {
		switch {
		case c == http.StatusOK && winner < 0:
			winner = i
		case c == http.StatusConflict:
		default:
			t.Fatalf("javoblar: %v, bitta 200 va qolgani 409 kutilgandi", codes)
		}
	}
	if winner < 0 {
		t.Fatalf("heç kim parol qöya olmadi: %v", codes)
	}
	cfg, err := loadAuthConfig()
	if err != nil || cfg == nil {
		t.Fatalf("parol fayli: %v %v", cfg, err)
	}
	if bcrypt.CompareHashAndPassword([]byte(cfg.PasswordHash), []byte(setupPass(winner))) != nil {
		t.Error("saqlangan parol 200 olgan sörovniki emas")
	}
}

func setupPass(i int) string { return "parol-raqam-" + string(rune('a'+i)) }

// endless - tugamaydigan JSON matni: çegara bölmasa, xotira tugaguniça öqiladi.
type endless struct{ read int }

var errTooMuch = errors.New("çegaradan keyin ham öqilyapti")

func (e *endless) Read(p []byte) (int, error) {
	if e.read > 32<<20 {
		return 0, errTooMuch
	}
	n := 0
	if e.read == 0 {
		n = copy(p, `{"name":"`)
	}
	for ; n < len(p); n++ {
		p[n] = 'a'
	}
	e.read += n
	return n, nil
}

func TestLauncher_BodyLimit(t *testing.T) {
	s := loginTestServer(t)
	if err := os.Remove(authFile(t)); err != nil {
		t.Fatal(err)
	}
	s.Store, s.Manager = NewStore(filepath.Join(t.TempDir(), "launcher.json")), &Manager{}
	h := s.Routes()
	for _, c := range []struct{ method, path string }{{http.MethodPost, "/api/bases"}, {http.MethodPut, "/api/bases/x"}} {
		body := &endless{}
		req := httptest.NewRequest(c.method, "http://127.0.0.1"+c.path, io.NopCloser(body))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusRequestEntityTooLarge || body.read > 2<<20 {
			t.Errorf("%s %s: %d, öqilgani %d bayt; 413 va 1 MB atrofi kutilgandi", c.method, c.path, rec.Code, body.read)
		}
	}
}
