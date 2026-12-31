package query

import (
	"fmt"
	"strconv"
	"strings"
)

// Parse — so'rov matnini AST'ga aylantiradi (rekursiv tushish). Birinchi xatoda to'xtaydi, xato — *SyntaxError.
// Sxema bilan tekshiruv bu yerda YO'Q (resolver, 2-bosqich): faqat sintaksis.
func Parse(src string) (*Query, error) {
	toks, err := lex(src)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	q, err := p.parseQuery(true)
	if err != nil {
		return nil, err
	}
	p.acceptPunct(";")
	if t := p.peek(); t.kind != tEOF {
		return nil, p.errf(t.pos, "kutilmagan %s — so'rov tugashi kutilgan edi", p.describe(t))
	}
	return q, nil
}

type parser struct {
	toks []token
	i    int
}

func (p *parser) peek() token { return p.toks[p.i] }

func (p *parser) peekN(n int) token {
	if j := p.i + n; j < len(p.toks) {
		return p.toks[j]
	}
	return p.toks[len(p.toks)-1]
}

func (p *parser) next() token {
	t := p.toks[p.i]
	if t.kind != tEOF {
		p.i++
	}
	return t
}

func (p *parser) isKw(kw string) bool {
	t := p.peek()
	return t.kind == tKeyword && t.text == kw
}

func (p *parser) acceptKw(kw string) bool {
	if p.isKw(kw) {
		p.next()
		return true
	}
	return false
}

func (p *parser) expectKw(kw string) error {
	if !p.acceptKw(kw) {
		t := p.peek()
		return p.errf(t.pos, "%s kutilgan edi, %s topildi", kw, p.describe(t))
	}
	return nil
}

func (p *parser) isPunct(s string) bool {
	t := p.peek()
	return t.kind == tPunct && t.text == s
}

func (p *parser) acceptPunct(s string) bool {
	if p.isPunct(s) {
		p.next()
		return true
	}
	return false
}

func (p *parser) expectPunct(s string) error {
	if !p.acceptPunct(s) {
		t := p.peek()
		return p.errf(t.pos, "%q kutilgan edi, %s topildi", s, p.describe(t))
	}
	return nil
}

func (p *parser) errf(pos Pos, format string, args ...any) error {
	return &SyntaxError{Pos: pos, Msg: fmt.Sprintf(format, args...)}
}

func (p *parser) describe(t token) string {
	switch t.kind {
	case tEOF:
		return "so'rov oxiri"
	case tKeyword:
		return t.text
	case tIdent:
		return fmt.Sprintf("identifikator %q", t.text)
	case tInt, tDecimal:
		return fmt.Sprintf("raqam %s", t.text)
	case tString:
		return fmt.Sprintf("satr '%s'", t.text)
	case tParam:
		return "&" + t.text
	}
	return fmt.Sprintf("%q", t.text)
}

// expectIdent — identifikator (oddiy yoki qo'shtirnoqli).
func (p *parser) expectIdent(what string) (token, error) {
	t := p.peek()
	if t.kind != tIdent {
		return t, p.errf(t.pos, "%s kutilgan edi, %s topildi", what, p.describe(t))
	}
	return p.next(), nil
}

// ---------------------------------------------------------------------------
// So'rov / SELECT
// ---------------------------------------------------------------------------

func (p *parser) parseQuery(allowTotals bool) (*Query, error) {
	q := &Query{node: node{p.peek().pos}}
	first, err := p.parseSelectCore()
	if err != nil {
		return nil, err
	}
	q.Selects = append(q.Selects, first)
	for p.isKw("UNION") {
		p.next()
		all := p.acceptKw("ALL")
		s, err := p.parseSelectCore()
		if err != nil {
			return nil, err
		}
		q.UnionAll = append(q.UnionAll, all)
		q.Selects = append(q.Selects, s)
	}

	if p.isKw("ORDER") {
		p.next()
		if err := p.expectKw("BY"); err != nil {
			return nil, err
		}
		for {
			e, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			it := OrderItem{Expr: e}
			if p.acceptKw("DESC") {
				it.Desc = true
			} else {
				p.acceptKw("ASC")
			}
			q.OrderBy = append(q.OrderBy, it)
			if !p.acceptPunct(",") {
				break
			}
		}
	}

	if p.acceptKw("LIMIT") {
		n, err := p.parseIntLit("LIMIT")
		if err != nil {
			return nil, err
		}
		q.Limit = &n
		if p.acceptKw("OFFSET") {
			m, err := p.parseIntLit("OFFSET")
			if err != nil {
				return nil, err
			}
			q.Offset = &m
		}
	}

	if p.isKw("TOTALS") {
		t := p.peek()
		if !allowTotals {
			return nil, p.errf(t.pos, "TOTALS faqat eng tashqi so'rovda ishlatiladi (ichki so'rovda emas)")
		}
		tot, err := p.parseTotals()
		if err != nil {
			return nil, err
		}
		q.Totals = tot
	}
	return q, nil
}

func (p *parser) parseIntLit(what string) (int64, error) {
	t := p.peek()
	if t.kind != tInt {
		return 0, p.errf(t.pos, "%s dan keyin butun son kutilgan edi, %s topildi", what, p.describe(t))
	}
	p.next()
	n, err := strconv.ParseInt(t.text, 10, 64)
	if err != nil {
		return 0, p.errf(t.pos, "%s qiymati juda katta: %s", what, t.text)
	}
	return n, nil
}

func (p *parser) parseTotals() (*Totals, error) {
	t := &Totals{node: node{p.next().pos}} // TOTALS
	if !p.isKw("BY") {
		for {
			it, err := p.parseSelectItem()
			if err != nil {
				return nil, err
			}
			if it.Star {
				return nil, p.errf(it.P, "TOTALS'da * ishlatib bo'lmaydi")
			}
			t.Aggs = append(t.Aggs, it)
			if !p.acceptPunct(",") {
				break
			}
		}
	}
	if err := p.expectKw("BY"); err != nil {
		return nil, err
	}
	for {
		if p.acceptKw("OVERALL") {
			t.By = append(t.By, TotalsBy{Overall: true})
		} else {
			e, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			// HIERARCHY — kontekstli so'z (zaxiralangan emas: sxemadagi `hierarchy` nomli maydonlar buzilmasin).
			hier := false
			if tk := p.peek(); tk.kind == tIdent && strings.EqualFold(tk.text, "HIERARCHY") {
				p.next()
				hier = true
			}
			t.By = append(t.By, TotalsBy{Expr: e, Hierarchy: hier})
		}
		if !p.acceptPunct(",") {
			break
		}
	}
	return t, nil
}

// parseSelectCore — SELECT … yoki qavsdagi '(' SELECT … ')'.
func (p *parser) parseSelectCore() (*Select, error) {
	if p.isPunct("(") {
		p.next()
		s, err := p.parseSelectCore()
		if err != nil {
			return nil, err
		}
		if err := p.expectPunct(")"); err != nil {
			return nil, err
		}
		return s, nil
	}
	start := p.peek()
	if !p.acceptKw("SELECT") {
		return nil, p.errf(start.pos, "SELECT kutilgan edi, %s topildi", p.describe(start))
	}
	s := &Select{node: node{start.pos}}
	s.Distinct = p.acceptKw("DISTINCT")

	for {
		it, err := p.parseSelectItem()
		if err != nil {
			return nil, err
		}
		s.Items = append(s.Items, it)
		if !p.acceptPunct(",") {
			break
		}
	}

	if err := p.expectKw("FROM"); err != nil {
		return nil, err
	}
	src, err := p.parseSource()
	if err != nil {
		return nil, err
	}
	s.From = src

	for {
		jt := p.peek()
		kind, ok, err := p.joinStart()
		if err != nil {
			return nil, err
		}
		if !ok {
			break
		}
		js, err := p.parseSource()
		if err != nil {
			return nil, err
		}
		if err := p.expectKw("ON"); err != nil {
			return nil, err
		}
		on, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		s.Joins = append(s.Joins, Join{node: node{jt.pos}, Kind: kind, Source: js, On: on})
	}

	if p.acceptKw("WHERE") {
		if s.Where, err = p.parseExpr(); err != nil {
			return nil, err
		}
	}
	if p.isKw("GROUP") {
		p.next()
		if err := p.expectKw("BY"); err != nil {
			return nil, err
		}
		for {
			e, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			s.GroupBy = append(s.GroupBy, e)
			if !p.acceptPunct(",") {
				break
			}
		}
	}
	if p.acceptKw("HAVING") {
		if s.Having, err = p.parseExpr(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// joinStart — JOIN boshlanishini iste'mol qiladi (JOIN, INNER JOIN, LEFT [OUTER] JOIN, …).
// Birinchi qiymat: bu JOIN'mi; xato — INNER/LEFT/RIGHT/FULL'dan keyin JOIN kelmasa.
func (p *parser) joinStart() (JoinKind, bool, error) {
	kind := JoinInner
	switch {
	case p.isKw("JOIN"):
		p.next()
		return JoinInner, true, nil
	case p.isKw("INNER"):
		p.next()
	case p.isKw("LEFT"):
		p.next()
		kind = JoinLeft
		p.acceptKw("OUTER")
	case p.isKw("RIGHT"):
		p.next()
		kind = JoinRight
		p.acceptKw("OUTER")
	case p.isKw("FULL"):
		p.next()
		kind = JoinFull
		p.acceptKw("OUTER")
	default:
		return 0, false, nil
	}
	if err := p.expectKw("JOIN"); err != nil {
		return 0, false, err
	}
	return kind, true, nil
}

func (p *parser) parseSelectItem() (SelectItem, error) {
	start := p.peek()
	it := SelectItem{node: node{start.pos}}
	if p.acceptPunct("*") {
		it.Star = true
		return it, nil
	}
	// `a.b.*`
	if start.kind == tIdent {
		j := 0
		for p.peekN(j+1).kind == tPunct && p.peekN(j+1).text == "." && p.peekN(j+2).kind == tIdent {
			j += 2
		}
		if p.peekN(j+1).kind == tPunct && p.peekN(j+1).text == "." && p.peekN(j+2).kind == tPunct && p.peekN(j+2).text == "*" {
			var parts []string
			for k := 0; k <= j; k += 2 {
				parts = append(parts, p.peekN(k).text)
			}
			for k := 0; k < j+3; k++ {
				p.next()
			}
			it.Star = true
			it.Qualifier = joinDots(parts)
			return it, nil
		}
	}
	e, err := p.parseExpr()
	if err != nil {
		return it, err
	}
	it.Expr = e
	if p.acceptKw("AS") {
		a, err := p.expectIdent("taxallus")
		if err != nil {
			return it, err
		}
		it.Alias = a.text
	} else if p.peek().kind == tIdent {
		it.Alias = p.next().text
	}
	return it, nil
}

func joinDots(parts []string) string {
	s := ""
	for i, x := range parts {
		if i > 0 {
			s += "."
		}
		s += x
	}
	return s
}

func (p *parser) parseSource() (Source, error) {
	start := p.peek()
	if p.isPunct("(") {
		p.next()
		q, err := p.parseQuery(false)
		if err != nil {
			return nil, err
		}
		if err := p.expectPunct(")"); err != nil {
			return nil, err
		}
		alias, err := p.parseAlias(true)
		if err != nil {
			return nil, err
		}
		return &SubquerySource{node: node{start.pos}, Query: q, Alias: alias}, nil
	}
	if start.kind == tParam {
		return p.parseRows()
	}

	first, err := p.expectIdent("jadval nomi")
	if err != nil {
		return nil, err
	}
	ts := &TableSource{node: node{start.pos}, Path: []string{first.text}}
	for p.isPunct(".") && p.peekN(1).kind == tIdent {
		p.next()
		ts.Path = append(ts.Path, p.next().text)
	}
	if p.acceptPunct("(") {
		ts.HasArgs = true
		if !p.isPunct(")") {
			for {
				e, err := p.parseExpr()
				if err != nil {
					return nil, err
				}
				ts.Args = append(ts.Args, e)
				if !p.acceptPunct(",") {
					break
				}
			}
		}
		if err := p.expectPunct(")"); err != nil {
			return nil, err
		}
	}
	alias, err := p.parseAlias(false)
	if err != nil {
		return nil, err
	}
	ts.Alias = alias
	return ts, nil
}

const rowsExample = "(item Catalog.Items, qty decimal(15,3))"

// parseRows - `&Rows(ustun tur, ...) [AS taxallus]`. Turlar matnda aytiladi: sörov qiymatlarsiz ham tekşiriladi (irmoq check).
func (p *parser) parseRows() (Source, error) {
	t := p.next()
	x := &RowsSource{node: node{t.pos}, Param: t.text, Alias: t.text}
	if !p.acceptPunct("(") {
		return nil, p.errf(p.peek().pos, "&%s jadvalining ustunlari va turlari yoziladi: &%s%s", t.text, t.text, rowsExample)
	}
	for {
		name, err := p.expectIdent("ustun nomi")
		if err != nil {
			return nil, err
		}
		tt := p.peek()
		if tt.kind != tIdent {
			return nil, p.errf(tt.pos, "&%s: %q ustunining turi kutilgan edi (masalan %s), %s topildi", t.text, name.text, rowsExample, p.describe(tt))
		}
		p.next()
		c := RowsCol{node: node{name.pos}, Name: name.text, Type: []string{tt.text}}
		for p.isPunct(".") && p.peekN(1).kind == tIdent {
			p.next()
			c.Type = append(c.Type, p.next().text)
		}
		if len(c.Type) == 1 {
			c.Type[0] = strings.ToLower(tt.text)
		}
		if p.isPunct("(") {
			if c.Type[0] != "decimal" {
				return nil, p.errf(p.peek().pos, "&%s: %s dan keyin qavs yozilmaydi - aniqlik faqat decimal(p,s) da böladi", t.text, strings.Join(c.Type, "."))
			}
			p.next()
			c.HasPrec = true
			if c.P, c.S, err = p.parsePrec("&" + t.text); err != nil {
				return nil, err
			}
		}
		x.Cols = append(x.Cols, c)
		if !p.acceptPunct(",") {
			break
		}
	}
	if err := p.expectPunct(")"); err != nil {
		return nil, err
	}
	alias, err := p.parseAlias(false)
	if err != nil {
		return nil, err
	}
	if alias != "" {
		x.Alias = alias
	}
	return x, nil
}

func (p *parser) parseAlias(required bool) (string, error) {
	if p.acceptKw("AS") {
		a, err := p.expectIdent("taxallus")
		if err != nil {
			return "", err
		}
		return a.text, nil
	}
	if p.peek().kind == tIdent {
		return p.next().text, nil
	}
	if required {
		t := p.peek()
		return "", p.errf(t.pos, "ichki so'rov uchun taxallus (AS nom) majburiy, %s topildi", p.describe(t))
	}
	return "", nil
}

// ---------------------------------------------------------------------------
// Ifodalar
// ---------------------------------------------------------------------------

func (p *parser) parseExpr() (Expr, error) { return p.parseOr() }

func (p *parser) parseOr() (Expr, error) {
	left, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	for p.isKw("OR") {
		pos := p.next().pos
		right, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		left = &Binary{node: node{pos}, Op: "OR", L: left, R: right}
	}
	return left, nil
}

func (p *parser) parseAnd() (Expr, error) {
	left, err := p.parseNot()
	if err != nil {
		return nil, err
	}
	for p.isKw("AND") {
		pos := p.next().pos
		right, err := p.parseNot()
		if err != nil {
			return nil, err
		}
		left = &Binary{node: node{pos}, Op: "AND", L: left, R: right}
	}
	return left, nil
}

func (p *parser) parseNot() (Expr, error) {
	if p.isKw("NOT") {
		pos := p.next().pos
		x, err := p.parseNot()
		if err != nil {
			return nil, err
		}
		return &Unary{node: node{pos}, Op: "NOT", X: x}, nil
	}
	return p.parseComparison()
}

func (p *parser) parseComparison() (Expr, error) {
	left, err := p.parseAdditive()
	if err != nil {
		return nil, err
	}
	t := p.peek()

	if t.kind == tPunct {
		switch t.text {
		case "=", "<>", "<", "<=", ">", ">=":
			p.next()
			right, err := p.parseAdditive()
			if err != nil {
				return nil, err
			}
			return &Binary{node: node{t.pos}, Op: t.text, L: left, R: right}, nil
		}
		return left, nil
	}
	if t.kind != tKeyword {
		return left, nil
	}

	if t.text == "IS" {
		p.next()
		not := p.acceptKw("NOT")
		if err := p.expectKw("NULL"); err != nil {
			return nil, err
		}
		return &IsNull{node: node{t.pos}, X: left, Not: not}, nil
	}

	not := false
	if t.text == "NOT" {
		n := p.peekN(1)
		if n.kind != tKeyword || (n.text != "IN" && n.text != "BETWEEN" && n.text != "LIKE") {
			return left, nil
		}
		p.next()
		not = true
		t = p.peek()
	}
	switch t.text {
	case "IN":
		p.next()
		if err := p.expectPunct("("); err != nil {
			return nil, err
		}
		in := &In{node: node{t.pos}, X: left, Not: not}
		if p.isKw("SELECT") {
			q, err := p.parseQuery(false)
			if err != nil {
				return nil, err
			}
			in.Sub = q
		} else {
			for {
				e, err := p.parseExpr()
				if err != nil {
					return nil, err
				}
				in.List = append(in.List, e)
				if !p.acceptPunct(",") {
					break
				}
			}
		}
		if err := p.expectPunct(")"); err != nil {
			return nil, err
		}
		return in, nil
	case "BETWEEN":
		p.next()
		lo, err := p.parseAdditive()
		if err != nil {
			return nil, err
		}
		if err := p.expectKw("AND"); err != nil {
			return nil, err
		}
		hi, err := p.parseAdditive()
		if err != nil {
			return nil, err
		}
		return &Between{node: node{t.pos}, X: left, Not: not, Lo: lo, Hi: hi}, nil
	case "LIKE":
		p.next()
		pat, err := p.parseAdditive()
		if err != nil {
			return nil, err
		}
		return &Like{node: node{t.pos}, X: left, Not: not, Pattern: pat}, nil
	}
	return left, nil
}

func (p *parser) parseAdditive() (Expr, error) {
	left, err := p.parseMul()
	if err != nil {
		return nil, err
	}
	for p.isPunct("+") || p.isPunct("-") {
		op := p.next()
		right, err := p.parseMul()
		if err != nil {
			return nil, err
		}
		left = &Binary{node: node{op.pos}, Op: op.text, L: left, R: right}
	}
	return left, nil
}

func (p *parser) parseMul() (Expr, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for p.isPunct("*") || p.isPunct("/") || p.isPunct("%") {
		op := p.next()
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		left = &Binary{node: node{op.pos}, Op: op.text, L: left, R: right}
	}
	return left, nil
}

func (p *parser) parseUnary() (Expr, error) {
	if p.isPunct("-") || p.isPunct("+") {
		op := p.next()
		x, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return &Unary{node: node{op.pos}, Op: op.text, X: x}, nil
	}
	return p.parsePrimary()
}

func (p *parser) parsePrimary() (Expr, error) {
	t := p.peek()
	switch t.kind {
	case tInt:
		p.next()
		return &Literal{node: node{t.pos}, Kind: LitInt, Text: t.text}, nil
	case tDecimal:
		p.next()
		return &Literal{node: node{t.pos}, Kind: LitDecimal, Text: t.text}, nil
	case tString:
		p.next()
		return &Literal{node: node{t.pos}, Kind: LitString, Text: t.text}, nil
	case tParam:
		p.next()
		return &Param{node: node{t.pos}, Name: t.text}, nil

	case tKeyword:
		switch t.text {
		case "TRUE", "FALSE":
			p.next()
			return &Literal{node: node{t.pos}, Kind: LitBool, Text: t.text}, nil
		case "NULL":
			p.next()
			return &Literal{node: node{t.pos}, Kind: LitNull, Text: "NULL"}, nil
		case "CASE":
			return p.parseCase()
		case "EXISTS":
			p.next()
			if err := p.expectPunct("("); err != nil {
				return nil, err
			}
			q, err := p.parseQuery(false)
			if err != nil {
				return nil, err
			}
			if err := p.expectPunct(")"); err != nil {
				return nil, err
			}
			return &Exists{node: node{t.pos}, Sub: q}, nil
		}
		return nil, p.errf(t.pos, "ifoda kutilgan edi, %s topildi", p.describe(t))

	case tPunct:
		if t.text == "(" {
			p.next()
			if p.isKw("SELECT") {
				q, err := p.parseQuery(false)
				if err != nil {
					return nil, err
				}
				if err := p.expectPunct(")"); err != nil {
					return nil, err
				}
				return &Subquery{node: node{t.pos}, Sub: q}, nil
			}
			e, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			if err := p.expectPunct(")"); err != nil {
				return nil, err
			}
			return e, nil
		}
		return nil, p.errf(t.pos, "ifoda kutilgan edi, %s topildi", p.describe(t))

	case tIdent:
		p.next()
		parts := []string{t.text}
		for p.isPunct(".") && p.peekN(1).kind == tIdent {
			p.next()
			parts = append(parts, p.next().text)
		}
		if len(parts) == 1 && p.isPunct("(") {
			if strings.EqualFold(t.text, "CAST") {
				return p.parseCast(t)
			}
			return p.parseCall(t)
		}
		return &Path{node: node{t.pos}, Parts: parts}, nil
	}
	return nil, p.errf(t.pos, "ifoda kutilgan edi, %s topildi", p.describe(t))
}

// parseCast — `CAST(ifoda AS decimal(p,s))` (1C `ВЫРАЗИТЬ`). Nishon tur hozircha
// faqat `decimal(p,s)`: matn/sana/butun songa o'tkazish ATAYLAB yo'q (backend'lar
// formati farq qilishi mumkin — qarang docs/query_language.md).
func (p *parser) parseCast(name token) (Expr, error) {
	p.next() // (
	x, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	if !p.acceptKw("AS") {
		return nil, p.errf(p.peek().pos, "CAST(ifoda AS decimal(p,s)) — AS kutilgan edi, %s topildi", p.describe(p.peek()))
	}
	tt := p.peek()
	if tt.kind != tIdent {
		return nil, p.errf(tt.pos, "CAST: tur nomi kutilgan edi (decimal(p,s)), %s topildi", p.describe(tt))
	}
	p.next()
	c := &Cast{node: node{name.pos}, Type: strings.ToLower(tt.text), X: x}
	if !p.acceptPunct("(") {
		// Aniqliksiz tur — resolverda aniq xabar bilan rad etiladi (nishon tur
		// umuman decimal bo'lmasligi ham mumkin).
		if err := p.expectPunct(")"); err != nil {
			return nil, err
		}
		return c, nil
	}
	c.HasPrec = true
	if c.P, c.S, err = p.parsePrec("CAST"); err != nil {
		return nil, err
	}
	if err := p.expectPunct(")"); err != nil {
		return nil, err
	}
	return c, nil
}

// parsePrec - `decimal(` dan keyingi `p,s)`. what - xatoda qaysi joy ekani.
func (p *parser) parsePrec(what string) (prec, scale int, err error) {
	num := func() (int, error) {
		t := p.peek()
		if t.kind != tInt {
			return 0, p.errf(t.pos, "%s: decimal(p,s) - butun son kutilgan edi, %s topildi", what, p.describe(t))
		}
		p.next()
		n := 0
		for _, ch := range t.text {
			n = n*10 + int(ch-'0')
			if n > 1000 {
				break
			}
		}
		return n, nil
	}
	if prec, err = num(); err != nil {
		return 0, 0, err
	}
	if !p.acceptPunct(",") {
		return 0, 0, p.errf(p.peek().pos, "%s: decimal(p,s) - vergul kutilgan edi", what)
	}
	if scale, err = num(); err != nil {
		return 0, 0, err
	}
	return prec, scale, p.expectPunct(")")
}

func (p *parser) parseCall(name token) (Expr, error) {
	p.next() // (
	c := &Call{node: node{name.pos}, Name: name.text}
	if p.acceptPunct(")") {
		return p.parseOver(c)
	}
	if p.acceptPunct("*") {
		c.Star = true
		if err := p.expectPunct(")"); err != nil {
			return nil, err
		}
		return p.parseOver(c)
	}
	c.Distinct = p.acceptKw("DISTINCT")
	for {
		e, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		c.Args = append(c.Args, e)
		if !p.acceptPunct(",") {
			break
		}
	}
	if err := p.expectPunct(")"); err != nil {
		return nil, err
	}
	return p.parseOver(c)
}

// parseOver — chaqiruvdan keyingi ixtiyoriy `OVER (PARTITION BY ... ORDER BY ...)`.
// OVER/PARTITION kontekstda taniladi (identifikator + qavs / BY), zaxiralanmaydi.
func (p *parser) parseOver(c *Call) (Expr, error) {
	t := p.peek()
	if t.kind != tIdent || !strings.EqualFold(t.text, "OVER") || !(p.peekN(1).kind == tPunct && p.peekN(1).text == "(") {
		return c, nil
	}
	p.next() // OVER
	p.next() // (
	w := &Window{}
	if pt := p.peek(); pt.kind == tIdent && strings.EqualFold(pt.text, "PARTITION") {
		p.next()
		if !p.acceptKw("BY") {
			return nil, p.errf(p.peek().pos, "OVER: PARTITION BY kutilgan edi")
		}
		for {
			e, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			w.Partition = append(w.Partition, e)
			if !p.acceptPunct(",") {
				break
			}
		}
	}
	if p.acceptKw("ORDER") {
		if !p.acceptKw("BY") {
			return nil, p.errf(p.peek().pos, "OVER: ORDER BY kutilgan edi")
		}
		for {
			e, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			it := OrderItem{Expr: e}
			if p.acceptKw("DESC") {
				it.Desc = true
			} else {
				p.acceptKw("ASC")
			}
			w.OrderBy = append(w.OrderBy, it)
			if !p.acceptPunct(",") {
				break
			}
		}
	}
	if err := p.expectPunct(")"); err != nil {
		return nil, err
	}
	c.Over = w
	return c, nil
}

func (p *parser) parseCase() (Expr, error) {
	start := p.next() // CASE
	c := &Case{node: node{start.pos}}
	if !p.isKw("WHEN") && !p.isKw("END") {
		op, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		c.Operand = op
	}
	if !p.isKw("WHEN") {
		t := p.peek()
		return nil, p.errf(t.pos, "CASE ichida kamida bitta WHEN kerak, %s topildi", p.describe(t))
	}
	for p.acceptKw("WHEN") {
		cond, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if err := p.expectKw("THEN"); err != nil {
			return nil, err
		}
		then, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		c.Whens = append(c.Whens, When{Cond: cond, Then: then})
	}
	if p.acceptKw("ELSE") {
		e, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		c.Else = e
	}
	if err := p.expectKw("END"); err != nil {
		return nil, err
	}
	return c, nil
}
