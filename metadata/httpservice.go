package metadata

import (
	"fmt"
	"regexp"
	"strings"
)

// HTTP servislar (2026-12-01; 1C "HTTP-сервисы", OneBase `http_services/`): tashqi tizimlar
// (sayt, mobil ilova, Telegram bot) uchun sxemada e'lon qilinadigan, Tengo skriptli
// endpoint'lar. Manzil: `/hs/<Servis>/<yo'l>`. Bazada saqlanmaydi (jadval yo'q) —
// skript faqat o'qiydi (`query`) va buferga yozadi (`catalogs.X.add`, `documents.X.add`);
// bufer skript muvaffaqiyatli tugagach BITTA tranzaksiyada yoziladi.
//
//	kind: http_service
//	name: Shop
//	handlers:
//	  - method: GET
//	    path: stock/{item}
//	    script_inline: |
//	      respond(200, {item: request.params.item})
type HTTPServiceDef struct {
	Name     string
	Synonyms LocalizedString
	Handlers []HTTPHandlerDef
}

// HTTPHandlerDef — bitta ishlovchi: metod + yo'l shabloni ({nom} — bitta segment).
type HTTPHandlerDef struct {
	Method      string
	Path        string   // "stock/{item}" (bosh/oxirgi "/"siz; bo'sh — servis ildizi)
	Segments    []string // Path bo'laklari
	TengoScript string
}

// HTTPMethods — ruxsat etilgan metodlar.
var HTTPMethods = []string{"GET", "POST", "PUT", "DELETE"}

var httpSegmentRe = regexp.MustCompile(`^(\{[A-Za-z_][A-Za-z0-9_]*\}|[A-Za-z0-9_.\-]+)$`)

type rawHTTPService struct {
	Kind     string            `yaml:"kind"`
	Name     string            `yaml:"name"`
	Synonyms map[string]string `yaml:"synonyms"`
	Handlers []rawHTTPHandler  `yaml:"handlers"`
}

type rawHTTPHandler struct {
	Method       string `yaml:"method"`
	Path         string `yaml:"path"`
	Script       string `yaml:"script"`
	ScriptInline string `yaml:"script_inline"`
}

type httpScriptRef struct {
	service string
	idx     int
	path    string
}

func parseHTTPService(el errorList, rh rawHTTPService) *HTTPServiceDef {
	if !checkObjectName(el, "name", "HTTPService", rh.Name) {
		return nil
	}
	h := &HTTPServiceDef{Name: rh.Name, Synonyms: parseSynonyms(el, "synonyms", "HTTPService."+rh.Name, rh.Synonyms)}
	if len(rh.Handlers) == 0 {
		el.addf("handlers", "HTTPService.%s: kamida bitta ishlovchi bo'lishi kerak", rh.Name)
	}
	seen := map[string]bool{}
	for i, rhh := range rh.Handlers {
		at := fmt.Sprintf("handlers[%d]", i)
		m := strings.ToUpper(strings.TrimSpace(rhh.Method))
		if !containsStr(HTTPMethods, m) {
			el.addf(at+".method", "HTTPService.%s: metod %q noto'g'ri (GET | POST | PUT | DELETE)", rh.Name, rhh.Method)
		}
		p := strings.Trim(strings.TrimSpace(rhh.Path), "/")
		var segs []string
		if p != "" {
			segs = strings.Split(p, "/")
		}
		params := map[string]bool{}
		for _, sg := range segs {
			if !httpSegmentRe.MatchString(sg) {
				el.addf(at+".path", "HTTPService.%s: yo'l bo'lagi %q noto'g'ri (harf/raqam/_.- yoki {nom})", rh.Name, sg)
				continue
			}
			if strings.HasPrefix(sg, "{") {
				n := sg[1 : len(sg)-1]
				if params[n] {
					el.addf(at+".path", "HTTPService.%s: %q parametri takrorlangan", rh.Name, n)
				}
				params[n] = true
			}
		}
		// Bir xil shakldagi ikki yo'l (parametr nomidan qat'iy nazar) — noaniq.
		shape := make([]string, len(segs))
		for j, sg := range segs {
			if strings.HasPrefix(sg, "{") {
				shape[j] = "{}"
			} else {
				shape[j] = sg
			}
		}
		key := m + " " + strings.Join(shape, "/")
		if seen[key] {
			el.addf(at, "HTTPService.%s: %s /%s ishlovchisi takrorlangan", rh.Name, m, p)
		}
		seen[key] = true
		hd := HTTPHandlerDef{Method: m, Path: p, Segments: segs}
		switch {
		case rhh.Script != "" && rhh.ScriptInline != "":
			el.addf(at+".script", "HTTPService.%s: script va script_inline birga berilmaydi", rh.Name)
		case rhh.ScriptInline != "":
			hd.TengoScript = rhh.ScriptInline
		case rhh.Script == "":
			el.addf(at+".script", "HTTPService.%s: Tengo skripti (script yoki script_inline) majburiy", rh.Name)
		}
		h.Handlers = append(h.Handlers, hd)
	}
	return h
}

// Match — metod va yo'l (servis nomidan keyingi qism) bo'yicha ishlovchini topadi; parametrlarni
// qaytaradi. Aniq bo'lak parametrdan ustun (masalan "orders/new" "orders/{id}"dan oldin).
// Yo'l mos, lekin metod mos emas bo'lsa methodMismatch = true (405 uchun).
func (h *HTTPServiceDef) Match(method, rest string) (hd *HTTPHandlerDef, params map[string]string, methodMismatch bool) {
	rest = strings.Trim(rest, "/")
	var segs []string
	if rest != "" {
		segs = strings.Split(rest, "/")
	}
	best, bestScore := -1, -1
	var bestParams map[string]string
	for i := range h.Handlers {
		c := &h.Handlers[i]
		if len(c.Segments) != len(segs) {
			continue
		}
		ps := map[string]string{}
		score := 0
		ok := true
		for j, sg := range c.Segments {
			if strings.HasPrefix(sg, "{") {
				if segs[j] == "" {
					ok = false
					break
				}
				ps[sg[1:len(sg)-1]] = segs[j]
			} else if sg == segs[j] {
				score++
			} else {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		if c.Method != method {
			methodMismatch = true
			continue
		}
		if score > bestScore {
			best, bestScore, bestParams = i, score, ps
		}
	}
	if best < 0 {
		return nil, nil, methodMismatch
	}
	return &h.Handlers[best], bestParams, false
}
