package businesslogic

// Decimal'ning qo'shimcha metodlari (2026-12-07, docs/p3_skript_cheklovlari_2026-12-07.html, "float o'rniga
// decimal matematika"):
//
//	x.abs()  x.sign()  x.floor()  x.ceil()
//	x.pow(n)          — butun manfiy bo'lmagan daraja, ANIQ
//	x.pow(y, xona)    — ixtiyoriy daraja, natija `xona` kasr xonasigacha yaxlitlanadi
//	x.sqrt(xona)  x.ln(xona)  x.exp(xona)
//
// Float hech qayerda ishlatilmaydi: hisob shopspring/decimal'ning o'zida (PowWithPrecision, Ln, ExpTaylor).
// Irratsional natija hech qaysi tizimda aniq emas — shuning uchun aniqlik (xona) majburiy va ochiq.
// Manfiy sondan ildiz, nol/manfiy sondan logarifm — xato (float'dagi NaN/-Inf emas).

import (
	"fmt"

	"github.com/d5/tengo/v2"
	"github.com/shopspring/decimal"
)

const (
	maxMathPrecision = 30
	maxPowInt        = 1000
	maxExpArg        = 200
)

func (d *Decimal) extraMethod(name string) tengo.Object {
	noArg := func(f func() decimal.Decimal) tengo.Object {
		return &tengo.UserFunction{Name: name, Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 0 {
				return nil, fmt.Errorf("businesslogic: decimal.%s() argument qabul qilmaydi, %d ta berildi", name, len(args))
			}
			return &Decimal{Value: f()}, nil
		}}
	}
	switch name {
	case "abs":
		return noArg(d.Value.Abs)
	case "floor":
		return noArg(d.Value.Floor)
	case "ceil":
		return noArg(d.Value.Ceil)
	case "sign":
		return &tengo.UserFunction{Name: name, Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 0 {
				return nil, fmt.Errorf("businesslogic: decimal.sign() argument qabul qilmaydi, %d ta berildi", len(args))
			}
			return &tengo.Int{Value: int64(d.Value.Sign())}, nil
		}}
	case "to_int":
		// to_int() (K1, 2026-12-12): butun qiymatni Tengo int'ga - taşqi API'ga tiyin/mingdan bir sifatida son
		// yuboriş uçun. Kasr qismi bo'lsa xato (jim kesilmaydi: avval .round(0) yoki .floor()).
		return &tengo.UserFunction{Name: name, Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 0 {
				return nil, fmt.Errorf("businesslogic: decimal.to_int() argument qabul qilmaydi, %d ta berildi", len(args))
			}
			if !d.Value.Equal(d.Value.Truncate(0)) {
				return nil, fmt.Errorf("businesslogic: decimal.to_int(): %s butun emas - avval .round(0) yoki .floor()", d.Value.String())
			}
			if !d.Value.BigInt().IsInt64() {
				return nil, fmt.Errorf("businesslogic: decimal.to_int(): %s juda katta", d.Value.String())
			}
			return &tengo.Int{Value: d.Value.IntPart()}, nil
		}}
	case "pow":
		return &tengo.UserFunction{Name: name, Value: d.pow}
	case "sqrt", "ln", "exp":
		return &tengo.UserFunction{Name: name, Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("businesslogic: decimal.%s(xona) 1 ta argument talab qiladi, %d ta berildi", name, len(args))
			}
			p, err := mathPrecision(args[0], name)
			if err != nil {
				return nil, err
			}
			v, err := d.mathFn(name, p)
			if err != nil {
				return nil, err
			}
			return &Decimal{Value: v}, nil
		}}
	}
	return nil
}

func mathPrecision(o tengo.Object, fn string) (int32, error) {
	p, ok := o.(*tengo.Int)
	if !ok || p.Value < 0 || p.Value > maxMathPrecision {
		return 0, fmt.Errorf("businesslogic: decimal.%s: aniqlik 0..%d oralig'idagi butun son bo'lishi kerak", fn, maxMathPrecision)
	}
	return int32(p.Value), nil
}

func (d *Decimal) mathFn(name string, p int32) (decimal.Decimal, error) {
	x := d.Value
	switch name {
	case "sqrt":
		if x.IsNegative() {
			return decimal.Decimal{}, fmt.Errorf("businesslogic: decimal.sqrt: manfiy sondan (%s) ildiz olinmaydi", x)
		}
		if x.IsZero() {
			return decimal.Zero, nil
		}
		v, err := x.PowWithPrecision(decimal.New(5, -1), p+4)
		if err != nil {
			return decimal.Decimal{}, fmt.Errorf("businesslogic: decimal.sqrt: %w", err)
		}
		return v.Round(p), nil
	case "ln":
		if !x.IsPositive() {
			return decimal.Decimal{}, fmt.Errorf("businesslogic: decimal.ln: logarifm faqat musbat son uchun (%s berildi)", x)
		}
		v, err := x.Ln(p + 4)
		if err != nil {
			return decimal.Decimal{}, fmt.Errorf("businesslogic: decimal.ln: %w", err)
		}
		return v.Round(p), nil
	default: // exp
		if x.Abs().GreaterThan(decimal.NewFromInt(maxExpArg)) {
			return decimal.Decimal{}, fmt.Errorf("businesslogic: decimal.exp: argument -%d..%d oralig'ida bo'lishi kerak", maxExpArg, maxExpArg)
		}
		v, err := x.ExpTaylor(p + 4)
		if err != nil {
			return decimal.Decimal{}, fmt.Errorf("businesslogic: decimal.exp: %w", err)
		}
		return v.Round(p), nil
	}
}

// pow — x.pow(n) aniq (n butun, 0..1000); x.pow(y, xona) — ixtiyoriy daraja.
func (d *Decimal) pow(args ...tengo.Object) (tengo.Object, error) {
	if len(args) < 1 || len(args) > 2 {
		return nil, fmt.Errorf("businesslogic: decimal.pow(daraja[, xona]) 1 yoki 2 ta argument talab qiladi, %d ta berildi", len(args))
	}
	y, ok, err := decimalOperand(args[0])
	if err != nil {
		return nil, fmt.Errorf("businesslogic: decimal.pow: %w", err)
	}
	if !ok {
		return nil, fmt.Errorf("businesslogic: decimal.pow: daraja son bo'lishi kerak, %s berildi", args[0].TypeName())
	}
	if len(args) == 1 {
		if !y.IsInteger() || y.IsNegative() || y.GreaterThan(decimal.NewFromInt(maxPowInt)) {
			return nil, fmt.Errorf("businesslogic: decimal.pow: aniqliksiz faqat 0..%d butun daraja; kasr yoki manfiy daraja uchun aniqlik bering: x.pow(%s, 10)", maxPowInt, y)
		}
		v, err := d.Value.PowInt32(int32(y.IntPart()))
		if err != nil {
			return nil, fmt.Errorf("businesslogic: decimal.pow: %w", err)
		}
		return &Decimal{Value: v}, nil
	}
	p, err := mathPrecision(args[1], "pow")
	if err != nil {
		return nil, err
	}
	if y.Abs().GreaterThan(decimal.NewFromInt(maxPowInt)) {
		return nil, fmt.Errorf("businesslogic: decimal.pow: daraja -%d..%d oralig'ida bo'lishi kerak", maxPowInt, maxPowInt)
	}
	if d.Value.IsZero() && !y.IsPositive() {
		return nil, fmt.Errorf("businesslogic: decimal.pow: nolning %s darajasi aniqlanmagan", y)
	}
	v, err := d.Value.PowWithPrecision(y, p+4)
	if err != nil {
		return nil, fmt.Errorf("businesslogic: decimal.pow: %w", err)
	}
	return &Decimal{Value: v.Round(p)}, nil
}
