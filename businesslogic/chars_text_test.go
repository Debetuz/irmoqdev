package businesslogic

import (
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Skript öqigan xususiyatlar qiymati bazadagi JSON matn: qatorlarni boricha qaytarganda (set_rows(section_rows(...))) ham olinadi.
func TestConvertCharsValue_Text(t *testing.T) {
	reg, err := metadata.LoadFS(fstest.MapFS{"specs.yaml": {Data: []byte("kind: chart_of_characteristics\nname: Specs\ncharacteristics:\n  - {name: color, type: string}\n" +
		"  - {name: count, type: int64}\n  - {name: taxable, type: bool}\n  - {name: weight, type: decimal, precision: 10, scale: 2}\n")}}, ".")
	if err != nil {
		t.Fatal(err)
	}
	ch := reg.ChartsOfCharacteristics["Specs"]
	for in, want := range map[string]string{
		`{"color":"a\u0026b","count":9007199254740993,"taxable":false,"weight":"2.50"}`: `{"color":"a\u0026b","count":9007199254740993,"taxable":false,"weight":"2.5"}`,
		`{"weight":2.5}`: `{"weight":"2.5"}`,
		`{}`:             `{}`,
	} {
		got, err := convertCharsValue(ch, in)
		if err != nil || got != want {
			t.Errorf("%s: %v (%v), kutilgan %s", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "null", "[1]", "salom", `{"yoq":1}`, `{"count":1.5}`} {
		if got, err := convertCharsValue(ch, bad); err == nil {
			t.Errorf("%q qabul qilindi: %v", bad, got)
		}
	}
}
