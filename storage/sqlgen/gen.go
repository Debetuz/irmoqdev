// Package sqlgen — neytral so'rov rejasidan (storage.PlanQuery) SQL yasaydigan UMUMIY generator (so'rov tili 3-bosqich, 2026-09-20).
//
// Generator faqat tuzilmani biladi (SELECT/JOIN/GROUP/UNION/ichki so'rov/ifodalar); backend'ga xos hamma narsa — Dialect'da:
// identifikator/parametr yozuvi, jadval nomlari, decimal va satr semantikasi. Ikkala backend BIR XIL natija berishi kerak
// (testlarda solishtiriladi): shuning uchun farq qiladigan joylar (decimal arifmetika, LIKE registri, saralash, NULL tartibi)
// dialect ichida aniq belgilangan.
//
// Xavfsizlik: SQL faqat reja tugunlaridan yasaladi (foydalanuvchi matni SQL'ga to'g'ridan-to'g'ri tushmaydi); satr literallari
// qo'shtirnoqlanadi, qiymatlar parametr (bind) bo'lib boradi.
package sqlgen

import (
	"fmt"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// Operand — yaratilgan SQL bo'lagi va uning turi (dialect turga qarab to'g'ri shakl tanlaydi).
type Operand struct {
	SQL string
	T   storage.ColType
	// Alias — natija ustuni taxalluslariga murojaat (ORDER BY): PostgreSQL'da bunday element ifoda bo'lmasligi shart (COLLATE qo'shib bo'lmaydi).
	Alias bool
}

// Dialect — backend'ga xos qismlar.
type Dialect interface {
	Table(t *storage.PlanTable) (string, error)
	// Param — i-parametr (0 dan) uchun joy belgisi (turi bilan).
	Param(i int, t storage.ColType) string
	Bool(v bool) string
	// Literal — o'zgarmas qiymat: string (dekodlangan matn), int/decimal (manba matni), turi bilan.
	Literal(text string, t storage.ColType) string
	Compare(op string, l, r Operand) string
	Arith(op string, l, r Operand, res storage.ColType) (string, error)
	Neg(x Operand, res storage.ColType) string
	Concat(l, r Operand) string
	// Agg — arg == nil bo'lsa COUNT(*).
	Agg(name string, distinct bool, arg *Operand, res storage.ColType) (string, error)
	Func(name string, args []Operand, res storage.ColType) (string, error)
	// Cast — son turini kengaytirish (int -> decimal, decimal shkalasini oshirish); boshqa turlar uchun chaqirilmaydi.
	Cast(x Operand, to storage.ColType) string
	Like(x, pattern Operand, not bool) string
	In(x Operand, list []Operand, not bool) string
	InSub(x Operand, sub string, not bool) string
	Order(x Operand, desc bool) string
	// Item — tanlanadigan element uchun yakuniy SQL (PostgreSQL'da satr saralash tartibi shu yerda o'rnatiladi).
	Item(x Operand) string
	Limit(limit, offset *int64) string

	// Virtual jadvallar uchun (virtual.go):
	// Totals — registrning oylik jamlanma jadvali; ok=false — jamlanma yo'q YOKI bu Engine'da yoqilmagan (eskirgan jadval ishlatilmaydi).
	Totals(register string) (table string, ok bool)
	// Precision — bazadagi vaqt aniqligi (PostgreSQL — mikrosekund; SQLite — nanosekund): oy kaliti shu aniqlikka yumaloqlangan qiymatdan olinadi.
	Precision() time.Duration
	// PeriodKey — davr kalitining SQL ifodasi (UTC) harakatlar jadvalining "period" ustuni bo'yicha.
	PeriodKey(level string) (string, error)
	// LedgerTotals — buxgalteriya registrining jamlanma jadvali (ltotals_*); ok=false — yo'q yoki bu Engine'da yoqilmagan.
	LedgerTotals(ledger string) (table string, ok bool)
	// SubcontoUUID — JSON subconto ustunidan berilgan tur qiymati (UUID turida; yo'q bo'lsa NULL). key — tekshirilgan identifikator.
	SubcontoUUID(col, key string) string

	// ToExact/FromExact — decimal ustida ANIQ (float'siz) YIG'INDI va OYNA funksiyasi uchun "ichki shakl"
	// (2026-09-26, davr bo'yicha qoldiq/aylanma). Sabab: SQLite'da decimal — matn va yig'indi maxsus agregat
	// (`irm_dec_sum_sN`) orqali hisoblanadi, u esa OYNA funksiyasi sifatida ishlamaydi (xInverse yo'q). Shuning
	// uchun bunday hisobda qiymat avval ichki shaklga o'tkaziladi (SQLite: kanonik matn -> shkalalangan butun
	// son; PostgreSQL: numeric o'zi), ustida ODDIY `SUM(...)` va `SUM(...) OVER (...)` ishlatiladi, natija esa
	// FromExact bilan qaytariladi. Bu — mavjud `storage/{postgres,sqlite}/period_turnover.go` generatorlaridagi
	// AYNAN shu usul (butun son arifmetikasi), faqat dialekt orqali umumlashtirilgan.
	ToExact(sql string, t storage.ColType) string
	FromExact(sql string, t storage.ColType) string
}

// Query — tayyor SQL. Params tartibi rejadagi (PlanQuery.Params) tartib: i-parametr <-> Dialect.Param(i). Extra — virtual jadvallar
// qo'shgan QO'SHIMCHA bind qiymatlari (oy kaliti, oy boshi, …): ular Params'dan KEYIN, shu tartibda beriladi.
type Query struct {
	SQL    string
	Params []storage.PlanParam
	Extra  []any
	// Used — SQL'da haqiqatan ishlatilgan asosiy parametrlar (Params indekslari, o'sish tartibida): bind qiymatlari SHU tartibda beriladi,
	// keyin Extra. Virtual jadval sana argumentlari SQL'ga qiymat sifatida (Extra) tushadi — ularning o'zi ishlatilmaydi.
	Used []int
}

// Ident — identifikatorni qo'shtirnoqlaydi; SQL'dagi barcha taxallus va ustun nomlari KICHIK HARFDA yoziladi (nomlar registrga
// sezgir emas; jadval ustunlari ham jismoniy kichik harfda). Natija ustunlari nomi rejadan olinadi (o'qish o'rin bo'yicha).
func Ident(s string) string { return `"` + strings.ReplaceAll(strings.ToLower(s), `"`, `""`) + `"` }

// QuoteString — SQL satr literali.
func QuoteString(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// Generate — rejadan SQL yasaydi. bound — parametr qiymatlari (pq.Params tartibida; BindArgs natijasi): virtual jadvallar SQL'i sana
// qiymatiga bog'liq (jamlanma tanlovi, oy kaliti), shuning uchun ular bo'lsa bound majburiy; oddiy so'rovlar uchun nil bo'lishi mumkin.
func Generate(pq *storage.PlanQuery, d Dialect, bound []any) (*Query, error) {
	newGen := func(nparams int, remap map[int]int) *gen {
		g := &gen{d: d, pidx: make(map[string]int, len(pq.Params)), bound: bound, nparams: nparams, used: map[int]bool{}, remap: remap}
		for i, p := range pq.Params {
			g.pidx[p.Name] = i
		}
		return g
	}
	g := newGen(len(pq.Params), nil)
	sql, err := g.query(pq)
	if err != nil {
		return nil, err
	}
	var used []int
	for i := range pq.Params {
		if g.used[i] {
			used = append(used, i)
		}
	}
	if len(used) == len(pq.Params) {
		return &Query{SQL: sql, Params: pq.Params, Extra: g.extra, Used: used}, nil
	}
	// Ba'zi parametrlar SQL'da yo'q (virtual jadval sanalari) — joy belgilarini ishlatilganlar bo'yicha qayta raqamlab, qayta yasaymiz
	// (ishlatilmagan joy belgisi PostgreSQL'da tur aniqlanmasligi xatosiga olib keladi).
	remap := make(map[int]int, len(used))
	for k, i := range used {
		remap[i] = k
	}
	g = newGen(len(used), remap)
	if sql, err = g.query(pq); err != nil {
		return nil, err
	}
	return &Query{SQL: sql, Params: pq.Params, Extra: g.extra, Used: used}, nil
}

type gen struct {
	d       Dialect
	pidx    map[string]int
	bound   []any
	nparams int
	extra   []any
	used    map[int]bool
	remap   map[int]int // nil — o'zgarishsiz raqamlash
	bare    string      // bo'sh bo'lmasa: shu taxallusdagi ustunlar taxallussiz yoziladi (virtual jadval sharti)
}

// arg — qo'shimcha bind qiymati; joy belgisi asosiy parametrlardan keyin raqamlanadi.
func (g *gen) arg(v any, t storage.ColType) string {
	g.extra = append(g.extra, v)
	return g.d.Param(g.nparams+len(g.extra)-1, t)
}

func (g *gen) query(pq *storage.PlanQuery) (string, error) {
	var b strings.Builder
	for i, s := range pq.Selects {
		if i > 0 {
			if pq.UnionAll[i-1] {
				b.WriteString(" UNION ALL ")
			} else {
				b.WriteString(" UNION ")
			}
		}
		sql, err := g.selectStmt(s, pq.Columns, len(pq.Selects) > 1)
		if err != nil {
			return "", err
		}
		b.WriteString(sql)
	}
	if len(pq.OrderBy) > 0 {
		b.WriteString(" ORDER BY ")
		for i, o := range pq.OrderBy {
			if i > 0 {
				b.WriteString(", ")
			}
			op, err := g.expr(o.Expr)
			if err != nil {
				return "", err
			}
			b.WriteString(g.d.Order(op, o.Desc))
		}
	}
	b.WriteString(g.d.Limit(pq.Limit, pq.Offset))
	return b.String(), nil
}

func (g *gen) selectStmt(s *storage.PlanSelect, unified []storage.PlanColumn, union bool) (string, error) {
	var b strings.Builder
	b.WriteString("SELECT ")
	if s.Distinct {
		b.WriteString("DISTINCT ")
	}
	for i, it := range s.Items {
		op, err := g.expr(it.Expr)
		if err != nil {
			return "", err
		}
		if union && i < len(unified) {
			op = g.coerce(op, unified[i].Type)
		}
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(g.d.Item(op) + " AS " + Ident(it.Name))
	}
	src, err := g.source(s.From)
	if err != nil {
		return "", err
	}
	b.WriteString(" FROM " + src)
	for _, j := range s.Joins {
		js, err := g.source(j.Source)
		if err != nil {
			return "", err
		}
		on, err := g.expr(j.On)
		if err != nil {
			return "", err
		}
		b.WriteString([]string{" INNER JOIN ", " LEFT JOIN ", " RIGHT JOIN ", " FULL JOIN "}[j.Kind] + js + " ON " + on.SQL)
	}
	if s.Where != nil {
		w, err := g.expr(s.Where)
		if err != nil {
			return "", err
		}
		b.WriteString(" WHERE " + w.SQL)
	}
	if len(s.GroupBy) > 0 {
		b.WriteString(" GROUP BY ")
		for i, e := range s.GroupBy {
			op, err := g.expr(e)
			if err != nil {
				return "", err
			}
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(op.SQL)
		}
	}
	if s.Having != nil {
		h, err := g.expr(s.Having)
		if err != nil {
			return "", err
		}
		b.WriteString(" HAVING " + h.SQL)
	}
	return b.String(), nil
}

func (g *gen) source(src storage.PlanSource) (string, error) {
	switch x := src.(type) {
	case *storage.PlanTable:
		t, err := g.d.Table(x)
		if err != nil {
			return "", err
		}
		return t + " AS " + Ident(x.Alias), nil
	case *storage.PlanSubquery:
		sub, err := g.query(x.Query)
		if err != nil {
			return "", err
		}
		return "(" + sub + ") AS " + Ident(x.Alias), nil
	case *storage.PlanVirtual:
		sub, err := g.virtual(x)
		if err != nil {
			return "", err
		}
		return "(" + sub + ") AS " + Ident(x.Alias), nil
	}
	return "", fmt.Errorf("sqlgen: noma'lum manba turi %T", src)
}

func isNumeric(k storage.ValueKind) bool { return k == storage.ValInt || k == storage.ValDecimal }

// coerce — son turini `to`ga kengaytiradi (aks holda o'zgarishsiz).
func (g *gen) coerce(op Operand, to storage.ColType) Operand {
	if op.T == to || !isNumeric(op.T.Kind) || !isNumeric(to.Kind) || to.Kind == storage.ValInt {
		return op
	}
	return Operand{SQL: g.d.Cast(op, to), T: to}
}

func (g *gen) exprs(es []storage.PlanExpr) ([]Operand, error) {
	out := make([]Operand, len(es))
	for i, e := range es {
		op, err := g.expr(e)
		if err != nil {
			return nil, err
		}
		out[i] = op
	}
	return out, nil
}

func (g *gen) expr(e storage.PlanExpr) (Operand, error) {
	switch x := e.(type) {
	case *storage.PColumn:
		col := Ident(x.Alias) + "." + Ident(x.Column)
		if g.bare != "" && x.Alias == g.bare {
			col = Ident(x.Column)
		}
		if x.JSON {
			col = "CAST(" + col + " AS TEXT)" // PostgreSQL JSONB -> matn (SQLite'da allaqachon matn)
		}
		return Operand{SQL: col, T: x.T}, nil
	case *storage.PResultColumn:
		return Operand{SQL: Ident(x.Name), T: x.T, Alias: true}, nil
	case *storage.PLiteral:
		switch x.T.Kind {
		case storage.ValBool:
			return Operand{SQL: g.d.Bool(strings.EqualFold(x.Text, "TRUE")), T: x.T}, nil
		case storage.ValNull:
			return Operand{SQL: "NULL", T: x.T}, nil
		}
		return Operand{SQL: g.d.Literal(x.Text, x.T), T: x.T}, nil
	case *storage.PParam:
		i, ok := g.pidx[x.Name]
		if !ok {
			return Operand{}, fmt.Errorf("sqlgen: &%s parametri rejada yo'q", x.Name)
		}
		g.used[i] = true
		if g.remap != nil {
			i = g.remap[i]
		}
		return Operand{SQL: g.d.Param(i, x.T), T: x.T}, nil

	case *storage.PUnary:
		v, err := g.expr(x.X)
		if err != nil {
			return Operand{}, err
		}
		switch x.Op {
		case "NOT":
			return Operand{SQL: "(NOT " + v.SQL + ")", T: x.T}, nil
		case "+":
			return v, nil
		}
		if x.T.Kind == storage.ValInt {
			return Operand{SQL: "(-" + v.SQL + ")", T: x.T}, nil
		}
		return Operand{SQL: g.d.Neg(v, x.T), T: x.T}, nil

	case *storage.PBinary:
		l, err := g.expr(x.L)
		if err != nil {
			return Operand{}, err
		}
		r, err := g.expr(x.R)
		if err != nil {
			return Operand{}, err
		}
		switch x.Op {
		case "OR", "AND":
			return Operand{SQL: "(" + l.SQL + " " + x.Op + " " + r.SQL + ")", T: x.T}, nil
		case "=", "<>", "<", "<=", ">", ">=":
			return Operand{SQL: g.d.Compare(x.Op, l, r), T: x.T}, nil
		}
		if x.T.Kind == storage.ValString {
			return Operand{SQL: g.d.Concat(l, r), T: x.T}, nil
		}
		sql, err := g.d.Arith(x.Op, l, r, x.T)
		if err != nil {
			return Operand{}, err
		}
		return Operand{SQL: sql, T: x.T}, nil

	case *storage.PIsNull:
		v, err := g.expr(x.X)
		if err != nil {
			return Operand{}, err
		}
		if x.Not {
			return Operand{SQL: "(" + v.SQL + " IS NOT NULL)", T: storage.ColType{Kind: storage.ValBool}}, nil
		}
		return Operand{SQL: "(" + v.SQL + " IS NULL)", T: storage.ColType{Kind: storage.ValBool}}, nil

	case *storage.PIn:
		v, err := g.expr(x.X)
		if err != nil {
			return Operand{}, err
		}
		bt := storage.ColType{Kind: storage.ValBool}
		if x.Sub != nil {
			sub, err := g.query(x.Sub)
			if err != nil {
				return Operand{}, err
			}
			return Operand{SQL: g.d.InSub(v, sub, x.Not), T: bt}, nil
		}
		list, err := g.exprs(x.List)
		if err != nil {
			return Operand{}, err
		}
		return Operand{SQL: g.d.In(v, list, x.Not), T: bt}, nil

	case *storage.PBetween:
		ops, err := g.exprs([]storage.PlanExpr{x.X, x.Lo, x.Hi})
		if err != nil {
			return Operand{}, err
		}
		s := "(" + g.d.Compare(">=", ops[0], ops[1]) + " AND " + g.d.Compare("<=", ops[0], ops[2]) + ")"
		if x.Not {
			s = "(NOT " + s + ")"
		}
		return Operand{SQL: s, T: storage.ColType{Kind: storage.ValBool}}, nil

	case *storage.PLike:
		ops, err := g.exprs([]storage.PlanExpr{x.X, x.Pattern})
		if err != nil {
			return Operand{}, err
		}
		return Operand{SQL: g.d.Like(ops[0], ops[1], x.Not), T: storage.ColType{Kind: storage.ValBool}}, nil

	case *storage.PCase:
		var b strings.Builder
		b.WriteString("CASE")
		var operand Operand
		if x.Operand != nil {
			var err error
			if operand, err = g.expr(x.Operand); err != nil {
				return Operand{}, err
			}
		}
		for _, w := range x.Whens {
			c, err := g.expr(w.Cond)
			if err != nil {
				return Operand{}, err
			}
			th, err := g.expr(w.Then)
			if err != nil {
				return Operand{}, err
			}
			th = g.coerce(th, x.T)
			cond := c.SQL
			if x.Operand != nil {
				cond = g.d.Compare("=", operand, c) // oddiy CASE — qidiruv shakliga (decimal solishtirish dialect'da)
			}
			b.WriteString(" WHEN " + cond + " THEN " + th.SQL)
		}
		if x.Else != nil {
			el, err := g.expr(x.Else)
			if err != nil {
				return Operand{}, err
			}
			b.WriteString(" ELSE " + g.coerce(el, x.T).SQL)
		}
		b.WriteString(" END")
		return Operand{SQL: b.String(), T: x.T}, nil

	case *storage.PExists:
		sub, err := g.query(x.Sub)
		if err != nil {
			return Operand{}, err
		}
		return Operand{SQL: "EXISTS (" + sub + ")", T: storage.ColType{Kind: storage.ValBool}}, nil

	case *storage.PScalar:
		sub, err := g.query(x.Sub)
		if err != nil {
			return Operand{}, err
		}
		return Operand{SQL: "(" + sub + ")", T: x.T}, nil

	case *storage.PCall:
		return g.call(x)
	case *storage.PCast:
		op, err := g.expr(x.X)
		if err != nil {
			return Operand{}, err
		}
		return Operand{SQL: g.d.Cast(op, x.T), T: x.T}, nil
	}
	return Operand{}, fmt.Errorf("sqlgen: qo'llab-quvvatlanmaydigan ifoda %T", e)
}

// window — oyna funksiyasi (0.30). Decimal yig'indi/MIN/MAX ToExact/FromExact orqali (SQLite'da maxsus agregat
// oyna sifatida ishlamaydi; butun son arifmetikasi aniq, to'lib ketsa XATO), AVG = SUM / NULLIF(COUNT, 0) —
// bo'lish dialektning odatdagi `/` qoidasi bilan (ikkala backend'da bir xil yaxlitlash).
func (g *gen) window(c *storage.PCall) (Operand, error) {
	var ob strings.Builder
	ob.WriteString(" OVER (")
	if len(c.Over.Partition) > 0 {
		ob.WriteString("PARTITION BY ")
		for i, p := range c.Over.Partition {
			op, err := g.expr(p)
			if err != nil {
				return Operand{}, err
			}
			if op.T.Kind == storage.ValDecimal {
				op = Operand{SQL: g.d.Cast(op, op.T), T: op.T} // kanonik shakl: "10.5" va "10.50" bitta bo'lak
			}
			if i > 0 {
				ob.WriteString(", ")
			}
			ob.WriteString(op.SQL)
		}
	}
	if len(c.Over.Order) > 0 {
		if len(c.Over.Partition) > 0 {
			ob.WriteString(" ")
		}
		ob.WriteString("ORDER BY ")
		for i, o := range c.Over.Order {
			op, err := g.expr(o.Expr)
			if err != nil {
				return Operand{}, err
			}
			if i > 0 {
				ob.WriteString(", ")
			}
			ob.WriteString(g.d.Order(op, o.Desc))
		}
	}
	ob.WriteString(")")
	over := ob.String()

	exact := func(arg Operand) string { // decimal -> ichki shakl (kanonik shkala kafolati bilan)
		return g.d.ToExact(g.d.Cast(arg, arg.T), arg.T)
	}
	switch c.Func {
	case "ROW_NUMBER", "RANK", "DENSE_RANK":
		return Operand{SQL: c.Func + "()" + over, T: c.T}, nil
	case "COUNT":
		if c.Star {
			return Operand{SQL: "COUNT(*)" + over, T: c.T}, nil
		}
		arg, err := g.expr(c.Args[0])
		if err != nil {
			return Operand{}, err
		}
		return Operand{SQL: "COUNT(" + arg.SQL + ")" + over, T: c.T}, nil
	case "SUM", "MIN", "MAX":
		arg, err := g.expr(c.Args[0])
		if err != nil {
			return Operand{}, err
		}
		if arg.T.Kind == storage.ValDecimal {
			return Operand{SQL: g.d.FromExact(c.Func+"("+exact(arg)+")"+over, arg.T), T: c.T}, nil
		}
		return Operand{SQL: c.Func + "(" + arg.SQL + ")" + over, T: c.T}, nil
	case "AVG":
		arg, err := g.expr(c.Args[0])
		if err != nil {
			return Operand{}, err
		}
		sum := Operand{SQL: "SUM(" + arg.SQL + ")" + over, T: arg.T}
		if arg.T.Kind == storage.ValDecimal {
			sum.SQL = g.d.FromExact("SUM("+exact(arg)+")"+over, arg.T)
		}
		cnt := Operand{SQL: "NULLIF(COUNT(" + arg.SQL + ")" + over + ", 0)", T: storage.ColType{Kind: storage.ValInt}}
		sql, err := g.d.Arith("/", sum, cnt, c.T)
		return Operand{SQL: sql, T: c.T}, err
	case "LAG", "LEAD":
		args, err := g.exprs(c.Args)
		if err != nil {
			return Operand{}, err
		}
		parts := []string{g.coerce(args[0], c.T).SQL}
		if len(args) >= 2 {
			parts = append(parts, args[1].SQL)
		}
		if len(args) == 3 {
			parts = append(parts, g.coerce(args[2], c.T).SQL)
		}
		return Operand{SQL: c.Func + "(" + strings.Join(parts, ", ") + ")" + over, T: c.T}, nil
	}
	return Operand{}, fmt.Errorf("sqlgen: %s oyna funksiyasi sifatida qo'llab-quvvatlanmaydi", c.Func)
}

func (g *gen) call(c *storage.PCall) (Operand, error) {
	if c.Over != nil {
		return g.window(c)
	}
	if c.Agg {
		if c.Star {
			sql, err := g.d.Agg("COUNT", false, nil, c.T)
			return Operand{SQL: sql, T: c.T}, err
		}
		arg, err := g.expr(c.Args[0])
		if err != nil {
			return Operand{}, err
		}
		sql, err := g.d.Agg(c.Func, c.Distinct, &arg, c.T)
		return Operand{SQL: sql, T: c.T}, err
	}
	args, err := g.exprs(c.Args)
	if err != nil {
		return Operand{}, err
	}
	if c.Func == "COALESCE" {
		for i := range args {
			args[i] = g.coerce(args[i], c.T)
		}
	}
	sql, err := g.d.Func(c.Func, args, c.T)
	return Operand{SQL: sql, T: c.T}, err
}
