package businesslogic

import (
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Skript subkontoni katta harf yoki defissiz bersa ham provodkaga yagona yozuvda tuşadi: qoldiq va qator çeklovi uni matn
// sifatida soliştiradi (O237).
func TestSubcontoUUIDForm(t *testing.T) {
	const id = "01a2d60b-05bd-72ed-9115-c928766b2fa4"
	ar, acc := &metadata.AccountingRegisterDef{Name: "Journal"}, AccountInfo{Code: "4010", RequiredSubconto: []string{"Who"}}
	for in, want := range map[string]string{id: id, "01A2D60B-05BD-72ED-9115-C928766B2FA4": id, "01a2d60b05bd72ed9115c928766b2fa4": id, "{" + id + "}": id, "Asosiy": "Asosiy"} {
		got, err := extractSubconto(ar, map[string]interface{}{"subconto_dt": map[string]interface{}{"Who": in}}, "subconto_dt", acc)
		if err != nil || got["Who"] != want {
			t.Errorf("%s: %v, %v", in, got, err)
		}
	}
}
