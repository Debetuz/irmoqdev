package api

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

// Urinişlar jadvali çegaradan oşmaydi, eskirgan yozuv öçadi, uzilgan sörov joy band qilmaydi (0.70.0 ning Codex tekşiruvi, 22 va 24).
func TestLoginLimiter_Bounded(t *testing.T) {
	now := time.Date(2026, 5, 1, 9, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	ctx := context.Background()
	var l loginLimiter
	fail := func(key string, n int) {
		t.Helper()
		for range n {
			slot, _ := l.begin(ctx, key, "u", clock)
			if slot == nil {
				t.Fatalf("%s: joy berilmadi", key)
			}
			slot.fail(now)
		}
	}
	fail("bloklangan", loginMaxFailures)
	now = now.Add(time.Second)
	for i := range loginMaxTracked + 50 {
		now = now.Add(time.Millisecond)
		fail(fmt.Sprintf("m%d", i), 1)
	}
	if n := len(l.byIP); n > loginMaxTracked {
		t.Errorf("yozuvlar: %d, çegara %d", n, loginMaxTracked)
	}
	if _, ok := l.blocked("bloklangan", now); !ok {
		t.Error("joy böşatiş uçun bloklangan yozuv öçdi")
	}
	if l.byIP["m0"] != nil || l.byIP[fmt.Sprintf("m%d", loginMaxTracked+49)] == nil {
		t.Error("eng eski yozuv öçib, yangisi qolişi kerak")
	}
	// Vaqt ötdi: keyingi yangi manzil eskirganlarini tozalaydi, çegaraga yetişi şart emas.
	now = now.Add(loginWindow + loginBlockFor)
	fail("yangi", 1)
	if n := len(l.byIP); n != 1 {
		t.Errorf("eskirgan yozuvlar qoldi: %d", n)
	}
	// Blok tugagandan keyingi töğri parol yozuvni öçiradi.
	l = loginLimiter{}
	fail("a", loginMaxFailures)
	now = now.Add(loginBlockFor + time.Second)
	slot, _ := l.begin(ctx, "a", "u", clock)
	if slot == nil {
		t.Fatal("blok tugadi, joy berilmadi")
	}
	slot.success()
	if len(l.byIP) != 0 {
		t.Errorf("kirişdan keyin yozuv qoldi: %+v", l.byIP["a"])
	}
	gone, cancel := context.WithCancel(ctx)
	cancel()
	if slot, _ := l.begin(gone, "a", "u", clock); slot != nil || len(l.byIP) != 0 {
		t.Error("uzilgan sörovga joy berildi")
	}
}

// Hisob öçirilib, şu login bilan yangisi oçilsa, eski hisobning parol taxminlari uçun qöyilgan blok unga ötmaydi (Codex 23).
func TestSQLite_NewAccountNotBlocked(t *testing.T) {
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	path := filepath.Join(testutil.TempDir(t), "auth.json")
	ts := testServerSQLiteReg(t, errInfoReg(t), func() time.Time { return now }, func(s *Server) { s.AuthPath = path })
	api := ts.URL + "/api/v1/"
	call := func(method, path, tok string, body any, want int) {
		t.Helper()
		if code, m := rbacCall(t, method, api+path, tok, body); code != want {
			t.Fatalf("%s %s: %d %v, kutilgan %d", method, path, code, m, want)
		}
	}
	const pw = "correct-horse-1"
	call("POST", "auth/setup", "", map[string]string{"username": "boss", "password": pw}, http.StatusOK)
	boss := rbacLogin(t, ts.URL, "boss", pw)
	create := func() string {
		t.Helper()
		call("POST", "users", boss, map[string]any{"name": "ali", "password": pw, "admin": true}, http.StatusCreated)
		return rbacLogin(t, ts.URL, "ali", pw)
	}
	tok := create()
	guess := map[string]string{"old_password": "guess-1234", "new_password": "new-pass-123"}
	for range loginMaxFailures {
		call("POST", "auth/password", tok, guess, http.StatusUnauthorized)
	}
	call("DELETE", "users/ali", boss, nil, http.StatusNoContent)
	tok = create()
	call("POST", "auth/password", tok, guess, http.StatusUnauthorized) // 429 emas: bu boşqa hisob
}
