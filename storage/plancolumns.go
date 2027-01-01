package storage

// ColumnSource - natija ustuni qiymati olinadigan maydon.
type ColumnSource struct{ Kind, Name, Column string } // Kind: "catalog", "document", "info_register", ...

// planScope - FROM dagi nomlar. outer - manba eʼlon qilingan SELECT ning taşqi doirasi: FROM dagi içki sörov qöşni nomlarni körmaydi.
type planScope map[string]planBound

type planBound struct {
	src   PlanSource
	outer planScope
}

// ColumnSources - sörovning i-natija ustuni qiymati qaysi maydonlardan yiğiladi (içki sörov, havola va jonli dataset orqali ham).
// Şart, solişturiş va COUNT qiymatni körsatmaydi - ular hisobga olinmaydi.
func ColumnSources(q *PlanQuery, i int) []ColumnSource {
	var out []ColumnSource
	seen := map[ColumnSource]bool{}
	type place struct {
		q *PlanQuery
		i int
	}
	done := map[place]bool{}
	var column func(q *PlanQuery, i int, outer planScope)
	var expr func(e PlanExpr, from planScope)
	add := func(s ColumnSource) {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	expr = func(e PlanExpr, from planScope) {
		switch x := e.(type) {
		case *PColumn:
			at := from[x.Alias]
			switch src := at.src.(type) {
			case *PlanTable:
				add(ColumnSource{src.Kind, src.Name, x.Column})
			case *PlanVirtual:
				if src.Kind == "info_slice_last" {
					add(ColumnSource{"info_register", src.Register, x.Column})
				}
			case *PlanSubquery:
				for n, c := range src.Query.Columns {
					if c.Name == x.Column {
						column(src.Query, n, at.outer)
					}
				}
			}
		case *PCall:
			if x.Func != "COUNT" {
				for _, a := range x.Args {
					expr(a, from)
					if l, ok := a.(*PLiteral); ok && l.T.Kind != ValNull && x.Func == "COALESCE" {
						break // keyingilari heç qaçon olinmaydi
					}
				}
			}
		case *PCast:
			expr(x.X, from)
		case *PUnary:
			if x.Op != "NOT" {
				expr(x.X, from)
			}
		case *PBinary:
			switch x.Op {
			case "+", "-", "*", "/", "%":
				expr(x.L, from)
				expr(x.R, from)
			}
		case *PCase:
			for _, w := range x.Whens {
				expr(w.Then, from)
			}
			if x.Else != nil {
				expr(x.Else, from)
			}
		case *PScalar:
			column(x.Sub, 0, from)
		}
	}
	column = func(q *PlanQuery, i int, outer planScope) {
		if done[place{q, i}] {
			return
		}
		done[place{q, i}] = true
		for _, s := range q.Selects {
			from := make(planScope, len(outer)+len(s.Joins)+1)
			for a, src := range outer {
				from[a] = src
			}
			put := func(src PlanSource) {
				switch t := src.(type) {
				case *PlanTable:
					if t.Kind != "document_section" { // uning ustunlari hujjat sarlavhasiniki emas
						from[t.Alias] = planBound{t, outer}
					} else {
						delete(from, t.Alias)
					}
				case *PlanSubquery:
					from[t.Alias] = planBound{t, outer}
				case *PlanVirtual:
					from[t.Alias] = planBound{t, outer}
				case *PlanRows:
					delete(from, t.Alias)
				}
			}
			put(s.From)
			for _, j := range s.Joins {
				put(j.Source)
			}
			if i < len(s.Items) {
				expr(s.Items[i].Expr, from)
			}
		}
	}
	column(q, i, nil)
	return out
}
