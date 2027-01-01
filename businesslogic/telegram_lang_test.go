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
