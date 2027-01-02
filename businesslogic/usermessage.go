package businesslogic

import (
	"context"
	"fmt"
	"unicode/utf8"

	"github.com/d5/tengo/v2"
)

// user_message(matn) (2026-12-07, P2; 1C "Сообщить"): bloklamaydigan xabar foydalanuvchiga. reject'dan farqi -
// skript davom etadi, yozish rad etilmaydi. Xabarlar buferda yig'iladi va javob bilan qaytadi: o'tkazishda
// faqat muvaffaqiyatli Commit'dan keyin (posting.Result.Messages), on_change / forma buyrug'i / before_write /
// ishlovda - so'rov javobida. Nom ataylab o'ziga xos (AGENTS.md 37): `message` oddiy o'zgaruvchi nomi.

const (
	maxUserMessages   = 20
	maxUserMessageLen = 1000
)

func newUserMessageFunction(ctx context.Context, list *[]string) *tengo.UserFunction {
	return &tengo.UserFunction{Name: "user_message", Value: func(args ...tengo.Object) (tengo.Object, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("user_message(matn) 1 ta argument talab qiladi")
		}
		text, langs, err := langText(args[0])
		if err != nil {
			return nil, fmt.Errorf("user_message: %w", err)
		}
		if langs != nil {
			l := langOf(ctx)
			text = pickLang(langs, l.lang, l.main)
		}
		if text == "" {
			return nil, fmt.Errorf("user_message: matn bo'sh")
		}
		if utf8.RuneCountInString(text) > maxUserMessageLen {
			return nil, fmt.Errorf("user_message: matn %d belgidan uzun", maxUserMessageLen)
		}
		if len(*list) >= maxUserMessages {
			return nil, fmt.Errorf("user_message: bitta bajarishda %d tadan ortiq xabar", maxUserMessages)
		}
		*list = append(*list, text)
		return tengo.UndefinedValue, nil
	}}
}
