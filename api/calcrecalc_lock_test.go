package api

import (
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/storage"
)

// Taqiqlaş sanasi va hisob-kitob registri tuzatişlari (O40): yopilgan davrdagi (`registration_period`) tuzatiş qöşilmaydi ham,
// öçirilmaydi ham.

func (e *calcEnv) lock(date string) {
	e.t.Helper()
	e.ok("PUT", "settings/lock-date", map[string]any{"date": date})
}

// recalcAt - registration_period bilan qayta hisoblaş: "yozilgan öçirilgan tegilmagan" yoki xato kodi va taqiq sanasi.
func (e *calcEnv) recalcAt(period string) string {
	e.t.Helper()
	c, r := e.call("POST", "calc-registers/Payroll/recalculate", map[string]any{"registration_period": period})
	if c != 200 {
		info, _ := r["info"].(map[string]any)
		return fmt.Sprint(c, " ", r["code"], " ", info["lock_date"], " ", info["doc_date"])
	}
	return fmt.Sprint(r["created"], " ", r["orphans_removed"], " ", r["orphans_locked"])
}

// orphan - asl yozuvi yöq tuzatiş (2026-12-20 dan oldingi bazalarda bekor qilişdan qolgan).
func (e *calcEnv) orphan(amount string, periods ...string) {
	e.t.Helper()
	src := uuid.NewString()
	var recs []storage.Record
	for i, p := range periods {
		at, err := time.Parse(time.RFC3339, p)
		if err != nil {
			e.t.Fatal(err)
		}
		recs = append(recs, storage.Record{Table: payrollTable, ID: uuid.NewString(), Fields: map[string]any{"calculation_type": "Salary", "period_start": at, "period_end": at,
			"registration_period": at, "recorder_id": recalcRecorderID("Payroll", src), "recorder_type": calcRecalcRecorder, "line_no": int64(i + 1), "source_id": src,
			"employee": e.emp, "amount": amount, "days": int64(0)}})
	}
	tx, err := e.h.Engine.BeginTx(e.t.Context())
	if err != nil {
		e.t.Fatal(err)
	}
	if err := tx.BulkInsert(e.t.Context(), payrollTable, recs); err != nil {
		e.t.Fatal(err)
	}
	if err := tx.Commit(e.t.Context()); err != nil {
		e.t.Fatal(err)
	}
}

const (
	calcOpen   = "2026-11-02T00:00:00Z"
	calcClosed = "2026-10-31T23:00:00Z"
	lockedOct  = "409 period_locked 2026-10-31 <nil>"
	calcNone   = "5000000.00, 600000.00"
)

func TestCalcRecalculate_LockedPeriod(t *testing.T) {
	eachCalc(t, func(t *testing.T, e *calcEnv, pg bool) {
		e.lock("2026-10-31")
		opened := e.h.once("begin", func() {})
		e.is("yopilgan davrga", e.recalcAt(calcClosed), lockedOct)
		e.h.at = nil
		if opened.Load() {
			t.Error("rad etiladigan işga tranzaksiya oçildi")
		}
		e.is("mintaqa bilan", e.recalcAt("2026-11-01T03:00:00+05:00"), lockedOct)
		e.is("registr", e.rows(), calcNone)
		// Asl yozuv ötgan davrniki, tuzatiş esa joriy davrda röyxatga olinadi (1C'dagi kabi).
		e.is("oçiq davrga", e.recalcAt(calcOpen), "1 0 <nil>")
		e.is("registr", e.rows(), calcOnce)
		e.is("yozadigan narsa yöq", e.recalcAt(calcClosed), "0 0 <nil>")
	})
}

// Sana tekşiruvdan keyin, yozişdan oldin özgardi.
func TestCalcRecalculate_LockedMeanwhile(t *testing.T) {
	eachCalc(t, func(t *testing.T, e *calcEnv, pg bool) {
		steps := []string{"begin"}
		if pg { // SQLite'da yozuvçi bitta: sana tranzaksiya içida özgarmaydi
			steps = append(steps, "lock", "insert "+payrollTable)
		}
		for _, step := range steps {
			e.lock("")
			fired := e.h.once(step, func() { e.h.at = nil; e.lock("2026-10-31") })
			e.is(step, e.recalcAt(calcClosed), lockedOct)
			if !fired.Load() {
				t.Fatal("tuzoq işlamadi")
			}
			e.is(step+", registr", e.rows(), calcNone)
		}
		if !pg {
			return
		}
		// Tekşiruvdan Commit'gaça sanani özgartiruvçi kutadi.
		e.lock("")
		db, _ := storeDB(&Server{Store: e.h.Engine})
		done := make(chan struct{})
		fired := e.h.once("settings", func() {
			go func() { defer close(done); e.lock("2026-10-31") }()
			waitBlocked(t, db, 1)
		})
		e.is("tekşirilgandan keyin", e.recalcAt(calcClosed), "1 0 <nil>")
		if !fired.Load() {
			t.Fatal("sozlamalar qulfi olinmadi")
		}
		<-done
	})
}

// Yopilgan davrda qatori bor yetim tuzatişga tegilmaydi va u qayta hisoblaşni töxtatmaydi; oçiq davrdagisi öçiriladi.
func TestCalcRecalculate_LockedOrphans(t *testing.T) {
	eachCalc(t, func(t *testing.T, e *calcEnv, pg bool) {
		e.orphan("-1.00", "2026-10-20T00:00:00Z")
		e.orphan("-2.00", "2026-11-01T00:00:00Z")
		e.orphan("-3.00", "2026-10-20T00:00:00Z", "2026-11-01T00:00:00Z")
		e.lock("2026-10-31")
		e.is("yopilgan davr", e.recalcAt(calcOpen), "1 1 3")
		e.is("registr", e.rows(), "-1.00 egasiz, -3.00 egasiz, -3.00 egasiz, "+calcOnce)
		var steps []string
		e.h.at = func(s string) { steps = append(steps, s) }
		e.is("takror", e.recalcAt(calcOpen), "0 0 3")
		e.h.at = nil
		if len(steps) > 0 {
			t.Errorf("yozadigan narsa yöq, tranzaksiya oçildi: %v", steps)
		}

		e.lock("")
		e.h.once("begin", func() { e.h.at = nil; e.lock("2026-10-31") })
		e.is("sana yozişdan oldin qöyildi", e.recalcAt(calcOpen), "0 0 3")
		if pg {
			e.lock("")
			e.h.once("delete "+payrollTable, func() { e.h.at = nil; e.lock("2026-10-31") })
			e.is("sana öçiriş paytida qöyildi", e.recalcAt(calcOpen), lockedOct)
		}
		e.is("registr", e.rows(), "-1.00 egasiz, -3.00 egasiz, -3.00 egasiz, "+calcOnce)
		e.lock("")
		e.is("sana oçildi", e.recalcAt(calcOpen), "0 3 <nil>")
		e.is("registr", e.rows(), calcOnce)

		e.orphan("-4.00", "2026-11-01T00:00:00Z")
		e.lock("2026-10-31")
		e.is("yangi tuzatiş yöq, sörov sanasi yopiq", e.recalcAt(calcClosed), "0 1 <nil>")
	})
}

// Asl hujjat oçiq davrda, tuzatişi esa yopilganida: bekor qiliş va tahrir tuzatişni öçirardi.
func TestUnpost_LockedCorrection(t *testing.T) {
	eachCalc(t, func(t *testing.T, e *calcEnv, pg bool) {
		e.is("tuzatiş", e.recalcAt("2026-10-20T00:00:00Z"), "1 0 <nil>")
		unpost := func() string {
			c, r := e.call("POST", "documents/Accrual/"+e.salary+"/unpost", nil)
			info, _ := r["info"].(map[string]any)
			return fmt.Sprint(c, " ", r["code"], " ", info["lock_date"], " ", info["doc_date"])
		}
		e.h.once("begin", func() { e.h.at = nil; e.lock("2026-10-31") })
		e.is("sana özgardi", unpost(), lockedOct)
		e.is("bekor qiliş", unpost(), lockedOct)
		c, r := e.call("POST", "documents/Accrual/"+e.salary+"/repost", e.accrual("Salary", "2026-10-01", "2026-10-31", "6000000.00"))
		e.is("tahrir", fmt.Sprint(c, " ", r["code"]), "409 period_locked")
		e.is("registr", e.rows(), calcOnce)
		e.lock("")
		e.unpost()
		e.is("sana oçildi", e.rows(), calcUnpost)
	})
}
