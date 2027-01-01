package api

import (
	"fmt"
	"net/http"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

// Bir vaqtda yuborilgan notöğri kirişlarning çegaradan ortig'i parolni tekşirmaydi (2027-01-01 sinovi: 150 tadan 26 tasi
// tekşirilardi).
func TestLogin_ParallelGuesses(t *testing.T) {
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	s := loginServer(t, &now)
	codes := parallelLogins(s, 60, `{"username":"ali","password":"wrong-pass"}`)
	if codes[http.StatusUnauthorized] != loginMaxFailures || codes[http.StatusTooManyRequests] != 60-loginMaxFailures {
		t.Errorf("tekşirilgan urinişlar: %v, kutilgan %d ta 401, qolgani 429", codes, loginMaxFailures)
	}
}

// Bitta IP ortidan köp kişi birga kirsa, hammasi kiradi: navbat kutiladi, 429 yöq.
func TestLogin_ParallelSuccess(t *testing.T) {
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	s := loginServer(t, &now)
	if codes := parallelLogins(s, 40, `{"username":"ali","password":"secret-pass"}`); codes[http.StatusOK] != 40 {
		t.Errorf("birga kiriş: %v, hammasi 200 kutilgan", codes)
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
			rec := postLogin(s, body)
			mu.Lock()
			codes[rec.Code]++
			mu.Unlock()
		}()
	}
	close(start)
	wg.Wait()
	return codes
}

// Oçiq sessiya bilan eski parol yoki ikki bosqiçli kodni çeksiz taxmin qilib bölmaydi; hisob böyiça sanaladi.
func TestSQLite_PasswordAndCodeGuessesLimited(t *testing.T) {
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	path := filepath.Join(testutil.TempDir(t), "auth.json")
	ts := testServerSQLiteReg(t, errInfoReg(t), func() time.Time { return now }, func(s *Server) { s.AuthPath = path })
	base := ts.URL + "/api/v1/auth/"
	const pw = "correct-horse-1"
	if code, m := rbacCall(t, "POST", base+"setup", "", map[string]string{"username": "boss", "password": pw}); code != http.StatusOK {
		t.Fatalf("setup: %d %v", code, m)
	}
	tok := rbacLogin(t, ts.URL, "boss", pw)
	if code, m := rbacCall(t, "POST", base+"totp/setup", tok, map[string]any{}); code != http.StatusOK {
		t.Fatalf("totp/setup: %d %v", code, m)
	}
	for _, c := range []struct {
		path string
		body map[string]string
	}{
		{"password", map[string]string{"old_password": "guess-1234", "new_password": "new-pass-123"}},
		{"totp/enable", map[string]string{"code": "000000"}},
	} {
		now = now.Add(loginWindow + loginBlockFor + time.Second)
		for i := 0; i < loginMaxFailures; i++ {
			if code, m := rbacCall(t, "POST", base+c.path, tok, c.body); code != http.StatusUnauthorized {
				t.Fatalf("%s, uriniş %d: %d %v", c.path, i, code, m)
			}
		}
		if code, m := rbacCall(t, "POST", base+c.path, tok, c.body); code != http.StatusTooManyRequests || fmt.Sprint(m["code"]) != "rate_limited" {
			t.Errorf("%s: %d xatodan keyin 429 rate_limited kutilgan: %d %v", c.path, loginMaxFailures, code, m)
		}
	}
	now = now.Add(loginBlockFor + time.Second)
	if code, m := rbacCall(t, "POST", base+"password", tok, map[string]string{"old_password": pw, "new_password": "new-pass-123"}); code != http.StatusOK {
		t.Errorf("blokdan keyin parol almaştiriş: %d %v", code, m)
	}
}
