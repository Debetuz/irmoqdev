package api

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// applyListFilters — so'rov query-parametrlarini (?maydon=qiymat&...&limit=N&
// offset=M) storage.Query'ning Where/Limit/Offset qismiga aylantiradi. known —
// ruxsat etilgan maydonlar (masalan CatalogDef.Attributes, RegisterDef
// Dim+Res+Attr birlashmasi); "limit" va "offset" ALOHIDA maxsus parametrlar,
// known ichida bo'lmasa ham har doim tan olinadi. Noma'lum parametr nomi —
// DARHOL xato (jim e'tiborsiz qoldirilgan filtr — mijozni chalg'itadigan eng
// yomon xatolar turi).
//
// Pagination (2026-09-14) — offset asosida: chaqiruvchi q.OrderBy'ni
// TO'LIQ (unikal, oxirida "id") tartib bilan OLDINDAN to'ldirishi SHART,
// aks holda storage.Query.Offset sahifalari barqaror bo'lmaydi (qarang
// storage.Query doc-izohi va doc.go, "Pagination").
func applyListFilters(q *storage.Query, r *http.Request, known map[string]metadata.FieldDef) error {
	// Foydalanuvchi ustunni o'zi tanlagan bo'lsa sxemaning standart tartibi (`order_by`, B65) qo'llanmaydi.
	if r.URL.Query().Get("sort") != "" {
		q.OrderKeys = nil
	}
	onlyDeleted, includeSeen := false, false
	for key, vals := range r.URL.Query() {
		if len(vals) == 0 {
			continue
		}
		raw := vals[0]
		if key == "include_deleted" {
			// O'chirish belgisi (2026-09-18): standart ro'yxat belgilanganlarni
			// ko'rsatmaydi (deleted=false sharti handler'da); include_deleted=true
			// shu shartni olib tashlaydi. Sharti bo'lmagan ro'yxatda (registr,
			// ledger) bu parametr ma'nosiz — jim e'tiborsiz qoldirilmaydi.
			include, err := strconv.ParseBool(raw)
			if err != nil {
				return fmt.Errorf("query parametri %q true yoki false bo'lishi kerak, olingani: %q", key, raw)
			}
			if !dropDeletedFilter(q, include) {
				return fmt.Errorf("query parametri %q bu ro'yxatda qo'llanmaydi (o'chirish belgisi yo'q)", key)
			}
			includeSeen = true
			continue
		}
		if key == "only_deleted" {
			// Faqat o'chirishga belgilanganlar (B38, 2026-12-01: "Belgilangan" sanagich kartochkasi):
			// sikldan keyin `deleted = false` sharti `deleted = true`ga almashtiriladi
			// (include_deleted bilan birga kelsa ham natija bir xil).
			v, err := strconv.ParseBool(raw)
			if err != nil {
				return fmt.Errorf("query parametri %q true yoki false bo'lishi kerak, olingani: %q", key, raw)
			}
			onlyDeleted = v
			continue
		}
		if key == "order" {
			// Tartib yo'nalishi (2026-09-19, UI sahifalash): asc (standart) | desc —
			// ro'yxatning o'z (to'liq, unikal) tartibi yo'nalishini teskarilaydi.
			switch raw {
			case "asc":
				q.OrderDesc = false
			case "desc":
				q.OrderDesc = true
			default:
				return fmt.Errorf("query parametri %q asc yoki desc bo'lishi kerak, olingani: %q", key, raw)
			}
			continue
		}
		if key == "sort" {
			// Ustun bo'yicha saralash (B37, 2026-12-01): ro'yxatning o'z tartibi OLDIDAN shu maydon qo'yiladi
			// (teng qiymatlarda tartib baribir to'liq va barqaror). Faqat matn, butun son, sana, enum, bool:
			// decimal SQLite'da matn sifatida saralanardi (noto'g'ri), havola — UUID (ma'nosiz).
			f, ok := known[raw]
			if !ok {
				return fmt.Errorf("query parametri %q: noma'lum maydon %q", key, raw)
			}
			switch f.Type {
			case metadata.TypeString, metadata.TypeInt64, metadata.TypeTimestamp, metadata.TypeEnum, metadata.TypeBool:
			default:
				return fmt.Errorf("query parametri %q: %q maydoni bo'yicha saralab bo'lmaydi (%s)", key, raw, f.Type)
			}
			q.OrderBy = append([]string{raw}, q.OrderBy...)
			continue
		}
		if key == "q" {
			// Qidiruv (2026-12-01, tanlov maydoni): matn maydonlaridan BIRORTASIDA qism-satr
			// (katta-kichik harfga sezgir emas). Matn maydoni yo'q ro'yxatda — xato.
			if strings.TrimSpace(raw) == "" {
				continue
			}
			var alts []storage.Condition
			for _, n := range sortedFieldNames(known) {
				if f := known[n]; f.Type == metadata.TypeString {
					alts = append(alts, storage.Condition{Column: n, Op: storage.OpContains, Value: strings.TrimSpace(raw)})
				}
			}
			if len(alts) == 0 {
				return fmt.Errorf("query parametri \"q\": bu ro'yxatda matn maydoni yo'q")
			}
			q.Where = append(q.Where, storage.Condition{Op: storage.OpAnyOf, Value: alts})
			continue
		}
		if key == "ids" {
			// Bir nechta yozuv id bo'yicha (2026-12-01, UI: ro'yxatdagi havolalar nomini faqat
			// ko'rinayotgan id'lar uchun olish). Vergul bilan, <= 1000 ta, har biri UUID.
			parts := strings.Split(raw, ",")
			if len(parts) > 1000 {
				return fmt.Errorf("query parametri \"ids\": ko'pi bilan 1000 ta id")
			}
			ids := make([]string, 0, len(parts))
			for _, p := range parts {
				p = strings.TrimSpace(p)
				if p == "" {
					continue
				}
				u, err := uuid.Parse(p)
				if err != nil {
					return fmt.Errorf("query parametri \"ids\": %q UUID emas", p)
				}
				ids = append(ids, u.String())
			}
			if len(ids) == 0 {
				ids = []string{"00000000-0000-0000-0000-000000000000"} // bo'sh ro'yxat — hech narsa topilmaydi
			}
			q.Where = append(q.Where, storage.Condition{Column: "id", Op: storage.OpIn, Value: ids})
			continue
		}
		if key == "limit" || key == "offset" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 0 {
				return fmt.Errorf("query parametri %q butun (manfiy bo'lmagan) son bo'lishi kerak, olingani: %q", key, raw)
			}
			if key == "limit" {
				q.Limit = n
			} else {
				q.Offset = n
			}
			continue
		}
		if field, char, isChar := strings.Cut(key, "."); isChar {
			// ПВХ xususiyati bo'yicha filtr: ?properties.color=red (2026-10-02).
			cond, err := charFilterCondition(known, field, char, raw)
			if err != nil {
				return fmt.Errorf("query parametri %q: %w", key, err)
			}
			q.Where = append(q.Where, cond)
			continue
		}
		if base, isIn := strings.CutSuffix(key, "__in"); isIn && base != "" {
			// Bir nechta havola qiymati (2026-12-20, jurnal `where:` sharti): `maydon__in=id1,id2`
			// faqat ref maydon uchun, <= 1000 ta UUID; bo'sh ro'yxat - hech narsa topilmaydi.
			f, ok := known[base]
			if !ok || f.Type != metadata.TypeRef {
				return fmt.Errorf("query parametri %q: __in faqat havola (ref) maydoni uchun", key)
			}
			parts := strings.Split(raw, ",")
			if len(parts) > 1000 {
				return fmt.Errorf("query parametri %q: ko'pi bilan 1000 ta qiymat", key)
			}
			vals := make([]string, 0, len(parts))
			for _, p := range parts {
				p = strings.TrimSpace(p)
				if p == "" {
					continue
				}
				u, err := uuid.Parse(p)
				if err != nil {
					return fmt.Errorf("query parametri %q: %q UUID emas", key, p)
				}
				vals = append(vals, u.String())
			}
			if len(vals) == 0 {
				vals = []string{"00000000-0000-0000-0000-000000000000"}
			}
			q.Where = append(q.Where, storage.Condition{Column: base, Op: storage.OpIn, Value: vals})
			continue
		}
		if base, op, isRange := rangeKey(key); isRange {
			// Oraliq (2026-12-01): `maydon__from` (>=) / `maydon__to` (<=) — sana va butun son maydonlari.
			// `maydon__before` (<) - kun oxirigaça: keyingi kun boşi, soniya kasri ham kiradi.
			f, ok := known[base]
			if !ok || (f.Type != metadata.TypeTimestamp && f.Type != metadata.TypeInt64) {
				return fmt.Errorf("query parametri %q: oraliq faqat sana yoki butun son maydoni uchun", key)
			}
			v, err := parseQueryValue(f, raw)
			if err != nil {
				return fmt.Errorf("query parametri %q: %w", key, err)
			}
			q.Where = append(q.Where, storage.Condition{Column: base, Op: op, Value: v})
			continue
		}
		f, ok := known[key]
		if !ok {
			return fmt.Errorf("noma'lum query parametri %q", key)
		}
		v, err := parseQueryValue(f, raw)
		if err != nil {
			return fmt.Errorf("query parametri %q: %w", key, err)
		}
		q.Where = append(q.Where, storage.Condition{Column: key, Op: storage.OpEq, Value: v})
	}
	if onlyDeleted {
		if !dropDeletedFilter(q, true) && !includeSeen {
			return fmt.Errorf("query parametri \"only_deleted\" bu ro'yxatda qo'llanmaydi (o'chirish belgisi yo'q)")
		}
		q.Where = append(q.Where, storage.Condition{Column: "deleted", Op: storage.OpEq, Value: true})
	}
	return nil
}

// rangeKey — `maydon__from` / `maydon__to` / `maydon__before` ni ajratadi.
func rangeKey(key string) (string, storage.Op, bool) {
	if base, ok := strings.CutSuffix(key, "__from"); ok && base != "" {
		return base, storage.OpGte, true
	}
	if base, ok := strings.CutSuffix(key, "__to"); ok && base != "" {
		return base, storage.OpLte, true
	}
	if base, ok := strings.CutSuffix(key, "__before"); ok && base != "" {
		return base, storage.OpLt, true
	}
	return "", 0, false
}

// dropDeletedFilter — q.Where'da handler qo'ygan `deleted = false` sharti
// bormi (ya'ni ro'yxatda o'chirish belgisi tushunchasi bormi); include true
// bo'lsa uni olib tashlaydi.
func dropDeletedFilter(q *storage.Query, include bool) bool {
	for i, c := range q.Where {
		if c.Column == "deleted" && c.Op == storage.OpEq && c.Value == false {
			if include {
				q.Where = append(q.Where[:i], q.Where[i+1:]...)
			}
			return true
		}
	}
	return false
}

// parseQueryValue — URL query-qatorini (har doim oddiy matn) FieldDef.Type'ga
// mos Go-native qiymatga aylantiradi. coerceValue (coerce.go)'dan farqli —
// bu yerda manba HAR DOIM matn (JSON emas, URL query), shuning uchun
// json.Number farqi yo'q.
func parseQueryValue(f metadata.FieldDef, raw string) (any, error) {
	switch f.Type {
	case metadata.TypeDecimal:
		if err := metadata.DecimalTextOK(raw); err != nil {
			return nil, err
		}
		if _, err := decimal.NewFromString(raw); err != nil {
			return nil, fmt.Errorf("decimal sifatida tahlil qilinmadi (%q): %w", raw, err)
		}
		return raw, nil
	case metadata.TypeInt64:
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("butun son sifatida tahlil qilinmadi (%q): %w", raw, err)
		}
		return n, nil
	case metadata.TypeBool:
		b, err := strconv.ParseBool(raw)
		if err != nil {
			return nil, fmt.Errorf("bool sifatida tahlil qilinmadi (%q): %w", raw, err)
		}
		return b, nil
	case metadata.TypeTimestamp:
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return nil, fmt.Errorf("RFC3339 sana/vaqt sifatida tahlil qilinmadi (%q): %w", raw, err)
		}
		return t, nil
	case metadata.TypeEnum:
		// Enum filtri ruxsat etilgan qiymatlardan biri bo'lishi shart (2026-09-19):
		// noto'g'ri qiymat jimgina bo'sh natija emas, aniq 400 beradi.
		if len(f.Values) == 0 {
			return raw, nil
		}
		for _, v := range f.Values {
			if v == raw {
				return raw, nil
			}
		}
		return nil, fmt.Errorf("enum qiymati %q ruxsat etilganlar ro'yxatida yo'q (%v)", raw, f.Values)
	case metadata.TypeUUID, metadata.TypeRef:
		return metadata.CanonicalUUID(raw), nil
	case metadata.TypeString:
		return raw, nil
	default:
		return nil, fmt.Errorf("noma'lum DataType: %v", f.Type)
	}
}

// implicitStringField — register/ledger jadvallaridagi implicit (Go
// tomonidan qat'iy modellashtirilgan, YAML'da e'lon qilinmagan) matn
// ustunlari uchun filtr maydonini tez e'lon qilish (masalan "recorder_id",
// "debit_account") — Type doim TypeString/TypeUUID sifatida ishlatiladi
// (query-parametr darajasida farqi yo'q, ikkalasi ham oddiy matn tengligi).
func implicitStringField(name string) metadata.FieldDef {
	return metadata.FieldDef{Name: name, Type: metadata.TypeString}
}

// implicitTimestampField — "period" kabi implicit vaqt ustuni uchun.
func implicitTimestampField(name string) metadata.FieldDef {
	return metadata.FieldDef{Name: name, Type: metadata.TypeTimestamp}
}

// ---------------------------------------------------------------------------
// Balans so'rovlari — registers.go (POST .../balances) VA documents.go
// (POST .../post so'rov tanasidagi "prefetch" ro'yxati) ikkalasi ham
// BIR XIL shakldan foydalanadi (storage.BalanceQuery ustidan yupqa JSON
// qobiq) — shuning uchun bu yerda BIR MARTA yoziladi.
// ---------------------------------------------------------------------------

// balanceQueryRequest — bitta storage.BalanceQuery'ning JSON shakli.
// Register — registers.go'da yo'l parametridan (mijoz bermaydi, JSON tag
// "-"), documents.go'dagi "prefetch" ro'yxatida esa har element o'zi
// bildiradi.
type balanceQueryRequest struct {
	Register  string           `json:"register,omitempty"`
	Resources []string         `json:"resources"`
	Keys      []map[string]any `json:"keys"`
	AsOf      *string          `json:"as_of,omitempty"`
}

// buildBalanceQuery — balanceQueryRequest'ni storage.BalanceQuery'ga
// aylantiradi, to'liq tekshiruv bilan (registr mavjudligi, resurs nomlari,
// har bir kalitning o'lchov nomlari va qiymat tiplari).
func buildBalanceQuery(reg *metadata.SchemaRegistry, req balanceQueryRequest) (storage.BalanceQuery, error) {
	r, ok := reg.Register(req.Register)
	if !ok {
		return storage.BalanceQuery{}, fmt.Errorf("%w: register %q sxemada yo'q", storage.ErrNotFound, req.Register)
	}
	if len(req.Resources) == 0 {
		return storage.BalanceQuery{}, fmt.Errorf("register %q: \"resources\" bo'sh bo'lishi mumkin emas", r.Name)
	}
	for _, resName := range req.Resources {
		if _, ok := r.Res(resName); !ok {
			return storage.BalanceQuery{}, fmt.Errorf("register %q: noma'lum resurs %q", r.Name, resName)
		}
	}
	if len(req.Keys) == 0 {
		return storage.BalanceQuery{}, fmt.Errorf("register %q: \"keys\" bo'sh bo'lishi mumkin emas", r.Name)
	}

	bq := storage.BalanceQuery{Register: r.Name, Resources: req.Resources}
	if req.AsOf != nil {
		t, err := time.Parse(time.RFC3339, *req.AsOf)
		if err != nil {
			return storage.BalanceQuery{}, fmt.Errorf("register %q: \"as_of\" RFC3339 sifatida tahlil qilinmadi: %w", r.Name, err)
		}
		bq.AsOf = &t
	}

	keys := make([]storage.BalanceKey, len(req.Keys))
	for i, rawKey := range req.Keys {
		dims := make(map[string]any, len(rawKey))
		for dimName, v := range rawKey {
			f, ok := r.Dim(dimName)
			if !ok {
				return storage.BalanceQuery{}, fmt.Errorf("register %q: keys[%d]: noma'lum o'lchov %q", r.Name, i, dimName)
			}
			cv, err := coerceValue(f, v)
			if err != nil {
				return storage.BalanceQuery{}, fmt.Errorf("register %q: keys[%d].%s: %w", r.Name, i, dimName, err)
			}
			dims[dimName] = cv
		}
		keys[i] = storage.BalanceKey{Dims: dims}
	}
	bq.Keys = keys
	return bq, nil
}

// balanceResultItem — bitta kalit uchun natija (mijoz uchun qulay, storage.
// BalanceKey.Hash() kabi ICHKI vakillikni oshkor qilmaydi).
type balanceResultItem struct {
	Key       map[string]any    `json:"key"`
	Resources map[string]string `json:"resources"`
	Found     bool              `json:"found"`
}

// balanceResults — bq.Keys bilan BIR XIL tartibda, storage.Engine.
// BatchGetBalances natijasini mijozga qulay shaklga aylantiradi.
func balanceResults(bq storage.BalanceQuery, rawKeys []map[string]any, balances map[string]storage.Balance) []balanceResultItem {
	out := make([]balanceResultItem, len(bq.Keys))
	for i, k := range bq.Keys {
		bal, found := balances[k.Hash()]
		if !found {
			bal = storage.Balance{Resources: map[string]string{}}
		}
		out[i] = balanceResultItem{Key: rawKeys[i], Resources: bal.Resources, Found: found}
	}
	return out
}

// ---------------------------------------------------------------------------
// Ledger balans so'rovi — BatchGetBalances yuqoridagi bilan BIR XIL naqsh,
// lekin ledgers.go (POST .../balances) UCHUN, storage.LedgerBalanceQuery
// ustidan (Bosqich E kengaytmasi, 2026-09-09).
// ---------------------------------------------------------------------------

// ledgerBalanceQueryRequest — storage.LedgerBalanceQuery'ning JSON shakli.
// "accounts" — hisoblarning SXEMA-darajasidagi NOMI (masalan "acc_cash"),
// UUID EMAS — charts.go'dagi GET /charts/{name}/{account} bilan BIR XIL
// konvensiya (foydalanuvchi hisob UUID'sini bilishi/hisoblashi shart emas).
type ledgerBalanceQueryRequest struct {
	Resources []string `json:"resources"`
	Accounts  []string `json:"accounts"`
	AsOf      *string  `json:"as_of,omitempty"`
	// Rollup — guruh hisoblar uchun ularning barcha barg (avlod) hisoblari yig'indisi qaytadi
	// (2026-09-19; 1C: guruh hisob bo'yicha оборотно-сальдовая). Yig'indi serverda aniq decimal.
	Rollup bool `json:"rollup,omitempty"`
}

// buildLedgerBalanceQuery — ledgerBalanceQueryRequest'ni storage.
// LedgerBalanceQuery'ga aylantiradi: ledger va resurs nomlarini, so'ng har
// bir hisob NOMINI hisoblar rejasi (AccountingRegisterDef.Chart()) orqali
// storage darajasidagi UUID'ga (ChartOfAccountsDef.AccountID) tekshiradi.
// Qaytariladigan []string — lq.Accounts BILAN BIR XIL tartib/uzunlikdagi
// original hisob nomlari (javobni mijozga UUID'siz, o'qiladigan nom bilan
// qaytarish uchun).
func buildLedgerBalanceQuery(reg *metadata.SchemaRegistry, ledgerName string, req ledgerBalanceQueryRequest, resolve businesslogic.AccountResolver) (*metadata.AccountingRegisterDef, storage.LedgerBalanceQuery, []string, error) {
	ar, ok := reg.AccountingRegister(ledgerName)
	if !ok {
		return nil, storage.LedgerBalanceQuery{}, nil, fmt.Errorf("%w: accounting_register %q sxemada yo'q", storage.ErrNotFound, ledgerName)
	}
	if len(req.Resources) == 0 {
		return nil, storage.LedgerBalanceQuery{}, nil, fmt.Errorf("ledger %q: \"resources\" bo'sh bo'lishi mumkin emas", ar.Name)
	}
	for _, resName := range req.Resources {
		known := false
		for _, f := range ar.Resources {
			if f.Name == resName {
				known = true
				break
			}
		}
		if !known {
			return nil, storage.LedgerBalanceQuery{}, nil, fmt.Errorf("ledger %q: noma'lum resurs %q", ar.Name, resName)
		}
	}
	if len(req.Accounts) == 0 {
		return nil, storage.LedgerBalanceQuery{}, nil, fmt.Errorf("ledger %q: \"accounts\" bo'sh bo'lishi mumkin emas", ar.Name)
	}
	chart := ar.Chart()
	if chart == nil {
		return nil, storage.LedgerBalanceQuery{}, nil, fmt.Errorf("ledger %q: hisoblar rejasi bog'lanmagan (Link bosqichi bajarilmaganmi?)", ar.Name)
	}

	// Hisob — oldindan belgilangan hisob nomi, kod yoki ID (2026-09-18:
	// dasturda qo'shilgan hisoblar ham — bazadagi hisoblar rejasidan).
	ids := make([]string, len(req.Accounts))
	for i, accRef := range req.Accounts {
		a, ok, err := resolve(chart.Name, accRef)
		if err != nil {
			return nil, storage.LedgerBalanceQuery{}, nil, fmt.Errorf("ledger %q: %w", ar.Name, err)
		}
		if !ok {
			return nil, storage.LedgerBalanceQuery{}, nil, fmt.Errorf("ledger %q: hisoblar rejasi %q'da noma'lum hisob %q", ar.Name, chart.Name, accRef)
		}
		ids[i] = a.ID
	}

	lq := storage.LedgerBalanceQuery{Ledger: ar.Name, Resources: req.Resources, Accounts: ids}
	if req.AsOf != nil {
		t, err := time.Parse(time.RFC3339, *req.AsOf)
		if err != nil {
			return nil, storage.LedgerBalanceQuery{}, nil, fmt.Errorf("ledger %q: \"as_of\" RFC3339 sifatida tahlil qilinmadi: %w", ar.Name, err)
		}
		lq.AsOf = &t
	}
	return ar, lq, req.Accounts, nil
}

// ledgerBalanceResultItem — bitta hisob uchun natija (mijoz uchun qulay,
// hisob NOMI bilan — storage darajasidagi UUID'ni oshkor qilmaydi).
type ledgerBalanceResultItem struct {
	Account string            `json:"account"`
	Debit   map[string]string `json:"debit"`
	Credit  map[string]string `json:"credit"`
	Net     map[string]string `json:"net"`
	Found   bool              `json:"found"`
}

// ledgerBalanceResults — so'ralgan hisob nomlari (accountNames, lq.Accounts
// bilan BIR XIL tartibda) bilan BIR XIL tartibda, storage.Engine.
// BatchGetLedgerBalances natijasini mijozga qulay shaklga aylantiradi.
func ledgerBalanceResults(lq storage.LedgerBalanceQuery, accountNames []string, balances map[string]storage.LedgerBalance) []ledgerBalanceResultItem {
	out := make([]ledgerBalanceResultItem, len(lq.Accounts))
	for i, id := range lq.Accounts {
		bal, found := balances[id]
		if !found {
			bal = storage.LedgerBalance{Debit: map[string]string{}, Credit: map[string]string{}, Net: map[string]string{}}
		}
		out[i] = ledgerBalanceResultItem{Account: accountNames[i], Debit: bal.Debit, Credit: bal.Credit, Net: bal.Net, Found: found}
	}
	return out
}

func sortedFieldNames(m map[string]metadata.FieldDef) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// defaultOrder — sxemadagi `order_by` (B65) -> storage tartib kalitlari.
func defaultOrder(keys []metadata.OrderKey) []storage.OrderKey {
	if len(keys) == 0 {
		return nil
	}
	out := make([]storage.OrderKey, len(keys))
	for i, k := range keys {
		out[i] = storage.OrderKey{Column: k.Field, Desc: k.Desc}
	}
	return out
}
