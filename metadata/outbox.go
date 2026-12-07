package metadata

import (
	"strconv"
	"strings"
)

// Tashqi tizimlarga xabar navbati (outbox, 2026-12-07). `kind: app` da:
//
//	outbox_endpoints:
//	  - name: soliq
//	    synonyms: {ru: "Электронные счета-фактуры", uz-Latn: "Elektron hisob-fakturalar"}
//
// Hujjat o'tkazilganda skript `outbox.send("soliq", {path: "/invoices", body: {...}})` bilan xabar qo'yadi: xabar
// o'tkazish tranzaksiyasida `irmoq_outbox` jadvaliga yoziladi va Commit'dan KEYIN fonda yuboriladi (qayta urinish,
// Idempotency-Key bilan). Rollback bo'lsa xabar ham yo'q - tashqi tizimga "bo'lmagan" hujjat haqida hech narsa ketmaydi.
// Sxema faqat NOMNI e'lon qiladi; manzil, kalit va sarlavhalar o'rnatishga xos - administrator sozlamasida (bazada).

// OutboxEndpointDef - bitta tashqi tizim manzili (nomi).
type OutboxEndpointDef struct {
	Name     string
	Synonyms LocalizedString
}

type rawOutboxEndpoint struct {
	Name     string            `yaml:"name"`
	Synonyms map[string]string `yaml:"synonyms"`
}

func parseOutboxEndpoints(el errorList, raw []rawOutboxEndpoint) []OutboxEndpointDef {
	var out []OutboxEndpointDef
	seen := map[string]bool{}
	for i, r := range raw {
		name := strings.TrimSpace(r.Name)
		path := "outbox_endpoints[" + strconv.Itoa(i) + "]"
		if !oneCSourceNameRe.MatchString(name) {
			el.addf(path+".name", "App: outbox_endpoints[%d].name %q - lotin harf bilan boshlanadigan identifikator bo'lishi kerak (masalan soliq)", i, r.Name)
			continue
		}
		if seen[strings.ToLower(name)] {
			el.addf(path+".name", "App: outbox_endpoints: %q nomi takrorlanmoqda", name)
			continue
		}
		seen[strings.ToLower(name)] = true
		out = append(out, OutboxEndpointDef{Name: name, Synonyms: parseSynonyms(el, path+".synonyms", "App", r.Synonyms)})
	}
	return out
}

// OutboxEndpoint - e'lon qilingan manzil (katta-kichik harfga sezgir emas); yo'q bo'lsa nil.
func (r *SchemaRegistry) OutboxEndpoint(name string) *OutboxEndpointDef {
	if r == nil || r.App == nil {
		return nil
	}
	for i := range r.App.OutboxEndpoints {
		if strings.EqualFold(r.App.OutboxEndpoints[i].Name, name) {
			return &r.App.OutboxEndpoints[i]
		}
	}
	return nil
}

// OutboxEndpoints - e'lon qilingan barcha manzillar.
func (r *SchemaRegistry) OutboxEndpoints() []OutboxEndpointDef {
	if r == nil || r.App == nil {
		return nil
	}
	return r.App.OutboxEndpoints
}
