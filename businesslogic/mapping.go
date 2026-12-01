package businesslogic

import (
	"fmt"

	"github.com/d5/tengo/v2"
	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Ko'p hisoblar rejasi (Multi-COA) tarjimasi — runtime (2026-10-02, ChartOfAccountsMappingDef). Manba provodka
// (SourceChart hisoblari) nishon rejadagi (TargetChart) provodkaga tarjima qilinadi:
//
//   - debet va kredit hisoblari mapping bo'yicha (N:1) nishon hisobga o'tadi, subkonto va resurslar o'zgarishsiz;
//   - agar debet (yoki, u skriptsiz bo'lsa, kredit) tomonining mapping yozuvida Tengo skripti bo'lsa, u ishlaydi:
//     global'lar `entry` (xarita: period, recorder_id, recorder_type, debit, credit — manba hisob NOMLARI,
//     debit_target, credit_target — standart tarjima, subconto_dt, subconto_ct, resurslar — Decimal),
//     `emit({...})` (nishon provodka: debit, credit [nishon hisob NOMI], subconto_dt/subconto_ct, resurslar —
//     berilmaganlari entry'dan olinadi; bir necha marta chaqirish — bo'lish), `decimal`, `reject`.
//     Skript emit chaqirmasa — standart tarjima ishlatiladi.
//
// Nishon hisoblar faqat barg (leaf) bo'lishi kerak. Bazaga yozilmaydi — natija chaqiruvchiga qaytadi.

// TranslatedEntry — tarjima qilingan provodka (nishon rejada).
type TranslatedEntry struct {
	Debit, Credit             string // nishon hisob NOMLARI
	SubcontoDt                map[string]string
	SubcontoCt                map[string]string
	Resources                 map[string]string // resurs -> kanonik decimal MATN
	FromScript                bool
	SourceDebit, SourceCredit string
}

// TranslateInput — bitta manba provodka.
type TranslateInput struct {
	Period, RecorderID, RecorderType string
	Debit, Credit                    string // manba hisob NOMLARI (oldindan belgilangan)
	SubcontoDt, SubcontoCt           map[string]string
	Resources                        map[string]string // resurs -> decimal MATN
}

func leafTarget(chart *metadata.ChartOfAccountsDef, name string) error {
	a, ok := chart.Account(name)
	if !ok {
		return fmt.Errorf("nishon rejada %q hisob yo'q", name)
	}
	if a.IsGroup {
		return fmt.Errorf("nishon hisob %q guruh — provodka faqat barg hisobga yoziladi", name)
	}
	return nil
}

// TranslateEntry — mapping bo'yicha bitta provodkani tarjima qiladi.
func TranslateEntry(m *metadata.ChartOfAccountsMappingDef, in TranslateInput) ([]TranslatedEntry, error) {
	return TranslateEntryWith(nil, m, in)
}

// TranslateEntryWith — reg berilsa mapping skripti sxemaning umumiy modullarini ko'radi (2026-12-01, O5).
func TranslateEntryWith(reg *metadata.SchemaRegistry, m *metadata.ChartOfAccountsMappingDef, in TranslateInput) ([]TranslatedEntry, error) {
	dm, ok := m.TargetFor(in.Debit)
	if !ok {
		return nil, fmt.Errorf("debet hisob %q mapping'da yo'q", in.Debit)
	}
	cm, ok := m.TargetFor(in.Credit)
	if !ok {
		return nil, fmt.Errorf("kredit hisob %q mapping'da yo'q", in.Credit)
	}
	dt, _ := dm.Target()
	ct, _ := cm.Target()
	if dt == nil || ct == nil {
		return nil, fmt.Errorf("mapping nishon hisobi hal qilinmagan")
	}
	def := TranslatedEntry{Debit: dt.Name, Credit: ct.Name, SubcontoDt: in.SubcontoDt, SubcontoCt: in.SubcontoCt, Resources: in.Resources, SourceDebit: in.Debit, SourceCredit: in.Credit}
	script := dm.TengoScript
	if script == "" {
		script = cm.TengoScript
	}
	if script == "" {
		return []TranslatedEntry{def}, nil
	}

	// --- skript ---
	entry := map[string]interface{}{
		"period": in.Period, "recorder_id": in.RecorderID, "recorder_type": in.RecorderType,
		"debit": in.Debit, "credit": in.Credit, "debit_target": dt.Name, "credit_target": ct.Name,
		"subconto_dt": toIface(in.SubcontoDt), "subconto_ct": toIface(in.SubcontoCt),
	}
	for k, v := range in.Resources {
		d, err := parseDecimalText(v)
		if err != nil {
			return nil, fmt.Errorf("resurs %q: %w", k, err)
		}
		entry[k] = &Decimal{Value: d}
	}
	var out []TranslatedEntry
	emit := &tengo.UserFunction{Name: "emit", Value: func(args ...tengo.Object) (tengo.Object, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("emit({...}) 1 ta argument talab qiladi, %d ta berildi", len(args))
		}
		raw, err := mapArgToGo(args[0])
		if err != nil {
			return nil, fmt.Errorf("emit: %w", err)
		}
		te := TranslatedEntry{Debit: def.Debit, Credit: def.Credit, SubcontoDt: in.SubcontoDt, SubcontoCt: in.SubcontoCt, Resources: map[string]string{}, FromScript: true, SourceDebit: in.Debit, SourceCredit: in.Credit}
		for k, v := range in.Resources {
			te.Resources[k] = v
		}
		for k, v := range raw {
			switch k {
			case "debit", "credit":
				s, ok := v.(string)
				if !ok {
					return nil, fmt.Errorf("emit: %s — nishon hisob NOMI (matn) bo'lishi kerak", k)
				}
				if err := leafTarget(m.TargetChart(), s); err != nil {
					return nil, fmt.Errorf("emit: %s: %w", k, err)
				}
				if k == "debit" {
					te.Debit = s
				} else {
					te.Credit = s
				}
			case "subconto_dt", "subconto_ct":
				sm, err := stringMap(v)
				if err != nil {
					return nil, fmt.Errorf("emit: %s: %w", k, err)
				}
				if k == "subconto_dt" {
					te.SubcontoDt = sm
				} else {
					te.SubcontoCt = sm
				}
			default:
				if _, known := in.Resources[k]; !known {
					return nil, fmt.Errorf("emit: noma'lum maydon %q (debit, credit, subconto_dt, subconto_ct yoki resurs)", k)
				}
				d, ok := decimalFromObjectValue(v)
				if !ok {
					return nil, fmt.Errorf("emit: resurs %q — decimal (yoki decimal matn) bo'lishi kerak", k)
				}
				te.Resources[k] = d
			}
		}
		out = append(out, te)
		return tengo.UndefinedValue, nil
	}}
	s := newScript(reg, script)
	for name, v := range map[string]interface{}{"entry": entry, "emit": emit, "decimal": NewDecimalConstructor(), "reject": newRejectFunction()} {
		if err := s.Add(name, v); err != nil {
			return nil, fmt.Errorf("mapping skripti: %s global'i: %w", name, err)
		}
	}
	if _, err := runScript(nil, s, ScriptTimeout); err != nil {
		return nil, fmt.Errorf("mapping skripti: %w", err)
	}
	if len(out) == 0 {
		return []TranslatedEntry{def}, nil
	}
	return out, nil
}

func toIface(m map[string]string) map[string]interface{} {
	out := make(map[string]interface{}, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func stringMap(v interface{}) (map[string]string, error) {
	m, ok := v.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("xarita bo'lishi kerak")
	}
	out := make(map[string]string, len(m))
	for k, x := range m {
		s, ok := x.(string)
		if !ok {
			return nil, fmt.Errorf("%q qiymati matn bo'lishi kerak", k)
		}
		out[k] = s
	}
	return out, nil
}

func parseDecimalText(s string) (decimal.Decimal, error) {
	d, err := decimal.NewFromString(s)
	if err != nil {
		return decimal.Decimal{}, fmt.Errorf("decimal matn sifatida tahlil qilinmadi (%q): %w", s, err)
	}
	return d, nil
}

// decimalFromObjectValue — Decimal obyekti yoki decimal MATN -> kanonik matn (float qabul qilinmaydi).
func decimalFromObjectValue(v interface{}) (string, bool) {
	switch x := v.(type) {
	case *Decimal:
		return x.Value.String(), true
	case string:
		if _, err := decimal.NewFromString(x); err == nil {
			return x, true
		}
	}
	return "", false
}
