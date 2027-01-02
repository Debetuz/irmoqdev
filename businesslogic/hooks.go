package businesslogic

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"time"

	"github.com/d5/tengo/v2"
	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Yozishdan oldingi tekshiruv va o'tkazishdan oldingi savol (B67, 2026-12-01; 1C ПередЗаписью va
// ПередПроведением, OneBase "Серверные события записи формы", "Вопрос пользователю перед проведением").
//
//	before_write: |                       # ma'lumotnoma va hujjat: har yozishdan oldin (UI, API, import)
//	  if object.tin == "" && object.pinfl == "" { reject("ИНН ёки ПИНФЛ киритинг") }
//	  if is_new && object.code == "" { set({code: "K-" + object.title}) }
//
//	post_question: |                      # hujjat: foydalanuvchi interfeysda "O'tkazish" bosganda
//	  total := decimal("0")
//	  for r in rows { total = total + decimal(r.amount) }
//	  if total > decimal("100000000") { ask("Summa 100 mln dan katta. O'tkazilsinmi?") }
//
// Global'lar: `object` (ma'lumotnoma maydonlari yoki hujjat sarlavhasi - yoziladigan YAKUNIY holat: tahrirda
// bazadagi qiymatlar ustiga yangilari), hujjatda tabel qismlari o'z nomi bilan (`rows`), `is_new`, `id`, `user`,
// `query`, `constants`, `decimal`, `reject`. Decimal maydonlar - Decimal (tabiiy operatorlar), vaqt - RFC3339 matn,
// bo'sh havola/son - undefined. `before_write` da `set({...})` - yoziladigan qiymatlarni o'zgartiradi (API'dagi
// kabi tekshiriladi); `post_question` da `ask(matn)` - foydalanuvchiga savol (rozi bo'lsa skript `confirmed = true`
// bilan qayta bajariladi va ask e'tiborsiz). Ikkalasi ham bazaga hech narsa yozmaydi.
//
//	before_delete: |                      # maʼlumotnoma va hujjat: foydalanuvçi öçirişga belgilaşidan oldin
//	  if object.code == "MAIN" { reject("Asosiy ombor öçirilmaydi") }
//
//	before_unpost: |                      # hujjat: foydalanuvçi ötkazişni bekor qilişidan oldin
//	  if object.state == "shipped" { reject("Yuk jönatilgan: " + object.number) }
//
// Bu ikkitasida `object` - bazadagi joriy holat; hujjatda unga `date`, `number`, `state`, `posted` ham qöşiladi. `set`,
// `ask` va `is_new` yöq. Yozuv skript körgan versiyaga bog'langan (document.WithBefore).

// HookContext — bitta chaqiruv konteksti.
type HookContext struct {
	Name        string // "Catalog.Counterparties" / "Document.Sale" (xato matni uchun)
	Fields      []metadata.FieldDef
	Object      map[string]interface{}
	SectionDefs map[string][]metadata.FieldDef
	Sections    map[string][]map[string]interface{}
	IsNew       bool
	ID          string
	User        string
	Confirmed   bool
	Query       QueryRunner
	Constants   map[string]interface{}

	// QueryPrivileged - query.privileged: foydalanuvçining qator çeklovisiz (2026-12-27). nil - skriptda aniq xato.
	QueryPrivileged QueryRunner

	// Ctx va Debug - faqat veb-otladchikda (debug.go): Ctx bekor bölsa skript töxtaydi.
	Ctx   context.Context
	Debug Debugger
}

// HookResult — `set` bilan berilgan qiymatlar (JSON ko'rinishida: decimal - matn, son - json.Number) va savol.
type HookResult struct {
	Set      map[string]interface{}
	Question string
	Messages []string // user_message(...) (2026-12-07; post_question da yöq)
}

// RunBeforeWrite — `before_write` skripti.
func RunBeforeWrite(reg *metadata.SchemaRegistry, script string, ctx HookContext) (*HookResult, error) {
	return runHook(reg, script, ctx, hookWrite)
}

// RunPostQuestion — `post_question` skripti.
func RunPostQuestion(reg *metadata.SchemaRegistry, script string, ctx HookContext) (*HookResult, error) {
	return runHook(reg, script, ctx, hookQuestion)
}

// RunBefore - `before_delete` va `before_unpost` skripti: amalni faqat rad etişi (reject) yoki xabar berişi mumkin.
func RunBefore(reg *metadata.SchemaRegistry, script string, ctx HookContext) (*HookResult, error) {
	return runHook(reg, script, ctx, hookBefore)
}

// hookKind - skriptga umumiylaridan taşqari qaysi global'lar beriladi.
type hookKind int

const (
	hookWrite    hookKind = iota // is_new, confirmed, set, user_message
	hookQuestion                 // is_new, confirmed, ask
	hookBefore                   // user_message
)

func runHook(reg *metadata.SchemaRegistry, script string, ctx HookContext, kind hookKind) (*HookResult, error) {
	res := &HookResult{Set: map[string]interface{}{}}
	names := []string{"object", "id", "user", "constants"}
	if kind != hookBefore {
		names = append(names, "is_new", "confirmed")
	}
	names = append(names, sortedSectionNames(ctx.SectionDefs)...)
	s, limit := prepareDebug(reg, "", script, names, ctx.Debug)
	obj, err := hookMap(ctx.Fields, ctx.Object)
	if err != nil {
		return nil, fmt.Errorf("businesslogic: %s: object: %w", ctx.Name, err)
	}
	type global struct {
		name string
		v    interface{}
	}
	globals := []global{
		{"object", obj},
		{"id", ctx.ID},
		{"user", ctx.User},
		{"decimal", NewDecimalConstructor()},
		{"reject", newRejectFunction()},
		{"query", newQueryGlobal(ctx.Query, ctx.QueryPrivileged, reg)},
	}
	if kind != hookBefore {
		globals = append(globals, global{"is_new", ctx.IsNew}, global{"confirmed", ctx.Confirmed})
	}
	if kind != hookQuestion {
		globals = append(globals, global{"user_message", newUserMessageFunction(ctx.Ctx, &res.Messages)})
	}
	known := map[string]metadata.FieldDef{}
	for _, f := range ctx.Fields {
		known[f.Name] = f
	}
	switch kind {
	case hookWrite:
		globals = append(globals, global{"set", &tengo.UserFunction{Name: "set", Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("set(fields) 1 ta argument talab qiladi")
			}
			raw, err := mapArgToGo(args[0])
			if err != nil {
				return nil, fmt.Errorf("set: %w", err)
			}
			for k, v := range raw {
				if _, ok := known[k]; !ok {
					return nil, fmt.Errorf("set: noma'lum maydon %q", k)
				}
				jv, err := hookJSONValue(v)
				if err != nil {
					return nil, fmt.Errorf("set: %s: %w", k, err)
				}
				res.Set[k] = jv
			}
			return tengo.UndefinedValue, nil
		}}})
	case hookQuestion:
		globals = append(globals, global{"ask", &tengo.UserFunction{Name: "ask", Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("ask(matn) 1 ta argument talab qiladi")
			}
			q, langs, err := langText(args[0])
			if err != nil {
				return nil, fmt.Errorf("ask: %w", err)
			}
			if langs != nil {
				l := langOf(ctx.Ctx)
				q = pickLang(langs, l.lang, l.main)
			}
			if q == "" {
				return nil, fmt.Errorf("ask: savol matni bo'sh")
			}
			if !ctx.Confirmed && res.Question == "" {
				res.Question = q
			}
			return tengo.UndefinedValue, nil
		}}})
	}
	for _, g := range globals {
		if err := s.Add(g.name, g.v); err != nil {
			return nil, fmt.Errorf("businesslogic: %s: %s: %w", ctx.Name, g.name, err)
		}
	}
	for _, name := range sortedSectionNames(ctx.SectionDefs) {
		rows := make([]interface{}, 0, len(ctx.Sections[name]))
		for _, r := range ctx.Sections[name] {
			m, err := hookMap(ctx.SectionDefs[name], r)
			if err != nil {
				return nil, fmt.Errorf("businesslogic: %s: %s: %w", ctx.Name, name, err)
			}
			rows = append(rows, m)
		}
		if err := s.Add(name, &tengo.ImmutableArray{Value: toObjects(rows)}); err != nil {
			return nil, fmt.Errorf("businesslogic: %s: %s: %w", ctx.Name, name, err)
		}
	}
	if err := addConstantsGlobal(s, ctx.Constants); err != nil {
		return nil, err
	}
	if _, err := runScript(ctx.Ctx, s, limit); err != nil {
		return nil, fmt.Errorf("businesslogic: %s: %w", ctx.Name, err)
	}
	return res, nil
}

func toObjects(in []interface{}) []tengo.Object {
	out := make([]tengo.Object, len(in))
	for i, v := range in {
		out[i] = v.(tengo.Object)
	}
	return out
}

func sortedSectionNames(m map[string][]metadata.FieldDef) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// hookMap — maydon qiymatlari skript uchun: decimal -> Decimal, vaqt -> RFC3339 matn, nil -> undefined.
func hookMap(fields []metadata.FieldDef, vals map[string]interface{}) (tengo.Object, error) {
	m := make(map[string]tengo.Object, len(fields))
	for _, f := range fields {
		v, ok := vals[f.Name]
		if !ok || v == nil {
			if f.Type == metadata.TypeString {
				m[f.Name] = &tengo.String{} // ixtiyoriy matn bazada "" sifatida saqlanadi
			} else {
				m[f.Name] = tengo.UndefinedValue
			}
			continue
		}
		if f.Type == metadata.TypeDecimal {
			var d decimal.Decimal
			switch x := v.(type) {
			case decimal.Decimal:
				d = x
			case string:
				p, err := decimal.NewFromString(x)
				if err != nil {
					return nil, fmt.Errorf("%s: %w", f.Name, err)
				}
				d = p
			default:
				return nil, fmt.Errorf("%s: decimal kutilgan, %T", f.Name, v)
			}
			m[f.Name] = &Decimal{Value: d}
			continue
		}
		switch x := v.(type) {
		case time.Time:
			m[f.Name] = &tengo.String{Value: x.UTC().Format(time.RFC3339)}
			continue
		case json.Number:
			if i, err := x.Int64(); err == nil {
				m[f.Name] = &tengo.Int{Value: i}
				continue
			}
		case map[string]interface{}: // ПВХ xususiyatlari
			o, err := tengo.FromInterface(x)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", f.Name, err)
			}
			m[f.Name] = o
			continue
		}
		o, err := queryResultValue(v)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Name, err)
		}
		m[f.Name] = o
	}
	return &tengo.ImmutableMap{Value: m}, nil
}

// hookJSONValue — `set` qiymati JSON so'rovidagi ko'rinishga (API tekshiruvi o'zgarishsiz qo'llanadi).
func hookJSONValue(v interface{}) (interface{}, error) {
	switch x := v.(type) {
	case nil:
		return nil, nil
	case *Decimal:
		return x.Value.String(), nil
	case Decimal:
		return x.Value.String(), nil
	case int64:
		return json.Number(strconv.FormatInt(x, 10)), nil
	case int:
		return json.Number(strconv.Itoa(x)), nil
	case float64:
		return nil, fmt.Errorf("kasr son float sifatida berilmaydi - decimal(\"...\") ishlating")
	case string, bool:
		return x, nil
	case map[string]interface{}:
		out := make(map[string]interface{}, len(x))
		for k, e := range x {
			jv, err := hookJSONValue(e)
			if err != nil {
				return nil, err
			}
			out[k] = jv
		}
		return out, nil
	}
	return nil, fmt.Errorf("kutilmagan qiymat turi %T", v)
}
