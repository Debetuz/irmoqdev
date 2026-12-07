package businesslogic

import (
	"fmt"
	"strings"

	"github.com/d5/tengo/v2"
	"github.com/shopspring/decimal"
)

// value_table (2026-12-07; 1C ТаблицаЗначений): ustunlari e'lon qilingan jadval - skriptda oraliq hisob uchun.
//
//	t := value_table(["item", "qty", "sum"])
//	t.add({item: row.item, qty: row.quantity, sum: row.amount})
//	g := t.group_by(["item"], ["qty", "sum"])     // yangi jadval (Свернуть)
//	g.sort(["sum"], true)                          // joyida (Сортировать), kamayish bo'yicha
//	for r in g.rows() { ... r.item, r.sum ... }    // qatorlar - jonli map: r.qty = ... o'zgartiradi
//	jami := g.total("sum")                         // Decimal (aniq)
//	r := g.find({item: x})                         // birinchi mos qator yoki undefined
//
// Ustunlar qat'iy: add/set'da noma'lum ustun - xato (yozuvdagi xatoni jim yutib yubormaslik uchun). Sonlar
// yig'ilganda Decimal; float qiymat - xato (pul uchun float yo'q). Massiv/map yordamchilari (group_sum, sort_by,
// find_rows) bilan bir xil semantika - ular shu yerda qayta ishlatiladi.

const valueTableMaxRows = 1_000_000

// ValueTable — value_table(...) natijasi.
type ValueTable struct {
	tengo.ObjectImpl
	cols  []string
	known map[string]bool
	rows  []*tengo.Map
}

func newValueTable(cols []string) (*ValueTable, error) {
	vt := &ValueTable{known: map[string]bool{}}
	for _, c := range cols {
		c = strings.TrimSpace(c)
		if c == "" {
			return nil, fmt.Errorf("value_table: bo'sh ustun nomi")
		}
		if vt.known[c] {
			return nil, fmt.Errorf("value_table: %q ustuni ikki marta", c)
		}
		vt.known[c] = true
		vt.cols = append(vt.cols, c)
	}
	return vt, nil
}

func fnValueTable(args ...tengo.Object) (tengo.Object, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("value_table([\"ustun\", ...]) 1 ta argument talab qiladi, %d ta berildi", len(args))
	}
	cols, err := namesArg(args[0], "value_table", "ustunlar")
	if err != nil {
		return nil, err
	}
	if len(cols) == 0 {
		return nil, fmt.Errorf("value_table: kamida bitta ustun kerak")
	}
	return newValueTable(cols)
}

func (vt *ValueTable) TypeName() string { return "value_table" }
func (vt *ValueTable) String() string {
	return fmt.Sprintf("value_table(%s; %d qator)", strings.Join(vt.cols, ", "), len(vt.rows))
}
func (vt *ValueTable) IsFalsy() bool              { return len(vt.rows) == 0 }
func (vt *ValueTable) Equals(o tengo.Object) bool { return vt == o }
func (vt *ValueTable) Copy() tengo.Object         { return vt.clone() }
func (vt *ValueTable) CanIterate() bool           { return true }
func (vt *ValueTable) Iterate() tengo.Iterator {
	return (&tengo.Array{Value: vt.rowObjects()}).Iterate()
}
func (vt *ValueTable) rowObjects() []tengo.Object {
	out := make([]tengo.Object, len(vt.rows))
	for i, r := range vt.rows {
		out[i] = r
	}
	return out
}

func (vt *ValueTable) clone() *ValueTable {
	c, _ := newValueTable(vt.cols)
	for _, r := range vt.rows {
		m := make(map[string]tengo.Object, len(r.Value))
		for k, v := range r.Value {
			m[k] = v
		}
		c.rows = append(c.rows, &tengo.Map{Value: m})
	}
	return c
}

// checkValues — faqat e'lon qilingan ustunlar, float yo'q.
func (vt *ValueTable) checkValues(fn string, m map[string]tengo.Object) error {
	for k, v := range m {
		if !vt.known[k] {
			return fmt.Errorf("value_table.%s: noma'lum ustun %q (ustunlar: %s)", fn, k, strings.Join(vt.cols, ", "))
		}
		if _, ok := v.(*tengo.Float); ok {
			return fmt.Errorf("value_table.%s: %s - float qiymat; pul va miqdor uchun decimal(...) ishlating", fn, k)
		}
	}
	return nil
}

func (vt *ValueTable) addRow(fn string, m map[string]tengo.Object) (*tengo.Map, error) {
	if err := vt.checkValues(fn, m); err != nil {
		return nil, err
	}
	if len(vt.rows) >= valueTableMaxRows {
		return nil, fmt.Errorf("value_table.%s: %d qatordan ko'p", fn, valueTableMaxRows)
	}
	row := make(map[string]tengo.Object, len(vt.cols))
	for _, c := range vt.cols {
		row[c] = tengo.UndefinedValue
	}
	for k, v := range m {
		row[k] = v
	}
	r := &tengo.Map{Value: row}
	vt.rows = append(vt.rows, r)
	return r, nil
}

func (vt *ValueTable) col(fn string, o tengo.Object) (string, error) {
	s, ok := o.(*tengo.String)
	if !ok {
		return "", fmt.Errorf("value_table.%s: ustun nomi matn bo'lishi kerak", fn)
	}
	if !vt.known[s.Value] {
		return "", fmt.Errorf("value_table.%s: noma'lum ustun %q", fn, s.Value)
	}
	return s.Value, nil
}

func (vt *ValueTable) cols2(fn string, o tengo.Object, what string) ([]string, error) {
	names, err := namesArg(o, "value_table."+fn, what)
	if err != nil {
		return nil, err
	}
	for _, n := range names {
		if !vt.known[n] {
			return nil, fmt.Errorf("value_table.%s: noma'lum ustun %q", fn, n)
		}
	}
	return names, nil
}

func (vt *ValueTable) rowIndex(fn string, o tengo.Object) (int, error) {
	i, ok := o.(*tengo.Int)
	if !ok {
		return 0, fmt.Errorf("value_table.%s: qator raqami butun son bo'lishi kerak (0 dan)", fn)
	}
	if i.Value < 0 || int(i.Value) >= len(vt.rows) {
		return 0, fmt.Errorf("value_table.%s: %d-qator yo'q (qatorlar: %d)", fn, i.Value, len(vt.rows))
	}
	return int(i.Value), nil
}

func method(name string, n int, f func(args []tengo.Object) (tengo.Object, error)) *tengo.UserFunction {
	return &tengo.UserFunction{Name: name, Value: func(args ...tengo.Object) (tengo.Object, error) {
		if n >= 0 && len(args) != n {
			return nil, fmt.Errorf("value_table.%s %d ta argument talab qiladi, %d ta berildi", name, n, len(args))
		}
		return f(args)
	}}
}

func (vt *ValueTable) IndexGet(index tengo.Object) (tengo.Object, error) {
	key, ok := index.(*tengo.String)
	if !ok {
		return nil, tengo.ErrInvalidIndexType
	}
	switch key.Value {
	case "add":
		return method("add", -1, func(args []tengo.Object) (tengo.Object, error) {
			if len(args) > 1 {
				return nil, fmt.Errorf("value_table.add([{ustun: qiymat}]) 0 yoki 1 ta argument")
			}
			m := map[string]tengo.Object{}
			if len(args) == 1 {
				if m = mapElems(args[0]); m == nil {
					return nil, fmt.Errorf("value_table.add: map kutilgan, %s berildi", args[0].TypeName())
				}
			}
			return vt.addRow("add", m)
		}), nil
	case "count":
		return method("count", 0, func([]tengo.Object) (tengo.Object, error) { return &tengo.Int{Value: int64(len(vt.rows))}, nil }), nil
	case "columns":
		return method("columns", 0, func([]tengo.Object) (tengo.Object, error) {
			out := make([]tengo.Object, len(vt.cols))
			for i, c := range vt.cols {
				out[i] = &tengo.String{Value: c}
			}
			return &tengo.Array{Value: out}, nil
		}), nil
	case "rows":
		return method("rows", 0, func([]tengo.Object) (tengo.Object, error) { return &tengo.Array{Value: vt.rowObjects()}, nil }), nil
	case "get":
		return method("get", 1, func(args []tengo.Object) (tengo.Object, error) {
			i, err := vt.rowIndex("get", args[0])
			if err != nil {
				return nil, err
			}
			return vt.rows[i], nil
		}), nil
	case "set":
		return method("set", 3, func(args []tengo.Object) (tengo.Object, error) {
			i, err := vt.rowIndex("set", args[0])
			if err != nil {
				return nil, err
			}
			c, err := vt.col("set", args[1])
			if err != nil {
				return nil, err
			}
			if err := vt.checkValues("set", map[string]tengo.Object{c: args[2]}); err != nil {
				return nil, err
			}
			vt.rows[i].Value[c] = args[2]
			return tengo.UndefinedValue, nil
		}), nil
	case "remove":
		return method("remove", 1, func(args []tengo.Object) (tengo.Object, error) {
			i, err := vt.rowIndex("remove", args[0])
			if err != nil {
				return nil, err
			}
			vt.rows = append(vt.rows[:i], vt.rows[i+1:]...)
			return tengo.UndefinedValue, nil
		}), nil
	case "clear":
		return method("clear", 0, func([]tengo.Object) (tengo.Object, error) { vt.rows = nil; return tengo.UndefinedValue, nil }), nil
	case "copy":
		return method("copy", 0, func([]tengo.Object) (tengo.Object, error) { return vt.clone(), nil }), nil
	case "unload":
		return method("unload", 1, func(args []tengo.Object) (tengo.Object, error) {
			c, err := vt.col("unload", args[0])
			if err != nil {
				return nil, err
			}
			out := make([]tengo.Object, len(vt.rows))
			for i, r := range vt.rows {
				out[i] = cell(r.Value, c)
			}
			return &tengo.Array{Value: out}, nil
		}), nil
	case "total":
		return method("total", 1, func(args []tengo.Object) (tengo.Object, error) {
			c, err := vt.col("total", args[0])
			if err != nil {
				return nil, err
			}
			sum := decimal.Zero
			for i, r := range vt.rows {
				d, err := numOf(cell(r.Value, c), "value_table.total", true)
				if err != nil {
					return nil, fmt.Errorf("value_table.total: %d-qator, %s: %w", i+1, c, err)
				}
				sum = sum.Add(d)
			}
			return &Decimal{Value: sum}, nil
		}), nil
	case "find", "find_all":
		name := key.Value
		return method(name, 1, func(args []tengo.Object) (tengo.Object, error) {
			filter := mapElems(args[0])
			if filter == nil {
				return nil, fmt.Errorf("value_table.%s: shart map bo'lishi kerak", name)
			}
			for k := range filter {
				if !vt.known[k] {
					return nil, fmt.Errorf("value_table.%s: noma'lum ustun %q", name, k)
				}
			}
			found, err := fnFindRows(&tengo.Array{Value: vt.rowObjects()}, args[0])
			if err != nil {
				return nil, err
			}
			arr := found.(*tengo.Array).Value
			if name == "find_all" {
				return found, nil
			}
			if len(arr) == 0 {
				return tengo.UndefinedValue, nil
			}
			return arr[0], nil
		}), nil
	case "sort":
		return method("sort", -1, func(args []tengo.Object) (tengo.Object, error) {
			if len(args) < 1 || len(args) > 2 {
				return nil, fmt.Errorf("value_table.sort([ustunlar][, kamayish]) 1 yoki 2 ta argument")
			}
			if _, err := vt.cols2("sort", args[0], "ustunlar"); err != nil {
				return nil, err
			}
			sorted, err := fnSortBy(append([]tengo.Object{&tengo.Array{Value: vt.rowObjects()}}, args...)...)
			if err != nil {
				return nil, err
			}
			for i, o := range sorted.(*tengo.Array).Value {
				vt.rows[i] = o.(*tengo.Map)
			}
			return vt, nil
		}), nil
	case "group_by":
		return method("group_by", 2, func(args []tengo.Object) (tengo.Object, error) {
			keys, err := vt.cols2("group_by", args[0], "kalitlar")
			if err != nil {
				return nil, err
			}
			sums, err := vt.cols2("group_by", args[1], "yig'indilar")
			if err != nil {
				return nil, err
			}
			grouped, err := fnGroupSum(&tengo.Array{Value: vt.rowObjects()}, args[0], args[1])
			if err != nil {
				return nil, err
			}
			out, err := newValueTable(append(append([]string{}, keys...), sums...))
			if err != nil {
				return nil, err
			}
			for _, o := range grouped.(*tengo.Array).Value {
				out.rows = append(out.rows, o.(*tengo.Map))
			}
			return out, nil
		}), nil
	}
	return nil, fmt.Errorf("value_table: %q usuli yo'q (add, rows, get, set, remove, clear, copy, count, columns, unload, total, find, find_all, sort, group_by)", key.Value)
}
