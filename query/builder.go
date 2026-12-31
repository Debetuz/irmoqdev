package query

import (
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// Sörovni konstruktorda qayta oçiş (O91): matn -> konstruktor holati (api/ui/configurator_query.js). Konstruktor
// tuzilma bilan ifodalay olmagan qism (murakkab ifoda, HAVING, TOTALS, içki sörov) öz matni bilan boradi, taşlanmaydi.
// Yöqolmaganini Same tekşiradi: konstruktor yasagan matn qayta öqilib, asl daraxt bilan solişturiladi.

// Konstruktor oça olmaydigan sörovlar - matnga tegilmaydi.
var (
	ErrBuilderUnion   = errors.New("UNION sörovi konstruktorda oçilmaydi")
	ErrBuilderNewline = errors.New("satr yoki qöştirnoqli nom içida yangi qator bor")
)

// Builder - konstruktor holati. Hamma ifoda - sörov tilidagi tayyor matn (nomlar kerak joyda qöştirnoqda).
type Builder struct {
	Distinct bool           `json:"distinct"`
	Fields   []BuilderField `json:"fields"`
	Tables   []BuilderTable `json:"tables"`
	Where    []BuilderCond  `json:"where"`
	Group    []string       `json:"group"`
	Having   string         `json:"having"`
	Order    []BuilderOrder `json:"order"`
	Limit    string         `json:"limit"` // matn: JS'da katta butun son yaxlitlanmasin
	Offset   string         `json:"offset"`
	Totals   string         `json:"totals"`
	Comments []string       `json:"comments"` // asl matndagi izohlar, belgisi bilan
}

// BuilderField - natija ustuni.
type BuilderField struct {
	Expr    string `json:"expr"`
	Agg     string `json:"agg"`     // SUM(x) - Agg "SUM", Expr "x"
	Alias   string `json:"alias"`   // böş - AS yöq
	Raw     bool   `json:"raw"`     // Expr oddiy maydon yöli emas
	HasAgg  bool   `json:"has_agg"` // ifoda içida agregat bor
	NoGroup bool   `json:"nogroup"` // GROUP BY ga qöşilmaydi
}

// BuilderTable - FROM yoki JOIN manbasi.
type BuilderTable struct {
	Path    string   `json:"path"`
	Virtual string   `json:"virtual"`
	Args    []string `json:"args,omitempty"` // virtual jadval sanalari
	Period  string   `json:"period"`
	Rest    string   `json:"rest"` // qolgan argumentlar: subconto turlari, şart
	Alias   string   `json:"alias"`
	Join    string   `json:"join"`
	On      string   `json:"on"`
	Sub     string   `json:"sub,omitempty"` // içki sörov matni
	Columns []string `json:"columns,omitempty"`
}

// BuilderCond - WHERE dagi AND bilan bog'langan bitta şart: `Expr Op Value` yoki Raw.
type BuilderCond struct {
	Expr  string `json:"expr"`
	Op    string `json:"op"`
	Value string `json:"value"`
	Raw   string `json:"raw"`
}

// BuilderOrder - ORDER BY elementi.
type BuilderOrder struct {
	Expr string `json:"alias"` // konstruktorda odatda ustun taxallusi
	Desc bool   `json:"desc"`
}

// Open - matnni konstruktor holatiga öqiydi.
func Open(src string) (*Builder, error) {
	q, err := Parse(src)
	if err != nil {
		return nil, err
	}
	if len(q.Selects) != 1 {
		return nil, ErrBuilderUnion
	}
	b := &Builder{Fields: []BuilderField{}, Tables: []BuilderTable{}, Where: []BuilderCond{}, Group: []string{}, Order: []BuilderOrder{}}
	if b.Comments, err = scanComments(src); err != nil {
		return nil, err
	}
	s := q.Selects[0]
	b.Distinct = s.Distinct
	for _, g := range s.GroupBy {
		b.Group = append(b.Group, formatExpr(g, 0))
	}
	grouped := len(s.GroupBy) > 0 || s.Having != nil || slices.ContainsFunc(s.Items, func(it SelectItem) bool { return !it.Star && containsAgg(it.Expr) })
	for _, it := range s.Items {
		b.Fields = append(b.Fields, builderField(it, grouped, b.Group))
	}
	b.Tables = append(b.Tables, builderTable(s.From))
	for _, j := range s.Joins {
		t := builderTable(j.Source)
		t.Join = map[JoinKind]string{JoinInner: "INNER", JoinLeft: "LEFT", JoinRight: "RIGHT", JoinFull: "FULL"}[j.Kind]
		t.On = formatExpr(j.On, 0)
		b.Tables = append(b.Tables, t)
	}
	if s.Where != nil {
		b.Where = builderConds(s.Where, b.Where)
	}
	if s.Having != nil {
		b.Having = formatExpr(s.Having, 0)
	}
	for _, o := range q.OrderBy {
		b.Order = append(b.Order, BuilderOrder{formatExpr(o.Expr, 0), o.Desc})
	}
	if q.Limit != nil {
		b.Limit = strconv.FormatInt(*q.Limit, 10)
	}
	if q.Offset != nil {
		b.Offset = strconv.FormatInt(*q.Offset, 10)
	}
	if q.Totals != nil {
		b.Totals = strings.TrimSpace(formatTotals(q.Totals))
	}
	return b, nil
}

func builderField(it SelectItem, grouped bool, group []string) BuilderField {
	f := BuilderField{}
	if it.Alias != "" {
		f.Alias = quoteIdent(it.Alias)
	}
	if it.Star {
		f.Expr, f.Raw, f.NoGroup = formatItem(it), true, true
		return f
	}
	e := it.Expr
	if c, ok := e.(*Call); ok && c.Over == nil && !c.Star && !c.Distinct && len(c.Args) == 1 && containsAgg(c) {
		f.Agg, e = strings.ToUpper(c.Name), c.Args[0]
	}
	_, path := e.(*Path)
	f.Expr, f.Raw = formatExpr(e, 0), !path
	if f.Agg != "" {
		return f
	}
	f.HasAgg = containsAgg(e)
	if _, lit := e.(*Literal); grouped {
		f.NoGroup = !slices.Contains(group, f.Expr)
	} else {
		f.NoGroup = lit || containsWindow(e)
	}
	return f
}

func builderTable(src Source) BuilderTable {
	switch x := src.(type) {
	case *SubquerySource:
		t := BuilderTable{Sub: formatQuery(x.Query), Alias: quoteIdent(x.Alias)}
		for _, it := range x.Query.Selects[0].Items {
			if p, ok := it.Expr.(*Path); it.Alias != "" {
				t.Columns = append(t.Columns, it.Alias)
			} else if ok {
				t.Columns = append(t.Columns, p.Parts[len(p.Parts)-1])
			}
		}
		return t
	case *RowsSource:
		t := BuilderTable{Path: formatRows(x), Alias: quoteIdent(x.Alias)}
		for _, c := range x.Cols {
			t.Columns = append(t.Columns, c.Name)
		}
		return t
	case *TableSource:
		t := BuilderTable{Path: quotePath(x.Path)}
		if x.Alias != "" {
			t.Alias = quoteIdent(x.Alias)
		}
		if !x.HasArgs || len(x.Path) != 3 {
			return t
		}
		t.Path, t.Virtual = quotePath(x.Path[:2]), quoteIdent(x.Path[2])
		dates := 2
		if strings.EqualFold(t.Virtual, "Balance") || strings.EqualFold(t.Virtual, "SliceLast") {
			dates = 1
		}
		rest := x.Args
		t.Args = []string{}
		for range min(dates, len(rest)) {
			t.Args = append(t.Args, formatExpr(rest[0], 0))
			rest = rest[1:]
		}
		if len(rest) > 0 && dates == 2 {
			if p, ok := rest[0].(*Path); ok && len(p.Parts) == 1 && periodLevels[strings.ToLower(p.Parts[0])] {
				t.Period = p.Parts[0]
				rest = rest[1:]
			}
		}
		parts := make([]string, len(rest))
		for i, a := range rest {
			parts[i] = formatExpr(a, 0)
		}
		t.Rest = strings.Join(parts, ", ")
		return t
	}
	return BuilderTable{}
}

// builderConds - AND zanjirini şartlarga ajratadi. Öngdagi qavsli AND ajratilmaydi: daraxt özgarmasin.
func builderConds(e Expr, out []BuilderCond) []BuilderCond {
	if x, ok := e.(*Binary); ok && x.Op == "AND" {
		return append(builderConds(x.L, out), builderCond(x.R))
	}
	return append(out, builderCond(e))
}

func builderCond(e Expr) BuilderCond {
	simple := func(x Expr, op, value string) BuilderCond {
		if _, ok := x.(*Path); !ok {
			return BuilderCond{Raw: formatExpr(e, 0)}
		}
		return BuilderCond{Expr: formatExpr(x, 0), Op: op, Value: value}
	}
	not := func(n bool, op string) string {
		if n {
			return "NOT " + op
		}
		return op
	}
	switch x := e.(type) {
	case *Binary:
		if precOf(x) == precCmp {
			return simple(x.L, x.Op, formatExpr(x.R, precAdd))
		}
	case *IsNull:
		if x.Not {
			return simple(x.X, "IS NOT NULL", "")
		}
		return simple(x.X, "IS NULL", "")
	case *Like:
		return simple(x.X, not(x.Not, "LIKE"), formatExpr(x.Pattern, precAdd))
	case *In:
		list := make([]string, len(x.List))
		for i, a := range x.List {
			list[i] = formatExpr(a, 0)
		}
		value := strings.Join(list, ", ")
		if x.Sub != nil {
			value = formatQuery(x.Sub)
		}
		return simple(x.X, not(x.Not, "IN"), "("+value+")")
	}
	return BuilderCond{Raw: formatExpr(e, 0)}
}

// scanComments - matndagi izohlar tartib bilan. Matn oldin Parse'dan ötgan: yopilmagan qöştirnoq bölmaydi.
func scanComments(src string) ([]string, error) {
	out := []string{}
	for i := 0; i < len(src); {
		switch c := src[i]; {
		case c == '\'' || c == '"': // '' - ketma-ket ikki satr deb öqilsa ham çegarasi bir xil
			n := strings.IndexByte(src[i+1:], c)
			if strings.ContainsAny(src[i+1:i+1+n], "\r\n") {
				return nil, ErrBuilderNewline
			}
			i += n + 2
		case strings.HasPrefix(src[i:], "--"):
			n := strings.IndexByte(src[i:], '\n')
			if n < 0 {
				n = len(src) - i
			}
			out = append(out, strings.TrimSpace(src[i:i+n]))
			i += n
		case strings.HasPrefix(src[i:], "/*"):
			n := strings.Index(src[i+2:], "*/") + 4
			out = append(out, src[i:i+n])
			i += n
		default:
			i++
		}
	}
	return out, nil
}

// Same - ikki sörov bir xilmi: daraxtlar solişturiladi, matndagi joy va funksiya nomining harf kattaligi hisobga olinmaydi.
func Same(a, b *Query) bool { return sameTree(reflect.ValueOf(a), reflect.ValueOf(b)) }

func sameTree(a, b reflect.Value) bool {
	if a.IsValid() != b.IsValid() {
		return false
	}
	if !a.IsValid() {
		return true
	}
	if a.Type() != b.Type() {
		return false
	}
	switch a.Kind() {
	case reflect.Pointer, reflect.Interface:
		if a.IsNil() || b.IsNil() {
			return a.IsNil() == b.IsNil()
		}
		return sameTree(a.Elem(), b.Elem())
	case reflect.Slice:
		if a.Len() != b.Len() {
			return false
		}
		for i := range a.Len() {
			if !sameTree(a.Index(i), b.Index(i)) {
				return false
			}
		}
		return true
	case reflect.Struct:
		if a.Type() == reflect.TypeFor[Pos]() {
			return true
		}
		for i := range a.NumField() {
			if a.Type() == reflect.TypeFor[Call]() && a.Type().Field(i).Name == "Name" {
				if strings.ToUpper(a.Field(i).String()) != strings.ToUpper(b.Field(i).String()) { // resolveCall kabi
					return false
				}
			} else if !sameTree(a.Field(i), b.Field(i)) {
				return false
			}
		}
		return true
	}
	return a.Equal(b)
}
