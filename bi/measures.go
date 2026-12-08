package bi

import (
	"fmt"
	"strings"

	"github.com/Debetuz/irmoqdev/formula"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/query"
)

// Ko'rsatkich turlari:
//   - kindSQL     - agregat ifoda so'rov tilida (`SUM(revenue)`, `SHARE(SUM(revenue))`, `RUNNING(COUNT(*))`);
//     SHARE va RUNNING so'rov tilida yo'q - shu yerda oyna funksiyasiga ögiriladi.
//   - kindShift   - vaqt funksiyasi boşqa SQL ko'rsatkiç ustida: `PREV_YEAR(revenue)`, `PREV_PERIOD(revenue)`,
//     `YTD(revenue)`; surilgan davr bilan alohida sörov, natija kalit böyiça qo'şiladi.
//   - kindDerived - boşqa ko'rsatkiçlar ustida arifmetika (`revenue - revenue_py`, `round(a / b * 100, 1)`),
//     Go'da aniq decimal bilan (formula paketi).
type measureKind int

const (
	kindSQL measureKind = iota
	kindShift
	kindDerived
)

var shiftFuncs = map[string]bool{"PREV_YEAR": true, "PREV_PERIOD": true, "YTD": true}

type measure struct {
	def   *metadata.MeasureDef
	kind  measureKind
	ast   query.Expr    // kindSQL
	shift string        // kindShift: PREV_YEAR | PREV_PERIOD | YTD
	base  string        // kindShift: SQL ko'rsatkiç nomi
	form  *formula.Expr // kindDerived
	refs  []string      // kindDerived: ko'rsatkiç nomlari
}

// model — tekşirilgan dataset ko'rsatkiçlari.
type model struct {
	ds       *metadata.DatasetDef
	measures map[string]*measure
}

func compileModel(ds *metadata.DatasetDef) (*model, error) {
	m := &model{ds: ds, measures: map[string]*measure{}}
	names := map[string]bool{}
	for _, d := range ds.Measures {
		names[d.Name] = true
	}
	for i := range ds.Measures {
		d := &ds.Measures[i]
		mm, err := classify(d, names)
		if err != nil {
			return nil, fmt.Errorf("ko'rsatkiç %s: %w", d.Name, err)
		}
		m.measures[d.Name] = mm
	}
	for _, mm := range m.measures {
		switch mm.kind {
		case kindShift:
			b, ok := m.measures[mm.base]
			if !ok || b.kind != kindSQL {
				return nil, fmt.Errorf("ko'rsatkiç %s: %s(...) argumenti agregat ko'rsatkiç nomi bo'lishi kerak", mm.def.Name, mm.shift)
			}
			if ds.DateField == "" {
				return nil, fmt.Errorf("ko'rsatkiç %s: %s uchun dataset'da date_field kerak", mm.def.Name, mm.shift)
			}
		case kindDerived:
			for _, r := range mm.refs {
				if _, ok := m.measures[r]; !ok {
					return nil, fmt.Errorf("ko'rsatkiç %s: %q noma'lum ko'rsatkiç", mm.def.Name, r)
				}
			}
		}
	}
	// Hosila ko'rsatkiçlarda halqa yo'q.
	state := map[string]int{}
	var visit func(n string, path []string) error
	visit = func(n string, path []string) error {
		switch state[n] {
		case 1:
			return fmt.Errorf("ko'rsatkiçlar halqasi: %s -> %s", strings.Join(path, " -> "), n)
		case 2:
			return nil
		}
		state[n] = 1
		for _, r := range m.measures[n].refs {
			if err := visit(r, append(path, n)); err != nil {
				return err
			}
		}
		state[n] = 2
		return nil
	}
	for _, d := range ds.Measures {
		if err := visit(d.Name, nil); err != nil {
			return nil, err
		}
	}
	return m, nil
}

func classify(d *metadata.MeasureDef, names map[string]bool) (*measure, error) {
	e, err := query.ParseExpr(d.Expr)
	if err != nil {
		return nil, err
	}
	if c, ok := e.(*query.Call); ok && shiftFuncs[strings.ToUpper(c.Name)] {
		if len(c.Args) != 1 || c.Over != nil {
			return nil, fmt.Errorf("%s(ko'rsatkiç) - bitta argument", strings.ToUpper(c.Name))
		}
		p, ok := c.Args[0].(*query.Path)
		if !ok || len(p.Parts) != 1 || !names[p.Parts[0]] {
			return nil, fmt.Errorf("%s argumenti ko'rsatkiç nomi bo'lishi kerak", strings.ToUpper(c.Name))
		}
		return &measure{def: d, kind: kindShift, shift: strings.ToUpper(c.Name), base: p.Parts[0]}, nil
	}
	if !query.ContainsAgg(e) && refsMeasure(e, names) {
		f, err := formula.Parse(d.Expr)
		if err != nil {
			return nil, fmt.Errorf("ko'rsatkiçlar ustida faqat arifmetika (+ - * /, round, abs, min, max): %w", err)
		}
		mm := &measure{def: d, kind: kindDerived, form: f}
		for _, r := range f.Refs() {
			if r.Section != "" || !names[r.Name] {
				return nil, fmt.Errorf("%q ko'rsatkiç emas: hosila ko'rsatkiç faqat boşqa ko'rsatkiçlarni işlatadi", r.Name)
			}
			mm.refs = append(mm.refs, r.Name)
		}
		return mm, nil
	}
	if !query.ContainsAgg(e) {
		return nil, fmt.Errorf("agregat kerak (SUM, COUNT, MIN, MAX, AVG), masalan SUM(%s)", d.Expr)
	}
	if query.ContainsWindow(e) {
		return nil, fmt.Errorf("OVER ko'rsatkiçda yozilmaydi - SHARE(...) yoki RUNNING(...) işlating")
	}
	return &measure{def: d, kind: kindSQL, ast: e}, nil
}

// refsMeasure — ifodada ko'rsatkiç nomi (bir qismli yo'l) bormi.
func refsMeasure(e query.Expr, names map[string]bool) bool {
	found := false
	walk(e, func(x query.Expr) {
		if p, ok := x.(*query.Path); ok && len(p.Parts) == 1 && names[p.Parts[0]] {
			found = true
		}
	})
	return found
}

func walk(e query.Expr, fn func(query.Expr)) {
	if e == nil {
		return
	}
	fn(e)
	switch x := e.(type) {
	case *query.Call:
		for _, a := range x.Args {
			walk(a, fn)
		}
	case *query.Binary:
		walk(x.L, fn)
		walk(x.R, fn)
	case *query.Unary:
		walk(x.X, fn)
	case *query.Case:
		walk(x.Operand, fn)
		for _, w := range x.Whens {
			walk(w.Cond, fn)
			walk(w.Then, fn)
		}
		walk(x.Else, fn)
	case *query.Cast:
		walk(x.X, fn)
	}
}

// rewrite — SHARE(x) -> CASE WHEN SUM(x) OVER () = 0 THEN NULL ELSE x / SUM(x) OVER () END;
// RUNNING(x) -> SUM(x) OVER (PARTITION BY qolgan ölçovlar ORDER BY birinçi ölçov).
func rewrite(e query.Expr, dims []query.Expr) query.Expr {
	switch x := e.(type) {
	case *query.Call:
		args := make([]query.Expr, len(x.Args))
		for i, a := range x.Args {
			args[i] = rewrite(a, dims)
		}
		switch strings.ToUpper(x.Name) {
		case "SHARE":
			if len(args) == 1 {
				total := &query.Call{Name: "SUM", Args: []query.Expr{args[0]}, Over: &query.Window{}}
				return &query.Case{Whens: []query.When{{Cond: &query.Binary{Op: "=", L: total, R: &query.Literal{Kind: query.LitInt, Text: "0"}},
					Then: &query.Literal{Kind: query.LitNull, Text: "NULL"}}}, Else: &query.Binary{Op: "/", L: args[0], R: total}}
			}
		case "RUNNING":
			if len(args) == 1 {
				if len(dims) == 0 {
					return args[0]
				}
				return &query.Call{Name: "SUM", Args: []query.Expr{args[0]},
					Over: &query.Window{Partition: dims[1:], OrderBy: []query.OrderItem{{Expr: dims[0]}}}}
			}
		}
		c := *x
		c.Args = args
		return &c
	case *query.Binary:
		return &query.Binary{Op: x.Op, L: rewrite(x.L, dims), R: rewrite(x.R, dims)}
	case *query.Unary:
		return &query.Unary{Op: x.Op, X: rewrite(x.X, dims)}
	case *query.Case:
		c := &query.Case{Operand: x.Operand, Else: x.Else}
		if x.Else != nil {
			c.Else = rewrite(x.Else, dims)
		}
		for _, w := range x.Whens {
			c.Whens = append(c.Whens, query.When{Cond: rewrite(w.Cond, dims), Then: rewrite(w.Then, dims)})
		}
		return c
	}
	return e
}
