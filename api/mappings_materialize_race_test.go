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

// Mapping natijasini yoziş va manba hujjatini özgartiriş bir vaqtga tuşsa (O33), nişon registrda manbada yöq summa qolmaydi.

type mapEnv struct {
	*repostEnv
	h        *stepStore
	supplier string
	acc      map[string]string // kod -> ID
	id       string            // ötkazilgan xarajat, 10.00
}

func eachMapping(t *testing.T, run func(t *testing.T, e *mapEnv, pg bool)) {
	for _, b := range rvBackends() {
		t.Run(b.name, func(t *testing.T) {
			var srv *Server
			h := &stepStore{}
			ts := b.open(t, demoSchema(t), func(s *Server) { srv = s; h.wrap(s) })
			e := &mapEnv{repostEnv: &repostEnv{t: t, ts: ts, srv: srv}, h: h, acc: map[string]string{}}
			e.supplier = demoCounterparty(t, ts, "K")
			_, accs := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/charts/Main", nil)
			for _, a := range accs {
				e.acc[a["code"].(string)] = a["id"].(string)
			}
			e.id = e.expense("9410", "10.00")
			run(t, e, b.name == "postgres")
		})
	}
}

func (e *mapEnv) header(acc, amount string) map[string]any {
	return map[string]any{"header": map[string]any{"supplier": e.supplier, "account": e.acc[acc], "amount": amount, "note": "n", "date": "2026-01-05T09:00:00Z"}, "sections": map[string]any{}}
}

func (e *mapEnv) expense(acc, amount string) string {
	return e.newPosted("Expense", e.header(acc, amount))
}

func (e *mapEnv) materialize() map[string]any {
	e.t.Helper()
	return e.ok("POST", "chart-mappings/NationalToIFRS/materialize", map[string]any{"ledger": "Journal", "into": "JournalIFRS"})
}

// amounts - registrdagi summalar, saralangan.
func (e *mapEnv) amounts(ledger string) string {
	e.t.Helper()
	recs, err := e.h.Engine.Find(e.t.Context(), storage.Query{Table: postgres.LedgerTable(ledger)})
	if err != nil {
		e.t.Fatal(err)
	}
	var out []string
	for _, r := range recs {
		out = append(out, fmt.Sprint(r.Fields["amount"]))
	}
	slices.Sort(out)
	return strings.Join(out, " ")
}

// fire - amal paytida step qadamida fn bajarilganini tekşiradi.
func (e *mapEnv) fire(step string, fn, op func()) {
	e.t.Helper()
	fired := e.h.once(step, fn)
	op()
	if e.h.at = nil; !fired.Load() {
		e.t.Fatalf("tuzoq işlamadi: %q", step)
	}
}

func (e *mapEnv) edit(acc, amount string) {
	e.ok("POST", "documents/Expense/"+e.id+"/repost", e.header(acc, amount))
}

func (e *mapEnv) unpost() {
	e.t.Helper()
	if c, r := e.call("POST", "documents/Expense/"+e.id+"/unpost", nil); c != http.StatusNoContent {
		e.t.Errorf("bekor qiliş: %d %v", c, r)
	}
}

// Manba öqilgandan keyin, hisob qulfidan oldin hujjat özgardi: nişonga yangi holat yoziladi.
func TestMappingMaterialize_SourceChanged(t *testing.T) {
	for _, c := range []struct {
		name, source string
		change       func(e *mapEnv)
	}{
		{"summa", "20.00", func(e *mapEnv) { e.edit("9410", "20.00") }},
		{"hisob", "20.00", func(e *mapEnv) { e.edit("9420", "20.00") }},
		{"bekor qilindi", "", func(e *mapEnv) { e.unpost() }},
		{"yangi hujjat", "10.00 7.00", func(e *mapEnv) { e.expense("9420", "7.00") }},
	} {
		t.Run(c.name, func(t *testing.T) {
			eachMapping(t, func(t *testing.T, e *mapEnv, pg bool) {
				step := "begin" // SQLite: tranzaksiya oçilgaç boşqa yozuvçi kutadi
				if pg {
					step = "lock ledger:"
				}
				e.fire(step, func() { c.change(e) }, func() { e.materialize() })
				e.is("manba", e.amounts("Journal"), c.source)
				e.is("nişon", e.amounts("JournalIFRS"), c.source)
			})
		})
	}
}

// Mapping natijani yozayotganda bekor qilingan hujjat uning tugaşini kutadi va yozilgan qatorni ham öçiradi. Hisobi birinçi
// öqişda hali yöq bölgan hujjat ham (kalitlar töldirilib, tranzaksiya boşidan boşlangan).
func TestMappingMaterialize_HoldsSource(t *testing.T) {
	pgOnly(t)
	eachMapping(t, func(t *testing.T, e *mapEnv, pg bool) {
		if !pg { // SQLite'da yozuvçi bitta
			return
		}
		db, _ := storeDB(&Server{Store: e.h.Engine})
		for _, late := range []bool{false, true} {
			if late {
				e.is("manba", e.amounts("Journal"), "")
			}
			var added, fired bool
			done := make(chan struct{})
			e.h.at = func(step string) {
				switch at := e.h.at; {
				case late && !added && step == "begin":
					added, e.h.at = true, nil
					e.id = e.expense("9420", "7.00")
					e.h.at = at
				case !fired && step == "insert "+postgres.LedgerTable("JournalIFRS"):
					fired, e.h.at = true, nil
					go func() { defer close(done); e.unpost() }()
					waitBlocked(t, db, 1)
				}
			}
			e.materialize()
			if e.h.at = nil; !fired || added != late {
				t.Fatalf("tuzoq işlamadi: %v %v", fired, added)
			}
			<-done
			e.is("nişon", e.amounts("JournalIFRS"), "")
		}
	})
}

// Bekor qiliş, belgilaş va tahrir nişon qatorlarini qulfdan oldin öqiydi. Orada mapping yozgan bölsa, qator baribir öçadi.
func TestUnpost_MappingWrittenMeanwhile(t *testing.T) {
	for _, c := range []struct {
		name   string
		inTx   bool // amal boşidan oxirigaça bitta tranzaksiyada: SQLite'da oraga heç kim kirmaydi
		source string
		op     func(e *mapEnv)
	}{
		{"bekor qiliş", false, "", func(e *mapEnv) { e.unpost() }},
		{"öçirişga belgilaş", false, "", func(e *mapEnv) {
			if c, r := e.call("POST", "documents/Expense/"+e.id+"/deletion-mark", map[string]any{"deleted": true}); c >= 300 {
				e.t.Errorf("belgilaş: %d %v", c, r)
			}
		}},
		{"tahrir", true, "20.00", func(e *mapEnv) { e.edit("9410", "20.00") }},
	} {
		t.Run(c.name, func(t *testing.T) {
			eachMapping(t, func(t *testing.T, e *mapEnv, pg bool) {
				steps := []string{"begin"}
				if pg {
					steps = append(steps, "lock ledger:")
				}
				if c.inTx {
					steps = steps[1:]
				}
				for _, step := range steps {
					e.id = e.expense("9410", "10.00")
					e.fire(step, func() { e.materialize() }, func() { c.op(e) })
					recs, err := e.h.Engine.Find(t.Context(), storage.Query{Table: postgres.LedgerTable("JournalIFRS"), Where: []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: e.id}}})
					if err != nil || len(recs) != 0 {
						t.Errorf("%s: nişonda egasiz qator: %d %v", step, len(recs), err)
					}
					e.materialize()
					e.is(step+": qayta yozilgaç", e.amounts("JournalIFRS"), e.amounts("Journal"))
				}
			})
		})
	}
}

// Yangi nişon hisobi boşqa amalda band: bekor qiliş qulflarni uşlab turib kutmaydi, boşidan boşlab hammasini tartib bilan oladi.
func TestUnpost_MappingKeyBusy(t *testing.T) {
	pgOnly(t)
	eachMapping(t, func(t *testing.T, e *mapEnv, pg bool) {
		if !pg {
			return
		}
		db, _ := storeDB(&Server{Store: e.h.Engine})
		var begins, locks int
		released := make(chan struct{})
		e.h.at = func(step string) {
			if step == "begin" {
				begins++
			}
			if !strings.HasPrefix(step, "lock ledger:") {
				return
			}
			if locks++; locks != 1 {
				return
			}
			at := e.h.at
			e.h.at = nil
			e.materialize()
			e.h.at = at
			recs, err := e.h.Engine.Find(t.Context(), storage.Query{Table: postgres.LedgerTable("JournalIFRS")})
			if err != nil || len(recs) != 1 {
				t.Errorf("nişon: %d %v", len(recs), err)
				return
			}
			tx, err := e.h.Engine.BeginTx(t.Context())
			if err == nil {
				err = tx.Lock(t.Context(), []storage.LockKey{{Register: "ledger:JournalIFRS", Key: storage.BalanceKey{Dims: map[string]any{"account": recs[0].Fields["credit_account"]}}}})
			}
			if err != nil {
				t.Error(err)
				return
			}
			go func() {
				defer close(released)
				waitBlocked(t, db, 1)
				_ = tx.Rollback(t.Context())
			}()
		}
		e.unpost()
		e.h.at = nil
		<-released
		e.is("tranzaksiya va qulflar", fmt.Sprint(begins, " ", locks), "2 2")
		e.is("nişon", e.amounts("JournalIFRS"), "")
		log, err := e.h.ListUnpostLog(t.Context(), storage.UnpostLogQuery{})
		if err != nil || len(log) != 1 || len(log[0].Rows[postgres.LedgerTable("JournalIFRS")]) != 1 {
			t.Errorf("bekor qiliş izi: %+v %v", log, err)
		}
	})
}

// Qayta yozişda özgarmagan qatorga tegilmaydi (ID si qoladi), tarjimadan farq qilgani esa ustunidan qatʼi nazar almaştiriladi.
func TestMappingMaterialize_RewritesOnlyChanged(t *testing.T) {
	eachMapping(t, func(t *testing.T, e *mapEnv, pg bool) {
		db, _ := storeDB(&Server{Store: e.h.Engine})
		table := postgres.LedgerTable("JournalIFRS")
		row := func(id string) storage.Record {
			t.Helper()
			recs, err := e.h.Engine.Find(t.Context(), storage.Query{Table: table, Where: []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: id}}})
			if err != nil || len(recs) != 1 {
				t.Fatalf("nişon: %d %v", len(recs), err)
			}
			return recs[0]
		}
		other := e.expense("9420", "7.00")
		e.materialize()
		kept, first := row(other), row(e.id)
		for col, value := range map[string]any{"amount": "99.00", "line_no": 5, "debit_account": first.Fields["credit_account"], "subconto_ct": "{}", "period": "2026-01-06T09:00:00.000000Z", "": nil} {
			was := row(e.id)
			if col != "" {
				if _, err := db.Exec("UPDATE "+table+" SET "+col+" = $1 WHERE recorder_id = $2", value, e.id); err != nil {
					t.Fatal(err)
				}
			}
			r := e.materialize()
			e.is(col+": javob", fmt.Sprint(r["written"], " ", r["replaced"]), "2 2")
			now := row(e.id)
			if (now.ID != was.ID) != (col != "") {
				t.Errorf("%q: qator almaşgani %v", col, now.ID != was.ID)
			}
			for _, c := range []string{"amount", "line_no", "debit_account", "credit_account", "subconto_dt", "subconto_ct", "period"} {
				if got, want := fmt.Sprint(now.Fields[c]), fmt.Sprint(first.Fields[c]); got != want {
					t.Errorf("%q: %s = %s, kutilgan %s", col, c, got, want)
				}
			}
			if row(other).ID != kept.ID {
				t.Errorf("%q: özgarmagan hujjat qatori qayta yozildi", col)
			}
		}
	})
}

// Yopilgan davrga tuşadigan bitta qator ham yozişni töxtatadi (eng erta sana qaraladi); davr keyinroqdan berilsa yoziladi.
func TestMappingMaterialize_LockDate(t *testing.T) {
	eachMapping(t, func(t *testing.T, e *mapEnv, pg bool) {
		march := e.header("9420", "7.00")
		march["header"].(map[string]any)["date"] = "2026-03-05T09:00:00Z"
		e.newPosted("Expense", march)
		e.ok("PUT", "settings/lock-date", map[string]any{"date": "2026-01-31"})
		body := map[string]any{"ledger": "Journal", "into": "JournalIFRS"}
		if c, r := e.call("POST", "chart-mappings/NationalToIFRS/materialize", body); c != http.StatusConflict || r["code"] != "period_locked" {
			t.Errorf("yopilgan davr: %d %v", c, r)
		}
		e.is("rad etilgaç", e.amounts("JournalIFRS"), "")
		body["from"] = "2026-02-01T00:00:00Z"
		e.ok("POST", "chart-mappings/NationalToIFRS/materialize", body)
		e.is("fevraldan", e.amounts("JournalIFRS"), "7.00")
	})
}
