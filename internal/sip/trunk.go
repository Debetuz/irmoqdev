package sip

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Config - operator bergan maʼlumot.
type Config struct {
	Host, User, Password string
	// Own - özimizning boşqa raqamlarimiz (yönaltiriladigan): mijoz raqami deb olinmaydi.
	Own      []string
	Listen   string // böş - istalgan böş port; testlar 127.0.0.1:0 beradi
	MaxCalls int
	Log      func(format string, args ...any)
	// OnPanic - goroutine'dagi panic ushlandi: dastur işlayveradi, yuqori qatlam hisoblaydi.
	OnPanic func(where string, v any, stack []byte)
}

// Holat kodlari (State.Code).
const (
	StateConnecting = "connecting"
	StateOK         = "ok"
	StateNoAddress  = "no_address" // server nomi topilmadi
	StateNoAnswer   = "no_answer"  // server javob bermayapti
	StateBadLogin   = "bad_login"  // login yoki parol notöğri
	StateRefused    = "refused"    // operator rad etdi (403, 404)
	StateBadMethod  = "bad_method" // nomaʼlum parol usuli
	StateFailed     = "failed"     // operator xatosi
)

// State - operatorga ulaniş holati.
type State struct {
	OK      bool
	Code    string
	Status  int    // operator javob kodi (refused, failed)
	Refused string // bizga atalmagan deb rad etilgan oxirgi qönğiroq manzili
}

// Trunk - operatorga ulaniş. Port internetga oçilmaydi: aloqani biz boşlaymiz, router orqali şu ulanişdan qönğiroq keladi.
type Trunk struct {
	cfg    Config
	onCall func(*Call)
	conn   *net.UDPConn
	token  string // Contact dagi tasodifiy nom: operator qönğiroqni şunga yuboradi

	callID, tag string
	resp        chan *Message
	stop, done  chan struct{}

	// Faqat run() işlatadi.
	cseq    int
	expires int
	chal    map[string]string
	proxy   bool
	nc      int

	mu      sync.Mutex
	state   State
	addrs   []netip.AddrPort
	public  netip.AddrPort // operator bizni şu manzilda köradi
	odd     map[netip.Addr]bool
	calls   map[string]*Call
	closing bool
	talks   sync.WaitGroup // işlayotgan onCall lar
}

const keepAlive = 20 * time.Second // router ulanişni yopib qöymasligi uçun

// Start - ulanişni fonda boşlaydi. onCall har qönğiroq uçun alohida goroutine'da çaqiriladi: u Answer yoki Reject qilişi şart.
func Start(cfg Config, onCall func(*Call)) (*Trunk, error) {
	if err := CheckHost(cfg.Host); err != nil {
		return nil, err
	}
	if cfg.User == "" || strings.ContainsAny(cfg.User+cfg.Password, "\r\n\x00") || strings.ContainsAny(cfg.User, " \"<>@:;") {
		return nil, errors.New("SIP login notöğri")
	}
	a, err := net.ResolveUDPAddr("udp4", cfg.Listen)
	if err != nil {
		return nil, err
	}
	conn, err := net.ListenUDP("udp4", a)
	if err != nil {
		return nil, err
	}
	cfg.MaxCalls = max(cfg.MaxCalls, 1)
	if cfg.Log == nil {
		cfg.Log = func(string, ...any) {}
	}
	t := &Trunk{cfg: cfg, onCall: onCall, conn: conn, token: "r" + randHex(12), callID: randHex(12), tag: randHex(6), resp: make(chan *Message, 10),
		stop: make(chan struct{}), done: make(chan struct{}), expires: 300, state: State{Code: StateConnecting}, odd: map[netip.Addr]bool{}, calls: map[string]*Call{}}
	go t.loop()
	go t.run()
	return t, nil
}

// CheckHost - server manzili: nom yoki IPv4, kerak bölsa :port bilan.
func CheckHost(s string) error {
	h, p, ok := strings.Cut(s, ":")
	if n, err := strconv.Atoi(p); ok && (err != nil || n < 1 || n > 65535) {
		return errors.New("SIP server porti notöğri")
	}
	if h == "" || len(h) > 253 || strings.Trim(strings.ToLower(h), "abcdefghijklmnopqrstuvwxyz0123456789.-") != "" {
		return errors.New("SIP server manzili notöğri (masalan sip.operator.uz)")
	}
	return nil
}

// guard - goroutine boşida defer bilan: panic dasturni yiqitmaydi.
func (t *Trunk) guard(where string, after func()) {
	v := recover()
	if v == nil {
		return
	}
	if t.cfg.OnPanic != nil {
		t.cfg.OnPanic(where, v, debug.Stack())
	}
	if after != nil {
		after()
	}
}

// State - hozirgi holat.
func (t *Trunk) State() State { t.mu.Lock(); defer t.mu.Unlock(); return t.state }

func (t *Trunk) set(code string, status int) {
	t.mu.Lock()
	changed := t.state.Code != code || t.state.Status != status
	t.state.OK, t.state.Code, t.state.Status = code == StateOK, code, status
	t.mu.Unlock()
	if changed {
		t.cfg.Log("SIP operator holati: %s %d", code, status)
	}
}

func (t *Trunk) port() int { return t.conn.LocalAddr().(*net.UDPAddr).Port }

func (t *Trunk) send(b string, to netip.AddrPort) { t.conn.WriteToUDPAddrPort([]byte(b), to) }

func (t *Trunk) localIP(to netip.AddrPort) string {
	if a := t.conn.LocalAddr().(*net.UDPAddr).IP; !a.IsUnspecified() {
		return a.String()
	}
	c, err := net.Dial("udp4", to.String())
	if err != nil {
		return "127.0.0.1"
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).IP.String()
}

func (t *Trunk) loop() {
	buf := make([]byte, 65535)
	for {
		n, src, err := t.conn.ReadFromUDPAddrPort(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			time.Sleep(time.Millisecond) // Windows: yopilgan portga yuborilgan paketning ICMP xatosi
			continue
		}
		if n < 20 { // qisqa paket - "tirikman" belgisi
			continue
		}
		t.packet(buf[:n], netip.AddrPortFrom(src.Addr().Unmap(), src.Port()))
	}
}

func (t *Trunk) packet(b []byte, src netip.AddrPort) {
	defer t.guard("sip", nil)
	if !t.allowed(src.Addr()) {
		return
	}
	m, err := Parse(b)
	if err != nil {
		t.cfg.Log("operatordan tuşunarsiz paket: %v", err)
		return
	}
	t.handle(m, src)
}

// allowed - paket faqat operator serveridan qabul qilinadi.
func (t *Trunk) allowed(a netip.Addr) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, x := range t.addrs {
		if x.Addr() == a {
			return true
		}
	}
	if !t.odd[a] && len(t.odd) < 20 {
		t.odd[a] = true
		t.cfg.Log("%s operator serveri emas, paketi olinmadi", a)
	}
	return false
}

func (t *Trunk) resolve() ([]netip.AddrPort, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		select {
		case <-t.stop:
			cancel()
		case <-stop:
		}
	}()
	host, p, _ := strings.Cut(t.cfg.Host, ":")
	type target struct {
		host string
		port int
	}
	list := []target{{host, 5060}}
	if p != "" {
		list[0].port = atoi(p)
	} else if _, err := netip.ParseAddr(host); err != nil {
		if _, srv, err := net.DefaultResolver.LookupSRV(ctx, "sip", "udp", host); err == nil && len(srv) > 0 && srv[0].Target != "." {
			list = nil
			for _, x := range srv {
				list = append(list, target{strings.TrimSuffix(x.Target, "."), int(x.Port)})
			}
		}
	}
	var out []netip.AddrPort
	var last error
	for _, x := range list {
		ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", x.host)
		if err != nil {
			last = err
			continue
		}
		for _, ip := range ips {
			if a := netip.AddrPortFrom(ip.Unmap(), uint16(x.port)); !slices.Contains(out, a) {
				out = append(out, a)
			}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("manzil topilmadi: %v", last)
	}
	return out, nil
}

func (t *Trunk) run() {
	defer close(t.done)
	for t.cycle() {
	}
}

// cycle - bitta röyxatdan ötiş va keyingisigaça kutiş; false - töxtatildi.
func (t *Trunk) cycle() (again bool) {
	defer t.guard("sip-register", func() {
		t.set(StateFailed, 0)
		select {
		case <-t.stop:
		case <-time.After(30 * time.Second):
			again = true
		}
	})
	next := time.NewTimer(t.register())
	defer next.Stop()
	tick := time.NewTicker(keepAlive)
	defer tick.Stop()
	for {
		select {
		case <-t.stop:
			return false
		case <-next.C:
			return true
		case <-tick.C:
			if t.State().OK {
				t.send("\r\n\r\n", t.server())
			}
		}
	}
}

func (t *Trunk) server() netip.AddrPort { t.mu.Lock(); defer t.mu.Unlock(); return t.addrs[0] }

// register - bir marta röyxatdan ötadi va keyingi urinişgaça qança kutişni qaytaradi.
func (t *Trunk) register() time.Duration {
	addrs, err := t.resolve()
	if err != nil {
		t.set(StateNoAddress, 0)
		return 30 * time.Second
	}
	t.mu.Lock()
	if len(t.addrs) > 0 { // işlab turgan server almaşmaydi
		if i := slices.Index(addrs, t.addrs[0]); i > 0 {
			addrs[0], addrs[i] = addrs[i], addrs[0]
		}
	}
	t.addrs = addrs
	t.mu.Unlock()
	for i := range addrs {
		wait, answered := t.registerAt(addrs[i])
		if answered {
			t.mu.Lock()
			t.addrs = slices.Clone(addrs)
			t.addrs[0], t.addrs[i] = t.addrs[i], t.addrs[0]
			t.mu.Unlock()
			return wait
		}
		select {
		case <-t.stop:
			return 0
		default:
		}
	}
	t.set(StateNoAnswer, 0)
	return 30 * time.Second
}

func (t *Trunk) registerAt(to netip.AddrPort) (time.Duration, bool) {
	refused := 0
	for range 6 {
		used := t.publicAddr()
		m := t.exchange(to, t.expires, 8*time.Second)
		if m == nil {
			return 0, false
		}
		switch {
		case m.Status < 300:
			if t.publicAddr() != used {
				continue // taşqi manzil endi maʼlum böldi yoki özgardi: qönğiroq keladigan manzil yangilanadi
			}
			n := t.granted(m)
			t.set(StateOK, 0)
			if n < 60 {
				return time.Duration(max(n/2, 5)) * time.Second, true
			}
			return time.Duration(n*3/4) * time.Second, true
		case m.Status == 401 || m.Status == 407:
			c := pickChallenge(m)
			if c == nil {
				t.set(StateBadMethod, m.Status)
				return 10 * time.Minute, true
			}
			if !strings.EqualFold(c["stale"], "true") {
				refused++
			}
			if refused > 1 && t.nc > 0 {
				t.chal = nil
				t.set(StateBadLogin, m.Status)
				return 10 * time.Minute, true // tez-tez urinsa operator manzilni bloklaydi
			}
			t.chal, t.proxy, t.nc = c, m.Status == 407, 0
		case m.Status == 423:
			n := atoi(m.Get("min-expires"))
			if n <= t.expires || n > 86400 {
				t.set(StateFailed, m.Status)
				return time.Minute, true
			}
			t.expires = n
		case m.Status == 403 || m.Status == 404:
			t.set(StateRefused, m.Status)
			return 10 * time.Minute, true
		default:
			t.set(StateFailed, m.Status)
			return time.Minute, true
		}
	}
	t.set(StateFailed, 0)
	return time.Minute, true
}

// granted - operator bergan muddat (soniya).
func (t *Trunk) granted(m *Message) int {
	var all []string
	for _, v := range m.Header["contact"] {
		all = append(all, strings.Split(v, ",")...)
	}
	for _, v := range all {
		if len(all) == 1 || strings.Contains(v, t.token) {
			if n := atoi(Param(v, "expires")); n > 0 {
				return n
			}
		}
	}
	if n := atoi(m.Get("expires")); n > 0 {
		return n
	}
	return t.expires
}

func (t *Trunk) publicAddr() netip.AddrPort { t.mu.Lock(); defer t.mu.Unlock(); return t.public }

// contact - operator qönğiroqni yuboradigan manzil: router taşqi manzili maʼlum bölsa - öşa.
func (t *Trunk) contact(to netip.AddrPort) string {
	a := t.publicAddr()
	if !a.IsValid() {
		ip, _ := netip.ParseAddr(t.localIP(to))
		a = netip.AddrPortFrom(ip, uint16(t.port()))
	}
	return fmt.Sprintf("<sip:%s@%s>", t.token, a)
}

func sipEscape(s string) string { return strings.NewReplacer("%", "%25", "#", "%23").Replace(s) }

// exchange - REGISTER yuboradi va yakuniy javobni kutadi (UDP: javob kelguniça takrorlaydi). nil - javob yöq.
func (t *Trunk) exchange(to netip.AddrPort, expires int, limit time.Duration) *Message {
	host, _, _ := strings.Cut(t.cfg.Host, ":")
	uri := "sip:" + t.cfg.Host
	t.cseq++
	cseq := fmt.Sprintf("%d REGISTER", t.cseq)
	aor := fmt.Sprintf("<sip:%s@%s>", sipEscape(t.cfg.User), host)
	req := fmt.Sprintf("REGISTER %s SIP/2.0\r\nVia: SIP/2.0/UDP %s:%d;branch=z9hG4bK%s;rport\r\nMax-Forwards: 70\r\nFrom: %s;tag=%s\r\nTo: %s\r\nCall-ID: %s\r\nCSeq: %s\r\nContact: %s\r\nExpires: %d\r\n%s%sUser-Agent: %s\r\nContent-Length: 0\r\n\r\n",
		uri, t.localIP(to), t.port(), randHex(8), aor, t.tag, aor, t.callID, cseq, t.contact(to), expires, allow, t.authorize("REGISTER", uri), agent)
	deadline := time.After(limit)
	d := 500 * time.Millisecond
	t.send(req, to)
	again := time.NewTimer(d)
	defer again.Stop()
	stop := t.stop
	if expires == 0 { // çiqişda röyxatdan öçiriş: töxtatilgan bölsa ham javob biroz kutiladi
		stop = nil
	}
	for {
		select {
		case m := <-t.resp:
			if m.Get("cseq") != cseq || m.Get("call-id") != t.callID || m.Status < 200 {
				continue
			}
			t.learn(m.Get("via"))
			return m
		case <-again.C:
			t.send(req, to)
			d = min(2*d, 4*time.Second)
			again.Reset(d)
		case <-deadline:
			return nil
		case <-stop:
			return nil
		}
	}
}

// learn - javobdagi received/rport: router ortidagi taşqi manzil.
func (t *Trunk) learn(via string) {
	p := atoi(Param(via, "rport"))
	if p < 1 || p > 65535 {
		return
	}
	a, err := netip.ParseAddr(Param(via, "received"))
	if err != nil { // received yöq: manzil Via dagi bilan bir xil
		_, h, _ := strings.Cut(via, " ")
		h, _, _ = strings.Cut(h, ";")
		ap, e := netip.ParseAddrPort(strings.TrimSpace(h))
		if e != nil {
			return
		}
		a = ap.Addr()
	}
	t.mu.Lock()
	t.public = netip.AddrPortFrom(a, uint16(p))
	t.mu.Unlock()
}

func pickChallenge(m *Message) map[string]string {
	k := "www-authenticate"
	if m.Status == 407 {
		k = "proxy-authenticate"
	}
	for _, v := range m.Header[k] {
		c := digestParams(v)
		_, known := digestHash(c["algorithm"])
		if qop := c["qop"]; c["nonce"] != "" && known && (qop == "" || slices.Contains(strings.Split(strings.ReplaceAll(qop, " ", ""), ","), "auth")) {
			return c
		}
	}
	return nil
}

func digestHash(alg string) (func(string) string, bool) {
	switch strings.ToUpper(alg) {
	case "", "MD5":
		return md5hex, true
	case "SHA-256":
		return func(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }, true
	}
	return nil, false
}

func (t *Trunk) authorize(method, uri string) string {
	c := t.chal
	if c == nil {
		return ""
	}
	t.nc++
	h, _ := digestHash(c["algorithm"])
	ha1, ha2 := h(t.cfg.User+":"+c["realm"]+":"+t.cfg.Password), h(method+":"+uri)
	v := fmt.Sprintf(`Digest username="%s", realm="%s", nonce="%s", uri="%s"`, t.cfg.User, c["realm"], c["nonce"], uri)
	if c["qop"] != "" {
		nc, cn := fmt.Sprintf("%08x", t.nc), randHex(8)
		v += fmt.Sprintf(`, response="%s", qop=auth, nc=%s, cnonce="%s"`, h(ha1+":"+c["nonce"]+":"+nc+":"+cn+":auth:"+ha2), nc, cn)
	} else {
		v += fmt.Sprintf(`, response="%s"`, h(ha1+":"+c["nonce"]+":"+ha2))
	}
	if c["algorithm"] != "" {
		v += ", algorithm=" + c["algorithm"]
	}
	if o, ok := c["opaque"]; ok {
		v += fmt.Sprintf(`, opaque="%s"`, o)
	}
	name := "Authorization"
	if t.proxy {
		name = "Proxy-Authorization"
	}
	return name + ": " + v + "\r\n"
}

// Wait - Close dan keyin: hamma onCall qaytguniça (yakuniy yozuvlari bilan) kutadi.
func (t *Trunk) Wait() { t.talks.Wait() }

// Close - suhbatlarni tugatadi, röyxatdan öçadi va portni yopadi. Bir marta çaqiriladi.
func (t *Trunk) Close() {
	t.mu.Lock()
	t.closing = true
	calls := make([]*Call, 0, len(t.calls))
	for _, c := range t.calls {
		calls = append(calls, c)
	}
	t.mu.Unlock()
	close(t.stop)
	<-t.done
	var wg sync.WaitGroup
	for _, c := range calls {
		wg.Go(func() { c.Hangup(EndShutdown) })
	}
	wg.Wait()
	if t.State().OK {
		if m := t.exchange(t.server(), 0, 1500*time.Millisecond); m != nil && m.Status == 401 { // nonce eskirgan
			if c := pickChallenge(m); c != nil {
				t.chal, t.nc = c, 0
				t.exchange(t.server(), 0, 1500*time.Millisecond)
			}
		}
	}
	t.conn.Close()
}
