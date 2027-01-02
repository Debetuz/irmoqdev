package businesslogic

// Skriptlar uchun umumiy yordamchi funksiyalar (2026-12-07, docs/skript_imkoniyatlari_tahlil_2026-12-07.md, P1).
//
// Barcha kontekstlarda (o'tkazish, asosida kiritish, on_change, before_write, ishlov, HTTP servis) global
// sifatida va `import("irmoq")` modulida (umumiy modullar global'larni ko'rmaydi) beriladi.
//
// Nomlar ATAYLAB o'ziga xos (`year_of`, `min_of`, `to_num`, `is_filled`): Tengo yuqori darajada global nom
// bilan bir xil o'zgaruvchini (`year := 2026`) qayta e'lon qilishga yo'l qo'ymaydi, qisqa nomlar esa
// mavjud mijoz skriptlarini buzardi (AGENTS.md 19: sxema tili faqat o'sadi).
//
// Sonlar faqat decimal (AGENTS.md 1): float argument aniq xato bilan rad etiladi.

import (
	"fmt"
	"github.com/Debetuz/irmoqdev/metadata"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/d5/tengo/v2"
	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/formula"
)

// stdlibNames — global yordamchilar (langref va test shu ro'yxatdan foydalanadi).
var stdlibNames = []string{
	"is_filled", "to_num", "min_of", "max_of", "percent_of",
	"group_sum", "sort_by", "find_rows", "index_by", "value_table",
	"fmt_num", "fmt_date",
	"year_start", "year_end", "quarter_start", "quarter_end", "week_start", "week_end", "day_start", "day_end",
	"year_of", "month_of", "day_of", "weekday_of",
	"calc_formula", "amount_in_words",
	"text_distance", "text_similarity",
}

func stdlibFuncs() map[string]tengo.Object {
	fns := map[string]tengo.CallableFunc{
		"is_filled":       fnIsFilled,
		"to_num":          fnToNum,
		"min_of":          func(a ...tengo.Object) (tengo.Object, error) { return fnMinMax("min_of", -1, a) },
		"max_of":          func(a ...tengo.Object) (tengo.Object, error) { return fnMinMax("max_of", 1, a) },
		"percent_of":      fnPercentOf,
		"group_sum":       fnGroupSum,
		"sort_by":         fnSortBy,
		"find_rows":       fnFindRows,
		"index_by":        fnIndexBy,
		"value_table":     fnValueTable,
		"fmt_num":         fnFmtNum,
		"fmt_date":        fnFmtDate,
		"year_start":      dateFn("year_start", func(t time.Time) time.Time { return time.Date(t.Year(), 1, 1, 0, 0, 0, 0, time.UTC) }),
		"year_end":        dateFn("year_end", func(t time.Time) time.Time { return time.Date(t.Year(), 12, 31, 23, 59, 59, 0, time.UTC) }),
		"quarter_start":   dateFn("quarter_start", quarterStart),
		"quarter_end":     dateFn("quarter_end", func(t time.Time) time.Time { return quarterStart(t).AddDate(0, 3, 0).Add(-time.Second) }),
		"week_start":      dateFn("week_start", weekStart),
		"week_end":        dateFn("week_end", func(t time.Time) time.Time { return weekStart(t).AddDate(0, 0, 7).Add(-time.Second) }),
		"day_start":       dateFn("day_start", dayStart),
		"day_end":         dateFn("day_end", func(t time.Time) time.Time { return dayStart(t).AddDate(0, 0, 1).Add(-time.Second) }),
		"year_of":         datePart("year_of", func(t time.Time) int { return t.Year() }),
		"month_of":        datePart("month_of", func(t time.Time) int { return int(t.Month()) }),
		"day_of":          datePart("day_of", func(t time.Time) int { return t.Day() }),
		"weekday_of":      datePart("weekday_of", isoWeekday),
		"calc_formula":    fnCalcFormula,
		"amount_in_words": fnAmountInWords,
		"text_distance":   fnTextDistance,   // 2026-12-17, fuzzy.go
		"text_similarity": fnTextSimilarity, // 2026-12-17, fuzzy.go
	}
	out := make(map[string]tengo.Object, len(fns))
	for name, f := range fns {
		out[name] = &tengo.UserFunction{Name: name, Value: f}
		if !rowFuncs[name] {
			out[name] = guarded(out[name])
		}
	}
	return out
}

// rowFuncs - qatorlarni ögirmay, öz holida aylanadigan funksiyalar: ota havolasi bor daraxt ham mumkin (selfref.go).
var rowFuncs = map[string]bool{"is_filled": true, "group_sum": true, "sort_by": true, "find_rows": true, "index_by": true, "value_table": true, "calc_formula": true}

// addStdlib — yordamchilarni global qiladi va modullar xaritasini to'ldiradi: `irmoq` (yordamchilar,
// `decimal`, `reject`, `allocate`), Tengo'ning `text` va `enum` modullari, aniq `json` (sonlar Decimal).
// `math`, `os`, `rand`, `times` ochilmaydi: float, tashqi ta'sir va takrorlanmas natija.
func addStdlib(s *tengo.Script, mm *tengo.ModuleMap) {
	fns := stdlibFuncs()
	for name, f := range fns {
		_ = s.Add(name, f)
	}
	attrs := make(map[string]tengo.Object, len(fns)+3)
	for k, v := range fns {
		attrs[k] = v
	}
	attrs["decimal"] = guarded(NewDecimalConstructor())
	attrs["reject"] = guarded(newRejectFunction())
	attrs["allocate"] = guarded(NewAllocateFunction())
	mm.AddBuiltinModule("irmoq", attrs)
	addTengoModules(mm, "text", "enum")
	mm.AddBuiltinModule("json", guardedAttrs(jsonModule()))
	mm.AddBuiltinModule(safeModule, safeModuleAttrs)
}

// ---- umumiy o'giruvchilar ----

// iterElems — Array yoki ImmutableArray elementlari.
func iterElems(o tengo.Object, fn string) ([]tengo.Object, error) {
	switch a := o.(type) {
	case *tengo.Array:
		return a.Value, nil
	case *tengo.ImmutableArray:
		return a.Value, nil
	}
	return nil, fmt.Errorf("businesslogic: %s: massiv kutilgan edi, %s berildi", fn, o.TypeName())
}

// mapElems — Map yoki ImmutableMap qiymatlari (nil — map emas).
func mapElems(o tengo.Object) map[string]tengo.Object {
	switch m := o.(type) {
	case *tengo.Map:
		return m.Value
	case *tengo.ImmutableMap:
		return m.Value
	}
	return nil
}

func strArg(o tengo.Object, fn, what string) (string, error) {
	s, ok := o.(*tengo.String)
	if !ok {
		return "", fmt.Errorf("businesslogic: %s: %s matn bo'lishi kerak, %s berildi", fn, what, o.TypeName())
	}
	return s.Value, nil
}

func intArg(o tengo.Object, fn, what string) (int64, error) {
	i, ok := o.(*tengo.Int)
	if !ok {
		return 0, fmt.Errorf("businesslogic: %s: %s butun son bo'lishi kerak, %s berildi", fn, what, o.TypeName())
	}
	return i.Value, nil
}

// numOf — son qiymati: Decimal, Int yoki decimal matn; bo'sh (undefined, "") — nol, agar blankZero.
func numOf(o tengo.Object, fn string, blankZero bool) (decimal.Decimal, error) {
	switch t := o.(type) {
	case *tengo.Undefined:
		if blankZero {
			return decimal.Zero, nil
		}
		return decimal.Decimal{}, fmt.Errorf("businesslogic: %s: qiymat yo'q (undefined)", fn)
	case *tengo.String:
		v := strings.TrimSpace(t.Value)
		if v == "" && blankZero {
			return decimal.Zero, nil
		}
		if err := metadata.DecimalTextOK(v); err != nil {
			return decimal.Decimal{}, fmt.Errorf("businesslogic: %s: %w", fn, err)
		}
		d, err := decimal.NewFromString(v)
		if err != nil {
			return decimal.Decimal{}, fmt.Errorf("businesslogic: %s: %q son emas", fn, t.Value)
		}
		return d, nil
	}
	d, ok, err := decimalOperand(o)
	if err != nil {
		return decimal.Decimal{}, fmt.Errorf("businesslogic: %s: %w", fn, err)
	}
	if !ok {
		return decimal.Decimal{}, fmt.Errorf("businesslogic: %s: son kutilgan edi, %s berildi", fn, o.TypeName())
	}
	return d, nil
}

// asNumber — qiymat son sifatida o'qiladimi (Decimal, Int yoki son ko'rinishidagi matn).
func asNumber(o tengo.Object) (decimal.Decimal, bool) {
	switch t := o.(type) {
	case *Decimal:
		return t.Value, true
	case *tengo.Int:
		return decimal.NewFromInt(t.Value), true
	case *tengo.String:
		if metadata.DecimalTextOK(t.Value) != nil {
			return decimal.Decimal{}, false
		}
		d, err := decimal.NewFromString(strings.TrimSpace(t.Value))
		return d, err == nil
	}
	return decimal.Decimal{}, false
}

// keyString — guruhlash/indeks kaliti: son — kanonik (10.50 va 10.5 bir xil), qolgani — matn ko'rinishi.
func keyString(o tengo.Object) string {
	if o == nil {
		return "\x00u"
	}
	switch t := o.(type) {
	case *tengo.Undefined:
		return "\x00u"
	case *tengo.String:
		return "s:" + t.Value
	case *Decimal:
		return "n:" + t.Value.String()
	case *tengo.Int:
		return "n:" + decimal.NewFromInt(t.Value).String()
	case *tengo.Bool:
		if t.IsFalsy() {
			return "b:0"
		}
		return "b:1"
	}
	return "o:" + o.String()
}

// valuesEqual — find_rows uchun tenglik: ikkalasi ham son bo'lsa — son sifatida ("2.50" == decimal("2.5")).
func valuesEqual(a, b tengo.Object) bool {
	if da, ok := asNumber(a); ok {
		if db, ok := asNumber(b); ok {
			return da.Equal(db)
		}
	}
	if _, ok := a.(*tengo.Undefined); ok {
		_, ok2 := b.(*tengo.Undefined)
		return ok2
	}
	return sameValue(a, b, nil)
}

// compareValues — saralash: ikkalasi son — son sifatida, ikkalasi matn — leksik (RFC3339 sanalar to'g'ri
// tartiblanadi), undefined — eng boshida.
func compareValues(a, b tengo.Object) (int, error) {
	_, ua := a.(*tengo.Undefined)
	_, ub := b.(*tengo.Undefined)
	switch {
	case ua && ub:
		return 0, nil
	case ua:
		return -1, nil
	case ub:
		return 1, nil
	}
	if da, ok := asNumber(a); ok {
		if db, ok := asNumber(b); ok {
			return da.Cmp(db), nil
		}
	}
	sa, oka := a.(*tengo.String)
	sb, okb := b.(*tengo.String)
	if oka && okb {
		return strings.Compare(sa.Value, sb.Value), nil
	}
	ba, oka := a.(*tengo.Bool)
	bb, okb := b.(*tengo.Bool)
	if oka && okb {
		x, y := 0, 0
		if !ba.IsFalsy() {
			x = 1
		}
		if !bb.IsFalsy() {
			y = 1
		}
		return x - y, nil
	}
	return 0, fmt.Errorf("%s va %s qiymatlarini solishtirib bo'lmaydi", a.TypeName(), b.TypeName())
}

// ---- son va bo'sh qiymat ----

const zeroUUID = "00000000-0000-0000-0000-000000000000"

// fnIsFilled — 1C ЗначениеЗаполнено: undefined, bo'sh matn, nol UUID, 0, false, bo'sh massiv/map — to'ldirilmagan.
func fnIsFilled(args ...tengo.Object) (tengo.Object, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("businesslogic: is_filled(x) 1 ta argument talab qiladi, %d ta berildi", len(args))
	}
	filled := true
	switch t := args[0].(type) {
	case *tengo.Undefined:
		filled = false
	case *tengo.String:
		v := strings.TrimSpace(t.Value)
		filled = v != "" && v != zeroUUID
	case *tengo.Int:
		filled = t.Value != 0
	case *Decimal:
		filled = !t.Value.IsZero()
	case *tengo.Bool:
		filled = !t.IsFalsy()
	case *tengo.Array:
		filled = len(t.Value) > 0
	case *tengo.ImmutableArray:
		filled = len(t.Value) > 0
	case *tengo.Map:
		filled = len(t.Value) > 0
	case *tengo.ImmutableMap:
		filled = len(t.Value) > 0
	case *ValueTable:
		filled = len(t.rows) > 0
	}
	return nativeBool(filled), nil
}

// fnToNum — son: bo'sh qiymat (undefined, "") — nol; Decimal, Int, decimal matn; boshqa narsa — xato.
func fnToNum(args ...tengo.Object) (tengo.Object, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("businesslogic: to_num(x) 1 ta argument talab qiladi, %d ta berildi", len(args))
	}
	d, err := numOf(args[0], "to_num", true)
	if err != nil {
		return nil, err
	}
	return &Decimal{Value: d}, nil
}

// fnMinMax — min_of/max_of: bir nechta argument yoki bitta massiv. Hammasi son — Decimal;
// hammasi matn (masalan sanalar) — matn.
func fnMinMax(fn string, sign int, args []tengo.Object) (tengo.Object, error) {
	if len(args) == 1 {
		if el, err := iterElems(args[0], fn); err == nil {
			args = el
		}
	}
	if len(args) == 0 {
		return nil, fmt.Errorf("businesslogic: %s: kamida bitta qiymat kerak", fn)
	}
	best := args[0]
	for _, o := range args[1:] {
		c, err := compareValues(o, best)
		if err != nil {
			return nil, fmt.Errorf("businesslogic: %s: %w", fn, err)
		}
		if c*sign > 0 {
			best = o
		}
	}
	if d, ok := asNumber(best); ok {
		if _, isStr := best.(*tengo.String); !isStr || allNumeric(args) {
			return &Decimal{Value: d}, nil
		}
	}
	return best, nil
}

func allNumeric(args []tengo.Object) bool {
	for _, a := range args {
		if _, ok := asNumber(a); !ok {
			return false
		}
	}
	return true
}

// fnPercentOf — percent_of(asos, stavka[, xona]) = asos * stavka / 100 (aniq).
func fnPercentOf(args ...tengo.Object) (tengo.Object, error) {
	if len(args) < 2 || len(args) > 3 {
		return nil, fmt.Errorf("businesslogic: percent_of(asos, stavka[, xona]) 2 yoki 3 ta argument talab qiladi, %d ta berildi", len(args))
	}
	base, err := numOf(args[0], "percent_of", true)
	if err != nil {
		return nil, err
	}
	rate, err := numOf(args[1], "percent_of", true)
	if err != nil {
		return nil, err
	}
	v := base.Mul(rate).Div(decimal.NewFromInt(100))
	if len(args) == 3 {
		p, err := intArg(args[2], "percent_of", "xonalar soni")
		if err != nil {
			return nil, err
		}
		v = v.Round(int32(p))
	}
	return &Decimal{Value: v}, nil
}

// ---- jadvallar (1C ТаблицаЗначений o'rniga massiv va map) ----

func rowsArg(o tengo.Object, fn string) ([]map[string]tengo.Object, []tengo.Object, error) {
	el, err := iterElems(o, fn)
	if err != nil {
		return nil, nil, err
	}
	rows := make([]map[string]tengo.Object, len(el))
	for i, e := range el {
		m := mapElems(e)
		if m == nil {
			return nil, nil, fmt.Errorf("businesslogic: %s: %d-element map emas (%s)", fn, i+1, e.TypeName())
		}
		rows[i] = m
	}
	return rows, el, nil
}

func namesArg(o tengo.Object, fn, what string) ([]string, error) {
	if s, ok := o.(*tengo.String); ok {
		return []string{s.Value}, nil
	}
	el, err := iterElems(o, fn)
	if err != nil {
		return nil, fmt.Errorf("businesslogic: %s: %s matn yoki matnlar massivi bo'lishi kerak", fn, what)
	}
	out := make([]string, len(el))
	for i, e := range el {
		s, ok := e.(*tengo.String)
		if !ok {
			return nil, fmt.Errorf("businesslogic: %s: %s ichida matn bo'lmagan qiymat", fn, what)
		}
		out[i] = s.Value
	}
	return out, nil
}

func cell(row map[string]tengo.Object, name string) tengo.Object {
	if v, ok := row[name]; ok && v != nil {
		return v
	}
	return tengo.UndefinedValue
}

// fnGroupSum — group_sum(qatorlar, kalitlar, yig'indilar): 1C Свернуть. Natija — kalit ustunlari va
// yig'indi ustunlari (Decimal) bor qatorlar, kalit birinchi uchragan tartibda.
func fnGroupSum(args ...tengo.Object) (tengo.Object, error) {
	if len(args) != 3 {
		return nil, fmt.Errorf("businesslogic: group_sum(qatorlar, kalitlar, yig'indilar) 3 ta argument talab qiladi, %d ta berildi", len(args))
	}
	rows, _, err := rowsArg(args[0], "group_sum")
	if err != nil {
		return nil, err
	}
	keys, err := namesArg(args[1], "group_sum", "kalitlar")
	if err != nil {
		return nil, err
	}
	sums, err := namesArg(args[2], "group_sum", "yig'indilar")
	if err != nil {
		return nil, err
	}
	type group struct {
		keys map[string]tengo.Object
		sums []decimal.Decimal
	}
	var order []string
	groups := map[string]*group{}
	for i, r := range rows {
		parts := make([]string, len(keys))
		for k, name := range keys {
			v := cell(r, name)
			if err := noSelfRef("group_sum", v); err != nil {
				return nil, err
			}
			parts[k] = keyString(v)
		}
		gk := strings.Join(parts, "\x01")
		g, ok := groups[gk]
		if !ok {
			g = &group{keys: map[string]tengo.Object{}, sums: make([]decimal.Decimal, len(sums))}
			for _, name := range keys {
				g.keys[name] = cell(r, name)
			}
			groups[gk] = g
			order = append(order, gk)
		}
		for s, name := range sums {
			d, err := numOf(cell(r, name), "group_sum", true)
			if err != nil {
				return nil, fmt.Errorf("businesslogic: group_sum: %d-qator, %s: %w", i+1, name, err)
			}
			g.sums[s] = g.sums[s].Add(d)
		}
	}
	out := make([]tengo.Object, 0, len(order))
	for _, gk := range order {
		g := groups[gk]
		m := make(map[string]tengo.Object, len(keys)+len(sums))
		for k, v := range g.keys {
			m[k] = v
		}
		for s, name := range sums {
			m[name] = &Decimal{Value: g.sums[s]}
		}
		out = append(out, &tengo.Map{Value: m})
	}
	return &tengo.Array{Value: out}, nil
}

// fnSortBy — sort_by(qatorlar, ustun[, kamayish]): barqaror saralash, yangi massiv.
func fnSortBy(args ...tengo.Object) (tengo.Object, error) {
	if len(args) < 2 || len(args) > 3 {
		return nil, fmt.Errorf("businesslogic: sort_by(qatorlar, ustun[, kamayish]) 2 yoki 3 ta argument talab qiladi, %d ta berildi", len(args))
	}
	rows, el, err := rowsArg(args[0], "sort_by")
	if err != nil {
		return nil, err
	}
	cols, err := namesArg(args[1], "sort_by", "ustun")
	if err != nil {
		return nil, err
	}
	desc := len(args) == 3 && !args[2].IsFalsy()
	idx := make([]int, len(rows))
	for i := range idx {
		idx[i] = i
	}
	var cmpErr error
	sort.SliceStable(idx, func(a, b int) bool {
		for _, c := range cols {
			r, err := compareValues(cell(rows[idx[a]], c), cell(rows[idx[b]], c))
			if err != nil && cmpErr == nil {
				cmpErr = fmt.Errorf("businesslogic: sort_by: %s ustuni: %w", c, err)
			}
			if r != 0 {
				if desc {
					return r > 0
				}
				return r < 0
			}
		}
		return false
	})
	if cmpErr != nil {
		return nil, cmpErr
	}
	out := make([]tengo.Object, len(idx))
	for i, j := range idx {
		out[i] = el[j]
	}
	return &tengo.Array{Value: out}, nil
}

// fnFindRows — find_rows(qatorlar, {ustun: qiymat, ...}): barcha shartlar bajarilgan qatorlar.
func fnFindRows(args ...tengo.Object) (tengo.Object, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("businesslogic: find_rows(qatorlar, shart) 2 ta argument talab qiladi, %d ta berildi", len(args))
	}
	rows, el, err := rowsArg(args[0], "find_rows")
	if err != nil {
		return nil, err
	}
	filter := mapElems(args[1])
	if filter == nil {
		return nil, fmt.Errorf("businesslogic: find_rows: shart map bo'lishi kerak, %s berildi", args[1].TypeName())
	}
	out := []tengo.Object{}
	for i, r := range rows {
		ok := true
		for k, want := range filter {
			if !valuesEqual(cell(r, k), want) {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, el[i])
		}
	}
	return &tengo.Array{Value: out}, nil
}

// fnIndexBy — index_by(qatorlar, ustun): ustun qiymati -> qator (takrorda birinchisi qoladi).
// Kalit matni: son — kanonik ko'rinishda ("10.50" -> "10.5"), matn — o'zi.
func fnIndexBy(args ...tengo.Object) (tengo.Object, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("businesslogic: index_by(qatorlar, ustun) 2 ta argument talab qiladi, %d ta berildi", len(args))
	}
	rows, el, err := rowsArg(args[0], "index_by")
	if err != nil {
		return nil, err
	}
	col, err := strArg(args[1], "index_by", "ustun")
	if err != nil {
		return nil, err
	}
	out := map[string]tengo.Object{}
	for i, r := range rows {
		v := cell(r, col)
		var k string
		switch t := v.(type) {
		case *tengo.Undefined:
			continue
		case *tengo.String:
			k = t.Value
		case *Decimal:
			k = t.Value.String()
		case *tengo.Int:
			k = fmt.Sprint(t.Value)
		default:
			if err := noSelfRef("index_by", v); err != nil {
				return nil, err
			}
			k = v.String()
		}
		if _, dup := out[k]; !dup {
			out[k] = el[i]
		}
	}
	return &tengo.Map{Value: out}, nil
}

// ---- matn ko'rinishi ----

// fnFmtNum — fmt_num(son[, xona[, {group: " ", decimal: ","}]]): "1 234 567,50".
func fnFmtNum(args ...tengo.Object) (tengo.Object, error) {
	if len(args) < 1 || len(args) > 3 {
		return nil, fmt.Errorf("businesslogic: fmt_num(son[, xona[, sozlama]]) 1-3 ta argument talab qiladi, %d ta berildi", len(args))
	}
	d, err := numOf(args[0], "fmt_num", true)
	if err != nil {
		return nil, err
	}
	places := int32(-1)
	if len(args) >= 2 {
		if _, ok := args[1].(*tengo.Undefined); !ok {
			p, err := intArg(args[1], "fmt_num", "xonalar soni")
			if err != nil {
				return nil, err
			}
			if p < 0 || p > 30 {
				return nil, fmt.Errorf("businesslogic: fmt_num: xonalar soni 0..30 bo'lishi kerak")
			}
			places = int32(p)
		}
	}
	group, dec := " ", ","
	if len(args) == 3 {
		opts := mapElems(args[2])
		if opts == nil {
			return nil, fmt.Errorf("businesslogic: fmt_num: sozlama map bo'lishi kerak")
		}
		if v, ok := opts["group"].(*tengo.String); ok {
			group = v.Value
		}
		if v, ok := opts["decimal"].(*tengo.String); ok {
			dec = v.Value
		}
	}
	return &tengo.String{Value: formatNumber(d, places, group, dec)}, nil
}

func formatNumber(d decimal.Decimal, places int32, group, dec string) string {
	var s string
	if places >= 0 {
		s = d.StringFixed(places)
	} else {
		s = d.String()
	}
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	intPart, frac, hasFrac := strings.Cut(s, ".")
	var b strings.Builder
	for i, c := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteString(group)
		}
		b.WriteRune(c)
	}
	out := b.String()
	if hasFrac {
		out += dec + frac
	}
	if neg {
		out = "-" + out
	}
	return out
}

// fnFmtDate — fmt_date(sana[, namuna]): namuna tokenlari YYYY, YY, MM, DD, hh, mm, ss; standart "DD.MM.YYYY".
func fnFmtDate(args ...tengo.Object) (tengo.Object, error) {
	if len(args) < 1 || len(args) > 2 {
		return nil, fmt.Errorf("businesslogic: fmt_date(sana[, namuna]) 1 yoki 2 ta argument talab qiladi, %d ta berildi", len(args))
	}
	if _, ok := args[0].(*tengo.Undefined); ok {
		return &tengo.String{Value: ""}, nil
	}
	t, err := scriptTime(args[0], "fmt_date")
	if err != nil {
		return nil, err
	}
	pattern := "DD.MM.YYYY"
	if len(args) == 2 {
		if pattern, err = strArg(args[1], "fmt_date", "namuna"); err != nil {
			return nil, err
		}
	}
	tokens := []struct{ tok, val string }{
		{tok: "YYYY", val: fmt.Sprintf("%04d", t.Year())}, {tok: "YY", val: fmt.Sprintf("%02d", t.Year()%100)},
		{tok: "MM", val: fmt.Sprintf("%02d", int(t.Month()))}, {tok: "DD", val: fmt.Sprintf("%02d", t.Day())},
		{tok: "hh", val: fmt.Sprintf("%02d", t.Hour())}, {tok: "mm", val: fmt.Sprintf("%02d", t.Minute())}, {tok: "ss", val: fmt.Sprintf("%02d", t.Second())},
	}
	var b strings.Builder
	for i := 0; i < len(pattern); {
		matched := false
		for _, tk := range tokens {
			if strings.HasPrefix(pattern[i:], tk.tok) {
				b.WriteString(tk.val)
				i += len(tk.tok)
				matched = true
				break
			}
		}
		if !matched {
			b.WriteByte(pattern[i])
			i++
		}
	}
	return &tengo.String{Value: b.String()}, nil
}

// ---- sanalar ("devor soati": RFC3339, UTC, Z) ----

func scriptTime(o tengo.Object, fn string) (time.Time, error) {
	switch v := o.(type) {
	case *tengo.Time:
		return v.Value.UTC(), nil
	case *tengo.String:
		for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05", "2006-01-02"} {
			if t, err := time.Parse(layout, v.Value); err == nil {
				return t.UTC(), nil
			}
		}
		return time.Time{}, fmt.Errorf("businesslogic: %s: noto'g'ri sana %q (RFC3339 yoki YYYY-MM-DD kutilgan)", fn, v.Value)
	}
	return time.Time{}, fmt.Errorf("businesslogic: %s: sana matn bo'lishi kerak, %s berildi", fn, o.TypeName())
}

func dateFn(name string, f func(time.Time) time.Time) tengo.CallableFunc {
	return func(args ...tengo.Object) (tengo.Object, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("businesslogic: %s(sana) 1 ta argument talab qiladi, %d ta berildi", name, len(args))
		}
		t, err := scriptTime(args[0], name)
		if err != nil {
			return nil, err
		}
		return &tengo.String{Value: f(t).Format(time.RFC3339)}, nil
	}
}

func datePart(name string, f func(time.Time) int) tengo.CallableFunc {
	return func(args ...tengo.Object) (tengo.Object, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("businesslogic: %s(sana) 1 ta argument talab qiladi, %d ta berildi", name, len(args))
		}
		t, err := scriptTime(args[0], name)
		if err != nil {
			return nil, err
		}
		return &tengo.Int{Value: int64(f(t))}, nil
	}
}

func dayStart(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func quarterStart(t time.Time) time.Time {
	m := (int(t.Month())-1)/3*3 + 1
	return time.Date(t.Year(), time.Month(m), 1, 0, 0, 0, 0, time.UTC)
}

// weekStart — dushanba (ISO, 1C НачалоНедели kabi).
func weekStart(t time.Time) time.Time {
	return dayStart(t).AddDate(0, 0, 1-isoWeekday(t))
}

// isoWeekday — 1 dushanba ... 7 yakshanba (1C ДеньНедели).
func isoWeekday(t time.Time) int {
	w := int(t.Weekday())
	if w == 0 {
		return 7
	}
	return w
}

// ---- formula ----

var (
	formulaMu    sync.Mutex
	formulaCache = map[string]*formula.Expr{}
)

func parsedFormula(src string) (*formula.Expr, error) {
	formulaMu.Lock()
	defer formulaMu.Unlock()
	if e, ok := formulaCache[src]; ok {
		return e, nil
	}
	e, err := formula.Parse(src)
	if err != nil {
		return nil, err
	}
	if len(formulaCache) > 512 {
		formulaCache = map[string]*formula.Expr{}
	}
	formulaCache[src] = e
	return e, nil
}

type formulaEnv struct{ vars map[string]tengo.Object }

func (e formulaEnv) Value(name string) (decimal.Decimal, error) {
	v, ok := e.vars[name]
	if !ok {
		return decimal.Decimal{}, fmt.Errorf("o'zgaruvchi berilmagan: %s", name)
	}
	return numOf(v, "calc_formula", true)
}

func (e formulaEnv) Sum(section, column string) (decimal.Decimal, error) {
	v, ok := e.vars[section]
	if !ok {
		return decimal.Decimal{}, fmt.Errorf("o'zgaruvchi berilmagan: %s", section)
	}
	rows, _, err := rowsArg(v, "calc_formula")
	if err != nil {
		return decimal.Decimal{}, err
	}
	sum := decimal.Zero
	for _, r := range rows {
		d, err := numOf(cell(r, column), "calc_formula", true)
		if err != nil {
			return decimal.Decimal{}, err
		}
		sum = sum.Add(d)
	}
	return sum, nil
}

// fnCalcFormula — calc_formula(ifoda, {o'zgaruvchilar}): `formula:` tilidagi xavfsiz arifmetika (faqat
// + - * /, qavs, sum(qism.ustun), round, abs, min, max). Ma'lumotda (masalan ma'lumotnomada) saqlangan
// formula uchun: u na bazaga, na boshqa funksiyalarga yeta oladi (eval o'rniga).
func fnCalcFormula(args ...tengo.Object) (tengo.Object, error) {
	if len(args) < 1 || len(args) > 2 {
		return nil, fmt.Errorf("businesslogic: calc_formula(ifoda[, o'zgaruvchilar]) 1 yoki 2 ta argument talab qiladi, %d ta berildi", len(args))
	}
	src, err := strArg(args[0], "calc_formula", "ifoda")
	if err != nil {
		return nil, err
	}
	expr, err := parsedFormula(src)
	if err != nil {
		return nil, fmt.Errorf("businesslogic: calc_formula: %w", err)
	}
	env := formulaEnv{vars: map[string]tengo.Object{}}
	if len(args) == 2 {
		m := mapElems(args[1])
		if m == nil {
			return nil, fmt.Errorf("businesslogic: calc_formula: o'zgaruvchilar map bo'lishi kerak")
		}
		env.vars = m
	}
	v, err := expr.Eval(env)
	if err != nil {
		return nil, fmt.Errorf("businesslogic: calc_formula(%q): %w", src, err)
	}
	return &Decimal{Value: v}, nil
}
