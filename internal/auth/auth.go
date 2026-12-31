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
	// stamp - kiriş maʼlumotining (hisob va parol) belgisi: u almaşsa sessiya yaroqsiz, uni öçiriş esdan çiqsa ham.
	// prev - Restamp'dan oldingisi: yangi parol faylga yozilguniça ham joriy sessiya uzilmasin.
	stamp, prev string
}

// Holds - sessiya şu kiriş maʼlumoti bilan oçilganmi.
func (s Session) Holds(stamp string) bool { return s.stamp == stamp || s.prev == stamp }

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

// CreateSession - stamp: kiriş tekşirilgan maʼlumotning belgisi (Holds bilan soliştiriladi).
func (m *Manager) CreateSession(username, stamp string) (string, error) {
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
		stamp:     stamp,
		prev:      stamp,
	}
	return token, nil
}

// Restamp - foydalanuvçi parolini özi almaştirdi: joriy sessiyasi yangi maʼlumotga bog'lanadi. Fayl yozilişidan oldin
// çaqiriladi; token boş yoki sessiya bölmasa heç narsa qilmaydi. undo - fayl yozilmasa çaqiriladi: sessiya diskda qolgan
// maʼlumotga qaytadi (aks holda ikkinçi muvaffaqiyatsiz uriniş uni siqib çiqarardi).
func (m *Manager) Restamp(token, stamp string) (undo func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	old, ok := m.sessions[token]
	if !ok {
		return func() {}
	}
	set := func(stamp, prev string) {
		if s, ok := m.sessions[token]; ok { // muddati şu orada uzaytirilgan yoki sessiya öçirilgan bölişi mumkin
			s.stamp, s.prev = stamp, prev
			m.sessions[token] = s
		}
	}
	set(stamp, old.stamp)
	return func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		set(old.stamp, old.prev)
	}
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
	if ok && time.Now().After(s.ExpiresAt) {
		delete(m.sessions, token)
		return Session{}, false
	}
	return s, ok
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
