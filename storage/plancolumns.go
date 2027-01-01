package storage

// ColumnSource - natija ustuni qiymati olinadigan maydon.
type ColumnSource struct{ Kind, Name, Column string } // Kind: "catalog", "document", "info_register", ...

// ColumnSources - sörovning i-natija ustuni qiymati qaysi maydonlardan yiğiladi (içki sörov, havola va jonli dataset orqali ham).
// Şart, solişturiş va COUNT qiymatni körsatmaydi - ular hisobga olinmaydi.
func ColumnSources(q *PlanQuery, i int) []ColumnSource {
	var out []ColumnSource
	seen := map[ColumnSource]bool{}
	var column func(q *PlanQuery, i int, outer map[string]PlanSource)
	var expr func(e PlanExpr, from map[string]PlanSource)
	add := func(s ColumnSource) {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	expr = func(e PlanExpr, from map[string]PlanSource) {
		switch x := e.(type) {
		case *PColumn:
			switch src := from[x.Alias].(type) {
			case *PlanTable:
				add(ColumnSource{src.Kind, src.Name, x.Column})
			case *PlanVirtual:
				if src.Kind == "info_slice_last" {
					add(ColumnSource{"info_register", src.Register, x.Column})
				}
			case *PlanSubquery:
				for n, c := range src.Query.Columns {
					if c.Name == x.Column {
						column(src.Query, n, from)
					}
				}
			}
		case *PCall:
			if x.Func != "COUNT" {
				for _, a := range x.Args {
					expr(a, from)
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
	column = func(q *PlanQuery, i int, outer map[string]PlanSource) {
		for _, s := range q.Selects {
			from := make(map[string]PlanSource, len(outer)+len(s.Joins)+1)
			for a, src := range outer {
				from[a] = src
			}
			put := func(src PlanSource) {
				switch t := src.(type) {
				case *PlanTable:
					if t.Kind != "document_section" { // uning ustunlari hujjat sarlavhasiniki emas
						from[t.Alias] = t
					} else {
						delete(from, t.Alias)
					}
				case *PlanSubquery:
					from[t.Alias] = t
				case *PlanVirtual:
					from[t.Alias] = t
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
