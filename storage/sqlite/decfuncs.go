package sqlite

import (
	"cmp"
	"database/sql/driver"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shopspring/decimal"
	msqlite "modernc.org/sqlite"

	"github.com/Debetuz/irmoqdev/storage"
)

// So'rov tili uchun SQLite funksiyalari (2026-09-20, 3-bosqich).
//
// Nega kerak: SQLite'da decimal ustunlar matn (DECIMAL_TEXT) — oddiy `SUM`, `*`, `<` ularni jim float'ga aylantiradi yoki matn kabi
// solishtiradi ("10.5" > "10.25" ni noto'g'ri hal qiladi). Bu AGENTS.md qoida 1 (pul uchun float yo'q) buzilishi. Drayver
// (modernc.org/sqlite) Go funksiyalari va agregatlarini ro'yxatdan o'tkazishga ruxsat beradi — shu yerda shopspring/decimal bilan ANIQ
// arifmetika: irm_dec_* (matn -> matn, natija SHKALASI reja bilan bir xil), IRM_DEC kollatsiyasi (sonli solishtirish/saralash),
// irm_int_* (butun son, to'lib ketsa XATO — jim float emas), irm_like/irm_lower/irm_upper (PostgreSQL semantikasi: LIKE registrga
// sezgir, Unicode).
//
// Ro'yxatga olish jarayon bo'yicha global va init'da — barcha keyingi ulanishlar uchun mavjud.

// maxScale — agregat funksiyalar ro'yxatga olinadigan eng katta shkala (decimal precision chegarasi bilan bir xil).
const maxScale = 38

func init() {
	det := func(name string, n int32, f func(args []driver.Value) (driver.Value, error)) {
		msqlite.MustRegisterFunction(name, &msqlite.FunctionImpl{
			NArgs: n, Deterministic: true,
			Scalar: func(_ *msqlite.FunctionContext, args []driver.Value) (driver.Value, error) { return f(args) },
		})
	}

	det("irm_dec_fmt", 2, func(a []driver.Value) (driver.Value, error) {
		return unary(a, func(d decimal.Decimal, sc int32) (driver.Value, error) { return d.StringFixed(sc), nil })
	})
	// irm_dec_cast(x, precision, scale) - PostgreSQL `::numeric(p,s)`: şkalaga yaxlitlaydi, siğmasa XATO.
	det("irm_dec_cast", 3, func(a []driver.Value) (driver.Value, error) {
		d, ok, err := decOf(a[0])
		if err != nil || !ok {
			return nil, err
		}
		prec, err := scaleOf(a[1])
		if err != nil {
			return nil, err
		}
		sc, err := scaleOf(a[2])
		if err != nil {
			return nil, err
		}
		if d = d.Round(sc); d.Abs().Cmp(decimal.New(1, prec-sc)) >= 0 {
			return nil, errors.New(errTextNumeric)
		}
		return d.StringFixed(sc), nil
	})
	// irm_dec_from_int(i, scale) — SHKALALANGAN butun sondan kanonik decimal matn
	// (2026-09-26, oyna funksiyasi yo'li: ToExact/FromExact — qarang storage/sqlite/query.go).
	det("irm_dec_from_int", 2, func(a []driver.Value) (driver.Value, error) {
		if a[0] == nil {
			return nil, nil
		}
		if _, isFloat := a[0].(float64); isFloat { // SQLite int64'dan oşgan a + b ni jim REAL qiladi
			return nil, errors.New(errTextOverflow)
		}
		n, ok := a[0].(int64)
		if !ok {
			return nil, fmt.Errorf("irm_dec_from_int: butun son kutilgan edi, %T", a[0])
		}
		sc, err := scaleOf(a[1])
		if err != nil {
			return nil, err
		}
		return decimal.New(n, -sc).StringFixed(sc), nil
	})
	// irm_dec_to_int(matn) - irm_dec_from_int ning teskarisi (kanonik matn); int64'ga siğmasa XATO (qarang scaledInt).
	det("irm_dec_to_int", 1, func(a []driver.Value) (driver.Value, error) {
		if a[0] == nil {
			return nil, nil
		}
		s, ok := textOf(a[0])
		if !ok {
			return nil, fmt.Errorf("irm_dec_to_int: matn kutilgan edi, %T", a[0])
		}
		n, err := strconv.ParseInt(strings.Replace(s, ".", "", 1), 10, 64)
		if errors.Is(err, strconv.ErrRange) {
			return nil, errors.New(errTextOverflow)
		}
		if err != nil {
			return nil, fmt.Errorf("irm_dec_to_int: %q - decimal emas", s)
		}
		return n, nil
	})
	det("irm_dec_neg", 2, func(a []driver.Value) (driver.Value, error) {
		if s, ok := a[0].(string); ok {
			if n, frac, ok := shortDec(s); ok && int64(frac) == a[1] {
				if n == 0 {
					return strings.TrimPrefix(s, "-"), nil
				}
				if p, neg := strings.CutPrefix(s, "-"); neg {
					return p, nil
				}
				return "-" + s, nil
			}
		}
		return unary(a, func(d decimal.Decimal, sc int32) (driver.Value, error) { return d.Neg().StringFixed(sc), nil })
	})
	det("irm_dec_abs", 2, func(a []driver.Value) (driver.Value, error) {
		return unary(a, func(d decimal.Decimal, sc int32) (driver.Value, error) { return d.Abs().StringFixed(sc), nil })
	})
	det("irm_dec_add", 3, func(a []driver.Value) (driver.Value, error) {
		return binary(a, func(x, y decimal.Decimal, sc int32) (driver.Value, error) { return x.Add(y).StringFixed(sc), nil })
	})
	det("irm_dec_sub", 3, func(a []driver.Value) (driver.Value, error) {
		return binary(a, func(x, y decimal.Decimal, sc int32) (driver.Value, error) { return x.Sub(y).StringFixed(sc), nil })
	})
	det("irm_dec_mul", 3, func(a []driver.Value) (driver.Value, error) {
		return binary(a, func(x, y decimal.Decimal, sc int32) (driver.Value, error) { return x.Mul(y).StringFixed(sc), nil })
	})
	det("irm_dec_div", 3, func(a []driver.Value) (driver.Value, error) {
		return binary(a, func(x, y decimal.Decimal, sc int32) (driver.Value, error) {
			if y.IsZero() {
				return nil, errors.New(errTextDivZero)
			}
			return x.DivRound(y, sc).StringFixed(sc), nil // yarimdan yuqoriga yaxlitlash (PostgreSQL ROUND bilan bir xil)
		})
	})
	// irm_dec_round(x, raqamlar, natija_shkalasi)
	det("irm_dec_round", 2, func(a []driver.Value) (driver.Value, error) {
		return unary(a, func(d decimal.Decimal, digits int32) (driver.Value, error) {
			return d.Round(digits).StringFixed(digits), nil
		})
	})

	intOp := func(name string, f func(x, y int64) (int64, error)) {
		det(name, 2, func(a []driver.Value) (driver.Value, error) {
			if a[0] == nil || a[1] == nil {
				return nil, nil
			}
			x, ok1 := a[0].(int64)
			y, ok2 := a[1].(int64)
			if !ok1 || !ok2 {
				return nil, fmt.Errorf("%s: butun son kutiladi (%T, %T)", name, a[0], a[1])
			}
			r, err := f(x, y)
			if err != nil {
				return nil, err
			}
			return r, nil
		})
	}
	errOverflow := errors.New(errTextOverflow)
	intOp("irm_int_add", func(x, y int64) (int64, error) {
		r := x + y
		if (x > 0 && y > 0 && r < 0) || (x < 0 && y < 0 && r >= 0) {
			return 0, errOverflow
		}
		return r, nil
	})
	intOp("irm_int_sub", func(x, y int64) (int64, error) {
		r := x - y
		if (x >= 0 && y < 0 && r < 0) || (x < 0 && y > 0 && r >= 0) {
			return 0, errOverflow
		}
		return r, nil
	})
	intOp("irm_int_mul", func(x, y int64) (int64, error) {
		if x == 0 || y == 0 {
			return 0, nil
		}
		r := x * y
		if r/y != x || (x == math.MinInt64 && y == -1) || (y == math.MinInt64 && x == -1) {
			return 0, errOverflow
		}
		return r, nil
	})
	intOp("irm_int_mod", func(x, y int64) (int64, error) {
		if y == 0 {
			return 0, errors.New(errTextDivZero)
		}
		if y == -1 {
			return 0, nil
		}
		return x % y, nil
	})

	// Sana arifmetikasi (2026-12-07): storage/datefn.go; matn - timeLayout (UTC, 9 xonali nanosekund).
	tsArg := func(v driver.Value) (time.Time, bool, error) {
		if v == nil {
			return time.Time{}, false, nil
		}
		s, ok := textOf(v)
		if !ok {
			return time.Time{}, false, fmt.Errorf("vaqt matni kutiladi, olingan %T", v)
		}
		t, err := time.Parse(time.RFC3339Nano, s)
		if err != nil {
			return time.Time{}, false, fmt.Errorf("vaqt %q: %w", s, err)
		}
		return t, true, nil
	}
	tsPeriod := func(fn func(time.Time, string) (time.Time, error)) func([]driver.Value) (driver.Value, error) {
		return func(a []driver.Value) (driver.Value, error) {
			t, ok, err := tsArg(a[0])
			if err != nil || !ok || a[1] == nil {
				return nil, err
			}
			u, _ := textOf(a[1])
			r, err := fn(t, u)
			if err != nil {
				return nil, err
			}
			return formatTime(r), nil
		}
	}
	det("irm_ts_begin", 2, tsPeriod(storage.BeginOfPeriod))
	det("irm_ts_end", 2, tsPeriod(storage.EndOfPeriod))
	det("irm_ts_add", 3, func(a []driver.Value) (driver.Value, error) {
		t, ok, err := tsArg(a[0])
		if err != nil || !ok || a[1] == nil || a[2] == nil {
			return nil, err
		}
		u, _ := textOf(a[1])
		n, isInt := a[2].(int64)
		if !isInt {
			return nil, fmt.Errorf("DATEADD: butun son kutiladi, olingan %T", a[2])
		}
		r, err := storage.DateAdd(t, u, n)
		if err != nil {
			return nil, err
		}
		return formatTime(r), nil
	})
	det("irm_ts_diff", 3, func(a []driver.Value) (driver.Value, error) {
		ta, okA, err := tsArg(a[0])
		if err != nil {
			return nil, err
		}
		tb, okB, err := tsArg(a[1])
		if err != nil || !okA || !okB || a[2] == nil {
			return nil, err
		}
		u, _ := textOf(a[2])
		return storage.DateDiff(ta, tb, u)
	})

	det("irm_lower", 1, func(a []driver.Value) (driver.Value, error) { return mapString(a[0], strings.ToLower) })
	det("irm_upper", 1, func(a []driver.Value) (driver.Value, error) { return mapString(a[0], strings.ToUpper) })
	det("irm_like", 2, func(a []driver.Value) (driver.Value, error) {
		if a[0] == nil || a[1] == nil {
			return nil, nil
		}
		p, ok1 := textOf(a[0])
		v, ok2 := textOf(a[1])
		if !ok1 || !ok2 {
			return nil, fmt.Errorf("irm_like: satr kutiladi (%T, %T)", a[0], a[1])
		}
		re, err := likeRegexp(p)
		if err != nil {
			return nil, err
		}
		return re.MatchString(v), nil
	})

	// Aggregatlar: shkalasi nomida (irm_dec_sum_s2) — shunda DISTINCT ham ishlaydi (bitta argument).
	for s := int32(0); s <= maxScale; s++ {
		sc := s
		msqlite.MustRegisterFunction(fmt.Sprintf("irm_dec_sum_s%d", s), &msqlite.FunctionImpl{
			NArgs: 1, Deterministic: true,
			MakeAggregate: func(msqlite.FunctionContext) (msqlite.AggregateFunction, error) {
				return &decAgg{kind: aggSum, scale: sc}, nil
			},
		})
		msqlite.MustRegisterFunction(fmt.Sprintf("irm_dec_avg_s%d", s), &msqlite.FunctionImpl{
			NArgs: 1, Deterministic: true,
			MakeAggregate: func(msqlite.FunctionContext) (msqlite.AggregateFunction, error) {
				return &decAgg{kind: aggAvg, scale: sc}, nil
			},
		})
	}
	for name, k := range map[string]aggKind{"irm_dec_min": aggMin, "irm_dec_max": aggMax} {
		kind := k
		msqlite.MustRegisterFunction(name, &msqlite.FunctionImpl{
			NArgs: 1, Deterministic: true,
			MakeAggregate: func(msqlite.FunctionContext) (msqlite.AggregateFunction, error) { return &decAgg{kind: kind}, nil },
		})
	}

	msqlite.MustRegisterFunction("irm_single", &msqlite.FunctionImpl{
		NArgs: 1, Deterministic: true,
		MakeAggregate: func(msqlite.FunctionContext) (msqlite.AggregateFunction, error) { return &singleAgg{}, nil },
	})

	// IRM_DEC kollatsiyasi: decimal matnlarni SONLI solishtirish (tartib va tenglik: "10.5" = "10.50", "9" < "10").
	msqlite.MustRegisterCollationUtf8("IRM_DEC", func(l, r string) int {
		if x, fx, ok := shortDec(l); ok {
			if y, fy, ok := shortDec(r); ok && fx == fy {
				return cmp.Compare(x, y)
			}
		}
		dl, e1 := decimal.NewFromString(l)
		dr, e2 := decimal.NewFromString(r)
		if e1 != nil || e2 != nil {
			return strings.Compare(l, r)
		}
		return dl.Cmp(dr)
	})
}

// decOf — SQL qiymatini decimal'ga aylantiradi (nil -> ok=false). float64 QABUL QILINMAYDI: u aniqlik yo'qotganini bildiradi.
func decOf(v driver.Value) (d decimal.Decimal, ok bool, err error) {
	switch x := v.(type) {
	case nil:
		return d, false, nil
	case int64:
		return decimal.NewFromInt(x), true, nil
	case string:
		d, err = decimal.NewFromString(x)
		if err != nil {
			return d, false, fmt.Errorf("decimal matn tahlil qilinmadi (%q)", x)
		}
		return d, true, nil
	case []byte:
		return decOf(string(x))
	}
	return d, false, fmt.Errorf("decimal argumentda kutilmagan tur %T (float bo'lishi mumkin emas — AGENTS.md qoida 1)", v)
}

// shortDec - 18 belgigaça bölgan oddiy decimal matn ("-12.50" -> -1250, kasr 2 xona) butun son bölib. Har qatorda çaqiriladigan
// funksiyalarning tez yöli: decimal.NewFromString dan bir necha marta tez va xotira olmaydi. ok=false - umumiy yöl kerak.
func shortDec(s string) (n int64, frac int, ok bool) {
	digits := strings.TrimPrefix(s, "-")
	if len(digits) == 0 || len(s) > 18 || digits[0] == '.' || digits[len(digits)-1] == '.' {
		return 0, 0, false
	}
	if digits[0] == '0' && len(digits) > 1 && digits[1] != '.' { // "007.25": natija kanonik şaklda çiqsin
		return 0, 0, false
	}
	point := len(digits)
	for i := 0; i < len(digits); i++ {
		switch c := digits[i]; {
		case c >= '0' && c <= '9':
			n = n*10 + int64(c-'0')
		case c == '.' && point == len(digits):
			point = i
		default:
			return 0, 0, false
		}
	}
	if point < len(digits) {
		frac = len(digits) - point - 1
	}
	if len(digits) < len(s) {
		n = -n
	}
	return n, frac, true
}

func scaleOf(v driver.Value) (int32, error) {
	n, ok := v.(int64)
	if !ok || n < 0 || n > maxScale {
		return 0, fmt.Errorf("shkala 0..%d oralig'ida butun son bo'lishi kerak, olingan %v", maxScale, v)
	}
	return int32(n), nil
}

func unary(a []driver.Value, f func(d decimal.Decimal, scale int32) (driver.Value, error)) (driver.Value, error) {
	d, ok, err := decOf(a[0])
	if err != nil || !ok {
		return nil, err
	}
	sc, err := scaleOf(a[len(a)-1])
	if err != nil {
		return nil, err
	}
	return f(d, sc)
}

func binary(a []driver.Value, f func(x, y decimal.Decimal, scale int32) (driver.Value, error)) (driver.Value, error) {
	x, ok1, err := decOf(a[0])
	if err != nil {
		return nil, err
	}
	y, ok2, err := decOf(a[1])
	if err != nil {
		return nil, err
	}
	if !ok1 || !ok2 {
		return nil, nil
	}
	sc, err := scaleOf(a[2])
	if err != nil {
		return nil, err
	}
	return f(x, y, sc)
}

func textOf(v driver.Value) (string, bool) {
	switch x := v.(type) {
	case string:
		return x, true
	case []byte:
		return string(x), true
	}
	return "", false
}

func mapString(v driver.Value, f func(string) string) (driver.Value, error) {
	if v == nil {
		return nil, nil
	}
	s, ok := textOf(v)
	if !ok {
		return nil, fmt.Errorf("satr kutiladi, olingan %T", v)
	}
	return f(s), nil
}

var (
	likeMu    sync.Mutex
	likeCache = map[string]*regexp.Regexp{}
)

// likeRegexp — SQL LIKE namunasi (% — istalgan, _ — bitta belgi, \ — qochirish) -> regexp; registrga sezgir (PostgreSQL bilan bir xil).
func likeRegexp(pattern string) (*regexp.Regexp, error) {
	likeMu.Lock()
	defer likeMu.Unlock()
	if re, ok := likeCache[pattern]; ok {
		return re, nil
	}
	var b strings.Builder
	b.WriteString(`(?s)\A`)
	rs := []rune(pattern)
	for i := 0; i < len(rs); i++ {
		switch r := rs[i]; r {
		case '%':
			b.WriteString(`.*`)
		case '_':
			b.WriteString(`.`)
		case '\\':
			if i+1 < len(rs) {
				i++
				b.WriteString(regexp.QuoteMeta(string(rs[i])))
			} else {
				b.WriteString(regexp.QuoteMeta(`\`))
			}
		default:
			b.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	b.WriteString(`\z`)
	re, err := regexp.Compile(b.String())
	if err != nil {
		return nil, err
	}
	if len(likeCache) > 1000 {
		likeCache = map[string]*regexp.Regexp{}
	}
	likeCache[pattern] = re
	return re, nil
}

type aggKind int

const (
	aggSum aggKind = iota
	aggAvg
	aggMin
	aggMax
)

// singleAgg - qiymat örnidagi içki sörovning yagona qatori: 0 qator - NULL, 2 va undan köp - xato (PostgreSQL'dagi kabi).
type singleAgg struct {
	v   driver.Value
	has bool
}

func (a *singleAgg) Step(_ *msqlite.FunctionContext, args []driver.Value) error {
	if a.has {
		return errors.New(storage.ErrTextManyRows)
	}
	a.v, a.has = args[0], true
	return nil
}

func (a *singleAgg) WindowInverse(*msqlite.FunctionContext, []driver.Value) error {
	return errors.New("irm_single oyna funksiyasi emas")
}

func (a *singleAgg) WindowValue(*msqlite.FunctionContext) (driver.Value, error) { return a.v, nil }
func (a *singleAgg) Final(*msqlite.FunctionContext)                             {}

// decAgg — aniq decimal agregati. SUM/AVG: shkalaga tayyor matn; MIN/MAX: kirish matni saqlanadi (shkalasi o'zgarmaydi).
// Bo'sh kirishda — NULL (SQL semantikasi).
type decAgg struct {
	kind  aggKind
	scale int32
	fast  int64           // şkalasi mos qisqa qiymatlar yiğindisi (10^scale marta katta butun son)
	sum   decimal.Decimal // qolganlari: uzun, boşqa şkaladagi va fast'ga siğmagan qiymatlar
	n     int64
	best  decimal.Decimal
	bestS string
	has   bool
}

func (a *decAgg) total() decimal.Decimal { return a.sum.Add(decimal.New(a.fast, -a.scale)) }

func (a *decAgg) Step(_ *msqlite.FunctionContext, args []driver.Value) error {
	if s, ok := args[0].(string); ok && (a.kind == aggSum || a.kind == aggAvg) {
		if v, frac, ok := shortDec(s); ok && frac == int(a.scale) {
			if r := a.fast + v; (r > a.fast) == (v > 0) { // int64'dan oşmadi
				a.fast = r
				a.n++
				return nil
			}
		}
	}
	d, ok, err := decOf(args[0])
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	switch a.kind {
	case aggSum, aggAvg:
		a.sum = a.sum.Add(d)
		a.n++
	case aggMin, aggMax:
		s, _ := args[0].(string)
		if !a.has || (a.kind == aggMin && d.Cmp(a.best) < 0) || (a.kind == aggMax && d.Cmp(a.best) > 0) {
			a.best, a.bestS, a.has = d, s, true
			if s == "" { // int64 kirish — matn ko'rinishi
				a.bestS = d.String()
			}
		}
	}
	return nil
}

func (a *decAgg) WindowInverse(*msqlite.FunctionContext, []driver.Value) error {
	return errors.New("decimal agregat oyna funksiyasi sifatida qo'llab-quvvatlanmaydi")
}

func (a *decAgg) WindowValue(*msqlite.FunctionContext) (driver.Value, error) {
	switch a.kind {
	case aggSum:
		if a.n == 0 {
			return nil, nil
		}
		return a.total().StringFixed(a.scale), nil
	case aggAvg:
		if a.n == 0 {
			return nil, nil
		}
		return a.total().DivRound(decimal.NewFromInt(a.n), a.scale).StringFixed(a.scale), nil
	}
	if !a.has {
		return nil, nil
	}
	return a.bestS, nil
}

func (a *decAgg) Final(*msqlite.FunctionContext) {}
