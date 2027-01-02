package api

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/internal/llm/livetest"
	"github.com/Debetuz/irmoqdev/internal/sip"
	"github.com/Debetuz/irmoqdev/internal/voice"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Liniya sikli: haqiqiy SIP va RTP paketlari, soxta operator (UDP) va soxta Gemini.

type phoneOperator struct {
	t     *testing.T
	c     *net.UDPConn
	mu    sync.Mutex
	robot *net.UDPAddr
	regs  []string // Expires qiymatlari
	uri   string
	tag   string // oxirgi javobdagi robot belgisi (To tag)
	heard int    // robotdan kelgan baland ovoz namunalari
	deaf  bool   // röyxatdan öçiriş sörovi javobsiz qoladi
	resp  chan *sip.Message
	byes  chan *sip.Message
	n     int
}

func newPhoneOperator(t *testing.T) *phoneOperator {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	o := &phoneOperator{t: t, c: c, resp: make(chan *sip.Message, 50), byes: make(chan *sip.Message, 10)}
	done := make(chan struct{})
	go func() {
		defer close(done)
		b := make([]byte, 65535)
		for {
			n, from, err := c.ReadFromUDP(b)
			if err != nil {
				if strings.Contains(err.Error(), "closed") {
					return
				}
				continue
			}
			if n > 12 && b[0] == 0x80 { // RTP ham şu portga keladi
				o.mu.Lock()
				for _, x := range b[12:n] {
					if s := voice.ALawDecode(x); s > 3000 || s < -3000 {
						o.heard++
					}
				}
				o.mu.Unlock()
				continue
			}
			m, err := sip.Parse(b[:n])
			if err != nil {
				continue
			}
			switch m.Method {
			case "":
				o.resp <- m
				continue
			case "REGISTER":
				o.mu.Lock()
				o.robot, o.uri = from, sip.URIOf(m.Get("contact"))
				o.regs = append(o.regs, m.Get("expires"))
				deaf := o.deaf && m.Get("expires") == "0"
				o.mu.Unlock()
				if deaf {
					continue
				}
			case "BYE":
				o.byes <- m
			}
			c.WriteToUDP(fmt.Appendf(nil, "SIP/2.0 200 OK\r\nVia: %s\r\nFrom: %s\r\nTo: %s;tag=op\r\nCall-ID: %s\r\nCSeq: %s\r\nContact: %s;expires=120\r\nContent-Length: 0\r\n\r\n",
				m.Get("via"), m.Get("from"), m.Get("to"), m.Get("call-id"), m.Get("cseq"), m.Get("contact")), from)
		}
	}()
	t.Cleanup(func() { c.Close(); <-done })
	return o
}

func (o *phoneOperator) host() string { return o.c.LocalAddr().String() }

func (o *phoneOperator) send(method, id string, cseq int, phone, toTag, body string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if toTag != "" {
		toTag = ";tag=" + toTag
	}
	ct := ""
	if body != "" {
		ct = "Content-Type: application/sdp\r\n"
	}
	o.n++
	o.c.WriteToUDP(fmt.Appendf(nil, "%s %s SIP/2.0\r\nVia: SIP/2.0/UDP %s;branch=z9hG4bK%d\r\nFrom: <sip:%s@op.uz>;tag=m1\r\nTo: <sip:712000000@op.uz>%s\r\nCall-ID: %s\r\nCSeq: %d %s\r\nContact: <sip:gw@%s>\r\n%sContent-Length: %d\r\n\r\n%s",
		method, o.uri, o.host(), o.n, phone, toTag, id, cseq, method, o.host(), ct, len(body), body), o.robot)
}

// call - mijoz qönğirogi; 200 bölmasa nil qaytadi.
func (o *phoneOperator) call(id, phone string) (rtp *net.UDPAddr, status int) {
	o.t.Helper()
	port := o.c.LocalAddr().(*net.UDPAddr).Port
	o.send("INVITE", id, 1, phone, "", fmt.Sprintf("v=0\r\no=- 1 1 IN IP4 127.0.0.1\r\ns=-\r\nc=IN IP4 127.0.0.1\r\nt=0 0\r\nm=audio %d RTP/AVP 8\r\na=rtpmap:8 PCMA/8000\r\n", port))
	for end := time.After(10 * time.Second); ; {
		select {
		case m := <-o.resp:
			if m.Status < 200 || m.Get("call-id") != id {
				continue
			}
			o.tag = sip.Param(m.Get("to"), "tag")
			o.send("ACK", id, 1, phone, o.tag, "")
			if m.Status == 200 {
				var p int
				fmt.Sscanf(m.Body[strings.Index(m.Body, "m=audio ")+8:], "%d", &p)
				rtp = &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: p}
			}
			return rtp, m.Status
		case <-end:
			o.t.Fatal("robot javob bermadi")
		}
	}
}

// talk - mijoz ovozi stop yopilguniça (50 paket/s).
func (o *phoneOperator) talk(to *net.UDPAddr, stop <-chan struct{}) {
	pkt := make([]byte, 12+voice.Frame)
	pkt[0], pkt[1] = 0x80, 8
	for i := 0; ; i++ {
		pkt[2], pkt[3] = byte(i>>8), byte(i)
		for k := range voice.Frame {
			pkt[12+k] = voice.ALawEncode(int16(9000 * math.Sin(float64(i*voice.Frame+k)*0.4)))
		}
		select {
		case <-stop:
			return
		case <-time.After(20 * time.Millisecond):
		}
		o.c.WriteToUDP(pkt, to)
	}
}

func (b *phoneBench) startLine(o *phoneOperator, change func(*phoneConfig)) {
	b.t.Helper()
	b.srv.phone().times.retry = 50 * time.Millisecond
	b.srv.phone().times.renew = 50 * time.Millisecond
	b.srv.phone().times.idle = 50 * time.Millisecond
	b.config(func(c *phoneConfig) {
		c.Host = o.host()
		if change != nil {
			change(c)
		}
	})
	ctx, cancel := context.WithCancel(context.Background())
	b.srv.StartPhone(ctx)
	b.t.Cleanup(func() { cancel(); <-b.srv.stopPhone() })
}

func waitLine(t *testing.T, s *Server, want string) {
	t.Helper()
	got := ""
	for range 400 {
		if l := s.phoneLine("sales"); l != nil {
			if got, _, _ = l.state(); got == want {
				return
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("liniya holati %q, kutilgan %q", got, want)
}

const lineOnline = sip.StateOK

// TestPhoneLine_Call - töliq zanjir: operator, SIP, ovoz, SI, asboblar, hujjat, jurnal; sözlaşuv paytida öçiriş göşakni qöyadi.
func TestPhoneLine_Call(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	o := newPhoneOperator(t)
	b.startLine(o, nil)
	waitLine(t, b.srv, lineOnline)

	got := make(chan *phoneCall, 1)
	go func() {
		c := &phoneCall{phoneBench: b}
		c.ai = b.ai.Accept(t)
		got <- c
	}()
	rtp, status := o.call("k1", "+998901112233")
	if status != 200 {
		t.Fatalf("javob: %d", status)
	}
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() { o.talk(rtp, stop) })
	defer wg.Wait()
	defer close(stop)
	c := <-got
	c.ai.Next(t)
	c.quote("3")
	loud := make([]int16, 24000*12/10)
	for i := range loud {
		loud[i] = int16(9000 * math.Sin(float64(i)*0.2))
	}
	c.ai.Say("jami 4501.50", loud)
	c.ai.Done()
	time.Sleep(1700 * time.Millisecond) // haqiqiy vaqt: telefon ovozni tezlatmaydi
	c.ai.Hear("ha, yozing")
	if r := c.ai.Tool(t, "PhoneOrder", map[string]any{}); r["status"] == nil {
		t.Fatalf("buyurtma: %v", r)
	}
	if n := len(c.ai.Heard()); n < 16000 {
		t.Errorf("SI mijoz ovozini eşitmadi: %d namuna", n)
	}
	o.mu.Lock()
	heard := o.heard
	o.mu.Unlock()
	if heard < 4000 {
		t.Errorf("mijoz robot ovozini eşitmadi: %d namuna", heard)
	}
	if os := b.orders(); len(os) != 1 || fmt.Sprint(os[0]["phone"]) != "+998901112233" {
		t.Fatalf("hujjat: %v", os)
	}
	// Ikkinçi qönğiroq band: bitta suhbat.
	if _, status := o.call("k2", "+998907778899"); status != 486 {
		t.Errorf("ikkinçi qönğiroq: %d", status)
	}
	b.config(func(c *phoneConfig) { c.Enabled = false })
	b.srv.phoneRestart("sales")
	select {
	case <-o.byes:
	case <-time.After(5 * time.Second):
		t.Fatal("öçirilgan liniya göşakni qöymadi")
	}
	waitLine(t, b.srv, phoneOff)
	rec, _ := b.journal()
	if rec.EndReason != sip.EndShutdown || rec.Orders != 1 || rec.Seconds < 2 {
		t.Fatalf("jurnal: %+v", rec)
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.regs[len(o.regs)-1] != "0" {
		t.Error("operator röyxatidan öçmadi")
	}
}

// TestPhoneLine_States - yoqilmagan liniya bazaga ham, diskka ham tegmaydi; baza nusxasi va boşqa kalit javob bermaydi.
func TestPhoneLine_States(t *testing.T) {
	reg := phoneReg(t, nil)
	key := filepath.Join(t.TempDir(), "k", "secret.key")
	var srv *Server
	testServerSQLiteReg(t, reg, nil, func(s *Server) { srv = s; s.SecretFile = key })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv.StartPhone(ctx)
	waitLine(t, srv, phoneOff)
	<-srv.stopPhone()
	if _, err := os.Stat(key); err == nil {
		t.Error("liniya öçiq, lekin kalit fayli tuzildi")
	}
	if n, err := srv.Store.Count(ctx, storage.Query{Table: "irmoq_calls"}); err == nil {
		t.Errorf("liniya öçiq, lekin jadval oçildi: %d", n)
	}

	b := newPhoneBench(t, false, nil)
	o := newPhoneOperator(t)
	b.startLine(o, nil)
	waitLine(t, b.srv, lineOnline)
	for _, x := range []struct {
		want   string
		change func(*phoneConfig)
	}{
		{phoneNoLogin, func(c *phoneConfig) { c.Key = "" }},
		{phoneNoLogin, func(c *phoneConfig) { c.User = "" }},
		{phoneOtherPlace, func(c *phoneConfig) { c.Place = "boşqa|C:/nusxa.db" }},
		{phoneOtherPlace, func(c *phoneConfig) { c.Place = "" }},
		{phoneOtherKey, func(c *phoneConfig) { c.Key = strings.Replace(c.Key, "enc:v1:", "enc:v1:00", 1) }},
		{phoneOtherKey, func(c *phoneConfig) { c.Password = "oçiq-parol" }},
		{lineOnline, nil},
	} {
		b.config(func(c *phoneConfig) {
			c.Host = o.host()
			if x.change != nil {
				x.change(c)
			}
		})
		b.srv.phoneRestart("sales")
		waitLine(t, b.srv, x.want)
	}
}

// TestPhoneLine_Lease - bitta bazaga ikki server: liniyani bittasi yuritadi, u yopilsa ikkinçisi oladi.
func TestPhoneLine_Lease(t *testing.T) {
	forBothBases(t, func(t *testing.T, pg bool) {
		b := newPhoneBench(t, pg, nil)
		o := newPhoneOperator(t)
		b.startLine(o, nil)
		waitLine(t, b.srv, lineOnline)
		second := NewServer(b.srv.reg(), b.srv.Store)
		second.SecretFile = b.srv.SecretFile
		second.phone().times = b.srv.phone().times
		second.phone().listen = "127.0.0.1:0"
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		second.StartPhone(ctx)
		waitLine(t, second, phoneLeased)
		// Baza yozuvi boşqasiga ötdi (masalan tarmoq uzilib qaytdi): birinçisi telefonni darhol boşatadi.
		cs := b.srv.Store.(storage.CallStore)
		if err := cs.ReleaseLine(ctx, "sales", b.srv.phone().holder); err != nil {
			t.Fatal(err)
		}
		if ok, err := cs.LeaseLine(ctx, "sales", "begona", 700*time.Millisecond); err != nil {
			t.Fatal(err)
		} else if ok {
			waitLine(t, b.srv, phoneLeased)
			waitLine(t, second, phoneLeased)
		}
		<-b.srv.stopPhone()
		waitLine(t, second, lineOnline)
		<-second.stopPhone()
	})
}

// TestPhoneLine_OtherServer - sozlama boşqa serverda özgardi: öçirilgani ham, qayta yoqilgani ham şu yerda kuçga kiradi.
func TestPhoneLine_OtherServer(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	o := newPhoneOperator(t)
	b.startLine(o, nil)
	waitLine(t, b.srv, lineOnline)
	b.config(func(c *phoneConfig) { c.Enabled = false }) // bazaga yozildi, phoneRestart çaqirilmadi
	waitLine(t, b.srv, phoneOff)
	b.config(func(c *phoneConfig) { c.Host = o.host() })
	waitLine(t, b.srv, lineOnline)
}

// noLease - ijara sörovi javobsiz qoladigan baza.
type noLease struct {
	*sqlite.Engine
	fail atomic.Bool
}

func (n *noLease) LeaseLine(ctx context.Context, line, holder string, ttl time.Duration) (bool, error) {
	if n.fail.Load() {
		return false, errors.New("baza javob bermadi")
	}
	return n.Engine.LeaseLine(ctx, line, holder, ttl)
}

// TestPhoneLine_LeaseLost - baza javob bermay, ijara muddati ötdi: liniyani boşqa server olgan bölişi mumkin, qönğiroq olinmaydi.
func TestPhoneLine_LeaseLost(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	st := &noLease{Engine: b.srv.Store.(*sqlite.Engine)}
	b.srv.Store = st
	o := newPhoneOperator(t)
	b.startLine(o, nil)
	waitLine(t, b.srv, lineOnline)
	st.fail.Store(true)
	time.Sleep(200 * time.Millisecond)
	if got, _, _ := b.srv.phoneLine("sales").state(); got != lineOnline {
		t.Fatalf("muddat ötmay turib uzildi: %s", got)
	}
	l := b.srv.phoneLine("sales")
	l.mu.Lock()
	l.till = time.Now().Add(-time.Millisecond)
	l.mu.Unlock()
	waitLine(t, b.srv, phoneBaseError)
	st.fail.Store(false)
	waitLine(t, b.srv, lineOnline)
}

// TestPhoneLine_Reload - sxema qayta yuklandi (▶): yangi rol keyingi qönğiroqdan işlaydi, olib taşlangan liniya yopiladi, qaytgani oçiladi.
func TestPhoneLine_Reload(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	o := newPhoneOperator(t)
	b.startLine(o, nil)
	waitLine(t, b.srv, lineOnline)
	reload := func(change func(fstest.MapFS)) {
		t.Helper()
		if _, err := b.srv.reloadSchema(httptest.NewRequest("POST", "/", nil), phoneReg(t, change), true); err != nil {
			t.Fatal(err)
		}
	}
	title := func(id string) string {
		t.Helper()
		got := make(chan *livetest.Session, 1)
		go func() { got <- b.ai.Accept(t) }()
		if _, status := o.call(id, "+998901112233"); status != 200 {
			t.Fatalf("%d", status)
		}
		r := (<-got).Tool(t, "PhoneBad", map[string]any{"mode": "debt"})
		o.send("BYE", id, 2, "+998901112233", o.tag, "")
		for end := time.Now().Add(10 * time.Second); b.srv.phoneLine("sales").calls.Load() > 0; time.Sleep(20 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal("qönğiroq tugamadi")
			}
		}
		return fmt.Sprint(r["error"])
	}
	if got := title("r1"); got == "<nil>" {
		t.Fatal("rol qarzni öqidi")
	}
	before := b.srv.phoneLine("sales")
	reload(func(fs fstest.MapFS) {
		fs["roles/robot.yaml"].Data = []byte("kind: role\nname: PhoneRobot\npermissions:\n  catalogs: {Items: [read], Debts: [read]}\n  documents: {Order: [read, write]}\n")
	})
	if b.srv.phoneLine("sales") != before {
		t.Fatal("qayta yuklaş ulanişni uzdi")
	}
	if got := title("r2"); got != "<nil>" {
		t.Fatalf("yangi rol işlamadi: %s", got)
	}
	reload(func(fs fstest.MapFS) {
		fs["app.yaml"].Data = []byte("kind: app\n")
		for _, x := range []string{"call", "find", "quote", "order", "bad"} {
			delete(fs, "processors/"+x+".yaml")
		}
	})
	if b.srv.phoneLine("sales") != nil {
		t.Fatal("olib taşlangan liniya qoldi")
	}
	<-before.done
	reload(nil)
	waitLine(t, b.srv, lineOnline)
}

// TestPhoneLine_BackAgain - liniya sxemadan olinib darhol qaytarildi: yangisi eskisining yopilişini kutadi, aks holda bir
// login ikki marta ulanardi va eskisi yangi ijarani öçirardi.
func TestPhoneLine_BackAgain(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	o := newPhoneOperator(t)
	b.startLine(o, nil)
	waitLine(t, b.srv, lineOnline)
	old := b.srv.phoneLine("sales")
	o.mu.Lock()
	o.deaf = true // eskisi 1,5 s yopiladi
	o.mu.Unlock()
	for _, change := range []func(fstest.MapFS){func(fs fstest.MapFS) {
		fs["app.yaml"].Data = []byte("kind: app\n")
		for _, x := range []string{"call", "find", "quote", "order", "bad"} {
			delete(fs, "processors/"+x+".yaml")
		}
	}, nil} {
		if _, err := b.srv.reloadSchema(httptest.NewRequest("POST", "/", nil), phoneReg(t, change), true); err != nil {
			t.Fatal(err)
		}
	}
	waitLine(t, b.srv, lineOnline)
	select {
	case <-old.done:
	default:
		t.Fatal("yangi liniya eskisi yopilmasdan ulandi")
	}
	if ok, err := b.srv.Store.(storage.CallStore).LeaseLine(context.Background(), "sales", "boşqa", time.Minute); ok || err != nil {
		t.Fatalf("yangi liniyaning ijarasi yöqoldi: %v %v", ok, err)
	}
}

// TestPhoneLine_Purge - suhbat matni liniya öçiq bölsa ham muddatida öçadi.
func TestPhoneLine_Purge(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	cs := b.srv.Store.(storage.CallStore)
	for id, days := range map[string]int{"eski": 100, "yangi": 10} {
		if err := cs.SaveCall(context.Background(), storage.PhoneCallRecord{ID: id, Line: "sales", StartedAt: time.Now().AddDate(0, 0, -days), Seconds: 5, Detail: `{"texts":[]}`}); err != nil {
			t.Fatal(err)
		}
	}
	b.startLine(newPhoneOperator(t), func(c *phoneConfig) { c.Enabled = false })
	waitLine(t, b.srv, phoneOff)
	text := func(id string) string {
		r, err := cs.GetCall(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		return r.Detail
	}
	for end := time.Now().Add(5 * time.Second); text("eski") != ""; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("eski suhbat matni qoldi")
		}
	}
	if text("yangi") == "" {
		t.Fatal("yangi suhbat matni öçdi")
	}
}

// TestPhoneLine_Broken - ketma-ket 3 ta kod xatosi: liniya töxtaydi, dastur esa işlayveradi.
func TestPhoneLine_Broken(t *testing.T) {
	var bad atomic.Bool
	b := newPhoneBench(t, false, nil)
	b.srv.Now = func() time.Time {
		if bad.Load() {
			panic("sinov")
		}
		return time.Now()
	}
	o := newPhoneOperator(t)
	b.startLine(o, nil)
	waitLine(t, b.srv, lineOnline)
	bad.Store(true)
	for i := range phoneMaxPanics {
		if _, status := o.call(fmt.Sprint("p", i), "+998901112233"); status < 400 {
			t.Fatalf("xatoli qönğiroq olindi: %d", status)
		}
		if i < phoneMaxPanics-1 {
			waitLine(t, b.srv, lineOnline)
			time.Sleep(100 * time.Millisecond) // oldingi qönğiroq yopiladi
		}
	}
	waitLine(t, b.srv, phoneBroken)
	bad.Store(false)
	b.srv.phoneRestart("sales")
	waitLine(t, b.srv, lineOnline)
}
