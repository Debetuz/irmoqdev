package storage

import (
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Registr jamlanmalari ("totals", 2026-09-19, Ibrohim qarori — OneBase namunasi).
//
// `totals: {enabled: true}` yoqilgan balance registr uchun `totals_<Nom>` jadvali
// yuritiladi: o'lchovlar x OY (UTC, "YYYY-MM") x oylik SOF ishorali aylanma
// (receipt = +, expense = −). Yangilash — DELTA (qayta hisob emas): har yozuv
// uchun tegishli (o'lchovlar, oy) qatoriga shu yozuvning ishorali qiymati
// qo'shiladi; Unpost'da o'chiriladigan qatorlar manfiy delta bilan. Hammasi
// harakatlar bilan BIR tranzaksiyada.
//
// Qoldiq generatori BITTA: totals — generator ichidagi optimizatsiya
// (qoldiq = oldingi oylar jamlanmasi + oy "dumi" harakatlardan), alohida yo'l
// emas. Bu fayl backend'dan mustaqil qismni beradi (oy kaliti, delta hisobi).

// TotalsResource — jamlanma resursi: decimal bo'lsa Scale bilan yoziladi.
type TotalsResource struct {
	Name    string
	Decimal bool
	Scale   int32
}

// TotalsSpec — bitta registrning jamlanma tavsifi (metadata'dan olinadi).
type TotalsSpec struct {
	Register   string
	Dimensions []string
	Resources  []TotalsResource
	// PeriodPrecision — backend `period` ustunining aniqligi (PostgreSQL —
	// mikrosekund: nanosekund YUMALOQLANADI). Oy kaliti bazada SAQLANGAN
	// qiymatdan hisoblanishi uchun yozishdan oldin period shu aniqlikka
	// yumaloqlanadi (0 — yumaloqlanmaydi, SQLite: 9 xonali matn).
	PeriodPrecision time.Duration
}

// TotalsState - jamlanma jadvalining iş vaqtidagi holati (2027-01-01). Jamlanma işlab turgan bazada yoqilsa, u
// harakatlardan qayta qurilgunça jadval ÇALA: undan öqilmaydi (qoldiq harakatlardan hisoblanadi) va unga delta ham
// yozilmaydi - aks holda SyncTotals "jadval böş emas" deb uni qurmas, qoldiq esa doimiy notöğri qolar edi. Böş kötargiç -
// tayyor jamlanma.
type TotalsState struct{ v atomic.Int32 }

const (
	totalsReady    = iota // öqiladi, delta yoziladi
	totalsBuilding        // hali qurilmagan: öqilmaydi, delta yozilmaydi
	totalsClosing         // qurildi, Commit ketmoqda: harakat jadvalining qulfini olgan yozuvçi delta yozadi, öqiş hali harakatlardan
)

// NewTotalsState - building: jadval hali harakatlardan qurilmagan.
func NewTotalsState(building bool) *TotalsState {
	s := &TotalsState{}
	if building {
		s.v.Store(totalsBuilding)
	}
	return s
}

// Readable - qoldiq shu jadvaldan öqilsa böladimi.
func (s *TotalsState) Readable() bool { return s == nil || s.v.Load() == totalsReady }

// Writable - harakat bilan birga delta yoziladimi. Yozuvçi buni harakat jadvalining qulfini olgandan KEYIN söraydi.
func (s *TotalsState) Writable() bool { return s == nil || s.v.Load() != totalsBuilding }

// Commit - qayta qurgan tranzaksiyani yakunlaydi (harakat jadvalining qulfi şu tranzaksiyada).
func (s *TotalsState) Commit(commit func() error) error {
	if s.Readable() {
		return commit()
	}
	s.v.Store(totalsClosing)
	if err := commit(); err != nil {
		s.v.Store(totalsBuilding)
		return err
	}
	s.v.Store(totalsReady)
	return nil
}

// TotalsDelta — bitta (o'lchovlar, oy) qatoriga qo'shiladigan ishorali qiymat.
type TotalsDelta struct {
	Dims  []any // Spec.Dimensions tartibida
	Month string
	Res   []decimal.Decimal // Spec.Resources tartibida
	// Count — shu (o'lchovlar, oy) bo'yicha harakatlar SONI deltasi. Qator soni 0
	// ga tushsa jamlanma qatori o'chiriladi: shunda "harakati bo'lmagan kalit"
	// jamlanma yo'lida ham ko'rinmaydi ("lyotda" yo'li bilan bir xil natija).
	Count int64
}

// TotalsMismatch — `check` natijasi: jamlanma harakatlar yig'indisiga mos emas.
type TotalsMismatch struct {
	Register string
	Dims     map[string]any
	Month    string
	Expected map[string]string // harakatlardan hisoblangan
	Actual   map[string]string // jamlanma jadvalidagi (yo'q bo'lsa nil)
	// ExpectedCount/ActualCount — harakatlar soni (jamlanma qatori yo'q bo'lsa 0).
	ExpectedCount int64
	ActualCount   int64
}

// TotalsNullableDim - jamlanma jadvalida bu ölçov NULL bölişi mumkinmi (0.58): ixtiyoriy ölçovning böş qiymati registr
// jadvalidagidek NULL saqlanadi (matnda - ""). Backend kalitni NULL uçun ham noyob qilişi va soliştiruvni NULL'ni
// hisobga olib yozişi şart.
func TotalsNullableDim(f metadata.FieldDef) bool { return f.Optional && f.Type != metadata.TypeString }

// TotalsCountCol — jamlanma jadvalidagi harakatlar soni ustuni.
const TotalsCountCol = "mov_count"

// TotalsStaleKey + <jamlanma jadvali> - irmoq_settings dagi belgi: jadval harakatlarga mos bölmasligi mumkin, SyncTotals uni
// qayta quradi yoki böşatadi.
const TotalsStaleKey = "totals_stale:"

// TotalsMonthKey — UTC oy kaliti "YYYY-MM". Harakat `period`i "devor soati"
// (UI `Z` bilan yozadi), shuning uchun oy foydalanuvchi ko'rgan oy bilan bir xil.
func TotalsMonthKey(t time.Time) string { return t.UTC().Format("2006-01") }

// TotalsMonthStart — oyning birinchi lahzasi (UTC).
func TotalsMonthStart(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// MovementDeltas — registrga yozilgan (yoki o'chiriladigan) qatorlardan (o'lchovlar,
// oy) bo'yicha ishorali deltalarni hisoblaydi. sign: +1 (yozish) yoki −1
// (o'chirish). Qatorlar register jadvalining ustun nomlari bilan (dims, period,
// movement_kind, resurslar). Decimal — shopspring (aniq), float yo'q. Har qator
// qiymati yig'ishdan OLDIN ustun shkalasigacha yumaloqlanadi (storedValue).
func MovementDeltas(spec TotalsSpec, recs []Record, sign int) ([]TotalsDelta, error) {
	type acc struct {
		delta TotalsDelta
	}
	index := map[string]*acc{}
	var order []string
	for _, r := range recs {
		period, err := periodOf(r.Fields["period"])
		if err != nil {
			return nil, fmt.Errorf("totals %s: %w", spec.Register, err)
		}
		kind, _ := r.Fields["movement_kind"].(string)
		var s decimal.Decimal
		switch kind {
		case "receipt":
			s = decimal.NewFromInt(int64(sign))
		case "expense":
			s = decimal.NewFromInt(int64(-sign))
		default:
			return nil, fmt.Errorf("totals %s: movement_kind %q noto'g'ri", spec.Register, kind)
		}
		dims := make([]any, len(spec.Dimensions))
		var key strings.Builder
		for i, d := range spec.Dimensions {
			dims[i] = r.Fields[d]
			fmt.Fprintf(&key, "%v\x00", dims[i])
		}
		if spec.PeriodPrecision > 0 {
			period = period.Round(spec.PeriodPrecision)
		}
		month := TotalsMonthKey(period)
		key.WriteString(month)
		a, ok := index[key.String()]
		if !ok {
			a = &acc{delta: TotalsDelta{Dims: dims, Month: month, Res: make([]decimal.Decimal, len(spec.Resources))}}
			index[key.String()] = a
			order = append(order, key.String())
		}
		for i, res := range spec.Resources {
			v, err := toDecimal(r.Fields[res.Name])
			if err != nil {
				return nil, fmt.Errorf("totals %s: resurs %s: %w", spec.Register, res.Name, err)
			}
			a.delta.Res[i] = a.delta.Res[i].Add(storedValue(res, v).Mul(s))
		}
		a.delta.Count += int64(sign)
	}
	out := make([]TotalsDelta, len(order))
	for i, k := range order {
		out[i] = index[k].delta
	}
	return out, nil
}

// storedValue — resurs qiymati bazada SAQLANADIGAN ko'rinishda (2026-12-19).
// Decimal ustun qatorni shkalagacha yumaloqlab saqlaydi (PostgreSQL
// NUMERIC(p,s), SQLite toDBValue — ikkalasi ham yarimni noldan uzoqqa), demak
// delta ham HAR QATOR bo'yicha shu qiymatdan hisoblanishi shart. Yig'indini
// yumaloqlash (eski xulq) shkaladan ortiq kasrli qiymatlarda jamlanmani
// harakatlar yig'indisidan ajratardi (0.004 + 0.004: qatorlar 0.00 + 0.00,
// jamlanma 0.01), Unpost esa bazadagi qatorlardan hisoblangani uchun buni
// qoplamasdi. Butun son resurs o'zgarishsiz.
func storedValue(res TotalsResource, v decimal.Decimal) decimal.Decimal {
	if res.Decimal {
		return v.Round(res.Scale)
	}
	return v
}

func periodOf(v any) (time.Time, error) {
	switch t := v.(type) {
	case time.Time:
		return t, nil
	case string:
		p, err := time.Parse(time.RFC3339Nano, t)
		if err != nil {
			return time.Time{}, fmt.Errorf("period %q RFC3339 emas: %w", t, err)
		}
		return p, nil
	default:
		return time.Time{}, fmt.Errorf("period turi kutilmagan: %T", v)
	}
}

func toDecimal(v any) (decimal.Decimal, error) {
	switch t := v.(type) {
	case decimal.Decimal:
		return t, nil
	case string:
		return decimal.NewFromString(t)
	case int64:
		return decimal.NewFromInt(t), nil
	case int:
		return decimal.NewFromInt(int64(t)), nil
	case nil:
		return decimal.Zero, nil
	default:
		return decimal.Decimal{}, fmt.Errorf("son turi kutilmagan: %T", v)
	}
}

// FormatTotalsValue — deltani ustun shkalasi bilan matnga aylantiradi (decimal —
// StringFixed(scale), butun — "%d"): jamlanma qiymatlari doim kanonik shaklda.
func FormatTotalsValue(res TotalsResource, d decimal.Decimal) string {
	if res.Decimal {
		return d.StringFixed(res.Scale)
	}
	return d.StringFixed(0)
}
