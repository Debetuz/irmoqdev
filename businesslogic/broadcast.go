package businesslogic

import (
	"fmt"
	"strings"
	"time"

	"github.com/d5/tengo/v2"
	"github.com/google/uuid"
)

// Ommaviy yuboriş (0.30, IRMOQ buyurtma 4):
//
//	id := telegram.broadcast("clients", {
//	    to: query.run("SELECT c.id FROM Catalog.Clients AS c WHERE c.ads = TRUE", {}),  // yoki ["id", ...] yoki "all"
//	    text: "Yangi tarif", buttons: [["Batafsil", "tariff"]], file: f,
//	    kind: "ad",                     // ad - /stop qilganlarga bormaydi; service - to'lov va texnik xabarlar
//	    at: "2026-12-10T10:00:00Z"      // ixtiyoriy: shu vaqtdan
//	})
//
// Xabar BUFERGA yoziladi; ishlov muvaffaqiyatli tugagach api uni har qabul qiluvchining bog'langan chatlariga
// outbox navbati orqali, Telegram tezlik çegarasiga rioya qilib yuboradi. Holat: GET /api/v1/telegram/broadcasts/{id}.

// TelegramBroadcast — bitta ommaviy yuboriş.
type TelegramBroadcast struct {
	ID      string
	Bot     string
	All     bool     // to: "all" - botning barcha bog'langan chatlari
	To      []string // ma'lumotnoma elementi id'lari yoki foydalanuvçi nomlari (takrorlar olib tashlangan)
	Kind    string   // "ad" | "service"
	At      time.Time
	Message TelegramSend // Text, Buttons, File
}

const (
	BroadcastAd      = "ad"
	BroadcastService = "service"
	// broadcastMaxTargets — bitta yuboriş qabul qiluvçilari çegarasi.
	broadcastMaxTargets = 20000
	broadcastMaxPerRun  = 10
)

func newBroadcastFunction(list *[]TelegramBroadcast) *tengo.UserFunction {
	return &tengo.UserFunction{Name: "broadcast", Value: func(args ...tengo.Object) (tengo.Object, error) {
		if len(args) != 2 {
			return nil, fmt.Errorf("telegram.broadcast(bot, {to, text, buttons, file, kind, at}) 2 argument talab qiladi")
		}
		bot, ok := tengo.ToString(args[0])
		if !ok || strings.TrimSpace(bot) == "" {
			return nil, fmt.Errorf("telegram.broadcast: bot nomi bo'sh bo'lmagan matn bo'lishi kerak")
		}
		var m map[string]tengo.Object
		switch x := args[1].(type) {
		case *tengo.Map:
			m = x.Value
		case *tengo.ImmutableMap:
			m = x.Value
		default:
			return nil, fmt.Errorf("telegram.broadcast: ikkinçi argument {to, text, ...} bo'lishi kerak")
		}
		if list == nil {
			return nil, fmt.Errorf("telegram.broadcast: bu kontekstda mavjud emas")
		}
		if len(*list) >= broadcastMaxPerRun {
			return nil, fmt.Errorf("telegram.broadcast: bitta ishlovda %d tadan ortiq yuboriş", broadcastMaxPerRun)
		}
		b := TelegramBroadcast{Bot: bot, Kind: BroadcastAd}
		payload := map[string]tengo.Object{}
		for k, v := range m {
			switch k {
			case "to":
				all, to, err := broadcastTargets(v)
				if err != nil {
					return nil, err
				}
				b.All, b.To = all, to
			case "kind":
				s, _ := tengo.ToString(v)
				if s != BroadcastAd && s != BroadcastService {
					return nil, fmt.Errorf("telegram.broadcast: kind \"ad\" yoki \"service\" bo'lishi kerak, berilgani: %q", s)
				}
				b.Kind = s
			case "at":
				s, _ := tengo.ToString(v)
				t, err := time.Parse(time.RFC3339, strings.TrimSpace(s))
				if err != nil {
					return nil, fmt.Errorf("telegram.broadcast: at RFC3339 vaqt bo'lishi kerak (2026-12-10T10:00:00Z), berilgani: %q", s)
				}
				b.At = t.UTC()
			case "text", "buttons", "file":
				payload[k] = v
			default:
				return nil, fmt.Errorf("telegram.broadcast: noma'lum kalit %q (to, text, buttons, file, kind, at)", k)
			}
		}
		if !b.All && len(b.To) == 0 {
			return nil, fmt.Errorf("telegram.broadcast: to - qabul qiluvçilar röyxati yoki \"all\" (bo'sh röyxat - yuboriladigan hech kim yo'q)")
		}
		msg, err := parseTelegramPayload(&tengo.Map{Value: payload})
		if err != nil {
			return nil, fmt.Errorf("telegram.broadcast: %w", err)
		}
		b.Message = msg
		id, err := uuid.NewV7()
		if err != nil {
			return nil, err
		}
		b.ID = id.String()
		*list = append(*list, b)
		return &tengo.String{Value: b.ID}, nil
	}}
}

// broadcastTargets — "all", matnlar massivi yoki sörov qatorlari (har qatordan "id" yoki yagona ustun).
func broadcastTargets(v tengo.Object) (bool, []string, error) {
	if s, ok := v.(*tengo.String); ok {
		if s.Value == "all" {
			return true, nil, nil
		}
		return false, nil, fmt.Errorf("telegram.broadcast: to - massiv yoki \"all\"")
	}
	var items []tengo.Object
	switch x := v.(type) {
	case *tengo.Array:
		items = x.Value
	case *tengo.ImmutableArray:
		items = x.Value
	default:
		return false, nil, fmt.Errorf("telegram.broadcast: to - massiv yoki \"all\"")
	}
	seen := map[string]bool{}
	var out []string
	for i, it := range items {
		var val tengo.Object = it
		var row map[string]tengo.Object
		switch x := it.(type) {
		case *tengo.Map:
			row = x.Value
		case *tengo.ImmutableMap:
			row = x.Value
		}
		if row != nil {
			if id, ok := row["id"]; ok {
				val = id
			} else if len(row) == 1 {
				for _, one := range row {
					val = one
				}
			} else {
				return false, nil, fmt.Errorf("telegram.broadcast: to[%d] qatorida \"id\" ustuni yo'q", i)
			}
		}
		s, ok := tengo.ToString(val)
		s = strings.TrimSpace(s)
		if !ok || val == tengo.UndefinedValue || s == "" {
			continue // NULL qiymat - o'tkazib yuboriladi
		}
		if seen[strings.ToLower(s)] {
			continue
		}
		seen[strings.ToLower(s)] = true
		out = append(out, s)
		if len(out) > broadcastMaxTargets {
			return false, nil, fmt.Errorf("telegram.broadcast: qabul qiluvçilar %d tadan ortiq", broadcastMaxTargets)
		}
	}
	return false, out, nil
}
