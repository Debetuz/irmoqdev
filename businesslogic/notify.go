package businesslogic

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/d5/tengo/v2"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Bildirishnoma (B72, 2026-12-02; OneBase "ОтправитьУведомление"): skript `notify(kimga, "matn")` bilan foydalanuvchiga
// xabar yuboradi - brauzerda darhol ko'rinadi (SSE, api/live.go). Kimga: login (aynan), "role:Nom" yoki "*" (hamma onlayn).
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
	Link    string // 2026-12-18: ixtiyoriy "#/..." - bildirişnomani bossa oçiladi (link.list / link.report / link.form)
}

func newNotifyFunction(list *[]Notification, reg *metadata.SchemaRegistry) *tengo.UserFunction {
	return &tengo.UserFunction{Name: "notify", Value: func(args ...tengo.Object) (tengo.Object, error) {
		if len(args) != 2 && len(args) != 3 {
			return nil, fmt.Errorf("notify(kimga, \"matn\"[, havola]) 2-3 ta argument talab qiladi")
		}
		var link string
		if len(args) == 3 && args[2] != tengo.UndefinedValue {
			l, ok := args[2].(*tengo.String)
			if !ok || !ValidLink(l.Value) {
				return nil, fmt.Errorf("notify: havola \"#/...\" bo'lishi kerak (link.list, link.report yoki link.form)")
			}
			link = l.Value
		}
		to, ok := args[0].(*tengo.String)
		if !ok {
			return nil, fmt.Errorf("notify: kimga - matn bo'lishi kerak (login, \"role:Nom\" yoki \"*\")")
		}
		target := strings.TrimSpace(to.Value)
		if target == "" || len(target) > notifyMaxTo || target == "role:" {
			return nil, fmt.Errorf("notify: kimga bo'sh yoki juda uzun: %q", to.Value)
		}
		// Yöq rol jim ötib ketmasin (C-F34): xabar heç kimga bormas edi. Login tekşirilmaydi - foydalanuvçi onlayn bölmasligi mumkin.
		if role, ok := strings.CutPrefix(target, "role:"); ok && !knownRole(reg, role) {
			return nil, fmt.Errorf("notify: sxemada %q roli yöq", role)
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
		*list = append(*list, Notification{To: target, Message: msg, Link: link})
		return tengo.UndefinedValue, nil
	}}
}

func knownRole(reg *metadata.SchemaRegistry, role string) bool {
	if reg == nil || strings.EqualFold(role, metadata.AdminRole) {
		return true
	}
	for name := range reg.Roles {
		if strings.EqualFold(name, role) {
			return true
		}
	}
	return false
}
