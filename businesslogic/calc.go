package businesslogic

import (
	"fmt"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Hisob-kitob registri (CalculationRegister, §9, 2026-10-02) uchun "core" qatlam (Tengo'ni import qilmaydi;
// adapter — calc_adapter.go). Hujjat skripti:
//
//	calculations.Payroll.add({calculation_type: "Salary", period_start: "2026-10-01", period_end: "2026-10-31",
//	                          employee: header.employee, amount: decimal("5000000")})
//	r := calculations.Payroll.evaluate("Overtime", {hours: decimal("10"), rate: decimal("20000")})  // formula
//
// Yozuv BUFERGA tushadi (Movement/Entry/InfoRecord bilan bir xil tamoyil); bazaga posting yozadi. registration_period
// berilmasa PostDocument Input.Period'ini qo'yadi. Hisob-kitob turi — ПВР'dagi tur (siqib chiqarish grafi bilan —
// api'dagi "effective" hisobi).

// CalcEntry — hisob-kitob registriga yoziladigan, hali bazaga yozilmagan yozuv.
type CalcEntry struct {
	Register string
	// Fields — calculation_type, period_start, period_end (time.Time, UTC), ixtiyoriy registration_period,
	// barcha rekvizitlar va resurslar (kanonik qiymatlar; decimal — MATN).
	Fields map[string]interface{}
}

// implicitCalcFields — skript bera olmaydigan (engine to'ldiradigan) ustunlar.
var implicitCalcFields = map[string]bool{"id": true, "recorder_id": true, "recorder_type": true, "line_no": true, "created_at": true}

// parseCalcTime — RFC3339 yoki "2006-01-02" (kun boshi, UTC).
func parseCalcTime(v interface{}) (time.Time, error) {
	switch x := v.(type) {
	case time.Time:
		return x.UTC().Truncate(time.Microsecond), nil
	case string:
		if t, err := time.Parse(time.RFC3339Nano, x); err == nil {
			return t.UTC().Truncate(time.Microsecond), nil
		}
		if t, err := time.Parse("2006-01-02", x); err == nil {
			return t.UTC(), nil
		}
		return time.Time{}, fmt.Errorf("sana %q RFC3339 yoki YYYY-MM-DD bo'lishi kerak", x)
	}
	return time.Time{}, fmt.Errorf("sana matn (RFC3339 yoki YYYY-MM-DD) bo'lishi kerak, olingan tur: %T", v)
}

// validateCalcEntry — `calculations.<Reg>.add(fields)`: calculation_type ПВР'da bor, davr to'g'ri, barcha rekvizit
// va resurslar berilgan, qiymatlar kanonik.
func validateCalcEntry(cr *metadata.CalculationRegisterDef, raw map[string]interface{}) (CalcEntry, error) {
	out := make(map[string]interface{}, len(raw))
	for name, v := range raw {
		if implicitCalcFields[name] {
			return CalcEntry{}, fmt.Errorf("businesslogic: calculations.%s.add: %q maydonini skript bera olmaydi", cr.Name, name)
		}
		switch name {
		case "calculation_type":
			s, ok := v.(string)
			if !ok {
				return CalcEntry{}, fmt.Errorf("businesslogic: calculations.%s.add: calculation_type matn bo'lishi kerak", cr.Name)
			}
			if _, ok := cr.Chart().Type(s); !ok {
				return CalcEntry{}, fmt.Errorf("businesslogic: calculations.%s.add: ChartOfCalculations.%s'da %q hisob-kitob turi yo'q", cr.Name, cr.Chart().Name, s)
			}
			out[name] = s
		case "period_start", "period_end", "registration_period":
			t, err := parseCalcTime(v)
			if err != nil {
				return CalcEntry{}, fmt.Errorf("businesslogic: calculations.%s.add: %s: %w", cr.Name, name, err)
			}
			out[name] = t
		default:
			f, ok := cr.Attr(name)
			if !ok {
				f, ok = cr.Res(name)
			}
			if !ok {
				return CalcEntry{}, fmt.Errorf("businesslogic: calculations.%s.add: CalculationRegister.%s'da %q nomli rekvizit yoki resurs yo'q", cr.Name, cr.Name, name)
			}
			cv, err := convertFieldValue(f, v)
			if err != nil {
				return CalcEntry{}, fmt.Errorf("businesslogic: calculations.%s.add: %s: %w", cr.Name, name, err)
			}
			out[name] = cv
		}
	}
	for _, need := range []string{"calculation_type", "period_start", "period_end"} {
		if _, ok := out[need]; !ok {
			return CalcEntry{}, fmt.Errorf("businesslogic: calculations.%s.add: %q berilmagan", cr.Name, need)
		}
	}
	if out["period_end"].(time.Time).Before(out["period_start"].(time.Time)) {
		return CalcEntry{}, fmt.Errorf("businesslogic: calculations.%s.add: period_end period_start'dan oldin bo'lishi mumkin emas", cr.Name)
	}
	for _, group := range [][]metadata.FieldDef{cr.Attributes, cr.Resources} {
		for _, f := range group {
			if _, ok := out[f.Name]; !ok {
				return CalcEntry{}, fmt.Errorf("businesslogic: calculations.%s.add: %q berilmagan (barcha rekvizit va resurslar majburiy)", cr.Name, f.Name)
			}
		}
	}
	return CalcEntry{Register: cr.Name, Fields: out}, nil
}
