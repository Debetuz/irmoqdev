package businesslogic

import (
	"fmt"
	"strings"

	"github.com/d5/tengo/v2"
	"github.com/shopspring/decimal"
)

// 1C bazasidan o'qish skriptda (2026-12-06, docs/onec_bux_reja_2026-12-06.md, 2-bosqich):
//
//	items := onec.buh.list("Catalog_Номенклатура", {filter: "DeletionMark eq false", select: "Ref_Key,Code,Description", all: true})
//	doc := onec.buh.get("Document_РеализацияТоваровУслуг", source_id)   // topilmasa - undefined
//	for r in doc.Товары { total = total + r.Сумма }                     // sonlar - Decimal
//
// FAQAT O'QIYDI. Faqat ishlov (processor) va "asosida kiritish" (fill) skriptlarida beriladi;
// o'tkazish (posting) skriptida YO'Q - tranzaksiya tashqi tarmoqqa bog'lanib qolmasin.
// businesslogic tarmoqni bilmaydi: so'rovni chaqiruvchi (api) OneCReader orqali bajaradi,
// manzil va parol ham o'sha yerda (sxema va skriptda emas).

// OneCListOptions - `list` ning ikkinchi argumenti (1C OData v3 sintaksisi o'zgarishsiz uzatiladi).
type OneCListOptions struct {
	Filter, Select, OrderBy, Expand string
	Top, Skip                       int
	All                             bool // sahifalab hammasini o'qish
}

// OneCReader - e'lon qilingan 1C ulanishlari (app.yaml onec_sources) orqali o'qish.
// Qiymatlar: son - decimal.Decimal, matn, bool, nil, ichma-ich map/[]any (tabel qismlari).
type OneCReader interface {
	Sources() []string
	List(source, entity string, o OneCListOptions) ([]map[string]interface{}, error)
	// Get - topilmasa (nil, nil).
	Get(source, entity, key, expand string) (map[string]interface{}, error)
}

type onecNamespace struct {
	tengo.ObjectImpl
	r OneCReader
}

func newOneCGlobal(r OneCReader) *onecNamespace { return &onecNamespace{r: r} }

func (n *onecNamespace) TypeName() string   { return "onec" }
func (n *onecNamespace) String() string     { return "<onec>" }
func (n *onecNamespace) IsFalsy() bool      { return false }
func (n *onecNamespace) Copy() tengo.Object { return n }

func (n *onecNamespace) IndexGet(index tengo.Object) (tengo.Object, error) {
	key, ok := index.(*tengo.String)
	if !ok {
		return nil, tengo.ErrInvalidIndexType
	}
	if n.r == nil {
		return nil, fmt.Errorf("businesslogic: onec.%s: bu skriptda 1C'dan o'qish imkoni yo'q (faqat ishlov va \"asosida kiritish\" skriptlarida)", key.Value)
	}
	for _, s := range n.r.Sources() {
		if strings.EqualFold(s, key.Value) {
			return &onecSource{r: n.r, name: s}, nil
		}
	}
	return nil, fmt.Errorf("businesslogic: onec.%s: bunday 1C ulanishi app.yaml onec_sources da e'lon qilinmagan (bor: %s)", key.Value, strings.Join(n.r.Sources(), ", "))
}

type onecSource struct {
	tengo.ObjectImpl
	r    OneCReader
	name string
}

func (s *onecSource) TypeName() string   { return "onec-source" }
func (s *onecSource) String() string     { return "<onec." + s.name + ">" }
func (s *onecSource) IsFalsy() bool      { return false }
func (s *onecSource) Copy() tengo.Object { return s }

func (s *onecSource) IndexGet(index tengo.Object) (tengo.Object, error) {
	key, ok := index.(*tengo.String)
	if !ok {
		return nil, tengo.ErrInvalidIndexType
	}
	switch key.Value {
	case "list":
		return &tengo.UserFunction{Name: "list", Value: s.list}, nil
	case "get":
		return &tengo.UserFunction{Name: "get", Value: s.get}, nil
	}
	return nil, fmt.Errorf("businesslogic: onec.%s.%s: noma'lum metod (.list(obyekt, opts) va .get(obyekt, guid) bor)", s.name, key.Value)
}

func (s *onecSource) list(args ...tengo.Object) (tengo.Object, error) {
	if len(args) < 1 || len(args) > 2 {
		return nil, fmt.Errorf("businesslogic: onec.%s.list(obyekt[, opts]) 1 yoki 2 ta argument talab qiladi", s.name)
	}
	entity, ok := tengo.ToString(args[0])
	if !ok {
		return nil, fmt.Errorf("businesslogic: onec.%s.list: obyekt nomi matn bo'lishi kerak", s.name)
	}
	var o OneCListOptions
	if len(args) == 2 {
		raw, err := mapArgToGo(args[1])
		if err != nil {
			return nil, fmt.Errorf("businesslogic: onec.%s.list: %w", s.name, err)
		}
		for k, v := range raw {
			switch k {
			case "filter", "select", "orderby", "expand":
				str, ok := v.(string)
				if !ok {
					return nil, fmt.Errorf("businesslogic: onec.%s.list: %s matn bo'lishi kerak", s.name, k)
				}
				switch k {
				case "filter":
					o.Filter = str
				case "select":
					o.Select = str
				case "orderby":
					o.OrderBy = str
				case "expand":
					o.Expand = str
				}
			case "top", "skip":
				i, ok := v.(int64)
				if !ok || i < 0 {
					return nil, fmt.Errorf("businesslogic: onec.%s.list: %s manfiy bo'lmagan butun son bo'lishi kerak", s.name, k)
				}
				if k == "top" {
					o.Top = int(i)
				} else {
					o.Skip = int(i)
				}
			case "all":
				b, ok := v.(bool)
				if !ok {
					return nil, fmt.Errorf("businesslogic: onec.%s.list: all true/false bo'lishi kerak", s.name)
				}
				o.All = b
			default:
				return nil, fmt.Errorf("businesslogic: onec.%s.list: noma'lum parametr %q (filter, select, orderby, expand, top, skip, all)", s.name, k)
			}
		}
	}
	rows, err := s.r.List(s.name, entity, o)
	if err != nil {
		return nil, fmt.Errorf("businesslogic: onec.%s.list: %w", s.name, err)
	}
	out := make([]tengo.Object, len(rows))
	for i, r := range rows {
		obj, err := onecValue(r)
		if err != nil {
			return nil, fmt.Errorf("businesslogic: onec.%s.list: %w", s.name, err)
		}
		out[i] = obj
	}
	return &tengo.ImmutableArray{Value: out}, nil
}

func (s *onecSource) get(args ...tengo.Object) (tengo.Object, error) {
	if len(args) < 2 || len(args) > 3 {
		return nil, fmt.Errorf("businesslogic: onec.%s.get(obyekt, guid[, expand]) 2 yoki 3 ta argument talab qiladi", s.name)
	}
	entity, ok1 := tengo.ToString(args[0])
	key, ok2 := tengo.ToString(args[1])
	if !ok1 || !ok2 {
		return nil, fmt.Errorf("businesslogic: onec.%s.get: obyekt nomi va guid matn bo'lishi kerak", s.name)
	}
	expand := ""
	if len(args) == 3 {
		expand, _ = tengo.ToString(args[2])
	}
	m, err := s.r.Get(s.name, entity, key, expand)
	if err != nil {
		return nil, fmt.Errorf("businesslogic: onec.%s.get: %w", s.name, err)
	}
	if m == nil {
		return tengo.UndefinedValue, nil
	}
	return onecValue(m)
}

// onecValue - 1C javobidagi qiymat -> Tengo (son - Decimal, float64 hech qachon).
func onecValue(v interface{}) (tengo.Object, error) {
	switch x := v.(type) {
	case nil:
		return tengo.UndefinedValue, nil
	case decimal.Decimal:
		return &Decimal{Value: x}, nil
	case string:
		return &tengo.String{Value: x}, nil
	case bool:
		if x {
			return tengo.TrueValue, nil
		}
		return tengo.FalseValue, nil
	case map[string]interface{}:
		m := make(map[string]tengo.Object, len(x))
		for k, val := range x {
			o, err := onecValue(val)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", k, err)
			}
			m[k] = o
		}
		return &tengo.ImmutableMap{Value: m}, nil
	case []interface{}:
		arr := make([]tengo.Object, len(x))
		for i, val := range x {
			o, err := onecValue(val)
			if err != nil {
				return nil, err
			}
			arr[i] = o
		}
		return &tengo.ImmutableArray{Value: arr}, nil
	}
	return nil, fmt.Errorf("kutilmagan qiymat turi %T", v)
}

// newOneCRefFunction - `onec_ref(ma'lumotnoma, guid)` (2026-12-07, 1C'dan to'ldirish): 1C GUID bo'yicha
// IRMOQ elementi id'si; bo'sh GUID yoki topilmasa - undefined. Faqat 1C hujjatidan to'ldirish skriptida.
func newOneCRefFunction(fn func(catalog, guid string) (string, error)) *tengo.UserFunction {
	return &tengo.UserFunction{Name: "onec_ref", Value: func(args ...tengo.Object) (tengo.Object, error) {
		if fn == nil {
			return nil, fmt.Errorf("businesslogic: onec_ref: faqat 1C hujjatidan to'ldirish skriptida ishlaydi (based_on: onec)")
		}
		if len(args) != 2 {
			return nil, fmt.Errorf("businesslogic: onec_ref(ma'lumotnoma, guid) 2 ta argument talab qiladi")
		}
		cat, ok := tengo.ToString(args[0])
		if !ok || cat == "" {
			return nil, fmt.Errorf("businesslogic: onec_ref: ma'lumotnoma nomi matn bo'lishi kerak")
		}
		if args[1] == tengo.UndefinedValue {
			return tengo.UndefinedValue, nil
		}
		guid, ok := tengo.ToString(args[1])
		if !ok {
			return nil, fmt.Errorf("businesslogic: onec_ref(%s): guid matn bo'lishi kerak", cat)
		}
		guid = strings.ToLower(strings.TrimSpace(guid))
		if guid == "" || guid == "00000000-0000-0000-0000-000000000000" {
			return tengo.UndefinedValue, nil
		}
		id, err := fn(cat, guid)
		if err != nil {
			return nil, fmt.Errorf("businesslogic: onec_ref(%s): %w", cat, err)
		}
		if id == "" {
			return tengo.UndefinedValue, nil
		}
		return &tengo.String{Value: id}, nil
	}}
}
