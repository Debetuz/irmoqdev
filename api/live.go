package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
)

// Jonli ro'yxat va bildirishnomalar (B72, 2026-12-02; OneBase "Живой список", "Уведомления в реальном времени").
//
//	GET /api/v1/events   text/event-stream (SSE): har kirgan foydalanuvchi; UI uni fetch bilan o'qiydi (token sarlavhada)
//
// Hodisalar:
//   - change  {kind, object, id?, action, client?} - ma'lumot o'zgardi (forma, ishlov, HTTP servis, import, o'tkazish).
//     Faqat obyektni o'qish huquqi bor foydalanuvchiga; qator cheklovi (RLS) yoki yashirin maydoni bor foydalanuvchiga
//     id'siz (qaysi yozuv o'zgargani oshkor bo'lmasin). `client` - o'zgarishni qilgan brauzer yorlig'i (X-Irmoq-Client),
//     UI o'z o'zgarishini qayta yuklamaydi.
//   - editing {document, id, editors, rev} - shu hujjat formasi ochiq yorliqlarga: kim tahrirlayapti (editing.go).
//   - notify  {message, from} - skriptdan `notify(kimga, "matn")`: login, "role:Nom" yoki "*" (hamma onlayn).
//
// Huquq oqim oçilganda bir marta emas, har hodisadan oldin qayta tekşiriladi (2026-12-27, liveaccess.go): kiriş bekor
// qilinsa yoki huquq özgarsa oqim yopiladi, UI qayta ulanib yangi huquq bilan davom etadi (401 bölsa - töxtaydi).
//
// Shina jarayon ichida (bitta server). Sekin mijozning navbati to'lsa hodisa unga yuborilmaydi (server kutmaydi);
// UI qayta ulanganda ro'yxatni o'zi yangilaydi. Bazaga hech narsa yozilmaydi.

const (
	liveBuffer    = 64
	livePing      = 10 * time.Second // antivirus jim ulanişni 15 s da uzadi
	maxLiveSubs   = 1000
	clientHdr     = "X-Irmoq-Client"
	maxClientIDLn = 64
)

type liveEvent struct {
	Type string         // change | notify
	Data map[string]any // JSON
	// filter - kimga (nil - hammaga).
	filter func(p *principal) bool
	// redact - cheklangan foydalanuvchi uchun nusxa (nil - o'zgarishsiz).
	redact func(p *principal) map[string]any
}

type liveSub struct {
	p     *principal // oqim oçilgandagi huquq
	token string
	key   tabKey // brauzer yorlig'i (editing.go); client bo'sh - belgisiz mijoz
	ch    chan []byte
	gone  chan struct{} // yopilsa - kiriş bekor qilingan yoki huquq özgargan, oqimga boşqa yozilmaydi
}

func (s *liveSub) send(event string, data []byte) {
	select {
	case s.ch <- []byte("event: " + event + "\ndata: " + string(data) + "\n\n"):
	default: // sekin mijoz - tashlanadi
	}
}

type liveHub struct {
	mu   sync.Mutex
	subs map[*liveSub]struct{}
	// who - token egasining hozirgi huquqi (liveaccess.go); nil - tekşiruvsiz.
	who func() func(token string) (*principal, bool)
	// Oçiq formalar (editing.go).
	forms   map[tabKey]*tabForm
	editRev uint64
	grace   time.Duration // 0 - editGrace
}

func (h *liveHub) add(p *principal, client, token string) (*liveSub, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.subs == nil {
		h.subs = map[*liveSub]struct{}{}
	}
	if len(h.subs) >= maxLiveSubs {
		return nil, false
	}
	s := &liveSub{p: p, token: token, key: keyOf(p, client), ch: make(chan []byte, liveBuffer), gone: make(chan struct{})}
	h.subs[s] = struct{}{}
	if f := h.forms[s.key]; f != nil {
		f.lost = time.Time{} // qayta ulandi
	}
	return s, true
}

func (h *liveHub) remove(s *liveSub) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.subs, s)
	if f := h.forms[s.key]; f != nil && !h.connected(s.key) {
		h.lose(s.key, f, time.Now())
	}
}

func (h *liveHub) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs)
}

func (h *liveHub) publish(ev liveEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.check(nil)
	for s := range h.subs {
		if ev.filter != nil && !ev.filter(s.p) {
			continue
		}
		data := ev.Data
		if ev.redact != nil {
			if d := ev.redact(s.p); d != nil {
				data = d
			}
		}
		b, err := json.Marshal(data)
		if err != nil {
			continue
		}
		s.send(ev.Type, b)
	}
}

// GET /api/v1/events
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	sub, ok := s.live.add(principalOf(r), clientOf(r), extractToken(r))
	if !ok {
		http.Error(w, "juda ko'p ulanish", http.StatusServiceUnavailable)
		return
	}
	defer s.live.remove(sub)
	_ = rc.SetWriteDeadline(time.Time{}) // uzoq ulanish
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write([]byte("retry: 3000\nevent: ready\ndata: {}\n\n")); err != nil {
		return
	}
	if rc.Flush() != nil {
		return
	}
	tick := time.NewTicker(livePing)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-s.liveDone():
			return
		case <-sub.gone:
			return
		case msg := <-sub.ch:
			select {
			case <-sub.gone: // navbatda qolgani ham yuborilmaydi
				return
			default:
			}
			if _, err := w.Write(msg); err != nil {
				return
			}
			if rc.Flush() != nil {
				return
			}
		case <-tick.C:
			s.live.recheck(sub) // hodisa bölmasa ham: sessiya muddati tugagan oqim oçiq qolmasin
			if _, err := w.Write([]byte(": ping\n\n")); err != nil {
				return
			}
			if rc.Flush() != nil {
				return
			}
		}
	}
}

func (s *Server) liveDone() chan struct{} {
	s.liveInitOnce.Do(func() { s.liveStopCh = make(chan struct{}) })
	return s.liveStopCh
}

// StopLive — barcha SSE ulanishlarini yopadi (http.Server.Shutdown ulardan qaytishini kutadi; RegisterOnShutdown).
func (s *Server) StopLive() {
	ch := s.liveDone()
	s.liveStopOnce.Do(func() { close(ch) })
}

// clientOf — o'zgarishni qilgan brauzer yorlig'i (faqat xavfsiz belgilar).
func clientOf(r *http.Request) string {
	c := r.Header.Get(clientHdr)
	if len(c) > maxClientIDLn {
		return ""
	}
	for _, ch := range c {
		if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '-' || ch == '_') {
			return ""
		}
	}
	return c
}

// liveGroup — hodisa turi -> ruxsat guruhi.
var liveGroup = map[string]string{
	"catalog":  metadata.PermCatalogs,
	"document": metadata.PermDocuments,
	"task":     metadata.PermTasks,
	"register": metadata.PermRegisters,
	"ledger":   metadata.PermAccountingRegisters,
	"info":     metadata.PermInfoRegisters,
}

// publishChange — o'zgarish hodisasi. id bo'sh bo'lishi mumkin (ishlov, import - ko'p yozuv).
func (s *Server) publishChange(kind, object, id, action, client string) {
	if s.live.count() == 0 {
		return
	}
	group := liveGroup[kind]
	canon := s.canonicalName(group, object)
	data := map[string]any{"kind": kind, "object": canon, "action": action}
	if id != "" {
		data["id"] = id
	}
	if client != "" {
		data["client"] = client
	}
	s.live.publish(liveEvent{Type: "change", Data: data,
		filter: func(p *principal) bool { return p.can(group, canon, metadata.ActionRead) },
		redact: func(p *principal) map[string]any {
			if id == "" || !p.restricted() {
				return nil
			}
			c := map[string]any{"kind": kind, "object": canon, "action": action}
			if client != "" {
				c["client"] = client
			}
			return c
		}})
}

// publishPosting — hujjat o'tkazilganda/bekor qilinganda u yozadigan registrlar ro'yxatlari ham yangilansin.
func (s *Server) publishPosting(doc *metadata.DocumentDef, client string) {
	if doc == nil {
		return
	}
	for _, n := range doc.PostRegisters {
		s.publishChange("register", n, "", "post", client)
	}
	for _, n := range doc.PostLedgers {
		s.publishChange("ledger", n, "", "post", client)
	}
	for _, n := range doc.PostInfoRegisters {
		s.publishChange("info", n, "", "post", client)
	}
}

// publishNotifications — skriptdagi notify(...) chaqiruvlari (amal muvaffaqiyatli tugagach).
func (s *Server) publishNotifications(ns []businesslogic.Notification, from string) {
	s.tgNotify(ns) // 2026-12-08: notify: true botlarida bog'langan foydalanuvchilarga Telegram'ga ham
	for _, n := range ns {
		to, msg := n.To, n.Message
		data := map[string]any{"message": msg, "from": from}
		if n.Link != "" {
			data["link"] = n.Link // 2026-12-18: bildirişnomani bossa oçiladi (ruxsat oçilganda tekşiriladi)
		}
		s.live.publish(liveEvent{Type: "notify", Data: data, filter: func(p *principal) bool {
			switch {
			case p == nil || to == "*": // ochiq rejimda (autentifikatsiyasiz) - hammaga
				return true
			case strings.HasPrefix(to, "role:"):
				role := strings.TrimPrefix(to, "role:")
				if strings.EqualFold(role, metadata.AdminRole) && p.Admin {
					return true
				}
				for _, r := range p.Roles {
					if strings.EqualFold(r, role) {
						return true
					}
				}
				return false
			default:
				return strings.EqualFold(p.Name, to)
			}
		}})
	}
}

// livePub — tarixga yozilmaydigan amallar (topshiriqlar, ma'lumot registri) uchun: 2xx bo'lsa jonli hodisa.
func (s *Server) livePub(kind, action string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rec := &historyRecorder{ResponseWriter: w}
		next(rec, r)
		if rec.status == 0 {
			rec.status = http.StatusOK
		}
		if rec.status < 200 || rec.status > 299 {
			return
		}
		id := r.PathValue("id")
		if id == "" && action == "create" {
			var resp map[string]any
			if json.Unmarshal(rec.body.Bytes(), &resp) == nil {
				id, _ = resp["id"].(string)
			}
		}
		s.publishChange(kind, r.PathValue("name"), id, action, clientOf(r))
	}
}
