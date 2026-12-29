package api

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Qayta hisoblaş (Перерасчет) boşqa amal bilan bir vaqtga tuşsa (O39): tuzatiş bir marta yoziladi va asl yozuvsiz qolmaydi.

type calcEnv struct {
	*repostEnv
	h      *stepStore
	emp    string
	salary string // 5 000 000, 30 kun; kasallik 5 kunini siqib çiqaradi: tuzatiş -833 333.33
}

var payrollTable = postgres.CalcRegisterTable("Payroll")

func eachCalc(t *testing.T, run func(t *testing.T, e *calcEnv, pg bool)) {
	for _, b := range rvBackends() {
		t.Run(b.name, func(t *testing.T) {
			var srv *Server
			h := &stepStore{}
			ts := b.open(t, demoSchema(t), func(s *Server) { srv = s; h.wrap(s) })
			e := &calcEnv{repostEnv: &repostEnv{t: t, ts: ts, srv: srv}, h: h}
			e.emp = e.ok("POST", "catalogs/Employees", map[string]any{"title": "Ali"})["id"].(string)
			e.salary = e.newPosted("Accrual", e.accrual("Salary", "2026-10-01", "2026-10-31", "5000000.00"))
			e.newPosted("Accrual", e.accrual("SickLeave", "2026-10-10", "2026-10-15", "600000.00"))
			run(t, e, b.name == "postgres")
		})
	}
}

func (e *calcEnv) accrual(typ, from, to, amount string) map[string]any {
	return map[string]any{"header": map[string]any{"employee": e.emp, "calc_type": typ, "date_from": from + "T00:00:00Z", "date_to": to + "T00:00:00Z",
		"amount": amount, "date": "2026-11-01T09:00:00Z"}, "sections": map[string]any{}}
}

func (e *calcEnv) recalc() string {
	e.t.Helper()
	r := e.ok("POST", "calc-registers/Payroll/recalculate", map[string]any{"registration_period": "2026-11-02T00:00:00Z"})
	return fmt.Sprint(r["created"], " ", r["orphans_removed"])
}

// rows - registrdagi summalar, saralangan; asl yozuvi yöq tuzatiş "egasiz" deb belgilanadi.
func (e *calcEnv) rows() string {
	e.t.Helper()
	recs, err := e.h.Engine.Find(e.t.Context(), storage.Query{Table: payrollTable})
	if err != nil {
		e.t.Fatal(err)
	}
	own := map[string]bool{}
	for _, r := range recs {
		own[r.ID] = r.Fields["source_id"] == nil
	}
	var out []string
	for _, r := range recs {
		s := fmt.Sprint(r.Fields["amount"])
		if src := r.Fields["source_id"]; src != nil && !own[fmt.Sprint(src)] {
			s += " egasiz"
		}
		out = append(out, s)
	}
	slices.Sort(out)
	return strings.Join(out, ", ")
}

func (e *calcEnv) unpost() {
	e.t.Helper()
	if c, r := e.call("POST", "documents/Accrual/"+e.salary+"/unpost", nil); c != http.StatusNoContent {
		e.t.Errorf("bekor qiliş: %d %v", c, r)
	}
}

func (e *calcEnv) edit() {
	e.t.Helper()
	e.ok("POST", "documents/Accrual/"+e.salary+"/repost", e.accrual("Salary", "2026-10-01", "2026-10-31", "6000000.00"))
}

const (
	calcOnce   = "-833333.33, 5000000.00, 600000.00"
	calcUnpost = "600000.00"
	calcEdited = "600000.00, 6000000.00"
)

// Yozuvlar öqilgandan keyin, tuzatiş yozilişidan oldin boşqa amal ötdi.
func TestCalcRecalculate_ChangedMeanwhile(t *testing.T) {
	for _, c := range []struct {
		name, answer, want string
		other              func(e *calcEnv)
	}{
		{"ikkinçi qayta hisoblaş", "0 0", calcOnce, func(e *calcEnv) { e.is("ikkinçisi", e.recalc(), "1 0") }},
		{"bekor qiliş", "0 0", calcUnpost, func(e *calcEnv) { e.unpost() }},
		{"tahrir", "1 0", "-1000000.00, 600000.00, 6000000.00", func(e *calcEnv) { e.edit() }},
		{"yangi kasallik", "1 0", "-1666666.67, 100000.00, 5000000.00, 600000.00", func(e *calcEnv) {
			e.newPosted("Accrual", e.accrual("SickLeave", "2026-10-20", "2026-10-25", "100000.00"))
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			eachCalc(t, func(t *testing.T, e *calcEnv, pg bool) {
				fired := e.h.once("begin", func() { c.other(e) })
				got := e.recalc()
				if !fired.Load() {
					t.Fatal("tuzoq işlamadi")
				}
				e.is("javob", got, c.answer)
				e.is("registr", e.rows(), c.want)
				e.is("keyingi qayta hisoblaş", e.recalc(), "0 0")
			})
		})
	}
}

// Tuzatiş yozilayotganda boşlangan bekor qiliş (tahrir) uni kutadi va tuzatişni ham öçiradi. Teskarisi: bekor qiliş hosil
// bölgan qatorlarni öqib bölgan, qayta hisoblaş esa uning tugaşini kutadi.
func TestCalcRecalculate_WaitsForUnpost(t *testing.T) {
	pgOnly(t)
	for _, c := range []struct {
		name, want string
		op         func(e *calcEnv)
	}{
		{"bekor qiliş", calcUnpost, (*calcEnv).unpost},
		{"tahrir", calcEdited, (*calcEnv).edit},
	} {
		t.Run(c.name, func(t *testing.T) {
			eachCalc(t, func(t *testing.T, e *calcEnv, pg bool) {
				if !pg { // SQLite'da yozuvçi bitta
					return
				}
				db, _ := storeDB(&Server{Store: e.h.Engine})
				meet := func(step string, first, second func()) {
					t.Helper()
					done := make(chan struct{})
					fired := e.h.once(step, func() {
						e.h.at = nil
						go func() { defer close(done); second() }()
						waitBlocked(t, db, 1)
					})
					first()
					if !fired.Load() {
						t.Fatalf("tuzoq işlamadi: %q", step)
					}
					<-done
				}
				meet("insert "+payrollTable, func() { e.is("qayta hisoblaş", e.recalc(), "1 0") }, func() { c.op(e) })
				e.is("tuzatişdan keyin", e.rows(), c.want)

				e.salary = e.newPosted("Accrual", e.accrual("Salary", "2026-10-01", "2026-10-31", "5000000.00"))
				var answer string
				meet("delete "+payrollTable, func() { c.op(e) }, func() { answer = e.recalc() })
				if strings.Contains(e.rows(), "egasiz") {
					t.Errorf("egasiz tuzatiş: %s (%s)", e.rows(), answer)
				}
				e.is("keyingi qayta hisoblaş", e.recalc(), "0 0")
			})
		})
	}
}

// Qulf faqat kerak joyda: tuzatadigan narsa bölmasa qayta hisoblaş tranzaksiya oçmaydi, `prorate` turi yöq registrda esa bekor
// qiliş ortiqça qulf olmaydi.
func TestCalcRecalculate_LocksOnlyWhenNeeded(t *testing.T) {
	eachCalc(t, func(t *testing.T, e *calcEnv, pg bool) {
		var steps []string
		watch := func(op func()) string {
			steps = nil
			e.h.at = func(s string) { steps = append(steps, s) }
			op()
			e.h.at = nil
			return strings.Join(steps, "; ")
		}
		e.is("birinçi", watch(func() { e.recalc() }), "begin; lock calc:Payroll; insert "+payrollTable+"; settings")
		e.is("tuzatadigan narsa yöq", watch(func() { e.recalc() }), "")
		if s := watch(e.unpost); !strings.Contains(s, "calc:Payroll") {
			t.Errorf("bekor qiliş qulfsiz: %s", s)
		}
		e.salary = e.newPosted("Accrual", e.accrual("Salary", "2026-10-01", "2026-10-31", "5000000.00"))
		for _, ct := range e.srv.reg().CalculationRegisters["Payroll"].Chart().OrderedTypes() {
			ct.Prorate = false
		}
		if s := watch(e.unpost); strings.Contains(s, "calc:") {
			t.Errorf("ortiqça qulf: %s", s)
		}
	})
}
