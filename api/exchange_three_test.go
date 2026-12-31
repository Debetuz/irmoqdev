package api

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"testing/fstest"
)

// Yulduz: markaz (HQ) va ikki filial (B1, B2), xabarlar fayl kabi alohida çiqariladi va qabul qilinadi. Bitta yozuv uç bazada bir
// vaqtda özgartirilsa qaysi tahrir qolişi tartibga bog'liq, lekin xabarlar tingaç uç bazada ham BIR XIL mazmun bölişi şart.
type starBases struct{ hq, b1, b2 *repostEnv }

var (
	starCodes = []string{"HQ", "B1", "B2"}
	starDirs  = [][2]string{{"HQ", "B1"}, {"B1", "HQ"}, {"HQ", "B2"}, {"B2", "HQ"}}
)

func (s starBases) at(code string) *repostEnv {
	return map[string]*repostEnv{"HQ": s.hq, "B1": s.b1, "B2": s.b2}[code]
}

func newStar(t *testing.T) starBases {
	reg := repostReg(t, func(fs fstest.MapFS) {
		fs["exchange/branches.yaml"] = &fstest.MapFile{Data: []byte("kind: exchange_plan\nname: Branches\ncontent: [Catalog.Items, Document.CashIn, Document.CashOut]\n")}
	})
	open := func(code string, nodes ...string) *repostEnv {
		e := &repostEnv{t: t}
		e.ts = testServerSQLiteReg(t, reg, nil, func(s *Server) { e.srv = s })
		e.ok("PUT", "exchange/Branches/self", map[string]any{"code": code, "title": code})
		for _, n := range nodes {
			e.ok("PUT", "exchange/Branches/nodes/"+n, map[string]any{"title": n})
		}
		return e
	}
	return starBases{open("HQ", "B1", "B2"), open("B1", "HQ"), open("B2", "HQ")}
}

func (s starBases) export(d [2]string) map[string]any {
	s.hq.t.Helper()
	return s.at(d[0]).ok("GET", "exchange/Branches/nodes/"+d[1]+"/export", nil)
}

func (s starBases) apply(d [2]string, msg map[string]any) {
	s.hq.t.Helper()
	s.at(d[1]).ok("POST", "exchange/Branches/nodes/"+d[0]+"/import", msg)
}

// settle - tahrir yöq, xabarlar kesişmaydi: filial -> markaz -> ikkinçi filial, tasdiqlari bilan. Oxirida yuboriladigan narsa qolmaydi.
func (s starBases) settle() {
	s.hq.t.Helper()
	left := 0
	for range 4 {
		left = 0
		for _, d := range starDirs {
			msg := s.export(d)
			left += len(msg["objects"].([]any))
			s.apply(d, msg)
		}
	}
	if left > 0 {
		s.hq.t.Errorf("almaşuv tinmadi: %d obyekt hali yurmoqda", left)
	}
}

// each - uç bazadagi qiymat, bir xil bölmasa xato.
func (s starBases) each(what string, get func(e *repostEnv) string) string {
	s.hq.t.Helper()
	var got []string
	for _, c := range starCodes {
		got = append(got, get(s.at(c)))
	}
	if got[0] != got[1] || got[0] != got[2] {
		s.hq.t.Errorf("%s: bazalar ajralib qoldi: HQ=%s B1=%s B2=%s", what, got[0], got[1], got[2])
	}
	return strings.Join(got, " ")
}

func (e *repostEnv) itemTitle(id string) string {
	e.t.Helper()
	return fmt.Sprint(e.ok("GET", "catalogs/Items/"+id, nil)["title"])
}

func (e *repostEnv) setItem(id, title string) {
	e.t.Helper()
	e.ok("PUT", "catalogs/Items/"+id, map[string]any{"version": e.ok("GET", "catalogs/Items/"+id, nil)["version"], "title": title})
}

func (e *repostEnv) setCash(id, amount string) {
	e.t.Helper()
	e.ok("POST", "documents/CashIn/"+id+"/repost", map[string]any{"header": map[string]any{"amount": amount}})
}

func (e *repostEnv) cashDoc(id string) string {
	e.t.Helper()
	h := e.get("CashIn", id)
	return fmt.Sprintf("%v/%v/%s", h["amount"], h["posted"], e.cash())
}

// Ikki tomon xabarni bir vaqtda çiqarib, keyin bir-birinikini qabul qilsa mazmunlar joy almaşadi. Ikkinçi marta ham şunday bölsa
// ikkala tomon öz tahririni "tasdiqlangan" deb hisoblardi va bazalar butunlay ajralib qolardi. Uçinçi baza jim turadi: undan
// kelgan tahrir markazni qayta yuborişga majbur qilib, xatoni yaşirardi.
func TestExchange_ThreeCrossedMessages(t *testing.T) {
	for _, full := range []bool{false, true} { // birinçi (töliq) xabarlar ham kesişişi mumkin
		for rounds := 1; rounds <= 3; rounds++ {
			t.Run(fmt.Sprintf("töliq=%v kesişuv=%d", full, rounds), func(t *testing.T) {
				s := newStar(t)
				id := s.hq.create("catalogs/Items", map[string]any{"title": "asl"})
				doc := s.hq.doc("CashIn", "10", twoJan2, true)
				s.settle()
				for i, c := range starCodes[:2] {
					s.at(c).setItem(id, c)
					s.at(c).setCash(doc, fmt.Sprint(11+i))
				}
				if full {
					for _, d := range starDirs[:2] {
						n, err := s.at(d[0]).srv.updateNode(t.Context(), "Branches", d[1], func(n *exNode) { n.FullPending, n.GotFull = true, false })
						if err != nil || !n.FullPending {
							t.Fatal(err)
						}
					}
				}
				for range rounds {
					var msgs []map[string]any
					for _, d := range starDirs[:2] {
						msgs = append(msgs, s.export(d))
					}
					for i, d := range starDirs[:2] {
						s.apply(d, msgs[i])
					}
				}
				s.settle()
				s.each("maʼlumotnoma", func(e *repostEnv) string { return e.itemTitle(id) })
				s.each("hujjat va qoldiq", func(e *repostEnv) string { return e.cashDoc(doc) })
			})
		}
	}
}

// Tasodifiy tartib: tahrirlar, çiqarişlar, kesişgan, keçikkan va takror kelgan xabarlar. Ketma-ketlik urug' böyiça takrorlanadi.
func TestExchange_ThreeRandomOrders(t *testing.T) {
	const walks, steps = 12, 14
	pick := func(rnd *rand.Rand, seed, n int) int { return rnd.Intn(n - seed%2) } // juft urug'da uç baza, toqda faqat markaz va B1
	s := newStar(t)
	doc := s.hq.doc("CashIn", "10", twoJan2, true)
	s.settle()
	for seed := range walks {
		rnd := rand.New(rand.NewSource(int64(seed)))
		id := s.hq.create("catalogs/Items", map[string]any{"title": "asl"})
		s.settle()
		sent := map[int][]map[string]any{}
		var log []string
		for i := range steps {
			switch k := rnd.Intn(10); {
			case k < 2:
				c := starCodes[pick(rnd, seed, 3)]
				v := fmt.Sprintf("%s-%d", c, i)
				s.at(c).setItem(id, v)
				s.at(c).setCash(doc, fmt.Sprint(seed*100+i+1))
				log = append(log, v)
			case k < 6:
				d := rnd.Intn(4 - seed%2*2)
				sent[d] = append(sent[d], s.export(starDirs[d]))
				log = append(log, fmt.Sprintf("çiqariş %v", starDirs[d]))
			default:
				d := rnd.Intn(4 - seed%2*2)
				if n := len(sent[d]); n > 0 {
					j := n - 1 - rnd.Intn(min(n, 2))
					s.apply(starDirs[d], sent[d][j])
					log = append(log, fmt.Sprintf("qabul %v #%d", starDirs[d], j))
				}
			}
		}
		s.settle()
		s.each("maʼlumotnoma", func(e *repostEnv) string { return e.itemTitle(id) })
		s.each("hujjat va qoldiq", func(e *repostEnv) string { return e.cashDoc(doc) })
		if t.Failed() {
			t.Fatalf("urug' %d: %s", seed, strings.Join(log, "; "))
		}
	}
}
