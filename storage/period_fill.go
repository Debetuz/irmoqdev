package storage

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Harakatsiz davrlarni to'ldirish (2026-09-19; 1C `МетодДополнения`): RegisterPeriodTurnoverQuery.FillGaps.
// Backend'dan mustaqil, faqat matnlar bilan ishlaydi (qiymatlar KO'CHIRILADI — arifmetika yo'q, decimal
// aniqligiga tegilmaydi). Backend FillGaps so'ralganda sahifalash/HideZero'siz to'liq natija va (qoldiq
// so'ralgan bo'lsa) Period == "" "asos" qatorlarini (From'dan oldingi qoldiq) beradi; shu funksiya ularni
// davrlar bo'yicha yoyadi, keyin HideZero va Limit/Offset'ni qo'llaydi.

// MaxFillPeriods — to'ldiriladigan davrlar soni chegarasi (xotira himoyasi).
const MaxFillPeriods = 20000

var zeroTextRe = regexp.MustCompile(`^-?0*(\.0*)?$`)

// IsZeroText — decimal matn nolmi ("0", "0.000", "-0.00", "").
func IsZeroText(s string) bool { return zeroTextRe.MatchString(s) }

// PeriodKeyOf — vaqtning davr kaliti (UTC), SQL kalitlari bilan bir xil ko'rinishda.
func PeriodKeyOf(level string, t time.Time) (string, error) {
	t = t.UTC()
	switch level {
	case PeriodDay:
		return t.Format("2006-01-02"), nil
	case PeriodWeek:
		return t.AddDate(0, 0, -((int(t.Weekday()) + 6) % 7)).Format("2006-01-02"), nil
	case PeriodMonth:
		return t.Format("2006-01"), nil
	case PeriodQuarter:
		return fmt.Sprintf("%d-Q%d", t.Year(), (int(t.Month())-1)/3+1), nil
	case PeriodYear:
		return t.Format("2006"), nil
	}
	return "", fmt.Errorf("storage: davr darajasi %q to'ldirishda qo'llanmaydi", level)
}

// nextPeriodKey — davr kalitidan keyingisi.
func nextPeriodKey(level, key string) (string, error) {
	switch level {
	case PeriodDay, PeriodWeek:
		t, err := time.Parse("2006-01-02", key)
		if err != nil {
			return "", err
		}
		step := 1
		if level == PeriodWeek {
			step = 7
		}
		return t.AddDate(0, 0, step).Format("2006-01-02"), nil
	case PeriodMonth:
		t, err := time.Parse("2006-01", key)
		if err != nil {
			return "", err
		}
		return t.AddDate(0, 1, 0).Format("2006-01"), nil
	case PeriodQuarter:
		var y, q int
		if _, err := fmt.Sscanf(key, "%d-Q%d", &y, &q); err != nil {
			return "", err
		}
		if q == 4 {
			return fmt.Sprintf("%d-Q1", y+1), nil
		}
		return fmt.Sprintf("%d-Q%d", y, q+1), nil
	case PeriodYear:
		t, err := time.Parse("2006", key)
		if err != nil {
			return "", err
		}
		return t.AddDate(1, 0, 0).Format("2006"), nil
	}
	return "", fmt.Errorf("storage: davr darajasi %q to'ldirishda qo'llanmaydi", level)
}

// zeroLike — namunaga o'xshash nol matn ("12.500" -> "0.000", "7" -> "0").
func zeroLike(sample string) string {
	i := strings.IndexByte(sample, '.')
	if i < 0 {
		return "0"
	}
	return "0." + strings.Repeat("0", len(sample)-i-1)
}

func dimsKey(dims map[string]any, names []string) string {
	var b strings.Builder
	for _, n := range names {
		fmt.Fprintf(&b, "%v\x00", dims[n])
	}
	return b.String()
}

// lessDims — o'lchov qiymatlari tartibi (Go tomonida: son — sonli, vaqt — xronologik, qolgani — matn).
func lessDims(a, b map[string]any, names []string) bool {
	for _, n := range names {
		x, y := a[n], b[n]
		switch xv := x.(type) {
		case int64:
			if yv, ok := y.(int64); ok && xv != yv {
				return xv < yv
			}
			continue
		case time.Time:
			if yv, ok := y.(time.Time); ok && !xv.Equal(yv) {
				return xv.Before(yv)
			}
			continue
		}
		xs, ys := fmt.Sprint(x), fmt.Sprint(y)
		if xs != ys {
			return xs < ys
		}
	}
	return false
}

// FillPeriodGaps — RegisterPeriodTurnoverQuery.FillGaps: oraliqdagi (From/To yoki natijadagi eng erta/eng kech
// davr) HAR davr uchun natijadagi har o'lchov guruhi qatorini beradi; harakatsiz davr — kirim/chiqim/aylanma nol,
// qoldiq (so'ralgan bo'lsa) oldingi davr oxiridan ko'chiriladi. Guruh — natijada harakati bor yoki (qoldiq
// so'ralgan bo'lsa) From'dan oldingi qoldig'i nolmas ("asos" qatori) o'lchov kombinatsiyasi. Natija tartibi: davr,
// keyin o'lchovlar (Go tartibi); so'ng HideZero va Limit/Offset.
func FillPeriodGaps(q RegisterPeriodTurnoverQuery, rows []RegisterPeriodTurnoverRow) ([]RegisterPeriodTurnoverRow, error) {
	if q.Period == PeriodRecorder || q.Period == "" {
		return nil, fmt.Errorf("storage: FillGaps davr darajasini talab qiladi (day..year)")
	}
	var base, real []RegisterPeriodTurnoverRow
	for _, r := range rows {
		if r.Period == "" {
			base = append(base, r)
		} else {
			real = append(real, r)
		}
	}
	if len(real) == 0 && len(base) == 0 {
		return nil, nil
	}

	var startKey, endKey string
	var err error
	if q.From != nil {
		if startKey, err = PeriodKeyOf(q.Period, *q.From); err != nil {
			return nil, err
		}
	}
	if q.To != nil {
		if endKey, err = PeriodKeyOf(q.Period, *q.To); err != nil {
			return nil, err
		}
	}
	for _, r := range real {
		if q.From == nil && (startKey == "" || r.Period < startKey) {
			startKey = r.Period
		}
		if q.To == nil && r.Period > endKey {
			endKey = r.Period
		}
	}
	if startKey == "" || endKey == "" || startKey > endKey {
		return nil, nil
	}
	var keys []string
	for k := startKey; k <= endKey; {
		keys = append(keys, k)
		if len(keys) > MaxFillPeriods {
			return nil, fmt.Errorf("storage: FillGaps: davrlar soni %d dan oshdi — oraliqni toraytiring", MaxFillPeriods)
		}
		if k, err = nextPeriodKey(q.Period, k); err != nil {
			return nil, err
		}
	}

	type group struct {
		dims map[string]any
		rows map[string]RegisterPeriodTurnoverRow
		base *RegisterPeriodTurnoverRow
	}
	groups := map[string]*group{}
	var order []string
	get := func(dims map[string]any) *group {
		k := dimsKey(dims, q.Dimensions)
		g, ok := groups[k]
		if !ok {
			g = &group{dims: dims, rows: map[string]RegisterPeriodTurnoverRow{}}
			groups[k] = g
			order = append(order, k)
		}
		return g
	}
	// Namuna matnlar (nol formati): resurs -> har qanday qiymat.
	sample := map[string]string{}
	note := func(m map[string]string) {
		for res, v := range m {
			if _, ok := sample[res]; !ok || strings.Contains(v, ".") {
				sample[res] = v
			}
		}
	}
	for i := range base {
		r := base[i]
		if q.WithBalances && !allZeroText(r.Closing) {
			get(r.Dims).base = &r
		}
		note(r.Closing)
	}
	for _, r := range real {
		get(r.Dims).rows[r.Period] = r
		note(r.Receipt)
		note(r.Opening)
	}
	zero := func(res string) string { return zeroLike(sample[res]) }
	resNames := q.Resources

	var out []RegisterPeriodTurnoverRow
	for _, gk := range order {
		g := groups[gk]
		carry := map[string]string{}
		for _, res := range resNames {
			carry[res] = zero(res)
			if g.base != nil {
				carry[res] = g.base.Closing[res]
			}
		}
		for _, pk := range keys {
			if r, ok := g.rows[pk]; ok {
				out = append(out, r)
				if q.WithBalances {
					for _, res := range resNames {
						carry[res] = r.Closing[res]
					}
				}
				continue
			}
			gap := RegisterPeriodTurnoverRow{Period: pk, Dims: g.dims, Receipt: map[string]string{}, Expense: map[string]string{}, Turnover: map[string]string{}}
			if q.WithBalances {
				gap.Opening, gap.Closing = map[string]string{}, map[string]string{}
			}
			for _, res := range resNames {
				gap.Receipt[res], gap.Expense[res], gap.Turnover[res] = zero(res), zero(res), zero(res)
				if q.WithBalances {
					gap.Opening[res], gap.Closing[res] = carry[res], carry[res]
				}
			}
			out = append(out, gap)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Period != out[j].Period {
			return out[i].Period < out[j].Period
		}
		return lessDims(out[i].Dims, out[j].Dims, q.Dimensions)
	})
	if q.HideZero {
		kept := out[:0]
		for _, r := range out {
			hidden := allZeroText(r.Receipt) && allZeroText(r.Expense)
			if q.WithBalances {
				hidden = hidden && allZeroText(r.Opening)
			}
			if !hidden {
				kept = append(kept, r)
			}
		}
		out = kept
	}
	if q.Offset > 0 {
		if q.Offset >= len(out) {
			return nil, nil
		}
		out = out[q.Offset:]
	}
	if q.Limit > 0 && len(out) > q.Limit {
		out = out[:q.Limit]
	}
	return out, nil
}

func allZeroText(m map[string]string) bool {
	for _, v := range m {
		if !IsZeroText(v) {
			return false
		}
	}
	return true
}

// NextPeriodKeyForTest — testlar uchun: nextPeriodKey'ning ochiq ko'rinishi (oracle to'rini qurish).
func NextPeriodKeyForTest(level, key string) (string, error) { return nextPeriodKey(level, key) }
