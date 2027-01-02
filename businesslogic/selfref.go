package businesslogic

import (
	"fmt"

	"github.com/d5/tengo/v2"
	"github.com/d5/tengo/v2/stdlib"
)

// Özini öz içiga olgan qiymat (O149): `a.x = a` yoki daraxtdagi ota havolasi. Uni yasaş, öqiş, `find_rows` va `sort_by` ga
// beriş mumkin. Lekin matnga ögirganda, nusxalaganda yoki Go qiymatiga aylantirganda Tengo töxtamaydi: stek töladi va butun
// dastur yopiladi, recover buni ushlamaydi. Şuning uçun skript çaqiradigan har Go funksiyasi argumentlari oldindan tekşiriladi.
//
// Tekşirilmaydigan ikki joy: qoşişda çap tomon matn ekani yozuvdan körinmasa (`s + a`) va xarita kaliti (`m[a]`). Har
// qoşiş va har indeksni tekşiriş oddiy siklni 1,6-2,7 marta sekinlaştirardi.

// selfRefDepth - şundan çuqurda uçragan qiymatlar eslab qolinadi; oddiy maʼlumot bungaça tugaydi va xarita ajratilmaydi.
const selfRefDepth = 8

func selfRef(o tengo.Object, depth int, met map[tengo.Object]bool) bool {
	list, fields := listItems(o), mapItems(o)
	if e, ok := o.(*tengo.Error); ok && e.Value != nil {
		list = []tengo.Object{e.Value}
	}
	if len(list) == 0 && len(fields) == 0 {
		return false
	}
	if depth > selfRefDepth {
		if inside, ok := met[o]; ok {
			return inside
		}
		met[o] = true
		defer func() { met[o] = false }()
	}
	for _, x := range list {
		if selfRef(x, depth+1, met) {
			return true
		}
	}
	for _, x := range fields {
		if selfRef(x, depth+1, met) {
			return true
		}
	}
	return false
}

func noSelfRef(fn string, args ...tengo.Object) error {
	for _, a := range args {
		switch a.(type) {
		case *tengo.String, *tengo.Int, *tengo.Bool, *tengo.Undefined, *Decimal:
			continue
		}
		if selfRef(a, 0, map[tengo.Object]bool{}) {
			return fmt.Errorf("%s: qiymat özini öz içiga olgan (masalan a.x = a), uni matnga ögirib, nusxalab yoki uzatib bölmaydi", fn)
		}
	}
	return nil
}

// guarded - skriptga beriladigan qiymat: undagi hamma funksiya argumentini tekşiradi, funksiya qaytargan funksiyalar ham.
// Notaniş tur - metodlari bor nom (`catalogs`, `query`, ...): yangisi qöşilganda ham himoyasiz qolmaydi.
func guarded(o tengo.Object) tengo.Object {
	switch x := o.(type) {
	case *tengo.UserFunction:
		return &tengo.UserFunction{Name: x.Name, Value: func(args ...tengo.Object) (tengo.Object, error) {
			if err := noSelfRef(x.Name, args...); err != nil {
				return nil, err
			}
			out, err := x.Value(args...)
			return guarded(out), err
		}}
	case *tengo.ImmutableMap:
		return &tengo.ImmutableMap{Value: guardedAttrs(x.Value)}
	case nil, *tengo.Array, *tengo.Bool, *tengo.BuiltinFunction, *tengo.Bytes, *tengo.Char, *tengo.CompiledFunction, *tengo.Error, *tengo.Float,
		*tengo.ImmutableArray, *tengo.Int, *tengo.Map, *tengo.String, *tengo.Time, *tengo.Undefined, *Decimal, *ValueTable, *constantsMap, *guardedName:
		return o
	}
	return &guardedName{Object: o}
}

func guardedAttrs(m map[string]tengo.Object) map[string]tengo.Object {
	out := make(map[string]tengo.Object, len(m))
	for k, v := range m {
		out[k] = guarded(v)
	}
	return out
}

type guardedName struct{ tengo.Object }

func (g *guardedName) Copy() tengo.Object { return g }

func (g *guardedName) IndexGet(index tengo.Object) (tengo.Object, error) {
	o, err := g.Object.IndexGet(index)
	return guarded(o), err
}

// Add - skript global'i; undagi funksiyalar himoyalangan holda beriladi.
func (s *script) Add(name string, v interface{}) error {
	if o, ok := v.(tengo.Object); ok {
		v = guarded(o)
	}
	return s.Script.Add(name, v)
}

// tengoModules - Tengo'ning tayyor modullari (text, fmt, ...), funksiyalari himoyalangan.
var tengoModules = func() map[string]map[string]tengo.Object {
	out := map[string]map[string]tengo.Object{}
	for name, attrs := range stdlib.BuiltinModules {
		out[name] = guardedAttrs(attrs)
	}
	return out
}()

func addTengoModules(mm *tengo.ModuleMap, names ...string) {
	mm.AddMap(stdlib.GetModuleMap(names...))
	for _, n := range names {
		if attrs, ok := tengoModules[n]; ok {
			mm.AddBuiltinModule(n, attrs)
		}
	}
}
