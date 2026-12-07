package textenc

import "testing"

func TestAuto(t *testing.T) {
	cases := []struct {
		in        []byte
		want, enc string
	}{
		{[]byte("Сумма=10.50"), "Сумма=10.50", UTF8},
		{append([]byte{0xEF, 0xBB, 0xBF}, []byte("Ўзбек")...), "Ўзбек", UTF8},
		// "Сумма" Windows-1251 da: D1 F3 EC EC E0; "Ўў" - A1 A2; "№" - B9.
		{[]byte{0xD1, 0xF3, 0xEC, 0xEC, 0xE0, ' ', 0xA1, 0xA2, ' ', 0xB9}, "Сумма Ўў №", Windows1251},
		{[]byte{}, "", UTF8},
	}
	for _, c := range cases {
		got, enc := Auto(c.in)
		if got != c.want || enc != c.enc {
			t.Errorf("Auto(% x) = %q, %s; kutilgan %q, %s", c.in, got, enc, c.want, c.enc)
		}
	}
}

func TestEncodeCP1251_RoundTrip(t *testing.T) {
	src := "Плательщик=ООО Ёлка ўзбек №1"
	b, ok := EncodeCP1251(src)
	if !ok {
		t.Fatal("ok=false")
	}
	if got, enc := Auto(b); got != src || enc != Windows1251 {
		t.Errorf("round trip: %q %s", got, enc)
	}
	if _, ok := EncodeCP1251("Қ"); ok {
		t.Error("Қ Windows-1251 da yo'q - ok=false kutilgan")
	}
}
