package launcher

import (
	"errors"
	"net/http"
	"os"
	"sync"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// Bir vaqtda yuborilgan notöğri parollarning çegaradan ortig'i tekşirilmaydi (api/login_parallel_test.go bilan bir xil).
func TestLauncherLogin_ParallelGuesses(t *testing.T) {
	s := loginTestServer(t)
	hash, err := bcrypt.GenerateFromPassword([]byte("secret-pass"), bcrypt.DefaultCost) // haqiqiy narx: MinCost'da sörovlar ustma-ust tuşmaydi
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(os.Remove(authFile(t)), saveAuthConfig(&AuthConfig{PasswordHash: string(hash)})); err != nil {
		t.Fatal(err)
	}
	codes := parallelLogins(s, 60, `{"password":"wrong-pass"}`)
	if codes[http.StatusUnauthorized] != loginMaxFailures || codes[http.StatusTooManyRequests] != 60-loginMaxFailures {
		t.Errorf("tekşirilgan urinişlar: %v, kutilgan %d ta 401, qolgani 429", codes, loginMaxFailures)
	}
}

// Töğri parol bilan birga kirganlar rad etilmaydi: navbat kutiladi, hisobda band joy qolmaydi.
func TestLauncherLogin_ParallelSuccess(t *testing.T) {
	s := loginTestServer(t)
	if codes := parallelLogins(s, 40, `{"password":"secret-pass"}`); codes[http.StatusOK] != 40 {
		t.Errorf("birga kiriş: %v, hammasi 200 kutilgan", codes)
	}
	if len(s.login.byIP) != 0 {
		t.Errorf("kirişlardan keyin hisob qoldi: %d", len(s.login.byIP))
	}
}

// Töğri parol avvalgi xatolarni keçiradi: 4 ta xato, kiriş, yana 4 ta xato - blok yöq.
func TestLauncherLogin_SuccessClearsFailures(t *testing.T) {
	s := loginTestServer(t)
	for round := 0; round < 2; round++ {
		for i := 0; i < loginMaxFailures-1; i++ {
			if rec := launcherLogin(s, `{"password":"wrong-pass"}`); rec.Code != http.StatusUnauthorized {
				t.Fatalf("%d-davra, uriniş %d: %d", round, i, rec.Code)
			}
		}
		if rec := launcherLogin(s, `{"password":"secret-pass"}`); rec.Code != http.StatusOK {
			t.Fatalf("%d-davra, töğri parol: %d", round, rec.Code)
		}
	}
}

func parallelLogins(s *Server, n int, body string) map[int]int {
	var wg sync.WaitGroup
	var mu sync.Mutex
	codes, start := map[int]int{}, make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			rec := launcherLogin(s, body)
			mu.Lock()
			codes[rec.Code]++
			mu.Unlock()
		}()
	}
	close(start)
	wg.Wait()
	return codes
}
