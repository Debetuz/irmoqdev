package businesslogic

import (
	"fmt"
	"slices"
	"strings"

	"github.com/d5/tengo/v2"
)

// Köp tilli xabar (O124): matn örniga {"uz-Cyrl": "...", ru: "..."} berilsa, kerakli til YUBORIŞ paytida har çat uçun
// tanlanadi (api, tgOutbox). telegram.send va broadcast'da skript qabul qiluvçi tilini bilmaydi.

// telegramText - matn yoki til -> matn jadvali.
func telegramText(v tengo.Object) (string, map[string]string, error) {
	var m map[string]tengo.Object
	switch x := v.(type) {
	case *tengo.Map:
		m = x.Value
	case *tengo.ImmutableMap:
		m = x.Value
	default:
		s, _ := tengo.ToString(v)
		return s, nil, nil
	}
	out := make(map[string]string, len(m))
	for k, o := range m {
		s, ok := tengo.ToString(o)
		if !ok || strings.TrimSpace(s) == "" {
			return "", nil, fmt.Errorf("%q tilidagi matn bo'sh", k)
		}
		out[k] = s
	}
	if len(out) == 0 {
		return "", nil, fmt.Errorf("matn jadvali bo'sh: {\"uz-Cyrl\": \"...\", ru: \"...\"}")
	}
	return pickLang(out, "", ""), out, nil
}

// pickLang - aniq til, keyin şu tilning boşqa yozuvi (uz-Latn -> uz-Cyrl), keyin asosiy til, oxirida alifbo böyiça birinçisi.
func pickLang(m map[string]string, lang, main string) string {
	tags := make([]string, 0, len(m))
	for k := range m {
		tags = append(tags, k)
	}
	slices.Sort(tags)
	for _, want := range []string{lang, main} {
		if s, ok := m[want]; ok {
			return s
		}
		base, _, _ := strings.Cut(want, "-")
		for _, k := range tags {
			if b, _, _ := strings.Cut(k, "-"); want != "" && b == base {
				return m[k]
			}
		}
	}
	return m[tags[0]]
}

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
