package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Xususiyatlar rejasi (ПВХ, chart_of_characteristics, 2026-10-02): `ref: ChartOfCharacteristics.X` maydoni FK emas —
// dinamik xususiyatlar {nom: qiymat} obyekti sifatida ONA JADVALNING shu maydon nomli ustunida kanonik JSON
// (PostgreSQL JSONB, SQLite matn) bo'lib saqlanadi (klassik "keng EAV jadvali" EMAS — qarang CLAUDE.md "EAV vs ПВХ").
// API: yozishda maydon qiymati JSON obyekt (faqat e'lon qilingan xususiyatlar, har biri o'z turiga mos — decimal MATN),
// o'qishda ham obyekt. Kalitlar tartiblangan (barqaror matn). Skriptda hujjat sarlavhasidagi bunday maydon hozircha
// JSON matn ko'rinishida (kelajak ishi). Qamrov: Catalog, Task, Document sarlavhasi, ma'lumot registri maydonlari.

// coerceCharValues — kiruvchi JSON obyektni xususiyatlar bo'yicha tekshirib, kanonik JSON matnga aylantiradi.
func coerceCharValues(ch *metadata.ChartOfCharacteristicsDef, v any) (string, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return "", fmt.Errorf("xususiyatlar JSON obyekt bo'lishi kerak ({\"nom\": qiymat}), olingan JSON turi: %s", jsonKindOf(v))
	}
	out := make(map[string]any, len(m))
	for name, raw := range m {
		cf, ok := ch.Characteristic(name)
		if !ok {
			return "", fmt.Errorf("ChartOfCharacteristics.%s'da %q xususiyati yo'q", ch.Name, name)
		}
		if raw == nil {
			continue // bo'sh qiymat — xususiyat berilmagan
		}
		cv, err := coerceValue(cf, raw)
		if err != nil {
			return "", fmt.Errorf("xususiyat %q: %w", name, err)
		}
		if t, isTime := cv.(time.Time); isTime {
			cv = t.UTC().Round(time.Microsecond).Format(time.RFC3339Nano)
		}
		out[name] = cv
	}
	b, err := json.Marshal(out) // map kalitlari tartiblanadi — kanonik
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// charFieldNames — maydonlar ichidagi ПВХ maydonlari nomlari.
func charFieldNames(fields []metadata.FieldDef) []string {
	var names []string
	for _, f := range fields {
		if _, ok := f.RefChartOfCharacteristics(); ok && f.Type == metadata.TypeRef {
			names = append(names, f.Name)
		}
	}
	return names
}

// expandChars — ПВХ ustunlari (DB'dan JSON matn) -> JSON obyekt (javob uchun). Yaroqsiz matn — bo'sh obyekt.
func expandChars(m map[string]any, names []string) map[string]any {
	for _, n := range names {
		var raw string
		switch x := m[n].(type) {
		case string:
			raw = x
		case []byte:
			raw = string(x)
		default:
			m[n] = map[string]any{}
			continue
		}
		obj := map[string]any{}
		dec := json.NewDecoder(strings.NewReader(raw))
		dec.UseNumber() // butun son float64 dan ötmasin: 2^53 dan kattasi özgarib ketardi
		if err := dec.Decode(&obj); err != nil || obj == nil {
			obj = map[string]any{}
		}
		m[n] = obj
	}
	return m
}

func expandCharsList(list []map[string]any, names []string) []map[string]any {
	if len(names) == 0 {
		return list
	}
	for _, m := range list {
		expandChars(m, names)
	}
	return list
}

// charFilterCondition — `?<ПВХ maydon>.<xususiyat>=<qiymat>` -> storage.OpJSONHas sharti (tenglik; qiymat xususiyat turiga ko'ra).
func charFilterCondition(known map[string]metadata.FieldDef, field, char, raw string) (storage.Condition, error) {
	f, ok := known[field]
	if !ok {
		return storage.Condition{}, fmt.Errorf("noma'lum maydon %q", field)
	}
	ch, ok := f.RefChartOfCharacteristics()
	if !ok || f.Type != metadata.TypeRef {
		return storage.Condition{}, fmt.Errorf("%q maydoni xususiyatlar rejasiga havola emas", field)
	}
	cf, ok := ch.Characteristic(char)
	if !ok {
		return storage.Condition{}, fmt.Errorf("ChartOfCharacteristics.%s'da %q xususiyati yo'q", ch.Name, char)
	}
	v, err := parseQueryValue(cf, raw)
	if err != nil {
		return storage.Condition{}, err
	}
	if t, isTime := v.(time.Time); isTime {
		v = t.UTC().Format(time.RFC3339Nano)
	}
	return storage.Condition{Column: field, Op: storage.OpJSONHas, Value: [2]any{char, v}}, nil
}
