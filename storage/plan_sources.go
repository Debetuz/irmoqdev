package storage

import "reflect"

// SourceRef — so'rov rejasi o'qiydigan sxema obyekti (B33: SI ma'lumot asbobi har manbaning o'qish ruxsatini
// tekshiradi). Kind: "catalog" | "document" | "register" | "info_register" | "ledger" | "chart".
type SourceRef struct {
	Kind string
	Name string
}

// PlanSources — reja tegadigan BARCHA manbalar: FROM/JOIN jadvallari, havola bo'ylab o'tishdan hosil bo'lgan
// yashirin JOIN'lar, virtual jadvallar va ichki so'rovlar (FROM, IN, EXISTS, skalyar). Reja daraxti reflection
// bilan aylanadi - yangi tugun turi qo'shilsa ham manba ko'zdan qochmaydi (ruxsat tekshiruvi fail-closed bo'lishi uchun).
func PlanSources(plan *PlanQuery) []SourceRef {
	seen := map[SourceRef]bool{}
	var out []SourceRef
	add := func(kind, name string) {
		r := SourceRef{Kind: kind, Name: name}
		if name != "" && !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	visited := map[uintptr]bool{}
	var walk func(v reflect.Value)
	walk = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Pointer:
			if v.IsNil() {
				return
			}
			if visited[v.Pointer()] {
				return
			}
			visited[v.Pointer()] = true
			walk(v.Elem())
		case reflect.Interface:
			if !v.IsNil() {
				walk(v.Elem())
			}
		case reflect.Struct:
			switch x := v.Interface().(type) {
			case PlanTable:
				kind := x.Kind
				if kind == "document_section" {
					kind = "document"
				}
				add(kind, x.Name)
				return
			case PlanVirtual:
				switch x.Kind {
				case "info_slice_last":
					add("info_register", x.Register)
				case "ledger_balance", "ledger_turnover", "ledger_turnover_drcr", "ledger_balance_turnover":
					add("ledger", x.Register)
				default:
					add("register", x.Register)
				}
			}
			for i := 0; i < v.NumField(); i++ {
				if v.Type().Field(i).IsExported() {
					walk(v.Field(i))
				}
			}
		case reflect.Slice, reflect.Array:
			for i := 0; i < v.Len(); i++ {
				walk(v.Index(i))
			}
		case reflect.Map:
			for _, k := range v.MapKeys() {
				walk(v.MapIndex(k))
			}
		}
	}
	walk(reflect.ValueOf(plan))
	return out
}
