package query

import (
	"strconv"
	"strings"
)

// Format — AST'ni kanonik matnga aylantiradi (kalit so'zlar KATTA HARFDA, bitta qatorda, minimal qavs).
// Parse(Format(q)) shu daraxtni qaytaradi — bu ROUND-TRIP xossasi testlarda tekshiriladi.
func Format(q *Query) string { return formatQuery(q) }

func formatQuery(q *Query) string {
	var b strings.Builder
	for i, s := range q.Selects {
		if i > 0 {
			if q.UnionAll[i-1] {
				b.WriteString(" UNION ALL ")
			} else {
				b.WriteString(" UNION ")
			}
		}
		b.WriteString(formatSelect(s))
	}
	if len(q.OrderBy) > 0 {
		b.WriteString(" ORDER BY ")
		for i, o := range q.OrderBy {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(formatExpr(o.Expr, 0))
			if o.Desc {
				b.WriteString(" DESC")
			}
		}
	}
	if q.Limit != nil {
		b.WriteString(" LIMIT " + strconv.FormatInt(*q.Limit, 10))
		if q.Offset != nil {
			b.WriteString(" OFFSET " + strconv.FormatInt(*q.Offset, 10))
		}
	}
	if q.Totals != nil {
		b.WriteString(" TOTALS" + formatTotals(q.Totals))
	}
	return b.String()
}

// formatTotals - TOTALS dan keyingi matn, oldida probel bilan.
func formatTotals(t *Totals) string {
	var b strings.Builder
	for i, a := range t.Aggs {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(" " + formatItem(a))
	}
	b.WriteString(" BY ")
	for i, by := range t.By {
		if i > 0 {
			b.WriteString(", ")
		}
		if by.Overall {
			b.WriteString("OVERALL")
		} else {
			b.WriteString(formatExpr(by.Expr, 0))
			if by.Hierarchy {
				b.WriteString(" HIERARCHY")
			}
		}
	}
	return b.String()
}

func formatSelect(s *Select) string {
	var b strings.Builder
	b.WriteString("SELECT ")
	if s.Distinct {
		b.WriteString("DISTINCT ")
	}
	for i, it := range s.Items {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(formatItem(it))
	}
	b.WriteString(" FROM " + formatSource(s.From))
	for _, j := range s.Joins {
		switch j.Kind {
		case JoinLeft:
			b.WriteString(" LEFT JOIN ")
		case JoinRight:
			b.WriteString(" RIGHT JOIN ")
		case JoinFull:
			b.WriteString(" FULL JOIN ")
		default:
			b.WriteString(" INNER JOIN ")
		}
		b.WriteString(formatSource(j.Source) + " ON " + formatExpr(j.On, 0))
	}
	if s.Where != nil {
		b.WriteString(" WHERE " + formatExpr(s.Where, 0))
	}
	if len(s.GroupBy) > 0 {
		b.WriteString(" GROUP BY ")
		for i, e := range s.GroupBy {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(formatExpr(e, 0))
		}
	}
	if s.Having != nil {
		b.WriteString(" HAVING " + formatExpr(s.Having, 0))
	}
	return b.String()
}

func formatItem(it SelectItem) string {
	if it.Star {
		if it.Qualifier != "" {
			return quoteIdent(it.Qualifier) + ".*"
		}
		return "*"
	}
	s := formatExpr(it.Expr, 0)
	if it.Alias != "" {
		s += " AS " + quoteIdent(it.Alias)
	}
	return s
}

func formatSource(src Source) string {
	switch x := src.(type) {
	case *TableSource:
		s := quotePath(x.Path)
		if x.HasArgs {
			args := make([]string, len(x.Args))
			for i, a := range x.Args {
				args[i] = formatExpr(a, 0)
			}
			s += "(" + strings.Join(args, ", ") + ")"
		}
		if x.Alias != "" {
			s += " AS " + quoteIdent(x.Alias)
		}
		return s
	case *SubquerySource:
		return "(" + formatQuery(x.Query) + ") AS " + quoteIdent(x.Alias)
	case *RowsSource:
		return formatRows(x) + " AS " + quoteIdent(x.Alias)
	}
	return ""
}

// formatRows - jadval parametri taxallussiz.
func formatRows(x *RowsSource) string {
	cols := make([]string, len(x.Cols))
	for i, c := range x.Cols {
		cols[i] = quoteIdent(c.Name) + " " + quotePath(c.Type)
		if c.HasPrec {
			cols[i] += "(" + strconv.Itoa(c.P) + "," + strconv.Itoa(c.S) + ")"
		}
	}
	return "&" + x.Param + "(" + strings.Join(cols, ", ") + ")"
}

// Ustuvorlik darajalari (kattaroq — mustahkamroq bog'lanadi).
const (
	precOr = iota + 1
	precAnd
	precNot
	precCmp
	precAdd
	precMul
	precUnary
	precPrimary
)

func precOf(e Expr) int {
	switch x := e.(type) {
	case *Binary:
		switch x.Op {
		case "OR":
			return precOr
		case "AND":
			return precAnd
		case "+", "-":
			return precAdd
		case "*", "/", "%":
			return precMul
		}
		return precCmp
	case *Unary:
		if x.Op == "NOT" {
			return precNot
		}
		return precUnary
	case *IsNull, *In, *Between, *Like:
		return precCmp
	}
	return precPrimary
}

// formatExpr — min: bu o'rinda talab qilinadigan eng kichik ustuvorlik; past bo'lsa qavs qo'yiladi.
func formatExpr(e Expr, min int) string {
	s := formatExprRaw(e)
	if precOf(e) < min {
		return "(" + s + ")"
	}
	return s
}

func formatExprRaw(e Expr) string {
	switch x := e.(type) {
	case *Literal:
		if x.Kind == LitString {
			return "'" + strings.ReplaceAll(x.Text, "'", "''") + "'"
		}
		return x.Text
	case *Param:
		return "&" + x.Name
	case *Path:
		return quotePath(x.Parts)
	case *Cast:
		return "CAST(" + formatExpr(x.X, 0) + " AS decimal(" + strconv.Itoa(x.P) + "," + strconv.Itoa(x.S) + "))"
	case *Call:
		var b strings.Builder
		b.WriteString(x.Name + "(")
		switch {
		case x.Star:
			b.WriteString("*")
		default:
			if x.Distinct {
				b.WriteString("DISTINCT ")
			}
			for i, a := range x.Args {
				if i > 0 {
					b.WriteString(", ")
				}
				b.WriteString(formatExpr(a, 0))
			}
		}
		b.WriteString(")")
		if w := x.Over; w != nil {
			b.WriteString(" OVER (")
			sep := ""
			if len(w.Partition) > 0 {
				b.WriteString("PARTITION BY ")
				for i, e := range w.Partition {
					if i > 0 {
						b.WriteString(", ")
					}
					b.WriteString(formatExpr(e, 0))
				}
				sep = " "
			}
			if len(w.OrderBy) > 0 {
				b.WriteString(sep + "ORDER BY ")
				for i, o := range w.OrderBy {
					if i > 0 {
						b.WriteString(", ")
					}
					b.WriteString(formatExpr(o.Expr, 0))
					if o.Desc {
						b.WriteString(" DESC")
					}
				}
			}
			b.WriteString(")")
		}
		return b.String()
	case *Unary:
		if x.Op == "NOT" {
			return "NOT " + formatExpr(x.X, precCmp)
		}
		return x.Op + formatExpr(x.X, precPrimary) // - -x '--' (izoh) bo'lib qolmasin: ichki unar qavsga olinadi
	case *Binary:
		p := precOf(x)
		if p == precCmp {
			return formatExpr(x.L, precAdd) + " " + x.Op + " " + formatExpr(x.R, precAdd)
		}
		return formatExpr(x.L, p) + " " + x.Op + " " + formatExpr(x.R, p+1)
	case *IsNull:
		if x.Not {
			return formatExpr(x.X, precAdd) + " IS NOT NULL"
		}
		return formatExpr(x.X, precAdd) + " IS NULL"
	case *In:
		s := formatExpr(x.X, precAdd)
		if x.Not {
			s += " NOT"
		}
		s += " IN ("
		if x.Sub != nil {
			s += formatQuery(x.Sub)
		} else {
			parts := make([]string, len(x.List))
			for i, a := range x.List {
				parts[i] = formatExpr(a, 0)
			}
			s += strings.Join(parts, ", ")
		}
		return s + ")"
	case *Between:
		s := formatExpr(x.X, precAdd)
		if x.Not {
			s += " NOT"
		}
		return s + " BETWEEN " + formatExpr(x.Lo, precAdd) + " AND " + formatExpr(x.Hi, precAdd)
	case *Like:
		s := formatExpr(x.X, precAdd)
		if x.Not {
			s += " NOT"
		}
		return s + " LIKE " + formatExpr(x.Pattern, precAdd)
	case *Case:
		var b strings.Builder
		b.WriteString("CASE")
		if x.Operand != nil {
			b.WriteString(" " + formatExpr(x.Operand, 0))
		}
		for _, w := range x.Whens {
			b.WriteString(" WHEN " + formatExpr(w.Cond, 0) + " THEN " + formatExpr(w.Then, 0))
		}
		if x.Else != nil {
			b.WriteString(" ELSE " + formatExpr(x.Else, 0))
		}
		b.WriteString(" END")
		return b.String()
	case *Exists:
		return "EXISTS (" + formatQuery(x.Sub) + ")"
	case *Subquery:
		return "(" + formatQuery(x.Sub) + ")"
	}
	return ""
}

// quoteIdent — identifikatorni kerak bo'lsa qo'shtirnoqqa oladi (zaxiralangan so'z yoki oddiy bo'lmagan belgilar).
func quoteIdent(s string) string {
	simple := s != "" && isIdentStart([]rune(s)[0])
	if simple {
		for _, r := range s {
			if !isIdentPart(r) {
				simple = false
				break
			}
		}
	}
	if simple && !reserved[strings.ToUpper(s)] {
		return s
	}
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

func quotePath(parts []string) string {
	q := make([]string, len(parts))
	for i, p := range parts {
		q[i] = quoteIdent(p)
	}
	return strings.Join(q, ".")
}
