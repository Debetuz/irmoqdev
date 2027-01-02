package storage

import (
	"fmt"
	"strconv"
	"strings"
)

// Neytral so'rov rejasi (2026-09-20, so'rov tili 2-bosqich): `query` paketi (Business Logic qatlami) so'rov matnini sxema bilan tekshirib,
// SHU daraxtga aylantiradi; PostgreSQL va SQLite backend'lari undan o'z SQL'ini yasaydi. Business Logic hech qachon SQL matni ko'rmaydi.
// Daraxt to'liq HAL QILINGAN: nomlar mantiqiy (jadval turi + nomi, ustun nomi), turlar aniq, havola bo'ylab o'tish oddiy LEFT JOIN
// bo'lib yoyilgan, parametrlar turi bilan.

// ValueKind — ifoda/ustun qiymatining storage darajasidagi turi (havola — UUID, enum — string).
type ValueKind int

const (
	ValNull ValueKind = iota // turi aniqlanmagan (NULL literal)
	ValString
	ValInt
	ValDecimal
	ValBool
	ValTimestamp
	ValUUID
	ValRows // faqat parametr: qatorlar jadvali (PlanRows), ustunlari - PlanParam.Rows
)

func (k ValueKind) String() string {
	switch k {
	case ValString:
		return "string"
	case ValInt:
		return "int"
	case ValDecimal:
		return "decimal"
	case ValBool:
		return "bool"
	case ValTimestamp:
		return "timestamp"
	case ValUUID:
		return "uuid"
	case ValRows:
		return "rows"
	}
	return "null"
}

// ColType — qiymat turi; decimal uchun Precision/Scale ANIQ (aniq arifmetika shu shkalaga tayanadi).
type ColType struct {
	Kind      ValueKind
	Precision int
	Scale     int
}

// MarshalJSON — tur JSON'da matn: "decimal(28,3)", "string", …
func (t ColType) MarshalJSON() ([]byte, error) { return []byte(strconv.Quote(t.String())), nil }

func (t ColType) String() string {
	if t.Kind == ValDecimal {
		return fmt.Sprintf("decimal(%d,%d)", t.Precision, t.Scale)
	}
	return t.Kind.String()
}

// PlanQuery — to'liq so'rov: UNION zanjiri + tartib/chegara.
type PlanQuery struct {
	Selects  []*PlanSelect
	UnionAll []bool // len == len(Selects)-1
	Columns  []PlanColumn
	OrderBy  []PlanOrder
	Limit    *int64
	Offset   *int64
	Params   []PlanParam // eng tashqi so'rovda: barcha parametrlar (ichki so'rovlarniki ham), tartibda
	// Totals — 1C "ИТОГИ": tekis natija ustida ierarxik jamlanma (SQL'ga TA'SIR QILMAYDI — natija olingandan keyin Go'da hisoblanadi,
	// query.BuildTotals). Faqat eng tashqi so'rovda.
	Totals *PlanTotals
	// WithParamTypes - eng taşqi sörovda: şu sörovning berilgan parametr turlari bilan qayta tekşirilgan rejasi (yangi reja; bu reja
	// özgarmaydi). Decimal parametr şkalasi QIYMATDAN olinadi (query.RunPlan): `i.price * &R` da R="1.12345" bölsa natija turi ham
	// kengayadi - aks holda natija jim yaxlitlanar edi (2026-12-27).
	WithParamTypes func(types map[string]ColType) (*PlanQuery, error) `json:"-"`
}

// PlanTotals — TOTALS bo'limi: agregatlar va jamlash darajalari (natija ustunlari indekslari bo'yicha).
type PlanTotals struct {
	Aggs []PlanTotalsAgg
	By   []PlanTotalsBy
}

// PlanTotalsAgg — bitta jamlanma ustuni: Func (SUM|COUNT|MIN|MAX|AVG) natija ustuni Column bo'yicha (Star — COUNT(*)).
type PlanTotalsAgg struct {
	Name     string
	Func     string
	Column   int
	Star     bool
	Distinct bool
	Type     ColType
}

// PlanTotalsBy — jamlash darajasi: Overall (umumiy) yoki natija ustuni Column.
type PlanTotalsBy struct {
	Overall bool
	Column  int
	Name    string
	// Hierarchy — ota elementlar zanjiri bo'yicha guruhlash (faqat ierarxik obyektga havola ustunida).
	Hierarchy bool
	Ref       string // Hierarchy bo'lsa: "ChartOfAccounts.X" yoki "Catalog.X"
	// Lookup — Hierarchy bo'lsa: "id, parent" juftliklarini o'qiydigan yordamchi so'rov (ota zanjirini qurish uchun).
	Lookup *PlanQuery `json:"-"`
}

// PlanColumn — natija ustuni.
type PlanColumn struct {
	Name string  `json:"name"`
	Type ColType `json:"type"`
	// Ref — havola ustuni bo'lsa nishon obyekt, "Catalog.Items" ko'rinishida
	// (2026-12-01: hisobot/konsol UI nomini ko'rsatishi uchun); aks holda bo'sh.
	Ref string `json:"ref,omitempty"`
}

// PlanParam — turi aniqlangan parametr (&Nom).
type PlanParam struct {
	Name string
	Type ColType
	// Ref — parametr havola ustuni bilan solishtirilgan bo'lsa nishon obyekt ("Catalog.Counterparties"; 2026-12-15:
	// hisobot formasida parametr ro'yxatdan tanlanadi). Turli obyektlarga havola bilan solishtirilsa — bo'sh.
	Ref string
	// Rows - Type.Kind == ValRows: jadval ustunlari (O101); qiymat - şu nomli kalitlari bor qatorlar röyxati.
	Rows []PlanColumn
}

// PlanOrder — ORDER BY elementi; ifoda natija ustuniga (PResultColumn) yoki oddiy ifodaga (bitta SELECT bo'lganda) tegishli.
type PlanOrder struct {
	Expr PlanExpr
	Desc bool
}

// PlanSelect — bitta SELECT.
type PlanSelect struct {
	Distinct bool
	Items    []PlanItem
	From     PlanSource
	Joins    []PlanJoin // aniq JOIN'lar, keyin yoyilgan havola JOIN'lari (LEFT)
	Where    PlanExpr
	GroupBy  []PlanExpr
	Having   PlanExpr
}

// PlanItem — tanlanadigan ustun.
type PlanItem struct {
	Name string
	Expr PlanExpr
	Ref  string // havola nishoni ("Catalog.Items"), qarang PlanColumn.Ref
}

// PlanJoinKind — birlashtirish turi.
type PlanJoinKind int

const (
	PlanInner PlanJoinKind = iota
	PlanLeft
	PlanRight
	PlanFull
)

// PlanJoin — JOIN … ON ….
type PlanJoin struct {
	Kind   PlanJoinKind
	Source PlanSource
	On     PlanExpr
}

// PlanSource — FROM/JOIN manbasi.
type PlanSource interface{ planSource() }

// PlanTable — sxema obyektining jadvali. Kind: "catalog", "document", "document_section", "register", "info_register",
// "ledger", "chart". document_section uchun Name — hujjat nomi, Section — tabel qismi nomi.
type PlanTable struct {
	Alias   string
	Kind    string
	Name    string
	Section string
	// Filter - manbaning özidagi qator çeklovi (RLS, query.RunScoped): ustunlar Alias bilan. Şart WHERE'ga emas, manbaning
	// içiga yoziladi - LEFT JOIN'da begona qator NULL böladi, asosiy qator yöqolmaydi.
	Filter PlanExpr
}

// PlanSubquery — `(so'rov) AS alias`.
type PlanSubquery struct {
	Alias string
	Query *PlanQuery
	// Dataset - jonli Dataset.X dan yoyilgan bölsa uning nomi; Filter - PlanTable.Filter bilan bir xil.
	Dataset string
	Filter  PlanExpr
}

// PlanVirtual — virtual jadval (so'rov tili 4-bosqich): registr qoldig'i/aylanmasi yoki ma'lumot registri "eng so'nggi qiymat" kesimi.
// Argumentlar (AsOf, From, To) — parametr (*PParam) yoki NULL literal yoki nil; SQL ularning QIYMATI bo'yicha yasaladi (oy kaliti va
// jamlanma tanlovi qiymatga bog'liq), shuning uchun sqlgen.Generate bajarilish paytida (parametr qiymatlari bilan) chaqiriladi.
// Cond — o'lchovlar bo'yicha shart (PColumn.Alias == CondAlias — taxallussiz yoziladi).
type PlanVirtual struct {
	Alias    string
	Kind     string // "register_balance" | "register_turnover" | "info_slice_last" | "ledger_balance" | "ledger_turnover"
	Register string
	AsOf     PlanExpr
	From, To PlanExpr
	// ExclusiveEnd - To va AsOf lahzasining özi kirmaydi (`<`, odatda `<=`): query.ExclusiveEnd.
	ExclusiveEnd bool
	Period       string // Turnover: "" yoki day|week|month|quarter|year (natijada "period" ustuni)
	Cond         PlanExpr
	CondAlias    string
	// Dims va Resources — registr tuzilishi (turlari bilan); Columns — virtual jadvalning natija ustunlari (tartib bilan).
	Dims, Resources []PlanColumn
	// Subconto — buxgalteriya virtual jadvalida guruhlanadigan subconto turlari (ustun nomi = tur nomi; turi UUID/havola).
	Subconto []PlanColumn
	Columns  []PlanColumn
}

// PlanRows - `&Rows(item Catalog.Items, qty decimal(15,3)) AS r`: qatorlari parametr qiymatida keladigan jadval (O101). Bazadagi
// obyekt emas: öqiş ruxsati ham, qator çeklovi ham unga tegişli emas.
type PlanRows struct {
	Alias   string
	Param   string
	Columns []PlanColumn
}

func (*PlanTable) planSource()    {}
func (*PlanSubquery) planSource() {}
func (*PlanVirtual) planSource()  {}
func (*PlanRows) planSource()     {}

// PlanExpr — ifoda; Type() — natija turi.
type PlanExpr interface {
	Type() ColType
	planExpr()
}

// PColumn — manba ustuni (alias + mantiqiy ustun nomi).
type PColumn struct {
	Alias  string
	Column string
	T      ColType
	// JSON — ustun bazada JSON (PostgreSQL JSONB, ПВХ xususiyatlari): SQL'da CAST(... AS TEXT).
	JSON bool
}

// PSubconto - provodkaning subconto JSON ustunidan (subconto_dt | subconto_ct) bitta tur qiymati (UUID). Sörov tilida yöq:
// faqat qator çeklovida (PlanTable.Filter) işlatiladi.
type PSubconto struct {
	Alias  string
	Column string
	Name   string
}

// PLiteral — literal; Text — manba matni (decimal ANIQ matn, satr — dekodlangan, bool — TRUE/FALSE).
type PLiteral struct {
	T    ColType
	Text string
}

// PParam — parametr.
type PParam struct {
	Name string
	T    ColType
}

// PCall — funksiya/agregat (Func — KATTA HARFDA, yopiq ro'yxatdan).
type PCall struct {
	Func     string
	Args     []PlanExpr
	Star     bool
	Distinct bool
	Agg      bool // oddiy (guruhlovchi) agregat; oyna funksiyasida false
	T        ColType
	// Over — oyna funksiyasi (0.30): `f(...) OVER (PARTITION BY ... ORDER BY ...)`. Freym standart
	// (ORDER BY bo'lsa — boshidan joriy qator va uning tengdoshlarigacha, bo'lmasa — butun bo'lak):
	// PostgreSQL va SQLite'da bir xil.
	Over *PWindow
}

// PWindow — OVER bandi.
type PWindow struct {
	Partition []PlanExpr
	Order     []PlanOrder
}

// PCast — CAST(x AS decimal(p,s)) (1C `ВЫРАЗИТЬ`, 2026-09-24): son turini ANIQ
// o'zgartirish. Backend dialekti aniq (PostgreSQL `::numeric(p,s)`, SQLite
// `irm_dec_cast`) — yaxlitlash ikkala yo'lda ham "yarmi nolдан uzoqqa".
type PCast struct {
	X PlanExpr
	T ColType
}

// PUnary — "-", "+", "NOT".
type PUnary struct {
	Op string
	X  PlanExpr
	T  ColType
}

// PBinary — OR, AND, =, <>, <, <=, >, >=, +, -, *, /, %. "+" satrlarda — birlashtirish (T.Kind == ValString).
type PBinary struct {
	Op   string
	L, R PlanExpr
	T    ColType
}

// PIsNull — IS [NOT] NULL.
type PIsNull struct {
	X   PlanExpr
	Not bool
}

// PIn — IN (ro'yxat) yoki IN (ichki so'rov).
type PIn struct {
	X    PlanExpr
	Not  bool
	List []PlanExpr
	Sub  *PlanQuery
}

// PBetween — BETWEEN.
type PBetween struct {
	X      PlanExpr
	Not    bool
	Lo, Hi PlanExpr
}

// PLike — LIKE.
type PLike struct {
	X       PlanExpr
	Not     bool
	Pattern PlanExpr
}

// PlanWhen — CASE tarmog'i.
type PlanWhen struct{ Cond, Then PlanExpr }

// PCase — CASE.
type PCase struct {
	Operand PlanExpr
	Whens   []PlanWhen
	Else    PlanExpr
	T       ColType
}

// PExists — EXISTS (ichki so'rov).
type PExists struct{ Sub *PlanQuery }

// PScalar — skalyar ichki so'rov (bitta ustun).
type PScalar struct {
	Sub *PlanQuery
	T   ColType
}

// PResultColumn — ORDER BY'da natija ustuniga murojaat (taxallus yoki tartib raqami).
type PResultColumn struct {
	Index int // 0 dan
	Name  string
	T     ColType
}

func (e *PColumn) Type() ColType       { return e.T }
func (e *PSubconto) Type() ColType     { return ColType{Kind: ValUUID} }
func (e *PLiteral) Type() ColType      { return e.T }
func (e *PParam) Type() ColType        { return e.T }
func (e *PCall) Type() ColType         { return e.T }
func (e *PCast) Type() ColType         { return e.T }
func (e *PUnary) Type() ColType        { return e.T }
func (e *PBinary) Type() ColType       { return e.T }
func (e *PIsNull) Type() ColType       { return ColType{Kind: ValBool} }
func (e *PIn) Type() ColType           { return ColType{Kind: ValBool} }
func (e *PBetween) Type() ColType      { return ColType{Kind: ValBool} }
func (e *PLike) Type() ColType         { return ColType{Kind: ValBool} }
func (e *PCase) Type() ColType         { return e.T }
func (e *PExists) Type() ColType       { return ColType{Kind: ValBool} }
func (e *PScalar) Type() ColType       { return e.T }
func (e *PResultColumn) Type() ColType { return e.T }

func (*PColumn) planExpr()       {}
func (*PSubconto) planExpr()     {}
func (*PLiteral) planExpr()      {}
func (*PParam) planExpr()        {}
func (*PCall) planExpr()         {}
func (*PCast) planExpr()         {}
func (*PUnary) planExpr()        {}
func (*PBinary) planExpr()       {}
func (*PIsNull) planExpr()       {}
func (*PIn) planExpr()           {}
func (*PBetween) planExpr()      {}
func (*PLike) planExpr()         {}
func (*PCase) planExpr()         {}
func (*PExists) planExpr()       {}
func (*PScalar) planExpr()       {}
func (*PResultColumn) planExpr() {}

// ---------------------------------------------------------------------------
// Dump — barqaror matn ko'rinishi (testlar va nosozlikni topish uchun; backend SQL'ini ifodalamaydi).
// ---------------------------------------------------------------------------

// Dump — rejaning qisqa, deterministik ko'rinishi.
func (q *PlanQuery) Dump() string {
	var b strings.Builder
	for i, s := range q.Selects {
		if i > 0 {
			if q.UnionAll[i-1] {
				b.WriteString(" UNION ALL ")
			} else {
				b.WriteString(" UNION ")
			}
		}
		b.WriteString(dumpSelect(s))
	}
	if len(q.OrderBy) > 0 {
		b.WriteString(" ORDER BY ")
		for i, o := range q.OrderBy {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(DumpExpr(o.Expr))
			if o.Desc {
				b.WriteString(" DESC")
			}
		}
	}
	if q.Limit != nil {
		fmt.Fprintf(&b, " LIMIT %d", *q.Limit)
	}
	if q.Offset != nil {
		fmt.Fprintf(&b, " OFFSET %d", *q.Offset)
	}
	return b.String()
}

func dumpSelect(s *PlanSelect) string {
	var b strings.Builder
	b.WriteString("SELECT ")
	if s.Distinct {
		b.WriteString("DISTINCT ")
	}
	for i, it := range s.Items {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(DumpExpr(it.Expr) + " AS " + it.Name)
	}
	b.WriteString(" FROM " + dumpSource(s.From))
	for _, j := range s.Joins {
		b.WriteString([]string{" INNER JOIN ", " LEFT JOIN ", " RIGHT JOIN ", " FULL JOIN "}[j.Kind])
		b.WriteString(dumpSource(j.Source) + " ON " + DumpExpr(j.On))
	}
	if s.Where != nil {
		b.WriteString(" WHERE " + DumpExpr(s.Where))
	}
	if len(s.GroupBy) > 0 {
		b.WriteString(" GROUP BY ")
		for i, e := range s.GroupBy {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(DumpExpr(e))
		}
	}
	if s.Having != nil {
		b.WriteString(" HAVING " + DumpExpr(s.Having))
	}
	return b.String()
}

func dumpSource(src PlanSource) string {
	switch x := src.(type) {
	case *PlanTable:
		n := x.Kind + ":" + x.Name
		if x.Section != "" {
			n += "." + x.Section
		}
		return n + " AS " + x.Alias + dumpFilter(x.Filter)
	case *PlanSubquery:
		return "(" + x.Query.Dump() + ") AS " + x.Alias + dumpFilter(x.Filter)
	case *PlanVirtual:
		var args []string
		for _, a := range []PlanExpr{x.AsOf, x.From, x.To} {
			if a != nil {
				args = append(args, DumpExpr(a))
			}
		}
		if x.Period != "" {
			args = append(args, x.Period)
		}
		if x.Cond != nil {
			args = append(args, "cond="+DumpExpr(x.Cond))
		}
		return "virtual:" + x.Kind + ":" + x.Register + "(" + strings.Join(args, ", ") + ") AS " + x.Alias
	case *PlanRows:
		cols := make([]string, len(x.Columns))
		for i, c := range x.Columns {
			cols[i] = c.Name + " " + c.Type.String()
		}
		return "rows:&" + x.Param + "(" + strings.Join(cols, ", ") + ") AS " + x.Alias
	}
	return "?"
}

func dumpFilter(e PlanExpr) string {
	if e == nil {
		return ""
	}
	return " FILTER " + DumpExpr(e)
}

// DumpExpr — ifodaning qisqa matni; turlar decimal shkalasini ko'rsatadi (aniqlik testlari uchun).
func DumpExpr(e PlanExpr) string {
	switch x := e.(type) {
	case *PColumn:
		return x.Alias + "." + x.Column
	case *PSubconto:
		return x.Alias + "." + x.Column + "[" + x.Name + "]"
	case *PLiteral:
		if x.T.Kind == ValString {
			return "'" + strings.ReplaceAll(x.Text, "'", "''") + "'"
		}
		return x.Text
	case *PParam:
		return "&" + x.Name + ":" + x.T.String()
	case *PCall:
		var b strings.Builder
		b.WriteString(x.Func + "(")
		switch {
		case x.Star:
			b.WriteString("*")
		default:
			if x.Distinct {
				b.WriteString("DISTINCT ")
			}
			for i, a := range x.Args {
				if i > 0 {
					b.WriteString(", ")
				}
				b.WriteString(DumpExpr(a))
			}
		}
		b.WriteString(")")
		if w := x.Over; w != nil {
			b.WriteString(" OVER(")
			for i, p := range w.Partition {
				if i > 0 {
					b.WriteString(", ")
				}
				b.WriteString(DumpExpr(p))
			}
			b.WriteString(" ORDER")
			for _, o := range w.Order {
				b.WriteString(" " + DumpExpr(o.Expr))
				if o.Desc {
					b.WriteString(" DESC")
				}
			}
			b.WriteString(")")
		}
		return b.String()
	case *PCast:
		return "CAST(" + DumpExpr(x.X) + " AS " + x.T.String() + ")"
	case *PUnary:
		if x.Op == "NOT" {
			return "(NOT " + DumpExpr(x.X) + ")"
		}
		return "(" + x.Op + DumpExpr(x.X) + ")"
	case *PBinary:
		return "(" + DumpExpr(x.L) + " " + x.Op + " " + DumpExpr(x.R) + ")"
	case *PIsNull:
		if x.Not {
			return "(" + DumpExpr(x.X) + " IS NOT NULL)"
		}
		return "(" + DumpExpr(x.X) + " IS NULL)"
	case *PIn:
		s := "(" + DumpExpr(x.X)
		if x.Not {
			s += " NOT"
		}
		s += " IN ("
		if x.Sub != nil {
			s += x.Sub.Dump()
		} else {
			for i, a := range x.List {
				if i > 0 {
					s += ", "
				}
				s += DumpExpr(a)
			}
		}
		return s + "))"
	case *PBetween:
		n := ""
		if x.Not {
			n = " NOT"
		}
		return "(" + DumpExpr(x.X) + n + " BETWEEN " + DumpExpr(x.Lo) + " AND " + DumpExpr(x.Hi) + ")"
	case *PLike:
		n := ""
		if x.Not {
			n = " NOT"
		}
		return "(" + DumpExpr(x.X) + n + " LIKE " + DumpExpr(x.Pattern) + ")"
	case *PCase:
		var b strings.Builder
		b.WriteString("CASE")
		if x.Operand != nil {
			b.WriteString(" " + DumpExpr(x.Operand))
		}
		for _, w := range x.Whens {
			b.WriteString(" WHEN " + DumpExpr(w.Cond) + " THEN " + DumpExpr(w.Then))
		}
		if x.Else != nil {
			b.WriteString(" ELSE " + DumpExpr(x.Else))
		}
		return b.String() + " END"
	case *PExists:
		return "EXISTS(" + x.Sub.Dump() + ")"
	case *PScalar:
		return "(" + x.Sub.Dump() + ")"
	case *PResultColumn:
		return fmt.Sprintf("#%d(%s)", x.Index, x.Name)
	}
	return "?"
}
