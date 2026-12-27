package api

import (
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

// B5: life-cycle fuzz with an independent model. After every operation the balances of both registers (with totals and without)
// at "now", at random dates, turnover and period turnover are compared with the model.

type rvMRow struct {
	kind, wh, item string
	qty, amount    decimal.Decimal
}
type rvMDoc struct {
	id              string
	date            time.Time
	rows            []rvMRow
	posted, deleted bool
	posts           []rvMRow // movements in base
	at              time.Time
}

type rvModel struct{ docs []*rvMDoc }

func (m *rvModel) bal(at *time.Time, from *time.Time) map[string][2]decimal.Decimal {
	out := map[string][2]decimal.Decimal{}
	for _, d := range m.docs {
		if !d.posted || (at != nil && d.at.After(*at)) || (from != nil && d.at.Before(*from)) {
			continue
		}
		for _, r := range d.posts {
			k := r.wh + "|" + r.item
			v := out[k]
			s := decimal.NewFromInt(1)
			if r.kind == "expense" {
				s = s.Neg()
			}
			v[0] = v[0].Add(r.qty.Mul(s))
			v[1] = v[1].Add(r.amount.Mul(s))
			out[k] = v
		}
	}
	return out
}

func rvGetArr(t *testing.T, u string) []map[string]any {
	resp, err := http.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		t.Fatalf("GET %s: %d %s", u, resp.StatusCode, b)
	}
	var a []map[string]any
	if err := json.Unmarshal(b, &a); err != nil {
		t.Fatalf("GET %s: %v %s", u, err, b)
	}
	return a
}

func rvKey(m map[string]any) string {
	k := m["key"].(map[string]any)
	return fmt.Sprint(k["wh"], "|", k["item"])
}

func rvD(v any) decimal.Decimal { return decimal.RequireFromString(v.(string)) }

func (m *rvModel) compare(t *testing.T, base string, at *time.Time, label string) bool {
	want := m.bal(at, nil)
	ok := true
	for _, reg := range []string{"Stock", "Plain"} {
		u := base + "registers/" + reg + "/balances"
		if at != nil {
			u += "?as_of=" + url.QueryEscape(at.Format(time.RFC3339))
		}
		got := map[string][2]decimal.Decimal{}
		for _, r := range rvGetArr(t, u) {
			res := r["resources"].(map[string]any)
			got[rvKey(r)] = [2]decimal.Decimal{rvD(res["qty"]), rvD(res["amount"])}
		}
		for k := range want {
			if g := got[k]; !g[0].Equal(want[k][0]) || !g[1].Equal(want[k][1]) {
				ok = false
				t.Errorf("%s: %s %s at %v: got %v want %v", label, reg, k, at, g, want[k])
			}
		}
		if len(got) != len(want) {
			ok = false
			t.Errorf("%s: %s at %v: keys got %d want %d", label, reg, at, len(got), len(want))
		}
	}
	return ok
}

func (m *rvModel) compareTurnover(t *testing.T, base string, from, to time.Time, label string) {
	open := map[string][2]decimal.Decimal{}
	before := from.Add(-time.Nanosecond)
	open = m.bal(&before, nil)
	cl := m.bal(&to, nil)
	rcv := map[string][2]decimal.Decimal{}
	exp := map[string][2]decimal.Decimal{}
	months := map[string][2]decimal.Decimal{} // month|wh|item -> receipt qty, expense qty
	for _, d := range m.docs {
		if !d.posted || d.at.Before(from) || d.at.After(to) {
			continue
		}
		for _, r := range d.posts {
			k := r.wh + "|" + r.item
			tgt, i := rcv, 0
			if r.kind == "expense" {
				tgt, i = exp, 1
			}
			v := tgt[k]
			v[0], v[1] = v[0].Add(r.qty), v[1].Add(r.amount)
			tgt[k] = v
			mk := d.at.Format("2006-01") + "|" + k
			mv := months[mk]
			mv[i] = mv[i].Add(r.qty)
			months[mk] = mv
		}
	}
	q := "from=" + url.QueryEscape(from.Format(time.RFC3339)) + "&to=" + url.QueryEscape(to.Format(time.RFC3339))
	for _, reg := range []string{"Stock", "Plain"} {
		seen := map[string]bool{}
		for _, r := range rvGetArr(t, base+"registers/"+reg+"/turnover?"+q) {
			k := rvKey(r)
			seen[k] = true
			for name, want := range map[string][2]decimal.Decimal{"opening": open[k], "receipt": rcv[k], "expense": exp[k], "closing": cl[k]} {
				g := r[name].(map[string]any)
				if !rvD(g["qty"]).Equal(want[0]) || !rvD(g["amount"]).Equal(want[1]) {
					t.Errorf("%s: %s turnover %s %s [%v..%v]: got %v want %v", label, reg, k, name, from, to, g, want)
				}
			}
		}
		for _, w := range []map[string][2]decimal.Decimal{open, rcv, exp} {
			for k := range w {
				if !seen[k] {
					t.Errorf("%s: %s turnover: key %s missing", label, reg, k)
				}
			}
		}
		n := 0
		for _, r := range rvGetArr(t, base+"registers/"+reg+"/period-turnover?period=month&by=wh,item&"+q) {
			n++
			w := months[fmt.Sprint(r["period"], "|", rvKey(r))]
			if !rvD(r["receipt"].(map[string]any)["qty"]).Equal(w[0]) || !rvD(r["expense"].(map[string]any)["qty"]).Equal(w[1]) {
				t.Errorf("%s: %s period turnover %v %s: got %v/%v want %v", label, reg, r["period"], rvKey(r), r["receipt"], r["expense"], w)
			}
		}
		if n != len(months) {
			t.Errorf("%s: %s period turnover rows %d want %d", label, reg, n, len(months))
		}
	}
}

func rvRandNum(r *rand.Rand, scale int32, big bool) string {
	switch r.Intn(12) {
	case 0:
		return "0"
	case 1:
		return decimal.New(1, -scale).String()
	case 2:
		return "0.1"
	case 3:
		return "0.2"
	case 4:
		if big {
			return decimal.New(99999999999, 0).Add(decimal.New(r.Int63n(1000), -scale)).String()
		}
	case 5:
		return decimal.New(-r.Int63n(5000), -scale).String()
	}
	return decimal.New(r.Int63n(2000000), -scale).String()
}

func rvFuzz(t *testing.T, b rvBackend, seed int64, steps int) string {
	r := rand.New(rand.NewSource(seed))
	var srv *Server
	ts := b.open(t, rvLoad(t, rvMoveFS(", non_negative: true")), func(s *Server) { srv = s })
	e := &repostEnv{t: t, ts: ts, srv: srv}
	base := ts.URL + "/api/v1/"
	m := &rvModel{}
	var trace strings.Builder
	randDate := func() time.Time {
		ds := []string{"2025-12-31T23:59:59Z", "2026-01-01T00:00:00Z", "2026-01-31T23:59:59Z", "2026-02-01T00:00:00Z", "2026-02-28T23:59:59Z", "2026-03-01T00:00:00Z"}
		if r.Intn(3) == 0 {
			d, _ := time.Parse(time.RFC3339, ds[r.Intn(len(ds))])
			return d
		}
		return time.Date(2026, time.Month(1+r.Intn(4)), 1+r.Intn(28), r.Intn(24), r.Intn(60), 0, 0, time.UTC)
	}
	randRows := func() ([]map[string]any, []rvMRow) {
		var a []map[string]any
		var w []rvMRow
		for n := r.Intn(5); n >= 0; n-- {
			k := "receipt"
			if r.Intn(3) == 0 {
				k = "expense"
			}
			row := rvMRow{kind: k, wh: string(rune('A' + r.Intn(2))), item: string(rune('x' + r.Intn(3)))}
			q, am := rvRandNum(r, 3, k == "receipt"), rvRandNum(r, 2, true)
			row.qty, row.amount = decimal.RequireFromString(q), decimal.RequireFromString(am)
			a = append(a, rvRow(k, row.wh, row.item, q, am))
			w = append(w, row)
		}
		return a, w
	}
	// does `delta` lead to a negative qty on a decreased key?
	short := func(rows []rvMRow, sign int64) bool {
		cur := m.bal(nil, nil)
		d := map[string]decimal.Decimal{}
		for _, x := range rows {
			s := sign
			if x.kind == "expense" {
				s = -s
			}
			d[x.wh+"|"+x.item] = d[x.wh+"|"+x.item].Add(x.qty.Mul(decimal.NewFromInt(s)))
		}
		for k, v := range d {
			if v.IsNegative() && cur[k][0].Add(v).IsNegative() {
				return true
			}
		}
		return false
	}
	for i := 0; i < steps; i++ {
		op := r.Intn(12)
		if len(m.docs) < 3 {
			op = 0
		}
		label := fmt.Sprintf("%s seed %d step %d op %d", b.name, seed, i, op)
		var d *rvMDoc
		if len(m.docs) > 0 {
			d = m.docs[r.Intn(len(m.docs))]
		}
		code := 0
		var body map[string]any
		want := 0
		switch op {
		case 0, 1: // create
			rows, w := randRows()
			nd := &rvMDoc{date: randDate(), rows: w}
			code, body = e.call("POST", "documents/Move", rvBody(nd.date.Format(time.RFC3339), rows...))
			want = 201
			if code == 201 {
				nd.id = body["id"].(string)
				m.docs = append(m.docs, nd)
			}
		case 2, 3, 4: // post
			code, body = e.call("POST", "documents/Move/"+d.id+"/post", map[string]any{})
			switch {
			case d.posted, d.deleted:
				want = 409
			case short(d.rows, 1):
				want = 422
			default:
				want = 200
				d.posted, d.posts, d.at = true, d.rows, d.date
			}
		case 5: // unpost
			code, body = e.call("POST", "documents/Move/"+d.id+"/unpost", nil)
			switch {
			case !d.posted:
				want = 409
			case short(d.posts, -1):
				want = 422
			default:
				want = 204
				d.posted = false
			}
		case 6, 7: // repost edited
			rows, w := randRows()
			dt := randDate()
			code, body = e.call("POST", "documents/Move/"+d.id+"/repost", rvBody(dt.Format(time.RFC3339), rows...))
			if !d.posted {
				want = 409
				break
			}
			// Qoida (2026-12-27 dan): yangi minus eski taʼsiri manfiy bölgan kalitning yakuniy qoldig'i manfiy bölmasin.
			// Joriy qoldiq eski mazmunni öz içiga oladi, şuning uçun yakuniy qoldiq = joriy + (yangi - eski).
			cur := m.bal(nil, nil)
			net := map[string]decimal.Decimal{}
			for sign, list := range map[int64][]rvMRow{1: w, -1: d.posts} {
				for _, x := range list {
					sg := sign
					if x.kind == "expense" {
						sg = -sg
					}
					net[x.wh+"|"+x.item] = net[x.wh+"|"+x.item].Add(x.qty.Mul(decimal.NewFromInt(sg)))
				}
			}
			bad := false
			for k, v := range net {
				if v.IsNegative() && cur[k][0].Add(v).IsNegative() {
					bad = true
				}
			}
			if bad {
				want = 422
				// compensation re-posts the old content; it is refused when the old content itself is short
				d.posted = false
				if short(d.posts, 1) {
					d.posted = false
				} else {
					d.posted = true
				}
			} else {
				want = 200
				d.rows, d.posts, d.date, d.at = w, w, dt, dt
			}
		case 8: // put draft
			rows, w := randRows()
			dt := randDate()
			code, body = e.call("PUT", "documents/Move/"+d.id, rvBody(dt.Format(time.RFC3339), rows...))
			if d.posted {
				want = 409
			} else {
				want = 204
				d.rows, d.date = w, dt
			}
		case 9: // mark
			code, body = e.call("POST", "documents/Move/"+d.id+"/deletion-mark", map[string]any{"deleted": true})
			want = 204
			if d.posted && short(d.posts, -1) {
				want = 422
			} else {
				d.posted, d.deleted = false, true
			}
		case 10: // unmark
			code, body = e.call("POST", "documents/Move/"+d.id+"/deletion-mark", map[string]any{"deleted": false})
			want = 204
			d.deleted = false
		case 11: // trash delete
			code, body = e.call("POST", "trash/delete", map[string]any{"items": []any{map[string]any{"kind": "document", "name": "Move", "id": d.id}}})
			want = 200
			del, _ := body["deleted"].([]any)
			if d.deleted != (len(del) == 1) {
				t.Errorf("%s: trash delete deleted=%v body=%v", label, d.deleted, body)
			}
			if len(del) == 1 {
				m.docs = slices.DeleteFunc(m.docs, func(x *rvMDoc) bool { return x == d })
			}
		}
		fmt.Fprintf(&trace, "%d:%d ", op, code)
		if code != want {
			t.Errorf("%s: code %d want %d body %v", label, code, want, body)
			return trace.String()
		}
		at := randDate()
		if !m.compare(t, base, nil, label) || !m.compare(t, base, &at, label) {
			return trace.String()
		}
		if i%5 == 0 {
			a, b2 := randDate(), randDate()
			if b2.Before(a) {
				a, b2 = b2, a
			}
			m.compareTurnover(t, base, a, b2, label)
		}
		if t.Failed() {
			return trace.String()
		}
		if i%10 == 0 {
			if mm, err := srv.Store.(rvChecker).CheckTotals(t.Context()); err != nil || len(mm) > 0 {
				t.Errorf("%s CheckTotals %v %v", label, mm, err)
				return trace.String()
			}
		}
	}
	return trace.String()
}

func TestReview_LifecycleFuzz(t *testing.T) {
	seeds, steps := 6, 120
	if v, err := strconv.Atoi(os.Getenv("ZZ_SEEDS")); err == nil {
		seeds = v
	}
	if v, err := strconv.Atoi(os.Getenv("ZZ_STEPS")); err == nil {
		steps = v
	}
	first, _ := strconv.Atoi(os.Getenv("ZZ_FIRST"))
	for s := first + 1; s <= first+seeds; s++ {
		var tr []string
		for _, b := range rvBackends() {
			t.Run(fmt.Sprintf("%s_%d", b.name, s), func(t *testing.T) { tr = append(tr, rvFuzz(t, b, int64(s), steps)) })
		}
		if len(tr) == 2 && tr[0] != tr[1] {
			t.Errorf("seed %d: response codes differ\nsqlite   %s\npostgres %s", s, tr[0], tr[1])
		}
	}
}
