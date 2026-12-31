package auth

import (
	"testing"
	"time"
)

// Peek sessiya muddatini uzaytirmaydi: oçiq turgan jonli oqim foydalanuvçi faolligi emas.
func TestPeekDoesNotExtend(t *testing.T) {
	m := NewManager(time.Hour)
	tok, err := m.CreateSession("a", "v1")
	if err != nil {
		t.Fatal(err)
	}
	end := time.Now().Add(time.Minute)
	m.sessions[tok] = Session{Username: "a", ExpiresAt: end}
	if s, ok := m.Peek(tok); !ok || s.Username != "a" || !m.sessions[tok].ExpiresAt.Equal(end) {
		t.Errorf("Peek: %v %v, muddat %v", s, ok, m.sessions[tok].ExpiresAt)
	}
	if _, ok := m.GetSession(tok); !ok || !m.sessions[tok].ExpiresAt.After(end) {
		t.Error("GetSession muddatni uzaytirişi kerak")
	}
	m.sessions[tok] = Session{Username: "a", ExpiresAt: time.Now().Add(-time.Second)}
	if _, ok := m.Peek(tok); ok {
		t.Error("muddati ötgan sessiya amalda deb qaytdi")
	}
	if len(m.sessions) != 0 {
		t.Error("muddati ötgan sessiya xotirada qoldi")
	}
}

// Sessiya kiriş maʼlumotiga bog'langan: yangi parolga faqat Restamp ötkazadi.
func TestSessionStamp(t *testing.T) {
	m := NewManager(time.Hour)
	tok, err := m.CreateSession("a", "v1")
	if err != nil {
		t.Fatal(err)
	}
	holds := func(want map[string]bool) {
		t.Helper()
		s, ok := m.Peek(tok)
		for stamp, w := range want {
			if !ok || s.Holds(stamp) != w {
				t.Errorf("Holds(%q) = %v, kutilgan %v", stamp, s.Holds(stamp), w)
			}
		}
	}
	holds(map[string]bool{"v1": true, "v2": false, "": false})
	m.Restamp(tok, "v2")
	holds(map[string]bool{"v1": true, "v2": true, "v3": false, "": false})
	m.Restamp(tok, "v3")
	holds(map[string]bool{"v1": false, "v2": true, "v3": true})
	m.Restamp(tok, "v4")() // yozilmadi: diskda v3 qolgan, neça marta urinilmasin
	m.Restamp(tok, "v5")()
	holds(map[string]bool{"v3": true, "v4": false, "v5": false})
	m.Restamp("yöq", "v3")()
	if len(m.sessions) != 1 {
		t.Errorf("Restamp yöq sessiyani yaratdi: %v", m.sessions)
	}
}
