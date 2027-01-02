package sip

import (
	"fmt"
	"math"
	"net"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/internal/voice"
)

// operator - soxta SIP operator: parolni tekşiradi, taşqi manzilni aytadi, qönğiroq yuboradi. Ovoz serveri boşqa manzilda.
type operator struct {
	t       *testing.T
	c, rtp  *net.UDPConn
	qop     string
	alg     string
	code    int  // parol sörovi örniga şu javob
	mute    bool // javob bermaydi
	minExp  int
	mu      sync.Mutex
	regs    []*Message // töğri parol bilan kelgan REGISTER lar
	tries   int
	robot   *net.UDPAddr
	resp    chan *Message
	robotBy chan *Message
	got     []int16
}

func newOperator(t *testing.T) *operator {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	r, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 2)})
	if err != nil {
		c.Close()
		t.Skip("127.0.0.2 yöq: ", err) // macOS da 127.0.0.1 dan boşqa manzil yöq
	}
	o := &operator{t: t, c: c, rtp: r, qop: `, qop="auth,auth-int"`, resp: make(chan *Message, 50), robotBy: make(chan *Message, 5)}
	var wg sync.WaitGroup
	wg.Go(func() {
		b := make([]byte, 65535)
		for {
			n, from, err := c.ReadFromUDP(b)
			if err != nil {
				if strings.Contains(err.Error(), "closed") {
					return
				}
				continue
			}
			if n < 20 {
				continue
			}
			m, err := Parse(b[:n])
			if err != nil {
				t.Errorf("%v\n%s", err, b[:n])
				continue
			}
			switch m.Method {
			case "":
				o.resp <- m
			case "BYE":
				o.answer(m, from, 200, "")
				select {
				case o.robotBy <- m:
				default:
				}
			case "REGISTER":
				o.register(m, from)
			}
		}
	})
	wg.Go(func() {
		b := make([]byte, 2000)
		for {
			n, err := r.Read(b)
			if err != nil {
				return
			}
			o.mu.Lock()
			for _, x := range b[12:n] {
				o.got = append(o.got, voice.ALawDecode(x))
			}
			o.mu.Unlock()
		}
	})
	t.Cleanup(func() { c.Close(); r.Close(); wg.Wait() })
	return o
}

func (o *operator) host() string { return o.c.LocalAddr().String() }

func (o *operator) answer(m *Message, to *net.UDPAddr, code int, extra string) {
	// Router ortidagi robot: taşqi manzil 203.0.113.7:40001.
	o.c.WriteToUDP(fmt.Appendf(nil, "SIP/2.0 %d X\r\nVia: %s;received=203.0.113.7;rport=40001\r\nFrom: %s\r\nTo: %s;tag=op\r\nCall-ID: %s\r\nCSeq: %s\r\n%sContent-Length: 0\r\n\r\n",
		code, strings.Replace(m.Get("via"), ";rport", "", 1), m.Get("from"), m.Get("to"), m.Get("call-id"), m.Get("cseq"), extra), to)
}

func (o *operator) register(m *Message, from *net.UDPAddr) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.tries++
	o.robot = from
	if o.mute {
		return
	}
	if o.code != 0 {
		o.answer(m, from, o.code, "")
		return
	}
	if o.minExp > 0 && m.Get("expires") != "0" && m.Get("expires") != fmt.Sprint(o.minExp) {
		o.answer(m, from, 423, fmt.Sprintf("Min-Expires: %d\r\n", o.minExp))
		return
	}
	a := digestParams(m.Get("authorization"))
	h, known := digestHash(o.alg)
	if !known {
		h = md5hex
	}
	want := h(h("712000000:operator.uz:maxfiy-parol") + ":N1:" + h("REGISTER:"+m.URI))
	if o.qop != "" {
		want = h(h("712000000:operator.uz:maxfiy-parol") + ":N1:" + a["nc"] + ":" + a["cnonce"] + ":auth:" + h("REGISTER:"+m.URI))
	}
	if a["response"] != want || a["nonce"] != "N1" || a["opaque"] != "xyz" || a["uri"] != m.URI {
		alg := ""
		if o.alg != "" {
			alg = ", algorithm=" + o.alg
		}
		o.answer(m, from, 401, fmt.Sprintf("WWW-Authenticate: Digest realm=\"operator.uz\", nonce=\"N1\", opaque=\"xyz\"%s%s\r\n", alg, o.qop))
		return
	}
	o.regs = append(o.regs, m)
	o.answer(m, from, 200, "Contact: "+m.Get("contact")+";expires=120\r\n")
}

func (o *operator) contact() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return URIOf(o.regs[len(o.regs)-1].Get("contact"))
}

const from1 = "From: <sip:+998901112233@operator.uz;user=phone>;tag=m1\r\n"

// send - robotga sörov; uri böş bölsa - röyxatdan ötişda berilgan manzil.
func (o *operator) send(method, uri, id, branch string, cseq int, toTag, extra, body string) {
	if uri == "" {
		uri = o.contact()
	}
	o.mu.Lock()
	to := o.robot
	o.mu.Unlock()
	if toTag != "" {
		toTag = ";tag=" + toTag
	}
	ct := ""
	if body != "" {
		ct = "Content-Type: application/sdp\r\n"
	}
	o.c.WriteToUDP(fmt.Appendf(nil, "%s %s SIP/2.0\r\nVia: SIP/2.0/UDP %s;branch=z9hG4bK%s\r\nRecord-Route: <sip:%s;lr>\r\nTo: <sip:712000000@operator.uz>%s\r\nCall-ID: %s\r\nCSeq: %d %s\r\nContact: <sip:gw@10.1.1.1:5070>\r\n%s%sContent-Length: %d\r\n\r\n%s",
		method, uri, o.host(), branch, o.host(), toTag, id, cseq, method, extra, ct, len(body), body), to)
}

func (o *operator) sdp(addr string) string {
	return fmt.Sprintf("v=0\r\no=- 1 1 IN IP4 127.0.0.2\r\ns=-\r\nc=IN IP4 %s\r\nt=0 0\r\nm=audio %d RTP/AVP 18 8 101\r\na=rtpmap:18 G729/8000\r\na=rtpmap:8 PCMA/8000\r\na=rtpmap:101 telephone-event/8000\r\n", addr, o.rtp.LocalAddr().(*net.UDPAddr).Port)
}

func (o *operator) final() *Message {
	o.t.Helper()
	for {
		select {
		case m := <-o.resp:
			if m.Status >= 200 {
				return m
			}
		case <-time.After(10 * time.Second):
			o.t.Fatal("robot javob bermadi")
		}
	}
}

func (o *operator) heard() []int16 {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]int16{}, o.got...)
}

func until(t *testing.T, what string, f func() bool) {
	t.Helper()
	for range 400 {
		if f() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("kutilgan holat kelmadi: " + what)
}

func start(t *testing.T, o *operator, pass string, onCall func(*Call)) *Trunk {
	t.Helper()
	if onCall == nil {
		onCall = func(c *Call) { c.Reject("test") }
	}
	tr, err := Start(Config{Host: o.host(), User: "712000000", Password: pass, Own: []string{"971234567"}, Listen: "127.0.0.1:0", Log: t.Logf,
		OnPanic: func(w string, v any, _ []byte) { t.Logf("panic %s: %v", w, v) }}, onCall)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tr.Close)
	return tr
}

func online(t *testing.T, tr *Trunk) { until(t, "ulandi", func() bool { return tr.State().OK }) }

func tone(freq float64, rate, n int) []int16 {
	out := make([]int16, n)
	for i := range out {
		out[i] = int16(8000 * math.Sin(2*math.Pi*freq*float64(i)/float64(rate)))
	}
	return out
}

func loud(pcm []int16) bool {
	n := 0
	for _, s := range pcm {
		if s > 3000 || s < -3000 {
			n++
		}
	}
	return n > 1000
}

func rtpPort(t *testing.T, m *Message) *net.UDPAddr {
	t.Helper()
	i := strings.Index(m.Body, "m=audio ")
	if i < 0 {
		t.Fatalf("SDP javobi yöq: %d %s", m.Status, m.Body)
	}
	var p int
	fmt.Sscanf(m.Body[i+8:], "%d", &p)
	return &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: p}
}

func (o *operator) talk(to *net.UDPAddr, n int) {
	pkt := make([]byte, 12+voice.Frame)
	pkt[0], pkt[1] = 0x80, 8
	in := tone(600, 8000, n*voice.Frame)
	for i := range n {
		pkt[3] = byte(i + 1)
		for k, s := range in[i*voice.Frame : (i+1)*voice.Frame] {
			pkt[12+k] = voice.ALawEncode(s)
		}
		o.rtp.WriteToUDP(pkt, to)
		time.Sleep(2 * time.Millisecond)
	}
}

// Töliq qönğiroq: röyxat, tasdiq, ikki tomonlama ovoz, re-INVITE, robot göşakni qöyadi, yopilişda röyxatdan öçadi.
func TestCall(t *testing.T) {
	o := newOperator(t)
	var mu sync.Mutex
	var heard []int16
	calls := make(chan *Call, 1)
	tr, err := Start(Config{Host: o.host(), User: "712000000", Password: "maxfiy-parol", Listen: "127.0.0.1:0", Log: t.Logf}, func(c *Call) {
		if !c.Answer() {
			t.Error("javob tasdiqlanmadi")
			return
		}
		q := &voice.Queue{}
		q.Add(tone(1000, 8000, 8000))
		go c.Read(func(p []int16) { mu.Lock(); heard = append(heard, p...); mu.Unlock() })
		go c.Write(q)
		calls <- c
	})
	if err != nil {
		t.Fatal(err)
	}
	online(t, tr)
	if u := o.contact(); !strings.HasSuffix(u, "@203.0.113.7:40001") || strings.Contains(u, "712000000") {
		t.Errorf("Contact: %s", u)
	}
	o.send("INVITE", "", "k1", "a", 1, "", from1, o.sdp("127.0.0.2"))
	m := o.final()
	if m.Status != 200 || !strings.Contains(m.Body, "a=rtpmap:8 PCMA") || strings.Contains(m.Body, "G729") {
		t.Fatalf("%d %s", m.Status, m.Body)
	}
	tag := Param(m.Get("to"), "tag")
	o.send("ACK", "", "k1", "b", 1, tag, from1, "")
	c := <-calls
	if c.Phone() != "+998901112233" {
		t.Errorf("raqam: %q", c.Phone())
	}
	o.talk(rtpPort(t, m), 50)
	until(t, "robot ovozi operatorda", func() bool { return loud(o.heard()) })
	mu.Lock()
	if !loud(heard) {
		t.Error("mijoz ovozi kelmadi")
	}
	mu.Unlock()
	o.send("INVITE", "", "k1", "c", 2, tag, from1, o.sdp("127.0.0.2")) // operator muddatni uzaytirdi
	if m = o.final(); m.Status != 200 {
		t.Errorf("re-INVITE: %d", m.Status)
	}
	// Ovoz boşqa serverga köçdi; keçikkan eski sörov uni orqaga qaytarmaydi, takroriy paketga öşa javob.
	media := func(want string) {
		t.Helper()
		until(t, "ovoz manzili "+want, func() bool { c.mu.Lock(); defer c.mu.Unlock(); return c.media.String() == want })
	}
	o.send("INVITE", "", "k1", "e", 4, tag, from1, o.sdp("127.0.0.3"))
	o.final()
	media("127.0.0.3")
	o.send("INVITE", "", "k1", "d", 3, tag, from1, o.sdp("127.0.0.2"))
	if m = o.final(); m.Status != 500 {
		t.Errorf("eski re-INVITE: %d", m.Status)
	}
	o.send("INVITE", "", "k1", "e", 4, tag, from1, o.sdp("127.0.0.3"))
	if m = o.final(); m.Status != 200 {
		t.Errorf("takroriy re-INVITE: %d", m.Status)
	}
	media("127.0.0.3")
	// SDP siz sörov: biz manzilimizni aytamiz, operatorniki ACK da keladi.
	o.send("INVITE", "", "k1", "f", 5, tag, from1, "")
	if m = o.final(); m.Status != 200 || !strings.Contains(m.Body, "m=audio") {
		t.Errorf("SDP siz re-INVITE: %d %s", m.Status, m.Body)
	}
	o.send("ACK", "", "k1", "g", 5, tag, from1, o.sdp("127.0.0.2"))
	media("127.0.0.2")
	c.Hangup("bye")
	select {
	case b := <-o.robotBy:
		if b.URI != "sip:gw@10.1.1.1:5070" || !strings.Contains(b.Get("route"), o.host()) {
			t.Errorf("BYE yöli: %s %s", b.URI, b.Get("route"))
		}
	case <-time.After(5 * time.Second):
		t.Error("robot göşakni qöymadi")
	}
	if c.EndReason() != "bye" {
		t.Errorf("sabab: %s", c.EndReason())
	}
	tr.Close()
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.regs[len(o.regs)-1].Get("expires") != "0" {
		t.Error("röyxatdan öçmadi")
	}
}

func TestRegister(t *testing.T) {
	for _, x := range []struct {
		name  string
		prep  func(*operator)
		pass  string
		want  string
		tries int
	}{
		{"qop siz", func(o *operator) { o.qop = "" }, "maxfiy-parol", StateOK, 3},
		{"sha256", func(o *operator) { o.alg = "SHA-256" }, "maxfiy-parol", StateOK, 3},
		{"min-expires", func(o *operator) { o.minExp = 1800 }, "maxfiy-parol", StateOK, 5},
		{"parol xato", func(o *operator) {}, "boshqa", StateBadLogin, 2},
		{"403", func(o *operator) { o.code = 403 }, "maxfiy-parol", StateRefused, 1},
		{"md5-sess", func(o *operator) { o.alg = "MD5-sess" }, "maxfiy-parol", StateBadMethod, 1},
		{"jim", func(o *operator) { o.mute = true }, "maxfiy-parol", StateNoAnswer, 7},
	} {
		t.Run(x.name, func(t *testing.T) {
			t.Parallel()
			o := newOperator(t)
			o.mu.Lock() // operator allaqaçon tinglayapti
			x.prep(o)
			o.mu.Unlock()
			tr := start(t, o, x.pass, nil)
			until(t, x.want, func() bool { return tr.State().Code == x.want })
			time.Sleep(700 * time.Millisecond)
			o.mu.Lock()
			defer o.mu.Unlock()
			if o.tries > x.tries {
				t.Errorf("urinişlar: %d", o.tries)
			}
		})
	}
}

// Kim qönğiroq qila oladi: begona manzil, bizga atalmagan raqam, majburiy kengaytma, bandlik, çiquvçi yöl.
func TestGuards(t *testing.T) {
	o := newOperator(t)
	tr := start(t, o, "maxfiy-parol", func(c *Call) { c.Answer() })
	online(t, tr)
	x, _ := net.DialUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 2)}, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: tr.port()})
	defer x.Close()
	fmt.Fprintf(x, "INVITE %s SIP/2.0\r\nVia: SIP/2.0/UDP 127.0.0.2;branch=z9hG4bKz\r\nFrom: <sip:901234567@x>;tag=1\r\nTo: <sip:7@x>\r\nCall-ID: begona\r\nCSeq: 1 INVITE\r\nContent-Length: 0\r\n\r\n", o.contact())
	x.SetReadDeadline(time.Now().Add(400 * time.Millisecond))
	if n, err := x.Read(make([]byte, 2000)); err == nil {
		t.Errorf("begona manzilga javob berildi: %d", n)
	}
	status := func(want int) *Message {
		t.Helper()
		m := o.final()
		if m.Status != want {
			t.Errorf("javob %d, kutilgan %d", m.Status, want)
		}
		return m
	}
	o.send("INVITE", "sip:998712223344@1.2.3.4", "u1", "a", 1, "", from1, o.sdp("127.0.0.2"))
	status(404)
	if r := tr.State().Refused; r != "998712223344" {
		t.Errorf("rad etilgan manzil körinmadi: %q", r)
	}
	o.send("INVITE", "", "r1", "a", 1, "", from1+"Require: 100rel\r\n", o.sdp("127.0.0.2"))
	if m := status(420); m.Get("unsupported") != "100rel" {
		t.Error("unsupported yöq")
	}
	o.send("INVITE", "", "r2", "a", 1, "yoq", from1, o.sdp("127.0.0.2"))
	status(481)
	o.send("INVITE", "", "r3", "a", 1, "", from1, strings.ReplaceAll(o.sdp("127.0.0.2"), "18 8 101", "18"))
	status(488)
	o.send("REFER", "", "r4", "a", 1, "", from1, "")
	status(405)
	o.send("OPTIONS", "", "op", "a", 1, "", from1, "")
	status(200)
	// Öz raqami bilan kelgan qönğiroq olinadi, ikkinçisi band.
	o.send("INVITE", "sip:+998971234567@1.2.3.4", "k1", "a", 1, "", from1, o.sdp("127.0.0.2"))
	tag := Param(status(200).Get("to"), "tag")
	o.send("ACK", "", "k1", "b", 1, tag, from1, "")
	o.send("INVITE", "", "k2", "a", 1, "", from1, o.sdp("127.0.0.2"))
	status(486)
	// Boşqa belgi bilan kelgan BYE suhbatni uzmaydi, töğrisi uzadi.
	c := tr.call("k1")
	o.send("BYE", "", "k1", "c", 2, tag, strings.Replace(from1, "m1", "zz", 1), "")
	status(481)
	o.send("BYE", "", "k1", "c", 2, "", from1, "")
	status(481)
	if c.over() {
		t.Fatal("begona BYE suhbatni uzdi")
	}
	o.send("BYE", "", "k1", "d", 3, tag, from1, "")
	status(200)
	if c.EndReason() != EndCaller {
		t.Errorf("sabab: %s", c.EndReason())
	}
}

// Javobimizni körmagan odam (belgisi notöğri ACK) suhbat oçolmaydi: Answer kutib turadi.
func TestAnswerNeedsRealAck(t *testing.T) {
	o := newOperator(t)
	got := make(chan bool, 1)
	tr := start(t, o, "maxfiy-parol", func(c *Call) { got <- c.Answer() })
	online(t, tr)
	o.send("INVITE", "", "k1", "a", 1, "", from1, o.sdp("127.0.0.2"))
	tag := Param(o.final().Get("to"), "tag")
	o.send("ACK", "", "k1", "b", 1, "taxmin", from1, "")
	o.send("ACK", "", "k1", "b", 1, "", from1, "")
	select {
	case <-got:
		t.Fatal("soxta ACK qabul qilindi")
	case <-time.After(400 * time.Millisecond):
	}
	o.send("ACK", "", "k1", "b", 1, tag, from1, "")
	if !<-got {
		t.Error("töğri ACK qabul qilinmadi")
	}
}

// SDP da körsatilgan manzil jim bölsa unga ovoz oqimi yuborilmaydi, qönğiroq uziladi.
func TestSilentMedia(t *testing.T) {
	if testing.Short() {
		t.Skip("16 soniya")
	}
	t.Parallel()
	o := newOperator(t)
	calls := make(chan *Call, 1)
	tr := start(t, o, "maxfiy-parol", func(c *Call) {
		if c.Answer() {
			q := &voice.Queue{}
			q.Add(tone(1000, 8000, 8000*30))
			go c.Write(q)
			go c.Read(func([]int16) {})
			calls <- c
		}
	})
	online(t, tr)
	o.send("INVITE", "", "k1", "a", 1, "", from1, o.sdp("127.0.0.2"))
	o.send("ACK", "", "k1", "b", 1, Param(o.final().Get("to"), "tag"), from1, "")
	c := <-calls
	if r := c.EndReason(); r != EndNoAudio {
		t.Errorf("sabab: %s", r)
	}
	if n := len(o.heard()); n > 8000*6 {
		t.Errorf("jim manzilga %d soniya ovoz yuborildi", n/8000)
	}
}

// Qönğiroq kodidagi panic dasturni yiqitmaydi va göşak qöyiladi; mijoz voz keçsa Answer false qaytaradi.
func TestPanicAndCancel(t *testing.T) {
	o := newOperator(t)
	hold := make(chan struct{})
	got := make(chan bool, 1)
	tr := start(t, o, "maxfiy-parol", func(c *Call) {
		if c.ID() == "p" {
			panic("sinov")
		}
		<-hold
		got <- c.Answer()
	})
	online(t, tr)
	o.send("INVITE", "", "p", "a", 1, "", from1, o.sdp("127.0.0.2"))
	if m := o.final(); m.Status != 480 {
		t.Errorf("panic: %d", m.Status)
	}
	o.send("ACK", "", "p", "a", 1, Param(from1, "x"), from1, "")
	o.send("INVITE", "", "q", "a2", 1, "", from1, o.sdp("127.0.0.2"))
	until(t, "qönğiroq keldi", func() bool { return tr.call("q") != nil })
	o.send("CANCEL", "", "q", "a2", 1, "", from1, "")
	for _, want := range []int{200, 487} {
		m := o.final()
		for m.Get("call-id") != "q" {
			m = o.final()
		}
		if m.Status != want {
			t.Errorf("CANCEL: %d, kutilgan %d", m.Status, want)
		}
	}
	close(hold)
	if <-got {
		t.Error("bekor qilingan qönğiroqqa javob berildi")
	}
}

func TestCaller(t *testing.T) {
	tr := &Trunk{cfg: Config{User: "712000000", Own: []string{"971234567"}}}
	for _, x := range []struct {
		h    map[string]string
		want string
	}{
		{map[string]string{"from": `"Ali" <sip:+998901112233@op;user=phone>;tag=1`}, "+998901112233"},
		{map[string]string{"from": `<sip:998971234567@op>`}, ""},
		{map[string]string{"from": `<sip:712000000@op>`, "p-asserted-identity": "<tel:+998-90-111-22-33>"}, "+998901112233"},
		{map[string]string{"from": `"Anonymous" <sip:anonymous@anonymous.invalid>;tag=1`}, ""},
		{map[string]string{"from": `<sip:anonymous@x>`, "p-asserted-identity": "<sip:901112233@op>", "privacy": "id"}, ""},
		{map[string]string{"from": `<sip:901112233@op>`, "privacy": "critical; id"}, ""},
		{map[string]string{"from": `<sip:901112233@op>`, "privacy": "none"}, "901112233"},
		{map[string]string{"from": `<sip:939998877@op>`, "diversion": "<sip:+998939998877@op>;reason=no-answer"}, ""},
		{map[string]string{"from": `<sip:1001@op>`}, ""},
		// From ni qönğiroq qilgan odam yozadi, qolgan ikkisini operator.
		{map[string]string{"from": `<sip:901112233@op>`, "p-asserted-identity": "<tel:+998935554433>"}, "+998935554433"},
		{map[string]string{"from": `<sip:901112233@op>`, "remote-party-id": "<sip:935554433@op>;party=calling"}, "935554433"},
		{map[string]string{"from": `<sip:901112233@op>`, "p-asserted-identity": "<sip:971234567@op>"}, "901112233"},
	} {
		m := &Message{Header: map[string][]string{}}
		for k, v := range x.h {
			m.Header[k] = []string{v}
		}
		if got := tr.caller(m); got != x.want {
			t.Errorf("%v: %q, kutilgan %q", x.h, got, x.want)
		}
	}
}

// Internetdagi operator ovozni içki tarmoqqa yönaltira olmaydi.
func TestMediaAddress(t *testing.T) {
	for _, x := range []struct{ src, sdp, want string }{
		{"8.8.8.8:5060", "192.168.1.1", "8.8.8.8"},
		{"8.8.8.8:5060", "127.0.0.1", "8.8.8.8"},
		{"8.8.8.8:5060", "9.9.9.9", "9.9.9.9"},
		{"8.8.8.8:5060", "239.1.1.1", "8.8.8.8"},
		{"192.168.1.5:5060", "192.168.1.6", "192.168.1.6"},
		{"8.8.8.8:5060", "0.0.0.0", "8.8.8.8"},
	} {
		c := &Call{src: netip.MustParseAddrPort(x.src)}
		c.setRemote(&offer{port: 4000, addr: netip.MustParseAddr(x.sdp)})
		if c.media.String() != x.want {
			t.Errorf("%s + %s: %s", x.src, x.sdp, c.media)
		}
	}
}

// TestMediaPort - ovoz bitta portdan olinadi: boşqa oqim javob ovozini öziga burib ololmaydi, port almaşgani esa jimlikdan
// yoki operator xabaridan keyin qabul qilinadi.
func TestMediaPort(t *testing.T) {
	c, now := &Call{src: netip.MustParseAddrPort("8.8.8.8:5060")}, time.Now()
	sdp := &offer{port: 4000, addr: netip.MustParseAddr("8.8.8.8")}
	c.setRemote(sdp)
	for _, x := range []struct {
		port  uint16
		after time.Duration
		want  bool
	}{{4002, 0, true}, {4002, time.Second, true}, {5555, time.Second, false}, {4002, 1500 * time.Millisecond, true}, {5555, 3 * time.Second, false}, {5555, 4 * time.Second, true}, {4002, 4 * time.Second, false}} {
		if got := c.heardFrom(netip.AddrPortFrom(sdp.addr, x.port), now.Add(x.after)); got != x.want || got && c.remote.Port() != x.port || !got && c.remote.Port() == x.port {
			t.Errorf("%+v: %v, ovoz %s ga ketadi", x, got, c.remote)
		}
	}
}

// TestMediaMoved - operator ovozni boşqa portga köçirdi: eski portdan keçikkan paket robot ovozini orqaga qaytarmaydi.
// Manzil özgarmagan bölsa (muddat uzaytiriş) NAT ortidagi haqiqiy port saqlanadi.
func TestMediaMoved(t *testing.T) {
	c, now, ip := &Call{src: netip.MustParseAddrPort("8.8.8.8:5060")}, time.Now(), netip.MustParseAddr("8.8.8.8")
	heard := func(port uint16, want bool) {
		t.Helper()
		if got := c.heardFrom(netip.AddrPortFrom(ip, port), now); got != want || want && c.remote.Port() != port {
			t.Fatalf("port %d: %v, ovoz %s ga ketadi", port, got, c.remote)
		}
	}
	c.setRemote(&offer{port: 4000, addr: ip})
	heard(4000, true)
	c.setRemote(&offer{port: 6000, addr: ip})
	heard(4000, false)
	heard(6000, true)
	now = now.Add(3 * time.Second)
	heard(7000, true)
	c.setRemote(&offer{port: 6000, addr: ip})
	if c.remote.Port() != 7000 {
		t.Fatalf("muddat uzaytirilgaç ovoz %s ga ketadi", c.remote)
	}
}

// TestReinviteOffer - suhbat içidagi SDP siz sörovga hozirgi kodek bilan, ikki tomonlama ovoz taklif qilinadi; SDP raqami
// har safar oşadi, aks holda operator özgarişni kutmaydi.
func TestReinviteOffer(t *testing.T) {
	o := newOperator(t)
	tr := start(t, o, "maxfiy-parol", func(c *Call) { c.Answer() })
	online(t, tr)
	o.send("INVITE", "", "k1", "a", 1, "", from1, o.sdp("127.0.0.2"))
	tag := Param(o.final().Get("to"), "tag")
	o.send("ACK", "", "k1", "b", 1, tag, from1, "")
	want := func(seq int, body string, parts ...string) {
		t.Helper()
		o.send("INVITE", "", "k1", fmt.Sprint("r", seq), seq, tag, from1, body)
		m := o.final()
		for _, p := range parts {
			if m.Status != 200 || !strings.Contains(m.Body, p) {
				t.Fatalf("%d: %q yöq: %s", m.Status, p, m.Body)
			}
		}
		o.send("ACK", "", "k1", fmt.Sprint("k", seq), seq, tag, from1, "")
	}
	hold := strings.Replace(o.sdp("127.0.0.2"), "18 8 101", "0", 1) + "a=sendonly\r\n"
	want(2, hold, "RTP/AVP 0\r\n", "a=recvonly", "o=- 1 2 ")
	want(3, "", "RTP/AVP 0\r\n", "a=sendrecv", "o=- 1 3 ")
}

// TestListenOnly - operator faqat eşitadi (recvonly): undan ovoz kelmasligi tabiiy, suhbat uzilmaydi.
func TestListenOnly(t *testing.T) {
	if testing.Short() {
		t.Skip("17 soniya")
	}
	t.Parallel()
	o := newOperator(t)
	calls := make(chan *Call, 1)
	tr := start(t, o, "maxfiy-parol", func(c *Call) {
		if c.Answer() {
			go c.Read(func([]int16) {})
			calls <- c
		}
	})
	online(t, tr)
	o.send("INVITE", "", "k1", "a", 1, "", from1, o.sdp("127.0.0.2"))
	tag := Param(o.final().Get("to"), "tag")
	o.send("ACK", "", "k1", "b", 1, tag, from1, "")
	c := <-calls
	o.send("INVITE", "", "k1", "c", 2, tag, from1, o.sdp("127.0.0.2")+"a=recvonly\r\n")
	o.final()
	select {
	case <-c.Done():
		t.Fatalf("uzildi: %s", c.EndReason())
	case <-time.After(noAudio + 2*time.Second):
	}
}

// TestCloseWait - yopiliş paytida kelgan qönğiroq röyxatga tuşmaydi, Wait esa boşlanganining yakunini kutadi.
func TestCloseWait(t *testing.T) {
	o := newOperator(t)
	in, out := make(chan struct{}), make(chan struct{})
	tr, err := Start(Config{Host: o.host(), User: "712000000", Password: "maxfiy-parol", Listen: "127.0.0.1:0", Log: t.Logf}, func(c *Call) {
		close(in)
		<-out
	})
	if err != nil {
		t.Fatal(err)
	}
	online(t, tr)
	o.send("INVITE", "", "k1", "a", 1, "", from1, o.sdp("127.0.0.2"))
	<-in
	tr.Close()
	if tr.add(&Call{id: "k2"}) {
		t.Error("yopilgan ulanişga qönğiroq qöşildi")
	}
	done := make(chan struct{})
	go func() { tr.Wait(); close(done) }()
	select {
	case <-done:
		t.Error("Wait suhbat tugamasdan qaytdi")
	case <-time.After(200 * time.Millisecond):
	}
	close(out)
	<-done
}

func TestStartRejectsBadConfig(t *testing.T) {
	for _, c := range []Config{{Host: "http://x", User: "1"}, {Host: "a b", User: "1"}, {Host: "x:99999", User: "1"}, {Host: "", User: "1"},
		{Host: "x.uz", User: ""}, {Host: "x.uz", User: "1\r\nX: y"}, {Host: "x.uz", User: "1@y"}, {Host: "x.uz", User: "1", Password: "a\nb"}} {
		if tr, err := Start(c, nil); err == nil {
			tr.Close()
			t.Errorf("%+v qabul qilindi", c)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte("INVITE sip:1@x SIP/2.0\r\nv: SIP/2.0/UDP 1.1.1.1;rport,x\r\nf: <sip:1@x>;tag=1\r\nt: <sip:2@x>\r\ni: 1\r\nCSeq: 1 INVITE\r\nl: 0\r\n\r\nm=audio 4000 RTP/AVP 0 8"))
	f.Add([]byte("SIP/2.0 401 X\r\nWWW-Authenticate: Digest realm=\"a\", nonce=\"b\"\r\n  davomi\r\n\r\n"))
	f.Fuzz(func(t *testing.T, b []byte) {
		m, err := Parse(b)
		if err != nil {
			return
		}
		// Javob qayta öqiladi va unda begona sarlavha paydo bölmaydi.
		r, err := Parse([]byte(response(m, netip.MustParseAddrPort("1.2.3.4:5"), 200, "OK", "t", "", "")))
		if err != nil {
			t.Fatalf("%v: %q", err, b)
		}
		for k := range r.Header {
			if !strings.Contains(" via record-route from to call-id cseq user-agent content-length ", " "+k+" ") {
				t.Fatalf("begona sarlavha %q: %q", k, b)
			}
		}
		tr := &Trunk{cfg: Config{User: "712000000"}}
		tr.caller(m)
		pickChallenge(m)
		if o, err := parseSDP(m.Body); err == nil {
			o.answer("1.2.3.4", 1, 1)
		}
	})
}

func FuzzSDP(f *testing.F) {
	f.Add("m=audio 1 RTP/AVP 0 101\r\nc=IN IP4 1.2.3.4/3\r\na=rtpmap:101 telephone-event/8000\r\na=sendonly\r\nm=video 2 RTP/AVP 9")
	f.Fuzz(func(t *testing.T, s string) {
		if o, err := parseSDP(s); err == nil {
			if _, err := parseSDP(o.answer("1.2.3.4", 9, 1)); err != nil && o.dir != "" {
				t.Fatalf("öz javobimiz öqilmadi: %v\n%q", err, s)
			}
		}
	})
}

func FuzzRTP(f *testing.F) {
	f.Add([]byte{0x80, 8, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 1, 2, 3})
	f.Add([]byte{0xB1, 8, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 1, 5, 1})
	f.Fuzz(func(t *testing.T, b []byte) {
		if _, d, ok := parseRTP(b, 8); ok && len(d) == 0 {
			t.Fatal("böş ovoz")
		}
	})
}
