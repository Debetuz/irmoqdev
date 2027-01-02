package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/internal/llm/livetest"
	"github.com/Debetuz/irmoqdev/internal/sip"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Savdo telefon roboti (O148; configs/savdo phone_lines: sales, processors/phone_*.yaml, roles/phone_robot.yaml) soxta
// ovoz yöli va soxta Gemini bilan: hisob, rozilikdan keyin qoralama, mijozni raqamdan tanib oliş va maxfiy maʼlumot.

const (
	savdoPhoneShared = "Телефон: янги мижоз"
	savdoPhoneCost   = "41777" // tannarx: bu son robotga ham, SI ga ham hech qaçon bormasligi kerak
)

type savdoPhone struct {
	*phoneBench
	api                 string
	wh, supplier, brick string
	cement, unit, piece string
	priceType           string
}

// newSavdoPhone - böş Savdo bazasi va telefon liniyasi sozlamasi (tovarsiz).
func newSavdoPhone(t *testing.T, pg bool) *savdoPhone {
	t.Helper()
	b := &phoneBench{t: t, ai: livetest.New(t), line: benchLine()}
	mod := func(s *Server) {
		b.srv = s
		s.SecretFile = t.TempDir() + "/secret.key"
		b.setup()
	}
	if pg {
		b.ts = testServerPostgresSavdoWith(t, mod)
	} else {
		b.ts = testServerSQLiteSavdoWith(t, mod)
	}
	b.config(nil)
	if err := b.srv.Store.(storage.CallStore).EnsureCalls(context.Background()); err != nil {
		t.Fatal(err)
	}
	s := &savdoPhone{phoneBench: b, api: b.ts.URL + "/api/v1"}
	s.priceType = s.constant("main_price_type").(string)
	return s
}

// shop - ombor, ikki tovar, narx va qoldiq: 10 qop sement (65000), 1000 dona ğişt (1500.50).
func (s *savdoPhone) shop() *savdoPhone {
	s.t.Helper()
	s.unit = s.create("catalogs/Units", map[string]any{"title": "қоп"})
	s.piece = s.create("catalogs/Units", map[string]any{"title": "дона"})
	s.wh = s.create("catalogs/Warehouses", map[string]any{"title": "Асосий омбор"})
	s.supplier = s.create("catalogs/Counterparties", map[string]any{"title": "Таъминотчи МЧЖ"})
	s.cement = s.create("catalogs/Items", map[string]any{"title": "Цемент М400", "sku": "C-1", "unit": s.unit})
	s.brick = s.create("catalogs/Items", map[string]any{"title": "Ғишт пишиқ", "sku": "G-1", "unit": s.piece})
	s.price(s.cement, "65000", "", "2026-01-01T00:00:00Z")
	s.price(s.brick, "1500.50", "", "2026-01-01T00:00:00Z")
	s.purchase(s.cement, "10", savdoPhoneCost, "")
	s.purchase(s.brick, "1000", "900", "")
	return s
}

func (s *savdoPhone) constant(name string) any {
	s.t.Helper()
	_, out := doJSON(s.t, http.MethodGet, s.api+"/constants", nil)
	return out["values"].(map[string]any)[name]
}

func (s *savdoPhone) set(values map[string]any) {
	s.t.Helper()
	_, out := doJSON(s.t, http.MethodGet, s.api+"/constants", nil)
	if resp, b := doJSON(s.t, http.MethodPut, s.api+"/constants", map[string]any{"values": values, "version": out["version"]}); resp.StatusCode != http.StatusOK {
		s.t.Fatalf("konstantalar: %d %v", resp.StatusCode, b)
	}
}

// post - hujjat yaratib ötkazadi.
func (s *savdoPhone) post(doc string, header map[string]any, rows []map[string]any, period string) string {
	s.t.Helper()
	id := s.create("documents/"+doc, map[string]any{"header": header, "sections": map[string]any{"rows": rows}})
	body := map[string]any{}
	if period != "" {
		body["period"] = period
	}
	if resp, b := doJSON(s.t, http.MethodPost, s.api+"/documents/"+doc+"/"+id+"/post", body); resp.StatusCode != http.StatusOK {
		s.t.Fatalf("%s post: %d %v", doc, resp.StatusCode, b)
	}
	return id
}

func (s *savdoPhone) price(item, price, priceType, period string) {
	s.t.Helper()
	header := map[string]any{}
	if priceType != "" {
		header["price_type"] = priceType
	}
	s.post("PriceSetup", header, []map[string]any{{"item": item, "price": price}}, period)
}

func (s *savdoPhone) purchase(item, qty, price, org string) {
	s.t.Helper()
	header := map[string]any{"supplier": s.supplier, "warehouse": s.wh}
	if org != "" {
		header["org"] = org
	}
	s.post("Purchase", header, []map[string]any{{"item": item, "quantity": qty, "price": price, "amount": savdoAmount(qty, price)}}, "2026-01-02T09:00:00Z")
}

// reserve - boşqa xaridorning rezervli, ötkazilgan buyurtmasi.
func (s *savdoPhone) reserve(item, qty string) {
	s.t.Helper()
	s.post("CustomerOrder", map[string]any{"customer": s.supplier, "warehouse": s.wh},
		[]map[string]any{{"item": item, "quantity": qty, "price": "65000", "amount": savdoAmount(qty, "65000"), "reserve": qty}}, "")
}

func (s *savdoPhone) customer(title, phone string, extra map[string]any) string {
	s.t.Helper()
	body := map[string]any{"title": title, "phone": phone}
	for k, v := range extra {
		body[k] = v
	}
	return s.create("catalogs/Counterparties", body)
}

func (s *savdoPhone) markDeleted(catalog, id string) {
	s.t.Helper()
	if resp, b := doJSON(s.t, http.MethodPost, s.api+"/catalogs/"+catalog+"/"+id+"/deletion-mark", map[string]any{"deleted": true}); resp.StatusCode >= 300 {
		s.t.Fatalf("öçirişga belgilaş: %d %v", resp.StatusCode, b)
	}
}

func (s *savdoPhone) list(path string) []map[string]any {
	s.t.Helper()
	resp, out := doJSONArray(s.t, http.MethodGet, s.api+"/"+path, nil)
	if resp.StatusCode != http.StatusOK {
		s.t.Fatalf("%s: %d", path, resp.StatusCode)
	}
	return out
}

// phoneOrders - qoralama buyurtmalar (rezerv uçun ötkazilganlari emas), qatorlari bilan.
func (s *savdoPhone) phoneOrders() []map[string]any {
	s.t.Helper()
	var out []map[string]any
	for _, d := range s.list("documents/CustomerOrder") {
		if d["posted"] == true {
			continue
		}
		_, full := doJSON(s.t, http.MethodGet, s.api+"/documents/CustomerOrder/"+d["id"].(string), nil)
		out = append(out, full)
	}
	return out
}

func (s *savdoPhone) order() (header map[string]any, rows []any) {
	s.t.Helper()
	o := s.phoneOrders()
	if len(o) != 1 {
		s.t.Fatalf("qoralama: %v", o)
	}
	return docParts(o[0])
}

func docParts(d map[string]any) (map[string]any, []any) {
	header, sections := d, d["sections"]
	if h, ok := d["header"].(map[string]any); ok {
		header = h
	}
	var rows []any
	if m, ok := sections.(map[string]any); ok {
		rows, _ = m["rows"].([]any)
	}
	return header, rows
}

// dial - qönğiroq: göşak kötarilgunça. setup - SI ga ketgan körsatma va asboblar.
func (s *savdoPhone) dial(number string, test bool) (*phoneCall, string) {
	s.t.Helper()
	c := &phoneCall{phoneBench: s.phoneBench, m: newMedia(number)}
	c.ch = s.ring(context.Background(), c.m, test)
	select {
	case c.ai = <-s.ai.Conn:
	case <-c.ch:
		_, d := s.journal()
		s.t.Fatalf("göşak kötarilmadi: %s %s", c.m.why, d.Error)
	case <-time.After(livetest.Wait):
		s.t.Fatal("modelga ulanmadi")
	}
	c.ai.Next(s.t) // "mijoz liniyada"
	setups := s.ai.Setups()
	b, _ := json.Marshal(setups[len(setups)-1]["setup"].(map[string]any)["systemInstruction"])
	return c, string(b)
}

// talk - asbob natijalarining hammasi shu yerda yiğiladi: maxfiy maʼlumot izlaş uçun.
type savdoTalk struct {
	*phoneCall
	replies []string
}

func (s *savdoPhone) talk(number string) (*savdoTalk, string) {
	s.t.Helper()
	c, setup := s.dial(number, false)
	return &savdoTalk{phoneCall: c}, setup
}

func (c *savdoTalk) tool(name string, args map[string]any) map[string]any {
	c.t.Helper()
	r := c.ai.Tool(c.t, name, args)
	b, _ := json.Marshal(r)
	c.replies = append(c.replies, string(b))
	return r
}

// find - nomi böyiça bitta tovarning qisqa raqami va javob qatori.
func (c *savdoTalk) find(text string) map[string]any {
	c.t.Helper()
	r := c.tool("PhoneFind", map[string]any{"text": text})
	items, _ := r["items"].([]any)
	if len(items) == 0 {
		c.t.Fatalf("topilmadi: %q %v", text, r)
	}
	return items[0].(map[string]any)
}

// quote - [nom, miqdor, nom, miqdor...] böyiça PhoneQuote.
func (c *savdoTalk) quote(pairs ...string) map[string]any {
	c.t.Helper()
	var rows []any
	for i := 0; i < len(pairs); i += 2 {
		rows = append(rows, map[string]any{"item": c.find(pairs[i])["item"], "quantity": pairs[i+1]})
	}
	return c.tool("PhoneQuote", map[string]any{"rows": rows})
}

// agree - robot summani aytdi, mijoz "ha" dedi.
func (c *savdoTalk) agree() {
	c.t.Helper()
	c.say("жами шунча, ёзайми?", 1.2, true)
	c.ai.Hear("ha, yozing")
}

func (c *savdoTalk) save(args map[string]any) map[string]any {
	c.t.Helper()
	r := c.tool("PhoneOrder", args)
	if !strings.Contains(fmt.Sprint(r["status"]), "saved") {
		c.t.Fatalf("buyurtma yozilmadi: %v", r)
	}
	return r
}

func (c *savdoTalk) problems(r map[string]any) []string {
	var out []string
	rows, _ := r["rows"].([]any)
	for _, x := range rows {
		p, _ := x.(map[string]any)["problem"].(string)
		out = append(out, p)
	}
	return out
}

// clean - SI ga ketgan hamma matnda berilgan sözlar yöq.
func (c *savdoTalk) clean(setup string, words ...string) {
	c.t.Helper()
	all := setup + strings.Join(c.replies, "\n")
	for _, w := range words {
		if strings.Contains(all, w) {
			c.t.Fatalf("SI ga %q ketdi: %s", w, all)
		}
	}
}

// ---- testlar ----

// TestSavdoPhone_Order - töliq suhbat: izlaş, hisob, rozilik, ötkazilmagan qoralama va xodimga xabar.
func TestSavdoPhone_Order(t *testing.T) {
	forBothBases(t, func(t *testing.T, pg bool) {
		s := newSavdoPhone(t, pg).shop()
		s.set(map[string]any{"company_name": "Барака"})
		sub, ok := s.srv.live.add(&principal{Name: "admin", Roles: []string{metadata.AdminRole}, Admin: true}, "", "", nil)
		if !ok {
			t.Fatal("ulaniş qöşilmadi")
		}
		defer s.srv.live.remove(sub)
		s.srv.live.who = nil

		c, setup := s.talk("+998901234567")
		for _, w := range []string{`shop \"Барака\"`, "robot assistant", "Цемент М400 (қоп)", "Ғишт пишиқ (дона)", "CUSTOMER: not recognized"} {
			if !strings.Contains(setup, w) {
				t.Fatalf("körsatmada %q yöq: %s", w, setup)
			}
		}
		if n := len([]rune(setup)); n > 4000 {
			t.Fatalf("körsatma juda uzun: %d", n)
		}
		cement := c.find("цемент")
		if cement["price"] != "65000" || cement["in_stock"] != true || cement["unit"] != "қоп" || cement["name"] != "Цемент М400" {
			t.Fatalf("izlaş: %v", cement)
		}
		q := c.quote("цемент", "2", "ғишт", "10")
		if q["ready"] != true || q["total"] != "145005" {
			t.Fatalf("hisob: %v", q)
		}
		refused(t, "mijoz javob bermagan", c.tool("PhoneOrder", map[string]any{}))
		c.agree()
		c.save(map[string]any{"name": "Али", "due": "эртага эрталаб"})
		c.end(sip.EndCaller)
		c.clean(setup, savdoPhoneCost, "Таъминотчи")

		o, rows := s.order()
		cps := s.list("catalogs/Counterparties")
		var shared map[string]any
		for _, cp := range cps {
			if cp["title"] == savdoPhoneShared {
				shared = cp
			}
		}
		if len(cps) != 2 || shared == nil || fmt.Sprint(shared["phone"]) != "" && shared["phone"] != nil {
			t.Fatalf("kontragentlar: %v", cps)
		}
		if o["customer"] != shared["id"] || o["warehouse"] != s.wh || o["price_type"] != s.priceType || o["org"] != s.constant("main_organization") {
			t.Fatalf("sarlavha: %v", o)
		}
		want := "Исми (ўзи айтган): Али; Рақам (оператордан): +998901234567; Муддат: эртага эрталаб; Мижоз жавоби: ha, yozing"
		if note := fmt.Sprint(o["comment"]); note != want {
			t.Fatalf("izoh: %q", note)
		}
		var got []string
		for _, r := range rows {
			m := r.(map[string]any)
			got = append(got, fmt.Sprint(m["item"] == s.cement, m["item"] == s.brick, " ", dec(t, m["quantity"]), " ", dec(t, m["price"]), " ", dec(t, m["amount"])))
		}
		if !slices.Equal(got, []string{"true false 2 65000 130000", "false true 10 1500.5 15005"}) {
			t.Fatalf("qatorlar: %v", got)
		}
		// Xodim qoralamani özgartirmasdan ötkaza oladi.
		id := s.phoneOrders()[0]
		header, _ := docParts(id)
		docID, _ := id["id"].(string)
		if docID == "" {
			docID, _ = header["id"].(string)
		}
		if resp, b := doJSON(t, http.MethodPost, s.api+"/documents/CustomerOrder/"+docID+"/post", map[string]any{}); resp.StatusCode != http.StatusOK {
			t.Fatalf("ötkaziş: %d %v", resp.StatusCode, b)
		}
		notes := phoneNotes(sub.ch)
		// Xabar hamma oçiq oynaga boradi: mijoz raqami unda yöq, u buyurtma izohida (huquqi bor xodim köradi).
		if len(notes) != 1 || strings.Contains(notes[0], "901234567") || !strings.Contains(notes[0], "#/") || !strings.Contains(notes[0], docID) {
			t.Fatalf("xabar: %v", notes)
		}
	})
}

// phoneNotes - 300 ms içida kelgan bildirişnomalar.
func phoneNotes(ch chan []byte) []string {
	var out []string
	for end := time.After(300 * time.Millisecond); ; {
		select {
		case e := <-ch:
			if strings.HasPrefix(string(e), "event: notify") {
				out = append(out, string(e))
			}
		case <-end:
			return out
		}
	}
}

func dec(t *testing.T, v any) string {
	t.Helper()
	s := fmt.Sprint(v)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}

// TestSavdoPhone_Known - raqamdan tanilgan xaridor: ismi aytilmaydi (opsiya yoqilmaguncha), şaxsiy narx turi va qarzi
// işlatilmaydi, boşqa raqam aytilsa izohda ogohlantiriş.
func TestSavdoPhone_Known(t *testing.T) {
	forBothBases(t, func(t *testing.T, pg bool) {
		s := newSavdoPhone(t, pg).shop()
		s.set(map[string]any{"use_price_types": true})
		vip := s.create("catalogs/PriceTypes", map[string]any{"title": "VIP"})
		s.price(s.cement, "1111", vip, "2026-01-01T00:00:00Z")
		salim := s.customer("Салимжон Раҳимов", "+998 (90) 765-43-21", map[string]any{"price_type": vip})
		s.customer("Бошқа одам", "+998 90 111-22-33", nil)
		// Salimning qarzi: ötkazilgan sotuv.
		s.post("Sale", map[string]any{"customer": salim, "warehouse": s.wh},
			[]map[string]any{{"item": s.cement, "quantity": "1", "price": "987654", "amount": "987654"}}, "")

		c, setup := s.talk("998907654321")
		if !strings.Contains(setup, "CUSTOMER: recognized") {
			t.Fatalf("tanilmadi: %s", setup)
		}
		if q := c.quote("цемент", "2"); q["total"] != "130000" {
			t.Fatalf("asosiy narx emas: %v", q)
		}
		c.agree()
		c.save(map[string]any{"name": "Карим", "phone": "90 765 43 21"})
		c.end(sip.EndCaller)
		c.clean(setup, "Салим", "Раҳимов", "Бошқа одам", "987654", "1111", savdoPhoneCost)
		o, _ := s.order()
		note := fmt.Sprint(o["comment"])
		if o["customer"] != salim || o["price_type"] != s.priceType || strings.Contains(note, "ДИҚҚАТ") {
			t.Fatalf("tanilgan xaridor: %v", o)
		}
		if n := len(s.list("catalogs/Counterparties")); n != 3 {
			t.Fatalf("yangi kontragent ochildi: %d", n)
		}

		// Opsiya yoqildi: ism salomlaşişda. Aytilgan raqam boşqa - ogohlantiriş.
		s.set(map[string]any{"phone_say_name": true})
		c, setup = s.talk("+998907654321")
		if !strings.Contains(setup, "Салимжон Раҳимов") {
			t.Fatalf("ism yöq: %s", setup)
		}
		c.quote("цемент", "1")
		c.agree()
		c.save(map[string]any{"phone": "+998 93 000 00 01"})
		c.end(sip.EndCaller)
		c.clean("", "Салим", "987654")
		found := false
		for _, d := range s.phoneOrders() {
			h, _ := docParts(d)
			if note := fmt.Sprint(h["comment"]); strings.Contains(note, "ДИҚҚАТ") {
				found = h["customer"] == salim && strings.Contains(note, "Қайта қўнғироқ учун айтган рақами: +998 93 000 00 01") &&
					strings.Contains(note, "карточкадаги рақамга")
			}
		}
		if !found {
			t.Fatalf("ogohlantiriş yöq: %v", s.phoneOrders())
		}
		// Öçirişga belgilangan xaridor tanilmaydi.
		s.markDeleted("Counterparties", salim)
		c, setup = s.talk("998907654321")
		if !strings.Contains(setup, "CUSTOMER: not recognized") || strings.Contains(setup, "Салим") {
			t.Fatalf("öçirilgan xaridor: %s", setup)
		}
		c.end(sip.EndCaller)
	})
}

// TestSavdoPhone_Country - boşqa davlat raqamining oxirgi 9 xonasi bir xil bölsa ham bu boşqa odam; öz davlatimiz
// raqami kodli ham, kodsiz ham taniladi.
func TestSavdoPhone_Country(t *testing.T) {
	s := newSavdoPhone(t, false).shop()
	s.customer("Салимжон", "+998 90 123-45-67", nil)
	s.customer("Иван", "8 (990) 765-43-21", nil)
	for number, known := range map[string]bool{"+79901234567": false, "+998901234567": true, "901234567": true, "00998901234567": true, "+79907654321": true, "+998907654321": false} {
		c, setup := s.talk(number)
		if strings.Contains(setup, "CUSTOMER: recognized") != known {
			t.Errorf("%s: tanildi=%v, kutilgan %v", number, !known, known)
		}
		c.end(sip.EndCaller)
	}
}

// TestSavdoPhone_Strangers - notanişlar va yaşirin raqam: hammasiga bitta umumiy kontragent, maʼlumot izohda.
func TestSavdoPhone_Strangers(t *testing.T) {
	forBothBases(t, func(t *testing.T, pg bool) {
		s := newSavdoPhone(t, pg).shop()
		s.set(map[string]any{"phone_say_name": true})
		before := len(s.list("catalogs/Counterparties"))
		ring := func(number string, args map[string]any) {
			t.Helper()
			c, setup := s.talk(number)
			c.quote("цемент", "1")
			c.agree()
			c.save(args)
			c.end(sip.EndCaller)
			c.clean(setup, savdoPhoneShared)
		}
		ring("+998901112233", map[string]any{"name": "Анвар", "phone": "93 555 44 33"})
		ring("+998901112233", map[string]any{"name": "Анвар"})

		// Yaşirin raqam: qayta qönğiroq raqamisiz yozilmaydi.
		c, setup := s.talk("")
		if !strings.Contains(setup, "number is hidden") {
			t.Fatalf("yaşirin: %s", setup)
		}
		c.quote("цемент", "1")
		c.agree()
		if r := c.tool("PhoneOrder", map[string]any{"name": "Дилшод", "phone": "12"}); r["need"] == nil || r["error"] == nil {
			t.Fatalf("raqamsiz yozildi: %v", r)
		}
		if n := len(s.phoneOrders()); n != 2 {
			t.Fatalf("buyurtmalar: %d", n)
		}
		c.save(map[string]any{"name": "Дилшод", "phone": "94 000 11 22"})
		c.end(sip.EndCaller)

		cps := s.list("catalogs/Counterparties")
		if len(cps) != before+1 {
			t.Fatalf("kontragentlar: %v", cps)
		}
		var shared string
		for _, cp := range cps {
			if cp["title"] == savdoPhoneShared {
				shared = cp["id"].(string)
				if p := cp["phone"]; p != nil && p != "" {
					t.Fatalf("umumiy kontragentda telefon: %v", p)
				}
			}
			if p := fmt.Sprint(cp["phone"]); strings.Contains(p, "555") || strings.Contains(p, "111") || strings.Contains(p, "000") {
				t.Fatalf("raqam maʼlumotnomaga yozildi: %v", cp)
			}
		}
		var notes []string
		for _, d := range s.phoneOrders() {
			h, _ := docParts(d)
			if h["customer"] != shared {
				t.Fatalf("xaridor: %v", h)
			}
			notes = append(notes, fmt.Sprint(h["comment"]))
		}
		all := strings.Join(notes, "\n")
		for _, w := range []string{"Исми (ўзи айтган): Анвар; Рақам (оператордан): +998901112233; Қайта қўнғироқ учун айтган рақами: 93 555 44 33",
			"Исми (ўзи айтган): Дилшод; Рақам (оператордан): яширин; Қайта қўнғироқ учун айтган рақами: 94 000 11 22"} {
			if !strings.Contains(all, w) {
				t.Fatalf("izohda %q yöq: %s", w, all)
			}
		}
		// Umumiy kontragentga qölda telefon yozilsa ham u tanilmaydi va ismi aytilmaydi.
		if resp, b := doJSON(t, http.MethodPut, s.api+"/catalogs/Counterparties/"+shared, map[string]any{"title": savdoPhoneShared, "phone": "+998901112233", "version": 1}); resp.StatusCode >= 300 {
			t.Fatalf("%d %v", resp.StatusCode, b)
		}
		c, setup = s.talk("+998901112233")
		if !strings.Contains(setup, "CUSTOMER: not recognized") || strings.Contains(setup, savdoPhoneShared) {
			t.Fatalf("umumiy kontragent tanildi: %s", setup)
		}
		c.end(sip.EndCaller)
	})
}

// TestSavdoPhone_SeveralMatches - bir raqam ikki kontragentda: taxmin qilinmaydi, izohda ikkalasi, ismlar aytilmaydi.
func TestSavdoPhone_SeveralMatches(t *testing.T) {
	s := newSavdoPhone(t, false).shop()
	s.set(map[string]any{"phone_say_name": true})
	s.customer("Нодира опа", "+998909998877", nil)
	s.customer("Нодира қурилиш", "90 999 88 77", nil)
	c, setup := s.talk("+998909998877")
	if !strings.Contains(setup, "CUSTOMER: not recognized") {
		t.Fatalf("%s", setup)
	}
	c.quote("цемент", "1")
	c.agree()
	c.save(map[string]any{"name": "Нодира"})
	c.end(sip.EndCaller)
	c.clean(setup, "Нодира опа", "Нодира қурилиш")
	o, _ := s.order()
	var title string
	for _, cp := range s.list("catalogs/Counterparties") {
		if cp["id"] == o["customer"] {
			title = cp["title"].(string)
		}
	}
	note := fmt.Sprint(o["comment"])
	if title != savdoPhoneShared || !strings.HasPrefix(note, "Бу рақам бир нечта контрагентда: Нодира") || !strings.Contains(note, "Нодира опа") || !strings.Contains(note, "Нодира қурилиш") {
		t.Fatalf("%q %q", title, note)
	}
}

// TestSavdoPhone_Problems - böş qoldiq (rezerv ayrilgan), takror qator, narxsiz va xarakteristikali tovar, miqdor xatosi.
func TestSavdoPhone_Problems(t *testing.T) {
	forBothBases(t, func(t *testing.T, pg bool) {
		s := newSavdoPhone(t, pg).shop()
		s.reserve(s.cement, "7") // 10 - 7 = 3
		free := s.create("catalogs/Items", map[string]any{"title": "Қум", "sku": "Q-1", "unit": s.unit})
		s.purchase(free, "5", "1000", "") // qoldiq bor, narx belgilanmagan
		paint := s.create("catalogs/Items", map[string]any{"title": "Бўёқ", "sku": "B-1", "unit": s.piece})
		s.price(paint, "30000", "", "2026-01-01T00:00:00Z")
		s.set(map[string]any{"use_variants": true})
		s.create("catalogs/ItemVariants", map[string]any{"owner": paint, "title": "Оқ"})

		c, _ := s.talk("+998901234567")
		cement := c.find("цемент")["item"]
		q := c.tool("PhoneQuote", map[string]any{"rows": []any{map[string]any{"item": cement, "quantity": "2"}, map[string]any{"item": cement, "quantity": "2"}}})
		rows := q["rows"].([]any)
		if r := rows[0].(map[string]any); len(rows) != 1 || r["problem"] != "not_enough" || r["quantity"] != "4" || r["available"] != "3" || q["ready"] != false {
			t.Fatalf("qoldiq: %v", q)
		}
		refused(t, "taklif yöq", c.tool("PhoneOrder", map[string]any{}))
		if x := c.find("қум"); x["problem"] != "no_price" || x["price"] != nil {
			t.Fatalf("narxsiz: %v", x)
		}
		if x := c.find("бўёқ"); x["problem"] != "needs_seller" {
			t.Fatalf("xarakteristikali: %v", x)
		}
		q = c.quote("цемент", "3", "қум", "1", "бўёқ", "1", "ғишт", "0")
		if p := c.problems(q); !slices.Equal(p, []string{"", "no_price", "needs_seller", "bad_quantity"}) || q["ready"] != false || q["total"] != "195000" {
			t.Fatalf("muammolar: %v %v", p, q)
		}
		// Taklifdan keyin öçirilgan tovar.
		brick := c.find("ғишт")["item"]
		s.markDeleted("Items", s.brick)
		q = c.tool("PhoneQuote", map[string]any{"rows": []any{map[string]any{"item": brick, "quantity": "1"}}})
		if p := c.problems(q); !slices.Equal(p, []string{"not_found"}) {
			t.Fatalf("öçirilgan: %v", q)
		}
		c.end(sip.EndCaller)
		if n := len(s.phoneOrders()); n != 0 {
			t.Fatalf("yozildi: %d", n)
		}
	})
}

// TestSavdoPhone_OldVariant - öçirilgan xarakteristikada qolgan qoldiq sotilmaydi: buyurtma qatori uni körsata olmaydi.
func TestSavdoPhone_OldVariant(t *testing.T) {
	forBothBases(t, func(t *testing.T, pg bool) {
		s := newSavdoPhone(t, pg).shop()
		s.set(map[string]any{"use_variants": true})
		paint := s.create("catalogs/Items", map[string]any{"title": "Бўёқ", "sku": "B-1", "unit": s.piece})
		s.price(paint, "30000", "", "2026-01-01T00:00:00Z")
		white := s.create("catalogs/ItemVariants", map[string]any{"owner": paint, "title": "Оқ"})
		s.post("Purchase", map[string]any{"supplier": s.supplier, "warehouse": s.wh},
			[]map[string]any{{"item": paint, "variant": white, "quantity": "5", "price": "1000", "amount": "5000"}}, "2026-01-02T09:00:00Z")
		s.markDeleted("ItemVariants", white)
		c, _ := s.talk("+998901234567")
		if x := c.find("бўёқ"); x["in_stock"] != false {
			t.Fatalf("izlaş: %v", x)
		}
		if q := c.quote("бўёқ", "1"); !slices.Equal(c.problems(q), []string{"not_enough"}) {
			t.Fatalf("hisob: %v", q)
		}
		c.end(sip.EndCaller)
	})
}

// TestSavdoPhone_VariantStock - xarakteristikali tovarni sotuvçi sotadi, lekin u omborda bor bölsa robot "yöq" demaydi.
func TestSavdoPhone_VariantStock(t *testing.T) {
	forBothBases(t, func(t *testing.T, pg bool) {
		s := newSavdoPhone(t, pg).shop()
		s.set(map[string]any{"use_variants": true})
		paint := s.create("catalogs/Items", map[string]any{"title": "Бўёқ", "sku": "B-1", "unit": s.piece})
		s.price(paint, "30000", "", "2026-01-01T00:00:00Z")
		white := s.create("catalogs/ItemVariants", map[string]any{"owner": paint, "title": "Оқ"})
		red := s.create("catalogs/ItemVariants", map[string]any{"owner": paint, "title": "Қизил"})
		c, _ := s.talk("+998901234567")
		check := func(when string, want bool) {
			t.Helper()
			if x := c.find("бўёқ"); x["in_stock"] != want || x["problem"] != "needs_seller" {
				t.Fatalf("%s: %v", when, x)
			}
		}
		check("kirim yöq", false)
		buy := func(variant string) {
			t.Helper()
			s.post("Purchase", map[string]any{"supplier": s.supplier, "warehouse": s.wh},
				[]map[string]any{{"item": paint, "variant": variant, "quantity": "5", "price": "1000", "amount": "5000"}}, "2026-01-02T09:00:00Z")
		}
		buy(red)
		check("qizili bor", true)
		s.markDeleted("ItemVariants", red)
		check("faqat öçirilgan xarakteristikada", false)
		buy(white)
		check("oqi bor", true)
		s.post("CustomerOrder", map[string]any{"customer": s.supplier, "warehouse": s.wh},
			[]map[string]any{{"item": paint, "variant": white, "quantity": "5", "price": "30000", "amount": "150000", "reserve": "5"}}, "")
		check("hammasi band", false)
		c.end(sip.EndCaller)
	})
}

// TestSavdoPhone_LongNames - eng köp qator va eng uzun nomlar: hisob javobi platforma çegarasiga sig'adi.
func TestSavdoPhone_LongNames(t *testing.T) {
	s := newSavdoPhone(t, false).shop()
	var lines, rows []map[string]any
	for i := range phoneMaxRows {
		id := s.create("catalogs/Items", map[string]any{"title": fmt.Sprintf("Узун%02d ", i) + strings.Repeat("ж", 190), "sku": fmt.Sprint("L", i), "unit": s.piece})
		lines = append(lines, map[string]any{"item": id, "price": "123456789.50"})
		rows = append(rows, map[string]any{"item": id, "quantity": "1000", "price": "1", "amount": "1000"})
	}
	s.post("PriceSetup", map[string]any{}, lines, "2026-01-01T00:00:00Z")
	s.post("Purchase", map[string]any{"supplier": s.supplier, "warehouse": s.wh}, rows, "2026-01-02T09:00:00Z")
	c, _ := s.talk("+998901234567")
	var asked []string
	for i := range phoneMaxRows {
		asked = append(asked, fmt.Sprintf("узун%02d", i), "999")
	}
	if q := c.quote(asked...); q["ready"] != true {
		t.Fatalf("hisob: %.300v", q)
	}
	c.end(sip.EndCaller)
}

// TestSavdoPhone_Callback - robot "sotuvçi aytadi" deydigan hollarda (narxsiz tovar, sozlama buzilgan) xodimga xabar boradi.
func TestSavdoPhone_Callback(t *testing.T) {
	s := newSavdoPhone(t, false).shop()
	s.create("catalogs/Items", map[string]any{"title": "Қум", "sku": "Q-1", "unit": s.unit})
	notices := s.notices()
	c, _ := s.talk("+998901234567")
	c.find("қум")
	c.end(sip.EndCaller)
	if got := notices(); len(got) != 1 || !strings.Contains(got[0], "+998901234567") {
		t.Fatalf("narxsiz tovar: %v", got)
	}
	c, _ = s.talk("+998907654321")
	c.find("цемент")
	s.set(map[string]any{"main_price_type": nil})
	refused(t, "sozlama buzilgan", c.tool("PhoneFind", map[string]any{"text": "цемент"}))
	c.end(sip.EndCaller)
	if got := notices(); len(got) != 1 || !strings.Contains(got[0], "+998907654321") {
		t.Fatalf("sozlama buzilgan: %v", got)
	}
}

// TestSavdoPhone_UnitChanged - rozilikdan keyin tovar birligi almaşdi: son bir xil, maʼnosi boşqa.
func TestSavdoPhone_UnitChanged(t *testing.T) {
	s := newSavdoPhone(t, false).shop()
	c, _ := s.talk("+998901234567")
	c.quote("цемент", "2")
	c.agree()
	if resp, b := doJSON(t, http.MethodPut, s.api+"/catalogs/Items/"+s.cement, map[string]any{"title": "Цемент М400", "sku": "C-1", "unit": s.piece, "version": 1}); resp.StatusCode >= 300 {
		t.Fatalf("%d %v", resp.StatusCode, b)
	}
	r := c.tool("PhoneOrder", map[string]any{})
	refused(t, "birlik almaşdi", r)
	if rows, _ := r["rows"].([]any); len(rows) != 1 || rows[0].(map[string]any)["unit"] != "дона" || len(s.phoneOrders()) != 0 {
		t.Fatalf("%v", r)
	}
	c.agree()
	c.save(map[string]any{})
	c.end(sip.EndCaller)
}

// TestSavdoPhone_Changed - taklifdan keyin narx yoki qoldiq özgardi: heç narsa yozilmaydi, yangi summa aytiladi.
func TestSavdoPhone_Changed(t *testing.T) {
	forBothBases(t, func(t *testing.T, pg bool) {
		s := newSavdoPhone(t, pg).shop()
		c, _ := s.talk("+998901234567")
		c.quote("цемент", "2")
		c.agree()
		s.price(s.cement, "70000", "", "2026-06-01T00:00:00Z")
		before := len(s.list("catalogs/Counterparties"))
		r := c.tool("PhoneOrder", map[string]any{})
		if refused(t, "narx özgardi", r); r["total"] != "140000" {
			t.Fatalf("yangi summa: %v", r)
		}
		if len(s.phoneOrders()) != 0 || len(s.list("catalogs/Counterparties")) != before {
			t.Fatal("narx özgarganda yozildi")
		}
		refused(t, "yangi summa aytilmagan", c.tool("PhoneOrder", map[string]any{}))
		c.agree()
		// Qoldiq kamaydi: 10 - 9 = 1 < 2.
		s.reserve(s.cement, "9")
		r = c.tool("PhoneOrder", map[string]any{})
		refused(t, "qoldiq yetmaydi", r)
		if p := c.problems(r); !slices.Equal(p, []string{"not_enough"}) || len(s.phoneOrders()) != 0 {
			t.Fatalf("qoldiq: %v", r)
		}
		c.quote("цемент", "1")
		c.agree()
		c.save(map[string]any{})
		c.end(sip.EndCaller)
		o, rows := s.order()
		if m := rows[0].(map[string]any); dec(t, m["price"]) != "70000" || dec(t, m["amount"]) != "70000" {
			t.Fatalf("%v %v", o, rows)
		}
	})
}

// TestSavdoPhone_Refuse - sotiş mumkin bölmasa göşak kötarilmaydi, jurnalda sababi.
func TestSavdoPhone_Refuse(t *testing.T) {
	s := newSavdoPhone(t, false)
	refuse := func(why string) {
		t.Helper()
		m := newMedia("+998901234567")
		select {
		case <-s.ring(context.Background(), m, false):
		case <-s.ai.Conn:
			t.Fatalf("%s: göşak kötarildi", why)
		case <-time.After(10 * time.Second):
			t.Fatal("qönğiroq tugamadi")
		}
		time.Sleep(5 * time.Millisecond) // jurnal vaqt böyiça saralanadi
		if _, d := s.journal(); !m.rejected || m.why != phoneEndRefused || !strings.Contains(d.Error, why) {
			t.Fatalf("%v %q %q, kutilgan %q", m.rejected, m.why, d.Error, why)
		}
	}
	s.create("catalogs/Warehouses", map[string]any{"title": "Бир"})
	refuse("Товарлар йўқ")
	s.create("catalogs/Items", map[string]any{"title": "Гуруҳ", "sku": "G", "is_group": true})
	refuse("Товарлар йўқ")
	s.create("catalogs/Warehouses", map[string]any{"title": "Икки"})
	refuse("Асосий омбор")
	org := s.constant("main_organization")
	s.set(map[string]any{"main_warehouse": s.create("catalogs/Warehouses", map[string]any{"title": "Уч"}), "main_organization": nil})
	refuse("Асосий ташкилот")
	// Hisoblanadigan narx turida saqlangan narx yöq: robot har tovarga "narxi yöq" derdi.
	vip := s.create("catalogs/PriceTypes", map[string]any{"title": "VIP", "base": s.priceType, "percent": "-10"})
	s.set(map[string]any{"main_organization": org, "use_price_types": true, "main_price_type": vip})
	refuse("ҳисобланадиган")
	s.set(map[string]any{"main_price_type": nil})
	refuse("Асосий нарх тури")
}

// TestSavdoPhone_Find - söz tartibi va katta-kiçik harf farqsiz; tovar köp bölsa körsatmada birinçi qismi.
func TestSavdoPhone_Find(t *testing.T) {
	forBothBases(t, func(t *testing.T, pg bool) {
		s := newSavdoPhone(t, pg).shop()
		folder := s.create("catalogs/Items", map[string]any{"title": "Маҳкамлагичлар", "sku": "F", "is_group": true})
		for i := 1; i <= 60; i++ {
			s.create("catalogs/Items", map[string]any{"title": fmt.Sprintf("Мих %03d", i), "sku": fmt.Sprint("M", i), "unit": s.piece, "parent": folder})
		}
		c, setup := s.talk("+998901234567")
		// Saralaş: Мих 001..060, Цемент, Ғишт (Ғ - kirill alifbosidan tashqarida).
		for _, w := range []string{"not complete", "KINDS OF PRODUCTS: Маҳкамлагичлар", "Мих 060"} {
			if !strings.Contains(setup, w) {
				t.Fatalf("körsatmada %q yöq: %s", w, setup)
			}
		}
		if n := strings.Count(setup, "(дона)") + strings.Count(setup, "(қоп)"); n != 60 {
			t.Fatalf("röyxatda %d ta tovar", n)
		}
		for _, q := range []string{"м400 ЦЕМЕНТ", "Ғишт пишиқ", "гишт пишик", "пиши"} {
			if x := c.find(q); x["name"] != "Цемент М400" && x["name"] != "Ғишт пишиқ" {
				t.Fatalf("%q: %v", q, x)
			}
		}
		r := c.tool("PhoneFind", map[string]any{"text": "цемент м500"})
		if items := r["items"].([]any); len(items) != 1 || r["note"] == nil || items[0].(map[string]any)["name"] != "Цемент М400" {
			t.Fatalf("yaqini: %v", r)
		}
		r = c.tool("PhoneFind", map[string]any{"text": "мих"})
		if items := r["items"].([]any); len(items) != 10 || r["more"] == nil {
			t.Fatalf("çegara: %v", r)
		}
		for _, q := range []string{"арматура", "маҳкамлагич"} {
			if r := c.tool("PhoneFind", map[string]any{"text": q}); len(r["items"].([]any)) != 0 {
				t.Fatalf("%q: %v", q, r)
			}
		}
		c.end(sip.EndCaller)
	})
}

// TestSavdoPhone_Options - taşkilotlar va öramlar yoqilgan: qoldiq ombor taşkilotiniki, qoralama şu taşkilotda ötadi.
func TestSavdoPhone_Options(t *testing.T) {
	forBothBases(t, func(t *testing.T, pg bool) {
		s := newSavdoPhone(t, pg).shop()
		s.set(map[string]any{"use_price_types": true, "use_packs": true, "use_variants": true, "use_organizations": true})
		second := s.create("catalogs/Organizations", map[string]any{"title": "Иккинчи фирма"})
		setTaxRegimeOrg(t, s.api, second)
		wh := s.create("catalogs/Warehouses", map[string]any{"title": "Фирма омбори", "org": second})
		s.set(map[string]any{"main_warehouse": wh})
		s.wh = wh
		s.purchase(s.cement, "4", savdoPhoneCost, second)

		c, _ := s.talk("+998901234567")
		if q := c.quote("цемент", "5"); c.problems(q)[0] != "not_enough" || q["rows"].([]any)[0].(map[string]any)["available"] != "4" {
			t.Fatalf("boşqa ombor qoldigi qoşildi: %v", q)
		}
		if q := c.quote("цемент", "4"); q["ready"] != true || q["total"] != "260000" {
			t.Fatalf("hisob: %v", q)
		}
		c.agree()
		c.save(map[string]any{})
		c.end(sip.EndCaller)
		o, _ := s.order()
		if o["org"] != second || o["warehouse"] != wh {
			t.Fatalf("taşkilot: %v", o)
		}
	})
}

func setTaxRegimeOrg(t *testing.T, base, org string) {
	t.Helper()
	resp, d := doJSON(t, http.MethodPost, base+"/documents/TaxRegimeSetup", map[string]any{"header": map[string]any{"regime": "turnover", "org": org}})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("TaxRegimeSetup: %d %v", resp.StatusCode, d)
	}
	if resp, b := doJSON(t, http.MethodPost, base+"/documents/TaxRegimeSetup/"+d["id"].(string)+"/post", map[string]any{"period": "2020-01-01T00:00:00Z"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("TaxRegimeSetup post: %d %v", resp.StatusCode, b)
	}
}

// TestSavdoPhone_Role - robot roli: faqat sotişga kerakli obyektlar, yoziş ikki joyda, maxfiy maydon qoidasi yöq.
func TestSavdoPhone_Role(t *testing.T) {
	reg := savdoSchema(t)
	role, ok := reg.Roles["PhoneRobot"]
	line := reg.PhoneLine("sales")
	if !ok || line == nil || line.Role != "PhoneRobot" {
		t.Fatalf("liniya: %v %v", line, ok)
	}
	var got []string
	check := func(group, name string) {
		for _, a := range []string{metadata.ActionRead, metadata.ActionWrite, metadata.ActionPost, metadata.ActionCreate, metadata.ActionUnpost, metadata.ActionEditPosted, metadata.ActionBackdate, metadata.ActionRun} {
			if role.Can(group, name, a) {
				got = append(got, group+"."+name+":"+a)
			}
		}
	}
	for n := range reg.Catalogs {
		check(metadata.PermCatalogs, n)
	}
	for n := range reg.Documents {
		check(metadata.PermDocuments, n)
	}
	for n := range reg.Registers {
		check(metadata.PermRegisters, n)
	}
	for n := range reg.InformationRegisters {
		check(metadata.PermInfoRegisters, n)
	}
	for n := range reg.Reports {
		check(metadata.PermReports, n)
	}
	for n := range reg.Processors {
		check(metadata.PermProcessors, n)
	}
	slices.Sort(got)
	want := []string{"catalogs.Counterparties:read", "catalogs.Counterparties:write", "catalogs.ItemVariants:read", "catalogs.Items:read", "catalogs.PriceTypes:read", "catalogs.Units:read",
		"catalogs.Warehouses:read", "documents.CustomerOrder:write", "info_registers.Prices:read", "registers.Reserves:read", "registers.Stock:read"}
	if !slices.Equal(got, want) {
		t.Fatalf("huquqlar: %v", got)
	}
}
