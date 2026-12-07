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
	return &tengo.ImmutableMap{Value: map[string]tengo.Object{"send": send}}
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
