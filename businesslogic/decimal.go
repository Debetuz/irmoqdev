package businesslogic

import (
	"fmt"
	"github.com/Debetuz/irmoqdev/metadata"

	"github.com/d5/tengo/v2"
	"github.com/d5/tengo/v2/token"
	"github.com/shopspring/decimal"
)

// Decimal — Go'dagi decimal.Decimal'ni Tengo skriptiga TABIIY operatorlar
// (+, -, *, /, <, >, <=, >=, ==, !=) bilan ochadigan "ko'prik" (bridge) tur.
//
// TARIX (2026-09-05, IKKINCHI qaror): birinchi versiyada decimal amallar
// `decimal.add(a, b)` uslubidagi qo'pol funksiya chaqiruvlari edi. Foydalanuvchi
// bilan qayta muhokamadan keyin — skript matni yanada TABIIY o'qilishi uchun —
// bular Tengo'ning "runtime-defined types" mexanizmi (docs/objects.md,
// tengo.Object interfeysi: BinaryOp/Equals/IndexGet) orqali TABIIY operatorlarga
// almashtirildi. Bu Decimal turi ATAYLAB shu BITTA faylda joylashgan — u
// muqarrar ravishda Tengo'ga bog'liq (chunki tengo.Object'ni implement qilishi
// SHART), lekin `movement.go`dagi "core" validatsiya mantig'i bu turni FAQAT
// oddiy qiymat sifatida (`.Value decimal.Decimal`) ishlatadi, Tengo'ning o'zini
// (UserFunction, Script, VM) bilishga hojat qolmaydi — qarang: doc.go,
// "Decoupled Engine" bo'limi.
type Decimal struct {
	tengo.ObjectImpl
	Value decimal.Decimal
}

func (d *Decimal) TypeName() string { return "decimal" }
func (d *Decimal) String() string   { return d.Value.String() }
func (d *Decimal) IsFalsy() bool    { return d.Value.IsZero() }
func (d *Decimal) Copy() tengo.Object {
	return &Decimal{Value: d.Value}
}

// Equals — Decimal'ni boshqa Decimal, Int yoki decimal-matn String bilan
// solishtiradi. Mos kelmaydigan tur (masalan bool, array) — shunchaki TENG
// EMAS deb hisoblanadi (xato emas — Tengo'ning `==` semantikasiga mos:
// turlicha turlar hech qachon xato bermaydi, faqat false qaytaradi).
func (d *Decimal) Equals(other tengo.Object) bool {
	r, ok, err := decimalOperand(other)
	if err != nil || !ok {
		return false
	}
	return d.Value.Equal(r)
}

// BinaryOp — +, -, *, /, <, >, <=, >= operatorlarini amalga oshiradi.
//
// MUHIM, TENGO VM CHEKLOVI (standart Tengo, forklanmagan): VM binar operatorni
// DOIM CHAP operandning BinaryOp metodi orqali hal qiladi (vm.go, OpBinaryOp:
// `left.BinaryOp(tok, right)`), o'ng operandning turi cheklovlar QO'YMAYDI.
// Demak:
//   - `qty * 2` ISHLAYDI (Decimal.BinaryOp chaqiriladi, 2-Int operand sifatida
//     qabul qilinadi).
//   - `2 * qty` ISHLAMAYDI (Int.BinaryOp chaqiriladi, u Decimal turini
//     tanimaydi va "invalid operation" xatosi beradi).
//
// QOIDA: skriptlarda decimal ifodada decimal qiymat DOIM CHAPDA turishi kerak.
// Bu — Tengo'ning o'ZI o'rnatgan, chetlab o'tib bo'lmaydigan cheklov (Tengo
// manba kodini forklamasdan tuzatib bo'lmaydi), shuning uchun bu yerda ATAYLAB
// hujjatlashtirilgan, jim qoldirilmagan.
//
// Unar minus (`-x`) HAM qo'llab-quvvatlanmaydi — sababi xuddi shunday VM
// cheklovi: OpMinus vm.go'da FAQAT *Int/*Float uchun qotirilgan, hech qanday
// custom tur uchun BinaryOp'ga murojaat qilinmaydi. Shuning uchun manfiylash
// METOD sifatida beriladi: `x.neg()` (qarang: IndexGet pastda).
func (d *Decimal) BinaryOp(op token.Token, rhs tengo.Object) (tengo.Object, error) {
	r, ok, err := decimalOperand(rhs)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, tengo.ErrInvalidOperator
	}
	switch op {
	case token.Add:
		return &Decimal{Value: d.Value.Add(r)}, nil
	case token.Sub:
		return &Decimal{Value: d.Value.Sub(r)}, nil
	case token.Mul:
		return &Decimal{Value: d.Value.Mul(r)}, nil
	case token.Quo:
		if r.IsZero() {
			return nil, fmt.Errorf("businesslogic: decimal: nolga bo'lish (%s / %s)", d.Value.String(), r.String())
		}
		return &Decimal{Value: d.Value.Div(r)}, nil
	case token.Less:
		return nativeBool(d.Value.LessThan(r)), nil
	case token.Greater:
		return nativeBool(d.Value.GreaterThan(r)), nil
	case token.LessEq:
		return nativeBool(d.Value.LessThanOrEqual(r)), nil
	case token.GreaterEq:
		return nativeBool(d.Value.GreaterThanOrEqual(r)), nil
	default:
		return nil, tengo.ErrInvalidOperator
	}
}

// IndexGet — operator bilan ifodalab bo'lmaydigan amallarni METOD sifatida
// beradi (Tengo'ning "runtime-defined types" konvensiyasi, docs/objects.md):
//
//	x.neg()      — ishorani teskarisiga o'zgartirish (unar minus o'rniga —
//	               yuqoridagi BinaryOp izohiga qarang, sababi VM cheklovi).
//	x.round(n)   — n xonagacha yaxlitlash.
//	x.is_zero()  — nolga tengmi.
//	x.cmp(y)     — uch holatli solishtirish: -1 / 0 / 1.
//	x.abs(), x.sign(), x.floor(), x.ceil(), x.pow(...), x.sqrt(xona), x.ln(xona), x.exp(xona) — decimal_math.go.
func (d *Decimal) IndexGet(index tengo.Object) (tengo.Object, error) {
	key, ok := index.(*tengo.String)
	if !ok {
		return nil, tengo.ErrInvalidIndexType
	}
	switch key.Value {
	case "neg":
		return &tengo.UserFunction{Name: "neg", Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 0 {
				return nil, fmt.Errorf("businesslogic: decimal.neg() argument qabul qilmaydi, %d ta berildi", len(args))
			}
			return &Decimal{Value: d.Value.Neg()}, nil
		}}, nil
	case "round":
		return &tengo.UserFunction{Name: "round", Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("businesslogic: decimal.round(joylar_soni) 1 ta argument talab qiladi, %d ta berildi", len(args))
			}
			places, ok := args[0].(*tengo.Int)
			if !ok {
				return nil, fmt.Errorf("businesslogic: decimal.round: argument butun son bo'lishi kerak, %s berildi", args[0].TypeName())
			}
			return &Decimal{Value: d.Value.Round(int32(places.Value))}, nil
		}}, nil
	case "is_zero":
		return &tengo.UserFunction{Name: "is_zero", Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 0 {
				return nil, fmt.Errorf("businesslogic: decimal.is_zero() argument qabul qilmaydi, %d ta berildi", len(args))
			}
			return nativeBool(d.Value.IsZero()), nil
		}}, nil
	case "cmp":
		return &tengo.UserFunction{Name: "cmp", Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("businesslogic: decimal.cmp(b) 1 ta argument talab qiladi, %d ta berildi", len(args))
			}
			r, ok, err := decimalOperand(args[0])
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, fmt.Errorf("businesslogic: decimal.cmp: noto'g'ri argument turi: %s", args[0].TypeName())
			}
			return &tengo.Int{Value: int64(d.Value.Cmp(r))}, nil
		}}, nil
	default:
		if m := d.extraMethod(key.Value); m != nil {
			return m, nil
		}
		return nil, fmt.Errorf("businesslogic: decimal: noma'lum metod/xususiyat %q", key.Value)
	}
}

// decimalOperand — istalgan Tengo obyektini (agar mos kelsa) decimal.Decimal'ga
// aylantiradi. Qabul qilinadi: *Decimal, *tengo.Int, *tengo.String (decimal
// matn, masalan "10.50"). *tengo.Float ATAYLAB rad etiladi — loyihaning "hech
// qachon float64 emas" qoidasi shu BITTA chegarada mustahkamlangan.
//
// Qaytadi: (qiymat, mosmi, xato). Agar mosmi==false va xato==nil — operand
// decimal bilan UMUMAN solishtirib/amal qilib bo'lmaydigan tur (masalan bool,
// array) — chaqiruvchi bu holda tengo.ErrInvalidOperator qaytarishi kerak
// (Equals uchun esa — shunchaki "teng emas"). Agar xato!=nil — operand
// decimal'ga o'xshaydi, lekin noto'g'ri (parslanmaydigan matn yoki float) —
// bu HAR DOIM aniq businesslogic xatosi sifatida yuqoriga chiqishi kerak.
func decimalOperand(o tengo.Object) (v decimal.Decimal, ok bool, err error) {
	switch t := o.(type) {
	case *Decimal:
		return t.Value, true, nil
	case *tengo.Int:
		return decimal.NewFromInt(t.Value), true, nil
	case *tengo.String:
		if lerr := metadata.DecimalTextOK(t.Value); lerr != nil {
			return decimal.Decimal{}, true, fmt.Errorf("businesslogic: decimal: %w", lerr)
		}
		d, perr := decimal.NewFromString(t.Value)
		if perr != nil {
			return decimal.Decimal{}, true, fmt.Errorf("businesslogic: decimal amalida matnni o'qib bo'lmadi (%q): %w", t.Value, perr)
		}
		return d, true, nil
	case *tengo.Float:
		return decimal.Decimal{}, true, fmt.Errorf("businesslogic: decimal amalida float qiymat (%v) ishlatib bo'lmaydi — matn (masalan \"10.50\") yoki butun son bering", t.Value)
	default:
		return decimal.Decimal{}, false, nil
	}
}

func nativeBool(b bool) tengo.Object {
	if b {
		return tengo.TrueValue
	}
	return tengo.FalseValue
}

// NewDecimalConstructor — skriptga `decimal` global nomi bilan beriladigan
// konstruktor funksiya:
//
//	total := decimal("10.50") + decimal("5.25")   // "15.75"
//	scaled := total * 2                            // "31.5" (decimal chapda!)
//	half := scaled / decimal("2")                  // "15.75"
//	if half > decimal("10") { ... }
//	neg := half.neg()                              // "-15.75"
//	r := decimal("1.2399").round(2)                // "1.24"
//
// decimal(x) x sifatida matn ("10.50") yoki butun son (5) qabul qiladi;
// float ATAYLAB rad etiladi (decimalOperand()).
func NewDecimalConstructor() *tengo.UserFunction {
	return &tengo.UserFunction{
		Name: "decimal",
		Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("businesslogic: decimal(x) 1 ta argument talab qiladi, %d ta berildi", len(args))
			}
			v, ok, err := decimalOperand(args[0])
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, fmt.Errorf("businesslogic: decimal(): qo'llab-bo'lmaydigan argument turi: %s", args[0].TypeName())
			}
			return &Decimal{Value: v}, nil
		},
	}
}

// NewAllocateFunction — P11 (2026-12-02): `allocate(summa, bazalar[, scale])` Tengo funksiyasi.
// Summani bazalar bo'yicha mutanosib taqsimlaydi, yaxlitlash qoldig'i oxirgi musbat
// qatorga tushadi (masalan: allocate("100", [1, 1, 1]) -> [33.33, 33.33, 33.34]).
func NewAllocateFunction() *tengo.UserFunction {
	return &tengo.UserFunction{
		Name: "allocate",
		Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) < 2 || len(args) > 3 {
				return nil, fmt.Errorf("businesslogic: allocate(summa, bazalar[, scale]) 2 yoki 3 ta argument talab qiladi, %d ta berildi", len(args))
			}
			amount, ok, err := decimalOperand(args[0])
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, fmt.Errorf("businesslogic: allocate(): summa noto'g'ri turda: %s", args[0].TypeName())
			}
			var rawBases []tengo.Object
			switch arr := args[1].(type) {
			case *tengo.Array:
				rawBases = arr.Value
			case *tengo.ImmutableArray:
				rawBases = arr.Value
			default:
				return nil, fmt.Errorf("businesslogic: allocate(): bazalar massiv bo'lishi kerak, %s berildi", args[1].TypeName())
			}
			scale := int32(2)
			if len(args) == 3 {
				si, ok := tengo.ToInt64(args[2])
				if !ok || si < 0 || si > 12 {
					return nil, fmt.Errorf("businesslogic: allocate(): scale 0..12 butun son bo'lishi kerak")
				}
				scale = int32(si)
			}
			n := len(rawBases)
			if n == 0 {
				// Taqsimlanadigan summa bor, qator yöq: avval böş röyxat qaytib, summa jim yöqolar edi.
				if !amount.IsZero() {
					return nil, fmt.Errorf("businesslogic: allocate(): bazalar ro'yxati bo'sh, %s ni taqsimlab bo'lmaydi", amount.String())
				}
				return &tengo.Array{Value: nil}, nil
			}
			bases := make([]decimal.Decimal, n)
			totalBase := decimal.Zero
			lastNonZero := -1
			for i, b := range rawBases {
				bv, ok, err := decimalOperand(b)
				if err != nil {
					return nil, err
				}
				if !ok {
					return nil, fmt.Errorf("businesslogic: allocate(): baza[%d] noto'g'ri turda: %s", i, b.TypeName())
				}
				if bv.IsNegative() {
					return nil, fmt.Errorf("businesslogic: allocate(): baza[%d] manfiy bo'lishi mumkin emas", i)
				}
				bases[i] = bv
				totalBase = totalBase.Add(bv)
				if !bv.IsZero() {
					lastNonZero = i
				}
			}
			out := make([]tengo.Object, n)
			if totalBase.IsZero() {
				if !amount.IsZero() {
					return nil, fmt.Errorf("businesslogic: allocate(): bazalar yig'indisi nol, summani taqsimlab bo'lmaydi")
				}
				for i := range out {
					out[i] = &Decimal{Value: decimal.Zero}
				}
				return &tengo.Array{Value: out}, nil
			}
			left := amount.Round(scale)
			for i := 0; i < n; i++ {
				if bases[i].IsZero() {
					out[i] = &Decimal{Value: decimal.Zero}
					continue
				}
				if i == lastNonZero {
					out[i] = &Decimal{Value: left}
					left = decimal.Zero
				} else {
					part := amount.Mul(bases[i]).Div(totalBase).Round(scale)
					out[i] = &Decimal{Value: part}
					left = left.Sub(part)
				}
			}
			// Oxirgi ulus teskari işorali çiqsa (köp mayda ulus yuqoriga yaxlitlanib, yig'indisi summadan oşgan:
			// allocate("0.05", [1 x 10]) -> 0.01 x 9 va -0.04) - yig'ma yaxlitlaş bilan qayta taqsimlanadi: har ulus
			// "şu qatorgaça yaxlitlangan yig'indi minus oldingi" - yig'indi özgarmaydi, heç bir ulus teskari işorali
			// bölmaydi. Oddiy holatda natija avvalgidek (qoldiq oxirgi qatorda). 2026-12-27 sinovi: manfiy ulus
			// çiqimni kirimga aylantirişi mumkin edi.
			if last := out[lastNonZero].(*Decimal).Value; !last.IsZero() && last.Sign() != amount.Sign() {
				cum, prev := decimal.Zero, decimal.Zero
				for i := 0; i < n; i++ {
					if bases[i].IsZero() {
						continue
					}
					cum = cum.Add(bases[i])
					upTo := amount.Mul(cum).Div(totalBase).Round(scale)
					if i == lastNonZero {
						upTo = amount.Round(scale)
					}
					out[i] = &Decimal{Value: upTo.Sub(prev)}
					prev = upTo
				}
			}
			return &tengo.Array{Value: out}, nil
		},
	}
}
