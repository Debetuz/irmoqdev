package metadata

import (
	"fmt"
	"strings"
	"time"
)

// Ötkazişdan oldingi taşqi çaqiruv (K1, 2026-12-12; docs/kassa_plan.md, docs/post_external.md). Hujjat
// ötkazilişidan OLDIN taşqi tizimdan tasdiq olinadi (fiskal çek, ЭСФ, markirovka, bank tölovi) va javob
// sarlavha maydonlariga yoziladi. Provayder mantiği - konfiguratsiyada (Tengo): `prepare` so'rovni yasaydi,
// `finish` javobni tahlil qiladi. HTTP so'rovni platforma (server) yoki kassir brauzeri (client) yuboradi.
//
//	post_external:
//	  transport: server        # server | client (client - faqat 127.0.0.1 / localhost manziliga)
//	  timeout: 30s
//	  result_fields: [fiscal_sign, fiscal_qr]   # ixtiyoriy (optional: true) matn sarlavha maydonlari
//	  lock: true               # natija yozilgan hujjat tahrirlanmaydi va bekor qilinmaydi (standart)
//	  prepare: |
//	    request({url: "http://127.0.0.1:8350/api/v1/receipt", body: {...}})
//	  finish: |
//	    if response.json.error { reject(response.json.message) }
//	    result({fiscal_sign: response.json.message.fiscalSign, fiscal_qr: response.json.message.qrCodeURL})
//
// Ötkaziş: natija maydonlari böş bo'lsa - prepare -> HTTP -> finish -> natija sarlavhaga (alohida tranzaksiya)
// -> odatdagi ötkaziş. Javob kelmasa (tarmoq, vaqt) holat "noma'lum" bo'lib qoladi va avtomatik qayta
// yuborilmaydi (ikki marta fiskal çek çiqmasin). Pay-as-you-go: bölim bo'lmasa hech narsa özgarmaydi.

// Transport turlari.
const (
	ExternalServer = "server"
	ExternalClient = "client"
)

// Standart va eng katta kutiş vaqti.
const (
	DefaultExternalTimeout = 30 * time.Second
	MaxExternalTimeout     = 120 * time.Second
)

// PostExternalDef - `post_external:` bölimi.
type PostExternalDef struct {
	Transport    string
	Timeout      time.Duration
	ResultFields []string
	Lock         bool
	Prepare      string
	Finish       string
}

type rawPostExternal struct {
	Transport    string   `yaml:"transport"`
	Timeout      string   `yaml:"timeout"`
	ResultFields []string `yaml:"result_fields"`
	Lock         *bool    `yaml:"lock"`
	Prepare      string   `yaml:"prepare"`
	Finish       string   `yaml:"finish"`
}

func parsePostExternal(el errorList, doc string, rp *rawPostExternal, header []FieldDef) *PostExternalDef {
	if rp == nil {
		return nil
	}
	p := &PostExternalDef{Transport: strings.TrimSpace(rp.Transport), Timeout: DefaultExternalTimeout, Lock: true}
	if rp.Lock != nil {
		p.Lock = *rp.Lock
	}
	switch p.Transport {
	case "":
		p.Transport = ExternalServer
	case ExternalServer, ExternalClient:
	default:
		el.addf("post_external.transport", "Document.%s: transport %q - server yoki client", doc, rp.Transport)
	}
	if rp.Timeout != "" {
		d, err := time.ParseDuration(rp.Timeout)
		if err != nil || d <= 0 || d > MaxExternalTimeout {
			el.addf("post_external.timeout", "Document.%s: timeout %q - 1s..%s (masalan 30s)", doc, rp.Timeout, MaxExternalTimeout)
		} else {
			p.Timeout = d
		}
	}
	if len(rp.ResultFields) == 0 {
		el.addf("post_external.result_fields", "Document.%s: kamida bitta natija maydoni kerak", doc)
	}
	byName := map[string]FieldDef{}
	for _, f := range header {
		byName[f.Name] = f
	}
	seen := map[string]bool{}
	for i, name := range rp.ResultFields {
		path := fmt.Sprintf("post_external.result_fields[%d]", i)
		f, ok := byName[name]
		switch {
		case !ok:
			el.addf(path, "Document.%s: %q sarlavha maydoni emas", doc, name)
		case f.Type != TypeString:
			el.addf(path, "Document.%s: %q - string maydon bo'lişi kerak", doc, name)
		case !f.Optional:
			el.addf(path, "Document.%s: %q - optional: true bo'lişi kerak (ötkazilgunça böş)", doc, name)
		case seen[name]:
			el.addf(path, "Document.%s: %q takrorlangan", doc, name)
		}
		seen[name] = true
		p.ResultFields = append(p.ResultFields, name)
	}
	p.Prepare = strings.TrimSpace(rp.Prepare)
	p.Finish = strings.TrimSpace(rp.Finish)
	if p.Prepare == "" {
		el.addf("post_external.prepare", "Document.%s: prepare skripti majburiy (request({...}) çaqiradi)", doc)
	}
	if p.Finish == "" {
		el.addf("post_external.finish", "Document.%s: finish skripti majburiy (result({...}) yoki reject(...))", doc)
	}
	return p
}

// Done - natija maydonlaridan birortasi töldirilgan bo'lsa taşqi çaqiruv bajarilgan.
func (p *PostExternalDef) Done(header map[string]any) bool {
	if p == nil {
		return false
	}
	for _, f := range p.ResultFields {
		if s, _ := header[f].(string); strings.TrimSpace(s) != "" {
			return true
		}
	}
	return false
}
