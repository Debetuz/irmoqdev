package businesslogic

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/d5/tengo/v2"
	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Ishlov (Processor, 1C: Обработка, §8.2) skripti (2026-10-02). Bazada saqlanmaydi: bir martalik algoritm
// (import, ommaviy yaratish). Skript:
//
//	for i, row in params.names {       // params — kirish parametrlari (decimal — MATN: decimal(...) bilan o'rang)
//	    catalogs.Items.add({title: row, unit: params.unit, price: decimal("0")})
//	}
//	log("tayyor")
//
// Global'lar: `params`, `catalogs.<Nom>.add({...})` (ma'lumotnoma elementi — BUFERGA, bazaga ishlov tugagach
// chaqiruvchi bitta tranzaksiyada yozadi; barcha rekvizitlar majburiy; yangi elementning id'sini qaytaradi),
// `documents.<Nom>.add({header, sections, post})` (2026-12-07: hujjat — BUFERGA, elementlar bilan bitta
// tranzaksiyada yoziladi, id qaytaradi; `post: true` - yozilgach odatdagi o'tkazish bilan o'tkaziladi),
// `log(...)` (natija xabarlari), `query.run(...)`, `decimal`, `reject`. Registr harakati va provodka to'g'ridan-
// to'g'ri yozilmaydi — faqat hujjatni o'tkazish orqali (Business Logic qoidalari buzilmasin). Xato holatida
// QISMAN natija qaytmaydi.

const (
	processorMaxCreates = 10000
	processorMaxLog     = 1000
)

// CatalogCreate — ishlov yaratmoqchi bo'lgan ma'lumotnoma elementi (rekvizitlar kanonik shaklda: decimal — MATN).
type CatalogCreate struct {
	Catalog string
	ID      string // 2026-12-07: add() vaqtida beriladi (UUIDv7) va skriptga qaytariladi - hujjat unga havola qila oladi
	Fields  map[string]interface{}
}

// ProcessorContext — ishlov ijrosi uchun kirish.
type ProcessorContext struct {
	Processor *metadata.ProcessorDef
	Params    map[string]interface{}
	Query     QueryRunner
	Constants map[string]interface{} // 2026-12-01, qarang ScriptContext.Constants
	Debug     Debugger               // B53, qarang ScriptContext.Debug
	OneC      OneCReader             // 2026-12-06: `onec.<ulanish>.list/get`; nil - aniq xato
	Endpoints HTTPEndpointCaller     // 2026-12-08: `http.call(nom, ...)` - app.yaml http_endpoints; nil - aniq xato
	AI        AIRunner               // 2026-12-08: `ai.ask` / `ai.extract`; nil - aniq xato (SI sozlanmagan)
	Mail      MailReader             // 2026-12-18: `mail.receive(quti, ...)` - app.yaml mailboxes; nil - aniq xato
	Telegram  TelegramLinker         // 2026-12-08: `telegram.link_code`; nil - kontekstda yo'q
	Bot       *BotMessage            // 2026-12-08: bot ishlovchisi sifatida ishga tushganda - `message` va `reply`
	Print     PrintRenderer          // 0.30: `print.pdf(...)`; nil - aniq xato
	Call      *PhoneCall             // O148: telefon liniyasi işlovçisi yoki asbobi sifatida - `call` (phone.go)
	// Fon ishi (2026-12-07): Ctx - bekor qilish (nil - bekor qilinmaydi), Timeout - vaqt chegarasi (0 - ScriptTimeout),
	// Progress - `progress(done, total[, matn])` chaqiruvi (nil - jim e'tiborsiz qoldiriladi).
	Ctx      context.Context
	Timeout  time.Duration
	Progress func(done, total int64, msg string)
	// Natija jadvali (2026-12-08, `result:`): Preview - "o'qish" bosqichi; Selected - "bajarish" bosqichida
	// foydalanuvchi belgilagan qator kalitlari (processor_result.go).
	Preview  bool
	Selected map[string]bool
	// Preparing - amal tayyorlanyapti, foydalanuvçi hali tasdiqlamagan (SI asbobi, O143): taşqi tizimga faqat GET ketadi.
	Preparing bool
	// Approved - tasdiqlangan SI amalida foydalanuvçi körgan taşqi sörov (ExternalRequestError.Request): birinçisi boşqa bölsa yuborilmaydi.
	Approved string

	// QueryPrivileged - query.privileged: foydalanuvçining qator çeklovisiz (2026-12-27). nil - skriptda aniq xato.
	QueryPrivileged QueryRunner
}

// ProcessorResult — ishlov natijasi.
type ProcessorResult struct {
	Log     []string
	Creates []CatalogCreate
	Updates []CatalogUpdate // B50b: catalogs.<Nom>.set(id, fields)
	// Documents — `documents.<Nom>.add({...})` (2026-12-07): elementlardan KEYIN, shu tranzaksiyada yoziladi.
	Documents []DocumentCreate
	// Notifications — `notify(...)` (B72): ishlov muvaffaqiyatli tugagach yuboriladi.
	Notifications []Notification
	// Messages — `user_message(...)` (2026-12-07): javobda foydalanuvchiga.
	Messages []string
	// Rows — natija jadvali (`result.add`, 2026-12-08); `result:` e'lon qilinmagan ishlovda nil.
	Rows []ResultRow
	// Telegram — `telegram.send` / `reply` (2026-12-08): ishlov muvaffaqiyatli tugagach yuboriladi.
	Telegram []TelegramSend
	// Broadcasts — `telegram.broadcast(...)` (0.30): ishlov muvaffaqiyatli tugagach navbatga qo'yiladi.
	Broadcasts []TelegramBroadcast
	// Datasets — `dataset.put(...)` (0.30 BI-1): nusxa işlov muvaffaqiyatli tugagaç almaşadi.
	Datasets []DatasetPut
	// Open — `open_list / open_report / open_form` (2026-12-18, links.go): işlov tugagaç foydalanuvçida oçiladi.
	Open []OpenLink
}

// validateCatalogCreate — `catalogs.<Nom>.add(fields)`: faqat rekvizitlar, hammasi majburiy, kanonik qiymatlar.
func validateCatalogCreate(cat *metadata.CatalogDef, raw map[string]interface{}) (map[string]interface{}, error) {
	out := make(map[string]interface{}, len(raw))
	for name, v := range raw {
		f, ok := cat.Attr(name)
		if !ok {
			return nil, fmt.Errorf("businesslogic: catalogs.%s.add: Catalog.%s'da %q rekviziti yo'q", cat.Name, cat.Name, name)
		}
		cv, err := convertFieldValue(f, v)
		if err != nil {
			return nil, fmt.Errorf("businesslogic: catalogs.%s.add: %s: %w", cat.Name, name, err)
		}
		out[name] = cv
	}
	for _, f := range cat.Attributes {
		if _, ok := out[f.Name]; !ok {
			if _, isChars := f.RefChartOfCharacteristics(); isChars && f.Type == metadata.TypeRef {
				continue // ПВХ xususiyatlari ixtiyoriy
			}
			if cat.Hierarchical && f.Name == metadata.HierarchyIsGroup {
				out[f.Name] = false // ierarxik: berilmasa — element (2026-12-01)
				continue
			}
			if g, _ := out[metadata.HierarchyIsGroup].(bool); f.Optional || (g && f.GroupOptional) {
				if f.Type == metadata.TypeString {
					out[f.Name] = ""
				} else {
					out[f.Name] = nil
				}
				continue
			}
			return nil, fmt.Errorf("businesslogic: catalogs.%s.add: %q rekviziti berilmagan (barcha rekvizitlar majburiy)", cat.Name, f.Name)
		}
	}
	return out, nil
}

type processorCatalogs struct {
	tengo.ObjectImpl
	reg    *metadata.SchemaRegistry
	result *ProcessorResult
}

func (p *processorCatalogs) TypeName() string   { return "catalogs" }
func (p *processorCatalogs) String() string     { return "<catalogs>" }
func (p *processorCatalogs) IsFalsy() bool      { return false }
func (p *processorCatalogs) Copy() tengo.Object { return p }

func (p *processorCatalogs) IndexGet(index tengo.Object) (tengo.Object, error) {
	key, ok := index.(*tengo.String)
	if !ok {
		return nil, tengo.ErrInvalidIndexType
	}
	cat, ok := p.reg.Catalog(key.Value)
	if !ok {
		return nil, fmt.Errorf("businesslogic: catalogs.%s: sxemada bunday ma'lumotnoma yo'q", key.Value)
	}
	return &processorCatalogHandle{cat: cat, result: p.result}, nil
}

type processorCatalogHandle struct {
	tengo.ObjectImpl
	cat    *metadata.CatalogDef
	result *ProcessorResult
}

func (h *processorCatalogHandle) TypeName() string   { return "catalog" }
func (h *processorCatalogHandle) String() string     { return "<catalogs." + h.cat.Name + ">" }
func (h *processorCatalogHandle) IsFalsy() bool      { return false }
func (h *processorCatalogHandle) Copy() tengo.Object { return h }

func (h *processorCatalogHandle) IndexGet(index tengo.Object) (tengo.Object, error) {
	key, ok := index.(*tengo.String)
	if ok && key.Value == "set" {
		return h.setFunc(), nil
	}
	if !ok || key.Value != "add" {
		return nil, fmt.Errorf("businesslogic: catalogs.%s: noma'lum metod (.add(fields) va .set(id, fields) bor)", h.cat.Name)
	}
	return &tengo.UserFunction{Name: "add", Value: func(args ...tengo.Object) (tengo.Object, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("businesslogic: catalogs.%s.add(fields) 1 ta argument talab qiladi, %d ta berildi", h.cat.Name, len(args))
		}
		raw, err := mapArgToGo(args[0])
		if err != nil {
			return nil, fmt.Errorf("businesslogic: catalogs.%s.add: %w", h.cat.Name, err)
		}
		fields, err := validateCatalogCreate(h.cat, raw)
		if err != nil {
			return nil, err
		}
		if len(h.result.Creates) >= processorMaxCreates {
			return nil, fmt.Errorf("businesslogic: ishlov %d tadan ortiq element yarata olmaydi", processorMaxCreates)
		}
		id, err := uuid.NewV7()
		if err != nil {
			return nil, err
		}
		h.result.Creates = append(h.result.Creates, CatalogCreate{Catalog: h.cat.Name, ID: id.String(), Fields: fields})
		return &tengo.String{Value: id.String()}, nil
	}}, nil
}

// RunProcessor — ishlov skriptini bajaradi.
func (e *TengoEngine) RunProcessor(reg *metadata.SchemaRegistry, ctx ProcessorContext) (*ProcessorResult, error) {
	if reg == nil || ctx.Processor == nil {
		return nil, fmt.Errorf("businesslogic: RunProcessor: reg va Processor majburiy")
	}
	globals := []string{"params", "constants"}
	if len(ctx.Processor.Result) > 0 {
		globals = append(globals, "preview")
	}
	if ctx.Bot != nil {
		globals = append(globals, "message")
	}
	if ctx.Call != nil {
		globals = append(globals, "call")
	}
	s, limit := prepareDebug(reg, "", ctx.Processor.TengoScript, globals, ctx.Debug)
	params := ctx.Params
	if params == nil {
		params = map[string]interface{}{}
	}
	result := &ProcessorResult{}
	var allowedDomains []string
	if reg.App != nil && ctx.Call == nil { // telefon suhbatida taşqi sörov yöq: notaniş odam gapi uni boşqarmasin
		allowedDomains = reg.App.HTTPAllowedDomains
	}
	adds := []struct {
		name string
		v    interface{}
	}{
		{"params", params},
		{"decimal", NewDecimalConstructor()},
		{"reject", newRejectFunction()},
		{"query", newQueryGlobal(ctx.Query, ctx.QueryPrivileged, reg)},
		{"http", newHTTPGlobal(allowedDomains, ctx.Endpoints, &externalGate{preparing: ctx.Preparing, approved: ctx.Approved})},
		{"onec", newOneCGlobal(ctx.OneC)},
		{"ai", newAIGlobal(ctx.AI)},
		{"mail", newMailGlobal(ctx.Mail)},
		{"telegram", newTelegramGlobal(&result.Telegram, ctx.Telegram, &result.Broadcasts, ctx.Bot)},
		{"print", newPrintGlobal(ctx.Print)},
		{"dataset", newDatasetGlobal(&result.Datasets, reg)},
		{"catalogs", &processorCatalogs{reg: reg, result: result}},
		{"documents", &scriptDocuments{reg: reg, list: &result.Documents, max: processorMaxCreates, allowPost: true}},
		{"log", &tengo.UserFunction{Name: "log", Value: func(args ...tengo.Object) (tengo.Object, error) {
			parts := make([]string, len(args))
			for i, a := range args {
				if str, ok := a.(*tengo.String); ok {
					parts[i] = str.Value
				} else {
					parts[i] = a.String()
				}
			}
			if len(result.Log) >= processorMaxLog {
				return tengo.UndefinedValue, nil // juda ko'p xabar — jim kesiladi
			}
			result.Log = append(result.Log, strings.Join(parts, " "))
			return tengo.UndefinedValue, nil
		}}},
	}
	for _, a := range adds {
		if err := s.Add(a.name, a.v); err != nil {
			return nil, fmt.Errorf("businesslogic: RunProcessor: %s global'ini qo'shib bo'lmadi: %w", a.name, err)
		}
	}
	if err := s.Add("user_message", newUserMessageFunction(ctx.Ctx, &result.Messages)); err != nil {
		return nil, fmt.Errorf("businesslogic: RunProcessor: user_message: %w", err)
	}
	if err := s.Add("notify", newNotifyFunction(&result.Notifications, reg)); err != nil {
		return nil, fmt.Errorf("businesslogic: RunProcessor: notify global'ini qo'shib bo'lmadi: %w", err)
	}
	if err := s.Add("link", newLinkGlobal(reg)); err != nil {
		return nil, fmt.Errorf("businesslogic: RunProcessor: link: %w", err)
	}
	for n, fn := range newOpenFunctions(reg, &result.Open) {
		if err := s.Add(n, fn); err != nil {
			return nil, fmt.Errorf("businesslogic: RunProcessor: %s: %w", n, err)
		}
	}
	if ctx.Bot != nil {
		msg, err := goToTengoSafe(ctx.Bot.Fields)
		if err != nil {
			return nil, fmt.Errorf("businesslogic: RunProcessor: message: %w", err)
		}
		if err := s.Add("message", msg); err != nil {
			return nil, fmt.Errorf("businesslogic: RunProcessor: message: %w", err)
		}
		if err := s.Add("reply", newReplyFunction(&result.Telegram, ctx.Bot.Bot, ctx.Bot.ChatID)); err != nil {
			return nil, fmt.Errorf("businesslogic: RunProcessor: reply: %w", err)
		}
	}
	if ctx.Call != nil {
		call, err := newCallGlobal(ctx.Call)
		if err != nil {
			return nil, fmt.Errorf("businesslogic: RunProcessor: %w", err)
		}
		if err := s.Add("call", call); err != nil {
			return nil, fmt.Errorf("businesslogic: RunProcessor: call: %w", err)
		}
	}
	if err := s.Add("progress", newProgressFunction(ctx.Progress)); err != nil {
		return nil, fmt.Errorf("businesslogic: RunProcessor: progress global'ini qo'shib bo'lmadi: %w", err)
	}
	if err := addConstantsGlobal(s, ctx.Constants); err != nil {
		return nil, err
	}
	if len(ctx.Processor.Result) > 0 {
		if err := addResultGlobals(s, ctx, result); err != nil {
			return nil, err
		}
	}
	if ctx.Timeout > 0 && ctx.Debug == nil {
		limit = ctx.Timeout
	}
	if _, err := runScript(ctx.Ctx, s, limit); err != nil {
		if ctx.Ctx != nil && errors.Is(ctx.Ctx.Err(), context.Canceled) {
			return nil, fmt.Errorf("businesslogic: RunProcessor: %s: %w", ctx.Processor.Name, ErrCanceled)
		}
		return nil, fmt.Errorf("businesslogic: RunProcessor: %s: skript ijrosida xato: %w", ctx.Processor.Name, err)
	}
	return result, nil
}

// RunProcessor — qulaylik uchun (Run bilan bir xil naqsh).
func RunProcessor(reg *metadata.SchemaRegistry, ctx ProcessorContext) (*ProcessorResult, error) {
	return NewTengoEngine().RunProcessor(reg, ctx)
}

// CatalogUpdate - mavjud ma'lumotnoma elementining o'zgaradigan rekvizitlari (B50b: yangilash ishlovchilari
// mavjud ma'lumotni yangi tuzilmaga keltiradi). Faqat berilgan rekvizitlar yoziladi.
type CatalogUpdate struct {
	Catalog string
	ID      string
	Fields  map[string]interface{}
}

// setFunc - `catalogs.<Nom>.set(id, {rekvizit: qiymat})`: BUFERGA (bazaga ishlov tugagach, yaratishlar bilan bir
// tranzaksiyada yoziladi). Rekvizit nomi va qiymat turi tekshiriladi; berilmagan rekvizitlar o'zgarmaydi.
func (h *processorCatalogHandle) setFunc() tengo.Object {
	return &tengo.UserFunction{Name: "set", Value: func(args ...tengo.Object) (tengo.Object, error) {
		if len(args) != 2 {
			return nil, fmt.Errorf("businesslogic: catalogs.%s.set(id, fields) 2 ta argument talab qiladi, %d ta berildi", h.cat.Name, len(args))
		}
		id, ok := args[0].(*tengo.String)
		if !ok || id.Value == "" {
			return nil, fmt.Errorf("businesslogic: catalogs.%s.set: id matn bo'lishi kerak", h.cat.Name)
		}
		raw, err := mapArgToGo(args[1])
		if err != nil {
			return nil, fmt.Errorf("businesslogic: catalogs.%s.set: %w", h.cat.Name, err)
		}
		if len(raw) == 0 {
			return nil, fmt.Errorf("businesslogic: catalogs.%s.set: kamida bitta rekvizit kerak", h.cat.Name)
		}
		fields := make(map[string]interface{}, len(raw))
		for name, v := range raw {
			f, ok := h.cat.Attr(name)
			if !ok {
				return nil, fmt.Errorf("businesslogic: catalogs.%s.set: Catalog.%s'da %q rekviziti yo'q", h.cat.Name, h.cat.Name, name)
			}
			cv, err := convertFieldValue(f, v)
			if err != nil {
				return nil, fmt.Errorf("businesslogic: catalogs.%s.set: %s: %w", h.cat.Name, name, err)
			}
			fields[name] = cv
		}
		if len(h.result.Creates)+len(h.result.Updates) >= processorMaxCreates {
			return nil, fmt.Errorf("businesslogic: ishlov %d tadan ortiq elementni o'zgartira olmaydi", processorMaxCreates)
		}
		h.result.Updates = append(h.result.Updates, CatalogUpdate{Catalog: h.cat.Name, ID: id.Value, Fields: fields})
		return tengo.UndefinedValue, nil
	}}
}

// ErrCanceled — fon ishi foydalanuvchi tomonidan bekor qilindi (2026-12-07).
var ErrCanceled = errors.New("bekor qilindi")

// newProgressFunction — `progress(done, total[, matn])`: fon ishining holati (2026-12-07). done/total — butun
// sonlar (0 <= done, total >= 0; total 0 - noma'lum), matn ixtiyoriy. Oddiy (fon bo'lmagan) ishlovda ham
// chaqirilishi mumkin — e'tiborsiz qoldiriladi, shuning uchun bir skript ikkala rejimda ishlaydi.
func newProgressFunction(fn func(done, total int64, msg string)) *tengo.UserFunction {
	return &tengo.UserFunction{Name: "progress", Value: func(args ...tengo.Object) (tengo.Object, error) {
		if len(args) < 2 || len(args) > 3 {
			return nil, fmt.Errorf("progress(done, total[, matn]) 2 yoki 3 ta argument talab qiladi, berildi %d", len(args))
		}
		num := func(i int, what string) (int64, error) {
			switch v := args[i].(type) {
			case *tengo.Int:
				if v.Value < 0 {
					return 0, fmt.Errorf("progress: %s manfiy bo'lmasligi kerak", what)
				}
				return v.Value, nil
			}
			return 0, fmt.Errorf("progress: %s butun son bo'lishi kerak, berildi %s", what, args[i].TypeName())
		}
		done, err := num(0, "done")
		if err != nil {
			return nil, err
		}
		total, err := num(1, "total")
		if err != nil {
			return nil, err
		}
		msg := ""
		if len(args) == 3 {
			str, ok := args[2].(*tengo.String)
			if !ok {
				return nil, fmt.Errorf("progress: matn satr bo'lishi kerak, berildi %s", args[2].TypeName())
			}
			msg = str.Value
			if len(msg) > 500 {
				msg = strings.ToValidUTF8(msg[:500], "")
			}
		}
		if fn != nil {
			fn(done, total, msg)
		}
		return tengo.UndefinedValue, nil
	}}
}
