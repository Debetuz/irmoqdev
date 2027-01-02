package api

import (
	"database/sql"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Davr yopuvçi hujjatni bekor qiliş taqiqlaş sanasini qaytaradi. Sana tekşiruvdan keyin, tranzaksiyadan oldin özgarsa, natija
// sana bekor qilişdan oldin özgargandagi bilan bir xil. Avval qaror eski sana böyiça qolardi: administrator yopgan davr
// jimgina oçilardi (O46).
func TestUnpost_ClosingLockDateMeanwhile(t *testing.T) {
	const prev, day = "2026-01-31", "2026-02-28"
	for _, b := range rvBackends() {
		t.Run(b.name, func(t *testing.T) {
			var srv *Server
			h := &stepStore{}
			var db *sql.DB
			var pg bool
			ts := b.open(t, closeReg(t), func(s *Server) {
				srv = s
				db, pg = storeDB(s)
				h.wrap(s)
			})
			e := &repostEnv{t: t, ts: ts, srv: srv}
			set := func(d string) { e.ok("PUT", "settings/lock-date", map[string]any{"date": d}) }
			id := e.create("documents/Close", closeBody(day+"T10:00:00Z", "a"))
			next := e.create("documents/Close", closeBody("2026-03-31T10:00:00Z", "b"))
			closeNext := func(d string) {
				e.ok("POST", "documents/Close/"+next+"/post", map[string]any{"period": d + "T11:00:00Z"})
			}
			unpost := func(id string) (int, map[string]any) {
				return e.call("POST", "documents/Close/"+id+"/unpost", map[string]any{})
			}
			mark := func(id string) (int, map[string]any) {
				return e.call("POST", "documents/Close/"+id+"/deletion-mark", map[string]any{"deleted": true})
			}
			for _, tc := range []struct {
				name     string
				from     string // bekor qiliş boşlangandagi sana
				change   func()
				undo     func(string) (int, map[string]any)
				ok       bool
				lock     string // kutilgan sana
				reopened bool   // sanani hujjat qaytardi
			}{
				{"sana keyinga surildi", day, func() { set("2026-03-31") }, unpost, false, "2026-03-31", false},
				{"keyinga surildi, öçirişga belgilaş", day, func() { set("2026-03-31") }, mark, false, "2026-03-31", false},
				{"keyingi davr yopildi", day, func() { closeNext("2026-03-31") }, unpost, false, "2026-03-31", false},
				{"şu kunni boşqa hujjat qayta yopdi", day, func() { set("2026-02-10"); closeNext(day) }, unpost, false, day, false},
				{"oldinga surildi", day, func() { set("2026-02-10") }, unpost, true, "2026-02-10", false},
				{"avvalgisidan ham oldinga", day, func() { set("2026-01-10") }, unpost, true, "2026-01-10", false},
				{"olib taşlandi", day, func() { set("") }, unpost, true, "", false},
				{"hujjat sanasiga qaytarildi", "2026-02-10", func() { set(day) }, unpost, true, prev, true},
				{"olib taşlangan sana qaytarildi", "", func() { set(day) }, unpost, true, prev, true},
				{"özgarmadi", day, func() {}, unpost, true, prev, true},
			} {
				for _, during := range []bool{false, true} {
					name := tc.name + map[bool]string{false: ", oldin", true: ", orada"}[during]
					set(prev)
					e.ok("POST", "documents/Close/"+id+"/post", map[string]any{})
					set(tc.from)
					fired := !during
					h.at = func(step string) {
						if step == "begin" && !fired {
							fired = true
							tc.change()
						}
						// Umumiy qulfni keyin yolg'izga kötariş mumkin emas: davr yopuvçi hujjat uni darhol yolg'iz oladi.
						if step == "settings" && fired && pg && tc.reopened {
							var free bool
							if err := db.QueryRow("SELECT pg_try_advisory_xact_lock_shared($1)", storage.SettingsAdvisoryKey).Scan(&free); err != nil || free {
								t.Errorf("%s: sozlamalar qulfi yolg'iz emas (%v)", name, err)
							}
						}
					}
					if !during {
						tc.change()
					}
					c, r := tc.undo(id)
					h.at = nil
					if !fired {
						t.Fatalf("%s: sana özgartirilmadi", name)
					}
					if tc.ok && c >= 300 || !tc.ok && (c != 409 || r["code"] != "period_locked") {
						t.Errorf("%s: %d %v", name, c, r)
					}
					if d := e.lockDate(); d != tc.lock {
						t.Errorf("%s: taqiqlaş sanasi %q, kutilgan %q", name, d, tc.lock)
					}
					hdr := e.get("Close", id)
					if hdr["posted"] == tc.ok || hdr["deleted"] == true {
						t.Errorf("%s: hujjat %v", name, hdr)
					}
					// Keyingi holat uçun: ikkala hujjat ham ötkazilmagan.
					if e.get("Close", next)["posted"] == true {
						e.call("POST", "documents/Close/"+next+"/unpost", map[string]any{})
					}
					if hdr["deleted"] == true {
						e.call("POST", "documents/Close/"+id+"/deletion-mark", map[string]any{"deleted": false})
					}
					if hdr["posted"] == true {
						set("")
						if c, r := unpost(id); c >= 300 {
							t.Fatalf("%s: tozalaş %d %v", name, c, r)
						}
					}
				}
			}
		})
	}
}

// Administrator sanani oldinga sursa, yopilgan kunni ikkinçi hujjat qayta yopişi mumkin. Davrni faqat oxirgisi oçadi: avval
// birinçisini bekor qiliş ham sanani uning avvalgi qiymatiga qaytarardi, ikkinçisi esa ötkazilganicha qolardi (O48).
func TestUnpost_DayClosedTwice(t *testing.T) {
	eachStore(t, closeReg, func(t *testing.T, e *repostEnv, pg bool) {
		set := func(d string) { e.ok("PUT", "settings/lock-date", map[string]any{"date": d}) }
		do := func(what, id, action string, body map[string]any, ok bool, lock string) {
			t.Helper()
			c, r := e.call("POST", "documents/Close/"+id+"/"+action, body)
			if ok && c >= 300 || !ok && (c != 409 || r["code"] != "period_locked") {
				t.Errorf("%s: %d %v", what, c, r)
			}
			if d := e.lockDate(); d != lock {
				t.Errorf("%s: taqiqlaş sanasi %q, kutilgan %q", what, d, lock)
			}
		}
		none := map[string]any{}
		var id [3]string
		for i, key := range []string{"a", "b", "c"} {
			set([]string{"2026-01-31", "2026-02-10", "2026-02-20"}[i])
			id[i] = e.newPosted("Close", closeBody("2026-02-28T10:00:00Z", key))
		}
		do("birinçisi", id[0], "unpost", none, false, "2026-02-28")
		do("birinçisini öçirişga belgilaş", id[0], "deletion-mark", map[string]any{"deleted": true}, false, "2026-02-28")
		do("birinçisining tahriri", id[0], "repost", closeBody("2026-02-28T10:00:00Z", "z"), false, "2026-02-28")
		do("oxirgisining tahriri", id[2], "repost", closeBody("2026-02-28T10:00:00Z", "z"), true, "2026-02-28")
		do("ikkinçisi", id[1], "unpost", none, false, "2026-02-28")
		do("oxirgisi", id[2], "unpost", none, true, "2026-02-20")
		set("2026-02-28")
		do("birinçisi, ikkinçisi hali ötkazilgan", id[0], "unpost", none, false, "2026-02-28")
		set("2026-02-20")
		do("ikkinçisi, sana oldinda", id[1], "unpost", none, true, "2026-02-20")
		set("2026-02-28") // endi kunni yopgan bitta hujjat qoldi
		do("yolg'iz qolgani", id[0], "unpost", none, true, "2026-01-31")
	})
}

// 0.63.5 dan oldin yopilgan kunda yopganlar röyxati yöq: yangi platformada ham bekor qilinadi, keyin qayta yopgani esa oxirgi
// hisoblanadi.
func TestUnpost_ClosedByOldVersion(t *testing.T) {
	const day = "2026-02-28"
	eachStore(t, closeReg, func(t *testing.T, e *repostEnv, pg bool) {
		set := func(d string) { e.ok("PUT", "settings/lock-date", map[string]any{"date": d}) }
		oldClosed := func(key string) string {
			id := e.newPosted("Close", closeBody(day+"T10:00:00Z", key))
			if err := e.srv.Store.(storage.SettingsStore).SetSetting(t.Context(), "period_close:day:"+day, ""); err != nil {
				t.Fatal(err)
			}
			return id
		}
		unpost := func(id string, code int, lock string) {
			t.Helper()
			if c, r := e.call("POST", "documents/Close/"+id+"/unpost", map[string]any{}); c != code {
				t.Errorf("%d %v, kutilgan %d", c, r, code)
			}
			if d := e.lockDate(); d != lock {
				t.Errorf("taqiqlaş sanasi %q, kutilgan %q", d, lock)
			}
		}
		set("2026-01-31")
		unpost(oldClosed("a"), 204, "2026-01-31")
		first := oldClosed("b")
		set("2026-02-10")
		second := e.newPosted("Close", closeBody(day+"T10:00:00Z", "c"))
		unpost(first, 409, day)
		unpost(second, 204, "2026-02-10")
		unpost(first, 204, "2026-02-10")
	})
}

// Kunni 0.63.5 dan oldin ikki hujjat yopgan: qaysi biri keyin yopgani bazada yöq. Ikkalasi ham ötkazilgan ekan, birortasi davrni
// oçmaydi: xato tanlov ikkinçisi yopgan davrni oçib yuborardi.
func TestUnpost_ClosedTwiceByOldVersion(t *testing.T) {
	const day = "2026-02-28"
	eachStore(t, twoClosersReg, func(t *testing.T, e *repostEnv, pg bool) {
		ss := e.srv.Store.(storage.SettingsStore)
		set := func(d string) { e.ok("PUT", "settings/lock-date", map[string]any{"date": d}) }
		forget := func() {
			if err := ss.SetSetting(t.Context(), "period_close:day:"+day, ""); err != nil {
				t.Fatal(err)
			}
		}
		closeDay := func(doc, prev, key string) string {
			set(prev)
			return "documents/" + doc + "/" + e.newPosted(doc, closeBody(day+"T10:00:00Z", key))
		}
		try := func(what, path string, code int, lock string) {
			t.Helper()
			// Hujjat oçilganda ham şu qaror: forma "Bekor qiliş" ni faqat u rad etiladigan bölsa yaşiradi.
			if c, r := e.call("GET", strings.TrimSuffix(path, "/unpost"), nil); c != 200 || (r["period_lock"] != nil) != (code == 409) {
				t.Errorf("%s: %d, köriniş %v, bekor qiliş %d", what, c, r["period_lock"], code)
			}
			if c, r := e.call("POST", path, map[string]any{}); c != code || c == 409 && r["code"] != "period_locked" {
				t.Errorf("%s: %d %v, kutilgan %d", what, c, r, code)
			}
			if d := e.lockDate(); d != lock {
				t.Errorf("%s: taqiqlaş sanasi %q, kutilgan %q", what, d, lock)
			}
		}
		a, b := closeDay("Close", "2026-01-31", "a"), closeDay("Close2", "2026-02-10", "b")
		forget()
		try("birinçisi", a+"/unpost", 409, day)
		try("ikkinçisi", b+"/unpost", 409, day)

		// Yangi versiyada yopgani oxirgisi ekani maʼlum, undan keyin esa yana noaniq.
		c := closeDay("Close", "2026-02-20", "c")
		try("eskisi, yangisi bor", a+"/unpost", 409, day)
		try("yangisi", c+"/unpost", 204, "2026-02-20")
		set(day)
		try("yangisidan keyin", b+"/unpost", 409, day)

		// Yöl: administrator sanani oldinga suradi. Bittasi qolgaç u yana davrni oça oladi.
		set("2026-02-10")
		try("sana oldinda", b+"/unpost", 204, "2026-02-10")
		// Eski versiya bunday bekor qilişda yozuvni tozalamasdi: ötkazilmagan hujjat hisobga olinmaydi.
		if err := ss.SetSetting(t.Context(), "period_close:"+b[strings.LastIndexByte(b, '/')+1:], day+"|2026-02-10"); err != nil {
			t.Fatal(err)
		}
		set(day)
		try("yolg'iz qolgani", a+"/unpost", 204, "2026-01-31")
	})
}

// twoClosersReg - davrni ikki xil hujjat yopa oladi.
func twoClosersReg(t *testing.T) *metadata.SchemaRegistry {
	doc := func(name string) *fstest.MapFile {
		return rvFile("kind: document\nname: " + name + "\ncloses_period: true\nheader:\n  - {name: key, type: string, length: 10}\n")
	}
	return rvLoad(t, fstest.MapFS{"documents/close.yaml": doc("Close"), "documents/close2.yaml": doc("Close2")})
}

// Tasodifiy yopiş, bekor qiliş, tahrir va sanani qölda suriş oddiy model bilan solişturiladi.
func TestUnpost_ClosingRandom(t *testing.T) {
	type doc struct {
		id, day, prev string
		seq           int // neçançi bölib yopgan; 0 - ötkazilmagan
	}
	days := []string{"", "2026-01-31", "2026-02-10", "2026-02-28", "2026-03-31"}
	eachStore(t, closeReg, func(t *testing.T, e *repostEnv, pg bool) {
		seed := time.Now().UnixNano()
		rnd := rand.New(rand.NewPCG(uint64(seed), 1))
		lock, seq := "", 0
		var docs []doc
		for i := range 4 {
			docs = append(docs, doc{id: e.create("documents/Close", closeBody("2026-02-28T10:00:00Z", string(rune('a'+i))))})
		}
		unpost := func(i int) (string, bool) { // sana, mumkinmi
			d := docs[i]
			if lock != d.day {
				return lock, lock < d.day
			}
			for _, x := range docs {
				if x.day == d.day && x.seq > d.seq {
					return lock, false
				}
			}
			return d.prev, true
		}
		var log []string
		for step := range 300 {
			i, day := rnd.IntN(len(docs)), days[1+rnd.IntN(len(days)-1)]
			d := &docs[i]
			at := lock
			var c int
			ok := true
			what := ""
			switch op := rnd.IntN(4); {
			case op == 0:
				at = days[rnd.IntN(len(days))]
				what = "sana " + at
				c, _ = e.call("PUT", "settings/lock-date", map[string]any{"date": at})
			case d.seq == 0:
				what = fmt.Sprintf("yopiş %d %s", i, day)
				c, _ = e.call("POST", "documents/Close/"+d.id+"/post", map[string]any{"period": day + "T10:00:00Z"})
				if ok = day > lock; ok {
					seq++
					d.day, d.prev, d.seq, at = day, lock, seq, day
				}
			case op == 1:
				what = fmt.Sprintf("tahrir %d %s -> %s", i, d.day, day)
				c, _ = e.call("POST", "documents/Close/"+d.id+"/repost", closeBody(day+"T10:00:00Z", string(rune('a'+i))))
				prev, can := unpost(i)
				if ok = can && day > prev; ok {
					seq++
					d.day, d.prev, d.seq, at = day, prev, seq, day
				}
			default:
				what = fmt.Sprintf("bekor %d %s", i, d.day)
				_, view := e.call("GET", "documents/Close/"+d.id, nil)
				c, _ = e.call("POST", "documents/Close/"+d.id+"/unpost", map[string]any{})
				if at, ok = unpost(i); ok {
					*d = doc{id: d.id}
				}
				if (view["period_lock"] == nil) != ok {
					t.Errorf("seed %d, qadam %d, %s: köriniş %v, bekor qiliş mumkin: %v", seed, step, what, view["period_lock"], ok)
				}
			}
			log = append(log, fmt.Sprintf("%s: %d", what, c))
			lock = at
			if got := e.lockDate(); got != lock || ok != (c < 300) || !ok && c != 409 {
				t.Fatalf("seed %d, qadam %d: javob %d, kutilgan ruxsat %v; sana %q, kutilgan %q\n%s", seed, step, c, ok, got, lock, strings.Join(log[max(0, len(log)-12):], "\n"))
			}
		}
	})
}
