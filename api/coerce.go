package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/metadata"
)

// coerceFields — JSON'dan kelgan xom qiymatlar xaritasini (decodeJSONFields
// — sonlar json.Number sifatida) storage.Record.Fields kutgan Go-native
// qiymatlarga aylantiradi, FieldDef.Type bo'yicha:
//
//	TypeDecimal              -> JSON MATN ("123.45") kutiladi, string qoladi
//	                             (AGENTS.md rule 1'ning HTTP chegarasidagi
//	                             davomi: JSON SON — hatto "123.45" ko'rinsa
//	                             ham — bu yerda ATAYLAB rad etiladi, aks
//	                             holda mijoz float64 IEEE-754 aniqlik
//	                             yo'qotishini JSON marshal qilishdan OLDIN
//	                             qilgan bo'lishi mumkin edi — buni Go
//	                             darajasida keyin ushlab bo'lmaydi).
//	TypeInt64                -> JSON SON (json.Number), butun son bo'lishi
//	                             shart (kasr qismi bo'lsa — xato).
//	TypeBool                 -> JSON bool.
//	TypeTimestamp             -> JSON MATN, RFC3339 (yoki RFC3339Nano).
//	TypeString/UUID/Ref/Enum -> JSON matn.
//
// known — maydon nomi -> FieldDef xaritasi (chaqiruvchi CatalogDef.Attr,
// DocumentDef.Header va h.k. orqali oldindan tuzadi). Noma'lum kalit —
// darhol xato (AI/mijoz tipografik xatosini yashirmaslik uchun — document
// paketidagi errUnknownField bilan bir xil falsafa).
//
// Bazaga yoziladigan qiymatlar: decimal maydon xonasigaça yaxlitlanadi (javob, before_write va bazada bitta son), majburiy
// matnda faqat böş joy bölsa - "töldirilmagan", vaqt mikrosekundgaça (O24: PostgreSQL şunça saqlaydi, SQLite - berilganini). Registr
// yozuvi uçun - coerceKeyFields, bazaga yozilmaydigan işlov parametrlari uçun - coerceParams.
func coerceFields(known map[string]metadata.FieldDef, raw map[string]any) (map[string]any, error) {
	out, err := coerceKeyFields(known, raw)
	for name, v := range out {
		if t, ok := v.(time.Time); ok {
			out[name] = t.Round(time.Microsecond) // kelişuv izi (printValue) bilan bir xil
		}
	}
	return out, err
}

// coerceKeyFields - coerceFields, lekin vaqt berilganiça qoladi: u registr kaliti bölişi mumkin, kalit esa keyin aynan şu qiymat bilan
// qidiriladi.
func coerceKeyFields(known map[string]metadata.FieldDef, raw map[string]any) (map[string]any, error) {
	out, err := coerceParams(known, raw)
	if err != nil {
		return nil, err
	}
	for name, v := range out {
		f := known[name]
		if f.OnlySpaces(v) {
			return nil, &document.FieldError{Field: name, Reason: document.ReasonRequired, Err: fmt.Errorf("maydon %q: faqat böş joy yozilgan", name)}
		}
		if s, ok := v.(string); ok && f.Type == metadata.TypeDecimal {
			if !f.DecimalFits(s) {
				return nil, &document.FieldError{Field: name, Reason: document.ReasonInvalid, Err: fmt.Errorf("maydon %q: %s juda katta - butun qismi %d xonadan oşmasin", name, s, f.Precision-f.Scale)}
			}
			out[name] = f.RoundDecimal(s)
		}
	}
	return out, nil
}

// coerceParams - faqat turga ögiriş (işlov parametrlari: ajratuvçi belgi sifatida böş joy ham qiymat).
func coerceParams(known map[string]metadata.FieldDef, raw map[string]any) (map[string]any, error) {
	out := make(map[string]any, len(raw))
	for name, v := range raw {
		f, ok := known[name]
		if !ok {
			return nil, fmt.Errorf("noma'lum maydon %q", name)
		}
		if f.Formula != nil {
			continue // hisoblanadigan maydon (2026-12-07): qiymatni server hisoblaydi, mijoznikiga qaralmaydi
		}
		if f.Optional && f.Type != metadata.TypeString && (v == nil || v == "") {
			out[name] = nil // ixtiyoriy maydon bo'sh — NULL (2026-12-01, O5)
			continue
		}
		cv, err := coerceValue(f, v)
		if err != nil {
			fe := &document.FieldError{Field: name, Reason: document.ReasonInvalid, Err: fmt.Errorf("maydon %q: %w", name, err)}
			var long *tooLongError
			if errors.As(err, &long) {
				fe.Reason, fe.Max = document.ReasonTooLong, long.max
			}
			return nil, fe
		}
		out[name] = cv
	}
	return out, nil
}

// tooLongError - matn maydon uzunligidan oşgan.
type tooLongError struct{ n, max int }

func (e *tooLongError) Error() string {
	return fmt.Sprintf("matn juda uzun (%d belgi, ruxsat: %d)", e.n, e.max)
}

// missingField - majburiy maydon berilmagan.
func missingField(group, object, field string) error {
	return &document.FieldError{Group: group, Object: object, Field: field, Reason: document.ReasonRequired, Err: fmt.Errorf("maydon %q berilmagan", field)}
}

func coerceValue(f metadata.FieldDef, v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	if ch, ok := f.RefChartOfCharacteristics(); ok && f.Type == metadata.TypeRef {
		return coerceCharValues(ch, v)
	}
	switch f.Type {
	case metadata.TypeDecimal:
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("decimal — JSON MATN sifatida berilishi shart (masalan \"123.45\"), olingan JSON turi: %s", jsonKindOf(v))
		}
		if err := metadata.DecimalTextOK(s); err != nil { // "1e30000000" kabi qiymat serverni band qilmasin
			return nil, fmt.Errorf("decimal qiymat qabul qilinmadi: %w", err)
		}
		if _, err := decimal.NewFromString(s); err != nil {
			return nil, fmt.Errorf("decimal matn sifatida tahlil qilinmadi (%q): %w", s, err)
		}
		return s, nil

	case metadata.TypeInt64:
		n, ok := v.(json.Number)
		if !ok {
			return nil, fmt.Errorf("int — JSON SON sifatida berilishi shart, olingan JSON turi: %s", jsonKindOf(v))
		}
		i, err := n.Int64()
		if err != nil {
			return nil, fmt.Errorf("butun songa aylantirib bo'lmadi (%q): %w", n.String(), err)
		}
		return i, nil

	case metadata.TypeBool:
		b, ok := v.(bool)
		if !ok {
			return nil, fmt.Errorf("bool kutilgandi, olingan JSON turi: %s", jsonKindOf(v))
		}
		return b, nil

	case metadata.TypeTimestamp:
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("timestamp — JSON MATN (RFC3339) sifatida berilishi shart, olingan JSON turi: %s", jsonKindOf(v))
		}
		// UTC'ga keltiriladi (2026-12-27 sinovi): baza vaqtni UTC'da saqlaydi, sana tekşiruvlari (taqiqlaş sanasi,
		// orqa sana huquqi) esa kun-oy-yilni qiymatning öz mintaqasida olardi. "2026-02-01T01:00:00+05:00" tekşiruvda
		// 1-fevral, bazada 31-yanvar 20:00 bölib, yopilgan davrga yozilar edi.
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			if t2, err2 := time.Parse(time.RFC3339Nano, s); err2 == nil {
				return t2.UTC(), nil
			}
			return nil, fmt.Errorf("RFC3339 sana/vaqt sifatida tahlil qilinmadi (%q): %w", s, err)
		}
		return t.UTC(), nil

	case metadata.TypeString, metadata.TypeUUID, metadata.TypeRef:
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("matn kutilgandi, olingan JSON turi: %s", jsonKindOf(v))
		}
		if err := metadata.CheckText(s); err != nil {
			return nil, err
		}
		if f.Type != metadata.TypeString || f.Format == metadata.FormatImage { // uzunlikdan oldin: qavsli yozuv 38 belgi
			s = metadata.CanonicalUUID(s)
		}
		if err := f.CheckPattern(s); err != nil { // B61: pattern (faqat string maydonda e'lon qilinadi)
			return nil, err
		}
		// `length:` ikkala bazada bir xil tekşiriladi (2026-12-27 sinovi): PostgreSQL VARCHAR(n) uzun qiymatni rad
		// etadi, SQLite ustuni esa çeklamaydi - u yerda 5000 belgi length: 50 maydonga saqlanar, keyin bazani
		// PostgreSQL'ga köçiriş "value too long" bilan toxtar edi. Richtext pastda tozalangandan keyin sanaladi.
		if f.Type == metadata.TypeString && f.Format != metadata.FormatRichText && f.Length > 0 {
			if n := len([]rune(s)); n > f.Length {
				return nil, &tooLongError{n: n, max: f.Length}
			}
		}
		switch f.Format { // B69
		case metadata.FormatImage:
			if s != "" && !uuidRe.MatchString(s) {
				return nil, fmt.Errorf("rasm identifikatori noto'g'ri: %q", s)
			}
		case metadata.FormatRichText:
			s = sanitizeRichText(s)
			if f.Length > 0 && len([]rune(s)) > f.Length {
				return nil, &tooLongError{n: len([]rune(s)), max: f.Length}
			}
		}
		return s, nil

	case metadata.TypeEnum:
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("matn (enum) kutilgandi, olingan JSON turi: %s", jsonKindOf(v))
		}
		valid := false
		for _, allowed := range f.Values {
			if allowed == s {
				valid = true
				break
			}
		}
		if !valid {
			return nil, fmt.Errorf("%q — ruxsat etilmagan qiymat (mumkin bo'lganlar: %v)", s, f.Values)
		}
		return s, nil

	default:
		return nil, fmt.Errorf("noma'lum DataType: %v", f.Type)
	}
}

func jsonKindOf(v any) string {
	switch v.(type) {
	case string:
		return "matn"
	case json.Number:
		return "son"
	case bool:
		return "bool"
	case []any:
		return "massiv"
	case map[string]any:
		return "obyekt"
	case nil:
		return "null"
	default:
		return fmt.Sprintf("%T", v)
	}
}

// fieldMap — FieldDef ro'yxatini nom->FieldDef xaritasiga aylantiradi
// (coerceFields uchun qulaylik).
func fieldMap(fields []metadata.FieldDef) map[string]metadata.FieldDef {
	m := make(map[string]metadata.FieldDef, len(fields))
	for _, f := range fields {
		m[f.Name] = f
	}
	return m
}
