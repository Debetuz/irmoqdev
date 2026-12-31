package storage

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// Buxgalteriya registri jamlanmalari (2026-09-19, Ibrohim qarori — registr
// jamlanmalari bilan bir xil falsafa, qarang totals.go).
//
// `totals: {enabled: true}` yoqilgan AccountingRegister uchun `ltotals_<Nom>`
// jadvali yuritiladi: hisob x subconto (kanonik JSON) x OY (UTC, "YYYY-MM") x
// oylik DEBET va KREDIT aylanmasi (alohida ustunlar). Har provodka IKKI "yarim"
// beradi: debet yarim (debit_account + subconto_dt) va kredit yarim
// (credit_account + subconto_ct) — har biri o'z (hisob, subconto, oy) qatoriga
// delta sifatida qo'shiladi. Yangilash harakatlar bilan BIR tranzaksiyada.
//
// Qoldiq va aylanma-saldo generatori BITTA ("yarimlar" manbai): jamlanma faqat
// shu manbaning optimizatsiyasi — chegara oyidan oldingi oylar jamlanmadan,
// qolgani provodkalardan.

// LedgerTotalsSpec — bitta buxgalteriya registrining jamlanma tavsifi.
type LedgerTotalsSpec struct {
	Ledger    string
	Resources []TotalsResource
	// PeriodPrecision — TotalsSpec.PeriodPrecision bilan bir xil ma'noda.
	PeriodPrecision time.Duration
}

// LedgerTotalsDelta — bitta (hisob, subconto, oy) qatoriga qo'shiladigan qiymat.
type LedgerTotalsDelta struct {
	Account  string // hisob ID (UUID matni)
	Subconto string // kanonik JSON (kalitlari tartiblangan)
	Month    string
	Dt, Ct   []decimal.Decimal // Spec.Resources tartibida
	// Count — shu qatorga tegishli "yarimlar" soni deltasi (0 ga tushsa qator o'chadi).
	Count int64
}

// CanonicalSubconto — subconto JSON matnini kanonik ko'rinishga (kalitlar
// tartiblangan, bo'sh joysiz) keltiradi. Bo'sh/nil — "{}".
func CanonicalSubconto(v any) (string, error) {
	var raw string
	switch t := v.(type) {
	case nil:
		return "{}", nil
	case string:
		raw = t
	case []byte:
		raw = string(t)
	default:
		return "", fmt.Errorf("subconto turi kutilmagan: %T", v)
	}
	if strings.TrimSpace(raw) == "" {
		return "{}", nil
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return "", fmt.Errorf("subconto JSON emas: %w", err)
	}
	if len(m) == 0 {
		return "{}", nil
	}
	b, err := json.Marshal(m) // map kalitlari tartiblanadi
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// LedgerDeltas — yozilgan (sign=+1) yoki o'chiriladigan (sign=−1) provodkalardan
// (hisob, subconto, oy) bo'yicha deltalarni hisoblaydi. Har provodka ikki yarim.
func LedgerDeltas(spec LedgerTotalsSpec, recs []Record, sign int) ([]LedgerTotalsDelta, error) {
	index := map[string]*LedgerTotalsDelta{}
	var order []string
	add := func(account, subconto, month string, r Record, debit bool) error {
		key := account + "\x00" + subconto + "\x00" + month
		d, ok := index[key]
		if !ok {
			d = &LedgerTotalsDelta{
				Account: account, Subconto: subconto, Month: month,
				Dt: make([]decimal.Decimal, len(spec.Resources)),
				Ct: make([]decimal.Decimal, len(spec.Resources)),
			}
			index[key] = d
			order = append(order, key)
		}
		for i, res := range spec.Resources {
			v, err := toDecimal(r.Fields[res.Name])
			if err != nil {
				return fmt.Errorf("ledger totals %s: resurs %s: %w", spec.Ledger, res.Name, err)
			}
			// Har qator bazada saqlanadigan (shkalagacha yumaloqlangan) qiymatda — qarang storedValue.
			v = storedValue(res, v).Mul(decimal.NewFromInt(int64(sign)))
			if debit {
				d.Dt[i] = d.Dt[i].Add(v)
			} else {
				d.Ct[i] = d.Ct[i].Add(v)
			}
		}
		d.Count += int64(sign)
		return nil
	}
	for _, r := range recs {
		period, err := periodOf(r.Fields["period"])
		if err != nil {
			return nil, fmt.Errorf("ledger totals %s: %w", spec.Ledger, err)
		}
		if spec.PeriodPrecision > 0 {
			period = period.Round(spec.PeriodPrecision)
		}
		month := TotalsMonthKey(period)
		dt, err := accountOf(r.Fields["debit_account"])
		if err != nil {
			return nil, fmt.Errorf("ledger totals %s: debit_account: %w", spec.Ledger, err)
		}
		ct, err := accountOf(r.Fields["credit_account"])
		if err != nil {
			return nil, fmt.Errorf("ledger totals %s: credit_account: %w", spec.Ledger, err)
		}
		sdt, err := CanonicalSubconto(r.Fields["subconto_dt"])
		if err != nil {
			return nil, fmt.Errorf("ledger totals %s: subconto_dt: %w", spec.Ledger, err)
		}
		sct, err := CanonicalSubconto(r.Fields["subconto_ct"])
		if err != nil {
			return nil, fmt.Errorf("ledger totals %s: subconto_ct: %w", spec.Ledger, err)
		}
		if dt == "" && ct == "" {
			return nil, fmt.Errorf("ledger totals %s: provodkada hisob yöq", spec.Ledger)
		}
		if dt != "" {
			if err := add(dt, sdt, month, r, true); err != nil {
				return nil, err
			}
		}
		if ct != "" {
			if err := add(ct, sct, month, r, false); err != nil {
				return nil, err
			}
		}
	}
	out := make([]LedgerTotalsDelta, len(order))
	for i, k := range order {
		out[i] = *index[k]
	}
	return out, nil
}

// accountOf - "" faqat NULL uçun: balansdan taşqari provodkaning böş tomoni, u yarim bermaydi.
func accountOf(v any) (string, error) {
	switch t := v.(type) {
	case nil:
		return "", nil
	case string:
		if t == "" {
			return "", fmt.Errorf("hisob bo'sh")
		}
		return t, nil
	case []byte:
		return string(t), nil
	default:
		return "", fmt.Errorf("hisob turi kutilmagan: %T", v)
	}
}
