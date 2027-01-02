package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/internal/llm/livetest"
	"github.com/Debetuz/irmoqdev/internal/sip"
	"github.com/Debetuz/irmoqdev/internal/vault"
	"github.com/Debetuz/irmoqdev/internal/voice"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Telefon roboti (O148): soxta ovoz yöli va soxta Gemini bilan. SIP bilan birga - phone_sip_test.go.

const phoneApp = `kind: app
phone_lines:
  - name: sales
    synonyms: {ru: "Продажи"}
    handler: Processor.PhoneCall
    role: PhoneRobot
    languages: [uz-Cyrl, ru]
    prices: {audio_in: "3", text_in: "0.75", audio_out: "12", text_out: "4.5"}
    tools:
      - {processor: PhoneFind, description: "Finds products by name."}
      - {processor: PhoneBad, description: "Test."}
      - processor: PhoneQuote
        description: "Price and sum of the whole order."
        rows:
          - {name: item, type: ref, ref: Catalog.Items}
          - {name: quantity, type: decimal, precision: 15, scale: 3, optional: true}
        offer: true
      - processor: PhoneOrder
        description: "Saves the order."
        needs_offer: true
`

const phoneSum = `  price := func(id) { return query.run("SELECT i.title AS title, i.price AS price FROM Catalog.Items AS i WHERE i.id = &id", {id: id})[0] }
`

func phoneFiles() fstest.MapFS {
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	return fstest.MapFS{
		"app.yaml":            f(phoneApp),
		"catalogs/items.yaml": f("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: price, type: decimal, precision: 18, scale: 2}\n"),
		"catalogs/debts.yaml": f("kind: catalog\nname: Debts\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: item, type: ref, ref: Catalog.Items}\n"),
		"documents/order.yaml": f("kind: document\nname: Order\nheader:\n  - {name: phone, type: string, length: 30, optional: true}\n  - {name: note, type: string, length: 1000, optional: true}\n  - {name: total, type: decimal, precision: 18, scale: 2}\n" +
			"tabular_sections:\n  rows:\n    - {name: item, type: ref, ref: Catalog.Items}\n    - {name: quantity, type: decimal, precision: 15, scale: 3}\n"),
		"documents/act.yaml":  f("kind: document\nname: Act\nheader:\n  - {name: note, type: string, length: 100, optional: true}\n"),
		"roles/robot.yaml":    f("kind: role\nname: PhoneRobot\npermissions:\n  catalogs: {Items: [read]}\n  documents: {Order: [read, write]}\n"),
		"roles/journal.yaml":  f("kind: role\nname: Listener\npermissions:\n  system: [phone_calls]\n"),
		"roles/outsider.yaml": f("kind: role\nname: Outsider\npermissions:\n  catalogs: {Items: [read]}\n"),
		"processors/call.yaml": f(`kind: processor
name: PhoneCall
script_inline: |
  if call.event == "start" {
    if call.phone == "+998900000000" { call.refuse("closed") }
    if call.phone != "+998900000000" { call.start({instructions: "You sell bricks. Languages: " + call.languages[0], begin: "[go]"}) }
  }
  if call.event == "end" && len(call.orders) > 0 { notify("role:admin", "yakun " + call.reason + " " + call.orders[0].id) }
`),
		"processors/find.yaml": f(`kind: processor
name: PhoneFind
params:
  - {name: text, type: string, length: 50}
script_inline: |
  out := []
  for r in query.run("SELECT i.id AS id, i.title AS title FROM Catalog.Items AS i WHERE i.title = &t", {t: params.text}) {
    out = append(out, {item: call.ref("Catalog.Items", r.id), name: r.title})
  }
  call.reply({items: out})
`),
		"processors/quote.yaml": f(`kind: processor
name: PhoneQuote
script_inline: |
` + phoneSum + `  total := decimal("0")
  rows := []
  ok := true
  for r in call.rows {
    p := price(r.item)
    if r.quantity != undefined && string(r.quantity) == "777" { for i := 0; i < 400000; i++ { } }
    if r.quantity == undefined { ok = false } else {
      total += p.price * decimal(r.quantity)
      rows = append(rows, {item: r.item, quantity: r.quantity})
    }
  }
  call.reply({total: string(total), ready: ok})
  if ok { call.offer({rows: rows, total: string(total)}) }
`),
		"processors/order.yaml": f(`kind: processor
name: PhoneOrder
params:
  - {name: name, type: string, length: 50, optional: true}
script_inline: |
` + phoneSum + `  if params.name == "slow" { for i := 0; i < 400000; i++ { } }
  if params.name == "reject" { reject("nom notogri") }
  total := decimal("0")
  for r in call.offered.rows { total += price(r.item).price * decimal(r.quantity) }
  if params.name == "ask" {
    call.reply({need: "phone"})
  } else if string(total) != call.offered.total {
    call.reply({total: string(total)})
    call.offer({rows: call.offered.rows, total: string(total)})
  } else {
    documents.Order.add({header: {phone: call.phone, note: call.phone_trust + "|" + call.answer + "|" + params.name, total: total}, sections: {rows: call.offered.rows}})
    call.reply({total: string(total)})
    if params.name == "big" {
      t := "x"
      for i := 0; i < 16; i++ { t += t }
      call.reply({t: t})
    }
  }
`),
		"processors/bad.yaml": f(`kind: processor
name: PhoneBad
params:
  - {name: mode, type: string, length: 20}
script_inline: |
  m := params.mode
  if m == "debt" { query.run("SELECT d.title AS t FROM Catalog.Debts AS d") }
  if m == "debt_privileged" { query.privileged.run("SELECT d.title AS t FROM Catalog.Debts AS d") }
  if m == "debt_join" { query.run("SELECT i.title AS t FROM Catalog.Items AS i LEFT JOIN Catalog.Debts AS d ON d.item = i.id") }
  if m == "write" { documents.Order.add({header: {total: decimal("1")}, sections: {rows: []}}) }
  if m == "create" { catalogs.Items.add({title: "x", price: decimal("1")}) }
  if m == "telegram" { telegram.send("x", "1", "y") }
  if m == "http" { http.get("http://127.0.0.1:1/") }
  if m == "offer" { call.offer({a: 1}) }
  if m == "callback" {
    call.callback()
    reject("the shop is closed")
  }
  if m == "start" { call.start({instructions: "x"}) }
  if m == "big" {
    t := "x"
    for i := 0; i < 16; i++ { t += t }
    call.reply({t: t})
  }
  if m == "loop" { for true { } }
  if m == "ref" { call.reply({n: call.ref("Catalog.Debts", "00000000-0000-0000-0000-000000000001")}) }
`),
	}
}

func phoneReg(t *testing.T, change func(fstest.MapFS)) *metadata.SchemaRegistry {
	t.Helper()
	fs := phoneFiles()
	if change != nil {
		change(fs)
	}
	reg, err := metadata.LoadFS(fs, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

// phoneBench - server, soxta model va liniya sozlamasi.
type phoneBench struct {
	t     *testing.T
	srv   *Server
	ts    *httptest.Server
	ai    *livetest.Server
	line  *phoneLine
	item  string
	panic []string
	mu    sync.Mutex
}

func newPhoneBench(t *testing.T, pg bool, change func(fstest.MapFS)) *phoneBench {
	t.Helper()
	b := &phoneBench{t: t, ai: livetest.New(t), line: benchLine()}
	mod := func(s *Server) {
		b.srv = s
		s.SecretFile = filepath.Join(t.TempDir(), "secret.key")
		b.setup()
	}
	if reg := phoneReg(t, change); pg {
		b.ts = testServerPostgresReg(t, reg, nil, mod)
	} else {
		b.ts = testServerSQLiteReg(t, reg, nil, mod)
	}
	b.item = b.create("catalogs/Items", map[string]any{"title": "brick", "price": "1500.50"})
	b.config(nil)
	if err := b.srv.Store.(storage.CallStore).EnsureCalls(context.Background()); err != nil {
		t.Fatal(err)
	}
	return b
}

// benchLine - ijarasi bor liniya: uni phoneServe emas, testning özi yuritadi.
func benchLine() *phoneLine {
	return &phoneLine{def: "sales", told: map[string]time.Time{}, till: time.Now().Add(time.Hour)}
}

// setup - soxta SI va testga mos vaqtlar: yuklangan kompyuterda sekin bajarilgan asbob "dastur javob bermadi" ga aylanmaydi.
func (b *phoneBench) setup() {
	p := b.srv.phone()
	p.liveURL, p.listen = b.ai.WS(), "127.0.0.1:0"
	p.times.tool, p.times.toolWait = time.Minute, time.Minute
}

func (b *phoneBench) create(path string, body map[string]any) string {
	b.t.Helper()
	resp, out := doJSON(b.t, "POST", b.ts.URL+"/api/v1/"+path, body)
	if resp.StatusCode != 201 {
		b.t.Fatalf("%s: %d %v", path, resp.StatusCode, out)
	}
	return out["id"].(string)
}

func (b *phoneBench) config(change func(*phoneConfig)) {
	b.t.Helper()
	v, err := b.srv.phoneVault(vault.Open)
	if err != nil {
		b.t.Fatal(err)
	}
	place, _ := b.srv.Store.(storage.CallStore).BasePlace(context.Background())
	cfg := phoneConfig{Enabled: true, Host: "127.0.0.1", User: "712000000", Password: v.Seal(phoneSecret("sales", "password"), "parol"), Key: v.Seal(phoneSecret("sales", "key"), "AIza-test"), Place: place}
	if change != nil {
		change(&cfg)
	}
	if err := b.srv.phoneSaveConfig(context.Background(), "sales", cfg); err != nil {
		b.t.Fatal(err)
	}
}

// fakeMedia - telefon: ovoz haqiqiydan 20 marta tez öynaladi.
type fakeMedia struct {
	phone    string
	done     chan struct{}
	once     sync.Once
	why      string
	rejected bool
	answered chan struct{}
	in       chan []int16
	onRead   func()
	q        atomic.Pointer[voice.Queue] // robot gapi; göşak kötarilgaç bor
}

const mediaSpeed = 20

func newMedia(phone string) *fakeMedia {
	return &fakeMedia{phone: phone, done: make(chan struct{}), answered: make(chan struct{}), in: make(chan []int16, 100)}
}

func (m *fakeMedia) Phone() string         { return m.phone }
func (m *fakeMedia) Done() <-chan struct{} { return m.done }
func (m *fakeMedia) EndReason() string     { <-m.done; return m.why }
func (m *fakeMedia) Hangup(why string)     { m.once.Do(func() { m.why = why; close(m.done) }) }
func (m *fakeMedia) Reject(why string) {
	m.once.Do(func() { m.rejected, m.why = true, why; close(m.done) })
}
func (m *fakeMedia) Answer() bool {
	select {
	case <-m.done:
		return false
	default:
		close(m.answered)
		return true
	}
}
func (m *fakeMedia) Read(out func([]int16)) {
	if m.onRead != nil {
		m.onRead()
	}
	for {
		select {
		case <-m.done:
			return
		case b := <-m.in:
			out(b)
		}
	}
}
func (m *fakeMedia) Write(q *voice.Queue) {
	m.q.Store(q)
	last := time.Now()
	for {
		select {
		case <-m.done:
			return
		case <-time.After(5 * time.Millisecond):
		}
		now := time.Now()
		q.Take(int(now.Sub(last).Milliseconds()) * voice.Rate / 1000 * mediaSpeed)
		last = now
	}
}

// phoneCall - ketayotgan qönğiroq.
type phoneCall struct {
	*phoneBench
	m  *fakeMedia
	ai *livetest.Session
	ch chan struct{}
}

func (b *phoneBench) onPanic(where string, v any, _ []byte) {
	b.mu.Lock()
	b.panic = append(b.panic, where+": "+fmt.Sprint(v))
	b.mu.Unlock()
}

func (b *phoneBench) ring(ctx context.Context, m *fakeMedia, test bool) chan struct{} {
	ch := make(chan struct{})
	go func() {
		defer close(ch)
		b.srv.phoneAnswer(ctx, b.line, b.srv.reg().PhoneLine("sales"), m, test, b.onPanic)
	}()
	return ch
}

func (b *phoneBench) call(phone string) *phoneCall {
	b.t.Helper()
	c := &phoneCall{phoneBench: b, m: newMedia(phone)}
	c.ch = b.ring(context.Background(), c.m, false)
	c.ai = b.ai.Accept(b.t)
	if m := c.ai.Next(b.t); !strings.Contains(fmt.Sprint(m), "[go]") {
		b.t.Fatalf("birinçi turtki: %v", m)
	}
	select { // göşak turtkidan keyin kötariladi: undan oldin qöyilgan qönğiroq suhbat emas
	case <-c.m.answered:
	case <-time.After(livetest.Wait):
		b.t.Fatal("göşak kötarilmadi")
	}
	return c
}

func (c *phoneCall) end(why string) {
	c.t.Helper()
	c.m.Hangup(why)
	c.wait()
}

func (c *phoneCall) wait() {
	c.t.Helper()
	select {
	case <-c.ch:
	case <-time.After(livetest.Wait):
		c.t.Fatal("qönğiroq tugamadi")
	}
}

// say - robot sec soniya gapiradi; heard - mijoz uni oxirigaça eşitadi (vaqtga emas, ketgan ovozga qaraladi).
func (c *phoneCall) say(text string, sec float64, heard bool) {
	c.t.Helper()
	limit := time.Now().Add(livetest.Wait)
	wait := func(ok func() bool) {
		c.t.Helper()
		for !ok() {
			if time.Now().After(limit) {
				c.t.Fatal("robotning gapi telefonga ketmadi")
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	wait(func() bool { return c.m.q.Load() != nil })
	q := c.m.q.Load()
	said := q.End() + int64(sec*voice.Rate*0.98) // namunalaş filtri bir neça namunani uşlab qoladi
	c.ai.Say(text, make([]int16, int(sec*24000)))
	c.ai.Done()
	if heard {
		wait(func() bool { return q.Len() == 0 && q.Played() >= said })
	}
}

func (c *phoneCall) quote(qty string) map[string]any {
	c.t.Helper()
	f := c.ai.Tool(c.t, "PhoneFind", map[string]any{"text": "brick"})
	n := f["items"].([]any)[0].(map[string]any)["item"]
	return c.ai.Tool(c.t, "PhoneQuote", map[string]any{"rows": []any{map[string]any{"item": n, "quantity": qty}}})
}

func (b *phoneBench) orders() []map[string]any {
	b.t.Helper()
	list, err := b.srv.Store.Find(context.Background(), storage.Query{Table: "document_order"})
	if err != nil {
		b.t.Fatal(err)
	}
	out := make([]map[string]any, len(list))
	for i, r := range list {
		out[i] = r.Fields
	}
	return out
}

func (b *phoneBench) journal() (storage.PhoneCallRecord, phoneDetail) {
	b.t.Helper()
	cs := b.srv.Store.(storage.CallStore)
	list, err := cs.ListCalls(context.Background(), storage.PhoneCallFilter{})
	if err != nil || len(list) == 0 {
		b.t.Fatalf("jurnal: %v %v", list, err)
	}
	rec, err := cs.GetCall(context.Background(), list[0].ID)
	if err != nil {
		b.t.Fatal(err)
	}
	var d phoneDetail
	if err := json.Unmarshal([]byte(rec.Detail), &d); err != nil {
		b.t.Fatal(err)
	}
	return *rec, d
}

func refused(t *testing.T, what string, r map[string]any) {
	t.Helper()
	if s, _ := r["error"].(string); s == "" {
		t.Fatalf("%s: yoziş rad etilmadi: %v", what, r)
	}
}

func forBothBases(t *testing.T, f func(t *testing.T, pg bool)) {
	t.Run("sqlite", func(t *testing.T) { f(t, false) })
	t.Run("postgres", func(t *testing.T) { f(t, true) })
}

// TestPhone_Order - asosiy yöl va T1, T2: rozilik tartibini platforma yuritadi, SI emas.
func TestPhone_Order(t *testing.T) {
	forBothBases(t, func(t *testing.T, pg bool) {
		b := newPhoneBench(t, pg, nil)
		c := b.call("+998 90 123-45-67")
		c.say("salom", 0.3, true)
		c.ai.Hear("10 ta ğişt")
		refused(t, "taklifsiz", c.ai.Tool(t, "PhoneOrder", map[string]any{}))
		if q := c.quote("10"); q["total"] != "15005" && q["total"] != "15005.00" {
			t.Fatalf("hisob: %v", q)
		}
		refused(t, "summa aytilmagan", c.ai.Tool(t, "PhoneOrder", map[string]any{}))
		c.ai.Say("jami 15005 söm", make([]int16, 24000*60))
		c.ai.Done()
		refused(t, "T2: gap hali eşittirilmoqda", c.ai.Tool(t, "PhoneOrder", map[string]any{}))
		c.ai.Interrupt()
		c.ai.Hear("nima?")
		if r := c.ai.Tool(t, "PhoneOrder", map[string]any{}); !strings.Contains(fmt.Sprint(r["error"]), "interrupted") {
			t.Fatalf("T2: bölingan gap: %v", r)
		}
		c.say("jami 15005 söm, yozaymi?", 1.5, true)
		refused(t, "T1: mijoz javob bermagan", c.ai.Tool(t, "PhoneOrder", map[string]any{}))
		if n := len(b.orders()); n != 0 {
			t.Fatalf("roziliksiz %d ta buyurtma", n)
		}
		c.ai.Hear("ha, ")
		c.ai.Hear("yozing")
		r := c.ai.Tool(t, "PhoneOrder", map[string]any{"name": "Ali"})
		if !strings.Contains(fmt.Sprint(r["status"]), "saved") {
			t.Fatalf("buyurtma: %v", r)
		}
		if again := c.ai.Tool(t, "PhoneOrder", map[string]any{"name": "Ali"}); fmt.Sprint(again) != fmt.Sprint(r) {
			t.Fatalf("takroriy çaqiriq: %v", again)
		}
		c.ai.Usage(1000, 200, 3000, 50)
		c.ai.Usage(1000, 200, 3000, 50)
		time.Sleep(100 * time.Millisecond)
		c.end(sip.EndCaller)
		os := b.orders()
		if len(os) != 1 || os[0]["posted"] == true || fmt.Sprint(os[0]["phone"]) != "+998901234567" || fmt.Sprint(os[0]["note"]) != "network|ha, yozing|Ali" {
			t.Fatalf("hujjat: %v", os)
		}
		rec, d := b.journal()
		if rec.Phone != "998901234567" || rec.EndReason != sip.EndCaller || rec.Orders != 1 || rec.Seconds < 1 || rec.AudioIn != 2000 || rec.Cost != "0.07875" || len(d.Orders) != 1 || !d.Offers[0].Saved || d.Offers[0].Answer != "ha, yozing" {
			t.Fatalf("jurnal: %+v %+v", rec, d)
		}
		if strings.Contains(rec.Detail, b.item) {
			t.Fatal("jurnalda element id si bor")
		}
	})
}

// TestPhone_OrderAfterHangup - mijoz "ha, rahmat" deb darhol göşakni qöydi.
func TestPhone_OrderAfterHangup(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	c := b.call("+998901234567")
	c.quote("2")
	c.say("jami 3001", 1.2, true)
	c.ai.Hear("ha")
	c.ai.Ask("PhoneOrder", map[string]any{"name": "slow"})
	time.Sleep(20 * time.Millisecond)
	c.end(sip.EndCaller)
	if rec, _ := b.journal(); len(b.orders()) != 1 || rec.Orders != 1 {
		t.Fatalf("rozi bölgan mijoz buyurtmasi yöqoldi: %v %+v", b.orders(), rec)
	}
}

// replies - n ta asbob javobi, çaqiriq raqami böyiça: bir vaqtda işlagan asboblar istalgan tartibda tugaydi.
func (c *phoneCall) replies(n int) map[string]map[string]any {
	c.t.Helper()
	out := map[string]map[string]any{}
	for len(out) < n {
		if r, ok := c.ai.Next(c.t)["toolResponse"].(map[string]any); ok {
			m := r["functionResponses"].([]any)[0].(map[string]any)
			out[m["id"].(string)] = m["response"].(map[string]any)
		}
	}
	return out
}

// agreed - hisob, summa aytildi, mijoz rozi.
func (c *phoneCall) agreed(qty string) {
	c.t.Helper()
	c.quote(qty)
	c.say("jami", 1.2, true)
	c.ai.Hear("ha")
}

// TestPhone_WhileSaving - buyurtma yozilayotganda yangi hisob va ikkinçi yoziş kutadi: aks holda yozuv tugagaç yangi taklif
// yöqolardi yoki eski rozilik unga ötardi.
func TestPhone_WhileSaving(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	c := b.call("+998901234567")
	c.agreed("2")
	n := c.ai.Tool(t, "PhoneFind", map[string]any{"text": "brick"})["items"].([]any)[0].(map[string]any)["item"]
	order := c.ai.Ask("PhoneOrder", map[string]any{"name": "slow"})
	quote := c.ai.Ask("PhoneQuote", map[string]any{"rows": []any{map[string]any{"item": n, "quantity": "7"}}})
	again := c.ai.Ask("PhoneOrder", map[string]any{})
	r := c.replies(3)
	if r[order]["status"] == nil {
		t.Fatalf("buyurtma: %v", r)
	}
	refused(t, "yoziş paytida yangi hisob", r[quote])
	refused(t, "yoziş paytida ikkinçi yoziş", r[again])
	// Keyingi buyurtma odatdagi yöl bilan; hisobsiz söralsa oldingisining "saqlandi" javobi qaytmaydi.
	if q := c.quote(""); q["ready"] != false {
		t.Fatalf("miqdorsiz hisob: %v", q)
	}
	refused(t, "yangi hisob tayyor emas", c.ai.Tool(t, "PhoneOrder", map[string]any{}))
	c.agreed("3")
	if r := c.ai.Tool(t, "PhoneOrder", map[string]any{}); r["status"] == nil || r["total"] != "4501.5" && r["total"] != "4501.50" {
		t.Fatalf("ikkinçi buyurtma: %v", r)
	}
	c.agreed("4")
	refused(t, "uçinçi buyurtma", c.ai.Tool(t, "PhoneOrder", map[string]any{}))
	c.end(sip.EndCaller)
	if n := len(b.orders()); n != 2 {
		t.Fatalf("%d ta buyurtma", n)
	}
}

// TestPhone_TwoQuotes - ikki hisob bir vaqtda ketdi: keyin tugagan ESKISI mijozga aytilayotgan taklifni almaştirmaydi.
func TestPhone_TwoQuotes(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	c := b.call("+998901234567")
	n := c.ai.Tool(t, "PhoneFind", map[string]any{"text": "brick"})["items"].([]any)[0].(map[string]any)["item"]
	ask := func(qty string) string {
		return c.ai.Ask("PhoneQuote", map[string]any{"rows": []any{map[string]any{"item": n, "quantity": qty}}})
	}
	old, last := ask("777"), ask("2")
	r := c.replies(2)
	refused(t, "eskirgan hisob", r[old])
	if r[last]["total"] != "3001" {
		t.Fatalf("%v", r)
	}
	c.say("jami 3001", 1.2, true)
	c.ai.Hear("ha")
	if r := c.ai.Tool(t, "PhoneOrder", map[string]any{}); r["total"] != "3001" {
		t.Fatalf("mijoz rozi bölmagan taklif yozildi: %v", r)
	}
	c.end(sip.EndCaller)
}

// TestPhone_BigReply - juda katta javob yozişdan oldin rad etiladi: mijozga "saqlanmadi" deyilib, hujjat qolmasin.
func TestPhone_BigReply(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	c := b.call("+998901234567")
	c.agreed("2")
	refused(t, "katta javob", c.ai.Tool(t, "PhoneOrder", map[string]any{"name": "big"}))
	c.end(sip.EndCaller)
	if rec, _ := b.journal(); len(b.orders()) != 0 || rec.Orders != 0 {
		t.Fatalf("mijozga xato aytildi, hujjat esa yozildi: %v", b.orders())
	}
}

// lostCommit - baza yozdi, lekin javobi yetib kelmadi.
type lostCommit struct {
	*sqlite.Engine
	lose   atomic.Bool
	crash  atomic.Bool
	crash2 atomic.Bool // COMMIT paytida
	busy   atomic.Bool
	slow   atomic.Int64
	hold   sync.RWMutex // test uşlab tursa, işlov boşlanişda (konstantalar) kutadi
}

func (l *lostCommit) Find(ctx context.Context, q storage.Query) ([]storage.Record, error) {
	if q.Table == metadata.ConstantsTable {
		l.hold.RLock()
		defer l.hold.RUnlock()
	}
	return l.Engine.Find(ctx, q)
}

type lostAckTx struct {
	storage.Tx
	l *lostCommit
}

func (l *lostCommit) BeginTx(ctx context.Context) (storage.Tx, error) {
	if l.crash.Load() {
		panic("sinov")
	}
	if l.busy.Load() {
		return nil, storage.ErrDriver
	}
	tx, err := l.Engine.BeginTx(ctx)
	return &lostAckTx{tx, l}, err
}

func (x *lostAckTx) Commit(ctx context.Context) error {
	if x.l.crash2.Load() {
		panic("sinov")
	}
	time.Sleep(time.Duration(x.l.slow.Load()))
	if err := x.Tx.Commit(ctx); err != nil || !x.l.lose.Load() {
		return err
	}
	return storage.ErrDriver
}

// notices - administratorga borgan bildirişnomalar.
func (b *phoneBench) notices() func() []string {
	b.t.Helper()
	sub, ok := b.srv.live.add(&principal{Name: "admin", Roles: []string{metadata.AdminRole}, Admin: true}, "", "", nil)
	if !ok {
		b.t.Fatal("ulaniş qöşilmadi")
	}
	b.t.Cleanup(func() { b.srv.live.remove(sub) })
	b.srv.live.who = nil // haqiqiy sessiya yöq
	return func() (out []string) {
		for end := time.After(300 * time.Millisecond); ; {
			select {
			case e := <-sub.ch:
				if strings.HasPrefix(string(e), "event: notify") {
					out = append(out, string(e))
				}
			case <-end:
				return out
			}
		}
	}
}

// TestPhone_Unsure - yoziş natijasi nomaʼlum: "saqlanmadi" ham deyilmaydi, takror ham yozilmaydi, xodim xabar oladi.
func TestPhone_Unsure(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	st := &lostCommit{Engine: b.srv.Store.(*sqlite.Engine)}
	b.srv.Store = st
	notices := b.notices()
	c := b.call("+998901234567")
	c.agreed("2")
	st.lose.Store(true)
	if r := c.ai.Tool(t, "PhoneOrder", map[string]any{}); r["error"] != phoneUnsure {
		t.Fatalf("%v", r)
	}
	st.lose.Store(false)
	c.agreed("2")
	if r := c.ai.Tool(t, "PhoneOrder", map[string]any{}); r["error"] != phoneUnsure {
		t.Fatalf("takror: %v", r)
	}
	c.end(sip.EndCaller)
	if n := len(b.orders()); n != 1 {
		t.Fatalf("%d ta hujjat", n)
	}
	if got := notices(); len(got) != 1 || !strings.Contains(got[0], "+998901234567") {
		t.Fatalf("xabar: %v", got)
	}
	// Öşa mijoz darhol yana qönğiroq qildi: ikkinçi nomaʼlum buyurtma haqidagi xabar takror hisoblanmaydi.
	c = b.call("+998901234567")
	c.agreed("3")
	st.lose.Store(true)
	refused(t, "ikkinçi qönğiroq", c.ai.Tool(t, "PhoneOrder", map[string]any{}))
	st.lose.Store(false)
	c.end(sip.EndCaller)
	if got := notices(); len(got) != 1 {
		t.Fatalf("ikkinçi xabar: %v", got)
	}
}

// TestPhone_SlowSave - yoziş çözildi: SI kutmaydi, natija esa keyin yetib boradi. Aks holda robot saqlangan buyurtmani
// bilmay, mijozdan yana rozilik olib ikkinçisini yozardi.
func TestPhone_SlowSave(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	st := &lostCommit{Engine: b.srv.Store.(*sqlite.Engine)}
	b.srv.Store = st
	b.srv.phone().times.toolWait = 2 * time.Second
	c := b.call("+998901234567")
	c.agreed("2")
	st.slow.Store(int64(4 * time.Second))
	if r := c.ai.Tool(t, "PhoneOrder", map[string]any{}); r["error"] != phoneSaving {
		t.Fatalf("%v", r)
	}
	if m := fmt.Sprint(c.ai.Next(t)); !strings.Contains(m, "Result of PhoneOrder") || !strings.Contains(m, "saved as a draft") {
		t.Fatalf("natija yetib bormadi: %s", m)
	}
	c.end(sip.EndCaller)
	if n := len(b.orders()); n != 1 {
		t.Fatalf("%d ta hujjat", n)
	}
}

// TestPhone_LateOffer - SI ga "dastur javob bermayapti" deyilgandan keyin kelgan natija taklifga aylanmaydi: mijoz uni eşitmagan, uning
// "ha" si robotning boşqa gapiga.
func TestPhone_LateOffer(t *testing.T) {
	late := func(t *testing.T) (*phoneBench, *phoneCall, *lostCommit) {
		b := newPhoneBench(t, false, func(fs fstest.MapFS) {
			fs["constants/shop.yaml"] = &fstest.MapFile{Data: []byte("kind: constants\nconstants:\n  - {name: shop, type: string, length: 50}\n")}
		})
		st := &lostCommit{Engine: b.srv.Store.(*sqlite.Engine)}
		b.srv.Store = st
		b.srv.phone().times.toolWait, b.srv.phone().times.save = 2*time.Second, 50*time.Millisecond
		return b, b.call("+998901234567"), st
	}
	// done - natija suhbatga yetib keldi (jurnalda körinadi).
	done := func(b *phoneBench, text string) {
		b.t.Helper()
		for end := time.Now().Add(livetest.Wait); ; time.Sleep(20 * time.Millisecond) {
			_, d := b.journal()
			for _, x := range d.Texts {
				if x.Who == "tool" && strings.Contains(x.Text, text) {
					return
				}
			}
			if time.Now().After(end) {
				b.t.Fatalf("natija kelmadi: %v", d.Texts)
			}
		}
	}
	t.Run("hisob", func(t *testing.T) {
		b, c, st := late(t)
		n := c.ai.Tool(t, "PhoneFind", map[string]any{"text": "brick"})["items"].([]any)[0].(map[string]any)["item"]
		st.hold.Lock()
		r := c.ai.Tool(t, "PhoneQuote", map[string]any{"rows": []any{map[string]any{"item": n, "quantity": "2"}}})
		st.hold.Unlock()
		if r["error"] != phoneLater {
			t.Fatalf("%v", r)
		}
		done(b, "PhoneQuote")
		c.say("sotuvçi qayta qönğiroq qiladi", 1.2, true)
		c.ai.Hear("ha")
		refused(t, "aytilmagan summa", c.ai.Tool(t, "PhoneOrder", map[string]any{}))
		c.agreed("2") // qayta hisoblansa, suhbat odatdagidek davom etadi
		if r := c.ai.Tool(t, "PhoneOrder", map[string]any{}); r["total"] != "3001" || r["status"] == nil {
			t.Fatalf("%v", r)
		}
		c.end(sip.EndCaller)
		if n := len(b.orders()); n != 1 {
			t.Fatalf("%d ta hujjat", n)
		}
	})
	t.Run("narx özgargan", func(t *testing.T) {
		b, c, st := late(t)
		c.agreed("2")
		if resp, out := doJSON(t, "PUT", b.ts.URL+"/api/v1/catalogs/Items/"+b.item, map[string]any{"title": "brick", "price": "2000", "version": 1}); resp.StatusCode >= 300 {
			t.Fatalf("narx: %d %v", resp.StatusCode, out)
		}
		st.hold.Lock()
		r := c.ai.Tool(t, "PhoneOrder", map[string]any{})
		st.hold.Unlock()
		if r["error"] != phoneSaving {
			t.Fatalf("%v", r)
		}
		if m := fmt.Sprint(c.ai.Next(t)); !strings.Contains(m, "Result of PhoneOrder") || !strings.Contains(m, "NOT saved") {
			t.Fatalf("natija yetib bormadi: %s", m)
		}
		c.say("buyurtma hali yozilyapti", 1.2, true)
		c.ai.Hear("ha")
		refused(t, "aytilmagan yangi summa", c.ai.Tool(t, "PhoneOrder", map[string]any{}))
		c.end(sip.EndCaller)
		if n := len(b.orders()); n != 0 {
			t.Fatalf("%d ta hujjat", n)
		}
	})
}

// TestPhone_WriteLocked - baza qulfi boşqa işda: yoziş çeklangan muddatda töxtaydi, aks holda suhbat tugamay, liniya
// keyingi qönğiroqni ola olmasdi.
func TestPhone_WriteLocked(t *testing.T) {
	forBothBases(t, func(t *testing.T, pg bool) {
		b := newPhoneBench(t, pg, func(fs fstest.MapFS) {
			fs["documents/order.yaml"].Data = append(fs["documents/order.yaml"].Data, "numbering: {prefix: \"B-\", length: 5}\n"...)
		})
		b.srv.phone().times.write = time.Second
		notices := b.notices()
		c := b.call("+998901234567")
		c.agreed("2")
		tx, err := b.srv.Store.BeginTx(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(context.Background())
		doc, _ := b.srv.reg().Document("Order")
		if _, err := tx.NextNumber(context.Background(), "Order", doc.Numbering.PeriodKey(time.Now())); err != nil {
			t.Fatal(err)
		}
		if r := c.ai.Tool(t, "PhoneOrder", map[string]any{}); r["error"] != phoneLater {
			t.Fatalf("%v", r)
		}
		_ = tx.Rollback(context.Background())
		c.end(sip.EndCaller)
		if n := len(b.orders()); n != 0 {
			t.Fatalf("%d ta hujjat", n)
		}
		if got := notices(); len(got) != 1 || !strings.Contains(got[0], "+998901234567") {
			t.Fatalf("xabar: %v", got)
		}
	})
}

// TestPhone_Callback - skript "sotuvçi qayta qönğiroq qiladi" degan vaʼdani aytdi: xodim uni biladi.
func TestPhone_Callback(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	notices := b.notices()
	c := b.call("+998901234567")
	if r := c.ai.Tool(t, "PhoneBad", map[string]any{"mode": "callback"}); r["error"] != "the shop is closed" {
		t.Fatalf("%v", r)
	}
	c.end(sip.EndCaller)
	if got := notices(); len(got) != 1 || !strings.Contains(got[0], "+998901234567") {
		t.Fatalf("xabar: %v", got)
	}
}

// TestPhone_LeaseOver - SI ulangunça ijara muddati ötdi: göşak kötarilmaydi, liniyani boşqa server olgan bölişi mumkin.
func TestPhone_LeaseOver(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	b.line.till = time.Now().Add(-time.Second)
	m := newMedia("+998901234567")
	select {
	case <-b.ring(context.Background(), m, false):
	case <-m.answered:
		t.Fatal("göşak kötarildi")
	}
	if !m.rejected || m.why != sip.EndShutdown {
		t.Fatalf("%v %q", m.rejected, m.why)
	}
}

// TestPhone_NotSaved - baza yozişni boşlay olmadi: aniq yozilmagan, yangi hisobdan keyin yana urinsa böladi. Yozilmay qolsa
// "sotuvçi qayta qönğiroq qiladi" degan vaʼda xodimga yetib boradi.
func TestPhone_NotSaved(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	st := &lostCommit{Engine: b.srv.Store.(*sqlite.Engine)}
	b.srv.Store = st
	notices := b.notices()
	fail := func(c *phoneCall) {
		t.Helper()
		c.agreed("2")
		st.busy.Store(true)
		if r := c.ai.Tool(t, "PhoneOrder", map[string]any{}); r["error"] != phoneLater {
			t.Fatalf("%v", r)
		}
		st.busy.Store(false)
		if r := c.ai.Tool(t, "PhoneOrder", map[string]any{}); r["error"] != phoneNotSaved {
			t.Fatalf("hisobsiz takror: %v", r)
		}
	}
	c := b.call("+998901234567")
	fail(c)
	c.agreed("2")
	if r := c.ai.Tool(t, "PhoneOrder", map[string]any{}); r["status"] == nil {
		t.Fatalf("qayta urinişda: %v", r)
	}
	c.end(sip.EndCaller)
	if got := notices(); len(b.orders()) != 1 || len(got) != 1 || !strings.Contains(got[0], "yakun caller") {
		t.Fatalf("%d ta hujjat, xabar: %v", len(b.orders()), got)
	}
	c = b.call("+998907654321")
	fail(c)
	c.end(sip.EndCaller)
	if got := notices(); len(got) != 1 || !strings.Contains(got[0], "+998907654321") {
		t.Fatalf("xabar: %v", got)
	}
}

// TestPhone_ToolPanic - asbobdagi kod xatosi ham sanaladi: uni suhbatning odatdagi yakuni nolga tuşirmaydi.
func TestPhone_ToolPanic(t *testing.T) {
	old := slog.Default()
	slog.SetDefault(slog.New(slog.DiscardHandler))
	defer slog.SetDefault(old)
	b := newPhoneBench(t, false, nil)
	st := &lostCommit{Engine: b.srv.Store.(*sqlite.Engine)}
	b.srv.Store = st
	panics := func() int { b.line.mu.Lock(); defer b.line.mu.Unlock(); return b.line.panics }
	b.line.panics = 2
	c := b.call("+998901234567")
	c.agreed("2")
	st.crash.Store(true)
	if r := c.ai.Tool(t, "PhoneOrder", map[string]any{}); r["error"] != phoneLater { // yoziş boşlanmagan: natija maʼlum
		t.Fatalf("kod xatosi: %v", r)
	}
	st.crash.Store(false)
	c.end(sip.EndCaller)
	if len(b.panic) != 1 || panics() != 2 {
		t.Fatalf("%v, sanagiç %d", b.panic, panics())
	}
	c = b.call("+998901234567")
	c.end(sip.EndCaller)
	if panics() != 0 {
		t.Fatalf("sog'lom suhbatdan keyin sanagiç %d", panics())
	}
	c = b.call("+998901234567")
	c.agreed("2")
	st.crash2.Store(true)
	if r := c.ai.Tool(t, "PhoneOrder", map[string]any{}); r["error"] != phoneUnsure {
		t.Fatalf("COMMIT paytidagi xato: %v", r)
	}
	st.crash2.Store(false)
	c.end(sip.EndCaller)
}

// TestPhone_Turn - keyingi qönğiroq çeklovi oldingisining sarfi jurnalga tuşgaç hisoblanadi; öçirilgan liniya javob bermaydi.
func TestPhone_Turn(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	b.config(func(c *phoneConfig) { c.Limits.DayCost = "1" })
	c := b.call("+998901234567")
	m := newMedia("+998907654321")
	ch := b.ring(context.Background(), m, false)
	c.ai.Usage(0, 0, 100000, 0) // 1.2 $
	time.Sleep(150 * time.Millisecond)
	c.end(sip.EndCaller)
	select {
	case <-ch:
	case <-b.ai.Conn:
		t.Fatal("ikkinçi qönğiroq eski hisob bilan olindi")
	}
	if !m.rejected || m.why != phoneEndDayMoney {
		t.Fatalf("%v %q", m.rejected, m.why)
	}
	b.config(func(c *phoneConfig) { c.Enabled = false })
	m = newMedia("+998907654321")
	select {
	case <-b.ring(context.Background(), m, false):
	case <-b.ai.Conn:
		t.Fatal("öçirilgan liniya qönğiroqni oldi")
	}
	if !m.rejected || m.why != sip.EndShutdown {
		t.Fatalf("%v %q", m.rejected, m.why)
	}
}

// TestPhone_PriceChanged - taklifdan keyin narx özgardi: yozilmaydi, yangi summa aytiladi.
func TestPhone_PriceChanged(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	c := b.call("")
	c.quote("2")
	c.say("jami 3001", 1.2, true)
	c.ai.Hear("ha")
	if resp, out := doJSON(t, "PUT", b.ts.URL+"/api/v1/catalogs/Items/"+b.item, map[string]any{"title": "brick", "price": "2000", "version": 1}); resp.StatusCode >= 300 {
		t.Fatalf("narx: %d %v", resp.StatusCode, out)
	}
	r := c.ai.Tool(t, "PhoneOrder", map[string]any{})
	if refused(t, "narx özgargan", r); !strings.HasPrefix(fmt.Sprint(r["total"]), "4000") {
		t.Fatalf("yangi summa: %v", r)
	}
	refused(t, "yangi summa aytilmagan", c.ai.Tool(t, "PhoneOrder", map[string]any{}))
	c.say("endi jami 4000", 1.2, true)
	c.ai.Hear("mayli")
	// Skript yozmay savol berdi: rozilik yöqolmaydi.
	if r := c.ai.Tool(t, "PhoneOrder", map[string]any{"name": "ask"}); r["need"] != "phone" || r["error"] == nil {
		t.Fatalf("savol: %v", r)
	}
	if r := c.ai.Tool(t, "PhoneOrder", map[string]any{"name": "reject"}); r["error"] != "nom notogri" {
		t.Fatalf("reject: %v", r)
	}
	if r := c.ai.Tool(t, "PhoneOrder", map[string]any{}); r["status"] == nil {
		t.Fatalf("buyurtma: %v", r)
	}
	c.end(sip.EndCaller)
	if os := b.orders(); len(os) != 1 || !strings.HasPrefix(fmt.Sprint(os[0]["note"]), "none|mayli") {
		t.Fatalf("%v", os)
	}
}

// TestPhone_Canceled - mijoz yoziş paytida gapni böldi: yozilmaydi va rozilik qaytadan söraladi.
func TestPhone_Canceled(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	c := b.call("+998901234567")
	c.quote("2")
	c.say("jami 3001", 1.2, true)
	c.ai.Hear("ha")
	id := c.ai.Ask("PhoneOrder", map[string]any{"name": "slow"})
	c.ai.Interrupt()
	c.ai.Send(map[string]any{"toolCallCancellation": map[string]any{"ids": []string{id}}})
	c.ai.Hear("yöq, töxta")
	time.Sleep(200 * time.Millisecond)
	refused(t, "bekor qilingandan keyin", c.ai.Tool(t, "PhoneOrder", map[string]any{}))
	c.end(sip.EndCaller)
	if os := b.orders(); len(os) != 0 {
		t.Fatalf("bekor qilingan buyurtma yozildi: %v", os)
	}
}

// TestPhone_Rights - asbob rol körmagan narsani öqimaydi va needs_offer dan boşqa joyda yozmaydi.
func TestPhone_Rights(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	b.create("catalogs/Debts", map[string]any{"title": "maxfiy qarz", "item": b.item})
	c := b.call("+998901234567")
	for _, m := range []string{"debt", "debt_privileged", "debt_join", "write", "create", "telegram", "http", "offer", "start", "big"} {
		r := c.ai.Tool(t, "PhoneBad", map[string]any{"mode": m})
		if refused(t, m, r); strings.Contains(fmt.Sprint(r), "maxfiy") || strings.Contains(fmt.Sprint(r), "Debts") {
			t.Fatalf("%s: SI ga içki maʼlumot ketdi: %v", m, r)
		}
	}
	// Raqamlar: begona va boşqa maʼlumotnomaniki qabul qilinmaydi, nomaʼlum argument ham.
	n := c.ai.Tool(t, "PhoneBad", map[string]any{"mode": "ref"})["n"]
	for _, x := range []any{n, 1, 999, b.item, "101 OR 1=1"} {
		refused(t, fmt.Sprint(x), c.ai.Tool(t, "PhoneQuote", map[string]any{"rows": []any{map[string]any{"item": x, "quantity": 1}}}))
	}
	refused(t, "nomaʼlum argument", c.ai.Tool(t, "PhoneFind", map[string]any{"text": "a", "sql": "x"}))
	refused(t, "qatorsiz", c.ai.Tool(t, "PhoneQuote", map[string]any{}))
	refused(t, "yöq asbob", c.ai.Tool(t, "DropBase", map[string]any{}))
	c.end(sip.EndCaller)
	if os := b.orders(); len(os) != 0 {
		t.Fatalf("yozildi: %v", os)
	}
	setup, _ := json.Marshal(b.ai.Setups()[0])
	for _, w := range []string{"You sell bricks. Languages: uz-Cyrl", "PLATFORM RULES", `"name":"PhoneQuote"`, `"name":"end_call"`} {
		if !strings.Contains(string(setup), strings.ReplaceAll(w, `"`, `"`)) {
			t.Fatalf("sozlamada %q yöq: %s", w, setup)
		}
	}
	// Qölda va menyudan işga tuşmaydi.
	if resp, _ := doJSON(t, "POST", b.ts.URL+"/api/v1/processors/PhoneBad/run", map[string]any{"params": map[string]any{"mode": "x"}}); resp.StatusCode < 400 {
		t.Fatal("telefon işlovi qölda işga tuşdi")
	}
	if got := b.srv.processorsJSON(); len(got) != 0 {
		t.Fatalf("menyuda: %v", got)
	}
}

// TestPhone_RowAccess - qator çeklovi asbob söroviga ham tuşadi, query.privileged bilan ham (A1, rls_script_kinds_test.go).
func TestPhone_RowAccess(t *testing.T) {
	forBothBases(t, func(t *testing.T, pg bool) {
		b := newPhoneBench(t, pg, func(fs fstest.MapFS) {
			fs["roles/robot.yaml"].Data = append(fs["roles/robot.yaml"].Data, []byte("row_access:\n  catalogs:\n    Items:\n      - {field: title, value: brick}\n")...)
			fs["processors/find.yaml"].Data = []byte(`kind: processor
name: PhoneFind
params:
  - {name: text, type: string, length: 50}
script_inline: |
  n := func(q) { return q.run("SELECT COUNT(*) AS n FROM Catalog.Items AS i")[0].n }
  call.reply({own: n(query), privileged: n(query.privileged)})
`)
		})
		b.create("catalogs/Items", map[string]any{"title": "maxfiy", "price": "1"})
		c := b.call("998901234567")
		if r := c.ai.Tool(t, "PhoneFind", map[string]any{"text": "x"}); fmt.Sprint(r["own"], r["privileged"]) != "1 1" {
			t.Fatalf("qator çeklovi: %v", r)
		}
		c.end(sip.EndCaller)
	})
}

// TestPhone_OrderRights - needs_offer asbobi ham faqat rol yoza oladigan qoralamani tuzadi.
func TestPhone_OrderRights(t *testing.T) {
	try := func(name, tail string, change func(fstest.MapFS)) {
		t.Run(name, func(t *testing.T) {
			b := newPhoneBench(t, false, func(fs fstest.MapFS) {
				if change != nil {
					change(fs)
				}
				fs["processors/order.yaml"] = &fstest.MapFile{Data: []byte("kind: processor\nname: PhoneOrder\nscript_inline: |\n  " + tail + "\n")}
			})
			c := b.call("+998901234567")
			c.quote("2")
			c.say("jami 3001", 1.2, true)
			c.ai.Hear("ha")
			refused(t, name, c.ai.Tool(t, "PhoneOrder", map[string]any{}))
			c.end(sip.EndCaller)
			if n, _ := b.srv.Store.Count(context.Background(), storage.Query{Table: "document_act"}); len(b.orders()) != 0 || n != 0 {
				t.Fatalf("yozildi: %v %d", b.orders(), n)
			}
		})
	}
	const order = `documents.Order.add({header: {total: decimal("1")}, sections: {rows: []}`
	try("post", order+`, post: true})`, nil)
	try("rolda yöq hujjat", `documents.Act.add({header: {note: "x"}})`, nil)
	try("rolda yöq maʼlumotnoma", `catalogs.Items.add({title: "x", price: decimal("1")})`, nil)
	try("mavjud yozuv", `catalogs.Items.set(call.offered.rows[0].item, {price: decimal("1")})`, nil)
	try("qator qoidasi", order+`})`, func(fs fstest.MapFS) {
		fs["roles/robot.yaml"] = &fstest.MapFile{Data: []byte("kind: role\nname: PhoneRobot\npermissions:\n  catalogs: {Items: [read]}\n  documents: {Order: [read, write]}\nrow_access:\n  documents:\n    Order:\n      - {field: phone, value: \"5\"}\n")}
	})
}

// TestPhone_Limits - çeklovlar jurnaldan hisoblanadi, göşak kötarilmaydi.
func TestPhone_Limits(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	cs := b.srv.Store.(storage.CallStore)
	now, n := time.Now(), 0
	add := func(phone string, ago time.Duration, seconds int64, cost string) {
		n++
		if err := cs.SaveCall(context.Background(), storage.PhoneCallRecord{ID: fmt.Sprint("x", n), Line: "sales", Phone: phone, StartedAt: now.Add(-ago), Seconds: seconds, Cost: cost}); err != nil {
			t.Fatal(err)
		}
	}
	ring := func(phone string, test bool, want string) {
		t.Helper()
		m := newMedia(phone)
		ch := b.ring(context.Background(), m, test)
		if want == "" {
			b.ai.Accept(t)
			<-m.answered
			m.Hangup(sip.EndCaller)
			<-ch
			return
		}
		<-ch
		if !m.rejected || m.why != want {
			t.Fatalf("%q: %v %q, kutilgan %q", phone, m.rejected, m.why, want)
		}
		if rec, _ := b.journal(); rec.EndReason != want || rec.Seconds != 0 {
			t.Fatalf("jurnal: %+v", rec)
		}
	}
	for range 5 {
		add("998901111111", time.Hour, 20, "")
		add("998902222222", 25*time.Hour, 800, "") // bir sutkadan eski
		add("998905555555", time.Hour, 0, "")      // javobsiz qolgani sanalmaydi
	}
	add("998903333333", time.Hour, 890, "")
	add("", time.Hour, 20*60-10, "")
	ring("+998901111111", false, phoneEndNumber)
	ring("+998902222222", false, "")
	ring("+998905555555", false, "")
	ring("+998903333333", false, phoneEndNumber)
	ring("", false, phoneEndHidden)
	ring("", true, "") // sinovda raqam çeklovi yöq
	ring("+998900000000", false, phoneEndRefused)
	b.config(func(c *phoneConfig) { c.Limits.DayCost = "1" })
	add("998904444444", time.Hour, 5, "1.000001")
	ring("+998904444444", false, phoneEndDayMoney)
	b.config(nil)
	add("998904444444", time.Hour, 3000, "")
	ring("+998904444440", false, phoneEndDay)
	ring("+998904444440", true, phoneEndDay)
}

// TestPhone_AIDown - SI ulanmasa göşak kötarilmaydi, xodimga bir marta xabar boradi.
func TestPhone_AIDown(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	notices := b.notices()
	b.ai.Status = 503
	for range 2 {
		m := newMedia("+998901234567")
		<-b.ring(context.Background(), m, false)
		if !m.rejected || m.why != phoneEndAI {
			t.Fatalf("%v %q", m.rejected, m.why)
		}
	}
	rec, d := b.journal()
	if rec.EndReason != phoneEndAI || d.Error == "" || strings.Contains(rec.Detail, "AIza") {
		t.Fatalf("%+v %+v", rec, d)
	}
	if got := notices(); len(got) != 1 || !strings.Contains(got[0], "+998901234567") {
		t.Fatalf("xabar: %v", got)
	}
}

// TestPhone_Reconnect - SI aloqasi uzilsa bir marta qayta ulanadi; taklif va rozilik saqlanadi. Ikkinçisida signal va tugaş.
func TestPhone_Reconnect(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	c := b.call("+998901234567")
	c.quote("2")
	c.say("jami 3001", 1.2, true)
	c.ai.Drop()
	c.ai = b.ai.Accept(t)
	c.ai.Next(t)
	if s, _ := json.Marshal(b.ai.Setups()[1]); !strings.Contains(string(s), "robot: jami 3001") || strings.Contains(string(s), b.item) {
		t.Fatalf("qayta ulanişda suhbat matni: %s", s)
	}
	c.ai.Hear("ha")
	if r := c.ai.Tool(t, "PhoneOrder", map[string]any{}); r["status"] == nil {
		t.Fatalf("%v", r)
	}
	c.m.in <- make([]int16, 800) // ovoz yangi ulanişga ketadi
	for end := time.Now().Add(3 * time.Second); len(c.ai.Heard()) == 0; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("qayta ulangaç ovoz ketmadi")
		}
	}
	c.ai.Drop()
	c.wait()
	if rec, _ := b.journal(); rec.EndReason != phoneEndAILost || rec.Orders != 1 {
		t.Fatalf("%+v", rec)
	}
}

// TestPhone_Silence - jim liniya: bir marta söraladi, keyin tugaydi. Xayrlaşuv ham.
func TestPhone_Silence(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	b.srv.phone().times.silence, b.srv.phone().times.silenceEnd = 400*time.Millisecond, 300*time.Millisecond
	c := b.call("+998901234567")
	if m := fmt.Sprint(c.ai.Next(t)); !strings.Contains(m, "silent") {
		t.Fatalf("eslatma: %v", m)
	}
	c.wait()
	if rec, _ := b.journal(); rec.EndReason != phoneEndSilence {
		t.Fatalf("%+v", rec)
	}
	c = b.call("+998901234567")
	c.say("xayr", 0.5, false)
	if r := c.ai.Tool(t, "end_call", map[string]any{}); r["status"] != "ok" {
		t.Fatal(r)
	}
	c.ai.Done()
	c.wait()
	if rec, _ := b.journal(); rec.EndReason != phoneEndRobot {
		t.Fatalf("%+v", rec)
	}
}

// TestPhone_TimeAndMoney - suhbat vaqti va summasi.
func TestPhone_TimeAndMoney(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	b.config(func(c *phoneConfig) { c.Limits.DayCost = "0.01" })
	b.srv.phone().times.lastCall = 600 * time.Millisecond
	c := b.call("+998901234567")
	c.ai.Usage(0, 0, 1000, 0) // 0.012 $
	if m := fmt.Sprint(c.ai.Next(t)); !strings.Contains(m, "Finish") {
		t.Fatalf("ogohlantiriş: %v", m)
	}
	c.wait()
	if rec, _ := b.journal(); rec.EndReason != phoneEndMoney || rec.Cost != "0.012" {
		t.Fatalf("%+v", rec)
	}
}

// TestPhone_SlowTool - asbob qotib qolsa mijoz jimlikda qolmaydi.
func TestPhone_SlowTool(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	b.srv.phone().times.tool = 300 * time.Millisecond
	c := b.call("+998901234567")
	at := time.Now()
	refused(t, "loop", c.ai.Tool(t, "PhoneBad", map[string]any{"mode": "loop"}))
	if time.Since(at) > 3*time.Second {
		t.Fatalf("%v kutildi", time.Since(at))
	}
	c.end(sip.EndCaller)
}

// TestPhone_Panic - kod xatosi faqat şu qönğiroqni tugatadi.
func TestPhone_Panic(t *testing.T) {
	old := slog.Default()
	slog.SetDefault(slog.New(slog.DiscardHandler))
	defer slog.SetDefault(old)
	b := newPhoneBench(t, false, nil)
	m := newMedia("+998901234567")
	m.onRead = func() { panic("sinov") }
	ch := b.ring(context.Background(), m, false)
	b.ai.Accept(t)
	<-ch
	if rec, _ := b.journal(); rec.EndReason != sip.EndPanic || len(b.panic) != 1 {
		t.Fatalf("%+v %v", rec, b.panic)
	}
	c := b.call("+998901234567") // keyingisi işlaydi
	c.quote("1")
	c.end(sip.EndCaller)
}

// TestPhone_Shutdown - dastur yopilsa göşak darhol qöyiladi, yozuv bazada.
func TestPhone_Shutdown(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	c := b.call("+998901234567")
	if _, err := b.srv.ReserveRestart(); !errors.Is(err, errWorkRunning) {
		t.Fatalf("suhbat paytida yangilaş: %v", err)
	}
	at := time.Now()
	if err := b.srv.Shutdown(b.ts.Config, 2*time.Second, time.Minute, t.Logf); err != nil {
		t.Fatal(err)
	}
	if c.wait(); time.Since(at) > 5*time.Second || c.m.why != sip.EndShutdown {
		t.Fatalf("%v %q", time.Since(at), c.m.why)
	}
	if rec, _ := b.journal(); rec.EndReason != sip.EndShutdown {
		t.Fatalf("%+v", rec)
	}
}

// TestPhoneOffer - rozilik holatlari (jadval 3.3).
func TestPhoneOffer(t *testing.T) {
	var o phoneOffer
	step := func(what string, want int) {
		t.Helper()
		if o.state != want {
			t.Fatalf("%s: holat %d, kutilgan %d", what, o.state, want)
		}
	}
	o.clear()
	o.heard("ha")
	step("taklifsiz", offerNone)
	o.set(nil)
	o.finished(0)
	o.played(1e9)
	step("gapirmagan", offerReady)
	o.audio(1600)
	o.finished(1600)
	o.played(1e9)
	step("qisqa gap", offerReady)
	o.audio(16000)
	o.finished(20000)
	o.played(19999)
	o.heard("ha")
	step("hali eşittirilmoqda", offerReady)
	o.interrupted(7000)
	o.played(1e9)
	o.heard("ha")
	if step("bölindi", offerReady); !o.cut {
		t.Fatal("cut")
	}
	o.audio(16000)
	o.finished(50000)
	o.interrupted(6400)
	step("oxirgi bözida bölindi", offerSaid)
	o.heard("  ")
	step("böş matn", offerSaid)
	o.heard("ha")
	step("javob", offerAnswered)
	o.set(nil)
	if step("yangi hisob", offerReady); o.answer != "" {
		t.Fatal("eski javob qoldi")
	}
}

func TestPhoneTools_Schema(t *testing.T) {
	reg := phoneReg(t, nil)
	tools := phoneTools(reg, reg.PhoneLine("SALES"))
	names := []string{}
	for _, x := range tools {
		names = append(names, x.Name)
	}
	if !slices.Equal(names, []string{"PhoneFind", "PhoneBad", "PhoneQuote", "PhoneOrder", "end_call"}) {
		t.Fatal(names)
	}
	b, _ := json.Marshal(tools[2].Schema)
	if s := string(b); !strings.Contains(s, `"item":{"description":"Its number`) || !strings.Contains(s, `"required":["rows"]`) || !strings.Contains(s, `"required":["item"]`) {
		t.Fatal(s)
	}
}
