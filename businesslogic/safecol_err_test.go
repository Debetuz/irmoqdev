package businesslogic

import (
	"errors"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Ustun tuzatilganda xatoning turi yöqolmaydi: reject() rad etiş bölib qoladi, matni va kodi bilan.
func TestScript_SafeColumnKeepsReject(t *testing.T) {
	for _, src := range []string{
		`reject("qoldiq yetarli emas")`,
		`if string(1) == "1" { reject("qoldiq yetarli emas") }`,
		`x := string(1); y := int("2"); reject("qoldiq yetarli emas")`,
	} {
		_, err := RunProcessor(&metadata.SchemaRegistry{}, ProcessorContext{Processor: &metadata.ProcessorDef{Name: "T", TengoScript: src}})
		var re *RejectError
		if !errors.Is(err, ErrRejected) || !errors.As(err, &re) {
			t.Errorf("%s: rad etiş yöqoldi: %v", src, err)
		}
	}
}

// Foydalanuvçi matnidagi vaqt yoki manzil joy deb olinmaydi.
func TestScript_SafeColumnUserText(t *testing.T) {
	const text = "uçraşuv (main):1:60 va kassa:1:60 da"
	reg := &metadata.SchemaRegistry{Modules: map[string]string{"kassa": `export func(x) { return string(x) + string(x) }`}}
	_, err := RunProcessor(reg, ProcessorContext{Processor: &metadata.ProcessorDef{Name: "T", TengoScript: `k := import("kassa"); if string(1) + string(2) != "" { reject("` + text + `") }`}})
	if err == nil || !strings.Contains(err.Error(), text) {
		t.Errorf("matn özgardi: %v", err)
	}
}
