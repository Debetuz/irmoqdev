package businesslogic

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/d5/tengo/v2"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Ötkazişdan oldingi taşqi çaqiruv skriptlari (K1, 2026-12-12; metadata/postexternal.go).
//
//	prepare:  request({url, method, headers, body})   - bitta HTTP so'rov (body: matn yoki xarita -> JSON)
//	finish:   response.status / response.body / response.json  ->  result({maydon: qiymat}) yoki reject(matn)
//
// Ikkala skriptda: `object` (sarlavha), tabel qismlari öz nomi bilan, `id`, `user`, `query`, `constants`,
// `decimal`, `reject`, `import(...)` (modules/). Bazaga hech narsa yozmaydi; HTTP ni platforma yuboradi.

// ExternalRequest - prepare natijasi.
type ExternalRequest struct {
	URL     string            `json:"url"`
	Method  string            `json:"method"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    string            `json:"body"`
}

// ExternalResponse - taşqi tizim javobi (finish kirişi).
type ExternalResponse struct {
	Status int
	Body   []byte
}

const externalMaxBody = 1 << 20

// RunExternalPrepare - `prepare` skripti: request(...) (HTTP so'rov) YOKI result({...}) (natija darhol, so'rovsiz -
// sinov rejimi yoki boşqa yöl bilan ulanadigan tizim) - aynan bittasi, bir marta.
func RunExternalPrepare(reg *metadata.SchemaRegistry, script string, ctx HookContext, allowed []string) (*ExternalRequest, map[string]string, error) {
	var req *ExternalRequest
	var res map[string]string
	fn := &tengo.UserFunction{Name: "request", Value: func(args ...tengo.Object) (tengo.Object, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("request({url, method, headers, body}) 1 ta argument talab qiladi")
		}
		if req != nil || res != nil {
			return nil, fmt.Errorf("request(...) / result(...) faqat bir marta çaqiriladi")
		}
		r, err := externalRequestFrom(args[0])
		if err != nil {
			return nil, err
		}
		req = r
		return tengo.UndefinedValue, nil
	}}
	resFn := externalResultFunc(allowed, func(m map[string]string) error {
		if req != nil || res != nil {
			return fmt.Errorf("request(...) / result(...) faqat bir marta çaqiriladi")
		}
		res = m
		return nil
	})
	if err := runExternal(reg, script, ctx, "prepare", map[string]tengo.Object{"request": fn, "result": resFn}); err != nil {
		return nil, nil, err
	}
	if req == nil && res == nil {
		return nil, nil, fmt.Errorf("businesslogic: %s: prepare: request({...}) yoki result({...}) çaqirilmadi", ctx.Name)
	}
	if res != nil && !anyFilled(res) {
		return nil, nil, fmt.Errorf("businesslogic: %s: prepare: result({...}) böş", ctx.Name)
	}
	return req, res, nil
}

// ErrExternalUnknown - finish skripti `unknown(matn)` çaqirdi: javob keldi, lekin natija aniq emas.
var ErrExternalUnknown = fmt.Errorf("taşqi tizim natijasi noma'lum")

func anyFilled(m map[string]string) bool {
	for _, v := range m {
		if v != "" {
			return true
		}
	}
	return false
}

// externalResultFunc - result({maydon: qiymat}): faqat allowed maydonlar, qiymat matn sifatida.
func externalResultFunc(allowed []string, set func(map[string]string) error) *tengo.UserFunction {
	ok := map[string]bool{}
	for _, f := range allowed {
		ok[f] = true
	}
	return &tengo.UserFunction{Name: "result", Value: func(args ...tengo.Object) (tengo.Object, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("result({maydon: qiymat}) 1 ta argument talab qiladi")
		}
		var vals map[string]tengo.Object
		switch m := args[0].(type) {
		case *tengo.Map:
			vals = m.Value
		case *tengo.ImmutableMap:
			vals = m.Value
		default:
			return nil, fmt.Errorf("result: xarita kerak")
		}
		res := map[string]string{}
		for k, v := range vals {
			if !ok[k] {
				return nil, fmt.Errorf("result: %q - result_fields'da yo'q", k)
			}
			if v == tengo.UndefinedValue {
				continue
			}
			if d, isDec := v.(*Decimal); isDec {
				res[k] = d.Value.String()
				continue
			}
			s, conv := tengo.ToString(v)
			if !conv {
				return nil, fmt.Errorf("result: %q - matn yoki son bo'lişi kerak", k)
			}
			res[k] = strings.TrimSpace(s)
		}
		if err := set(res); err != nil {
			return nil, err
		}
		return tengo.UndefinedValue, nil
	}}
}

// RunExternalFinish - `finish` skripti; natija maydonlari (faqat allowed ichidan) matn sifatida. `reject(matn)` -
// tizim aniq rad etdi; `unknown(matn)` - javob keldi, lekin çek çiqqan-çiqmagani aniq emas (ErrExternalUnknown).
func RunExternalFinish(reg *metadata.SchemaRegistry, script string, ctx HookContext, resp ExternalResponse, allowed []string) (map[string]string, error) {
	var out map[string]string
	fn := externalResultFunc(allowed, func(m map[string]string) error { out = m; return nil })
	unk := &tengo.UserFunction{Name: "unknown", Value: func(args ...tengo.Object) (tengo.Object, error) {
		msg := "javob tushunarsiz"
		if len(args) > 0 {
			if s, ok := tengo.ToString(args[0]); ok && s != "" {
				msg = s
			}
		}
		return nil, fmt.Errorf("%w: %s", ErrExternalUnknown, msg)
	}}
	if len(resp.Body) > externalMaxBody {
		resp.Body = resp.Body[:externalMaxBody]
	}
	extra := map[string]tengo.Object{"result": fn, "unknown": unk, "response": httpResponseObject(resp.Status, resp.Body)}
	if err := runExternal(reg, script, ctx, "finish", extra); err != nil {
		return nil, err
	}
	if out == nil || !anyFilled(out) {
		return nil, fmt.Errorf("businesslogic: %s: finish: result({...}) böş yoki çaqirilmadi", ctx.Name)
	}
	return out, nil
}

func runExternal(reg *metadata.SchemaRegistry, script string, ctx HookContext, stage string, extra map[string]tengo.Object) error {
	s := newScript(reg, script)
	obj, err := hookMap(ctx.Fields, ctx.Object)
	if err != nil {
		return fmt.Errorf("businesslogic: %s: object: %w", ctx.Name, err)
	}
	globals := map[string]interface{}{
		"object":  obj,
		"id":      ctx.ID,
		"user":    ctx.User,
		"decimal": NewDecimalConstructor(),
		"reject":  newRejectFunction(),
		"query":   newQueryGlobal(ctx.Query, ctx.QueryPrivileged, reg),
	}
	for k, v := range extra {
		globals[k] = v
	}
	for k, v := range globals {
		if err := s.Add(k, v); err != nil {
			return fmt.Errorf("businesslogic: %s: %s: %w", ctx.Name, k, err)
		}
	}
	for _, name := range sortedSectionNames(ctx.SectionDefs) {
		rows := make([]interface{}, 0, len(ctx.Sections[name]))
		for _, r := range ctx.Sections[name] {
			m, err := hookMap(ctx.SectionDefs[name], r)
			if err != nil {
				return fmt.Errorf("businesslogic: %s: %s: %w", ctx.Name, name, err)
			}
			rows = append(rows, m)
		}
		if err := s.Add(name, &tengo.ImmutableArray{Value: toObjects(rows)}); err != nil {
			return fmt.Errorf("businesslogic: %s: %s: %w", ctx.Name, name, err)
		}
	}
	if err := addConstantsGlobal(s, ctx.Constants); err != nil {
		return err
	}
	if _, err := runScript(nil, s, ScriptTimeout); err != nil {
		return fmt.Errorf("businesslogic: %s: %s: %w", ctx.Name, stage, err)
	}
	return nil
}

func externalRequestFrom(o tengo.Object) (*ExternalRequest, error) {
	conv, err := tengoToJSON(o)
	if err != nil {
		return nil, fmt.Errorf("request: %w", err)
	}
	raw, ok := conv.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("request: xarita kerak ({url, method, headers, body})")
	}
	r := &ExternalRequest{Method: http.MethodPost}
	for k, v := range raw {
		switch k {
		case "url":
			s, _ := v.(string)
			u, err := url.Parse(s)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
				return nil, fmt.Errorf("request: url %q - http(s)://server/yöl bo'lişi kerak", s)
			}
			r.URL = s
		case "method":
			s, _ := v.(string)
			s = strings.ToUpper(strings.TrimSpace(s))
			switch s {
			case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
				r.Method = s
			default:
				return nil, fmt.Errorf("request: method %q - GET, POST, PUT, PATCH yoki DELETE", v)
			}
		case "headers":
			hm, ok := v.(map[string]interface{})
			if !ok {
				return nil, fmt.Errorf("request: headers - xarita bo'lişi kerak")
			}
			r.Headers = map[string]string{}
			for hk, hv := range hm {
				s, ok := hv.(string)
				if !ok || hk == "" || strings.ContainsAny(hk+s, "\r\n") || len(hk)+len(s) > 4000 {
					return nil, fmt.Errorf("request: sarlavha %q noto'g'ri", hk)
				}
				r.Headers[hk] = s
			}
		case "body":
			switch b := v.(type) {
			case nil:
			case string:
				r.Body = b
			default:
				if hasFloat(b) {
					return nil, fmt.Errorf("request: body'da float son - pul va miqdor uçun decimal(...) yoki butun son işlating")
				}
				j, err := json.Marshal(b)
				if err != nil {
					return nil, fmt.Errorf("request: body JSON'ga aylanmadi: %w", err)
				}
				r.Body = string(j)
				if r.Headers == nil {
					r.Headers = map[string]string{}
				}
				if _, set := r.Headers["Content-Type"]; !set {
					r.Headers["Content-Type"] = "application/json"
				}
			}
		default:
			return nil, fmt.Errorf("request: noma'lum kalit %q (url, method, headers, body)", k)
		}
	}
	if r.URL == "" {
		return nil, fmt.Errorf("request: url majburiy")
	}
	if len(r.Body) > externalMaxBody {
		return nil, fmt.Errorf("request: body 1 MB dan katta")
	}
	return r, nil
}
