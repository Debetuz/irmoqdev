package businesslogic

import (
	"strings"
	"testing"

	"github.com/d5/tengo/v2"
)

func TestPickLang(t *testing.T) {
	m := map[string]string{"uz-Cyrl": "К", "ru": "Р"}
	for _, c := range [][3]string{{"ru", "", "Р"}, {"uz-Latn", "ru", "К"}, {"en", "ru", "Р"}, {"en", "uz-Latn", "К"}, {"", "", "Р"}} {
		if got := pickLang(m, c[0], c[1]); got != c[2] {
			t.Errorf("%v: %q", c, got)
		}
	}
}

func TestTelegramPayload_Langs(t *testing.T) {
	str := func(s string) tengo.Object { return &tengo.String{Value: s} }
	two := func(a, b string) tengo.Object {
		return &tengo.Map{Value: map[string]tengo.Object{"uz-Cyrl": str(a), "ru": str(b)}}
	}
	arr := func(o ...tengo.Object) tengo.Object { return &tengo.Array{Value: o} }
	p, err := parseTelegramPayload(&tengo.Map{Value: map[string]tengo.Object{"text": two("Салом", "Привет"), "buttons": arr(arr(two("Ҳа", "Да"), str("y")), arr(str("OK"), str("o")))}})
	if err != nil || !p.HasLangs() {
		t.Fatalf("%v %v", p, err)
	}
	ru, uz := p.In("ru", ""), p.In("uz-Cyrl", "")
	if ru.Text != "Привет" || ru.Buttons[0][0].Text != "Да" || ru.Buttons[1][0].Text != "OK" || uz.Text != "Салом" || uz.Buttons[0][0].Text != "Ҳа" || uz.HasLangs() {
		t.Fatalf("ru %v, uz %v", ru, uz)
	}
	for name, bad := range map[string]tengo.Object{"bo'sh til": two("Салом", " "), "bo'sh jadval": &tengo.Map{Value: map[string]tengo.Object{}}, "uzun": two("а", strings.Repeat("б", 4001))} {
		if _, err := parseTelegramPayload(&tengo.Map{Value: map[string]tengo.Object{"text": bad}}); err == nil {
			t.Errorf("%s qabul qilindi", name)
		}
	}
}

// Yopilgan tildagi matn boşqasi bor ekan yuborilmaydi; faqat öşanisi bölsa yuboriladi - xabar jim yöqolmasin (O206).
func TestTelegramSend_ClosedLang(t *testing.T) {
	for _, c := range []struct {
		texts  map[string]string
		closed []string
		want   string
	}{
		{map[string]string{"uz-Cyrl": "К", "ru": "Р"}, []string{"uz-Cyrl"}, "Р"},
		{map[string]string{"en": "E", "ru": "Р"}, []string{"en"}, "Р"},
		{map[string]string{"uz-Cyrl": "К", "ru": "Р"}, nil, "К"},
		{map[string]string{"uz-Cyrl": "К"}, []string{"uz-Cyrl"}, "К"},
		{map[string]string{"uz-Cyrl": "К", "uz-Latn": "L"}, []string{"uz-Cyrl"}, "L"},
	} {
		m := TelegramSend{TextLangs: c.texts, ContactLangs: c.texts, Buttons: [][]TelegramButton{{{TextLangs: c.texts}}}}.In("uz-Latn", "uz-Latn", c.closed...)
		if m.Text != c.want || m.ContactButton != c.want || m.Buttons[0][0].Text != c.want {
			t.Errorf("%v, yopiq %v: %q, %q, %q", c.texts, c.closed, m.Text, m.ContactButton, m.Buttons[0][0].Text)
		}
	}
}
