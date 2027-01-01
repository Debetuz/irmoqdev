package query

import (
	"reflect"
	"slices"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Hint - bajariladigan, lekin muallif boşqa narsa kutgan bölişi mumkin bölgan sörov joyi (O103). Xato emas: sörov özgarmaydi.
type Hint struct {
	Code   string `json:"code"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
	Source string `json:"source"` // virtual jadval: "Register.Stock.Balance"
	Field  string `json:"field"`
}

const (
	HintDimension = "vt_dimension" // ölçov şarti WHERE'da: qavs içida yozilsa jadval avval filtrlanadi
	HintSlice     = "slice_filter" // SliceLast'da ölçov bölmagan ustun: avval oxirgi yozuv olinadi, keyin filtrlanadi
)

// Hints - `Balance` va `SliceLast` ga WHERE'da qöyilgan şartlar. src oldin Prepare'dan ötgan bölişi kutiladi; ötmagan bölsa böş.
func Hints(src string, reg *metadata.SchemaRegistry) []Hint {
	q, err := Parse(src)
	if err != nil {
		return nil
	}
	idx := newSchemaIndex(reg)
	var out []Hint
	eachSelect(reflect.ValueOf(q), func(s *Select) { out = append(out, selectHints(s, idx)...) })
	return out
}

// eachSelect - daraxtdagi hamma SELECT, içki sörovlar bilan.
func eachSelect(v reflect.Value, f func(*Select)) {
	switch v.Kind() {
	case reflect.Interface, reflect.Pointer:
		if v.IsNil() {
			return
		}
		if s, ok := v.Interface().(*Select); ok {
			f(s)
		}
		eachSelect(v.Elem(), f)
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			eachSelect(v.Field(i), f)
		}
	case reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			eachSelect(v.Index(i), f)
		}
	}
}

type hintSource struct {
	name string
	dims map[string]bool // kiçik harfda
	cols map[string]bool // hamma ustuni, kiçik harfda
	last bool            // SliceLast
	null bool            // taşqi birlaştirişning NULL beradigan tomoni
}

func selectHints(s *Select, idx *schemaIndex) []Hint {
	if s.Where == nil {
		return nil
	}
	found := map[string]*hintSource{} // taxallus (kiçik harfda)
	add := func(src Source, nullable bool) {
		if ts, ok := src.(*TableSource); ok {
			if h := idx.hintSource(ts); h != nil && (h.last || !nullable) {
				h.null = nullable
				alias := ts.Alias
				if alias == "" {
					alias = ts.Path[len(ts.Path)-1]
				}
				found[strings.ToLower(alias)] = h
			}
		}
	}
	// Taşqi birlaştirişning NULL beradigan tomonida ölçov şartini köçiriş natijani özgartiradi, u yerda faqat HintSlice beriladi.
	nullable := false
	for i := len(s.Joins) - 1; i >= 0; i-- {
		j := s.Joins[i]
		add(j.Source, nullable || j.Kind == JoinLeft || j.Kind == JoinFull)
		nullable = nullable || j.Kind == JoinRight || j.Kind == JoinFull
	}
	add(s.From, nullable)
	if len(found) == 0 {
		return nil
	}

	var out []Hint
	for _, c := range conjuncts(s.Where, nil) {
		paths, ok := plainPaths(c)
		if !ok || len(paths) == 0 {
			continue
		}
		var src *hintSource
		dim, other := "", ""
		for _, p := range paths {
			var h *hintSource
			switch {
			case len(p.Parts) == 2:
				h = found[strings.ToLower(p.Parts[0])]
			case len(p.Parts) == 1:
				for _, x := range found {
					if x.cols[strings.ToLower(p.Parts[0])] { // ustun bir maʼnoli ekanini Prepare tekşirgan; yöq bölsa boşqa manbaniki
						h = x
					}
				}
			}
			if h == nil || src != nil && h != src {
				src = nil
				break
			}
			src = h
			name := p.Parts[len(p.Parts)-1]
			if h.dims[strings.ToLower(name)] {
				dim = name
			} else {
				other = name
			}
		}
		if src == nil {
			continue
		}
		code, field := HintDimension, dim
		if other != "" {
			if !src.last {
				continue // qoldiqning özi böyiça şart faqat WHERE'da yoziladi
			}
			code, field = HintSlice, other
		}
		if src.null && (other == "" || !dropsNull(c)) {
			continue // `IS NULL` va `COALESCE(...)` - topilmagan qatorni atayin qoldiradigan şart
		}
		p := paths[0].Position()
		out = append(out, Hint{Code: code, Line: p.Line, Column: p.Col, Source: src.name, Field: field})
	}
	return out
}

func (idx *schemaIndex) hintSource(ts *TableSource) *hintSource {
	kind, vt, ok := virtualKind(ts.Path)
	if !ok {
		return nil
	}
	h := &hintSource{dims: map[string]bool{}, cols: map[string]bool{}}
	var dims, rest []metadata.FieldDef
	switch {
	case kind == "register" && vt == "balance":
		name, ok := idx.registers[strings.ToLower(ts.Path[1])]
		if !ok {
			return nil
		}
		r := idx.reg.Registers[name]
		h.name, dims = "Register."+name+".Balance", r.Dimensions
		for _, f := range r.Resources {
			h.cols[strings.ToLower(f.Name)+"_balance"] = true
		}
	case vt == "slicelast":
		name, ok := idx.infoRegs[strings.ToLower(ts.Path[1])]
		if !ok {
			return nil
		}
		r := idx.reg.InformationRegisters[name]
		h.name, h.last, dims, rest = "InfoRegister."+name+".SliceLast", true, r.Dimensions, r.Fields
		h.cols["period"], h.cols["recorder"] = true, true
	default:
		return nil
	}
	for _, d := range dims {
		h.dims[strings.ToLower(d.Name)] = true
	}
	for _, d := range append(dims[:len(dims):len(dims)], rest...) {
		h.cols[strings.ToLower(d.Name)] = true
	}
	return h
}

// dropsNull - ustunning özi solişturiladigan şart (`ustun = qiymat`, IN, BETWEEN, LIKE): ustun NULL bölgan qator albatta tuşib qoladi.
func dropsNull(e Expr) bool {
	col := func(es ...Expr) bool {
		return slices.ContainsFunc(es, func(x Expr) bool { _, ok := x.(*Path); return ok })
	}
	switch x := e.(type) {
	case *Path:
		return true // mantiqiy ustun
	case *Binary:
		return x.Op != "OR" && x.Op != "AND" && col(x.L, x.R)
	case *Unary:
		if in, ok := x.X.(*In); ok && !in.Not {
			return x.Op == "NOT" && dropsNull(&In{X: in.X, Not: true, List: in.List, Sub: in.Sub})
		}
		return x.Op == "NOT" && dropsNull(x.X)
	case *In: // `NOT IN` böş massiv yoki böş içki sörov bilan hamma qatorni qoldiradi
		unknown := x.Sub != nil || slices.ContainsFunc(x.List, func(e Expr) bool { _, ok := e.(*Param); return ok })
		return col(x.X) && !(x.Not && unknown)
	case *Between:
		return col(x.X)
	case *Like:
		return col(x.X, x.Pattern)
	}
	return false
}

// conjuncts - AND bilan ulangan şartlar.
func conjuncts(e Expr, out []Expr) []Expr {
	if b, ok := e.(*Binary); ok && b.Op == "AND" {
		return conjuncts(b.R, conjuncts(b.L, out))
	}
	return append(out, e)
}

// plainPaths - ifodadagi ustunlar; içki sörov bölsa false.
func plainPaths(e Expr) (out []*Path, ok bool) {
	ok = true
	eachSelect(reflect.ValueOf(&e), func(*Select) { ok = false })
	var walk func(v reflect.Value)
	walk = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Interface, reflect.Pointer:
			if v.IsNil() {
				return
			}
			if p, is := v.Interface().(*Path); is {
				out = append(out, p)
				return
			}
			walk(v.Elem())
		case reflect.Struct:
			for i := 0; i < v.NumField(); i++ {
				walk(v.Field(i))
			}
		case reflect.Slice:
			for i := 0; i < v.Len(); i++ {
				walk(v.Index(i))
			}
		}
	}
	walk(reflect.ValueOf(&e))
	return out, ok
}
