package metadata

import (
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
)

// Hisoblanadigan ko'rsatkichlar (2026-12-01; OneBase СКД v2 "вычисляемые показатели"):
//
//	calculated:
//	  - name: margin
//	    synonyms: {ru: "Маржа", ...}
//	    expr: revenue - cost
//	  - name: margin_pct
//	    expr: (revenue - cost) / revenue * 100
//	    scale: 1
//
// Ifoda — son maydonlari (guruhlangan hisobotda `totals` dagilar), oldingi hisoblanadigan ko'rsatkichlar,
// o'nlik sonlar, + - * / va qavslar. Hisob ANIQ decimal bilan (float yo'q), natija `scale` (standart 2) gacha
// yaxlitlanadi. Guruh/jami qatorida qiymatlar o'sha qator yig'indisidan hisoblanadi (nisbat yig'ilmaydi).
// Nolga bo'lish yoki bo'sh qiymat — katak bo'sh.

// ReportCalc — bitta hisoblanadigan ko'rsatkich.
type ReportCalc struct {
	Name     string
	Expr     string
	Scale    int32
	Synonyms LocalizedString

	prog calcNode
	deps []string
}

// Deps — ifodadagi maydon nomlari.
func (c ReportCalc) Deps() []string { return append([]string(nil), c.deps...) }

// Eval — qiymatlar bilan hisoblaydi; ok=false — bo'sh (nolga bo'lish yoki qiymat yo'q).
func (c ReportCalc) Eval(vals map[string]decimal.Decimal) (decimal.Decimal, bool) {
	if c.prog == nil {
		return decimal.Zero, false
	}
	d, ok := c.prog.eval(vals)
	if !ok {
		return decimal.Zero, false
	}
	return d.Round(c.Scale), true
}

type rawReportCalc struct {
	Name     string            `yaml:"name"`
	Expr     string            `yaml:"expr"`
	Scale    *int32            `yaml:"scale"`
	Synonyms map[string]string `yaml:"synonyms"`
}

func parseReportCalcs(el errorList, report string, raw []rawReportCalc) []ReportCalc {
	var out []ReportCalc
	for i, rc := range raw {
		p := fmt.Sprintf("calculated[%d]", i)
		if !identRe.MatchString(rc.Name) {
			el.addf(p+".name", "Report.%s: hisoblanadigan ko'rsatkich nomi %q identifikator emas", report, rc.Name)
			continue
		}
		c := ReportCalc{Name: rc.Name, Expr: strings.TrimSpace(rc.Expr), Scale: 2, Synonyms: parseSynonyms(el, p+".synonyms", "Report."+report+"."+rc.Name, rc.Synonyms)}
		if rc.Scale != nil {
			if *rc.Scale < 0 || *rc.Scale > 10 {
				el.addf(p+".scale", "Report.%s.%s: scale 0..10 bo'lishi kerak", report, rc.Name)
			}
			c.Scale = *rc.Scale
		}
		prog, deps, err := parseCalcExpr(c.Expr)
		if err != nil {
			el.addf(p+".expr", "Report.%s.%s: ifoda: %v", report, rc.Name, err)
			continue
		}
		c.prog, c.deps = prog, deps
		out = append(out, c)
	}
	return out
}

// linkReportCalcs — ifoda maydonlari mavjud va son ekanini tekshiradi, ko'rsatkichni hisobot maydonlariga
// (decimal) qo'shadi. Guruhlangan hisobotda faqat totals va oldingi ko'rsatkichlar ishlatiladi.
func linkReportCalcs(el errorList, r *ReportDef) {
	allowed := map[string]bool{}
	if r.Grouped() {
		for _, t := range r.Totals {
			allowed[t] = true
		}
	} else {
		for n, f := range r.fields {
			if f.Type.IsNumeric() {
				allowed[n] = true
			}
		}
	}
	for i, c := range r.Calculated {
		p := fmt.Sprintf("calculated[%d]", i)
		if _, exists := r.fields[c.Name]; exists {
			el.addf(p+".name", "Report.%s: %q manba maydoni yoki boshqa ko'rsatkich bilan bir xil", r.Name, c.Name)
			continue
		}
		for _, d := range c.deps {
			if !allowed[d] {
				if r.Grouped() {
					el.addf(p+".expr", "Report.%s.%s: %q totals'da yoki oldingi ko'rsatkichlarda yo'q", r.Name, c.Name, d)
				} else {
					el.addf(p+".expr", "Report.%s.%s: %q son maydoni emas", r.Name, c.Name, d)
				}
			}
		}
		r.fields[c.Name] = FieldDef{Name: c.Name, Type: TypeDecimal, Precision: 28, Scale: int(c.Scale), Synonyms: c.Synonyms}
		allowed[c.Name] = true
	}
}

// ---- ifoda tahlili ----

type calcNode interface {
	eval(vals map[string]decimal.Decimal) (decimal.Decimal, bool)
}

type calcNum struct{ v decimal.Decimal }
type calcVar struct{ name string }
type calcNeg struct{ x calcNode }
type calcBin struct {
	op   byte
	l, r calcNode
}

func (n calcNum) eval(map[string]decimal.Decimal) (decimal.Decimal, bool) { return n.v, true }
func (n calcVar) eval(v map[string]decimal.Decimal) (decimal.Decimal, bool) {
	d, ok := v[n.name]
	return d, ok
}
func (n calcNeg) eval(v map[string]decimal.Decimal) (decimal.Decimal, bool) {
	d, ok := n.x.eval(v)
	return d.Neg(), ok
}
func (n calcBin) eval(v map[string]decimal.Decimal) (decimal.Decimal, bool) {
	a, ok := n.l.eval(v)
	if !ok {
		return decimal.Zero, false
	}
	b, ok := n.r.eval(v)
	if !ok {
		return decimal.Zero, false
	}
	switch n.op {
	case '+':
		return a.Add(b), true
	case '-':
		return a.Sub(b), true
	case '*':
		return a.Mul(b), true
	default:
		if b.IsZero() {
			return decimal.Zero, false
		}
		return a.DivRound(b, 16), true
	}
}

type calcParser struct {
	src  string
	pos  int
	deps []string
	seen map[string]bool
}

func parseCalcExpr(src string) (calcNode, []string, error) {
	if src == "" {
		return nil, nil, fmt.Errorf("bo'sh")
	}
	p := &calcParser{src: src, seen: map[string]bool{}}
	n, err := p.expr()
	if err != nil {
		return nil, nil, err
	}
	p.space()
	if p.pos < len(p.src) {
		return nil, nil, fmt.Errorf("%d-belgida kutilmagan %q", p.pos+1, p.src[p.pos:p.pos+1])
	}
	return n, p.deps, nil
}

func (p *calcParser) space() {
	for p.pos < len(p.src) && (p.src[p.pos] == ' ' || p.src[p.pos] == '\t') {
		p.pos++
	}
}

func (p *calcParser) expr() (calcNode, error) {
	l, err := p.term()
	if err != nil {
		return nil, err
	}
	for {
		p.space()
		if p.pos >= len(p.src) || (p.src[p.pos] != '+' && p.src[p.pos] != '-') {
			return l, nil
		}
		op := p.src[p.pos]
		p.pos++
		r, err := p.term()
		if err != nil {
			return nil, err
		}
		l = calcBin{op: op, l: l, r: r}
	}
}

func (p *calcParser) term() (calcNode, error) {
	l, err := p.unary()
	if err != nil {
		return nil, err
	}
	for {
		p.space()
		if p.pos >= len(p.src) || (p.src[p.pos] != '*' && p.src[p.pos] != '/') {
			return l, nil
		}
		op := p.src[p.pos]
		p.pos++
		r, err := p.unary()
		if err != nil {
			return nil, err
		}
		l = calcBin{op: op, l: l, r: r}
	}
}

func (p *calcParser) unary() (calcNode, error) {
	p.space()
	if p.pos < len(p.src) && p.src[p.pos] == '-' {
		p.pos++
		x, err := p.unary()
		if err != nil {
			return nil, err
		}
		return calcNeg{x}, nil
	}
	return p.primary()
}

func (p *calcParser) primary() (calcNode, error) {
	p.space()
	if p.pos >= len(p.src) {
		return nil, fmt.Errorf("ifoda chala tugagan")
	}
	c := p.src[p.pos]
	switch {
	case c == '(':
		p.pos++
		n, err := p.expr()
		if err != nil {
			return nil, err
		}
		p.space()
		if p.pos >= len(p.src) || p.src[p.pos] != ')' {
			return nil, fmt.Errorf("yopuvchi qavs yo'q")
		}
		p.pos++
		return n, nil
	case c >= '0' && c <= '9':
		start := p.pos
		for p.pos < len(p.src) && (p.src[p.pos] >= '0' && p.src[p.pos] <= '9' || p.src[p.pos] == '.') {
			p.pos++
		}
		d, err := decimal.NewFromString(p.src[start:p.pos])
		if err != nil {
			return nil, fmt.Errorf("son noto'g'ri: %q", p.src[start:p.pos])
		}
		return calcNum{d}, nil
	case c == '_' || (c|0x20 >= 'a' && c|0x20 <= 'z'):
		start := p.pos
		for p.pos < len(p.src) {
			ch := p.src[p.pos]
			if ch == '_' || (ch|0x20 >= 'a' && ch|0x20 <= 'z') || (ch >= '0' && ch <= '9') {
				p.pos++
				continue
			}
			break
		}
		name := p.src[start:p.pos]
		if !p.seen[name] {
			p.seen[name] = true
			p.deps = append(p.deps, name)
		}
		return calcVar{name}, nil
	}
	return nil, fmt.Errorf("%d-belgida kutilmagan %q", p.pos+1, string(c))
}
