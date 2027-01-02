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

// Rekursiya xabaridagi joy asl matndan olinadi: u ikkinçi marta surilmaydi.
func TestScript_SafeColumnRecursion(t *testing.T) {
	_, err := RunProcessor(&metadata.SchemaRegistry{}, ProcessorContext{Processor: &metadata.ProcessorDef{Name: "T",
		TengoScript: `a := string(1) + string(2); f := func(n) { return f(n) + 1 }; f(1)`}})
	if err == nil || !strings.Contains(err.Error(), "(main):1:51") {
		t.Errorf("1:51 kutilgan: %v", err)
	}
}

func TestUnsafeCol(t *testing.T) {
	ins := []safeIns{{offset: 2, length: 10}, {offset: 5, length: 1}} // "ab" dan keyin 10 belgi, "abcde" dan keyin 1 belgi
	for col, want := range map[int]int{1: 1, 2: 2, 3: 3, 4: 3, 12: 3, 13: 3, 14: 4, 15: 5, 16: 6, 17: 6, 18: 7} {
		if got := unsafeCol("abcdefgh", ins, 1, col); got != want {
			t.Errorf("ustun %d: %d, kutilgan %d", col, got, want)
		}
	}
}
