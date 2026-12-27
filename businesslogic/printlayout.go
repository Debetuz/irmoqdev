package businesslogic

import (
	"fmt"
	"strings"
	"time"

	"github.com/d5/tengo/v2"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Bosma shakl maketini skript bilan to'ldirish (2026-12-07; 1C ТабличныйДокумент.Вывести(Макет.ПолучитьОбласть(...))):
//
//	a := layout.area("row")                 // soha: {area: "row", params: {}}
//	a.params.item = query.title("Catalog.Items", r.item)
//	sheet.put(a)                            // yoki sheet.put(layout.area("row", {item: ...}))
//	sheet.new_page()
//
// Skript faqat O'QIYDI (header, bo'limlar, query, constants) - bazaga yozmaydi. Parametr qiymatlari matnga
// aylantiriladi: decimal - aniq matn (formatlash - fmt_num bilan), undefined - bo'sh.

const printMaxPuts = 100000

// PrintContext — bosma shakl skripti uchun ma'lumot.
type PrintContext struct {
	Layout     *metadata.LayoutDef
	DocumentID string
	Header     map[string]interface{}
	Sections   map[string][]map[string]interface{}
	Query      QueryRunner
	Constants  map[string]interface{}

	// QueryPrivileged - query.privileged: foydalanuvçining qator çeklovisiz (2026-12-27). nil - skriptda aniq xato.
	QueryPrivileged QueryRunner
}

// PrintPut — bitta chiqarish.
type PrintPut struct {
	Area    string
	Params  map[string]string
	NewPage bool
}

func printParam(o tengo.Object) (string, error) {
	switch v := o.(type) {
	case *tengo.Undefined:
		return "", nil
	case *tengo.String:
		return v.Value, nil
	case *tengo.Int:
		return fmt.Sprint(v.Value), nil
	case *Decimal:
		return v.Value.String(), nil
	case *tengo.Bool:
		if v.IsFalsy() {
			return "", nil
		}
		return "✓", nil
	case *tengo.Time:
		return v.Value.UTC().Format(time.RFC3339), nil
	case *tengo.Float:
		return "", fmt.Errorf("float qiymat - decimal(...) yoki fmt_num ishlating")
	}
	return "", fmt.Errorf("%s qiymatini matnga aylantirib bo'lmaydi", o.TypeName())
}

// RunPrint — skriptni bajaradi va chiqarishlar ro'yxatini qaytaradi.
func RunPrint(reg *metadata.SchemaRegistry, ctx PrintContext) ([]PrintPut, error) {
	if ctx.Layout == nil || ctx.Layout.Script == "" {
		return nil, fmt.Errorf("businesslogic: RunPrint: maket skripti yo'q")
	}
	s := newScript(reg, ctx.Layout.Script)
	header := ctx.Header
	if header == nil {
		header = map[string]interface{}{}
	}
	if err := s.Add("header", header); err != nil {
		return nil, err
	}
	for name, rows := range ctx.Sections {
		arr := make([]interface{}, len(rows))
		for i, r := range rows {
			arr[i] = r
		}
		if err := s.Add(name, arr); err != nil {
			return nil, fmt.Errorf("businesslogic: RunPrint: tabel qismi %q: %w", name, err)
		}
	}
	if err := s.Add("document_id", ctx.DocumentID); err != nil {
		return nil, err
	}
	if err := s.Add("decimal", NewDecimalConstructor()); err != nil {
		return nil, err
	}
	if err := s.Add("reject", newRejectFunction()); err != nil {
		return nil, err
	}
	if err := addConstantsGlobal(s, ctx.Constants); err != nil {
		return nil, err
	}
	if err := s.Add("query", newQueryGlobal(ctx.Query, ctx.QueryPrivileged, reg)); err != nil {
		return nil, err
	}
	l := ctx.Layout
	area := &tengo.UserFunction{Name: "area", Value: func(args ...tengo.Object) (tengo.Object, error) {
		if len(args) < 1 || len(args) > 2 {
			return nil, fmt.Errorf("layout.area(\"nom\"[, {parametrlar}]) 1 yoki 2 ta argument")
		}
		name, ok := tengo.ToString(args[0])
		if !ok || l.Area(name) == nil {
			var names []string
			for _, a := range l.Areas {
				names = append(names, a.Name)
			}
			return nil, fmt.Errorf("layout.area: %q sohasi maketda yo'q (bor: %s)", args[0], strings.Join(names, ", "))
		}
		params := map[string]tengo.Object{}
		if len(args) == 2 {
			m := mapElems(args[1])
			if m == nil {
				return nil, fmt.Errorf("layout.area: parametrlar map bo'lishi kerak")
			}
			for k, v := range m {
				params[k] = v
			}
		}
		return &tengo.Map{Value: map[string]tengo.Object{"area": &tengo.String{Value: l.Area(name).Name}, "params": &tengo.Map{Value: params}}}, nil
	}}
	if err := s.Add("layout", &tengo.ImmutableMap{Value: map[string]tengo.Object{"area": area}}); err != nil {
		return nil, err
	}
	var puts []PrintPut
	put := &tengo.UserFunction{Name: "put", Value: func(args ...tengo.Object) (tengo.Object, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("sheet.put(layout.area(...)) 1 ta argument")
		}
		m := mapElems(args[0])
		name, _ := tengo.ToString(cell(m, "area"))
		if m == nil || l.Area(name) == nil {
			return nil, fmt.Errorf("sheet.put: layout.area(...) natijasi kutilgan")
		}
		pm := mapElems(cell(m, "params"))
		params := make(map[string]string, len(pm))
		for k, v := range pm {
			s, err := printParam(v)
			if err != nil {
				return nil, fmt.Errorf("sheet.put: %s.%s: %w", name, k, err)
			}
			params[k] = s
		}
		if len(puts) >= printMaxPuts {
			return nil, fmt.Errorf("sheet.put: %d tadan ko'p chiqarish", printMaxPuts)
		}
		puts = append(puts, PrintPut{Area: name, Params: params})
		return tengo.UndefinedValue, nil
	}}
	newPage := &tengo.UserFunction{Name: "new_page", Value: func(args ...tengo.Object) (tengo.Object, error) {
		puts = append(puts, PrintPut{NewPage: true})
		return tengo.UndefinedValue, nil
	}}
	if err := s.Add("sheet", &tengo.ImmutableMap{Value: map[string]tengo.Object{"put": put, "new_page": newPage}}); err != nil {
		return nil, err
	}
	if _, err := runScript(nil, s, ScriptTimeout); err != nil {
		return nil, fmt.Errorf("businesslogic: RunPrint: skript ijrosida xato: %w", err)
	}
	return puts, nil
}
