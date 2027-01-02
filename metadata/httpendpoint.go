package metadata

import (
	"strconv"
	"strings"
)

// Nomli tashqi HTTP manzillar (2026-12-08, IRMOQ 0.29). `kind: app` da:
//
//	http_endpoints:
//	  - name: gemini
//	    synonyms: {ru: "Google Gemini"}
//	  - name: bank_pay
//	    changes_data: true # bu manzilga GET ham maʼlumotni özgartiradi (0.73)
//
// Ishlov skripti `http.call("gemini", "POST", "/v1beta/models/...", body)` bilan so'rov yuboradi. Sxema faqat NOMNI
// e'lon qiladi; manzil, kalit va sarlavhalar o'rnatishga xos - administrator sozlamasida (bazada, `${env:NOM}` ham).
// Shunday qilib kalit na konfiguratsiyada, na skriptda ko'rinadi (`http.get/post` da sarlavha skriptdan berilardi).

// HTTPEndpointDef - bitta nomli tashqi manzil.
type HTTPEndpointDef struct {
	Name     string
	Synonyms LocalizedString
	// ChangesData - har qanday sörov, GET ham, taşqi tizimni özgartiradi (O241): SI asbobi uni `mode: read` da yubormaydi,
	// `mode: write` da esa foydalanuvçi tasdiqlagandan keyin yuboradi.
	ChangesData bool
}

type rawHTTPEndpoint struct {
	Name        string            `yaml:"name"`
	Synonyms    map[string]string `yaml:"synonyms"`
	ChangesData bool              `yaml:"changes_data"`
}

func parseHTTPEndpoints(el errorList, raw []rawHTTPEndpoint) []HTTPEndpointDef {
	var out []HTTPEndpointDef
	seen := map[string]bool{}
	for i, r := range raw {
		name := strings.TrimSpace(r.Name)
		path := "http_endpoints[" + strconv.Itoa(i) + "]"
		if !oneCSourceNameRe.MatchString(name) {
			el.addf(path+".name", "App: http_endpoints[%d].name %q - lotin harf bilan boshlanadigan identifikator bo'lishi kerak (masalan gemini)", i, r.Name)
			continue
		}
		if seen[strings.ToLower(name)] {
			el.addf(path+".name", "App: http_endpoints: %q nomi takrorlanmoqda", name)
			continue
		}
		seen[strings.ToLower(name)] = true
		out = append(out, HTTPEndpointDef{Name: name, Synonyms: parseSynonyms(el, path+".synonyms", "App", r.Synonyms), ChangesData: r.ChangesData})
	}
	return out
}

// HTTPEndpoint - e'lon qilingan manzil (katta-kichik harfga sezgir emas); yo'q bo'lsa nil.
func (r *SchemaRegistry) HTTPEndpoint(name string) *HTTPEndpointDef {
	if r == nil || r.App == nil {
		return nil
	}
	for i := range r.App.HTTPEndpoints {
		if strings.EqualFold(r.App.HTTPEndpoints[i].Name, name) {
			return &r.App.HTTPEndpoints[i]
		}
	}
	return nil
}

// HTTPEndpoints - e'lon qilingan barcha nomli manzillar.
func (r *SchemaRegistry) HTTPEndpoints() []HTTPEndpointDef {
	if r == nil || r.App == nil {
		return nil
	}
	return r.App.HTTPEndpoints
}
