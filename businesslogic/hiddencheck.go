package businesslogic

import (
	"slices"
	"strings"

	"github.com/d5/tengo/v2/parser"
	"github.com/d5/tengo/v2/token"
)

// Yaşirin maydon (hidden_fields) qiymati rolga körinadigan joyga çiqişi (O119, 2027-01-01). Skript töliq yozuvni köradi: hisob-kitob
// unga tayanadi. Şuning uçun bu xato emas, ogohlantiriş: qaror konfiguratsiya muallifiniki.
//
// Tekşiriladi: xabar matni (reject, user_message, ask), before_write dagi set({...}) va asosida kiritişdagi fill. Qiymat ifodada
// töğridan-töğri yoki bir marta eʼlon qilingan özgaruvçi orqali kelişi kerak; sörov natijasi va funksiya orqali kelgani aytilmaydi.

// hiddenUse - ifodada uçragan yaşirin maydon.
type hiddenUse struct {
	pos   parser.Pos
	name  string   // "header.cost"
	field string   // "cost"
	roles []string // uni yaşirgan rollar
}

var messageFuncs = []string{"reject", "user_message", "ask"}

// valueFuncs - natijasi argument qiymatini olib çiqadigan funksiyalar; qolganlari (len, is_filled, ...) haqida hukm çiqarilmaydi.
var valueFuncs = []string{"string", "int", "float", "decimal", "copy", "format", "round", "abs", "min", "max", "sprintf", "sprint", "join"}

// hiddenIn - ifoda qiymatiga kiradigan yaşirin maydonlar. Solişturiş natijasi (ha/yöq) qiymatning özi emas.
func (c *fieldChecker) hiddenIn(e parser.Expr) []hiddenUse {
	switch x := e.(type) {
	case *parser.Ident:
		if s := c.env[x.Name]; s != nil {
			var out []hiddenUse
			for _, u := range s.hidden {
				u.pos = x.Pos()
				out = append(out, u)
			}
			return out
		}
	case *parser.SelectorExpr, *parser.IndexExpr:
		base, key, _ := memberOf(x)
		if key == nil {
			return nil
		}
		s := c.shapeOf(base)
		if s == nil || s.fields == nil || s.list || len(s.fields.Hidden[key.Value]) == 0 {
			return nil
		}
		name := key.Value
		if id, ok := base.(*parser.Ident); ok {
			name = id.Name + "." + name
		}
		return []hiddenUse{{x.Pos(), name, key.Value, s.fields.Hidden[key.Value]}}
	case *parser.ParenExpr:
		return c.hiddenIn(x.Expr)
	case *parser.UnaryExpr:
		if x.Token != token.Not {
			return c.hiddenIn(x.Expr)
		}
	case *parser.BinaryExpr:
		switch x.Token {
		case token.Equal, token.NotEqual, token.Less, token.LessEq, token.Greater, token.GreaterEq:
			return nil
		}
		return append(c.hiddenIn(x.LHS), c.hiddenIn(x.RHS)...)
	case *parser.CondExpr:
		return append(c.hiddenIn(x.True), c.hiddenIn(x.False)...)
	case *parser.ArrayLit:
		return c.hiddenInAll(x.Elements)
	case *parser.CallExpr:
		name := lastName(x.Func)
		if id, ok := x.Func.(*parser.Ident); ok {
			if _, own := c.env[id.Name]; own || c.reassigned[id.Name] {
				return nil
			}
			name = id.Name
		}
		if slices.Contains(valueFuncs, name) {
			return c.hiddenInAll(x.Args)
		}
	}
	return nil
}

func (c *fieldChecker) hiddenInAll(list []parser.Expr) (out []hiddenUse) {
	for _, e := range list {
		out = append(out, c.hiddenIn(e)...)
	}
	return out
}

// leak - çaqiruv yaşirin qiymatni körinadigan joyga çiqaradimi.
func (c *fieldChecker) leak(x *parser.CallExpr) {
	if fn, ok := x.Func.(*parser.Ident); ok {
		if _, own := c.env[fn.Name]; own || c.reassigned[fn.Name] {
			return
		}
		switch {
		case slices.Contains(messageFuncs, fn.Name):
			for _, u := range c.hiddenInAll(x.Args) {
				c.leaked(u, u.roles, "xabarda ("+fn.Name+") körinadi")
			}
		case fn.Name == "set" && c.place.Set != nil:
			c.leakMap(x, c.place.Set)
		}
		return
	}
	// fill.header.set({...}) va fill.<qism>.add({...})
	sel, ok := x.Func.(*parser.SelectorExpr)
	if !ok || c.place.Fill == nil {
		return
	}
	part, ok := sel.Expr.(*parser.SelectorExpr)
	if !ok || lastName(part.Expr) != "fill" {
		return
	}
	switch name, fn := lastName(part), lastName(sel); {
	case name == "header" && fn == "set":
		c.leakMap(x, c.place.Fill)
	case name != "header" && fn == "add":
		c.leakMap(x, &FieldSet{Object: c.place.Fill.Object + "." + name}) // jadval qismi maydoni yaşirilmaydi
	}
}

// leakMap - {maydon: yaşirin qiymat}: nişon maydonini öşa rol ham yaşirsa, qiymat unga körinmaydi.
func (c *fieldChecker) leakMap(x *parser.CallExpr, target *FieldSet) {
	if len(x.Args) != 1 {
		return
	}
	m, ok := x.Args[0].(*parser.MapLit)
	if !ok {
		return
	}
	for _, el := range m.Elements {
		for _, u := range c.hiddenIn(el.Value) {
			roles := slices.DeleteFunc(slices.Clone(u.roles), func(r string) bool { return slices.Contains(target.Hidden[el.Key], r) })
			c.leaked(u, roles, target.Object+"."+el.Key+" maydoniga ötadi, u esa oçiq")
		}
	}
}

func (c *fieldChecker) leaked(u hiddenUse, roles []string, where string) {
	if len(roles) == 0 {
		return
	}
	c.leaks = append(c.leaks, c.at(u.pos, "%s: yaşirin maydon (hidden_fields: Role.%s), qiymati %s", u.name, strings.Join(roles, ", Role."), where))
}
