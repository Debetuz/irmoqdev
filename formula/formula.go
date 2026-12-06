// Package formula — hisoblanadigan maydonlar uchun arifmetik ifoda (2026-12-07): `quantity * price`,
// `sum(rows.amount)`, `round(amount * 12 / 100, 2)`.
//
// Bu skript tili EMAS (u Tengo) va so'rov tili ham emas: faqat arifmetika, aniq decimal bilan (float yo'q,
// AGENTS.md 1-qoida). Grammatika:
//
//	expr    = term { ("+" | "-") term }
//	term    = unary { ("*" | "/") unary }
//	unary   = [ "-" ] primary
//	primary = number | name | func "(" args ")" | "(" expr ")"
//	func    = sum(qism.ustun) | round(expr, butun) | abs(expr) | min(expr, expr) | max(expr, expr)
//
// Paket metadata'ni bilmaydi: Parse ifodadagi havolalarni (Refs) qaytaradi, ularni sxemaga solishtirish —
// chaqiruvchining (metadata Link) ishi; Eval qiymatlarni Env orqali oladi.
package formula

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/shopspring/decimal"
)

// DivPrecision — bo'lish natijasidagi kasr xonalari (oxirida maydon shkalasiga yaxlitlanadi).
const DivPrecision = 16

// Ref — ifodadagi havola: oddiy maydon (Section bo'sh) yoki sum(Section.Name).
type Ref struct {
	Section string
	Name    string
}

// Env — qiymatlar manbai. Value — maydon qiymati (bo'sh/NULL — nol); Sum — tabel qismi ustuni yig'indisi.
type Env interface {
	Value(name string) (decimal.Decimal, error)
	Sum(section, column string) (decimal.Decimal, error)
}

// Expr — tahlil qilingan ifoda.
type Expr struct {
	src  string
	root node
	refs []Ref
}

// Source — asl matn.
func (e *Expr) Source() string { return e.src }

// Refs — havolalar (takrorsiz, uchragan tartibda).
func (e *Expr) Refs() []Ref { return append([]Ref(nil), e.refs...) }

// Eval — ifoda qiymati.
func (e *Expr) Eval(env Env) (decimal.Decimal, error) { return e.root.eval(env) }

type node interface {
	eval(env Env) (decimal.Decimal, error)
}

type numNode struct{ v decimal.Decimal }
type refNode struct{ name string }
type sumNode struct{ sec, col string }
type negNode struct{ x node }
type binNode struct {
	op   byte
	l, r node
}
type callNode struct {
	fn   string
	args []node
	n    int32 // round: xonalar soni
}

func (n numNode) eval(Env) (decimal.Decimal, error)     { return n.v, nil }
func (n refNode) eval(env Env) (decimal.Decimal, error) { return env.Value(n.name) }
func (n sumNode) eval(env Env) (decimal.Decimal, error) { return env.Sum(n.sec, n.col) }
func (n negNode) eval(env Env) (decimal.Decimal, error) {
	v, err := n.x.eval(env)
	return v.Neg(), err
}

// ErrDivByZero — nolga bo'lish.
var ErrDivByZero = errors.New("formula: nolga bo'lish")

func (n binNode) eval(env Env) (decimal.Decimal, error) {
	l, err := n.l.eval(env)
	if err != nil {
		return decimal.Zero, err
	}
	r, err := n.r.eval(env)
	if err != nil {
		return decimal.Zero, err
	}
	switch n.op {
	case '+':
		return l.Add(r), nil
	case '-':
		return l.Sub(r), nil
	case '*':
		return l.Mul(r), nil
	default:
		if r.IsZero() {
			return decimal.Zero, ErrDivByZero
		}
		return l.DivRound(r, DivPrecision), nil
	}
}

func (n callNode) eval(env Env) (decimal.Decimal, error) {
	vals := make([]decimal.Decimal, len(n.args))
	for i, a := range n.args {
		v, err := a.eval(env)
		if err != nil {
			return decimal.Zero, err
		}
		vals[i] = v
	}
	switch n.fn {
	case "round":
		return vals[0].Round(n.n), nil
	case "abs":
		return vals[0].Abs(), nil
	case "min":
		return decimal.Min(vals[0], vals[1]), nil
	default: // max
		return decimal.Max(vals[0], vals[1]), nil
	}
}

// ---- tahlil ----

type tok struct {
	kind byte // n (son), i (nom), o (belgi), e (oxir)
	s    string
	pos  int
}

func lex(src string) ([]tok, error) {
	var out []tok
	rs := []rune(src)
	for i := 0; i < len(rs); {
		c := rs[i]
		switch {
		case unicode.IsSpace(c):
			i++
		case c >= '0' && c <= '9':
			j := i
			dot := false
			for j < len(rs) && (rs[j] >= '0' && rs[j] <= '9' || rs[j] == '.' && !dot) {
				if rs[j] == '.' {
					dot = true
				}
				j++
			}
			out = append(out, tok{'n', string(rs[i:j]), i})
			i = j
		case c == '_' || c < 128 && unicode.IsLetter(c):
			j := i
			for j < len(rs) && (rs[j] == '_' || rs[j] < 128 && (unicode.IsLetter(rs[j]) || unicode.IsDigit(rs[j]))) {
				j++
			}
			out = append(out, tok{'i', string(rs[i:j]), i})
			i = j
		case strings.ContainsRune("+-*/(),.", c):
			out = append(out, tok{'o', string(c), i})
			i++
		default:
			return nil, fmt.Errorf("formula: %d-belgi %q kutilmagan", i+1, c)
		}
	}
	return append(out, tok{'e', "", len(rs)}), nil
}

type parser struct {
	toks []tok
	p    int
	refs []Ref
	seen map[Ref]bool
}

func (ps *parser) peek() tok { return ps.toks[ps.p] }
func (ps *parser) next() tok { t := ps.toks[ps.p]; ps.p++; return t }

func (ps *parser) expect(s string) error {
	t := ps.next()
	if t.kind != 'o' || t.s != s {
		return fmt.Errorf("formula: %d-belgida %q kutilgan edi, %q bor", t.pos+1, s, t.s)
	}
	return nil
}

func (ps *parser) addRef(r Ref) {
	if !ps.seen[r] {
		ps.seen[r] = true
		ps.refs = append(ps.refs, r)
	}
}

// Parse — ifodani tahlil qiladi. Bo'sh matn — xato.
func Parse(src string) (*Expr, error) {
	if strings.TrimSpace(src) == "" {
		return nil, errors.New("formula: bo'sh ifoda")
	}
	if len(src) > 2000 {
		return nil, errors.New("formula: ifoda juda uzun (2000 belgidan ko'p)")
	}
	toks, err := lex(src)
	if err != nil {
		return nil, err
	}
	ps := &parser{toks: toks, seen: map[Ref]bool{}}
	root, err := ps.expr(0)
	if err != nil {
		return nil, err
	}
	if t := ps.peek(); t.kind != 'e' {
		return nil, fmt.Errorf("formula: %d-belgida ortiqcha %q", t.pos+1, t.s)
	}
	return &Expr{src: src, root: root, refs: ps.refs}, nil
}

const maxDepth = 64

func (ps *parser) expr(d int) (node, error) {
	if d > maxDepth {
		return nil, errors.New("formula: ifoda juda chuqur")
	}
	l, err := ps.term(d)
	if err != nil {
		return nil, err
	}
	for {
		t := ps.peek()
		if t.kind != 'o' || (t.s != "+" && t.s != "-") {
			return l, nil
		}
		ps.next()
		r, err := ps.term(d)
		if err != nil {
			return nil, err
		}
		l = binNode{op: t.s[0], l: l, r: r}
	}
}

func (ps *parser) term(d int) (node, error) {
	l, err := ps.unary(d)
	if err != nil {
		return nil, err
	}
	for {
		t := ps.peek()
		if t.kind != 'o' || (t.s != "*" && t.s != "/") {
			return l, nil
		}
		ps.next()
		r, err := ps.unary(d)
		if err != nil {
			return nil, err
		}
		l = binNode{op: t.s[0], l: l, r: r}
	}
}

func (ps *parser) unary(d int) (node, error) {
	if t := ps.peek(); t.kind == 'o' && t.s == "-" {
		ps.next()
		x, err := ps.unary(d + 1)
		if err != nil {
			return nil, err
		}
		return negNode{x}, nil
	}
	return ps.primary(d)
}

var funcs = map[string]int{"sum": 1, "round": 2, "abs": 1, "min": 2, "max": 2}

func (ps *parser) primary(d int) (node, error) {
	t := ps.next()
	switch t.kind {
	case 'n':
		v, err := decimal.NewFromString(t.s)
		if err != nil || strings.HasSuffix(t.s, ".") {
			return nil, fmt.Errorf("formula: %d-belgida noto'g'ri son %q", t.pos+1, t.s)
		}
		return numNode{v}, nil
	case 'i':
		name := t.s
		if nt := ps.peek(); nt.kind == 'o' && nt.s == "(" {
			argc, ok := funcs[strings.ToLower(name)]
			if !ok {
				return nil, fmt.Errorf("formula: %d-belgida noma'lum funksiya %q (bor: sum, round, abs, min, max)", t.pos+1, name)
			}
			fn := strings.ToLower(name)
			ps.next()
			if fn == "sum" {
				sec := ps.next()
				if sec.kind != 'i' {
					return nil, fmt.Errorf("formula: sum(qism.ustun) kutilgan (%d-belgi)", sec.pos+1)
				}
				if err := ps.expect("."); err != nil {
					return nil, fmt.Errorf("formula: sum(qism.ustun) kutilgan: %w", err)
				}
				col := ps.next()
				if col.kind != 'i' {
					return nil, fmt.Errorf("formula: sum(qism.ustun) kutilgan (%d-belgi)", col.pos+1)
				}
				if err := ps.expect(")"); err != nil {
					return nil, err
				}
				ps.addRef(Ref{Section: sec.s, Name: col.s})
				return sumNode{sec.s, col.s}, nil
			}
			c := callNode{fn: fn}
			for i := 0; i < argc; i++ {
				if i > 0 {
					if err := ps.expect(","); err != nil {
						return nil, err
					}
				}
				if fn == "round" && i == 1 {
					nt := ps.next()
					if nt.kind != 'n' || strings.Contains(nt.s, ".") || len(nt.s) > 2 {
						return nil, fmt.Errorf("formula: round(x, n) da n - 0..99 butun son (%d-belgi)", nt.pos+1)
					}
					var n int32
					fmt.Sscan(nt.s, &n)
					c.n = n
					continue
				}
				a, err := ps.expr(d + 1)
				if err != nil {
					return nil, err
				}
				c.args = append(c.args, a)
			}
			if err := ps.expect(")"); err != nil {
				return nil, err
			}
			return c, nil
		}
		if nt := ps.peek(); nt.kind == 'o' && nt.s == "." {
			return nil, fmt.Errorf("formula: %d-belgida %q: boshqa qism ustuniga faqat sum(qism.ustun) bilan murojaat qilinadi", t.pos+1, name)
		}
		ps.addRef(Ref{Name: name})
		return refNode{name}, nil
	case 'o':
		if t.s == "(" {
			x, err := ps.expr(d + 1)
			if err != nil {
				return nil, err
			}
			if err := ps.expect(")"); err != nil {
				return nil, err
			}
			return x, nil
		}
	}
	if t.kind == 'e' {
		return nil, errors.New("formula: ifoda to'satdan tugadi")
	}
	return nil, fmt.Errorf("formula: %d-belgida kutilmagan %q", t.pos+1, t.s)
}
