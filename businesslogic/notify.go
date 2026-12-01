package businesslogic

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/d5/tengo/v2"
)

// Bildirishnoma (B72, 2026-12-02; OneBase "ОтправитьУведомление"): skript `notify(kimga, "matn")` bilan foydalanuvchiga
// xabar yuboradi - brauzerda darhol ko'rinadi (SSE, api/live.go). Kimga: login, "role:Nom" yoki "*" (hamma onlayn).
// Xabarlar buferda to'planadi va amal (o'tkazish, ishlov, HTTP servis) MUVAFFAQIYATLI tugagachgina yuboriladi - rad
// etilgan yoki bekor qilingan amal haqida xabar ketmaydi. Bazaga yozilmaydi (onlayn bo'lmagan foydalanuvchi ko'rmaydi).

const (
	notifyMax        = 100
	notifyMaxMessage = 1000
	notifyMaxTo      = 128
)

// Notification — bitta bildirishnoma.
type Notification struct {
	To      string
	Message string
}

func newNotifyFunction(list *[]Notification) *tengo.UserFunction {
	return &tengo.UserFunction{Name: "notify", Value: func(args ...tengo.Object) (tengo.Object, error) {
		if len(args) != 2 {
			return nil, fmt.Errorf("notify(kimga, \"matn\") 2 ta argument talab qiladi")
		}
		to, ok := args[0].(*tengo.String)
		if !ok {
			return nil, fmt.Errorf("notify: kimga - matn bo'lishi kerak (login, \"role:Nom\" yoki \"*\")")
		}
		target := strings.TrimSpace(to.Value)
		if target == "" || len(target) > notifyMaxTo || target == "role:" {
			return nil, fmt.Errorf("notify: kimga bo'sh yoki juda uzun: %q", to.Value)
		}
		var msg string
		if s, ok := args[1].(*tengo.String); ok {
			msg = s.Value
		} else {
			msg = args[1].String()
		}
		msg = strings.TrimSpace(msg)
		if msg == "" {
			return nil, fmt.Errorf("notify: matn bo'sh")
		}
		if utf8.RuneCountInString(msg) > notifyMaxMessage {
			msg = string([]rune(msg)[:notifyMaxMessage])
		}
		if len(*list) >= notifyMax {
			return nil, fmt.Errorf("notify: bitta amalda ko'pi bilan %d ta bildirishnoma", notifyMax)
		}
		*list = append(*list, Notification{To: target, Message: msg})
		return tengo.UndefinedValue, nil
	}}
}
