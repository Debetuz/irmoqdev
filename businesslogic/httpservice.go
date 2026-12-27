package businesslogic

import (
	"context"
	"fmt"
	"time"

	"github.com/d5/tengo/v2"
	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/metadata"
)

// HTTP servis ishlovchisi (2026-12-01; qarang metadata/httpservice.go). Ishlov (processor)
// bilan bir xil intizom: skript bazaga to'g'ridan-to'g'ri YOZMAYDI — `catalogs.X.add` va
// `documents.X.add` buferga yig'adi, chaqiruvchi (api) skript muvaffaqiyatli tugagach
// ularni bitta tranzaksiyada yozadi. Global'lar:
//
//	request    — {method, path, params, query, body, user}
//	respond(status, body) — javob (oxirgi chaqiruv amal qiladi; chaqirilmasa — 200, body yo'q)
//	query, constants, decimal, reject, log
//	catalogs.<Nom>.add({...}), documents.<Nom>.add({header: {...}, sections: {...}})
//
// Javob tanasidagi Decimal — matn (aniqlik), boshqa qiymatlar JSON'ga odatdagidek.

// HTTPRequest — skriptga beriladigan so'rov.
type HTTPRequest struct {
	Method string
	Path   string
	Params map[string]string
	Query  map[string]string
	Body   interface{} // JSON (sonlar: butun — int64, kasr — matn)
	User   string
}

// HTTPServiceTimeout — HTTP servis skriptining eng uzun vaqti (tashqi chaqiruv — qisqaroq).
var HTTPServiceTimeout = 30 * time.Second

// HTTPServiceContext — ishlovchi uchun kirish.
type HTTPServiceContext struct {
	Ctx       context.Context // so'rov konteksti (mijoz uzilsa skript to'xtaydi)
	Service   *metadata.HTTPServiceDef
	Handler   *metadata.HTTPHandlerDef
	Request   HTTPRequest
	Query     QueryRunner
	Constants map[string]interface{}

	// QueryPrivileged - query.privileged: foydalanuvçining qator çeklovisiz (2026-12-27). nil - skriptda aniq xato.
	QueryPrivileged QueryRunner
}

// DocumentCreate — `documents.X.add` buferi (sarlavha va tabel qismlari JSON shaklida,
// decimal — matn; tekshiruv yozishda, api tomonidan).
type DocumentCreate struct {
	Document string
	ID       string // 2026-12-07: add() vaqtida beriladi (UUIDv7) va skriptga qaytariladi
	Header   map[string]interface{}
	Sections map[string]interface{}
	Post     bool // faqat ishlovda (`post: true`): yozilgach o'tkaziladi
}

// HTTPServiceResult — ishlovchi natijasi.
type HTTPServiceResult struct {
	Status    int
	Body      interface{}
	HasBody   bool
	Log       []string
	Creates   []CatalogCreate
	Documents []DocumentCreate
	// Notifications — `notify(...)` (B72): javob muvaffaqiyatli bo'lsa yuboriladi.
	Notifications []Notification
}

const httpMaxDocuments = 1000

// RunHTTPService — ishlovchi skriptini bajaradi.
func RunHTTPService(reg *metadata.SchemaRegistry, ctx HTTPServiceContext) (*HTTPServiceResult, error) {
	if reg == nil || ctx.Service == nil || ctx.Handler == nil {
		return nil, fmt.Errorf("businesslogic: RunHTTPService: reg, Service va Handler majburiy")
	}
	s := newScript(reg, ctx.Handler.TengoScript)
	res := &HTTPServiceResult{Status: 200}
	pr := &ProcessorResult{}

	req, err := httpRequestObject(ctx.Request)
	if err != nil {
		return nil, err
	}
	adds := []struct {
		name string
		v    interface{}
	}{
		{"request", req},
		{"decimal", NewDecimalConstructor()},
		{"reject", newRejectFunction()},
		{"query", newQueryGlobal(ctx.Query, ctx.QueryPrivileged, reg)},
		{"catalogs", &processorCatalogs{reg: reg, result: pr}},
		{"documents", &scriptDocuments{reg: reg, list: &res.Documents, max: httpMaxDocuments}},
		{"notify", newNotifyFunction(&res.Notifications, reg)},
		{"link", newLinkGlobal(reg)},
		{"log", &tengo.UserFunction{Name: "log", Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(res.Log) < processorMaxLog {
				line := ""
				for i, a := range args {
					if i > 0 {
						line += " "
					}
					if str, ok := a.(*tengo.String); ok {
						line += str.Value
					} else {
						line += a.String()
					}
				}
				res.Log = append(res.Log, line)
			}
			return tengo.UndefinedValue, nil
		}}},
		{"respond", &tengo.UserFunction{Name: "respond", Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) < 1 || len(args) > 2 {
				return nil, fmt.Errorf("respond(status, body) 1 yoki 2 ta argument talab qiladi")
			}
			st, ok := args[0].(*tengo.Int)
			if !ok || st.Value < 200 || st.Value > 599 {
				return nil, fmt.Errorf("respond: status 200..599 butun son bo'lishi kerak")
			}
			res.Status = int(st.Value)
			res.Body, res.HasBody = nil, false
			if len(args) == 2 && args[1] != tengo.UndefinedValue {
				b, err := tengoToJSON(args[1])
				if err != nil {
					return nil, fmt.Errorf("respond: %w", err)
				}
				res.Body, res.HasBody = b, true
			}
			return tengo.UndefinedValue, nil
		}}},
	}
	for _, a := range adds {
		if err := s.Add(a.name, a.v); err != nil {
			return nil, fmt.Errorf("businesslogic: RunHTTPService: %s global'ini qo'shib bo'lmadi: %w", a.name, err)
		}
	}
	if err := addConstantsGlobal(s, ctx.Constants); err != nil {
		return nil, err
	}
	if _, err := runScript(ctx.Ctx, s, HTTPServiceTimeout); err != nil {
		return nil, fmt.Errorf("businesslogic: HTTPService.%s %s /%s: skript ijrosida xato: %w", ctx.Service.Name, ctx.Handler.Method, ctx.Handler.Path, err)
	}
	res.Creates = pr.Creates
	return res, nil
}

func httpRequestObject(r HTTPRequest) (tengo.Object, error) {
	strMap := func(m map[string]string) *tengo.ImmutableMap {
		out := make(map[string]tengo.Object, len(m))
		for k, v := range m {
			out[k] = &tengo.String{Value: v}
		}
		return &tengo.ImmutableMap{Value: out}
	}
	body := tengo.Object(tengo.UndefinedValue)
	if r.Body != nil {
		b, err := tengo.FromInterface(r.Body)
		if err != nil {
			return nil, fmt.Errorf("businesslogic: request.body: %w", err)
		}
		body = b
	}
	return &tengo.ImmutableMap{Value: map[string]tengo.Object{
		"method": &tengo.String{Value: r.Method},
		"path":   &tengo.String{Value: r.Path},
		"params": strMap(r.Params),
		"query":  strMap(r.Query),
		"body":   body,
		"user":   &tengo.String{Value: r.User},
	}}, nil
}

// tengoToJSON — Tengo qiymatini JSON'ga tayyor Go qiymatiga aylantiradi (Decimal — matn).
func tengoToJSON(o tengo.Object) (interface{}, error) {
	return normalizeJSON(tengo.ToInterface(o))
}

func normalizeJSON(v interface{}) (interface{}, error) {
	switch x := v.(type) {
	case nil, bool, string, int64, int, float64:
		return x, nil
	case *Decimal:
		return x.Value.String(), nil
	case []byte:
		return string(x), nil
	case []interface{}:
		out := make([]interface{}, len(x))
		for i, e := range x {
			n, err := normalizeJSON(e)
			if err != nil {
				return nil, err
			}
			out[i] = n
		}
		return out, nil
	case map[string]interface{}:
		out := make(map[string]interface{}, len(x))
		for k, e := range x {
			n, err := normalizeJSON(e)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", k, err)
			}
			out[k] = n
		}
		return out, nil
	case tengo.Object:
		if x == tengo.UndefinedValue {
			return nil, nil
		}
		return nil, fmt.Errorf("%s qiymatini JSON'ga aylantirib bo'lmaydi", x.TypeName())
	default:
		return nil, fmt.Errorf("%T qiymatini JSON'ga aylantirib bo'lmaydi", v)
	}
}

// scriptDocuments — `documents.<Nom>.add({header, sections[, post]})` (HTTP servis va ishlov uchun umumiy):
// hujjat BUFERGA yoziladi, yangi id qaytariladi. Maydonlar tekshiruvi yozishda (api, qo'lda saqlash bilan bir xil).
// `post` faqat allowPost bo'lsa (ishlov): HTTP servis javobi va idempotentlik kaliti bitta tranzaksiyada,
// o'tkazish esa o'z tranzaksiyasida bo'ladi.
type scriptDocuments struct {
	tengo.ObjectImpl
	reg       *metadata.SchemaRegistry
	list      *[]DocumentCreate
	max       int
	allowPost bool
}

func (p *scriptDocuments) TypeName() string   { return "documents" }
func (p *scriptDocuments) String() string     { return "<documents>" }
func (p *scriptDocuments) IsFalsy() bool      { return false }
func (p *scriptDocuments) Copy() tengo.Object { return p }

func (p *scriptDocuments) IndexGet(index tengo.Object) (tengo.Object, error) {
	key, ok := index.(*tengo.String)
	if !ok {
		return nil, tengo.ErrInvalidIndexType
	}
	doc, ok := p.reg.Document(key.Value)
	if !ok {
		return nil, fmt.Errorf("businesslogic: documents.%s: sxemada bunday hujjat yo'q", key.Value)
	}
	keys := "header | sections"
	if p.allowPost {
		keys += " | post"
	}
	return &tengo.ImmutableMap{Value: map[string]tengo.Object{
		"add": &tengo.UserFunction{Name: "add", Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("documents.%s.add({%s}) 1 ta argument talab qiladi", doc.Name, keys)
			}
			raw, err := tengoToJSON(args[0])
			if err != nil {
				return nil, fmt.Errorf("documents.%s.add: %w", doc.Name, err)
			}
			m, ok := raw.(map[string]interface{})
			if !ok {
				return nil, fmt.Errorf("documents.%s.add: argument map bo'lishi kerak", doc.Name)
			}
			dc := DocumentCreate{Document: doc.Name, Header: map[string]interface{}{}, Sections: map[string]interface{}{}}
			for k, v := range m {
				switch {
				case k == "header":
					h, ok := v.(map[string]interface{})
					if !ok {
						return nil, fmt.Errorf("documents.%s.add: header map bo'lishi kerak", doc.Name)
					}
					dc.Header = h
				case k == "sections":
					sc, ok := v.(map[string]interface{})
					if !ok {
						return nil, fmt.Errorf("documents.%s.add: sections map bo'lishi kerak", doc.Name)
					}
					dc.Sections = sc
				case k == "post" && p.allowPost:
					b, ok := v.(bool)
					if !ok {
						return nil, fmt.Errorf("documents.%s.add: post true yoki false bo'lishi kerak", doc.Name)
					}
					dc.Post = b
				default:
					return nil, fmt.Errorf("documents.%s.add: noma'lum kalit %q (%s)", doc.Name, k, keys)
				}
			}
			if len(*p.list) >= p.max {
				return nil, fmt.Errorf("businesslogic: skript %d tadan ortiq hujjat yarata olmaydi", p.max)
			}
			id, err := uuid.NewV7()
			if err != nil {
				return nil, err
			}
			dc.ID = id.String()
			*p.list = append(*p.list, dc)
			return &tengo.String{Value: dc.ID}, nil
		}},
	}}, nil
}
