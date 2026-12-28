package api

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"testing"
	"testing/fstest"
	"time"

	"github.com/shopspring/decimal"
)

func rvLedgerFS() fstest.MapFS {
	cat := func(n string) *fstest.MapFile {
		return rvFile("kind: catalog\nname: " + n + "\nattributes:\n  - {name: title, type: string, length: 50}\n")
	}
	return fstest.MapFS{
		"catalogs/items.yaml":               cat("Items"),
		"catalogs/cust.yaml":                cat("Cust"),
		"subconto_types/items.yaml":         rvFile("kind: subconto_type\nname: Items\nallowed_refs: [Catalog.Items]\n"),
		"subconto_types/cust.yaml":          rvFile("kind: subconto_type\nname: Cust\nallowed_refs: [Catalog.Cust]\n"),
		"charts/main.yaml":                  rvFile("kind: chart_of_accounts\nname: Main\naccounts:\n  - {name: a1, code: \"1000\", title: A1, required_subconto: [Items]}\n  - {name: a2, code: \"2000\", title: A2, required_subconto: [Items, Cust]}\n  - {name: a3, code: \"3000\", title: A3}\n  - {name: a4, code: \"4000\", title: A4}\n"),
		"charts/ifrs.yaml":                  rvFile("kind: chart_of_accounts\nname: IFRS\naccounts:\n  - {name: b1, code: \"1\", title: B1, required_subconto: [Items]}\n  - {name: b3, code: \"3\", title: B3}\n"),
		"accounting_registers/j.yaml":       rvFile("kind: accounting_register\nname: J\nchart: Main\ntotals: {enabled: true}\nresources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\nattributes:\n  - {name: note, type: string, length: 30, optional: true}\n"),
		"accounting_registers/ji.yaml":      rvFile("kind: accounting_register\nname: JI\nchart: IFRS\ntotals: {enabled: true}\nresources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n"),
		"chart_of_accounts_mappings/m.yaml": rvFile("kind: chart_of_accounts_mapping\nname: M\nsource_chart: Main\ntarget_chart: IFRS\nentries:\n  - {source: [a1, a2], target: b1}\n  - {source: [a3, a4], target: b3}\n"),
		"documents/op.yaml": rvFile(`kind: document
name: Op
header:
  - {name: note, type: string, length: 20, optional: true}
tabular_sections:
  rows:
    - {name: dt, type: string, length: 10}
    - {name: ct, type: string, length: 10}
    - {name: i, type: ref, ref: Catalog.Items}
    - {name: c, type: ref, ref: Catalog.Cust}
    - {name: amount, type: decimal, precision: 24, scale: 6}
    - {name: note, type: string, length: 30, optional: true}
post_ledgers: [J]
script_inline: |
  sub := func(a, r) { if a == "a1" { return {Items: r.i} }; if a == "a2" { return {Items: r.i, Cust: r.c} }; return {} }
  for r in rows {
      m := {debit: r.dt, credit: r.ct, subconto_dt: sub(r.dt, r), subconto_ct: sub(r.ct, r), amount: r.amount}
      if r.note != undefined && r.note != "" { m.note = r.note }
      entries.J.add(m)
  }
`),
	}
}

type rvLEnv struct {
	*repostEnv
	items, cust []string
	acc         map[string]string
}

func rvLedgerEnv(t *testing.T, b rvBackend) *rvLEnv { return rvLedgerEnvFS(t, b, nil, nil) }

func rvLedgerEnvFS(t *testing.T, b rvBackend, mod func(*Server), files map[string]string) *rvLEnv {
	var srv *Server
	fs := rvLedgerFS()
	for name, text := range files {
		fs[name] = rvFile(text)
	}
	ts := b.open(t, rvLoad(t, fs), func(s *Server) {
		if srv = s; mod != nil {
			mod(s)
		}
	})
	e := &rvLEnv{repostEnv: &repostEnv{t: t, ts: ts, srv: srv}, acc: map[string]string{}}
	for i := 0; i < 2; i++ {
		e.items = append(e.items, e.create("catalogs/Items", map[string]any{"title": fmt.Sprint("i", i)}))
		e.cust = append(e.cust, e.create("catalogs/Cust", map[string]any{"title": fmt.Sprint("c", i)}))
	}
	for _, ch := range []string{"Main", "IFRS"} {
		for _, a := range rvGetArr(t, ts.URL+"/api/v1/charts/"+ch) {
			e.acc[a["id"].(string)] = a["name"].(string)
		}
	}
	return e
}

func (e *rvLEnv) row(dt, ct string, i, c int, amount string) map[string]any {
	return map[string]any{"dt": dt, "ct": ct, "i": e.items[i], "c": e.cust[c], "amount": amount}
}

func (e *rvLEnv) checkTotals(label string) {
	mm, err := e.srv.Store.(rvChecker).CheckTotals(e.t.Context())
	if err != nil || len(mm) > 0 {
		e.t.Errorf("%s: CheckTotals %v %+v", label, err, mm)
	}
}

// F1/F2 on the ledger; residue after unpost
func TestReview_LedgerScaleAndAttr(t *testing.T) {
	for _, b := range rvBackends() {
		t.Run(b.name, func(t *testing.T) {
			e := rvLedgerEnv(t, b)
			post := func(rows ...map[string]any) (string, int) {
				id := e.create("documents/Op", rvBody("2026-03-01T10:00:00Z", rows...))
				c, r := e.call("POST", "documents/Op/"+id+"/post", map[string]any{})
				if c != 200 {
					t.Logf("post: %d %v", c, r)
				}
				return id, c
			}
			post(e.row("a3", "a4", 0, 0, "100"))
			id, _ := post(e.row("a3", "a4", 0, 0, "3.333333"), e.row("a3", "a4", 0, 0, "3.333333"), e.row("a3", "a4", 0, 0, "3.333334"))
			bal := func() any {
				_, a := doJSONArray(t, http.MethodPost, e.ts.URL+"/api/v1/ledgers/J/balances", map[string]any{"resources": []string{"amount"}, "accounts": []string{"a3", "a4"}})
				return a
			}
			var sum decimal.Decimal
			for _, m := range rvDump(t, e.srv, "ledger_j") {
				sum = sum.Add(decimal.RequireFromString(fmt.Sprint(m["amount"])))
			}
			t.Logf("sum of entries %s; API balance %v", sum, bal())
			e.checkTotals("after post")
			c, _ := e.call("POST", "documents/Op/"+id+"/unpost", nil)
			t.Logf("unpost %d; must be 100.00: %v", c, bal())
			e.checkTotals("after unpost")
			r1, r2 := e.row("a3", "a4", 0, 0, "1"), e.row("a3", "a4", 0, 0, "1")
			r2["note"] = "keepme"
			_, c = post(r1, r2)
			t.Logf("note on the second entry only: post %d", c)
			for _, m := range rvDump(t, e.srv, "ledger_j") {
				if m["note"] == "keepme" {
					t.Log("note stored")
				}
			}
		})
	}
}

func TestReview_RegisterResidue(t *testing.T) {
	for _, b := range rvBackends() {
		t.Run(b.name, func(t *testing.T) {
			var srv *Server
			ts := b.open(t, rvLoad(t, rvMoveFS("")), func(s *Server) { srv = s })
			e := &repostEnv{t: t, ts: ts, srv: srv}
			post := func(rows ...map[string]any) string {
				id := e.create("documents/Move", rvBody("2026-03-01T10:00:00Z", rows...))
				if c, r := e.call("POST", "documents/Move/"+id+"/post", map[string]any{}); c != 200 {
					t.Fatal(c, r)
				}
				return id
			}
			post(rvRow("receipt", "A", "x", "10", "100"))
			for i := 0; i < 10; i++ {
				id := post(rvRow("receipt", "A", "x", "3.333333", "3.333333"), rvRow("receipt", "A", "x", "3.333333", "3.333333"), rvRow("receipt", "A", "x", "3.333334", "3.333334"))
				if c, _ := e.call("POST", "documents/Move/"+id+"/unpost", nil); c != 204 {
					t.Fatal(c)
				}
			}
			for _, reg := range []string{"Stock", "Plain"} {
				t.Logf("only receipt 10/100 is posted; %s shows %v", reg, rvGetArr(t, ts.URL+"/api/v1/registers/"+reg+"/balances"))
			}
			if mm, _ := srv.Store.(rvChecker).CheckTotals(t.Context()); len(mm) > 0 {
				t.Errorf("CheckTotals %+v", mm)
			}
		})
	}
}

type rvLRow struct {
	dt, ct string
	i, c   int
	am     decimal.Decimal
}
type rvLDoc struct {
	id     string
	at     time.Time
	rows   []rvLRow
	posted bool
}

func TestReview_LedgerFuzz(t *testing.T) {
	for seed := int64(1); seed <= 8; seed++ {
		for _, b := range rvBackends() {
			t.Run(fmt.Sprintf("%s_%d", b.name, seed), func(t *testing.T) { rvLedgerFuzz(t, b, seed, 80) })
		}
	}
}

func rvLedgerFuzz(t *testing.T, b rvBackend, seed int64, steps int) {
	r := rand.New(rand.NewSource(seed))
	e := rvLedgerEnv(t, b)
	var docs []*rvLDoc
	date := func() time.Time {
		if r.Intn(3) == 0 {
			return time.Date(2026, time.Month(1+r.Intn(4)), 1, 0, 0, -r.Intn(2), 0, time.UTC)
		}
		return time.Date(2026, time.Month(1+r.Intn(4)), 1+r.Intn(28), r.Intn(24), 0, 0, 0, time.UTC)
	}
	mkRows := func() ([]map[string]any, []rvLRow) {
		var a []map[string]any
		var w []rvLRow
		for n := r.Intn(4); n >= 0; n-- {
			x := rvLRow{dt: fmt.Sprint("a", 1+r.Intn(4)), ct: fmt.Sprint("a", 1+r.Intn(4)), i: r.Intn(2), c: r.Intn(2)}
			am := rvRandNum(r, 2, true)
			x.am = decimal.RequireFromString(am)
			w = append(w, x)
			a = append(a, e.row(x.dt, x.ct, x.i, x.c, am))
		}
		return a, w
	}
	idx := map[string]string{}
	for i, id := range e.items {
		idx[id] = fmt.Sprint("i", i)
	}
	for i, id := range e.cust {
		idx[id] = fmt.Sprint("c", i)
	}
	sub := func(a string, x rvLRow) string {
		switch a {
		case "a1", "b1":
			return fmt.Sprint("i", x.i)
		case "a2":
			return fmt.Sprint("i", x.i, "c", x.c)
		}
		return ""
	}
	origDt := func(a string, x rvLRow) string { return sub(a, x) } // the product keeps the source subconto on the target account
	mapped := map[string]string{"a1": "b1", "a2": "b1", "a3": "b3", "a4": "b3"}
	check := func(ledger, label string) {
		from, to := date(), date()
		if to.Before(from) {
			from, to = to, from
		}
		type q [4]decimal.Decimal // opening, debit, credit, closing
		want := map[string]*q{}
		add := func(a, sa string, x rvLRow, at time.Time, s int64) {
			k := a + ":" + origDt(sa, x)
			if at.After(to) {
				return
			}
			v := want[k]
			if v == nil {
				v = &q{}
				want[k] = v
			}
			am := x.am.Mul(decimal.NewFromInt(s))
			switch {
			case at.Before(from):
				v[0] = v[0].Add(am)
			case s > 0:
				v[1] = v[1].Add(x.am)
			default:
				v[2] = v[2].Add(x.am)
			}
			v[3] = v[3].Add(am)
		}
		for _, d := range docs {
			if !d.posted {
				continue
			}
			for _, x := range d.rows {
				dt, ct := x.dt, x.ct
				if ledger == "JI" {
					dt, ct = mapped[dt], mapped[ct]
				}
				add(dt, x.dt, x, d.at, 1)
				add(ct, x.ct, x, d.at, -1)
			}
		}
		by := []string{"Items", "Cust"}
		_, rows := doJSONArray(t, http.MethodPost, e.ts.URL+"/api/v1/ledgers/"+ledger+"/turnover", map[string]any{"by": by, "from": from.Format(time.RFC3339), "to": to.Format(time.RFC3339)})
		n := 0
		sd, sc := decimal.Zero, decimal.Zero
		for _, row := range rows {
			a := e.acc[row["account"].(string)]
			s := row["subconto"].(map[string]any)
			k := a + ":"
			if v, ok := s["Items"].(string); ok && v != "" {
				k += idx[v]
			}
			if v, ok := s["Cust"].(string); ok && v != "" {
				k += idx[v]
			}
			n++
			w := want[k]
			if w == nil {
				t.Errorf("%s %s: unexpected %s %v", label, ledger, k, row)
				continue
			}
			for i, f := range []string{"opening", "debit", "credit", "closing"} {
				g := rvD(row[f].(map[string]any)["amount"])
				if !g.Equal(w[i]) {
					t.Errorf("%s %s %s %s: got %s want %s", label, ledger, k, f, g, w[i])
				}
			}
			sd = sd.Add(rvD(row["debit"].(map[string]any)["amount"]))
			sc = sc.Add(rvD(row["credit"].(map[string]any)["amount"]))
		}
		if n != len(want) {
			j, _ := json.Marshal(rows)
			t.Errorf("%s %s: rows %d want %d: %s", label, ledger, n, len(want), j)
		}
		if !sd.Equal(sc) {
			t.Errorf("%s %s: debit %s != credit %s", label, ledger, sd, sc)
		}
	}
	for i := 0; i < steps && !t.Failed(); i++ {
		op := r.Intn(8)
		if len(docs) < 3 {
			op = 0
		}
		label := fmt.Sprintf("seed %d step %d op %d", seed, i, op)
		var d *rvLDoc
		if len(docs) > 0 {
			d = docs[r.Intn(len(docs))]
		}
		switch op {
		case 0, 1:
			a, w := mkRows()
			at := date()
			docs = append(docs, &rvLDoc{id: e.create("documents/Op", rvBody(at.Format(time.RFC3339), a...)), at: at, rows: w})
		case 2, 3, 4:
			c, body := e.call("POST", "documents/Op/"+d.id+"/post", map[string]any{})
			if (c == 200) == d.posted {
				t.Errorf("%s: post %d %v", label, c, body)
			}
			d.posted = true
		case 5:
			c, body := e.call("POST", "documents/Op/"+d.id+"/unpost", nil)
			if (c == 204) != d.posted {
				if body["code"] == "sequence_broken" || c == 409 { // later entries on the same side
					t.Logf("%s: unpost %d %v", label, c, body["code"])
					break
				}
				t.Errorf("%s: unpost %d %v", label, c, body)
			}
			d.posted = false
		case 6:
			a, w := mkRows()
			at := date()
			c, body := e.call("POST", "documents/Op/"+d.id+"/repost", rvBody(at.Format(time.RFC3339), a...))
			if (c == 200) != d.posted {
				t.Errorf("%s: repost %d %v", label, c, body)
			}
			if c == 200 {
				d.rows, d.at = w, at
			}
		case 7:
			c, body := e.call("POST", "chart-mappings/M/materialize", map[string]any{"ledger": "J", "into": "JI"})
			if c != 200 {
				t.Errorf("%s: materialize %d %v", label, c, body)
			}
			check("JI", label)
		}
		check("J", label)
		if i%8 == 0 {
			e.checkTotals(label)
		}
	}
}
