package businesslogic

import (
	"maps"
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
	name  string // "header.cost"
	field string // "cost"
}

var messageFuncs = []string{"reject", "user_message", "ask"}

// valueFuncs, moduleFuncs - natijasi argument qiymatini olib çiqadigan funksiyalar; qolganlari (len, is_filled, ...) haqida hukm
// çiqarilmaydi.
var (
	valueFuncs  = []string{"string", "int", "float", "decimal", "copy", "format", "append", "to_num", "min_of", "max_of", "fmt_num", "amount_in_words"}
	moduleFuncs = map[string][]string{"fmt": {"sprintf"}, "text": {"join"}, "math": {"abs", "ceil", "floor", "max", "min"}}
)

// hiddenIn - ifoda qiymatiga kiradigan yaşirin maydonlar, har biri bir marta. Solişturiş natijasi (ha/yöq) qiymatning özi emas.
func (c *fieldChecker) hiddenIn(e parser.Expr) []hiddenUse {
	switch x := e.(type) {
	case *parser.Ident:
		if s := c.env[x.Name]; s != nil {
			out := slices.Clone(s.hidden)
			for i := range out {
				out[i].pos = x.Pos()
			}
			return out
		}
	case *parser.SelectorExpr, *parser.IndexExpr:
		base, key, _ := memberOf(x)
		if key == nil {
			return nil
		}
		s := c.shapeOf(base)
		if s == nil || s.fields == nil || s.list || !s.fields.Hidden[key.Value] {
			return nil
		}
		name := key.Value
		if id, ok := base.(*parser.Ident); ok {
			name = id.Name + "." + name
		}
		return []hiddenUse{{x.Pos(), name, key.Value}}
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
		return c.hiddenInAll(x.LHS, x.RHS)
	case *parser.CondExpr:
		return c.hiddenInAll(x.True, x.False)
	case *parser.ArrayLit:
		return c.hiddenInAll(x.Elements...)
	case *parser.CallExpr:
		if c.keepsValue(x.Func) {
			return c.hiddenInAll(x.Args...)
		}
	}
	return nil
}

func (c *fieldChecker) hiddenInAll(list ...parser.Expr) (out []hiddenUse) {
	for _, e := range list {
		for _, u := range c.hiddenIn(e) {
			if !slices.ContainsFunc(out, func(o hiddenUse) bool { return o.field == u.field }) {
				out = append(out, u)
			}
		}
	}
	return out
}

func (c *fieldChecker) keepsValue(fn parser.Expr) bool {
	switch x := fn.(type) {
	case *parser.Ident:
		return c.global(x.Name) && slices.Contains(valueFuncs, x.Name)
	case *parser.SelectorExpr:
		s := c.shapeOf(x.Expr)
		return s != nil && slices.Contains(moduleFuncs[s.module], lastName(x))
	}
	return false
}

// global - nom platformaniki, skript uni qayta eʼlon qilmagan.
func (c *fieldChecker) global(name string) bool {
	_, own := c.env[name]
	return !own && !c.reassigned[name]
}

// carry - özgaruvçi şakliga qiymatidagi yaşirin maydonlarni qöşadi.
func (c *fieldChecker) carry(e parser.Expr, s *shape) *shape {
	if !c.leaky {
		return s
	}
	if m, ok := e.(*parser.MapLit); ok {
		s.values = map[string][]hiddenUse{}
		for _, el := range m.Elements {
			s.values[el.Key] = c.hiddenIn(el.Value)
		}
	} else if h := c.hiddenIn(e); len(h) > 0 && s == nil {
		s = &shape{hidden: h}
	}
	return s
}

// carryKey - `patch.note = ...`: skript map'ining bitta kaliti.
func (c *fieldChecker) carryKey(l, value parser.Expr) {
	if base, key, _ := memberOf(l); key != nil {
		if s := c.shapeOf(base); s != nil && s.values != nil {
			s.values[key.Value] = c.hiddenIn(value)
		}
	}
}

// leak - çaqiruv yaşirin qiymatni körinadigan joyga çiqaradimi.
func (c *fieldChecker) leak(x *parser.CallExpr) {
	if !c.leaky || c.place.LeaksTo == nil {
		return
	}
	if fn, ok := x.Func.(*parser.Ident); ok {
		switch {
		case !c.global(fn.Name):
		case slices.Contains(messageFuncs, fn.Name):
			args := x.Args
			if len(args) == 1 {
				if m, ok := args[0].(*parser.MapLit); ok { // {til: matn}
					args = make([]parser.Expr, len(m.Elements))
					for i, el := range m.Elements {
						args[i] = el.Value
					}
				}
			}
			for _, u := range c.hiddenInAll(args...) {
				c.leaked(u, "", "xabarda ("+fn.Name+") körinadi")
			}
		case fn.Name == "set" && c.place.Set != "":
			c.leakMap(x, c.place.Set, false)
		}
		return
	}
	// fill.header.set({...}) va fill.<qism>.add({...})
	sel, ok := x.Func.(*parser.SelectorExpr)
	if !ok || c.place.Fill == "" {
		return
	}
	part, ok := sel.Expr.(*parser.SelectorExpr)
	if !ok || lastName(part.Expr) != "fill" {
		return
	}
	switch name, fn := lastName(part), lastName(sel); {
	case name == "header" && fn == "set":
		c.leakMap(x, c.place.Fill, false)
	case name != "header" && fn == "add":
		c.leakMap(x, c.place.Fill+"."+name, true) // jadval qismi maydoni yaşirilmaydi
	}
}

// leakMap - {maydon: yaşirin qiymat}, joyida yozilgan yoki özgaruvçidagi map.
func (c *fieldChecker) leakMap(x *parser.CallExpr, object string, row bool) {
	if len(x.Args) != 1 {
		return
	}
	s := c.carry(x.Args[0], c.shapeOf(x.Args[0]))
	if s == nil {
		return
	}
	for _, key := range slices.Sorted(maps.Keys(s.values)) {
		target := key
		if row {
			target = ""
		}
		for _, u := range s.values[key] {
			c.leaked(u, target, object+"."+key+" maydoniga ötadi, u esa oçiq")
		}
	}
}

func (c *fieldChecker) leaked(u hiddenUse, target, where string) {
	if roles := c.place.LeaksTo(u.field, target); len(roles) > 0 {
		c.leaks = append(c.leaks, c.at(u.pos, "%s: yaşirin maydon (hidden_fields: Role.%s), qiymati %s", u.name, strings.Join(roles, ", Role."), where))
	}
}
