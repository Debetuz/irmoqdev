package businesslogic

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Movement — bitta registr harakati: skript `movements.<Register>.add(...)`
// chaqirganda to'planadigan, hali BAZAGA YOZILMAGAN natija.
//
// Register — metadata.RegisterDef.Name (oddiy, "Ostatka" turidagi registr;
// AccountingRegisterDef/CalculationRegisterDef HOZIRCHA qo'llab-quvvatlanmaydi
// — qarang: doc.go).
//
// Fields — FAQAT skript bergan qiymatlar: registr Dimensions/Resources/
// Attributes'idan validateMovementFields() orqali o'tgan, Go-native
// qiymatlar (decimal maydonlar — canonical MATN, boshqalari o'z Go tipida).
// Muhandislik (engine-implicit) maydonlar — id, recorder_id, recorder_type,
// line_no, period, created_at — ATAYLAB bu yerda YO'Q: ularni PostDocument
// orkestratsiyasi (hali qurilmagan) to'ldiradi, skript ularga tegmaydi.
//
// DIQQAT (Decoupled Engine, 2026-09-05): shu fayl — "core" qatlam. U
// github.com/d5/tengo/v2'ni BEVOSITA IMPORT QILMAYDI (pastdagi
// convertFieldValue faqat *Decimal turini, o'zining shu paketdagi Go
// qiymatini, biladi — Tengo VM/Script/UserFunction mexanikasini emas). Bu
// ATAYLAB shunday: agar kelajakda Tengo boshqa skript motoriga almashtirilsa,
// FAQAT adapter.go (va decimal.go'dagi tengo.Object implementatsiyasi)
// yoziladi/almashtiriladi — shu yerdagi validatsiya qoidalari, testlar bilan
// birga, O'ZGARISHSIZ qoladi. Qarang: doc.go, "Decoupled Engine" bo'limi.
type Movement struct {
	Register string
	Fields   map[string]interface{}
}

// engineImplicitFields — registr jadvalida StorageEngine/PostDocument
// tomonidan avtomatik to'ldiriladigan ustunlar (qarang: storage/postgres/
// ddl.go, registerDDL: colRecorderID, colRecorderType, colLineNo, colPeriod,
// colCreatedAt, va colID). Skript bu nomlardagi maydonni ATAYLAB bera olmaydi
// — bergan taqdirda ham metadata.RegisterDef.Dim/Res/Attr orqali baribir
// "noma'lum maydon" bo'lardi (registr ta'rifida bunday nom bo'lmaydi), lekin
// shu ro'yxat orqali script muallifiga NEGA ekanini aniqroq tushuntiramiz.
var engineImplicitFields = map[string]bool{
	"id":            true,
	"recorder_id":   true,
	"recorder_type": true,
	"line_no":       true,
	"period":        true,
	"created_at":    true,
}

// validateMovementFields — `movements.<Register>.add(fieldsMap)`ga berilgan
// xom fieldsMap'ni registr ta'rifiga (RegisterDef.Dim/Res/Attr) qarab
// tekshiradi va Go-native qiymatlarga aylantiradi. Registr NOMINING o'zi
// (mavjud/mavjud emasligi) BU YERDA emas, adapter.go'dagi movementsNamespace.
// IndexGet()da tekshiriladi — shu funksiya faqat ALLAQACHON topilgan
// *metadata.RegisterDef bilan ishlaydi.
//
// Qoidalar (2026-09-05):
//   - Har bir maydon nomi registr ta'rifidagi Dimensions, Resources yoki
//     Attributes ro'yxatlaridan BIRIDA bo'lishi shart — aks holda xato.
//   - BARCHA Dimensions majburiy berilishi kerak — registr yozuvi to'liq
//     manzilsiz (masalan qaysi tovar) ma'nosiz bo'ladi, va Deterministic
//     Lock Ordering ham to'liq o'lchov to'plamiga tayanadi (qarang:
//     RegisterDef.LockDimensionOrder, metadata/types.go).
//   - KAMIDA BITTA Resource berilishi kerak — resurssiz harakat mantiqsiz
//     (hech narsa harakatlanmagan bo'lar edi).
//   - Attributes — ixtiyoriy.
//   - `movement_kind` MAJBURIY: "receipt" (kirim, qoldiqni oshiradi) yoki
//     "expense" (chiqim, kamaytiradi); resurs qiymati esa kiritilganicha
//     saqlanadi (2026-09-19, loyiha qarori - OneBase namunasi).
//   - decimal maydonlar: skriptdan MATN, BUTUN SON yoki `decimal(...)`
//     qiymati (Decimal turi, decimal.go) sifatida kelishi mumkin — natija
//     har doim canonical matn (decimal.Decimal.String()) sifatida saqlanadi.
//   - enum maydonlar: qiymat FieldDef.Values ro'yxatida bo'lishi shart.
func validateMovementFields(r *metadata.RegisterDef, raw map[string]interface{}) (map[string]interface{}, error) {
	out := make(map[string]interface{}, len(raw))
	seenDims := make(map[string]bool, len(r.Dimensions))
	seenRes := 0

	kindSeen := false
	for name, v := range raw {
		if name == metadata.MovementKindColumn {
			ks, ok := v.(string)
			if !ok || (ks != metadata.MovementReceipt && ks != metadata.MovementExpense) {
				return nil, fmt.Errorf("businesslogic: movements.%s.add: %s %q noto'g'ri — %q yoki %q bo'lishi kerak", r.Name, name, v, metadata.MovementReceipt, metadata.MovementExpense)
			}
			out[name] = ks
			kindSeen = true
			continue
		}
		if engineImplicitFields[name] {
			return nil, fmt.Errorf("businesslogic: movements.%s.add: %q maydonini skript bera olmaydi — buni PostDocument avtomatik to'ldiradi", r.Name, name)
		}

		f, kind, ok := lookupRegisterField(r, name)
		if !ok {
			return nil, fmt.Errorf("businesslogic: movements.%s.add: Register.%s'da %q nomli maydon yo'q (Dimensions/Resources/Attributes ro'yxatlarida topilmadi)", r.Name, r.Name, name)
		}

		if f.IsAnyDocRef() {
			id, docType, err := parseAnyDocRefValue(f, v)
			if err != nil {
				return nil, fmt.Errorf("businesslogic: movements.%s.add: Register.%s.%s: %w", r.Name, r.Name, name, err)
			}
			out[name] = id
			out[name+"_type"] = docType
		} else {
			converted, err := convertFieldValue(f, v)
			if err != nil {
				return nil, fmt.Errorf("businesslogic: movements.%s.add: Register.%s.%s: %w", r.Name, r.Name, name, err)
			}
			out[name] = converted
		}

		switch kind {
		case fieldKindDimension:
			seenDims[name] = true
		case fieldKindResource:
			seenRes++
		}
	}

	if !kindSeen {
		return nil, fmt.Errorf("businesslogic: movements.%s.add: %s berilmagan (%q yoki %q — yo'nalish majburiy)", r.Name, metadata.MovementKindColumn, metadata.MovementReceipt, metadata.MovementExpense)
	}
	for _, d := range r.Dimensions {
		if !seenDims[d.Name] {
			return nil, fmt.Errorf("businesslogic: movements.%s.add: o'lchov %q berilmagan (barcha o'lchovlar majburiy)", r.Name, d.Name)
		}
	}
	if seenRes == 0 {
		return nil, fmt.Errorf("businesslogic: movements.%s.add: kamida bitta resurs qiymati berilishi kerak", r.Name)
	}

	return out, nil
}

type fieldKind int

const (
	fieldKindDimension fieldKind = iota
	fieldKindResource
	fieldKindAttribute
)

func lookupRegisterField(r *metadata.RegisterDef, name string) (metadata.FieldDef, fieldKind, bool) {
	if f, ok := r.Dim(name); ok {
		return f, fieldKindDimension, true
	}
	if f, ok := r.Res(name); ok {
		return f, fieldKindResource, true
	}
	if f, ok := r.Attr(name); ok {
		return f, fieldKindAttribute, true
	}
	return metadata.FieldDef{}, 0, false
}

// parseAnyDocRefValue — P10 (2026-12-02): tarkibiy hujjat havolasini o'qiydi.
// Qo'llab-quvvatlanadigan shakllar: "Document.Sale:<uuid>" yoki {id: "<uuid>", type: "Document.Sale"}.
func parseAnyDocRefValue(f metadata.FieldDef, v interface{}) (id, docType string, err error) {
	switch t := v.(type) {
	case string:
		dt, did, ok := strings.Cut(t, ":")
		if !ok || dt == "" || did == "" {
			return "", "", fmt.Errorf("tarkibiy hujjat havolasi \"Document.<Nom>:<uuid>\" ko'rinishida bo'lishi kerak, olindi: %q", t)
		}
		docType, id = dt, did
	case map[string]interface{}:
		dt, _ := t["type"].(string)
		did, _ := t["id"].(string)
		if dt == "" || did == "" {
			return "", "", fmt.Errorf("tarkibiy hujjat havolasida {id, type} majburiy")
		}
		docType, id = dt, did
	default:
		return "", "", fmt.Errorf("tarkibiy hujjat havolasi matn yoki {id, type} bo'lishi kerak, %T berildi", v)
	}
	kind, dname, ok := strings.Cut(docType, ".")
	if !ok || kind != "Document" || dname == "" || dname == "*" {
		return "", "", fmt.Errorf("noto'g'ri hujjat turi %q (kutilgani \"Document.<Nom>\")", docType)
	}
	if len(f.Refs) > 0 {
		allowed := false
		for _, r := range f.Refs {
			if r == docType {
				allowed = true
				break
			}
		}
		if !allowed {
			return "", "", fmt.Errorf("hujjat turi %q ruxsat etilgan ro'yxatda yo'q (%v)", docType, f.Refs)
		}
	}
	return metadata.CanonicalUUID(id), docType, nil
}

// convertFieldValue — bitta maydon qiymatini (adapter.go'dagi
// mapArgToGo()'dan chiqqan Go-native qiymat: string/int64/bool/*Decimal/...)
// FieldDef.Type'ga mos ravishda tekshiradi va (kerak bo'lsa) kanonik shaklga
// keltiradi.
func convertFieldValue(f metadata.FieldDef, v interface{}) (interface{}, error) {
	if f.Optional && (v == nil || v == "") {
		// Ixtiyoriy maydon bo'sh (2026-12-01): matn — "", qolgan turlar — NULL (document.optionalEmpty bilan bir xil).
		if f.Type == metadata.TypeString {
			return "", nil
		}
		return nil, nil
	}
	if ch, ok := f.RefChartOfCharacteristics(); ok && f.Type == metadata.TypeRef {
		return convertCharsValue(ch, v)
	}
	switch f.Type {
	case metadata.TypeDecimal:
		var d decimal.Decimal
		switch t := v.(type) {
		case string:
			if err := metadata.DecimalTextOK(t); err != nil {
				return nil, err
			}
			dd, err := decimal.NewFromString(t)
			if err != nil {
				return nil, fmt.Errorf("decimal qiymatini o'qib bo'lmadi (%q): %w", t, err)
			}
			d = dd
		case int64:
			d = decimal.NewFromInt(t)
		case *Decimal:
			d = t.Value
		default:
			return nil, fmt.Errorf("decimal maydon uchun matn, butun son yoki decimal(...) qiymati kutilgan edi, %T berildi", v)
		}
		// Maydon aniqligigaça yaxlitlanadi - baza yozişda aynan şunday qiladi (PostgreSQL NUMERIC(p,s), SQLite
		// decimal ustuni: yarimdan yuqoriga). Avval skript bergan ortiqça raqamlar (masalan yaxlitlanmagan böliş:
		// 3.333333, aniqlik 3) qatorda 3.333 bölib saqlanar, jamlanma (totals, ltotals) esa yaxlitlanmagan qiymatdan
		// hisoblanar edi - jamlanma harakatlardan farq qilib, bekor qilgandan keyin ham qoldiq qolardi (2026-12-27 sinovi).
		if f.Precision > 0 {
			d = d.Round(int32(f.Scale))
		}
		return d.String(), nil

	case metadata.TypeInt64:
		i, ok := v.(int64)
		if !ok {
			return nil, fmt.Errorf("int maydon uchun butun son kutilgan edi, %T berildi", v)
		}
		return i, nil

	case metadata.TypeBool:
		b, ok := v.(bool)
		if !ok {
			return nil, fmt.Errorf("bool maydon uchun mantiqiy qiymat kutilgan edi, %T berildi", v)
		}
		return b, nil

	case metadata.TypeTimestamp:
		// Hujjat sarlavhasidagi timestamp maydoni skriptga time.Time bo'lib keladi.
		if t, ok := v.(time.Time); ok {
			if t.IsZero() {
				return nil, fmt.Errorf("bo'sh vaqt berildi")
			}
			return t.UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano), nil
		}
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("matn yoki vaqt kutilgan edi, %T berildi", v)
		}
		if s == "" {
			return nil, fmt.Errorf("bo'sh matn berildi")
		}
		// 1C sanasi zona belgisisiz ("2026-12-05T10:30:00") - IRMOQ "devor soati" sifatida Z bilan (2026-12-07).
		if t, err := time.Parse("2006-01-02T15:04:05", s); err == nil {
			if t.Year() <= 1 {
				if f.Optional {
					return nil, nil
				}
				return nil, fmt.Errorf("bo'sh sana berildi (%s)", s)
			}
			return t.Format("2006-01-02T15:04:05Z"), nil
		}
		return s, nil

	case metadata.TypeString, metadata.TypeRef, metadata.TypeUUID:
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("matn kutilgan edi, %T berildi", v)
		}
		if s == "" {
			return nil, fmt.Errorf("bo'sh matn berildi")
		}
		if err := f.CheckPattern(s); err != nil { // B61
			return nil, err
		}
		// `length:` skript yozgan qiymatda ham (api/coerce.go bilan bir xil: SQLite ustuni çeklamaydi).
		if f.Type == metadata.TypeString && f.Length > 0 {
			if n := len([]rune(s)); n > f.Length {
				return nil, fmt.Errorf("matn juda uzun (%d belgi, ruxsat: %d)", n, f.Length)
			}
		}
		if f.Type != metadata.TypeString {
			s = metadata.CanonicalUUID(s)
		}
		return s, nil

	case metadata.TypeEnum:
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("enum maydon uchun matn kutilgan edi, %T berildi", v)
		}
		for _, allowed := range f.Values {
			if allowed == s {
				return s, nil
			}
		}
		return nil, fmt.Errorf("enum qiymati %q ruxsat etilganlar ro'yxatida yo'q (%v)", s, f.Values)

	default:
		return nil, fmt.Errorf("qo'llab-quvvatlanmaydigan maydon turi: %s", f.Type)
	}
}

// convertCharsValue — ПВХ maydoni qiymati (Tengo xaritasi) -> kanonik JSON matn (kalitlar tartiblangan; decimal — MATN).
// Skript öqigan qiymat (header.specs, section_rows) şu matnning özi: uni boricha qaytarsa ham olinadi.
func convertCharsValue(ch *metadata.ChartOfCharacteristicsDef, v interface{}) (interface{}, error) {
	if s, isText := v.(string); isText {
		dec := json.NewDecoder(strings.NewReader(s))
		dec.UseNumber()
		var m map[string]interface{}
		if err := dec.Decode(&m); err != nil || m == nil {
			return nil, fmt.Errorf("xususiyatlar xarita bo'lishi kerak ({nom: qiymat}), olingan matn: %q", s)
		}
		for name, x := range m {
			n, isNum := x.(json.Number)
			if !isNum {
				continue
			}
			if i, err := n.Int64(); err == nil {
				m[name] = i
			} else {
				m[name] = n.String()
			}
		}
		v = m
	}
	m, ok := v.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("xususiyatlar xarita bo'lishi kerak ({nom: qiymat}), olingan tur: %T", v)
	}
	out := make(map[string]interface{}, len(m))
	for name, raw := range m {
		cf, ok := ch.Characteristic(name)
		if !ok {
			return nil, fmt.Errorf("ChartOfCharacteristics.%s'da %q xususiyati yo'q", ch.Name, name)
		}
		if raw == nil {
			continue
		}
		cv, err := convertFieldValue(cf, raw)
		if err != nil {
			return nil, fmt.Errorf("xususiyat %q: %w", name, err)
		}
		if t, isTime := cv.(time.Time); isTime {
			cv = t.UTC().Format(time.RFC3339Nano)
		}
		out[name] = cv
	}
	b, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}
