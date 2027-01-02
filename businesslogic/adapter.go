package businesslogic

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/d5/tengo/v2"
	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Ushbu fayl — Tengo ADAPTER qatlami (Bridge/Adapter pattern, 2026-09-05
// qarori bo'yicha ATAYLAB movement.go'dan AJRATILGAN): faqat shu yerda
// tengo.Object/UserFunction mexanikasi ishlatiladi. movement.go'dagi "core"
// (Movement, validateMovementFields, convertFieldValue) Tengo'ni umuman
// bilmaydi — faqat oddiy Go qiymatlar bilan ishlaydi. Agar kelajakda Tengo
// boshqa skript motoriga almashtirilsa, FAQAT shu fayl (va decimal.go'dagi
// tengo.Object implementatsiyasi) qayta yoziladi.

// movementsNamespace — skriptga `movements` global nomi bilan beriladigan
// obyekt. Dot-sintaksis bilan ishlatiladi:
//
//	movements.Stock.add({item: row.item, quantity: qty})
//
// `movements.<Nom>` — IndexGet() orqali, `<Nom>` haqiqiy (oddiy RegisterDef)
// registr ekanini ROLIQ TEKSHIRADI va aniq xato beradi (Tengo'ning standart
// ImmutableMap'i esa noma'lum kalit uchun jim UndefinedValue qaytargan
// bo'lardi — shuning uchun ATAYLAB oddiy ImmutableMap emas, shu maxsus tur
// ishlatilgan).
type movementsNamespace struct {
	tengo.ObjectImpl
	reg       *metadata.SchemaRegistry
	collector *[]Movement
}

func (m *movementsNamespace) TypeName() string   { return "movements" }
func (m *movementsNamespace) String() string     { return "<movements>" }
func (m *movementsNamespace) IsFalsy() bool      { return false }
func (m *movementsNamespace) Copy() tengo.Object { return m }

func (m *movementsNamespace) IndexGet(index tengo.Object) (tengo.Object, error) {
	key, ok := index.(*tengo.String)
	if !ok {
		return nil, tengo.ErrInvalidIndexType
	}
	if _, ok := m.reg.Register(key.Value); !ok {
		return nil, fmt.Errorf("businesslogic: movements.%s: noma'lum registr (faqat oddiy Register kind qo'llab-quvvatlanadi — AccountingRegister/CalculationRegister uchun hali alohida yo'l yo'q)", key.Value)
	}
	return &registerHandle{registerName: key.Value, reg: m.reg, collector: m.collector}, nil
}

// registerHandle — `movements.<Nom>` ifodasining natijasi: FAQAT `.add(...)`
// metodiga ega, boshqa hech narsaga (aniq xato bilan rad etiladi).
type registerHandle struct {
	tengo.ObjectImpl
	registerName string
	reg          *metadata.SchemaRegistry
	collector    *[]Movement
}

func (h *registerHandle) TypeName() string   { return "register-handle" }
func (h *registerHandle) String() string     { return fmt.Sprintf("<movements.%s>", h.registerName) }
func (h *registerHandle) IsFalsy() bool      { return false }
func (h *registerHandle) Copy() tengo.Object { return h }

func (h *registerHandle) IndexGet(index tengo.Object) (tengo.Object, error) {
	key, ok := index.(*tengo.String)
	if !ok || key.Value != "add" {
		return nil, fmt.Errorf("businesslogic: movements.%s: noma'lum metod (faqat .add(fieldsMap) bor)", h.registerName)
	}
	return &tengo.UserFunction{
		Name: "add",
		Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("businesslogic: movements.%s.add(fieldsMap) 1 ta argument talab qiladi, %d ta berildi", h.registerName, len(args))
			}
			fieldsRaw, err := mapArgToGo(args[0])
			if err != nil {
				return nil, fmt.Errorf("businesslogic: movements.%s.add: %w", h.registerName, err)
			}
			// DIQQAT: registr nomi bu yerga kelguncha movementsNamespace.
			// IndexGet()da ALLAQACHON tasdiqlangan — shuning uchun ok=false
			// holati bo'lishi mumkin emas, lekin himoya sifatida tekshiramiz.
			rd, ok := h.reg.Register(h.registerName)
			if !ok {
				return nil, fmt.Errorf("businesslogic: movements.%s.add: registr Run() davomida yo'qolib qoldi (kutilmagan holat)", h.registerName)
			}
			fields, err := validateMovementFields(rd, fieldsRaw)
			if err != nil {
				return nil, err
			}
			*h.collector = append(*h.collector, Movement{Register: h.registerName, Fields: fields})
			return tengo.UndefinedValue, nil
		},
	}, nil
}

// newMovementsGlobal — Run() ichida bitta ScriptContext ijrosi uchun
// `movements` Tengo global'ini quradi. collector — shu ijro davomida
// to'plangan barcha Movement'lar yoziladigan qator (Run() oxirida
// RunResult.Movements sifatida qaytariladi).
func newMovementsGlobal(reg *metadata.SchemaRegistry, collector *[]Movement) *movementsNamespace {
	return &movementsNamespace{reg: reg, collector: collector}
}

// newRejectFunction — skriptga `reject(msg)` global funksiyasi sifatida
// beriladi (2026-09-05, PostDocument orkestratsiyasi bilan bir vaqtda
// qo'shilgan — qarang: posting/doc.go, "Nega storage.ErrInsufficientStock
// bu paketda Go kodida TEKSHIRILMAYDI").
//
// MUHIM, TEKSHIRILGAN FAKT: Tengo'ning o'zining `error(msg)` BUILTIN'i
// FAQAT bir Error QIYMATI yaratadi (qarang: d5/tengo/v2 objects.go, Error
// turi) — bu HECH QANDAY tarzda skript ijrosini TO'XTATMAYDI (xuddi Go'da
// `errors.New(...)`ni chaqirib, natijasini hech kimga qaytarmasdan tashlab
// yuborgandek). Bu ATAYLAB SINAB KO'RILDI (posting paketi ustida ishlash
// jarayonida): `if cond { error("...") }` keyingi qatorlarni TO'XTATMASDAN
// davom ettiraveradi. Shuning uchun "skript business xatoni error() bilan
// bildiradi" degan DASTLABKI reja NOTO'G'RI edi — buning o'rniga maxsus
// `reject(msg)` global funksiyasi kerak bo'ldi:
//
// reject(msg) chaqirilganda UserFunction.Value HAQIQIY Go xatosini
// qaytaradi — Tengo VM'i (vm.go, OpCall: "ret, e := value.Call(args...);
// if e != nil { v.err = e; return }") buni DARHOL vm.err sifatida qabul
// qilib, ijroni TO'XTATADI — bu esa Script.Run()'ning o'zi xato bilan
// qaytishiga olib keladi (aynan decimal.go'dagi nolga bo'lish xatosi bilan
// BIR XIL mexanizm). Skript muallifi shunday yozadi:
//
//	if available < needed {
//	    reject("qoldiq yetarli emas")
//	}
//
// Bu — HAR QANDAY biznes qoidani (qaysi holat "rad etish" sabab bo'lishini)
// Go kodida emas, ATAYLAB skriptning o'zida qoldirish uchun (AGENTS.md
// qoida 3).
//
// 2026-09-14: qaytgan xato ErrRejected'ni %w bilan o'raydi — Tengo VM
// ("Runtime Error: %w"), businesslogic.Run va posting ham %w bilan o'ragani
// uchun errors.Is zanjirning oxirida ham ishlaydi; shu orqali ATAYLAB business
// rad etish (API: 422) skript/dasturiy xatodan (400) farqlanadi. reject()ning
// NOTO'G'RI chaqiruvi (argument soni/turi) — dasturiy xato, ErrRejected EMAS.
func newRejectFunction() *tengo.UserFunction {
	return &tengo.UserFunction{
		Name: "reject",
		Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("businesslogic: reject(msg) 1 ta argument talab qiladi, %d ta berildi", len(args))
			}
			msg, langs, err := messageText("businesslogic: reject(msg)", args[0])
			if err != nil {
				return nil, err
			}
			return nil, &RejectError{Message: msg, langs: langs}
		},
	}
}

// ErrRejected — skript `reject(msg)` bilan ATAYLAB rad etdi (business qoida
// buzilishi, retry qilinmaydi). Xato matni: "businesslogic: skript rad etdi:
// <msg>" (2026-09-14'gacha bo'lgan matn bilan bir xil).
var ErrRejected = errors.New("businesslogic: skript rad etdi")

// RejectError — `reject(msg)` qaytaradigan aniq xato (2026-09-16): skript
// muallifining xabarini ALOHIDA saqlaydi, shunda API foydalanuvchiga ichki
// o'ramlarsiz ("posting: ...: Runtime Error: ... at (main):23") faqat shu
// matnni ko'rsata oladi (errors.As). errors.Is(err, ErrRejected) avvalgidek
// ishlaydi; Error() matni 2026-09-14'dagi bilan bir xil.
type RejectError struct {
	Message string
	langs   map[string]string // reject({til: matn}) - msglang.go
}

// In - ctx dagi til (WithLang) uçun matn. Xato bir foydalanuvçining amalida çiqib, boşqasiga körsatilişi mumkin.
func (e *RejectError) In(ctx context.Context) string {
	if e.langs == nil {
		return e.Message
	}
	l := langOf(ctx)
	return pickLang(e.langs, l.lang, l.main)
}

func (e *RejectError) Error() string { return ErrRejected.Error() + ": " + e.Message }
func (e *RejectError) Unwrap() error { return ErrRejected }

// entriesNamespace — skriptga `entries` global nomi bilan beriladigan
// obyekt (movementsNamespace'ning Bosqich B — AccountingRegister —
// tengdoshi, 2026-09-05). Dot-sintaksis:
//
//	entries.JournalEntry.add({debit: "10_01", credit: "60_01", amount: decimal(...)})
//
// `entries.<Nom>` — IndexGet() orqali, `<Nom>` haqiqiy AccountingRegisterDef
// ekanini QAT'IY tekshiradi (movementsNamespace bilan bir xil intizom).
type entriesNamespace struct {
	tengo.ObjectImpl
	reg       *metadata.SchemaRegistry
	collector *[]Entry
	resolve   AccountResolver
}

func (m *entriesNamespace) TypeName() string   { return "entries" }
func (m *entriesNamespace) String() string     { return "<entries>" }
func (m *entriesNamespace) IsFalsy() bool      { return false }
func (m *entriesNamespace) Copy() tengo.Object { return m }

func (m *entriesNamespace) IndexGet(index tengo.Object) (tengo.Object, error) {
	key, ok := index.(*tengo.String)
	if !ok {
		return nil, tengo.ErrInvalidIndexType
	}
	if _, ok := m.reg.AccountingRegister(key.Value); !ok {
		return nil, fmt.Errorf("businesslogic: entries.%s: noma'lum AccountingRegister", key.Value)
	}
	return &ledgerHandle{ledgerName: key.Value, reg: m.reg, collector: m.collector, resolve: m.resolve}, nil
}

// ledgerHandle — `entries.<Nom>` ifodasining natijasi: FAQAT `.add(...)`
// metodiga ega (registerHandle bilan bir xil intizom).
type ledgerHandle struct {
	tengo.ObjectImpl
	ledgerName string
	reg        *metadata.SchemaRegistry
	collector  *[]Entry
	resolve    AccountResolver
}

func (h *ledgerHandle) TypeName() string   { return "ledger-handle" }
func (h *ledgerHandle) String() string     { return fmt.Sprintf("<entries.%s>", h.ledgerName) }
func (h *ledgerHandle) IsFalsy() bool      { return false }
func (h *ledgerHandle) Copy() tengo.Object { return h }

func (h *ledgerHandle) IndexGet(index tengo.Object) (tengo.Object, error) {
	key, ok := index.(*tengo.String)
	if !ok || key.Value != "add" {
		return nil, fmt.Errorf("businesslogic: entries.%s: noma'lum metod (faqat .add(fieldsMap) bor)", h.ledgerName)
	}
	return &tengo.UserFunction{
		Name: "add",
		Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("businesslogic: entries.%s.add(fieldsMap) 1 ta argument talab qiladi, %d ta berildi", h.ledgerName, len(args))
			}
			fieldsRaw, err := mapArgToGo(args[0])
			if err != nil {
				return nil, fmt.Errorf("businesslogic: entries.%s.add: %w", h.ledgerName, err)
			}
			// DIQQAT: registr nomi bu yerga kelguncha entriesNamespace.
			// IndexGet()da ALLAQACHON tasdiqlangan — ok=false bo'lishi
			// mumkin emas, lekin himoya sifatida tekshiramiz (registerHandle
			// bilan bir xil naqsh).
			ar, ok := h.reg.AccountingRegister(h.ledgerName)
			if !ok {
				return nil, fmt.Errorf("businesslogic: entries.%s.add: registr Run() davomida yo'qolib qoldi (kutilmagan holat)", h.ledgerName)
			}
			entry, err := validateEntryFields(ar, fieldsRaw, h.resolve)
			if err != nil {
				return nil, err
			}
			*h.collector = append(*h.collector, entry)
			return tengo.UndefinedValue, nil
		},
	}, nil
}

// newEntriesGlobal — Run() ichida bitta ScriptContext ijrosi uchun `entries`
// Tengo global'ini quradi. collector — shu ijro davomida to'plangan barcha
// Entry'lar yoziladigan qator (Run() oxirida RunResult.Entries sifatida
// qaytariladi).
func newEntriesGlobal(reg *metadata.SchemaRegistry, collector *[]Entry, resolve AccountResolver) *entriesNamespace {
	if resolve == nil {
		resolve = MetadataAccountResolver(reg)
	}
	return &entriesNamespace{reg: reg, collector: collector, resolve: resolve}
}

// recordsNamespace — skriptga `records` global nomi bilan beriladigan obyekt
// (2026-09-14): hujjatga bo'ysunuvchi ma'lumot registrlari. entriesNamespace
// bilan bir xil intizom:
//
//	records.SetPrices.add({item: row.item, price: decimal(row.price)})
//
// `records.<Nom>` — <Nom> mavjud InformationRegister VA `recorder: true`
// bo'lishi shart (mustaqil registrga skript yoza olmaydi — faqat API orqali).
type recordsNamespace struct {
	tengo.ObjectImpl
	reg       *metadata.SchemaRegistry
	collector *[]InfoRecord
}

func (m *recordsNamespace) TypeName() string   { return "records" }
func (m *recordsNamespace) String() string     { return "<records>" }
func (m *recordsNamespace) IsFalsy() bool      { return false }
func (m *recordsNamespace) Copy() tengo.Object { return m }

func (m *recordsNamespace) IndexGet(index tengo.Object) (tengo.Object, error) {
	key, ok := index.(*tengo.String)
	if !ok {
		return nil, tengo.ErrInvalidIndexType
	}
	ir, ok := m.reg.InformationRegister(key.Value)
	if !ok {
		return nil, fmt.Errorf("businesslogic: records.%s: noma'lum InformationRegister", key.Value)
	}
	if !ir.Recorder {
		return nil, fmt.Errorf("businesslogic: records.%s: bu ma'lumot registri hujjatga bo'ysunmaydi (recorder: true emas) — unga hujjat skripti yoza olmaydi", key.Value)
	}
	return &infoRecordHandle{ir: ir, collector: m.collector}, nil
}

// infoRecordHandle — `records.<Nom>` ifodasining natijasi: FAQAT `.add(...)`.
type infoRecordHandle struct {
	tengo.ObjectImpl
	ir        *metadata.InformationRegisterDef
	collector *[]InfoRecord
}

func (h *infoRecordHandle) TypeName() string   { return "records-handle" }
func (h *infoRecordHandle) String() string     { return fmt.Sprintf("<records.%s>", h.ir.Name) }
func (h *infoRecordHandle) IsFalsy() bool      { return false }
func (h *infoRecordHandle) Copy() tengo.Object { return h }

func (h *infoRecordHandle) IndexGet(index tengo.Object) (tengo.Object, error) {
	key, ok := index.(*tengo.String)
	if !ok || key.Value != "add" {
		return nil, fmt.Errorf("businesslogic: records.%s: noma'lum metod (faqat .add(fieldsMap) bor)", h.ir.Name)
	}
	return &tengo.UserFunction{
		Name: "add",
		Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("businesslogic: records.%s.add(fieldsMap) 1 ta argument talab qiladi, %d ta berildi", h.ir.Name, len(args))
			}
			fieldsRaw, err := mapArgToGo(args[0])
			if err != nil {
				return nil, fmt.Errorf("businesslogic: records.%s.add: %w", h.ir.Name, err)
			}
			rec, err := validateInfoRecordFields(h.ir, fieldsRaw)
			if err != nil {
				return nil, err
			}
			*h.collector = append(*h.collector, rec)
			return tengo.UndefinedValue, nil
		},
	}, nil
}

// newRecordsGlobal — Run() ichida bitta ijro uchun `records` global'i;
// collector — RunResult.Records.
func newRecordsGlobal(reg *metadata.SchemaRegistry, collector *[]InfoRecord) *recordsNamespace {
	return &recordsNamespace{reg: reg, collector: collector}
}

// mapArgToGo — Tengo Map/ImmutableMap argumentini oddiy
// map[string]interface{}'ga aylantiradi (tengo.ToInterface asosida — bu
// *Decimal kabi custom obyektlarni O'ZGARISHSIZ, o'zining Go turi sifatida
// saqlab qoladi, chunki ToInterface ularni tanimaydi va "case Object: return
// o" orqali original qiymatni qaytaradi — qarang: convertFieldValue,
// movement.go).
func mapArgToGo(o tengo.Object) (map[string]interface{}, error) {
	var raw map[string]interface{}
	switch m := o.(type) {
	case *tengo.Map:
		raw, _ = tengo.ToInterface(m).(map[string]interface{})
	case *tengo.ImmutableMap:
		raw, _ = tengo.ToInterface(m).(map[string]interface{})
	default:
		return nil, fmt.Errorf("fieldsMap map bo'lishi kerak, %s berildi", o.TypeName())
	}
	if raw == nil {
		raw = map[string]interface{}{}
	}
	return raw, nil
}

// balancesNamespace — skriptga `balances` global nomi bilan beriladigan obyekt
// (2026-09-16, qoldiq nazorati). movementsNamespace bilan bir xil intizom:
//
//	bal := balances.Stock.get({item: row.item})   // {quantity: decimal(...)}
//	if bal.quantity < need { reject("...") }
//
// Qaytgan qiymat — registrning HAR BIR resursi uchun Decimal (qatori yo'q
// kalitda — nol). Qoldiq JORIY (1C'dagi `Остатки()` davrsiz — barcha
// harakatlar); uni tekshirish-tekshirmaslik skriptning ishi (odatda faqat
// `operative` rejimda, 1C namunaviy konfiguratsiyalaridagidek).
type balancesNamespace struct {
	tengo.ObjectImpl
	reg    *metadata.SchemaRegistry
	reader BalanceReader
	lister BalanceLister
	at     BalanceAtReader
}

func (m *balancesNamespace) TypeName() string   { return "balances" }
func (m *balancesNamespace) String() string     { return "<balances>" }
func (m *balancesNamespace) IsFalsy() bool      { return false }
func (m *balancesNamespace) Copy() tengo.Object { return m }

func (m *balancesNamespace) IndexGet(index tengo.Object) (tengo.Object, error) {
	key, ok := index.(*tengo.String)
	if !ok {
		return nil, tengo.ErrInvalidIndexType
	}
	rd, ok := m.reg.Register(key.Value)
	if !ok {
		return nil, fmt.Errorf("businesslogic: balances.%s: noma'lum registr", key.Value)
	}
	return &balanceHandle{rd: rd, reader: m.reader, lister: m.lister, at: m.at}, nil
}

// balanceHandle — `balances.<Nom>` ifodasining natijasi: FAQAT `.get(dims)`.
type balanceHandle struct {
	tengo.ObjectImpl
	rd     *metadata.RegisterDef
	reader BalanceReader
	lister BalanceLister
	at     BalanceAtReader
}

func (h *balanceHandle) TypeName() string   { return "balance-handle" }
func (h *balanceHandle) String() string     { return fmt.Sprintf("<balances.%s>", h.rd.Name) }
func (h *balanceHandle) IsFalsy() bool      { return false }
func (h *balanceHandle) Copy() tengo.Object { return h }

func (h *balanceHandle) IndexGet(index tengo.Object) (tengo.Object, error) {
	key, ok := index.(*tengo.String)
	if ok && key.Value == "list" {
		return h.listFunction(), nil
	}
	if !ok || key.Value != "get" {
		return nil, fmt.Errorf("businesslogic: balances.%s: noma'lum metod (faqat .get(dims) va .list(filter) bor)", h.rd.Name)
	}
	return &tengo.UserFunction{
		Name: "get",
		Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 1 && len(args) != 2 {
				return nil, fmt.Errorf("businesslogic: balances.%s.get(dims[, sana]) 1 yoki 2 ta argument talab qiladi, %d ta berildi", h.rd.Name, len(args))
			}
			raw, err := mapArgToGo(args[0])
			if err != nil {
				return nil, fmt.Errorf("businesslogic: balances.%s.get: %w", h.rd.Name, err)
			}
			dims, err := validateBalanceDims(h.rd, raw)
			if err != nil {
				return nil, err
			}
			var got map[string]string
			if len(args) == 2 {
				// Sanaga ko'ra qoldiq (2026-12-01, S3; 1C `Остатки(МоментВремени)`): shu lahzagacha (shu lahza
				// ham kiradi) barcha harakatlar. Sana — RFC3339 matn (masalan `period` global'i).
				ss, ok := args[1].(*tengo.String)
				if !ok {
					return nil, fmt.Errorf("businesslogic: balances.%s.get: sana RFC3339 matn bo'lishi kerak (masalan period)", h.rd.Name)
				}
				asOf, err := time.Parse(time.RFC3339Nano, ss.Value)
				if err != nil {
					return nil, fmt.Errorf("businesslogic: balances.%s.get: sana %q RFC3339 emas", h.rd.Name, ss.Value)
				}
				if h.at == nil {
					return nil, fmt.Errorf("businesslogic: balances.%s.get: bu ijroda sanaga ko'ra qoldiq o'qish imkoni yo'q", h.rd.Name)
				}
				if got, err = h.at(h.rd.Name, dims, asOf.UTC()); err != nil {
					return nil, fmt.Errorf("businesslogic: balances.%s.get: %w", h.rd.Name, err)
				}
			} else {
				if h.reader == nil {
					return nil, fmt.Errorf("businesslogic: balances.%s.get: bu ijroda qoldiq o'qish imkoni yo'q (ScriptContext.Balances berilmagan)", h.rd.Name)
				}
				got, err = h.reader(h.rd.Name, dims)
				if err != nil {
					return nil, fmt.Errorf("businesslogic: balances.%s.get: %w", h.rd.Name, err)
				}
			}
			out := make(map[string]tengo.Object, len(h.rd.Resources))
			for _, res := range h.rd.Resources {
				v := decimal.Zero
				if s, ok := got[res.Name]; ok {
					if v, err = decimal.NewFromString(s); err != nil {
						return nil, fmt.Errorf("businesslogic: balances.%s.get: %s qoldig'i decimal emas (%q): %w", h.rd.Name, res.Name, s, err)
					}
				}
				out[res.Name] = &Decimal{Value: v}
			}
			return &tengo.ImmutableMap{Value: out}, nil
		},
	}, nil
}

// listFunction — `balances.<Nom>.list(filter)`: filtr (qism-kalit) bo'yicha
// barcha nolmas qoldiq qatorlari, o'lchovlar tartibida. Har qator — o'lchovlar
// (vaqt — RFC3339 matn, ref/uuid — matn) va resurslar (Decimal).
func (h *balanceHandle) listFunction() *tengo.UserFunction {
	return &tengo.UserFunction{
		Name: "list",
		Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("businesslogic: balances.%s.list(filter) 1 ta argument talab qiladi, %d ta berildi", h.rd.Name, len(args))
			}
			raw, err := mapArgToGo(args[0])
			if err != nil {
				return nil, fmt.Errorf("businesslogic: balances.%s.list: %w", h.rd.Name, err)
			}
			filter, err := validateBalanceFilter(h.rd, raw)
			if err != nil {
				return nil, err
			}
			if h.lister == nil {
				return nil, fmt.Errorf("businesslogic: balances.%s.list: bu ijroda qoldiq o'qish imkoni yo'q (ScriptContext.BalanceLists berilmagan)", h.rd.Name)
			}
			rows, err := h.lister(h.rd.Name, filter)
			if err != nil {
				return nil, fmt.Errorf("businesslogic: balances.%s.list: %w", h.rd.Name, err)
			}
			arr := make([]tengo.Object, 0, len(rows))
			for _, row := range rows {
				m := make(map[string]tengo.Object, len(h.rd.Dimensions)+len(h.rd.Resources))
				for _, d := range h.rd.Dimensions {
					o, err := queryResultValue(row.Dims[d.Name])
					if err != nil {
						return nil, fmt.Errorf("businesslogic: balances.%s.list: %s: %w", h.rd.Name, d.Name, err)
					}
					m[d.Name] = o
				}
				for _, res := range h.rd.Resources {
					v := decimal.Zero
					if s, ok := row.Resources[res.Name]; ok {
						if v, err = decimal.NewFromString(s); err != nil {
							return nil, fmt.Errorf("businesslogic: balances.%s.list: %s qoldig'i decimal emas (%q): %w", h.rd.Name, res.Name, s, err)
						}
					}
					m[res.Name] = &Decimal{Value: v}
				}
				arr = append(arr, &tengo.ImmutableMap{Value: m})
			}
			return &tengo.ImmutableArray{Value: arr}, nil
		},
	}
}

// newBalancesGlobal — Run() ichida bitta ijro uchun `balances` global'i.
func newBalancesGlobal(reg *metadata.SchemaRegistry, reader BalanceReader, lister BalanceLister, at BalanceAtReader) *balancesNamespace {
	return &balancesNamespace{reg: reg, reader: reader, lister: lister, at: at}
}

// queryNamespace — skriptga `query` global nomi bilan beriladigan obyekt
// (2026-09-23, so'rov tili — qarang query.go va docs/query_language.md):
//
//	rows := query.run("SELECT i.title AS t FROM Catalog.Items AS i WHERE i.price >= &Min", {Min: "100.00"})
//
// FAQAT `.run(src[, args])` bor. Natija — qatorlar massivi (o'zgarmas), har
// qator ustun nomi -> qiymat; decimal ustunlar Decimal bo'lib keladi (tabiiy
// operatorlar ishlaydi), vaqt — RFC3339 MATN ("devor soati", UI bilan bir xil
// konvensiya), NULL — undefined.
type queryNamespace struct {
	tengo.ObjectImpl
	runner QueryRunner
	// privileged - query.privileged (faqat asosiy obyektda): foydalanuvçining qator çeklovisiz öqiydi (2026-12-27).
	privileged *queryNamespace
	reg        *metadata.SchemaRegistry // query.account uchun (nil - account xato beradi)
	charts     map[string]*chartCache   // query.account: hisoblar rejasi keshi (bir ijro ichida)
}

func (q *queryNamespace) TypeName() string   { return "query" }
func (q *queryNamespace) String() string     { return "<query>" }
func (q *queryNamespace) IsFalsy() bool      { return false }
func (q *queryNamespace) Copy() tengo.Object { return q }

func (q *queryNamespace) IndexGet(index tengo.Object) (tengo.Object, error) {
	key, ok := index.(*tengo.String)
	if ok && key.Value == "run" {
		return &tengo.UserFunction{Name: "run", Value: q.run}, nil
	}
	if ok {
		if key.Value == "privileged" && q.privileged != nil {
			return q.privileged, nil
		}
		if f := q.queryHelper(key.Value); f != nil {
			return &tengo.UserFunction{Name: key.Value, Value: f}, nil
		}
	}
	more := ""
	if q.privileged != nil {
		more = ", privileged"
	}
	return nil, fmt.Errorf("businesslogic: query: noma'lum metod (bor: run, get, rows, find, title, slice_last, account%s)", more)
}

func (q *queryNamespace) run(args ...tengo.Object) (tengo.Object, error) {
	if len(args) < 1 || len(args) > 2 {
		return nil, fmt.Errorf("businesslogic: query.run(src[, args]) 1 yoki 2 ta argument talab qiladi, %d ta berildi", len(args))
	}
	src, ok := args[0].(*tengo.String)
	if !ok {
		return nil, fmt.Errorf("businesslogic: query.run: birinchi argument so'rov MATNI bo'lishi kerak, %s berildi", args[0].TypeName())
	}
	params := map[string]interface{}{}
	if len(args) == 2 {
		raw, err := mapArgToGo(args[1])
		if err != nil {
			return nil, fmt.Errorf("businesslogic: query.run: %w", err)
		}
		for name, v := range raw {
			cv, err := queryArgValue(v)
			if err != nil {
				return nil, fmt.Errorf("businesslogic: query.run: &%s parametri: %w", name, err)
			}
			params[name] = cv
		}
	}
	if q.runner == nil {
		return nil, fmt.Errorf("businesslogic: query.run: bu ijroda so'rov bajarish imkoni yo'q (ScriptContext.Query berilmagan)")
	}
	rows, err := q.runner(src.Value, params)
	if err != nil {
		return nil, fmt.Errorf("businesslogic: query.run: %w", err)
	}
	out := make([]tengo.Object, len(rows))
	for i, row := range rows {
		cells := make(map[string]tengo.Object, len(row))
		for name, v := range row {
			cell, err := queryResultValue(v)
			if err != nil {
				return nil, fmt.Errorf("businesslogic: query.run: %q ustuni: %w", name, err)
			}
			cells[name] = cell
		}
		out[i] = &tengo.ImmutableMap{Value: cells}
	}
	return &tengo.ImmutableArray{Value: out}, nil
}

// queryArgValue — skriptdan kelgan parametr qiymatini chaqiruvchi tushunadigan
// shaklga keltiradi. Decimal — kanonik MATN (float64 HECH QACHON, AGENTS.md
// qoida 1); qolganlari o'zgarishsiz (matn, butun, mantiqiy, vaqt matni).
func queryArgValue(v interface{}) (interface{}, error) {
	switch x := v.(type) {
	case *Decimal:
		return x.Value.String(), nil
	case float64, float32:
		return nil, fmt.Errorf("float qabul qilinmaydi — decimal qiymatni matn yoki decimal(...) bilan bering")
	case *ValueTable: // jadval parametri: `FROM &Rows(...)` (O101)
		rows := &tengo.Array{Value: x.rowObjects()}
		if err := noSelfRef("query", rows); err != nil {
			return nil, err
		}
		return queryArgValue(tengo.ToInterface(rows))
	case []interface{}: // röyxat parametri `IN (&Ids)` (O100) yoki jadval qatorlari
		out := make([]interface{}, len(x))
		for i, it := range x {
			if m, ok := it.(map[string]interface{}); ok {
				out[i] = queryRowValue(m)
				continue
			}
			cv, err := queryArgValue(it)
			if err != nil {
				return nil, fmt.Errorf("röyxatning %d-elementi: %w", i+1, err)
			}
			out[i] = cv
		}
		return out, nil
	default:
		return v, nil
	}
}

// queryRowValue - jadval qatori. Qaysi kalit ustun ekanini sörov biladi, şuning uçun ortiqça kalitdagi qiymat (float ham) bu yerda
// rad etilmaydi: ustunga tuşgan float'ni turi bilan sqlgen.BindArgs rad etadi.
func queryRowValue(m map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(m))
	for k, v := range m {
		if d, ok := v.(*Decimal); ok {
			v = d.Value.String()
		}
		out[k] = v
	}
	return out
}

// queryResultValue — natija qiymatini skript ko'radigan obyektga aylantiradi.
func queryResultValue(v interface{}) (tengo.Object, error) {
	switch x := v.(type) {
	case nil:
		return tengo.UndefinedValue, nil
	case decimal.Decimal:
		return &Decimal{Value: x}, nil
	case string:
		return &tengo.String{Value: x}, nil
	case int64:
		return &tengo.Int{Value: x}, nil
	case int:
		return &tengo.Int{Value: int64(x)}, nil
	case bool:
		if x {
			return tengo.TrueValue, nil
		}
		return tengo.FalseValue, nil
	case time.Time:
		return &tengo.String{Value: x.UTC().Format(time.RFC3339Nano)}, nil
	}
	return nil, fmt.Errorf("kutilmagan qiymat turi %T", v)
}

// newQueryGlobal — Run() ichida bitta ijro uchun `query` global'i. privileged - query.privileged uçun (nil - aniq xato);
// ötkaziş skriptida ikkalasi bitta: u doim çeklovsiz öqiydi.
func newQueryGlobal(runner, privileged QueryRunner, reg *metadata.SchemaRegistry) *queryNamespace {
	return &queryNamespace{runner: runner, reg: reg, privileged: &queryNamespace{runner: privileged, reg: reg}}
}

// fillNamespace — "asosida kiritish" skriptiga `fill` global nomi bilan beriladigan
// obyekt (2026-09-26, qarang fill.go):
//
//	fill.header.set({customer: source.supplier})
//	fill.rows.add({item: r.item, quantity: r.quantity})
//
// `fill.header` — nishon hujjat sarlavhasi (faqat `.set`), qolgan nomlar — uning
// tabel qismlari (faqat `.add`). Noma'lum nom uchun ANIQ xato (jim `undefined` emas).
type fillNamespace struct {
	tengo.ObjectImpl
	doc    *metadata.DocumentDef
	result *FillResult
}

func (f *fillNamespace) TypeName() string   { return "fill" }
func (f *fillNamespace) String() string     { return "<fill>" }
func (f *fillNamespace) IsFalsy() bool      { return false }
func (f *fillNamespace) Copy() tengo.Object { return f }

func (f *fillNamespace) IndexGet(index tengo.Object) (tengo.Object, error) {
	key, ok := index.(*tengo.String)
	if !ok {
		return nil, tengo.ErrInvalidIndexType
	}
	if key.Value == fillHeaderSectionName {
		return &fillHeaderHandle{doc: f.doc, result: f.result}, nil
	}
	if _, ok := f.doc.TabularSections[key.Value]; !ok {
		return nil, fmt.Errorf("businesslogic: fill.%s: Document.%s'da bunday tabel qism yo'q (sarlavha uchun fill.header.set(...))", key.Value, f.doc.Name)
	}
	return &fillSectionHandle{doc: f.doc, section: key.Value, result: f.result}, nil
}

// fillHeaderHandle — `fill.header`: FAQAT `.set(fields)` (bir necha marta chaqirilsa
// maydonlar qo'shilib boradi, bir xil maydon oxirgi qiymatni oladi).
type fillHeaderHandle struct {
	tengo.ObjectImpl
	doc    *metadata.DocumentDef
	result *FillResult
}

func (h *fillHeaderHandle) TypeName() string   { return "fill-header" }
func (h *fillHeaderHandle) String() string     { return "<fill.header>" }
func (h *fillHeaderHandle) IsFalsy() bool      { return false }
func (h *fillHeaderHandle) Copy() tengo.Object { return h }

func (h *fillHeaderHandle) IndexGet(index tengo.Object) (tengo.Object, error) {
	key, ok := index.(*tengo.String)
	if !ok || key.Value != "set" {
		return nil, fmt.Errorf("businesslogic: fill.header: noma'lum metod (faqat .set(fields) bor)")
	}
	return &tengo.UserFunction{
		Name: "set",
		Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("businesslogic: fill.header.set(fields) 1 ta argument talab qiladi, %d ta berildi", len(args))
			}
			raw, err := mapArgToGo(args[0])
			if err != nil {
				return nil, fmt.Errorf("businesslogic: fill.header.set: %w", err)
			}
			fields, err := validateFillHeader(h.doc, raw)
			if err != nil {
				return nil, err
			}
			for k, v := range fields {
				h.result.Header[k] = v
			}
			return tengo.UndefinedValue, nil
		},
	}, nil
}

// fillSectionHandle — `fill.<Qism>`: FAQAT `.add(fields)` (har chaqiruv — bitta qator).
type fillSectionHandle struct {
	tengo.ObjectImpl
	doc     *metadata.DocumentDef
	section string
	result  *FillResult
}

func (h *fillSectionHandle) TypeName() string   { return "fill-section" }
func (h *fillSectionHandle) String() string     { return fmt.Sprintf("<fill.%s>", h.section) }
func (h *fillSectionHandle) IsFalsy() bool      { return false }
func (h *fillSectionHandle) Copy() tengo.Object { return h }

func (h *fillSectionHandle) IndexGet(index tengo.Object) (tengo.Object, error) {
	key, ok := index.(*tengo.String)
	if !ok || key.Value != "add" {
		return nil, fmt.Errorf("businesslogic: fill.%s: noma'lum metod (faqat .add(fields) bor)", h.section)
	}
	return &tengo.UserFunction{
		Name: "add",
		Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("businesslogic: fill.%s.add(fields) 1 ta argument talab qiladi, %d ta berildi", h.section, len(args))
			}
			raw, err := mapArgToGo(args[0])
			if err != nil {
				return nil, fmt.Errorf("businesslogic: fill.%s.add: %w", h.section, err)
			}
			row, err := validateFillRow(h.doc, h.section, raw)
			if err != nil {
				return nil, err
			}
			h.result.Sections[h.section] = append(h.result.Sections[h.section], row)
			return tengo.UndefinedValue, nil
		},
	}, nil
}

// newFillGlobal — bitta "asosida kiritish" ijrosi uchun `fill` global'i.
func newFillGlobal(doc *metadata.DocumentDef, result *FillResult) *fillNamespace {
	return &fillNamespace{doc: doc, result: result}
}
