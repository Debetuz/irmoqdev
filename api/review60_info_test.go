package api

import (
	"fmt"
	"math/rand"
	"net/http"
	"sort"
	"testing"
	"testing/fstest"
	"time"
)

func rvInfoFS() fstest.MapFS {
	ir := func(name, extra string) *fstest.MapFile {
		return rvFile("kind: information_register\nname: " + name + "\nperiodic: true\n" + extra + "dimensions:\n  - {name: k, type: string, length: 10}\n  - {name: l, type: string, length: 10}\nfields:\n  - {name: v, type: decimal, precision: 18, scale: 2}\n")
	}
	return fstest.MapFS{
		"information_registers/free.yaml": ir("Free", ""),
		"information_registers/rec.yaml":  ir("Rec", "recorder: true\n"),
		"documents/setv.yaml": rvFile(`kind: document
name: SetV
header:
  - {name: note, type: string, length: 20, optional: true}
tabular_sections:
  rows:
    - {name: k, type: string, length: 10}
    - {name: l, type: string, length: 10}
    - {name: v, type: decimal, precision: 18, scale: 2}
post_info_registers: [Rec]
script_inline: |
  for r in rows { records.Rec.add({k: r.k, l: r.l, v: r.v}) }
`),
	}
}

type rvIDoc struct {
	id     string
	at     time.Time
	rows   map[string]string
	posted bool
}

func TestReview_Info(t *testing.T) {
	for seed := int64(1); seed <= 5; seed++ {
		for _, b := range rvBackends() {
			t.Run(fmt.Sprintf("%s_%d", b.name, seed), func(t *testing.T) { rvInfo(t, b, seed) })
		}
	}
}

func rvInfo(t *testing.T, b rvBackend, seed int64) {
	r := rand.New(rand.NewSource(seed))
	var srv *Server
	ts := b.open(t, rvLoad(t, rvInfoFS()), func(s *Server) { srv = s })
	e := &repostEnv{t: t, ts: ts, srv: srv}
	type fk struct {
		k  string
		at time.Time
	}
	free := map[fk]string{}
	var docs []*rvIDoc
	date := func() time.Time {
		if r.Intn(3) == 0 {
			return time.Date(2026, time.Month(1+r.Intn(3)), 1, 0, 0, -r.Intn(2), 0, time.UTC)
		}
		return time.Date(2026, time.Month(1+r.Intn(3)), 1+r.Intn(28), 0, 0, 0, 0, time.UTC)
	}
	key := func() (string, string) { return string(rune('a' + r.Intn(2))), string(rune('p' + r.Intn(2))) }
	val := func() string { return fmt.Sprintf("%d.%02d", r.Intn(1000), r.Intn(100)) }
	rows := func(d *rvIDoc) []map[string]any {
		var out []map[string]any
		for k, v := range d.rows {
			out = append(out, map[string]any{"k": k[:1], "l": k[1:], "v": v})
		}
		return out
	}
	clash := func(d *rvIDoc, at time.Time, rs map[string]string) bool {
		for _, o := range docs {
			if o != d && o.posted && o.at.Equal(at) {
				for k := range rs {
					if _, ok := o.rows[k]; ok {
						return true
					}
				}
			}
		}
		return false
	}
	gen := func() map[string]string {
		m := map[string]string{}
		for n := r.Intn(3); n >= 0; n-- {
			k, l := key()
			m[k+l] = val()
		}
		return m
	}
	slice := func(reg string, at *time.Time) string {
		best := map[string]time.Time{}
		vals := map[string]string{}
		put := func(k string, p time.Time, v string) {
			if at != nil && p.After(*at) {
				return
			}
			if o, ok := best[k]; !ok || p.After(o) {
				best[k], vals[k] = p, v
			}
		}
		if reg == "Free" {
			for f, v := range free {
				put(f.k, f.at, v)
			}
		} else {
			for _, d := range docs {
				if d.posted {
					for k, v := range d.rows {
						put(k, d.at, v)
					}
				}
			}
		}
		var out []string
		for k := range best {
			out = append(out, fmt.Sprint(k, " ", best[k].Format(time.RFC3339), " ", rvD(vals[k]).StringFixed(2)))
		}
		sort.Strings(out)
		return fmt.Sprint(out)
	}
	for i := 0; i < 80 && !t.Failed(); i++ {
		label := fmt.Sprintf("seed %d step %d", seed, i)
		switch op := r.Intn(6); {
		case op < 2:
			k, l := key()
			at, v := date(), val()
			c, body := e.call("POST", "info-registers/Free", map[string]any{"k": k, "l": l, "v": v, "period": at.Format(time.RFC3339)})
			_, dup := free[fk{k + l, at}]
			if (c == 201) == dup || (dup && c != 409) {
				t.Errorf("%s: write %d dup=%v %v", label, c, dup, body)
			}
			if c == 201 {
				free[fk{k + l, at}] = v
			}
		case op == 2 || len(docs) == 0:
			d := &rvIDoc{at: date(), rows: gen()}
			d.id = e.create("documents/SetV", rvBody(d.at.Format(time.RFC3339), rows(d)...))
			c, body := e.call("POST", "documents/SetV/"+d.id+"/post", map[string]any{})
			want := 200
			if clash(d, d.at, d.rows) {
				want = 409
			}
			if c != want {
				t.Errorf("%s: post %d want %d %v", label, c, want, body)
			}
			d.posted = c == 200
			docs = append(docs, d)
		case op == 3:
			d := docs[r.Intn(len(docs))]
			c, body := e.call("POST", "documents/SetV/"+d.id+"/unpost", nil)
			if (c == 204) != d.posted {
				t.Errorf("%s: unpost %d %v", label, c, body)
			}
			d.posted = false
		default:
			d := docs[r.Intn(len(docs))]
			n := &rvIDoc{at: date(), rows: gen()}
			c, body := e.call("POST", "documents/SetV/"+d.id+"/repost", rvBody(n.at.Format(time.RFC3339), rows(n)...))
			want := 409
			if d.posted && !clash(d, n.at, n.rows) {
				want = 200
			}
			if c != want {
				t.Errorf("%s: repost %d want %d %v", label, c, want, body)
			}
			if c == 200 {
				d.at, d.rows = n.at, n.rows
			}
		}
		for _, reg := range []string{"Free", "Rec"} {
			at := date()
			for _, a := range []*time.Time{nil, &at} {
				body := map[string]any{}
				var p any
				if a != nil {
					body["as_of"], p = a.Format(time.RFC3339), a.Format(time.RFC3339)
				}
				_, got := doJSONArray(t, http.MethodPost, ts.URL+"/api/v1/info-registers/"+reg+"/slice-last", body)
				var out []string
				for _, m := range got {
					pt, _ := time.Parse(time.RFC3339, m["period"].(string))
					out = append(out, fmt.Sprint(m["k"], m["l"], " ", pt.UTC().Format(time.RFC3339), " ", m["v"]))
				}
				sort.Strings(out)
				if fmt.Sprint(out) != slice(reg, a) {
					t.Errorf("%s %s at %v: got %v want %v", label, reg, a, out, slice(reg, a))
				}
				asOf := "NULL"
				params := map[string]any{}
				if a != nil {
					asOf, params["A"] = "&A", p
				}
				_, q := e.call("POST", "query", map[string]any{"query": "SELECT s.k AS k, s.l AS l, s.period AS period, s.v AS v FROM InfoRegister." + reg + ".SliceLast(" + asOf + ") AS s", "params": params})
				rs, _ := q["rows"].([]any)
				if len(rs) != len(got) {
					t.Errorf("%s %s query rows %d want %d: %v", label, reg, len(rs), len(got), q)
				}
				out = nil
				for _, x := range rs {
					switch m := x.(type) {
					case []any:
						pt, _ := time.Parse(time.RFC3339, fmt.Sprint(m[2]))
						out = append(out, fmt.Sprint(m[0], m[1], " ", pt.UTC().Format(time.RFC3339), " ", m[3]))
					case map[string]any:
						pt, _ := time.Parse(time.RFC3339, fmt.Sprint(m["period"]))
						out = append(out, fmt.Sprint(m["k"], m["l"], " ", pt.UTC().Format(time.RFC3339), " ", m["v"]))
					}
				}
				sort.Strings(out)
				if fmt.Sprint(out) != slice(reg, a) {
					t.Errorf("%s %s query at %v: got %v want %v", label, reg, a, out, slice(reg, a))
				}
			}
		}
	}
	// lock date and a time zone offset
	e.call("PUT", "settings/lock-date", map[string]any{"date": "2026-01-31"})
	c, body := e.call("POST", "info-registers/Free", map[string]any{"k": "z", "l": "z", "v": "1", "period": "2026-02-01T01:00:00+05:00"})
	if c < 400 {
		t.Errorf("info write into the closed period allowed: %v", body)
	}
	c, body = e.call("POST", "info-registers/Free/import", map[string]any{"rows": []any{map[string]any{"k": "z", "l": "z", "v": "1", "period": "2026-02-01T01:00:00+05:00"}, map[string]any{"k": "z", "l": "z", "v": "1", "period": "2026-01-20"}}})
	t.Logf("import: %d %v", c, body)
	for _, m := range rvDump(t, srv, "info_free") {
		if m["k"] == "z" {
			t.Errorf("row in a closed period: %v", m)
		}
	}
}
