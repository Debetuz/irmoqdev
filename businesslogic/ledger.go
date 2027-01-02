package businesslogic

import (
	"fmt"
	"sort"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Ushbu fayl — Buxgalteriya provodkasi (double-entry) uchun "core" qatlam
// (movement.go'ga to'g'ridan-to'g'ri mos keluvchi tengdosh, 2026-09-05,
// Bosqich B). Xuddi movement.go kabi, bu yer ham github.com/d5/tengo/v2'ni
// BEVOSITA IMPORT QILMAYDI — faqat oddiy Go qiymatlar (mapArgToGo'dan
// chiqqan) bilan ishlaydi. Tengo'ga tegishli qism — `entries.<Ledger>.add`
// adapteri — ATAYLAB adapter.go'da (qarang: shu fayldagi "entries" bo'limi).

// Entry — bitta provodka: skript `entries.<Ledger>.add(...)` chaqirganda
// to'planadigan, hali BAZAGA YOZILMAGAN natija.
//
// Ledger — metadata.AccountingRegisterDef.Name.
//
// DebitAccount/CreditAccount — hisobning o'qiladigan ko'rinishi
// (AccountInfo.Ref(): oldindan belgilangan bo'lsa nomi, dasturda qo'shilgan
// bo'lsa kodi); DebitAccountID/CreditAccountID — bazadagi UUID (2026-09-18,
// hisoblar rejasi 1C modeli — qarang accounts.go). Har ikki hisob mavjud,
// LEAF (IsGroup=false) va faol bo'lishi validateEntryFields()da tekshiriladi. Balansdan taşqari hisob provodkasida bitta
// tomon böş bölişi mumkin: nomi ham, ID si ham "".
//
// SubcontoDt/SubcontoCt — mos hisobning RequiredSubcontoDefs() tartibidagi
// HAR bir subconto turi uchun aniq bitta qiymat (ref identifikatori, matn) —
// kalitlar SubcontoTypeDef.Name, qiymatlar esa haqiqiy Catalog/Document
// yozuvining identifikatori (masalan uuid yoki string ID). DIQQAT: bu yerda
// (dimension'lar bilan bir xil tarzda, qarang movement.go) qiymat FAQAT
// bo'sh bo'lmagan matn ekanligi tekshiriladi — u ko'rsatgan yozuv HAQIQATDA
// mavjudligini (FK) tekshirish BU QATLAM vazifasi emas (registr Dimension
// Ref maydonlari bilan bir xil intizom — qarang movement.go,
// convertFieldValue, TypeRef holati).
//
// Fields — Resources (BARCHASI majburiy — dimension'siz, "kamida bittasi
// yetarli" qoidasi bu yerda YO'Q, chunki provodkaning o'zi ikkita aniq
// hisob orasida va barcha e'lon qilingan resurslar — masalan amount —
// har doim ma'noli) va Attributes (ixtiyoriy) — convertFieldValue() orqali
// tekshirilgan, Go-native qiymatlar.
type Entry struct {
	Ledger          string
	DebitAccount    string
	CreditAccount   string
	DebitAccountID  string
	CreditAccountID string
	SubcontoDt      map[string]string
	SubcontoCt      map[string]string
	Fields          map[string]interface{}
}

// implicitEntryFields — engineImplicitFields'ning AccountingRegister uchun
// tengdoshi (qarang movement.go) — "debit"/"credit"/"subconto_dt"/
// "subconto_ct" bu yerga KIRMAYDI: ular skriptning o'zi BERISHI SHART bo'lgan
// (ixtiyoriy emas, engine to'ldiradigan) maxsus kalitlar, shuning uchun
// alohida (extractAccount/extractSubconto) validatsiya qilinadi.
var implicitEntryFields = map[string]bool{
	"id":            true,
	"recorder_id":   true,
	"recorder_type": true,
	"line_no":       true,
	"period":        true,
	"created_at":    true,
}

// validateEntryFields — `entries.<Ledger>.add(fieldsMap)`ga berilgan xom
// fieldsMap'ni AccountingRegisterDef ta'rifiga qarab tekshiradi va Go-native
// Entry'ga aylantiradi. Registr nomining o'zi (mavjud/mavjud emasligi) BU
// YERDA emas, adapter.go'dagi entriesNamespace.IndexGet()da tekshiriladi.
//
// Qoidalar (2026-09-05):
//   - "debit" va "credit" — MAJBURIY, har ikkisi ham AccountingRegisterDef.
//     Chart()'dagi mavjud, LEAF, faol hisob nomi (matn) bo'lishi kerak.
//   - DIQQAT: debit == credit (bir xil hisob ikkala tomonda) TAQIQLANMAYDI.
//     Bu — ATAYLAB qaror: ba'zi haqiqiy buxgalteriya holatlarida (masalan
//     bitta GL hisob ichida subconto darajasida ko'chirish) bu qonuniy
//     amaliyot; buni Go kodida taqiqlash — AGENTS.md qoida 3'ga zid,
//     hardcoded, mamlakat/biznesga xos qoida bo'lar edi. Agar kerak bo'lsa,
//     bu tekshiruv skriptning o'zida (`reject(...)`) qo'shilishi mumkin.
//   - "subconto_dt"/"subconto_ct" — mos hisob (debit/credit)ning
//     RequiredSubcontoDefs()i BO'SH bo'lmasa MAJBURIY, va aynan O'SHA
//     to'plamga (ortiqcha ham, kam ham emas) mos bo'lishi kerak. Hisob
//     hech qanday subconto talab qilmasa — bu kalit umuman berilmasligi
//     yoki bo'sh map bo'lishi kerak.
//   - Resources — BARCHASI majburiy (movement.go'dagi "kamida bittasi
//     yetarli"dan farqli — qarang Entry doc-comment).
//   - Attributes — ixtiyoriy.
//   - Yuqoridagilardan tashqari har qanday noma'lum kalit — xato.
//
// Rejada balansdan taşqari hisob (`off_balance`) bölsa bitta tomon böş qolişi mumkin - checkEntrySides.
func validateEntryFields(ar *metadata.AccountingRegisterDef, raw map[string]interface{}, resolve AccountResolver) (Entry, error) {
	hasDebit, hasCredit := true, true
	if ar.Chart().HasOffBalance() {
		hasDebit, hasCredit = sideGiven(raw["debit"]), sideGiven(raw["credit"])
		if !hasDebit && !hasCredit {
			return Entry{}, &EntrySidesError{Ledger: ar.Name, Reason: EntryNoAccount}
		}
	}
	var debitAcc, creditAcc AccountInfo
	var err error
	if hasDebit {
		if debitAcc, err = extractAccount(ar, raw, "debit", resolve); err != nil {
			return Entry{}, err
		}
	}
	if hasCredit {
		if creditAcc, err = extractAccount(ar, raw, "credit", resolve); err != nil {
			return Entry{}, err
		}
	}
	if err := checkEntrySides(ar.Name, debitAcc, creditAcc, hasDebit, hasCredit); err != nil {
		return Entry{}, err
	}

	// Böş tomonning subkontosi ham böş: AccountInfo{} heç narsa talab qilmaydi.
	subDt, err := extractSubconto(ar, raw, "subconto_dt", debitAcc)
	if err != nil {
		return Entry{}, err
	}
	subCt, err := extractSubconto(ar, raw, "subconto_ct", creditAcc)
	if err != nil {
		return Entry{}, err
	}

	handled := map[string]bool{
		"debit": true, "credit": true,
		"subconto_dt": true, "subconto_ct": true,
	}

	out := make(map[string]interface{}, len(raw))
	for name, v := range raw {
		if handled[name] {
			continue
		}
		if implicitEntryFields[name] {
			return Entry{}, fmt.Errorf("businesslogic: entries.%s.add: %q maydonini skript bera olmaydi — buni PostDocument avtomatik to'ldiradi", ar.Name, name)
		}

		if f, ok := ar.Res(name); ok {
			converted, cerr := convertFieldValue(f, v)
			if cerr != nil {
				return Entry{}, fmt.Errorf("businesslogic: entries.%s.add: Resource.%s: %w", ar.Name, name, cerr)
			}
			out[name] = converted
			continue
		}
		if f, ok := ar.Attr(name); ok {
			converted, cerr := convertFieldValue(f, v)
			if cerr != nil {
				return Entry{}, fmt.Errorf("businesslogic: entries.%s.add: Attribute.%s: %w", ar.Name, name, cerr)
			}
			out[name] = converted
			continue
		}
		return Entry{}, fmt.Errorf("businesslogic: entries.%s.add: AccountingRegister.%s'da %q nomli maydon yo'q (Resources/Attributes ro'yxatlarida topilmadi)", ar.Name, ar.Name, name)
	}

	for _, r := range ar.Resources {
		if _, ok := out[r.Name]; !ok {
			return Entry{}, fmt.Errorf("businesslogic: entries.%s.add: resurs %q berilmagan (barcha resurslar majburiy)", ar.Name, r.Name)
		}
	}

	return Entry{
		Ledger:          ar.Name,
		DebitAccount:    debitAcc.Ref(),
		CreditAccount:   creditAcc.Ref(),
		DebitAccountID:  debitAcc.ID,
		CreditAccountID: creditAcc.ID,
		SubcontoDt:      subDt,
		SubcontoCt:      subCt,
		Fields:          out,
	}, nil
}

// EntrySidesError sabablari.
const (
	EntryNoAccount = "no_account" // ikkala tomon ham böş
	EntryOneSide   = "one_side"   // balans hisobi yolğiz: ikkinçi hisob kerak
	EntryMixed     = "mixed"      // balans hisobi balansdan taşqari hisob bilan
)

// EntrySidesError - provodka tomonlari notöğri: hisobni foydalanuvçi hujjatda tanlagan bölişi mumkin, şuning uçun kodlar
// alohida beriladi (api: `entry_sides`).
type EntrySidesError struct {
	Ledger  string
	Reason  string
	Account string // balans hisobining kodi
	Other   string // mixed: balansdan taşqari hisobning kodi
}

func (e *EntrySidesError) Error() string {
	switch e.Reason {
	case EntryNoAccount:
		return fmt.Sprintf("businesslogic: entries.%s.add: \"debit\" ham, \"credit\" ham berilmagan - kamida bittasi kerak", e.Ledger)
	case EntryOneSide:
		return fmt.Sprintf("businesslogic: entries.%s.add: %s - balans hisobi, provodkada ikkala tomon ham kerak (bitta tomon faqat balansdan taşqari hisobda)", e.Ledger, e.Account)
	}
	return fmt.Sprintf("businesslogic: entries.%s.add: %s - balans hisobi, %s esa balansdan taşqari: ular bitta provodkada bölmaydi", e.Ledger, e.Account, e.Other)
}

// sideGiven - provodka tomoni berilganmi: hujjatdagi tanlanmagan hisob undefined yoki "" bölib keladi.
func sideGiven(v interface{}) bool { return v != nil && v != "" }

// CheckEntrySides - checkEntrySides ning özi, tayyor hisoblar bilan; berilmagan tomon - nil.
func CheckEntrySides(ledger string, debit, credit *AccountInfo) error {
	if debit == nil && credit == nil {
		return &EntrySidesError{Ledger: ledger, Reason: EntryNoAccount}
	}
	var d, c AccountInfo
	if debit != nil {
		d = *debit
	}
	if credit != nil {
		c = *credit
	}
	return checkEntrySides(ledger, d, c, debit != nil, credit != nil)
}

// checkEntrySides - balansdan taşqari hisob yolğiz turadi yoki faqat özi kabisi bilan yozişadi; balans hisobi har doim
// ikkinçi balans hisobi bilan, aks holda balans tenglaşmaydi.
func checkEntrySides(ledger string, debit, credit AccountInfo, hasDebit, hasCredit bool) error {
	if hasDebit && hasCredit {
		switch {
		case debit.OffBalance == credit.OffBalance:
			return nil
		case debit.OffBalance:
			return &EntrySidesError{Ledger: ledger, Reason: EntryMixed, Account: credit.Code, Other: debit.Code}
		}
		return &EntrySidesError{Ledger: ledger, Reason: EntryMixed, Account: debit.Code, Other: credit.Code}
	}
	only := debit
	if hasCredit {
		only = credit
	}
	if !only.OffBalance {
		return &EntrySidesError{Ledger: ledger, Reason: EntryOneSide, Account: only.Code}
	}
	return nil
}

// extractAccount — raw[key] ("debit" yoki "credit")ni hisobga aylantiradi:
// ref — oldindan belgilangan hisob nomi, istalgan hisob kodi yoki ID
// (hujjatdagi `ref: ChartOfAccounts.X` maydoni qiymati) — resolve orqali
// topiladi. Hisob mavjud, LEAF va faol bo'lishi shart.
func extractAccount(ar *metadata.AccountingRegisterDef, raw map[string]interface{}, key string, resolve AccountResolver) (AccountInfo, error) {
	v, ok := raw[key]
	if !ok {
		return AccountInfo{}, fmt.Errorf("businesslogic: entries.%s.add: %q maydoni berilmagan (majburiy)", ar.Name, key)
	}
	ref, ok := v.(string)
	if !ok || ref == "" {
		return AccountInfo{}, fmt.Errorf("businesslogic: entries.%s.add: %q — bo'sh bo'lmagan hisob nomi, kodi yoki ID (matn) bo'lishi kerak edi, %T berildi", ar.Name, key, v)
	}
	chart := ar.Chart()
	acc, found, err := resolve(chart.Name, ref)
	if err != nil {
		return AccountInfo{}, fmt.Errorf("businesslogic: entries.%s.add: %q hisobi %q: %w", ar.Name, key, ref, err)
	}
	if !found {
		return AccountInfo{}, fmt.Errorf("businesslogic: entries.%s.add: %q hisobi %q — ChartOfAccounts.%s'da topilmadi (nom, kod yoki ID bo'yicha)", ar.Name, key, ref, chart.Name)
	}
	if acc.IsGroup {
		return AccountInfo{}, fmt.Errorf("businesslogic: entries.%s.add: %q hisobi %q — bu GURUH hisob, unga provodka yozib bo'lmaydi (faqat leaf hisoblarga)", ar.Name, key, ref)
	}
	if !acc.IsActive {
		return AccountInfo{}, fmt.Errorf("businesslogic: entries.%s.add: %q hisobi %q — nofaol (is_active=false) hisobga provodka yozib bo'lmaydi", ar.Name, key, ref)
	}
	return acc, nil
}

// extractSubconto — raw[key] ("subconto_dt" yoki "subconto_ct")ni acc
// (mos debit/credit hisobi)ning RequiredSubcontoDefs()iga qarab tekshiradi.
// Natija — SubcontoTypeDef.Name -> ref identifikatori (matn) xaritasi.
func extractSubconto(ar *metadata.AccountingRegisterDef, raw map[string]interface{}, key string, acc AccountInfo) (map[string]string, error) {
	required := acc.RequiredSubconto
	rawVal, present := raw[key]

	if len(required) == 0 {
		if present {
			m, ok := rawVal.(map[string]interface{})
			if !ok || len(m) > 0 {
				if acc.ID == "" && acc.Ref() == "" {
					return nil, fmt.Errorf("businesslogic: entries.%s.add: %q berildi, lekin şu tomonda hisob yöq", ar.Name, key)
				}
				return nil, fmt.Errorf("businesslogic: entries.%s.add: %q berildi, lekin hisob %q hech qanday subconto talab qilmaydi (required_subconto bo'sh)", ar.Name, key, acc.Ref())
			}
		}
		return map[string]string{}, nil
	}

	if !present {
		return nil, fmt.Errorf("businesslogic: entries.%s.add: %q berilmagan — hisob %q uchun %d ta subconto majburiy (ro'yxat: %v)", ar.Name, key, acc.Ref(), len(required), subcontoNames(required))
	}
	m, ok := rawVal.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("businesslogic: entries.%s.add: %q map (subconto turi -> qiymat) bo'lishi kerak edi, %T berildi", ar.Name, key, rawVal)
	}

	out := make(map[string]string, len(required))
	seen := make(map[string]bool, len(required))
	for _, st := range required {
		v, ok := m[st]
		if !ok {
			return nil, fmt.Errorf("businesslogic: entries.%s.add: %q'da %q subconto turi berilmagan (hisob %q buni talab qiladi, ro'yxat: %v)", ar.Name, key, st, acc.Ref(), subcontoNames(required))
		}
		s, ok := v.(string)
		if !ok || s == "" {
			return nil, fmt.Errorf("businesslogic: entries.%s.add: %s.%s — bo'sh bo'lmagan matn (ref identifikatori) bo'lishi kerak edi, %T berildi", ar.Name, key, st, v)
		}
		out[st] = metadata.CanonicalUUID(s)
		seen[st] = true
	}
	for k := range m {
		if !seen[k] {
			return nil, fmt.Errorf("businesslogic: entries.%s.add: %s'da noma'lum subconto turi %q — hisob %q buni talab qilmaydi (faqat: %v)", ar.Name, key, k, acc.Ref(), subcontoNames(required))
		}
	}
	return out, nil
}

// subcontoNames — xato xabarlarida ko'rsatish uchun nomlar ro'yxati.
// ATAYLAB alifbo tartibida qaytariladi (RequiredSubcontoDefs()ning o'zi
// e'lon qilingan/majburiy tartibda — validatsiya mantig'i shunga tayanadi,
// lekin xato xabarida o'qish qulayligi uchun deterministik alifbo tartibi
// yetarli va ustunroq).
func subcontoNames(names []string) []string {
	out := append([]string(nil), names...)
	sort.Strings(out)
	return out
}
