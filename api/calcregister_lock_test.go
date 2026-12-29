package api

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Taqiqlaş sanasi va skript bergan `registration_period` (O43): hisob-kitob registri yozuvi yopilgan davrda qöşilmaydi ham,
// öçirilmaydi ham, hujjat sanasi oçiq davrda bölsa ham.

var payTable = postgres.CalcRegisterTable("Pay")

// payReg - sana maydonlari töldirilsa, skript registration_period beradi: birinçi yozuvda r1, ikkinçisida r2.
func payReg(t *testing.T) *metadata.SchemaRegistry {
	doc := func(name, extra string) *fstest.MapFile {
		return rvFile("kind: document\nname: " + name + "\n" + extra + `header:
  - {name: r1, type: timestamp, optional: true}
  - {name: r2, type: timestamp, optional: true}
post_calc_registers: [Pay]
script_inline: |
  for r in [header.r1, header.r2] {
      e := {calculation_type: "Salary", period_start: "2026-10-01", period_end: "2026-10-31", amount: decimal("100")}
      if r { e.registration_period = r }
      calculations.Pay.add(e)
  }
`)
	}
	return rvLoad(t, fstest.MapFS{
		"charts/types.yaml":     rvFile("kind: chart_of_calculations\nname: Types\ntypes:\n  - name: Salary\n"),
		"registers/pay.yaml":    rvFile("kind: calculation_register\nname: Pay\nchart: Types\nresources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n"),
		"documents/slip.yaml":   doc("Slip", ""),
		"documents/closer.yaml": doc("Closer", "closes_period: true\n"),
		"documents/card.yaml": rvFile("kind: document\nname: Card\nheader:\n  - {name: r1, type: timestamp}\npost_info_registers: [Cards]\n" +
			"script_inline: |\n  records.Cards.add({k: \"a\", registration_period: header.r1})\n"),
		"registers/cards.yaml": rvFile("kind: information_register\nname: Cards\nperiodic: false\nrecorder: true\n" +
			"dimensions:\n  - {name: k, type: string, length: 10}\nfields:\n  - {name: registration_period, type: timestamp}\n"),
	})
}

type payEnv struct {
	*repostEnv
	h *stepStore
}

func eachPay(t *testing.T, run func(t *testing.T, e *payEnv, pg bool)) {
	for _, b := range rvBackends() {
		t.Run(b.name, func(t *testing.T) {
			var srv *Server
			h := &stepStore{}
			ts := b.open(t, payReg(t), func(s *Server) { srv = s; h.wrap(s) })
			run(t, &payEnv{repostEnv: &repostEnv{t: t, ts: ts, srv: srv}, h: h}, b.name == "postgres")
		})
	}
}

func payBody(date string, regs ...string) map[string]any {
	h := map[string]any{"date": date + "T10:00:00Z"}
	for i, r := range regs {
		if len(r) == 10 {
			r += "T00:00:00Z"
		}
		if r != "" {
			h[fmt.Sprint("r", i+1)] = r
		}
	}
	return map[string]any{"header": h}
}

func (e *payEnv) lock(date string) {
	e.t.Helper()
	e.ok("PUT", "settings/lock-date", map[string]any{"date": date})
}

// answer - "200" (204) yoki xato: kod, taqiq sanasi, hujjat sanasi, yozuv sanasi.
func (e *payEnv) answer(path string, body map[string]any) string {
	e.t.Helper()
	c, r := e.call("POST", "documents/"+path, body)
	if c < 300 {
		return "ok"
	}
	info, _ := r["info"].(map[string]any)
	return fmt.Sprint(c, " ", r["code"], " ", info["lock_date"], " ", info["doc_date"], " ", info["entry_date"])
}

// rows - registrdagi röyxatga olingan kunlar, saralangan.
func (e *payEnv) rows() string {
	e.t.Helper()
	recs, err := e.h.Engine.Find(e.t.Context(), storage.Query{Table: payTable})
	if err != nil {
		e.t.Fatal(err)
	}
	var out []string
	for _, r := range recs {
		out = append(out, r.Fields["registration_period"].(time.Time).UTC().Format("01-02"))
	}
	slices.Sort(out)
	return strings.Join(out, " ")
}

const payLocked = "409 period_locked 2026-10-31 <nil> 2026-10-20"

func TestPost_LockedRegistration(t *testing.T) {
	eachPay(t, func(t *testing.T, e *payEnv, pg bool) {
		e.lock("2026-10-31")
		post := func(regs ...string) (string, string) {
			at := e.h.at
			e.h.at = nil
			id := e.create("documents/Slip", payBody("2026-11-05", regs...))
			e.h.at = at
			return id, e.answer("Slip/"+id+"/post", map[string]any{})
		}
		opened := e.h.once("begin", func() {})
		for _, regs := range [][]string{{"2026-10-20"}, {"2026-11-02", "2026-10-20"}, {"", "2026-10-20"}} {
			id, got := post(regs...)
			e.is(fmt.Sprint(regs), got, payLocked)
			if e.get("Slip", id)["posted"] == true {
				t.Errorf("%v: hujjat ötgan", regs)
			}
		}
		_, got := post("2026-11-01T03:00:00+05:00")
		e.is("mintaqa bilan", got, "409 period_locked 2026-10-31 <nil> 2026-10-31")
		e.h.at = nil
		if opened.Load() {
			t.Error("rad etiladigan hujjatga tranzaksiya oçildi")
		}
		e.is("registr", e.rows(), "")

		_, got = post("2026-11-02")
		e.is("oçiq davr", got, "ok")
		e.is("registr", e.rows(), "11-02 11-05") // ikkinçi yozuvda sana yöq - hujjatniki

		// Sana tekşiruvdan keyin, Commit'dan oldin qöyildi.
		steps := []string{"begin"}
		if pg { // SQLite'da yozuvçi bitta: sana tranzaksiya içida özgarmaydi
			steps = append(steps, "insert "+payTable)
		}
		for _, step := range steps {
			e.lock("")
			fired := e.h.once(step, func() { e.h.at = nil; e.lock("2026-10-31") })
			_, got := post("2026-10-20")
			e.is(step, got, payLocked)
			if !fired.Load() {
				t.Fatal("tuzoq işlamadi")
			}
		}
		e.is("registr", e.rows(), "11-02 11-05")
	})
}

// Hujjat oçiq davrda, yozuvi esa yopilganida: bekor qiliş, belgilaş va tahrir uni öçirardi.
func TestUnpost_LockedRegistration(t *testing.T) {
	eachPay(t, func(t *testing.T, e *payEnv, pg bool) {
		id := e.newPosted("Slip", payBody("2026-11-05", "2026-10-20", "2026-11-02"))
		steps := []string{"begin"}
		if pg {
			steps = append(steps, "delete "+payTable)
		}
		for _, step := range steps {
			e.lock("")
			fired := e.h.once(step, func() { e.h.at = nil; e.lock("2026-10-31") })
			e.is(step, e.answer("Slip/"+id+"/unpost", nil), payLocked)
			if !fired.Load() {
				t.Fatal("tuzoq işlamadi")
			}
		}
		opened := e.h.once("begin", func() {})
		e.is("bekor qiliş", e.answer("Slip/"+id+"/unpost", nil), payLocked)
		e.is("belgilaş", e.answer("Slip/"+id+"/deletion-mark", map[string]any{"deleted": true}), payLocked)
		e.h.at = nil
		if opened.Load() {
			t.Error("rad etiladigan amalga tranzaksiya oçildi")
		}
		e.is("yozuvni oçiq davrga köçiriş", e.answer("Slip/"+id+"/repost", payBody("2026-11-05", "2026-11-03")), payLocked)
		e.is("registr", e.rows(), "10-20 11-02")

		open := e.newPosted("Slip", payBody("2026-11-06", "2026-11-04", "2026-11-04"))
		e.is("yozuvni yopilgan davrga köçiriş", e.answer("Slip/"+open+"/repost", payBody("2026-11-06", "2026-10-20")), payLocked)
		e.is("oçiq davrda tahrir", e.answer("Slip/"+open+"/repost", payBody("2026-11-06", "2026-11-07", "2026-11-07")), "ok")
		e.is("registr", e.rows(), "10-20 11-02 11-07 11-07")

		card := e.newPosted("Card", payBody("2026-11-05", "2026-10-20"))
		e.is("maʼlumot registrida şu nomli oddiy maydon", e.answer("Card/"+card+"/unpost", nil), "ok")

		e.lock("")
		e.is("sana oçildi", e.answer("Slip/"+id+"/unpost", nil), "ok")
		e.is("registr", e.rows(), "11-07 11-07")
	})
}

// Davr yopuvçi hujjat: yozuv avvalgi taqiqlaş sanasi böyiça tekşiriladi - ötkazişda sana surilmasdan oldin, bekor qilişda
// qaytarilgandan keyin.
func TestClosing_LockedRegistration(t *testing.T) {
	eachPay(t, func(t *testing.T, e *payEnv, pg bool) {
		state := func(what, lock, rows string) {
			t.Helper()
			e.is(what+", sana", e.lockDate(), lock)
			e.is(what+", registr", e.rows(), rows)
		}
		e.lock("2026-10-31")
		bad := e.create("documents/Closer", payBody("2026-11-30", "2026-10-20"))
		e.is("oldingi davrga", e.answer("Closer/"+bad+"/post", map[string]any{}), payLocked)
		state("rad etildi", "2026-10-31", "")

		id := e.newPosted("Closer", payBody("2026-11-30", "2026-11-15", "2026-11-16"))
		state("yopildi", "2026-11-30", "11-15 11-16")
		e.is("tahrir", e.answer("Closer/"+id+"/repost", payBody("2026-11-30", "2026-11-17", "2026-11-18")), "ok")
		e.is("tahrir oldingi davrga", e.answer("Closer/"+id+"/repost", payBody("2026-11-30", "2026-11-17", "2026-10-20")), payLocked)
		state("tahrir", "2026-11-30", "11-17 11-18")

		// Şu tekşiruvdan oldingi bazada bölişi mumkin: yozuv undan oldin yopilgan davrda.
		e.entry("Closer", id, "2026-10-20", "")
		e.is("bekor qiliş", e.answer("Closer/"+id+"/unpost", nil), payLocked)
		e.is("tahrir", e.answer("Closer/"+id+"/repost", payBody("2026-11-30")), payLocked)
		state("eski yozuv", "2026-11-30", "10-20 11-17 11-18")
	})
	eachPay(t, func(t *testing.T, e *payEnv, pg bool) {
		e.lock("2026-10-31")
		id := e.newPosted("Closer", payBody("2026-11-30", "2026-11-15", "2026-11-16"))
		src := e.entryID()
		e.entry(metadata.CalcRecalcRecorderType, metadata.RecalcRecorderID("Pay", src), "2026-10-20", src)
		e.is("tuzatişi oldin yopilgan davrda", e.answer("Closer/"+id+"/unpost", nil), payLocked)
		e.is("registr", e.rows(), "10-20 11-15 11-16")
	})
	eachPay(t, func(t *testing.T, e *payEnv, pg bool) {
		e.lock("2026-10-31")
		id := e.newPosted("Closer", payBody("2026-11-30", "2026-11-15"))
		e.is("bekor qiliş", e.answer("Closer/"+id+"/unpost", nil), "ok")
		e.is("sana", e.lockDate(), "2026-10-31")
		e.is("registr", e.rows(), "")
	})
}

// entryID - registrdagi birinçi yozuvning id'si.
func (e *payEnv) entryID() string {
	e.t.Helper()
	recs, err := e.h.Engine.Find(e.t.Context(), storage.Query{Table: payTable, OrderBy: []string{"id"}, Limit: 1})
	if err != nil || len(recs) == 0 {
		e.t.Fatal(recs, err)
	}
	return recs[0].ID
}

// entry - registrga hujjatni çetlab yozuv qöşadi.
func (e *payEnv) entry(recorderType, recorder, day, source string) {
	e.t.Helper()
	at, err := time.Parse("2006-01-02", day)
	if err != nil {
		e.t.Fatal(err)
	}
	f := map[string]any{"calculation_type": "Salary", "period_start": at, "period_end": at, "registration_period": at, "amount": "1.00",
		"recorder_id": recorder, "recorder_type": recorderType, "line_no": int64(9)}
	if source != "" {
		f["source_id"] = source
	}
	tx, err := e.h.Engine.BeginTx(e.t.Context())
	if err != nil {
		e.t.Fatal(err)
	}
	if err := tx.BulkInsert(e.t.Context(), payTable, []storage.Record{{Table: payTable, ID: uuid.NewString(), Fields: f}}); err != nil {
		e.t.Fatal(err)
	}
	if err := tx.Commit(e.t.Context()); err != nil {
		e.t.Fatal(err)
	}
}
