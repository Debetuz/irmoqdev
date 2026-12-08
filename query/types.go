package query

import (
	"fmt"

	"github.com/Debetuz/irmoqdev/storage"
)

// Tur qoidalari (aniq arifmetika — AGENTS.md qoida 1: decimal har doim precision/scale bilan, hech qachon float emas).

const maxDecimalPrecision = 38

// divScaleMin — bo'lish natijasining eng kichik shkalasi (docs/query_language.md, "Qabul qilingan tafsilotlar").
const divScaleMin = 6

func isNumeric(k storage.ValueKind) bool { return k == storage.ValInt || k == storage.ValDecimal }

func orderable(k storage.ValueKind) bool {
	return isNumeric(k) || k == storage.ValString || k == storage.ValTimestamp
}

// decParams — son turining (precision, scale) ko'rinishi; int — (19, 0).
func decParams(t typ) (int, int) {
	if t.Kind == storage.ValInt {
		return 19, 0
	}
	return t.Precision, t.Scale
}

func decimalType(p, s int) typ {
	if p > maxDecimalPrecision {
		p = maxDecimalPrecision
	}
	if s > p {
		s = p
	}
	return typ{ColType: storage.ColType{Kind: storage.ValDecimal, Precision: p, Scale: s}}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// arithType — `l op r` natija turi (op: + - * / %). "+" ikki satrda — birlashtirish.
func arithType(op string, l, r typ) (typ, error) {
	if l.Kind == storage.ValNull {
		l = r
	}
	if r.Kind == storage.ValNull {
		r = l
	}
	if op == "+" && l.Kind == storage.ValString && r.Kind == storage.ValString {
		return plain(storage.ValString), nil
	}
	if !isNumeric(l.Kind) || !isNumeric(r.Kind) {
		return typ{}, fmt.Errorf("%q amali faqat sonlar (yoki + — satrlar) uchun; %s va %s topildi", op, l, r)
	}
	if op == "%" {
		if l.Kind != storage.ValInt || r.Kind != storage.ValInt {
			return typ{}, fmt.Errorf("%% amali faqat butun sonlar uchun; %s va %s topildi", l, r)
		}
		return plain(storage.ValInt), nil
	}
	if l.Kind == storage.ValInt && r.Kind == storage.ValInt && op != "/" {
		return plain(storage.ValInt), nil
	}
	lp, ls := decParams(l)
	rp, rs := decParams(r)
	switch op {
	case "+", "-":
		s := maxInt(ls, rs)
		return decimalType(maxInt(lp-ls, rp-rs)+s+1, s), nil
	case "*":
		return decimalType(lp+rp, ls+rs), nil
	case "/":
		s := maxInt(divScaleMin, ls)
		return decimalType(maxDecimalPrecision, s), nil
	}
	return typ{}, fmt.Errorf("noma'lum amal %q", op)
}

// commonType — ikki turning umumiy turi (CASE, COALESCE, UNION); mos kelmasa ok=false.
func commonType(a, b typ) (typ, bool) {
	if a.Kind == storage.ValNull {
		return b, true
	}
	if b.Kind == storage.ValNull {
		return a, true
	}
	if isNumeric(a.Kind) && isNumeric(b.Kind) {
		if a.Kind == storage.ValInt && b.Kind == storage.ValInt {
			return a, true
		}
		ap, as := decParams(a)
		bp, bs := decParams(b)
		s := maxInt(as, bs)
		return decimalType(maxInt(ap-as, bp-bs)+s, s), true
	}
	if a.Kind != b.Kind {
		return typ{}, false
	}
	if a.Kind == storage.ValUUID {
		if a.refKind == b.refKind && a.refName == b.refName {
			return a, true
		}
		if a.refKind != "" && b.refKind != "" {
			return typ{}, false // turli obyektlarga havola
		}
		return plain(storage.ValUUID), true
	}
	return a, true
}

// checkComparable — taqqoslash mumkinmi (order — <, <=, >, >= uchun).
func checkComparable(a, b typ, order bool) error {
	if a.Kind == storage.ValNull || b.Kind == storage.ValNull {
		return nil
	}
	if _, ok := commonType(a, b); !ok {
		return fmt.Errorf("%s va %s ni solishtirib bo'lmaydi", a, b)
	}
	if order && !orderable(a.Kind) {
		return fmt.Errorf("%s turi tartib bo'yicha solishtirilmaydi (<, >, <=, >=)", a)
	}
	return nil
}

// Funksiyalar — YOPIQ ro'yxat: noma'lum nom bazaga xom ketmaydi, resolver xatosi (OneBase issue #39 saboqi).
type funcKind int

const (
	fnAgg funcKind = iota
	fnScalar
	fnWindow // faqat OVER bilan (0.30)
)

var funcs = map[string]funcKind{
	"SUM": fnAgg, "COUNT": fnAgg, "MIN": fnAgg, "MAX": fnAgg, "AVG": fnAgg,
	"COALESCE": fnScalar, "ROUND": fnScalar, "ABS": fnScalar,
	"LOWER": fnScalar, "UPPER": fnScalar, "TRIM": fnScalar, "LENGTH": fnScalar, "SUBSTRING": fnScalar,
	"YEAR": fnScalar, "MONTH": fnScalar, "DAY": fnScalar,
	// 2026-12-07: sana arifmetikasi va matn (storage/datefn.go).
	"BEGINOFPERIOD": fnScalar, "ENDOFPERIOD": fnScalar, "DATEADD": fnScalar, "DATEDIFF": fnScalar,
	"REPLACE": fnScalar, "STRPOS": fnScalar,
	// 0.30: oyna funksiyalari (faqat OVER bilan); SUM/COUNT/MIN/MAX/AVG ham OVER bilan ishlaydi.
	"ROW_NUMBER": fnWindow, "RANK": fnWindow, "DENSE_RANK": fnWindow, "LAG": fnWindow, "LEAD": fnWindow,
}

const funcList = "SUM, COUNT, MIN, MAX, AVG, COALESCE, ROUND, ABS, LOWER, UPPER, TRIM, LENGTH, SUBSTRING, YEAR, MONTH, DAY, " +
	"BEGINOFPERIOD, ENDOFPERIOD, DATEADD, DATEDIFF, REPLACE, STRPOS; OVER bilan: ROW_NUMBER, RANK, DENSE_RANK, LAG, LEAD"

// unifyColumns — UNION shoxlari ustunlarining umumiy turi.
func unifyColumns(a, b []storage.PlanColumn) ([]storage.PlanColumn, error) {
	if len(a) != len(b) {
		return nil, fmt.Errorf("UNION: ustunlar soni mos emas (%d va %d)", len(a), len(b))
	}
	out := make([]storage.PlanColumn, len(a))
	for i := range a {
		t, ok := commonType(typ{ColType: a[i].Type}, typ{ColType: b[i].Type})
		if !ok {
			return nil, fmt.Errorf("UNION: %d-ustun turlari mos emas (%s va %s)", i+1, a[i].Type, b[i].Type)
		}
		out[i] = storage.PlanColumn{Name: a[i].Name, Type: t.ColType}
	}
	return out, nil
}
