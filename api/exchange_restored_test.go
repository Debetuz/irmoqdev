package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Baza zaxira nusxadan tiklangandan keyingi almaşuv (global tahlil, M2). Avval orada almaşilgan hujjatlar tiklangan bazaga heç qaçon
// qaytmasdi, uning yangi hujjatlari esa narigi bazada "eski xabar" deb taşlanardi; ikkala tomonda ham "yuborilmagan: 0", xato yöq edi.

// backup - bazaning hozirgi nusxasi; qaytgan funksiya bazani şu nusxadan "tiklaydi" (server qayta işga tuşgandek).
func (e *repostEnv) backup() (restore func()) {
	e.t.Helper()
	file := filepath.Join(testutil.TempDir(e.t), "zaxira.db")
	if _, err := e.srv.Store.(*sqlite.Engine).DB().ExecContext(context.Background(), "VACUUM INTO ?", file); err != nil {
		e.t.Fatal(err)
	}
	return func() {
		e.t.Helper()
		eng, err := sqlite.Open(file)
		if err != nil {
			e.t.Fatal(err)
		}
		e.t.Cleanup(func() { _ = eng.Close() })
		if err := eng.ConfigureTotals(e.srv.reg()); err != nil {
			e.t.Fatal(err)
		}
		e.srv = NewServer(e.srv.reg(), eng)
		e.ts.Config.Handler = e.srv.Routes()
	}
}

func (e *repostEnv) has(path string) bool {
	e.t.Helper()
	code, _ := e.call("GET", path, nil)
	return code == 200
}

func TestExchange_Restored(t *testing.T) {
	for _, center := range []bool{false, true} {
		for _, lost := range []string{"B1", "HQ"} {
			for day := range 4 { // tiklanganidan keyin şunça yangi yozuv: eski raqamlarga yetmaydi, teng keladi, oşib ketadi
				t.Run(fmt.Sprintf("markaz=%v/%s/%d", center, lost, day), func(t *testing.T) {
					s := newBases(t, center)
					it := s.hq.create("catalogs/Items", map[string]any{"title": "asl"})
					s.settle()
					me, peer := s.at(lost), s.hq
					if lost == "HQ" {
						peer = s.b1
					}
					restore := me.backup()
					// Kun davomida ikkala tomonda iş va almaşuv.
					fromPeer := peer.doc("CashIn", "1000", twoJan2, true)
					peer.setItem(it, "kunduzi")
					mine := me.doc("CashIn", "500", twoJan2, true)
					s.settle()
					restore()
					var news []string
					for i := range day {
						news = append(news, me.create("catalogs/Items", map[string]any{"title": fmt.Sprint("yangi ", i)}))
					}
					after := peer.create("catalogs/Items", map[string]any{"title": "keyin"})
					for range 3 {
						for _, d := range s.dirs() {
							s.apply(d, s.export(d))
						}
					}
					s.settle()
					for _, e := range []*repostEnv{me, peer} {
						for what, p := range map[string]string{"narigi hujjat": "documents/CashIn/" + fromPeer, "yöqolgan öz hujjati": "documents/CashIn/" + mine, "keyingi tovar": "catalogs/Items/" + after} {
							if !e.has(p) {
								t.Errorf("%s: tiklangan=%v bazada yöq", what, e == me)
							}
						}
						for i, id := range news {
							if !e.has("catalogs/Items/" + id) {
								t.Errorf("%d-yangi tovar: tiklangan=%v bazada yöq", i, e == me)
							}
						}
					}
					// Tiklangan bazadagi eski qiymat narigisining yangisini bosmaydi.
					if got := s.each("tovar", func(e *repostEnv) string { return e.itemTitle(it) }); got[:8] != "kunduzi " {
						t.Errorf("tovar nomi: %s", got)
					}
					s.each("kassa", (*repostEnv).cash)
					// Keyingi oddiy almaşuv avvalgidek, töliq xabarsiz.
					me.setItem(it, "ertaga")
					s.settle()
					if got := peer.itemTitle(it); got != "ertaga" {
						t.Errorf("keyingi tahrir: %s", got)
					}
					for _, d := range s.dirs() {
						if s.export(d)["full"] == true {
							t.Errorf("%v: töliq xabar takrorlanmoqda", d)
						}
					}
				})
			}
		}
	}
}

// heal - bazalar bir neça marta almaşadi, keyin tinadi.
func (s starBases) heal() {
	s.hq.t.Helper()
	for range 3 {
		for _, d := range s.dirs() {
			s.apply(d, s.export(d))
		}
	}
	s.settle()
}

// Yangi raqamlar eskisiga aynan teng keldi va narigi baza orada heç narsa yubormagan: xabarlardan bilib bölmaydi, `-restore` belgisi aytadi.
func TestExchange_RestoredMark(t *testing.T) {
	s := newBases(t, false)
	s.b1.create("catalogs/Items", map[string]any{"title": "asl"})
	s.settle()
	restore := s.b1.backup()
	lost := s.b1.create("catalogs/Items", map[string]any{"title": "yöqolgan"})
	s.settle()
	restore()
	if err := s.b1.srv.Store.(storage.SettingsStore).SetSetting(t.Context(), storage.SettingRestored, "2027-01-01T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	fresh := s.b1.create("catalogs/Items", map[string]any{"title": "yangi"})
	s.heal()
	for _, e := range []*repostEnv{s.hq, s.b1} {
		if !e.has("catalogs/Items/"+lost) || !e.has("catalogs/Items/"+fresh) {
			t.Errorf("filial=%v: yöqolgan %v, yangi %v", e == s.b1, e.has("catalogs/Items/"+lost), e.has("catalogs/Items/"+fresh))
		}
	}
	if v, _, err := s.b1.srv.Store.(storage.SettingsStore).Setting(t.Context(), storage.SettingRestored); v != "" || err != nil {
		t.Errorf("belgi qoldi: %q %v", v, err)
	}
}

// Ikkala baza ham eski nusxadan: bir-birini kutib qolmaydi.
func TestExchange_RestoredBoth(t *testing.T) {
	for _, center := range []bool{false, true} {
		t.Run(fmt.Sprintf("markaz=%v", center), func(t *testing.T) {
			s := newBases(t, center)
			s.hq.create("catalogs/Items", map[string]any{"title": "asl"})
			s.settle()
			r1, r2 := s.hq.backup(), s.b1.backup()
			for range 2 {
				s.hq.doc("CashIn", "1000", twoJan2, true)
				s.b1.doc("CashIn", "500", twoJan2, true)
				s.settle()
			}
			r1()
			r2()
			a, b := s.hq.doc("CashIn", "7", twoJan2, true), s.b1.doc("CashIn", "8", twoJan2, true)
			s.heal()
			for _, e := range []*repostEnv{s.hq, s.b1} {
				e.want("CashIn", a, "posted=true amount=7.00")
				e.want("CashIn", b, "posted=true amount=8.00")
			}
			want := "15.00 15.00"
			if center { // ikkinçi filial tiklanmagan: yöqolgan hujjatlar undan qaytadi
				want = "3015.00 3015.00 3015.00"
			}
			if got := s.each("kassa", (*repostEnv).cash); got != want {
				t.Errorf("kassa: %s, kutilgan %s", got, want)
			}
		})
	}
}

// Tiklaşdan oldin tuzilib, faylda qolgan xabar keyin keladi: yangi mazmunni eskisi bilan almaştirmaydi.
func TestExchange_RestoredOldFile(t *testing.T) {
	s := newBases(t, false)
	it := s.b1.create("catalogs/Items", map[string]any{"title": "asl"})
	s.settle()
	restore := s.b1.backup()
	s.hq.doc("CashIn", "1000", twoJan2, true)
	s.settle()
	for i := range 3 {
		s.b1.setItem(it, fmt.Sprint("eski ", i))
	}
	file := s.export([2]string{"B1", "HQ"})
	restore()
	s.heal()
	s.hq.setItem(it, "yangi")
	s.settle()
	s.apply([2]string{"B1", "HQ"}, file)
	s.settle()
	if got := s.each("tovar", func(e *repostEnv) string { return e.itemTitle(it) }); got != "yangi yangi" {
		t.Errorf("tovar: %s", got)
	}
}

// Tiklangandan keyin şu yerda tahrirlangan, narigi bazada esa orada özgargan yozuv: qaysi biri qolsa ham ikkinçisi izsiz yöqolmaydi.
func TestExchange_RestoredBothEdited(t *testing.T) {
	for _, center := range []bool{false, true} {
		s := newBases(t, center)
		it := s.hq.create("catalogs/Items", map[string]any{"title": "asl"})
		s.settle()
		restore := s.b1.backup()
		s.hq.setItem(it, "kunduzi")
		s.settle()
		restore()
		s.b1.setItem(it, "tiklangandan keyin")
		s.heal()
		got := s.each("tovar", func(e *repostEnv) string { return e.itemTitle(it) })
		if metCount(s.hq) != 1 || metCount(s.b1) != 1 {
			t.Errorf("markaz=%v: %s, uçraşuv yozuvlari %d va %d", center, got, metCount(s.hq), metCount(s.b1))
		}
	}
}

// Markaz tiklandi: ikkala filialning hujjatlari ham markazga qaytadi va bir-biriga yetadi.
func TestExchange_RestoredCenter(t *testing.T) {
	s := newStar(t)
	it := s.hq.create("catalogs/Items", map[string]any{"title": "asl"})
	s.settle()
	restore := s.hq.backup()
	docs := []string{s.b1.doc("CashIn", "100", twoJan2, true), s.b2.doc("CashIn", "20", twoJan2, true), s.hq.doc("CashIn", "3", twoJan2, true)}
	s.b2.setItem(it, "kunduzi")
	s.settle()
	restore()
	docs = append(docs, s.hq.doc("CashIn", "4", twoJan2, true), s.b1.doc("CashIn", "500", twoJan2, true))
	s.heal()
	for _, d := range docs {
		s.each("hujjat "+d, func(e *repostEnv) string { return fmt.Sprint(e.has("documents/CashIn/" + d)) })
	}
	if got := s.each("kassa", (*repostEnv).cash); got != "627.00 627.00 627.00" {
		t.Errorf("kassa: %s", got)
	}
	if got := s.each("tovar", func(e *repostEnv) string { return e.itemTitle(it) }); got != "kunduzi kunduzi kunduzi" {
		t.Errorf("tovar: %s", got)
	}
}

// HTTP orqali: bitta «Sinxronlaş» yetarli, uni qaysi tomon bosmasin.
func TestExchange_RestoredSync(t *testing.T) {
	shortExchangeTimeout(t)
	for _, by := range []string{"B1", "HQ"} {
		t.Run(by, func(t *testing.T) {
			s := newBases(t, false)
			s.hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": s.b1.ts.URL})
			s.b1.ok("PUT", "exchange/Branches/nodes/HQ", map[string]any{"url": s.hq.ts.URL})
			s.hq.create("catalogs/Items", map[string]any{"title": "asl"})
			s.settle()
			restore := s.b1.backup()
			day := s.hq.doc("CashIn", "1000", twoJan2, true)
			s.b1.doc("CashIn", "500", twoJan2, true)
			s.settle()
			restore()
			s.b1.create("catalogs/Items", map[string]any{"title": "yangi"})
			mine := s.b1.doc("CashIn", "7", twoJan2, true)
			other := map[string]string{"B1": "HQ", "HQ": "B1"}[by]
			if r := s.at(by).ok("POST", "exchange/Branches/nodes/"+other+"/sync", map[string]any{}); r["busy"] != nil {
				t.Fatalf("band: %v", r)
			}
			for _, e := range []*repostEnv{s.hq, s.b1} {
				e.want("CashIn", day, "posted=true amount=1000.00")
				e.want("CashIn", mine, "posted=true amount=7.00")
			}
			if got := s.each("kassa", (*repostEnv).cash); got != "1507.00 1507.00" {
				t.Errorf("kassa: %s", got)
			}
			s.settle()
		})
	}
}

// Narigi bazada eski platforma: u yangi jurnal davrini bilmaydi, yangi yozuvlarni «eski xabar» deb taşlab, tasdiqlangan derdi. Jimgina
// yöqotiş örniga xato aytiladi; platforma yangilangaç almaşuv özi tiklanadi.
func TestExchange_RestoredOldPeer(t *testing.T) {
	s := newBases(t, false)
	s.hq.create("catalogs/Items", map[string]any{"title": "asl"})
	s.settle()
	restore := s.b1.backup()
	day := s.hq.doc("CashIn", "1000", twoJan2, true)
	s.settle()
	down := [2]string{"HQ", "B1"}
	restore()
	s.apply(down, s.export(down)) // tiklangani bilindi
	msg := s.hq.ok("GET", "exchange/Branches/nodes/B1/export?full=true", nil)
	for _, k := range []string{"after", "log", "peer_log", "restored"} {
		delete(msg, k)
	}
	if code, m := s.b1.call("POST", "exchange/Branches/nodes/HQ/import", msg); code != 409 || m["code"] != "exchange_config" {
		t.Errorf("eski platforma xabari: %d %v", code, m)
	}
	s.heal()
	s.b1.want("CashIn", day, "posted=true amount=1000.00")
}

// Tiklaşdan oldin tuzilib faylda qolgan TÖLIQ xabar tiklaşni tugatmaydi: undagi mazmun eski, keyingi tahrir esa uçraşuvsiz ötib ketardi.
func TestExchange_RestoredOldFullFile(t *testing.T) {
	s := newBases(t, true)
	it := s.hq.create("catalogs/Items", map[string]any{"title": "asl"})
	s.settle()
	file := s.hq.ok("GET", "exchange/Branches/nodes/B1/export?full=true", nil)
	restore := s.b1.backup()
	s.hq.setItem(it, "markaz")
	s.settle()
	down := [2]string{"HQ", "B1"}
	restore()
	s.apply(down, s.export(down))
	s.apply(down, file)
	if m := s.export([2]string{"B1", "HQ"}); m["restored"] != true {
		t.Errorf("eski töliq fayl tiklaşni tugatdi: %v", m)
	}
	s.b1.setItem(it, "filial")
	s.heal()
	if got := s.each("tovar", func(e *repostEnv) string { return e.itemTitle(it) }); got != "markaz markaz markaz" || metCount(s.hq) != 1 {
		t.Errorf("tovar: %s, uçraşuvlar %d", got, metCount(s.hq))
	}
}

// Ikkinçi marta tiklangan, soat esa orqaga ketgan: davr narigi baza biladiganidan keyingi böladi.
func TestExchange_RestoredClockBack(t *testing.T) {
	s := newBases(t, false)
	s.hq.create("catalogs/Items", map[string]any{"title": "asl"})
	s.settle()
	restore := s.b1.backup()
	day := s.hq.doc("CashIn", "1000", twoJan2, true)
	s.settle()
	restore()
	if _, err := s.hq.srv.updateNode(t.Context(), "Branches", "B1", func(n *exNode) { n.PeerLog = time.Now().Add(time.Hour).UnixMicro() }); err != nil {
		t.Fatal(err)
	}
	if _, err := s.b1.srv.updateNode(t.Context(), "Branches", "HQ", func(n *exNode) { n.restored(0) }); err != nil {
		t.Fatal(err)
	}
	s.heal()
	s.b1.want("CashIn", day, "posted=true amount=1000.00")
}

// Körib çiqilmagan uçraşuv yozuvi nusxada yöq edi: töliq almaşuvda qaytadi.
func TestExchange_RestoredMets(t *testing.T) {
	s := newBases(t, true)
	it := s.hq.create("catalogs/Items", map[string]any{"title": "asl"})
	s.settle()
	restore := s.b1.backup()
	s.hq.setItem(it, "markaz")
	s.b1.setItem(it, "filial")
	s.apply([2]string{"B1", "HQ"}, s.export([2]string{"B1", "HQ"})) // markaz sezdi
	s.settle()
	restore()
	s.heal()
	if metCount(s.hq) != 1 || metCount(s.b1) != 1 {
		t.Errorf("uçraşuv yozuvlari: markaz %d, filial %d", metCount(s.hq), metCount(s.b1))
	}
}

// Xabar solişturilgandan keyin boşqa server narigi bazaning yangi davrini yozdi: eski davr xabari saqlanmaydi.
func TestExchange_RestoredMeanwhile(t *testing.T) {
	s := newBases(t, false)
	it := s.b1.create("catalogs/Items", map[string]any{"title": "asl"})
	s.settle()
	s.b1.setItem(it, "eski davr")
	raw, err := json.Marshal(s.export([2]string{"B1", "HQ"}))
	if err != nil {
		t.Fatal(err)
	}
	var msg exMessage
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&msg); err != nil {
		t.Fatal(err)
	}
	ctx, srv := t.Context(), s.hq.srv
	plan, _ := srv.exchangePlan("Branches")
	self, _ := srv.exchangeSelf(ctx, "Branches")
	node, err := srv.exchangeNode(ctx, "Branches", "B1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := srv.updateNode(ctx, "Branches", "B1", func(n *exNode) { n.PeerLog = 1 }); err != nil {
		t.Fatal(err)
	}
	res := &exResult{PostErrors: []map[string]any{}, Errors: []map[string]any{}}
	if err := srv.exchangeApplyObjects(ctx, "", plan, self, node, &msg, res); !errors.Is(err, storage.ErrStaleState) || s.hq.itemTitle(it) != "asl" {
		t.Errorf("eski davr xabari: %v, tovar %s", err, s.hq.itemTitle(it))
	}
}

// Nusxa tugun sozlangan, lekin hali almaşilmagan paytda olingan: eski qiymat narigi bazadagi yangisini bosmaydi.
func TestExchange_RestoredBeforeFirst(t *testing.T) {
	s := newBases(t, false)
	it := s.b1.create("catalogs/Items", map[string]any{"title": "asl"})
	restore := s.b1.backup()
	s.apply([2]string{"B1", "HQ"}, s.export([2]string{"B1", "HQ"}))
	s.hq.setItem(it, "markazda yangi")
	restore()
	if err := s.b1.srv.Store.(storage.SettingsStore).SetSetting(t.Context(), storage.SettingRestored, "x"); err != nil {
		t.Fatal(err)
	}
	s.b1.create("catalogs/Items", map[string]any{"title": "keyin"})
	s.b1.create("catalogs/Items", map[string]any{"title": "yana"})
	s.apply([2]string{"B1", "HQ"}, s.export([2]string{"B1", "HQ"}))
	if got := s.hq.itemTitle(it); got != "markazda yangi" {
		t.Errorf("markazdagi qiymat bosildi: %s", got)
	}
	s.heal()
	if got := s.each("tovar", func(e *repostEnv) string { return e.itemTitle(it) }); got != "markazda yangi markazda yangi" {
		t.Errorf("tovar: %s", got)
	}
}

// Platforma yangilanmasidan oldin tuzilgan fayl narigi baza yangi davrga ötgaç keldi: unda davr yöq, lekin u eski.
func TestExchange_RestoredLegacyFile(t *testing.T) {
	s := newBases(t, false)
	it := s.b1.create("catalogs/Items", map[string]any{"title": "asl"})
	s.settle()
	restore := s.b1.backup()
	s.hq.doc("CashIn", "1000", twoJan2, true)
	s.settle()
	for i := range 5 {
		s.b1.setItem(it, fmt.Sprint("eski ", i))
	}
	file := s.export([2]string{"B1", "HQ"})
	for _, k := range []string{"after", "log", "peer_log"} {
		delete(file, k)
	}
	restore()
	s.heal()
	if code, m := s.hq.call("POST", "exchange/Branches/nodes/B1/import", file); code != 409 || s.hq.itemTitle(it) != "asl" {
		t.Errorf("eski fayl: %d %v, tovar %s", code, m, s.hq.itemTitle(it))
	}
}

// Tugun holatining özi: eskirgan xabar va poyga hollari.
func TestExchange_RestoredMeet(t *testing.T) {
	zero := int64(0)
	// Narigi bazaning oldingi tiklanişidan qolgan "restored" xabari: u bizning yangi davrimizni bilmaydi, kutişni tugatmaydi.
	n := &exNode{Log: 5, PeerLog: 3, Restored: true}
	n.meet(exPeer{After: &zero, Log: 3, PeerLog: 0, Restored: true}, 0, true, true)
	if !n.Restored {
		t.Error("eski xabar kutişni tugatdi")
	}
	if n.meet(exPeer{After: &zero, Log: 3, PeerLog: 5, Restored: true}, 0, true, true); n.Restored || !n.FullPending {
		t.Error("ikkala baza tiklangan: birinçisi kutmasligi kerak")
	}
	// Yangi davr uçraşuv yozuvlari raqamini ham yangilaydi: tiklangan baza soati orqada bölsa, yangi yozuvi "olingan" deb taşlanardi.
	n = &exNode{MetReceived: 100, MetAcked: 100}
	if n.meet(exPeer{After: &zero, Log: 7}, 0, true, false); n.MetReceived != 0 || n.MetAcked != 0 {
		t.Errorf("uçraşuv raqamlari: %d %d", n.MetReceived, n.MetAcked)
	}
	// Ikki marta bitta nusxadan, soat nusxadagi davrdan orqada: davrlar baribir har xil.
	future := time.Now().Add(time.Hour).UnixMicro()
	x, y := &exNode{Log: future}, &exNode{Log: future}
	x.restored(0)
	y.restored(0)
	if x.Log == y.Log || x.Log <= future || y.Log <= future {
		t.Errorf("davrlar: %d %d, nusxada %d", x.Log, y.Log, future)
	}
	for _, c := range [][2]string{{"a", "B"}, {"HQ", "b1"}, {"b", "B1"}} { // kod yozilişi ikki bazada har xil bölsa ham birinçisi bitta
		if sendsFirst(c[0], strings.ToUpper(c[1])) == sendsFirst(c[1], strings.ToUpper(c[0])) {
			t.Errorf("%v: birinçi yuboruvçi bitta emas", c)
		}
	}
	// Tasdiq tekşirilgandan keyin boşqa server narigi baza tiklanganini yozdi: eski tasdiq töliq yuborişni bekor qilmaydi.
	now := time.Now()
	checked := &exNode{SentUpto: 9, AckedUpto: 9, FullUpto: 2, LastExport: &now}
	fresh := *checked
	fresh.PeerLog, fresh.FullPending = 7, true
	if fresh.ackSince(checked, 9, true, 0); !fresh.FullPending {
		t.Error("eski tasdiq töliq yuborişni bekor qildi")
	}
	same := *checked
	same.FullPending = true
	if same.ackSince(checked, 9, true, 0); same.FullPending {
		t.Error("öz davridagi tasdiq qabul qilinmadi")
	}
}

// numberedCashIn - CashIn hujjatiga raqamlaş qöşadi.
func numberedCashIn(period string) func(fstest.MapFS) {
	return func(fs fstest.MapFS) {
		for name, f := range fs {
			if strings.Contains(string(f.Data), "name: CashIn\n") {
				fs[name] = &fstest.MapFile{Data: []byte(strings.Replace(string(f.Data), "name: CashIn\n", "name: CashIn\nnumbering: {prefix: \"K-\", base_prefix: true, period: "+period+"}\n", 1))}
			}
		}
	}
}

// Hisoblagiç ham nusxadagi raqamga qaytadi, hujjatlar esa öz raqami bilan qaytib keladi: keyingi hujjat band raqam olmaydi. Tiklangandan keyin
// şu raqam bilan yozib ulgurilgan hujjat almaşuvni töxtatmaydi: unga keyingi böş raqam beriladi, narigi baza biladigan hujjatniki qoladi.
func TestExchange_RestoredNumbers(t *testing.T) {
	for _, period := range []string{"none", "year", "month"} {
		t.Run(period, func(t *testing.T) {
			s := newBases(t, false, numberedCashIn(period))
			for code, e := range map[string]*repostEnv{"HQ": s.hq, "B1": s.b1} {
				e.ok("PUT", "exchange/base-prefix", map[string]any{"prefix": code})
			}
			number := func(e *repostEnv, id string) string { return fmt.Sprint(e.get("CashIn", id)["number"]) }
			s.b1.doc("CashIn", "1", twoJan2, true)
			s.settle()
			restore := s.b1.backup()
			lost := []string{s.b1.doc("CashIn", "2", twoJan2, true), s.b1.doc("CashIn", "3", twoJan2, true)}
			s.settle()
			nums := []string{number(s.hq, lost[0]), number(s.hq, lost[1])}
			restore()
			mine := s.b1.doc("CashIn", "50", twoJan2, true) // yöqolgan birinçisining raqamini oladi
			if got := number(s.b1, mine); got != nums[0] {
				t.Fatalf("test şarti: %s, kutilgan %s", got, nums[0])
			}
			s.heal()
			next := s.b1.doc("CashIn", "60", twoJan2, true)
			s.settle()
			seen := map[string]bool{}
			for i, id := range append(lost, mine, next) {
				a, b := number(s.hq, id), number(s.b1, id)
				if a != b || seen[a] || i < 2 && a != nums[i] {
					t.Errorf("%d-hujjat raqami: markaz %s, filial %s, avval %v", i, a, b, nums)
				}
				seen[a] = true
			}
			if got := s.each("kassa", (*repostEnv).cash); got != "116.00 116.00" {
				t.Errorf("kassa: %s", got)
			}
			_, ev := rbacCallList(t, s.b1.ts.URL+"/api/v1/history/document/CashIn/"+mine, "")
			if b, _ := json.Marshal(ev); !strings.Contains(string(b), `"renumbered"`) {
				t.Errorf("raqam almaşgani tarixda yöq: %s", b)
			}
		})
	}
}

// Töliq fayl tiklaşdan oldin tuzilgan, lekin tiklaş tugagandan keyin keldi: tasdiqlangan mahalliy tahrirni bosmaydi.
func TestExchange_RestoredFullFileLater(t *testing.T) {
	s := newBases(t, false)
	it := s.hq.create("catalogs/Items", map[string]any{"title": "asl"})
	s.settle()
	restore := s.b1.backup()
	s.b1.create("catalogs/Items", map[string]any{"title": "kunduzi"})
	s.settle()
	file := s.hq.ok("GET", "exchange/Branches/nodes/B1/export?full=true", nil)
	restore()
	if err := s.b1.srv.Store.(storage.SettingsStore).SetSetting(t.Context(), storage.SettingRestored, "x"); err != nil {
		t.Fatal(err)
	}
	s.heal()
	s.b1.setItem(it, "filial yangi")
	s.apply([2]string{"B1", "HQ"}, s.export([2]string{"B1", "HQ"}))
	n, err := s.hq.srv.exchangeNode(t.Context(), "Branches", "B1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.b1.srv.updateNode(t.Context(), "Branches", "HQ", func(x *exNode) { x.SentUpto, x.AckedUpto = n.ReceivedUpto, n.ReceivedUpto }); err != nil {
		t.Fatal(err)
	}
	s.apply([2]string{"HQ", "B1"}, file)
	if got := s.b1.itemTitle(it); got != "filial yangi" {
		t.Errorf("eski töliq fayl yangi tahrirni bosdi: %s", got)
	}
}

// mark - `-restore` qöyadigan belgi.
func (e *repostEnv) mark() {
	e.t.Helper()
	if err := e.srv.Store.(storage.SettingsStore).SetSetting(e.t.Context(), storage.SettingRestored, "2027-01-02T00:00:00Z"); err != nil {
		e.t.Fatal(err)
	}
}

// Ikkala baza ham tiklandi, nusxalari har xil vaqtniki: birinçi yuboruvçiniki eskiroq bölsa u narigisida saqlanib qolgan yangi mazmunni
// almaştirmaydi. Tiklangandan keyin tahrirlangan bölsa ikkinçi mazmun uçraşuv yozuvida qoladi. Fayl `-restore` siz köçirilgan va oxirgi
// tahrirga tasdiq kelmagan bölsa tiklangani raqamlardan bilinmaydi: bazalar baribir bir xil bölib qoladi, almaştirilgani esa yozuvda.
func TestExchange_RestoredBothOlder(t *testing.T) {
	for _, center := range []bool{false, true} {
		for _, older := range []string{"B1", "HQ"} {
			for _, editor := range []string{"B1", "HQ"} {
				for _, acked := range []bool{true, false} { // tahrir olingani tasdiqlanganmi
					for _, marked := range []bool{true, false} { // eskiroq nusxa `-restore` bilan tiklanganmi yoki fayl köçirilganmi
						for _, after := range []bool{false, true} {
							t.Run(fmt.Sprintf("markaz=%v/eski=%s/tahrir=%s/tasdiq=%v/belgi=%v/keyin=%v", center, older, editor, acked, marked, after), func(t *testing.T) {
								t.Parallel()
								s := newBases(t, center)
								it := s.hq.create("catalogs/Items", map[string]any{"title": "asl"})
								s.hq.create("catalogs/Items", map[string]any{"title": "boşqa"})
								s.settle()
								old, peer := s.at(older), "HQ"
								if older == "HQ" {
									peer = "B1"
								}
								fresh := s.at(peer)
								r1 := old.backup()
								s.at(editor).setItem(it, "yangi")
								if acked {
									s.settle()
								} else {
									d := [2]string{editor, "HQ"}
									if editor == "HQ" {
										d[1] = "B1"
									}
									s.apply(d, s.export(d))
								}
								r2 := fresh.backup()
								r1()
								r2()
								if fresh.mark(); marked {
									old.mark()
								}
								if after {
									old.setItem(it, "tiklangandan keyin")
								}
								s.heal()
								got := s.each("tovar", func(e *repostEnv) string { return e.itemTitle(it) })
								kept, noted := strings.HasPrefix(got, "yangi yangi"), metCount(s.hq) > 0 && metCount(s.b1) > 0
								known := marked || acked
								if !after && known && (!kept || metCount(s.b1) > 0) {
									t.Errorf("eski nusxa yangi mazmunni almaştirdi yoki ortiqça yozuv: %s, %d va %d", got, metCount(s.hq), metCount(s.b1))
								}
								// Yangi tahrir yöqolganining raqamini aynan qayta olsa buni belgisiz bilib bölmaydi.
								if blind := !known && editor == older; !blind && !noted && (after || !kept) {
									t.Errorf("izsiz almaştirildi: %s, uçraşuv yozuvlari %d va %d", got, metCount(s.hq), metCount(s.b1))
								}
							})
						}
					}
				}
			}
		}
	}
}

// Ikkinçi tiklaş nusxasi birinçisidan keyingi qayta raqamlaşdan oldin olingan: band raqamning egasi şu xabarda boşqa raqam bilan
// kelyapti. Avval takrorlangan raqam xatosi almaşuvni har safar töxtatardi.
func TestExchange_RestoredNumbersTwice(t *testing.T) {
	s := newBases(t, false, numberedCashIn("none"))
	for code, e := range map[string]*repostEnv{"HQ": s.hq, "B1": s.b1} {
		e.ok("PUT", "exchange/base-prefix", map[string]any{"prefix": code})
	}
	number := func(e *repostEnv, id string) string { return fmt.Sprint(e.get("CashIn", id)["number"]) }
	s.b1.doc("CashIn", "1", twoJan2, true)
	s.settle()
	restore := s.b1.backup()
	lost := s.b1.doc("CashIn", "2", twoJan2, true)
	s.settle()
	restore()
	s.b1.mark()
	mine := s.b1.doc("CashIn", "50", twoJan2, true)
	if number(s.b1, mine) != number(s.hq, lost) {
		t.Fatalf("test şarti: %s va %s", number(s.b1, mine), number(s.hq, lost))
	}
	again := s.b1.backup()
	s.heal()
	want := []string{number(s.hq, lost), number(s.hq, mine)}
	if want[0] == want[1] {
		t.Fatalf("test şarti: %v", want)
	}
	again()
	s.b1.mark()
	s.heal()
	for i, id := range []string{lost, mine} {
		if a, b := number(s.hq, id), number(s.b1, id); a != want[i] || b != want[i] {
			t.Errorf("%d-hujjat raqami: markaz %s, filial %s, kutilgan %s", i, a, b, want[i])
		}
		s.b1.want("CashIn", id, "posted=true amount="+[]string{"2.00", "50.00"}[i])
	}
	if got := s.each("kassa", (*repostEnv).cash); got != "53.00 53.00" {
		t.Errorf("kassa: %s", got)
	}
}
