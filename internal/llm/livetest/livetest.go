// Package livetest - testlar uçun soxta Gemini Live serveri: llm va telefon testlari bitta soxta modeldan foydalanadi.
package livetest

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/internal/ws"
)

// Wait - kutişning eng uzoq vaqti: faqat yiqilgan testda sezilgani uçun yuklangan kompyuterga yetadigan qilib olingan.
const Wait = 30 * time.Second

// Server - soxta model serveri. NoLang - nutq kodini qabul qilmaydi (1007); Status - ulanişga şu HTTP kod qaytadi.
type Server struct {
	*httptest.Server
	Conn   chan *Session
	NoLang bool
	Status int

	mu     sync.Mutex
	setups []map[string]any
}

// Session - bitta ulangan suhbat.
type Session struct {
	c     *ws.Conn
	in    chan map[string]any // ovozdan boşqa xabarlar
	mu    sync.Mutex
	heard []int16
	n     int
}

// New - server; test tugaganda yopiladi.
func New(t testing.TB) *Server {
	f := &Server{Conn: make(chan *Session, 10)}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.Close)
	return f
}

// WS - LiveConfig.BaseURL uçun manzil.
func (f *Server) WS() string { return "ws" + strings.TrimPrefix(f.Server.URL, "http") }

// Setups - kelgan sozlamalar (JSON).
func (f *Server) Setups() []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]map[string]any{}, f.setups...)
}

func (f *Server) serve(w http.ResponseWriter, r *http.Request) {
	if f.Status != 0 {
		http.Error(w, "x", f.Status)
		return
	}
	r.Header.Set("Origin", "http://"+r.Host) // ws.Accept brauzer uçun: Origin şart
	c, err := ws.Accept(w, r)
	if err != nil {
		return
	}
	defer c.CloseNow()
	s := &Session{c: c, in: make(chan map[string]any, 200)}
	defer close(s.in)
	ctx := context.Background()
	for first := true; ; first = false {
		_, b, err := c.Read(ctx)
		if err != nil {
			return
		}
		var m map[string]any
		json.Unmarshal(b, &m)
		if first {
			f.mu.Lock()
			f.setups = append(f.setups, m)
			f.mu.Unlock()
			if f.NoLang && strings.Contains(string(b), "languageCode") {
				c.Close(ws.CodeBadPayload, "Unsupported language code")
				return
			}
			s.Send(map[string]any{"setupComplete": map[string]any{}})
			f.Conn <- s
			continue
		}
		if ri, ok := m["realtimeInput"].(map[string]any); ok && ri["audio"] != nil {
			raw, _ := base64.StdEncoding.DecodeString(ri["audio"].(map[string]any)["data"].(string))
			s.mu.Lock()
			for i := 0; i+1 < len(raw); i += 2 {
				s.heard = append(s.heard, int16(binary.LittleEndian.Uint16(raw[i:])))
			}
			s.mu.Unlock()
			continue
		}
		s.in <- m
	}
}

// Accept - navbatdagi ulangan suhbat.
func (f *Server) Accept(t testing.TB) *Session {
	t.Helper()
	select {
	case s := <-f.Conn:
		return s
	case <-time.After(Wait):
		t.Fatal("modelga ulanmadi")
		return nil
	}
}

func (s *Session) Send(m any) {
	b, _ := json.Marshal(m)
	s.c.Write(context.Background(), false, b) // haqiqiy server binar kadr yuboradi
}

func (s *Session) Content(c map[string]any) { s.Send(map[string]any{"serverContent": c}) }

// Say - robot gapi: ovoz (24 kHz) va matni.
func (s *Session) Say(text string, pcm []int16) {
	if len(pcm) > 0 {
		b := make([]byte, 2*len(pcm))
		for i, v := range pcm {
			binary.LittleEndian.PutUint16(b[2*i:], uint16(v))
		}
		s.Content(map[string]any{"modelTurn": map[string]any{"parts": []any{map[string]any{"inlineData": map[string]any{"mimeType": "audio/pcm;rate=24000", "data": base64.StdEncoding.EncodeToString(b)}}}}})
	}
	s.Content(map[string]any{"outputTranscription": map[string]any{"text": text}})
}

// Done - robot gapini tugatdi.
func (s *Session) Done() {
	s.Content(map[string]any{"generationComplete": true})
	s.Content(map[string]any{"turnComplete": true})
}

func (s *Session) Interrupt() { s.Content(map[string]any{"interrupted": true}) }

// Hear - mijoz gapining matni.
func (s *Session) Hear(text string) {
	s.Content(map[string]any{"inputTranscription": map[string]any{"text": text}})
}

// Heard - mijozdan kelgan ovoz (16 kHz).
func (s *Session) Heard() []int16 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]int16{}, s.heard...)
}

// Next - robotdan kelgan navbatdagi xabar (ovozdan boşqa).
func (s *Session) Next(t testing.TB) map[string]any {
	t.Helper()
	select {
	case m, ok := <-s.in:
		if !ok {
			t.Fatal("ulaniş yopildi")
		}
		return m
	case <-time.After(Wait):
		t.Fatal("robotdan xabar kelmadi")
	}
	return nil
}

// Closed - ulaniş yopilişini kutadi.
func (s *Session) Closed(t testing.TB) {
	t.Helper()
	limit := time.After(Wait)
	for {
		select {
		case _, ok := <-s.in:
			if !ok {
				return
			}
		case <-limit:
			t.Fatal("ulaniş yopilmadi")
		}
	}
}

// Ask - asbob çaqiradi, javobini kutmaydi; çaqiriq raqamini qaytaradi.
func (s *Session) Ask(name string, args any) string {
	s.mu.Lock()
	s.n++
	id := name + "-" + string(rune('0'+s.n%10))
	s.mu.Unlock()
	s.Send(map[string]any{"toolCall": map[string]any{"functionCalls": []any{map[string]any{"id": id, "name": name, "args": args}}}})
	return id
}

// Tool - asbob çaqiradi va javobini qaytaradi.
func (s *Session) Tool(t testing.TB, name string, args any) map[string]any {
	t.Helper()
	id := s.Ask(name, args)
	for {
		r, ok := s.Next(t)["toolResponse"].(map[string]any)
		if !ok {
			continue // matnli eslatma
		}
		m := r["functionResponses"].([]any)[0].(map[string]any)
		if m["id"] != id || m["name"] != name {
			t.Fatalf("javob boşqa çaqiriqqa: %v", m)
		}
		return m["response"].(map[string]any)
	}
}

// Usage - token hisobi xabari.
func (s *Session) Usage(audioIn, textIn, audioOut, textOut int) {
	s.Send(map[string]any{"usageMetadata": map[string]any{"promptTokenCount": audioIn + textIn, "responseTokenCount": audioOut + textOut,
		"promptTokensDetails":   []any{map[string]any{"modality": "AUDIO", "tokenCount": audioIn}, map[string]any{"modality": "TEXT", "tokenCount": textIn}},
		"responseTokensDetails": []any{map[string]any{"modality": "AUDIO", "tokenCount": audioOut}, map[string]any{"modality": "TEXT", "tokenCount": textOut}}}})
}

// Drop - ulanişni ogohlantirmasdan uzadi.
func (s *Session) Drop() { s.c.CloseNow() }
