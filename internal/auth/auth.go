package auth

import (
	"crypto/rand"
	"encoding/base64"
	"sync"
	"time"
)

type Session struct {
	Username  string
	ExpiresAt time.Time
}

type Manager struct {
	mu       sync.Mutex
	sessions map[string]Session
	ttl      time.Duration
}

func NewManager(ttl time.Duration) *Manager {
	return &Manager{
		sessions: make(map[string]Session),
		ttl:      ttl,
	}
}

func (m *Manager) CreateSession(username string) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions[token] = Session{
		Username:  username,
		ExpiresAt: time.Now().Add(m.ttl),
	}
	return token, nil
}

func (m *Manager) GetSession(token string) (Session, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[token]
	if !ok {
		return Session{}, false
	}
	if time.Now().After(s.ExpiresAt) {
		delete(m.sessions, token)
		return Session{}, false
	}
	// Vaqtini uzaytirish (sliding window)
	s.ExpiresAt = time.Now().Add(m.ttl)
	m.sessions[token] = s
	return s, true
}

// Peek - sessiya hali amaldami. GetSession'dan farqi: muddatini uzaytirmaydi (oçiq turgan jonli oqim foydalanuvçi
// faolligi emas, u sessiyani çeksiz uşlab turmasin).
func (m *Manager) Peek(token string) (Session, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[token]
	return s, ok && !time.Now().After(s.ExpiresAt)
}

func (m *Manager) DeleteSession(token string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, token)
}

// DeleteUserSessions - foydalanuvçining keep'dan boşqa hamma sessiyasini öçiradi (keep boş bölsa - hammasini).
// Parol almaşganda yoki administrator tiklaganda çaqiriladi: eski parol bilan oçilgan kirişlar qolmasligi kerak.
func (m *Manager) DeleteUserSessions(username, keep string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for token, s := range m.sessions {
		if s.Username == username && token != keep {
			delete(m.sessions, token)
			n++
		}
	}
	return n
}
