package businesslogic

import "slices"

// Köp tilli xabar (O124): matn örniga {"uz-Cyrl": "...", ru: "..."} berilsa, kerakli til YUBORIŞ paytida har çat uçun
// tanlanadi (api, tgOutbox); jadvalning özi - langText, pickLang (msglang.go). telegram.send va broadcast'da skript qabul qiluvçi tilini bilmaydi.

// HasLangs - til tanlaş kerak bölgan matn bormi.
func (t TelegramSend) HasLangs() bool {
	if t.TextLangs != nil || t.ContactLangs != nil {
		return true
	}
	for _, r := range t.Buttons {
		for _, b := range r {
			if b.TextLangs != nil {
				return true
			}
		}
	}
	return false
}

// In - xabarning bitta tildagi nusxasi (asl xabar özgarmaydi: u boşqa çatga boşqa tilda ketişi mumkin).
func (t TelegramSend) In(lang, main string) TelegramSend {
	if t.TextLangs != nil {
		t.Text, t.TextLangs = pickLang(t.TextLangs, lang, main), nil
	}
	if t.ContactLangs != nil {
		t.ContactButton, t.ContactLangs = pickLang(t.ContactLangs, lang, main), nil
	}
	rows := make([][]TelegramButton, len(t.Buttons))
	for i, r := range t.Buttons {
		rows[i] = slices.Clone(r)
		for j, b := range r {
			if b.TextLangs != nil {
				rows[i][j] = TelegramButton{Text: pickLang(b.TextLangs, lang, main), Data: b.Data}
			}
		}
	}
	if len(rows) > 0 {
		t.Buttons = rows
	}
	return t
}
