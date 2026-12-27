package auth

import (
	"testing"
	"time"
)

// Peek sessiya muddatini uzaytirmaydi: oçiq turgan jonli oqim foydalanuvçi faolligi emas.
func TestPeekDoesNotExtend(t *testing.T) {
	m := NewManager(time.Hour)
	tok, err := m.CreateSession("a")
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
}
