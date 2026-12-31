package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// mets - bazaning körib çiqilmagan uçraşgan tahrirlari: "Items: qoldi HQ, almaştirildi B1; title B1 -> HQ".
func (e *repostEnv) mets() (out []string, ids []string) {
	e.t.Helper()
	plan := e.ok("GET", "exchange", nil)["plans"].([]any)[0].(map[string]any)
	for _, x := range plan["met"].([]any) {
		m := x.(map[string]any)
		var diff []string
		for _, f := range m["fields"].([]any) {
			f := f.(map[string]any)
			diff = append(diff, fmt.Sprintf("%v %v -> %v", f["name"], f["old"], f["new"]))
		}
		out = append(out, fmt.Sprintf("%v: qoldi %v, almaştirildi %v; %s", m["object"], m["kept"], m["lost"], strings.Join(diff, ", ")))
		ids = append(ids, m["id"].(string))
	}
	return out, ids
}

func (e *repostEnv) wantMets(want ...string) {
	e.t.Helper()
	got, _ := e.mets()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		e.t.Errorf("%s: uçraşgan tahrirlar:\n%s\nkutilgan:\n%s", e.node(), strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Yetib borgan mazmun ikkinçi marta kelsa (tasdiq yölda, orada boşqa obyekt özgargan yoki kimdir «Töliq yuboriş»ni bosgan), filialning
// keyingi tahririni bosib ketmaydi: markaz obyektni qayta özgartirmagan.
func TestExchange_ResentKeepsNewerEdit(t *testing.T) {
	for mode := range 4 {
		full, center := []string{"", "?full=true"}[mode%2], mode > 1
		t.Run(fmt.Sprintf("markaz=%v export%s", center, full), func(t *testing.T) {
			s := newBases(t, center)
			id := s.hq.create("catalogs/Items", map[string]any{"title": "asl"})
			doc := s.hq.doc("CashIn", "10", twoJan2, true)
			s.settle()
			down := [2]string{"HQ", "B1"}
			s.hq.setItem(id, "markaz")
			s.hq.setCash(doc, "11")
			s.apply(down, s.export(down)) // tasdiği hali qaytmagan
			s.b1.setItem(id, "filial")
			s.b1.setCash(doc, "12")
			s.hq.create("catalogs/Items", map[string]any{"title": "boşqa"})
			s.apply(down, s.hq.ok("GET", "exchange/Branches/nodes/B1/export"+full, nil))
			if got := s.b1.itemTitle(id); got != "filial" {
				t.Errorf("filial tahriri yöqoldi: %s", got)
			}
			s.settle()
			if got := s.each("maʼlumotnoma", func(e *repostEnv) string { return e.itemTitle(id) }); !strings.HasPrefix(got, "filial ") {
				t.Errorf("maʼlumotnoma: %s", got)
			}
			if got := s.each("hujjat", func(e *repostEnv) string { return e.cashDoc(doc) }); !strings.HasPrefix(got, "12") {
				t.Errorf("hujjat: %s", got)
			}
			s.hq.wantMets() // uçraşuv bölmagan
			s.b1.wantMets()
		})
	}
}

// Töliq faylni ikkinçi marta qabul qiliş undan keyingi mahalliy tahrirni bosmaydi (O86a).
func TestExchange_FullFileTwiceKeepsLocalEdit(t *testing.T) {
	for _, center := range []bool{false, true} {
		t.Run(fmt.Sprintf("markaz=%v", center), func(t *testing.T) {
			s := newBases(t, center)
			id := s.hq.create("catalogs/Items", map[string]any{"title": "asl"})
			file := s.hq.ok("GET", "exchange/Branches/nodes/B1/export?full=true", nil)
			down := [2]string{"HQ", "B1"}
			s.apply(down, file)
			s.b1.setItem(id, "filial")
			s.apply(down, file)
			if got := s.b1.itemTitle(id); got != "filial" {
				t.Errorf("filial tahriri yöqoldi: %s", got)
			}
			s.settle()
			if got := s.each("maʼlumotnoma", func(e *repostEnv) string { return e.itemTitle(id) }); !strings.HasPrefix(got, "filial ") {
				t.Errorf("maʼlumotnoma: %s", got)
			}
		})
	}
}

// Qayta ötkaziş hujjatning mazmunini özgartirmaydi: u tahrir emas, narigi bazaning haqiqiy tahriri bilan uçraşmaydi.
// Töxtab qolgan navbat ham şunday: vaqtinça bekor qilingan hujjat - tahrir emas.
func TestExchange_RepostIsNotEdit(t *testing.T) {
	for i := range 16 {
		center, atHQ, stopped, sentFirst := i&1 > 0, i&2 > 0, i&4 > 0, i&8 > 0
		t.Run(fmt.Sprintf("markaz=%v markazda=%v töxtagan=%v birinçi=%v", center, atHQ, stopped, sentFirst), func(t *testing.T) {
			s := newBases(t, center)
			doc := s.hq.doc("CashIn", "10", twoJan2, true)
			s.settle()
			at, other, d := s.b1, s.hq, [2]string{"HQ", "B1"}
			if atHQ {
				at, other, d = s.hq, s.b1, [2]string{"B1", "HQ"}
			}
			run := map[string]any{"from": jan1, "all": true}
			if stopped {
				at.killed(run, false)
			} else {
				at.ok("POST", "repost", run)
			}
			other.setCash(doc, "12")
			if sentFirst { // qayta ötkazilgan eski mazmun birinçi yetib boradi
				back := [2]string{d[1], d[0]}
				s.apply(back, s.export(back))
				if got := other.cashDoc(doc); got != "12.00/true/12.00" {
					t.Errorf("tahrir bosildi: %s", got)
				}
			}
			s.apply(d, s.export(d))
			if got := at.cashDoc(doc); got != "12.00/true/12.00" {
				t.Errorf("kelgan tahrir: %s", got)
			}
			if n, _ := at.status(); n != 0 {
				t.Errorf("navbat: %d ta", n)
			}
			s.settle()
			if got := s.each("hujjat", func(e *repostEnv) string { return e.cashDoc(doc) }); !strings.HasPrefix(got, "12.00/true/12.00") {
				t.Errorf("hujjat: %s", got)
			}
			s.hq.wantMets()
			s.b1.wantMets()
		})
	}
}

// Navbatdagi hujjat ikkala bazada tahrirlansa - haqiqiy uçraşuv: ikkala tomonda bitta yozuv, vaqtinça bekor qilingani farq emas.
func TestExchange_MetQueuedDocument(t *testing.T) {
	s := newStar(t)
	doc := s.hq.doc("CashIn", "10", twoJan2, true)
	s.settle()
	s.b1.killed(map[string]any{"from": jan1, "all": true}, false)
	s.b1.ok("PUT", "documents/CashIn/"+doc, map[string]any{"header": map[string]any{"date": twoJan2, "amount": "11"}})
	if n, _ := s.b1.status(); n != 1 {
		t.Fatalf("navbat: %d ta", n)
	}
	s.hq.setCash(doc, "12")
	a, b := s.export(starDirs[0]), s.export(starDirs[1])
	s.apply(starDirs[0], a)
	s.apply(starDirs[1], b)
	s.settle()
	if got := s.each("hujjat", func(e *repostEnv) string { return e.cashDoc(doc) }); !strings.HasPrefix(got, "12.00/true/12.00") {
		t.Errorf("hujjat: %s", got)
	}
	const want = "CashIn: qoldi HQ, almaştirildi B1; amount 11.00 -> 12.00"
	s.hq.wantMets(want)
	s.b1.wantMets(want)
}

// Ikki filial bitta yozuvni özgartirsa markazga birinçi kelgani qoladi, ikkinçisi yengiladi va buni özi ham, markaz ham köradi.
// OneBase 2026-12-31 da şu holatda filiallar ajralib qoladi (versiya raqamlari teng).
func TestExchange_CenterTwoBranches(t *testing.T) {
	s := newStar(t)
	id := s.hq.create("catalogs/Items", map[string]any{"title": "asl"})
	doc := s.hq.doc("CashIn", "10", twoJan2, true)
	s.settle()
	s.b1.setItem(id, "bir")
	s.b1.setCash(doc, "11")
	s.b2.setItem(id, "ikki")
	s.b2.setCash(doc, "12")
	s.settle()
	if got := s.each("maʼlumotnoma", func(e *repostEnv) string { return e.itemTitle(id) }); got != "bir bir bir" {
		t.Errorf("maʼlumotnoma: %s", got)
	}
	if got := s.each("hujjat", func(e *repostEnv) string { return e.cashDoc(doc) }); got != "11.00/true/11.00 11.00/true/11.00 11.00/true/11.00" {
		t.Errorf("hujjat: %s", got)
	}
	want := []string{"CashIn: qoldi HQ, almaştirildi B2; amount 12.00 -> 11.00", "Items: qoldi HQ, almaştirildi B2; title ikki -> bir"}
	for _, e := range []*repostEnv{s.hq, s.b2} {
		got, _ := e.mets()
		if len(got) == 2 && strings.HasPrefix(got[0], "Items") { // bir vaqtda yozilgan ikki yozuv tartibi muhim emas
			got[0], got[1] = got[1], got[0]
		}
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("%s: %q", e.node(), got)
		}
	}
	s.b1.wantMets()

	// Körib çiqilgani qaytib kelmaydi, boşqa bazaniki turadi.
	_, ids := s.hq.mets()
	s.hq.ok("DELETE", "exchange/Branches/met/"+ids[0], nil)
	if got, _ := s.hq.mets(); len(got) != 1 {
		t.Errorf("bittasi körib çiqildi: %q", got)
	}
	s.hq.ok("DELETE", "exchange/Branches/met", nil)
	s.settle()
	s.hq.wantMets()
	if got, _ := s.b2.mets(); len(got) != 2 {
		t.Errorf("filialdagi röyxat: %q", got)
	}
	if code, _ := s.hq.call("DELETE", "exchange/Branches/met/yoq", nil); code != http.StatusNotFound {
		t.Errorf("nomaʼlum yozuv: %d", code)
	}
}

// Uçraşuvni qaysi baza sezganidan qatʼi nazar ikkalasida bittadan yozuv: xabarlar kesişsa ikkalasi ham sezadi.
func TestExchange_MetOnBothSides(t *testing.T) {
	down, up := starDirs[0], starDirs[1]
	for name, run := range map[string]func(s starBases){
		"markaz yuboradi": func(s starBases) { s.apply(down, s.export(down)); s.apply(up, s.export(up)) },
		"filial yuboradi": func(s starBases) { s.apply(up, s.export(up)); s.apply(down, s.export(down)) },
		"kesişgan":        func(s starBases) { a, b := s.export(down), s.export(up); s.apply(down, a); s.apply(up, b) },
	} {
		t.Run(name, func(t *testing.T) {
			s := newStar(t)
			id := s.hq.create("catalogs/Items", map[string]any{"title": "asl"})
			s.settle()
			s.hq.setItem(id, "markaz")
			s.b1.setItem(id, "filial")
			run(s)
			if a, b := s.hq.itemTitle(id), s.b1.itemTitle(id); a != "markaz" || b != "markaz" {
				t.Errorf("HQ=%s B1=%s", a, b)
			}
			s.settle()
			s.hq.wantMets("Items: qoldi HQ, almaştirildi B1; title filial -> markaz")
			s.b1.wantMets("Items: qoldi HQ, almaştirildi B1; title filial -> markaz")
			s.b2.wantMets()
		})
	}
}

// Filial markazdan hali heç narsa olmasdan yozuvini ikki marta özgartirib yuborsa, ikkinçisi ham qabul qilinadi: markazdagi mazmun
// filialning özidan kelgan. Markazda boşqaça turgan umumiy yozuvda esa markazniki qoladi.
func TestExchange_CenterFirstMessages(t *testing.T) {
	s := newStar(t)
	up := starDirs[1]
	id := s.b1.create("catalogs/Items", map[string]any{"title": "bir"})
	s.apply(up, s.export(up))
	s.b1.setItem(id, "ikki")
	s.apply(up, s.export(up))
	if got := s.hq.itemTitle(id); got != "ikki" {
		t.Errorf("filialning ikkinçi tahriri: %s", got)
	}
	s.hq.wantMets()
	// Ikkala baza hali töliq almaşmagan, yozuv esa ikkalasida bor va farqli (masalan filial bazasi eski zaxiradan oçilgan).
	msg := s.export(up)
	s.hq.setItem(id, "markaz")
	msg["objects"].([]any)[0].(map[string]any)["fields"].(map[string]any)["title"] = "eski zaxira"
	msg["upto"] = msg["upto"].(float64) + 1
	s.apply(up, msg)
	if got := s.hq.itemTitle(id); got != "markaz" {
		t.Errorf("markazdagi yozuv: %s", got)
	}
}

// Filial bazasi markaz nusxasidan oçilgan (yoki jurnal tozalangan): bazalar hali almaşmagan, farqli yozuvning tahriri esa jurnalda yöq.
// Markazniki qoladi va filialniki izsiz yöqolmaydi - qaysi baza birinçi yuborişidan qatʼi nazar.
func TestExchange_CenterFirstMeetingOldRecords(t *testing.T) {
	for i, name := range []string{"markaz birinçi", "filial birinçi"} {
		t.Run(name, func(t *testing.T) {
			s := newStar(t)
			id := s.hq.create("catalogs/Items", map[string]any{"title": "asl"})
			s.settle()
			s.hq.setItem(id, "markaz")
			s.b1.setItem(id, "filial")
			for _, d := range starDirs[:2] {
				srv := s.at(d[0]).srv
				cl, err := srv.changeLog()
				if err != nil {
					t.Fatal(err)
				}
				top, err := cl.MaxChangeSeq(t.Context())
				if err != nil || top == 0 {
					t.Fatal(top, err)
				}
				if err := cl.PurgeChanges(t.Context(), top); err != nil {
					t.Fatal(err)
				}
				if _, err := srv.updateNode(t.Context(), "Branches", d[1], func(n *exNode) { *n = exNode{Code: d[1], FullPending: true} }); err != nil {
					t.Fatal(err)
				}
			}
			for k := range 2 {
				d := starDirs[(i+k)%2]
				s.apply(d, s.export(d))
			}
			if a, b := s.hq.itemTitle(id), s.b1.itemTitle(id); a != "markaz" || b != "markaz" {
				t.Errorf("HQ=%s B1=%s", a, b)
			}
			s.settle()
			s.hq.wantMets("Items: qoldi HQ, almaştirildi B1; title filial -> markaz")
			s.b1.wantMets("Items: qoldi HQ, almaştirildi B1; title filial -> markaz")
		})
	}
}

// Ulaniş qoidalari: uç va undan köp baza faqat bitta markaz orqali.
func TestExchange_CenterRules(t *testing.T) {
	s := newStar(t)
	refuse := func(e *repostEnv, what, method, path string, body any, code string) {
		t.Helper()
		st, b := e.call(method, path, body)
		if st != http.StatusConflict || b["code"] != code {
			t.Errorf("%s: %d %v", what, st, b)
		}
	}
	const noCenter = "exchange_no_center"
	// Uçinçi baza faqat markazga ulanadi.
	refuse(s.b1, "filialga ikkinçi tugun", "PUT", "exchange/Branches/nodes/B2", map[string]any{}, noCenter)
	refuse(s.hq, "ikki tugunli bazadan belgini oliş", "PUT", "exchange/Branches/self", map[string]any{"code": "HQ", "center": false}, noCenter)
	s.hq.ok("PUT", "exchange/Branches/self", map[string]any{"code": "HQ", "title": "Boş baza"}) // center berilmasa özgarmaydi
	s.settle()
	// Markazni taniydigan baza öziga belgi qöya olmaydi; qöyib bölgan bölsa (boşqa baza hali nomaʼlum paytda) xabar qabul qilinmaydi.
	refuse(s.b1, "ikkinçi markaz belgisi", "PUT", "exchange/Branches/self", map[string]any{"code": "B1", "center": true}, "exchange_two_centers")
	if err := s.b1.srv.saveJSONSetting(t.Context(), selfKey("Branches"), exSelf{Code: "B1", Center: true}); err != nil {
		t.Fatal(err)
	}
	refuse(s.b1, "ikki markaz", "POST", "exchange/Branches/nodes/HQ/import", s.export(starDirs[0]), "exchange_two_centers")
	s.b1.ok("PUT", "exchange/Branches/self", map[string]any{"code": "B1", "center": false})
	s.settle()
	node := s.b1.ok("GET", "exchange", nil)["plans"].([]any)[0].(map[string]any)["nodes"].([]any)[0].(map[string]any)
	if node["center"] != true {
		t.Errorf("filial markazni tanimadi: %v", node)
	}
	// Eski sozlama: ikki tugun bor, belgi yöq (yangilaşdan oldin ulangan).
	if err := s.hq.srv.saveJSONSetting(t.Context(), selfKey("Branches"), exSelf{Code: "HQ"}); err != nil {
		t.Fatal(err)
	}
	refuse(s.hq, "eski sozlama bilan çiqariş", "GET", "exchange/Branches/nodes/B1/export", nil, noCenter)
	refuse(s.hq, "eski sozlama bilan qabul", "POST", "exchange/Branches/nodes/B1/import", s.export(starDirs[1]), noCenter)
	s.hq.ok("PUT", "exchange/Branches/self", map[string]any{"code": "HQ", "center": true})
	s.settle()
}
