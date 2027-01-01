package api

import (
	"context"
	"encoding/binary"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Debetuz/irmoqdev/internal/sip"
	"github.com/Debetuz/irmoqdev/internal/voice"
	"github.com/Debetuz/irmoqdev/internal/ws"
)

// Mikrofon orqali sinov suhbati (O148): operator raqamisiz, sozlama oynasidan. Robot, asboblar va ovoz sifati telefondagi bilan
// bir xil (8 kHz), qönğiroq jurnalga "sinov" belgisi bilan yoziladi. Buyurtma ham haqiqiy qoralama böladi.

const phoneFrame = voice.Rate / 50 // 20 ms

// phoneMic - brauzer ulanişi: ikkilik kadr - 16 bitli ovoz (little-endian), matn - "ok" (göşak kötarildi) yoki "end:<sabab>".
type phoneMic struct {
	c     *ws.Conn
	phone string
	in    chan []int16
	done  chan struct{}
	once  sync.Once
	why   string
}

func (m *phoneMic) Phone() string         { return m.phone }
func (m *phoneMic) Done() <-chan struct{} { return m.done }
func (m *phoneMic) EndReason() string     { <-m.done; return m.why }
func (m *phoneMic) Reject(why string)     { m.Hangup(why) }

func (m *phoneMic) Answer() bool {
	if m.c.Write(context.Background(), true, []byte("ok")) != nil {
		m.Hangup(sip.EndCaller)
		return false
	}
	return true
}

func (m *phoneMic) Hangup(why string) {
	m.once.Do(func() {
		m.why = why
		close(m.done)
		_ = m.c.Write(context.Background(), true, []byte("end:"+why))
		m.c.Close(ws.CodeNormal, "")
	})
}

// listen - brauzer ovozi; oyna yopilsa qönğiroq tugaydi (göşak kötarilmasdan oldin ham).
func (m *phoneMic) listen() {
	for {
		text, b, err := m.c.Read(context.Background())
		if err != nil {
			m.Hangup(sip.EndCaller)
			return
		}
		if text || len(b)%2 != 0 {
			continue
		}
		s := make([]int16, len(b)/2)
		for i := range s {
			s[i] = int16(binary.LittleEndian.Uint16(b[2*i:]))
		}
		select {
		case m.in <- s:
		default: // suhbat hali boşlanmagan yoki orqada: eski ovoz kerak emas
		}
	}
}

func (m *phoneMic) Read(out func([]int16)) {
	for {
		select {
		case s := <-m.in:
			out(s)
		case <-m.done:
			return
		}
	}
}

func (m *phoneMic) Write(q *voice.Queue) {
	next, b := time.Now(), make([]byte, 2*phoneFrame)
	for {
		select {
		case <-m.done:
			return
		case <-time.After(time.Until(next)):
		}
		if time.Since(next) > 200*time.Millisecond {
			next = time.Now() // kompyuter uxlab qolgan: yetib oliş uçun tez öynatilmaydi
		}
		next = next.Add(20 * time.Millisecond)
		for i, s := range q.Take(phoneFrame) {
			binary.LittleEndian.PutUint16(b[2*i:], uint16(s))
		}
		if m.c.Write(context.Background(), false, b) != nil {
			m.Hangup(sip.EndCaller)
			return
		}
	}
}

// handlePhoneTalk - ?phone=: şu raqamdan qönğiroq qilingandek (maʼlum mijozni sinaş uçun); böş - yaşirin raqam.
func (s *Server) handlePhoneTalk(w http.ResponseWriter, r *http.Request) {
	def, cs := s.phoneDef(w, r)
	if def == nil {
		return
	}
	phone := strings.Map(phoneDigit, r.URL.Query().Get("phone"))
	if len(phone) > 16 || strings.LastIndex(phone, "+") > 0 {
		badPhone(w, "own", "raqam notöğri")
		return
	}
	if err := cs.EnsureCalls(r.Context()); err != nil {
		writeError(w, err)
		return
	}
	st, key := s.phone(), strings.ToLower(def.Name)
	if _, busy := st.mics.LoadOrStore(key, true); busy {
		writeError(w, errPhoneBusy)
		return
	}
	defer st.mics.Delete(key)
	l := s.phoneLine(def.Name)
	if l == nil {
		l = &phoneLine{def: def.Name, told: map[string]time.Time{}}
	}
	c, err := ws.Accept(w, r)
	if err != nil {
		return // javob yozilgan
	}
	defer c.CloseNow()
	c.SetLimit(64 << 10)
	st.mu.Lock()
	ctx := st.root
	st.mu.Unlock()
	if ctx == nil {
		ctx = context.Background()
	}
	m := &phoneMic{c: c, phone: phone, in: make(chan []int16, 50), done: make(chan struct{})}
	slog.Info("telefon: mikrofon sinovi", "user", principalName(r), "line", def.Name)
	onPanic := func(where string, v any, stack []byte) {
		slog.Error("telefon roboti: kod xatosi", "line", def.Name, "where", where, "panic", fmt.Sprint(v), "stack", string(stack))
	}
	go m.listen()
	s.phoneAnswer(ctx, l, def, m, true, onPanic)
	m.Hangup(phoneEndRobot)
}
