package api

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/storage"
)

// Codex tekşiruvi (2026-12-31) topgan holatlar: keçikkan, takroriy va kesişgan xabarlar.

var downUp = [2][2]string{{"HQ", "B1"}, {"B1", "HQ"}}

// pushed - d yönalişida HTTP yuboriş ötdi (tasdiq javobda qaytdi), qaytib oliş esa uzildi.
func (s starBases) pushed(d [2]string) {
	s.hq.t.Helper()
	from := s.at(d[0])
	res := s.at(d[1]).ok("POST", "exchange/Branches/nodes/"+d[0]+"/import", s.export(d))
	if _, err := from.srv.updateNode(context.Background(), "Branches", d[1], func(n *exNode) {
		n.ack(int64(res["received"].(float64)), res["received_full"].(bool))
	}); err != nil {
		s.hq.t.Fatal(err)
	}
	from.srv.purgeExchangeChanges(context.Background())
}

func (s starBases) same(id, want string) {
	s.hq.t.Helper()
	s.settle()
	if got := s.each("maʼlumotnoma", func(e *repostEnv) string { return e.itemTitle(id) }); strings.Fields(got)[0] != want {
		s.hq.t.Errorf("maʼlumotnoma: %s, kutilgan %s", got, want)
	}
}

func metCount(e *repostEnv) int { got, _ := e.mets(); return len(got) }

// Filialning faylda qolib ketgan eski xabari markazdagini almaştirmaydi: filial undan keyin markaznikini olib bölgan.
func TestExchange_HeldFileAfterAck(t *testing.T) {
	s := newBases(t, true)
	id := s.hq.create("catalogs/Items", map[string]any{"title": "asl"})
	s.settle()
	s.hq.setItem(id, "markaz")
	s.b1.setItem(id, "filial")
	held := s.export(downUp[1])
	s.pushed(downUp[0])
	s.apply(downUp[1], held)
	if got := s.hq.itemTitle(id); got != "markaz" {
		t.Errorf("markaz: %s", got)
	}
	s.same(id, "markaz")
}

// Töliq fayl qayta-qayta yuklansa ham, tasdiqlangan (jurnaldan tozalangan) tahrir yöqolmaydi.
func TestExchange_FullFileAfterPurge(t *testing.T) {
	for _, center := range []bool{false, true} {
		s := newBases(t, center)
		id := s.hq.create("catalogs/Items", map[string]any{"title": "asl"})
		s.settle()
		file := s.hq.ok("GET", "exchange/Branches/nodes/B1/export?full=true", nil)
		s.apply(downUp[0], file)
		s.b1.setItem(id, "filial")
		s.pushed(downUp[1])
		for range 2 {
			s.apply(downUp[0], file)
		}
		if got := s.b1.itemTitle(id); got != "filial" {
			t.Errorf("markaz=%v: filial tahriri yöqoldi: %s", center, got)
		}
		s.same(id, "filial")
	}
}

// changesStore - jurnal birinçi marta öqilgandan keyin after çaqiriladi: xabar tuzilayotgan paytdagi tahrir.
type changesStore struct {
	storage.ChangeLog
	after func()
}

func (c *changesStore) ChangesAfter(ctx context.Context, after int64, limit int) ([]storage.Change, error) {
	out, err := c.ChangeLog.ChangesAfter(ctx, after, limit)
	if f := c.after; f != nil {
		c.after = nil
		f()
	}
	return out, err
}

// Xabar tuzilayotganda yozuv yana özgardi: xabarda yangi qiymat ketdi, demak keyingi xabarda u «yangi tahrir» bölib körinmaydi.
func TestExchange_EditWhileBuilding(t *testing.T) {
	for _, full := range []string{"", "?full=true"} {
		s := newBases(t, true)
		id := s.hq.create("catalogs/Items", map[string]any{"title": "asl"})
		s.settle()
		s.hq.setItem(id, "bir")
		was := s.hq.srv.Store
		log := &changesStore{ChangeLog: was.(storage.ChangeLog), after: func() {
			if err := s.hq.srv.inTx(context.Background(), func(tx storage.Tx) error {
				return tx.Update(context.Background(), "catalog_items", id, map[string]any{"title": "ikki"}, -1)
			}); err != nil {
				t.Error(err)
			}
		}}
		s.hq.srv.Store = struct {
			storage.Engine
			storage.SettingsStore
			storage.SettingsLister
			storage.ChangeLog
		}{was, was.(storage.SettingsStore), was.(storage.SettingsLister), log}
		msg := s.hq.ok("GET", "exchange/Branches/nodes/B1/export"+full, nil)
		s.hq.srv.Store = was
		s.apply(downUp[0], msg)
		if got := s.b1.itemTitle(id); got != "ikki" {
			t.Fatalf("filial: %s", got)
		}
		s.b1.setItem(id, "filial")
		s.apply(downUp[0], s.export(downUp[0]))
		if got := s.b1.itemTitle(id); got != "filial" {
			t.Errorf("full=%s: filial tahriri bosildi: %s", full, got)
		}
		s.same(id, "filial")
		s.hq.wantMets()
	}
}

// Solişturilgandan keyin yozilgunça markazda yozuv özgardi: yangi tahrir bilan qayta soliştiriladi.
func TestExchange_EditWhileApplying(t *testing.T) {
	s := newBases(t, true)
	id := s.hq.create("catalogs/Items", map[string]any{"title": "asl"})
	doc := s.hq.doc("CashIn", "10", twoJan2, true)
	s.settle()
	s.b1.setItem(id, "filial")
	s.b1.setCash(doc, "11") // qabulda bekor qilinadi - tuzoq şu yerda
	s.hq.srv.editPause = func() {
		s.hq.srv.editPause = nil
		s.hq.setItem(id, "markaz")
	}
	s.apply(downUp[1], s.export(downUp[1]))
	if s.hq.srv.editPause != nil {
		t.Fatal("tuzoq işlamadi")
	}
	if got := s.hq.itemTitle(id); got != "markaz" {
		t.Errorf("markaz tahriri bosildi: %s", got)
	}
	s.same(id, "markaz")
	want := "Items: qoldi HQ, almaştirildi B1; title filial -> markaz"
	s.hq.wantMets(want)
	s.b1.wantMets(want)
	if got := s.b1.cashDoc(doc); got != "11.00/true/11.00" {
		t.Errorf("hujjat: %s", got)
	}
}

// Hujjat uçun ham şunday: ikkinçi hujjat birinçisi bekor qilinayotganda özgardi.
func TestExchange_DocumentEditWhileApplying(t *testing.T) {
	s := newBases(t, true)
	first, second := s.hq.doc("CashIn", "10", twoJan2, true), s.hq.doc("CashIn", "20", twoJan2, true)
	s.settle()
	s.b1.setCash(first, "11")
	s.b1.setCash(second, "21")
	s.hq.srv.editPause = func() {
		s.hq.srv.editPause = nil
		s.hq.setCash(second, "22")
	}
	s.apply(downUp[1], s.export(downUp[1]))
	if s.hq.srv.editPause != nil {
		t.Fatal("tuzoq işlamadi")
	}
	s.settle()
	for _, e := range []*repostEnv{s.hq, s.b1, s.b2} {
		e.want("CashIn", first, "posted=true amount=11.00")
		e.want("CashIn", second, "posted=true amount=22.00")
		e.is("qoldiq", e.cash(), "33.00")
	}
	want := "CashIn: qoldi HQ, almaştirildi B1; amount 21.00 -> 22.00"
	s.hq.wantMets(want)
	s.b1.wantMets(want)
}

// Körib çiqilib, röyxatdan tuşib ketgan yozuv takroriy fayl bilan qaytib kelmaydi.
func TestExchange_SeenMetNotRestored(t *testing.T) {
	s := newBases(t, true)
	id := s.hq.create("catalogs/Items", map[string]any{"title": "asl"})
	s.settle()
	s.hq.setItem(id, "markaz")
	s.b1.setItem(id, "filial")
	s.apply(downUp[1], s.export(downUp[1]))
	file := s.hq.ok("GET", "exchange/Branches/nodes/B1/export?full=true", nil)
	s.apply(downUp[0], file)
	_, ids := s.b1.mets()
	if len(ids) != 1 {
		t.Fatalf("filialdagi yozuv: %d", len(ids))
	}
	if err := s.b1.srv.inTx(t.Context(), func(tx storage.Tx) error {
		return storage.DropSetting(t.Context(), tx, metPrefix("Branches")+ids[0])
	}); err != nil {
		t.Fatal(err)
	}
	s.apply(downUp[0], file)
	s.b1.wantMets()
}

// Filial kelgan qoralamani ötkazdi, qayta ötkaziş yarmida töxtadi, öşa eski qoralama esa qayta keldi: hujjat navbatdan çiqmaydi.
func TestExchange_ResentDraftKeepsQueue(t *testing.T) {
	s := newBases(t, true)
	doc := s.hq.doc("CashIn", "10", twoJan2, false)
	s.settle()
	s.hq.ok("PUT", "documents/CashIn/"+doc, map[string]any{"header": map[string]any{"date": twoJan2, "amount": "11"}})
	s.apply(downUp[0], s.export(downUp[0]))
	s.b1.ok("POST", "documents/CashIn/"+doc+"/post", map[string]any{})
	s.b1.killed(map[string]any{"from": jan1, "all": true}, false)
	s.hq.create("catalogs/Items", map[string]any{"title": "boşqa"})
	s.apply(downUp[0], s.export(downUp[0])) // tasdiq qaytmagan: qoralama yana şu xabarda
	if n, _ := s.b1.status(); n != 1 {
		t.Errorf("navbat: %d ta", n)
	}
	if _, err := s.b1.srv.repostJob(t.Context()); err != nil {
		t.Error(err)
	}
	s.b1.want("CashIn", doc, "posted=true amount=11.00")
}

// Obyekt allaqaçon tasdiqlangan bölsa ham uçraşuv yozuvi narigi bazaga yetib boradi.
func TestExchange_MetDeliveredAfterObjectAck(t *testing.T) {
	s := newBases(t, true)
	id := s.hq.create("catalogs/Items", map[string]any{"title": "asl"})
	s.settle()
	s.b1.setItem(id, "bir")
	first := s.export(downUp[1])
	s.b1.setItem(id, "ikki")
	s.hq.setItem(id, "markaz")
	s.apply(downUp[0], s.export(downUp[0])) // filialda: ikki -> markaz
	s.apply(downUp[1], first)               // markazda: bir -> markaz
	if metCount(s.hq) != 1 || metCount(s.b1) != 1 {
		t.Fatalf("HQ %d, B1 %d", metCount(s.hq), metCount(s.b1))
	}
	if _, err := s.hq.srv.updateNode(t.Context(), "Branches", "B1", func(n *exNode) { n.ack(n.SentUpto, true) }); err != nil {
		t.Fatal(err)
	}
	s.same(id, "markaz")
	if a, b := metCount(s.hq), metCount(s.b1); a != 2 || b != 2 {
		t.Errorf("HQ %d, B1 %d - kutilgan 2 va 2", a, b)
	}
}

// Yengilgan tahrir bir marta hisoblanadi: markazning keyingi tahriri boşqa uçraşuv emas.
func TestExchange_SecondCenterEditIsNotConflict(t *testing.T) {
	s := newBases(t, true)
	id := s.hq.create("catalogs/Items", map[string]any{"title": "asl"})
	s.settle()
	s.b1.setItem(id, "filial")
	for _, v := range []string{"bir", "ikki"} {
		s.hq.setItem(id, v)
		s.apply(downUp[0], s.export(downUp[0]))
	}
	s.b1.wantMets("Items: qoldi HQ, almaştirildi B1; title filial -> bir")
	s.same(id, "ikki")
}

// Markaz belgisi almaşgani tahrir bölmasa ham yetib boradi, eski fayldagi belgi esa hisobga olinmaydi.
func TestExchange_CenterRoleChange(t *testing.T) {
	s := newBases(t, true)
	s.hq.create("catalogs/Items", map[string]any{"title": "asl"})
	s.settle()
	s.hq.ok("DELETE", "exchange/Branches/nodes/B2", nil) // bir tugunli bazadan belgini oliş mumkin
	center := func(e *repostEnv, on bool) {
		e.ok("PUT", "exchange/Branches/self", map[string]any{"code": e.node(), "center": on})
	}
	known := func(e *repostEnv) bool {
		n := e.ok("GET", "exchange", nil)["plans"].([]any)[0].(map[string]any)["nodes"].([]any)[0].(map[string]any)
		return n["center"] == true
	}
	if code, b := s.b1.call("PUT", "exchange/Branches/self", map[string]any{"code": "B1", "center": true}); code != http.StatusConflict || b["code"] != "exchange_two_centers" {
		t.Errorf("ikkinçi markaz: %d %v", code, b)
	}
	old := s.hq.ok("GET", "exchange/Branches/nodes/B1/export?full=true", nil)
	center(s.hq, false)
	s.apply(downUp[0], s.export(downUp[0]))
	if known(s.b1) {
		t.Error("belgi olingani yetib bormadi")
	}
	s.apply(downUp[0], old)
	if known(s.b1) {
		t.Error("eski fayl belgini qaytardi")
	}
	held := s.export(downUp[0])
	center(s.b1, true)
	center(s.hq, true)
	if code, b := s.hq.call("POST", "exchange/Branches/nodes/B1/import", s.export(downUp[1])); code != http.StatusConflict || b["code"] != "exchange_two_centers" {
		t.Errorf("ikki markaz: %d %v", code, b)
	}
	if code, _ := s.b1.call("POST", "exchange/Branches/nodes/HQ/import", s.export(downUp[0])); code != http.StatusConflict {
		t.Errorf("ikki markaz (filialda): %d", code)
	}
	if code, b := s.b1.call("POST", "exchange/Branches/nodes/HQ/import", held); code != http.StatusConflict {
		t.Errorf("belgisiz paytdagi fayl qabul qilindi: %d %v", code, b)
	}
}

// Eski platformadagi baza uçraşuvni sezmaydi: markaz bilan almaşmaydi, tahrir izsiz yöqolmaydi.
func TestExchange_CenterNeedsNewPlatform(t *testing.T) {
	s := newBases(t, true)
	s.hq.create("catalogs/Items", map[string]any{"title": "asl"})
	s.settle()
	if f := s.export(downUp[0])["format"]; f == "irmoq-exchange/1" {
		t.Errorf("markaz xabari eski format bilan: %v", f)
	}
	s.b1.create("catalogs/Items", map[string]any{"title": "eski"})
	msg := s.export(downUp[1])
	for _, o := range msg["objects"].([]any) {
		delete(o.(map[string]any), "seq")
	}
	if code, b := s.hq.call("POST", "exchange/Branches/nodes/B1/import", msg); code < 400 {
		t.Errorf("eski platforma xabari: %d %v", code, b)
	}
}

// Qabul raqami biz yuborganidan katta (baza eski nusxadan tiklangan): tahrir izsiz almaştirilmaydi.
func TestExchange_ReceivedOutOfRange(t *testing.T) {
	s := newBases(t, true)
	id := s.hq.create("catalogs/Items", map[string]any{"title": "asl"})
	s.settle()
	s.hq.setItem(id, "markaz")
	s.b1.setItem(id, "filial")
	msg := s.export(downUp[1])
	delete(msg, "after") // eski platforma xabari; yangisida bu baza tiklanganini bildiradi (TestExchange_Restored)
	msg["received"] = 1e6
	s.apply(downUp[1], msg)
	if got := s.hq.itemTitle(id); got != "markaz" || metCount(s.hq) != 1 {
		t.Errorf("markaz: %s, yozuvlar %d", got, metCount(s.hq))
	}
}

// Orada qayta ötkazilgan hujjat ham bitta uçraşuv, ikkala bazada bittadan yozuv.
func TestExchange_MetOnceAfterRepost(t *testing.T) {
	for _, e := range []int{0, 1} {
		s := newBases(t, true)
		doc := s.hq.doc("CashIn", "10", twoJan2, true)
		s.settle()
		s.hq.setCash(doc, "11")
		s.b1.setCash(doc, "12")
		a, b := s.export(downUp[0]), s.export(downUp[1])
		s.at(downUp[e][0]).ok("POST", "repost", map[string]any{"from": jan1, "all": true})
		s.apply(downUp[0], a)
		s.apply(downUp[1], b)
		s.settle()
		want := "CashIn: qoldi HQ, almaştirildi B1; amount 12.00 -> 11.00"
		s.hq.wantMets(want)
		s.b1.wantMets(want)
	}
}

// Ikkala bazada bir xil tahrir, bittasida hujjat navbatda: farq yöq - yozuv ham yöq.
func TestExchange_QueuedSameEdit(t *testing.T) {
	s := newBases(t, true)
	doc := s.hq.doc("CashIn", "10", twoJan2, true)
	s.settle()
	s.hq.setCash(doc, "12")
	s.b1.setCash(doc, "12")
	s.b1.killed(map[string]any{"from": jan1, "all": true}, false)
	s.settle()
	s.hq.wantMets()
	s.b1.wantMets()
	s.b1.want("CashIn", doc, "posted=true amount=12.00")
}

// Narigi bazadan kelgan yozuvlar şu bazaning öz yozuviga joy qoldirmay qöymaydi va buzuq yozuv sahifani buzmaydi.
func TestExchange_IncomingMets(t *testing.T) {
	s := newBases(t, true)
	id := s.hq.create("catalogs/Items", map[string]any{"title": "asl"})
	s.settle()
	add := func(msg map[string]any, n int) {
		var list []any
		for i := range n {
			list = append(list, map[string]any{"id": fmt.Sprintf("%032d", i), "kind": "catalog", "object": "Items", "object_id": id, "at": "2099-01-01T00:00:00Z",
				"kept": "B1", "lost": "HQ", "sections": []any{map[string]any{"name": "Rows"}}, "seq": i + 1})
		}
		msg["met"], msg["met_upto"] = list, n
	}
	s.b1.create("catalogs/Items", map[string]any{"title": "yangi"})
	msg := s.export(downUp[1])
	add(msg, exchangeMetLimit)
	s.apply(downUp[1], msg)
	s.hq.setItem(id, "markaz")
	s.b1.setItem(id, "filial")
	msg = s.export(downUp[1])
	add(msg, exchangeMetLimit)
	delete(msg, "met_upto")
	s.apply(downUp[1], msg)
	got, _ := s.hq.mets()
	if len(got) > exchangeMetLimit || !strings.Contains(strings.Join(got, "\n"), "title filial -> markaz") {
		t.Errorf("%d ta yozuv, öz yozuvi yöq", len(got))
	}
	plan := s.hq.ok("GET", "exchange", nil)["plans"].([]any)[0].(map[string]any)
	for _, m := range plan["met"].([]any) {
		for _, sec := range m.(map[string]any)["sections"].([]any) {
			sec := sec.(map[string]any)
			if sec["added"] == nil || sec["removed"] == nil || sec["changed"] == nil {
				t.Fatalf("jadval qismi: %v", sec)
			}
		}
	}
}

// Tugun öçirilib, öşa kod boşqa bazaga berilsa eski yozuvlar unga ketmaydi.
func TestExchange_MetsStayAfterNodeDelete(t *testing.T) {
	s := newBases(t, true)
	id := s.hq.create("catalogs/Items", map[string]any{"title": "asl"})
	s.settle()
	s.hq.setItem(id, "markaz")
	s.b1.setItem(id, "filial")
	s.apply(downUp[1], s.export(downUp[1]))
	if m, _ := s.export(downUp[0])["met"].([]any); len(m) != 1 {
		t.Fatalf("yuboriladigan yozuv: %d", len(m))
	}
	s.hq.ok("DELETE", "exchange/Branches/nodes/B1", nil)
	s.hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"title": "Yangi"})
	if m, _ := s.export(downUp[0])["met"].([]any); len(m) != 0 {
		t.Errorf("yangi bazaga eski yozuv ketdi: %v", m)
	}
	if metCount(s.hq) != 1 {
		t.Errorf("markazdagi röyxat: %d", metCount(s.hq))
	}
}

// Juda uzun matn yozuvni ham, xabarni ham şişirib yubormaydi.
func TestExchange_MetSizeLimit(t *testing.T) {
	long := func(c string) string { return strings.Repeat(c, 300<<10) }
	kept := exObject{Kind: "catalog", Object: "Items", ID: "x", Fields: map[string]any{"title": long("a")}}
	lost := exObject{Kind: "catalog", Object: "Items", ID: "x", Fields: map[string]any{"title": long("b")}}
	m, err := newBases(t, true).hq.srv.newMet(&exNode{Code: "B1"}, kept, lost, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := json.Marshal(m); len(b) > exchangeMetBytes || !m.Cut || len(m.Fields) != 1 {
		t.Errorf("%d bayt, cut=%v, maydonlar %d", len(b), m.Cut, len(m.Fields))
	}
}

// Tasodifiy yuriş: tahrirlar, keçikkan va töliq fayllar, uzilgan HTTP almaşuv, qayta ötkaziş. Oxirida bazalar bir xil, boşqa tahrir
// asosida almaştirilmagan har bir qiymat esa yo qolgan, yo uçraşgan tahrirlar röyxatida turibdi - markazda ham, öz bazasida ham.
func TestExchange_NoEditLostSilently(t *testing.T) {
	for seed := range int64(3) {
		if err := randomExchange(t, seed, 40); err != "" {
			t.Fatalf("urug' %d: %s", seed, err)
		}
	}
}

func randomExchange(t *testing.T, seed int64, steps int) string {
	rnd := rand.New(rand.NewSource(seed))
	s := newStar(t)
	id := s.hq.create("catalogs/Items", map[string]any{"title": "v0"})
	doc := s.hq.doc("CashIn", "1", twoJan2, true)
	s.settle()
	seen := map[string][]string{"v0": nil} // qiymat -> u yozilgan paytda körinib turgan (undan oldingi) qiymatlar
	author := map[string]string{}
	files := make([][]map[string]any, len(starDirs))
	var log []string
	for i := range steps {
		k := rnd.Intn(len(starDirs))
		d, op := starDirs[k], rnd.Intn(10)
		switch {
		case op < 3:
			e, v := s.at(d[0]), fmt.Sprintf("v%d", i+1)
			was := e.itemTitle(id)
			seen[v], author[v] = append(slices.Clone(seen[was]), was), d[0]
			e.setItem(id, v)
			log = append(log, d[0]+": "+was+" -> "+v)
		case op == 3:
			s.at(d[0]).setCash(doc, fmt.Sprint(i+2))
			log = append(log, d[0]+": hujjat")
		case op == 4:
			s.at(d[0]).ok("POST", "repost", map[string]any{"from": jan1, "all": true})
			log = append(log, d[0]+": qayta ötkaziş")
		case op < 7:
			full := []string{"", "?full=true"}[rnd.Intn(4)/3]
			files[k] = append(files[k], s.at(d[0]).ok("GET", "exchange/Branches/nodes/"+d[1]+"/export"+full, nil))
			log = append(log, fmt.Sprintf("fayl %v #%d %s", d, len(files[k])-1, full))
		case op < 9 && len(files[k]) > 0:
			j := rnd.Intn(len(files[k]))
			s.apply(d, files[k][j])
			log = append(log, fmt.Sprintf("qabul %v #%d", d, j))
		default:
			s.pushed(d)
			log = append(log, fmt.Sprintf("yuboriş %v", d))
		}
	}
	s.settle()
	s.settle()
	last := strings.Fields(s.each("maʼlumotnoma", func(e *repostEnv) string { return e.itemTitle(id) }))[0]
	s.each("hujjat", func(e *repostEnv) string { return e.cashDoc(doc) })
	replaced := map[string]bool{last: true}
	for _, list := range seen {
		for _, v := range list {
			replaced[v] = true
		}
	}
	for v := range seen {
		if replaced[v] {
			continue
		}
		for _, code := range []string{"HQ", author[v]} {
			got, _ := s.at(code).mets()
			if !strings.Contains(strings.Join(got, "\n"), "title "+v+" -> ") {
				return fmt.Sprintf("%s tahriri %s izsiz yöqoldi, %s da yozuv yöq (qolgani %s)\n%s\n%s", author[v], v, code, last, strings.Join(log, "\n"), strings.Join(got, "\n"))
			}
		}
	}
	if t.Failed() {
		return strings.Join(log, "\n")
	}
	return ""
}
