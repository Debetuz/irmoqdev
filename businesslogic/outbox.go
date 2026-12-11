package businesslogic

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/d5/tengo/v2"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Tashqi tizimlarga xabar navbati (outbox, 2026-12-07; metadata/outbox.go). Skript:
//
//	outbox.send("soliq", {path: "/invoices", body: {number: header.number, total: tot}, key: "inv-" + document_id})
//
// Xabar darhol yuborilmaydi: buferga yoziladi, o'tkazish tranzaksiyasida `irmoq_outbox` ga saqlanadi va Commit'dan
// keyin fonda yuboriladi. `key` (ixtiyoriy) - takror yuborishdan himoya: shu manzilga shu kalit bilan xabar
// kutilayotgan yoki yuborilgan bo'lsa, yangisi qo'yilmaydi (hujjat bekor qilinib qayta o'tkazilganda ham);
// kalit tashqi tizimga `Idempotency-Key` sarlavhasida ketadi (berilmasa - xabar id'si).

const (
	outboxMax         = 50
	outboxMaxBody     = 256 << 10
	outboxMaxPath     = 1000
	outboxMaxKey      = 200
	outboxMaxHeaders  = 20
	outboxMaxHeaderSz = 2000
)

// OutboxMessage — bitta navbat xabari (yozilishidan oldin).
type OutboxMessage struct {
	Endpoint string            `json:"endpoint"`
	Method   string            `json:"method"`
	Path     string            `json:"path"`
	Body     string            `json:"body"`
	Headers  map[string]string `json:"headers,omitempty"`
	Key      string            `json:"key,omitempty"`
}

var outboxMethods = map[string]bool{http.MethodPost: true, http.MethodPut: true, http.MethodPatch: true, http.MethodDelete: true, http.MethodGet: true}

// outboxHeaderDenied — sxema skripti bera olmaydigan sarlavhalar (kalit sozlamada; Idempotency-Key - `key` orqali).
func outboxHeaderDenied(name string) bool {
	switch strings.ToLower(name) {
	case "authorization", "cookie", "host", "content-length", "idempotency-key", "proxy-authorization":
		return true
	}
	return false
}

func newOutboxGlobal(reg *metadata.SchemaRegistry, list *[]OutboxMessage) *tengo.ImmutableMap {
	send := &tengo.UserFunction{Name: "send", Value: func(args ...tengo.Object) (tengo.Object, error) {
		if len(args) != 2 {
			return nil, fmt.Errorf("outbox.send(manzil, {path, body, method, headers, key}) 2 ta argument talab qiladi")
		}
		name, ok := tengo.ToString(args[0])
		if !ok {
			return nil, fmt.Errorf("outbox.send: manzil nomi matn bo'lishi kerak")
		}
		ep := reg.OutboxEndpoint(name)
		if ep == nil {
			return nil, fmt.Errorf("outbox.send: %q manzili app.yaml outbox_endpoints'da e'lon qilinmagan", name)
		}
		conv, err := tengoToJSON(args[1])
		if err != nil {
			return nil, fmt.Errorf("outbox.send: %w", err)
		}
		if hasFloat(conv) {
			return nil, fmt.Errorf("outbox.send: kasr son float bo'lib berilgan - pul va miqdor uchun decimal(...) ishlating")
		}
		raw, ok := conv.(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("outbox.send: ikkinchi argument - xarita ({path, body, ...})")
		}
		msg := OutboxMessage{Endpoint: ep.Name, Method: http.MethodPost}
		for k, v := range raw {
			switch k {
			case "path":
				s, _ := v.(string)
				if s != "" && !strings.HasPrefix(s, "/") || strings.Contains(s, "://") || len(s) > outboxMaxPath {
					return nil, fmt.Errorf("outbox.send: path %q - \"/\" bilan boshlanadigan nisbiy yo'l bo'lishi kerak (manzil sozlamada)", s)
				}
				msg.Path = s
			case "method":
				s, _ := v.(string)
				s = strings.ToUpper(s)
				if !outboxMethods[s] {
					return nil, fmt.Errorf("outbox.send: method %q - POST, PUT, PATCH, DELETE yoki GET", v)
				}
				msg.Method = s
			case "body":
				switch b := v.(type) {
				case nil:
				case string:
					msg.Body = b
				default:
					j, err := json.Marshal(b)
					if err != nil {
						return nil, fmt.Errorf("outbox.send: body JSON'ga aylanmadi: %w", err)
					}
					msg.Body = string(j)
				}
			case "headers":
				hm, ok := v.(map[string]interface{})
				if !ok {
					return nil, fmt.Errorf("outbox.send: headers - xarita bo'lishi kerak")
				}
				if len(hm) > outboxMaxHeaders {
					return nil, fmt.Errorf("outbox.send: sarlavhalar %d tadan ko'p", outboxMaxHeaders)
				}
				msg.Headers = map[string]string{}
				for hk, hv := range hm {
					s, ok := hv.(string)
					if !ok || len(hk)+len(s) > outboxMaxHeaderSz || strings.ContainsAny(hk+s, "\r\n") || hk == "" {
						return nil, fmt.Errorf("outbox.send: sarlavha %q noto'g'ri", hk)
					}
					if outboxHeaderDenied(hk) {
						return nil, fmt.Errorf("outbox.send: %q sarlavhasini skript bermaydi (kalit - manzil sozlamasida, Idempotency-Key - key)", hk)
					}
					msg.Headers[hk] = s
				}
			case "key":
				s, _ := v.(string)
				s = strings.TrimSpace(s)
				if s == "" || len(s) > outboxMaxKey || strings.ContainsAny(s, "\r\n") {
					return nil, fmt.Errorf("outbox.send: key bo'sh emas, %d belgigacha matn bo'lishi kerak", outboxMaxKey)
				}
				msg.Key = s
			default:
				return nil, fmt.Errorf("outbox.send: noma'lum kalit %q (path, body, method, headers, key)", k)
			}
		}
		if len(msg.Body) > outboxMaxBody {
			return nil, fmt.Errorf("outbox.send: body %d KB dan katta", outboxMaxBody>>10)
		}
		if len(*list) >= outboxMax {
			return nil, fmt.Errorf("outbox.send: bitta amalda ko'pi bilan %d ta xabar", outboxMax)
		}
		for _, m := range *list {
			if msg.Key != "" && m.Endpoint == msg.Endpoint && m.Key == msg.Key {
				return nil, fmt.Errorf("outbox.send: %q kaliti bu amalda ikki marta berilgan", msg.Key)
			}
		}
		*list = append(*list, msg)
		return tengo.UndefinedValue, nil
	}}
	// outbox.email (B73, 2026-12-12): xat - xuddi şu navbat orqali, manzil sozlamasida smtp:// yoki smtps:// URL.
	email := &tengo.UserFunction{Name: "email", Value: func(args ...tengo.Object) (tengo.Object, error) {
		if len(args) != 2 {
			return nil, fmt.Errorf("outbox.email(manzil, {to, subject, text, key}) 2 ta argument talab qiladi")
		}
		name, ok := tengo.ToString(args[0])
		if !ok {
			return nil, fmt.Errorf("outbox.email: manzil nomi matn bo'lishi kerak")
		}
		ep := reg.OutboxEndpoint(name)
		if ep == nil {
			return nil, fmt.Errorf("outbox.email: %q manzili app.yaml outbox_endpoints'da e'lon qilinmagan", name)
		}
		conv, err := tengoToJSON(args[1])
		if err != nil {
			return nil, fmt.Errorf("outbox.email: %w", err)
		}
		raw, ok := conv.(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("outbox.email: ikkinchi argument - xarita ({to, subject, text})")
		}
		var mail EmailMessage
		key := ""
		for k, v := range raw {
			switch k {
			case "to", "cc":
				var list []string
				switch x := v.(type) {
				case string:
					list = []string{x}
				case []interface{}:
					for _, it := range x {
						s, ok := it.(string)
						if !ok {
							return nil, fmt.Errorf("outbox.email: %s - matn yoki matnlar ro'yxati", k)
						}
						list = append(list, s)
					}
				default:
					return nil, fmt.Errorf("outbox.email: %s - matn yoki matnlar ro'yxati", k)
				}
				for _, a := range list {
					if !validEmail(a) {
						return nil, fmt.Errorf("outbox.email: %q - pochta manzili emas", a)
					}
				}
				if k == "to" {
					mail.To = append(mail.To, list...)
				} else {
					mail.Cc = append(mail.Cc, list...)
				}
			case "subject":
				s, _ := v.(string)
				if strings.ContainsAny(s, "\r\n") || len(s) > 500 {
					return nil, fmt.Errorf("outbox.email: subject bir qatorli, 500 belgigacha")
				}
				mail.Subject = s
			case "text":
				s, _ := v.(string)
				mail.Text = s
			case "key":
				s, _ := v.(string)
				s = strings.TrimSpace(s)
				if s == "" || len(s) > outboxMaxKey || strings.ContainsAny(s, "\r\n") {
					return nil, fmt.Errorf("outbox.email: key bo'sh emas, %d belgigacha matn bo'lishi kerak", outboxMaxKey)
				}
				key = s
			default:
				return nil, fmt.Errorf("outbox.email: noma'lum kalit %q (to, cc, subject, text, key)", k)
			}
		}
		if len(mail.To) == 0 {
			return nil, fmt.Errorf("outbox.email: to (oluvçi) majburiy")
		}
		if len(mail.To)+len(mail.Cc) > 50 {
			return nil, fmt.Errorf("outbox.email: oluvçilar 50 tadan ko'p")
		}
		body, _ := json.Marshal(mail)
		if len(body) > outboxMaxBody {
			return nil, fmt.Errorf("outbox.email: xat %d KB dan katta", outboxMaxBody>>10)
		}
		if len(*list) >= outboxMax {
			return nil, fmt.Errorf("outbox.email: bitta amalda ko'pi bilan %d ta xabar", outboxMax)
		}
		for _, m := range *list {
			if key != "" && m.Endpoint == ep.Name && m.Key == key {
				return nil, fmt.Errorf("outbox.email: %q kaliti bu amalda ikki marta berilgan", key)
			}
		}
		*list = append(*list, OutboxMessage{Endpoint: ep.Name, Method: EmailMethod, Body: string(body), Key: key})
		return tengo.UndefinedValue, nil
	}}
	return &tengo.ImmutableMap{Value: map[string]tengo.Object{"send": send, "email": email}}
}

// EmailMethod - outbox xabari xat ekanini bildiradi (HTTP usuli emas); yuboruvçi uni SMTP orqali yuboradi.
const EmailMethod = "EMAIL"

// EmailMessage - outbox.email xati (navbatda JSON).
type EmailMessage struct {
	To      []string `json:"to"`
	Cc      []string `json:"cc,omitempty"`
	Subject string   `json:"subject"`
	Text    string   `json:"text"`
}

// validEmail - oddiy tekşiruv: bitta @, ikki tomonida matn, boşqarish belgilari va bo'ş joy yo'q.
func validEmail(a string) bool {
	if len(a) > 254 || strings.ContainsAny(a, " \t\r\n<>,;\"") {
		return false
	}
	i := strings.LastIndexByte(a, '@')
	return i > 0 && i < len(a)-1 && strings.Contains(a[i+1:], ".")
}

// hasFloat — JSON qiymatida float64 bormi (pul float bilan tashqi tizimga ketmasin; decimal - matn bo'lib ketadi).
func hasFloat(v interface{}) bool {
	switch x := v.(type) {
	case float64:
		return true
	case []interface{}:
		for _, e := range x {
			if hasFloat(e) {
				return true
			}
		}
	case map[string]interface{}:
		for _, e := range x {
			if hasFloat(e) {
				return true
			}
		}
	}
	return false
}
