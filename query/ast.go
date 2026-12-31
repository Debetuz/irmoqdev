package query

// AST — so'rov tilining sintaktik daraxti (sxemaga bog'lanmagan; nomlar hali hal qilinmagan).
// Resolver (2-bosqich) buni sxema bilan tekshirib, storage'ga neytral daraxt beradi.

type node struct{ P Pos }

// Position — tugunning manba matnidagi joyi.
func (n node) Position() Pos { return n.P }

// Query — to'liq so'rov: UNION zanjiri + tartib/chegara + (eng tashqi so'rovda) TOTALS.
type Query struct {
	node
	Selects  []*Select
	UnionAll []bool // len == len(Selects)-1; true — UNION ALL, false — UNION (takrorlar olib tashlanadi)
	OrderBy  []OrderItem
	Limit    *int64
	Offset   *int64
	Totals   *Totals
}

// OrderItem — ORDER BY elementi.
type OrderItem struct {
	Expr Expr
	Desc bool
}

// Select — bitta SELECT (tartib/chegarasiz — ular Query'da).
type Select struct {
	node
	Distinct bool
	Items    []SelectItem
	From     Source
	Joins    []Join
	Where    Expr
	GroupBy  []Expr
	Having   Expr
}

// SelectItem — tanlanadigan element: `*`, `t.*` yoki ifoda [AS taxallus].
type SelectItem struct {
	node
	Star      bool
	Qualifier string // `t.*` uchun "t" (nuqtali yo'l bo'lsa "a.b"); `*` uchun bo'sh
	Expr      Expr
	Alias     string
}

// JoinKind — birlashtirish turi.
type JoinKind int

const (
	JoinInner JoinKind = iota
	JoinLeft
	JoinRight
	JoinFull
)

// Join — JOIN … ON ….
type Join struct {
	node
	Kind   JoinKind
	Source Source
	On     Expr
}

// Source — FROM/JOIN manbasi.
type Source interface {
	Position() Pos
	sourceNode()
}

// TableSource — jadval yoki virtual jadval: `Catalog.Items`, `Register.Stock.Balance(&AsOf)`.
type TableSource struct {
	node
	Path    []string
	Args    []Expr
	HasArgs bool // `()` bo'sh qavs ham HasArgs = true (virtual jadval, argumentsiz)
	Alias   string
}

// SubquerySource — `(SELECT …) AS t`.
type SubquerySource struct {
	node
	Query *Query
	Alias string
}

// RowsSource - `&Rows(item Catalog.Items, qty decimal(15,3)) AS r`: qatorlari parametr bilan beriladigan jadval (O101).
type RowsSource struct {
	node
	Param string
	Cols  []RowsCol
	Alias string // yozilmagan bölsa - parametr nomi
}

// RowsCol - jadval ustuni: nomi va turi. Type - bitta söz (kiçik harfda: "int", "decimal") yoki obyekt yöli (Catalog.Items).
type RowsCol struct {
	node
	Name    string
	Type    []string
	P, S    int
	HasPrec bool
}

func (*TableSource) sourceNode()    {}
func (*SubquerySource) sourceNode() {}
func (*RowsSource) sourceNode()     {}

// Totals — 1C `ИТОГИ`: tekis natija ustida ierarxik jamlanma (Go'da hisoblanadi).
type Totals struct {
	node
	Aggs []SelectItem
	By   []TotalsBy
}

// TotalsBy — jamlash darajasi: OVERALL (umumiy) yoki ifoda (odatda ustun).
type TotalsBy struct {
	Overall bool
	Expr    Expr
	// Hierarchy — `BY ustun HIERARCHY` (1C "ИЕРАРХИЯ"): havola ustuni bo'yicha guruh qatorlari ota elementlar (hisob guruhi,
	// ma'lumotnoma guruhi) zanjiri bilan quriladi.
	Hierarchy bool
}

// Expr — ifoda tuguni.
type Expr interface {
	Position() Pos
	exprNode()
}

// LitKind — literal turi.
type LitKind int

const (
	LitInt LitKind = iota
	LitDecimal
	LitString
	LitBool
	LitNull
)

// Literal — qiymat matn ko'rinishida saqlanadi (decimal — ANIQ matn, float emas). LitBool uchun "TRUE"/"FALSE".
type Literal struct {
	node
	Kind LitKind
	Text string
}

// Param — `&Nom`.
type Param struct {
	node
	Name string
}

// Path — ustun yoki havola bo'ylab yo'l: `x`, `t.x`, `i.unit.title`.
type Path struct {
	node
	Parts []string
}

// Call — funksiya/agregat chaqiruvi: `SUM(x)`, `COUNT(*)`, `COUNT(DISTINCT x)`.
type Call struct {
	node
	Name     string
	Args     []Expr
	Star     bool
	Distinct bool
	Over     *Window // `f(...) OVER (...)` - oyna funksiyasi (0.30); nil - oddiy chaqiruv
}

// Window — `OVER (PARTITION BY ... ORDER BY ...)`. OVER va PARTITION zaxiralangan
// so'z EMAS (kontekstda taniladi): sxemadagi `over` / `partition` nomlari buzilmaydi.
type Window struct {
	Partition []Expr
	OrderBy   []OrderItem
}

// Cast — `CAST(x AS decimal(p,s))` (1C `ВЫРАЗИТЬ`): son turini ANIQ o'zgartirish
// (shkalani oshirish yoki yaxlitlash). Hozircha FAQAT decimal nishon turi.
type Cast struct {
	node
	X       Expr
	Type    string // "decimal"
	P, S    int
	HasPrec bool // decimal(p,s) berilganmi
}

// Unary — `-x`, `+x`, `NOT x` (Op: "-", "+", "NOT").
type Unary struct {
	node
	Op string
	X  Expr
}

// Binary — ikki operandli amal. Op: OR, AND, =, <>, <, <=, >, >=, +, -, *, /, %.
type Binary struct {
	node
	Op   string
	L, R Expr
}

// IsNull — `x IS [NOT] NULL`.
type IsNull struct {
	node
	X   Expr
	Not bool
}

// In — `x [NOT] IN (ro'yxat)` yoki `x [NOT] IN (so'rov)`.
type In struct {
	node
	X    Expr
	Not  bool
	List []Expr
	Sub  *Query
}

// Between — `x [NOT] BETWEEN lo AND hi`.
type Between struct {
	node
	X      Expr
	Not    bool
	Lo, Hi Expr
}

// Like — `x [NOT] LIKE pattern`.
type Like struct {
	node
	X       Expr
	Not     bool
	Pattern Expr
}

// When — CASE tarmog'i.
type When struct{ Cond, Then Expr }

// Case — `CASE [operand] WHEN … THEN … [ELSE …] END`.
type Case struct {
	node
	Operand Expr // nil — qidiruv shakli (WHEN shart)
	Whens   []When
	Else    Expr
}

// Exists — `EXISTS (so'rov)`.
type Exists struct {
	node
	Sub *Query
}

// Subquery — skalyar ichki so'rov `(SELECT …)`.
type Subquery struct {
	node
	Sub *Query
}

func (*Literal) exprNode()  {}
func (*Param) exprNode()    {}
func (*Path) exprNode()     {}
func (*Call) exprNode()     {}
func (*Cast) exprNode()     {}
func (*Unary) exprNode()    {}
func (*Binary) exprNode()   {}
func (*IsNull) exprNode()   {}
func (*In) exprNode()       {}
func (*Between) exprNode()  {}
func (*Like) exprNode()     {}
func (*Case) exprNode()     {}
func (*Exists) exprNode()   {}
func (*Subquery) exprNode() {}
