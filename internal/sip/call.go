package sip

import (
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Qönğiroq tugaş sabablari. Yuqori qatlam Hangup ga öz sababini beradi.
const (
	EndCaller   = "caller"   // mijoz göşakni qöydi
	EndCanceled = "canceled" // javobdan oldin mijoz voz keçdi
	EndNoAck    = "no_ack"   // operator javobimizni tasdiqlamadi
	EndNoAudio  = "no_audio" // ovoz kelmay qoldi
	EndShutdown = "shutdown" // dastur yopildi yoki sozlama özgardi
	EndPanic    = "panic"    // kod xatosi
)

// Call - bitta kiruvçi qönğiroq.
type Call struct {
	t        *Trunk
	id, tag  string
	fromTag  string
	phone    string
	invite   *Message
	src      netip.AddrPort
	rtp      *net.UDPConn
	answer   string
	acked    chan struct{}
	byeDone  chan struct{}
	done     chan struct{}
	ackOnce  sync.Once
	byeOnce  sync.Once
	doneOnce sync.Once
	why      string // done yopilgaç
	alive    atomic.Bool
	odd      bool // faqat Read işlatadi

	mu       sync.Mutex
	last     string         // INVITE ga oxirgi javob
	finished bool           // yakuniy javob berildi
	said     *offer         // operatorning oxirgi SDP si
	told     netip.AddrPort // unda aytilgan ovoz manzili
	remote   netip.AddrPort // ovoz aslida ketadigan manzil (NAT boşqa port berişi mumkin)
	media    netip.Addr     // ovoz faqat şu manzildan olinadi
	payload  byte
	quiet    bool      // kutişga qöyilgan: biz ovoz yubormaymiz
	mute     bool      // operator ovoz yubormaydi: jimlik uziliş emas
	version  int       // SDP javobimizning raqami
	late     bool      // operator ovoz manzilini ACK da yuboradi (SDP siz re-INVITE)
	from     uint16    // ovoz keladigan port: birinçi paketdan
	fromAt   time.Time // şu portdan oxirgi paket
	reSeq    int       // oxirgi re-INVITE raqami va javobi
	reply    string
}

func (c *Call) ID() string            { return c.id }
func (c *Call) Phone() string         { return c.phone } // operator bergan raqam; yaşirin bölsa ""
func (c *Call) Done() <-chan struct{} { return c.done }
func (c *Call) EndReason() string     { <-c.done; return c.why }

func (c *Call) over() bool {
	select {
	case <-c.done:
		return true
	default:
		return false
	}
}

func (c *Call) rtpPort() int { return c.rtp.LocalAddr().(*net.UDPAddr).Port }

// mine - sörov şu suhbatga tegişlimi: ikkala belgi (tag) ham mos kelişi kerak. Bizning belgimiz faqat operatorga yuborilgan
// javobda bor, uning manzilini soxtalaştirgan odam uni bilmaydi.
func (c *Call) mine(m *Message) bool {
	return Param(m.Get("to"), "tag") == c.tag && Param(m.Get("from"), "tag") == c.fromTag
}

func (c *Call) setRemote(o *offer) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.said, c.payload = o, o.payload
	c.quiet = o.dir == "sendonly" || o.dir == "inactive" || o.addr.IsValid() && o.addr.IsUnspecified()
	c.mute = c.quiet || o.dir == "recvonly"
	// Ovoz serveri alohida bölişi mumkin (SDP dagi manzil); internetdagi operator bizni içki tarmoqqa yönaltira olmaydi.
	c.media = c.src.Addr()
	if a := o.addr; a.IsValid() && !a.IsUnspecified() && !a.IsMulticast() && (!private(a) || private(c.src.Addr())) {
		c.media = a
	}
	to := netip.AddrPortFrom(c.media, uint16(o.port))
	if to == c.told { // muddat uzaytiriş yoki kutişdan qaytiş: haqiqiy port maʼlum
		return
	}
	moved := c.told.IsValid()
	c.told, c.remote, c.from = to, to, 0
	if moved { // eski portdan keçikkan paket ovozni orqaga qaytarmasin; yangi port jim bölsa boşqasiga ötiladi
		c.from, c.fromAt = to.Port(), time.Now()
	}
}

// localSDP - bizning SDP. o nil - operator taklifini aytmadi (SDP siz sörov): hozirgi kodek bilan, ikki tomonlama ovoz.
func (c *Call) localSDP(o *offer, ip string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if o == nil {
		x := *c.said
		x.dir = "sendrecv"
		o = &x
	}
	c.version++
	return o.answer(ip, c.rtpPort(), c.version)
}

// portSilence - ovoz porti şunça jim bölsagina boşqa portga ötiladi (router manzilni almaştirgan).
const portSilence = 2 * time.Second

// heardFrom - şu portdagi paket suhbatnikimi. Operatorning boşqa oqimi yoki manzili soxtalaştirilgan paket ovozni burib
// yubormasin: birinçi port eslab qolinadi.
func (c *Call) heardFrom(src netip.AddrPort, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.from != 0 && c.from != src.Port() && now.Sub(c.fromAt) < portSilence {
		return false
	}
	c.from, c.fromAt = src.Port(), now
	c.remote = netip.AddrPortFrom(src.Addr().Unmap(), src.Port())
	return true
}

func private(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast()
}

func (c *Call) provisional(code int, reason string) {
	r := response(c.invite, c.src, code, reason, c.tag, "Contact: "+c.t.contact(c.src)+"\r\n", "")
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.finished {
		c.last = r
		c.t.send(r, c.src)
	}
}

// final - yakuniy javob; ACK kelguniça takrorlanadi.
func (c *Call) final(code int, reason, extra, body string) bool {
	r := response(c.invite, c.src, code, reason, c.tag, extra, body)
	c.mu.Lock()
	if c.finished {
		c.mu.Unlock()
		return false
	}
	c.finished, c.last = true, r
	c.mu.Unlock()
	c.t.send(r, c.src)
	done := c.done
	if code != 200 {
		done = nil // rad javobi qönğiroq tugagaç ham takrorlanadi
	}
	go func() {
		defer c.t.guard("sip-final", nil)
		d := 500 * time.Millisecond
		for range 5 {
			select {
			case <-c.acked:
				return
			case <-done:
				return
			case <-c.t.stop:
				return
			case <-time.After(d):
			}
			c.t.send(r, c.src)
			d = min(2*d, 4*time.Second)
		}
		if code == 200 {
			c.Hangup(EndNoAck)
		}
	}()
	return true
}

// Answer - göşakni kötaradi va operator tasdiqini (ACK) kutadi. Tasdiqsiz gaplaşilmaydi: operator manzilini soxtalaştirgan
// odam javobimizni körmaydi, demak tasdiqlay olmaydi.
func (c *Call) Answer() bool {
	if !c.final(200, "OK", allow+"Contact: "+c.t.contact(c.src)+"\r\nContent-Type: application/sdp\r\n", c.answer) {
		return false
	}
	select {
	case <-c.acked:
		return true
	case <-c.done:
		return false
	}
}

// Reject - göşak kötarilmaydi: operatorda yönaltiriş bölsa qönğiroq sotuvçiga ötadi.
func (c *Call) Reject(why string) {
	c.final(480, "Temporarily Unavailable", "", "")
	c.finish(why)
}

// Hangup - göşakni qöyadi.
func (c *Call) Hangup(why string) {
	if c.over() {
		return
	}
	c.mu.Lock()
	answered := c.finished
	c.mu.Unlock()
	if !answered {
		c.Reject(why)
		return
	}
	target := URIOf(c.invite.Get("contact"))
	if target == "" {
		target = URIOf(c.invite.Get("from"))
	}
	to := c.invite.Get("to")
	if Param(to, "tag") == "" {
		to += ";tag=" + c.tag
	}
	route := ""
	for _, r := range c.invite.Header["record-route"] {
		route += "Route: " + r + "\r\n"
	}
	req := fmt.Sprintf("BYE %s SIP/2.0\r\nVia: SIP/2.0/UDP %s:%d;branch=z9hG4bK%s;rport\r\nMax-Forwards: 70\r\n%sFrom: %s\r\nTo: %s\r\nCall-ID: %s\r\nCSeq: 1 BYE\r\nUser-Agent: %s\r\nContent-Length: 0\r\n\r\n",
		target, c.t.localIP(c.src), c.t.port(), randHex(8), route, to, c.invite.Get("from"), c.id, agent)
	c.stopTalking()
	for range 4 {
		c.t.send(req, c.src)
		select {
		case <-c.byeDone:
			c.finish(why)
			return
		case <-c.done:
			return
		case <-time.After(500 * time.Millisecond):
		}
	}
	c.finish(why)
}

// stopTalking - BYE javobi kutilayotganda ovoz yuborilmaydi.
func (c *Call) stopTalking() { c.mu.Lock(); c.quiet, c.mute = true, true; c.mu.Unlock() }

func (c *Call) finish(why string) {
	c.doneOnce.Do(func() {
		c.why = why
		close(c.done)
		c.rtp.Close()
		// Takroriy paketlarga javob beriş uçun yozuv biroz turadi, yangi qönğiroqqa xalaqit bermaydi (active).
		time.AfterFunc(5*time.Second, func() {
			c.t.mu.Lock()
			delete(c.t.calls, c.id)
			c.t.mu.Unlock()
		})
	})
}

func (t *Trunk) call(id string) *Call { t.mu.Lock(); defer t.mu.Unlock(); return t.calls[id] }

func (t *Trunk) reply(m *Message, src netip.AddrPort, code int, reason, extra string) {
	t.send(response(m, src, code, reason, "r"+md5hex(m.Get("call-id"))[:10], extra, ""), src)
}

func (t *Trunk) handle(m *Message, src netip.AddrPort) {
	c := t.call(m.Get("call-id"))
	if m.Method == "" {
		switch cseq := m.Get("cseq"); {
		case strings.HasSuffix(cseq, " REGISTER"):
			select {
			case t.resp <- m:
			default:
			}
		case strings.HasSuffix(cseq, " BYE") && c != nil && m.Status >= 200:
			c.byeOnce.Do(func() { close(c.byeDone) })
		}
		return
	}
	switch m.Method {
	case "OPTIONS":
		t.reply(m, src, 200, "OK", allow)
	case "INVITE":
		t.onInvite(m, src, c)
	case "ACK":
		if c != nil && c.mine(m) {
			c.ackOnce.Do(func() { close(c.acked) })
			c.lateMedia(m)
		}
	case "CANCEL":
		n, _, _ := strings.Cut(m.Get("cseq"), " ")
		if c == nil || !strings.HasPrefix(c.invite.Get("cseq"), n+" ") || Param(m.Get("from"), "tag") != c.fromTag {
			t.reply(m, src, 481, "Call Does Not Exist", "")
			return
		}
		t.reply(m, src, 200, "OK", "")
		if c.final(487, "Request Terminated", "", "") {
			c.finish(EndCanceled)
		}
	case "BYE":
		if c == nil || !c.mine(m) {
			t.reply(m, src, 481, "Call Does Not Exist", "")
			return
		}
		t.reply(m, src, 200, "OK", "")
		c.finish(EndCaller)
	default:
		t.reply(m, src, 405, "Method Not Allowed", allow)
	}
}

func (t *Trunk) onInvite(m *Message, src netip.AddrPort, c *Call) {
	if c != nil {
		t.reinvite(m, src, c)
		return
	}
	if Param(m.Get("to"), "tag") != "" {
		t.reply(m, src, 481, "Call Does Not Exist", "")
		return
	}
	if !t.addressed(m.URI) {
		t.reply(m, src, 404, "Not Found", "")
		return
	}
	if r := m.Get("require"); r != "" { // 100rel va şu kabi majburiy kengaytmalar yöq
		t.reply(m, src, 420, "Bad Extension", "Unsupported: "+r+"\r\n")
		return
	}
	o, err := parseSDP(m.Body)
	if err != nil {
		t.cfg.Log("qönğiroq rad etildi: %v", err)
		t.reply(m, src, 488, "Not Acceptable Here", "")
		return
	}
	// Bandlik port va xotira oliniişidan oldin tekşiriladi: INVITE toşqini kompyuterni töxtatmasin.
	t.mu.Lock()
	busy := t.closing || t.active() >= t.cfg.MaxCalls || len(t.calls) >= 50
	t.mu.Unlock()
	if busy {
		t.reply(m, src, 486, "Busy Here", "")
		return
	}
	rtp, err := net.ListenUDP("udp4", nil)
	if err != nil {
		t.reply(m, src, 500, "Server Error", "")
		return
	}
	c = &Call{t: t, id: m.Get("call-id"), phone: t.caller(m), invite: m, src: src, tag: randHex(8), fromTag: Param(m.Get("from"), "tag"), rtp: rtp, reSeq: seqOf(m),
		acked: make(chan struct{}), byeDone: make(chan struct{}), done: make(chan struct{})}
	c.setRemote(o)
	c.answer = c.localSDP(o, t.localIP(src))
	if !t.add(c) {
		rtp.Close()
		t.reply(m, src, 486, "Busy Here", "")
		return
	}
	t.send(response(m, src, 100, "Trying", "", "", ""), src)
	c.provisional(180, "Ringing")
	go func() {
		defer t.talks.Done()
		defer t.guard("qönğiroq", func() { c.Hangup(EndPanic) })
		t.onCall(c)
	}()
}

// add - qönğiroqni röyxatga qöşadi. Ulaniş yopilayotgan bölsa - yöq: Close röyxatni allaqaçon olgan, bu qönğiroqni u körmasdi.
// Bandlik tekşiruvi bilan orasida boşqasi qöşilmaydi: paketlar bitta goroutine'da işlanadi.
func (t *Trunk) add(c *Call) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closing {
		return false
	}
	t.calls[c.id] = c
	t.talks.Add(1)
	return true
}

// reinvite - takroriy INVITE yoki suhbat içidagi özgariş (muddat uzaytiriş, kutişga qöyiş).
func (t *Trunk) reinvite(m *Message, src netip.AddrPort, c *Call) {
	if m.Get("cseq") == c.invite.Get("cseq") && Param(m.Get("from"), "tag") == c.fromTag {
		c.mu.Lock()
		last := c.last
		c.mu.Unlock()
		if last != "" {
			t.send(last, src)
		}
		return
	}
	if !c.mine(m) || c.over() {
		t.reply(m, src, 481, "Call Does Not Exist", "")
		return
	}
	seq := seqOf(m)
	c.mu.Lock()
	last, reply := c.reSeq, c.reply
	c.mu.Unlock()
	if seq == last && reply != "" { // takroriy paket
		t.send(reply, src)
		return
	}
	if seq < last { // keçikkan eski sörov yangi ovoz manzilini bosib ketmasin
		t.reply(m, src, 500, "Server Internal Error", "")
		return
	}
	var o *offer
	if m.Body != "" {
		var err error
		if o, err = parseSDP(m.Body); err != nil {
			t.reply(m, src, 488, "Not Acceptable Here", "")
			return
		}
		c.setRemote(o)
	}
	body := c.localSDP(o, t.localIP(src))
	reply = response(m, src, 200, "OK", c.tag, "Contact: "+t.contact(src)+"\r\nContent-Type: application/sdp\r\n", body)
	c.mu.Lock()
	c.reSeq, c.reply, c.late = seq, reply, m.Body == ""
	c.mu.Unlock()
	t.send(reply, src)
}

// lateMedia - SDP siz re-INVITE ga biz manzilimizni aytganmiz, operatorniki esa ACK da keladi.
func (c *Call) lateMedia(m *Message) {
	c.mu.Lock()
	late := c.late && c.reSeq == seqOf(m)
	c.late = c.late && !late
	c.mu.Unlock()
	if !late || m.Body == "" {
		return
	}
	if o, err := parseSDP(m.Body); err == nil {
		c.setRemote(o)
	}
}

func seqOf(m *Message) int { n, _, _ := strings.Cut(m.Get("cseq"), " "); return atoi(n) }

// addressed - INVITE bizga atalganmi: röyxatdan ötişda berilgan tasodifiy belgi yoki öz raqamimiz (operator belgini raqamga
// almaştirişi mumkin). Boşqasi rad etiladi va manzili sozlama oynasida körinadi.
func (t *Trunk) addressed(uri string) bool {
	u := userOf(uri)
	if u != "" && (u == t.token || u == sipEscape(t.cfg.User) || t.isOwn(u)) {
		return true
	}
	t.cfg.Log("qönğiroq bizga atalmagan manzil bilan keldi, rad etildi")
	t.mu.Lock()
	t.state.Refused = strings.Map(func(r rune) rune {
		if r < ' ' || r > '~' {
			return -1
		}
		return r
	}, u[:min(len(u), 40)])
	t.mu.Unlock()
	return false
}

func (t *Trunk) isOwn(number string) bool {
	d := tail(number)
	if len(d) < 5 {
		return false
	}
	for _, x := range append([]string{t.cfg.User}, t.cfg.Own...) {
		if tail(x) == d {
			return true
		}
	}
	return false
}

// caller - mijoz raqami. From ni qönğiroq qilgan odam yozadi, P-Asserted-Identity va Remote-Party-ID ni esa operator: bölsa,
// öşa olinadi. Yönaltirilgan qönğiroqda operator mijoz örniga öz raqamimizni körsatişi mumkin: bunday va yaşirin raqam ""
// böladi, aks holda hamma qönğiroq bitta mijozniki bölib qolardi.
func (t *Trunk) caller(m *Message) string {
	for _, p := range strings.FieldsFunc(strings.ToLower(m.Get("privacy")), func(r rune) bool { return r == ';' || r == ',' || r == ' ' }) {
		if p == "id" || p == "user" || p == "header" { // mijoz raqamini yaşirgan, operator esa baribir körsatgan
			return ""
		}
	}
	var via []string
	for _, k := range []string{"diversion", "history-info"} {
		for _, v := range m.Header[k] {
			via = append(via, tail(numberOf(URIOf(v))))
		}
	}
	for _, v := range slices.Concat(m.Header["p-asserted-identity"], m.Header["remote-party-id"], m.Header["from"]) {
		n := numberOf(URIOf(v))
		if n == "" || t.isOwn(n) {
			continue
		}
		own := false
		for _, x := range via {
			own = own || x == tail(n)
		}
		if !own {
			return n
		}
	}
	return ""
}

// active - tugamagan qönğiroqlar (mu ostida).
func (t *Trunk) active() int {
	n := 0
	for _, c := range t.calls {
		if !c.over() {
			n++
		}
	}
	return n
}

func atoi(s string) int { n, _ := strconv.Atoi(strings.TrimSpace(s)); return n }
