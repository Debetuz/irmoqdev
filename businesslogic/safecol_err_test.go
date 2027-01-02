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

// Muallif matni Tengo joy qatoriga aynan öxşasa ham özgarmaydi.
func TestScript_SafeColumnRejectText(t *testing.T) {
	const text = "sabab\n\tat (main):1:60"
	_, err := RunProcessor(&metadata.SchemaRegistry{}, ProcessorContext{Processor: &metadata.ProcessorDef{Name: "T",
		TengoScript: `x := string(1); y := string(2); reject("sabab\n\tat (main):1:60")`}})
	var re *RejectError
	if !errors.As(err, &re) || re.Message != text || !strings.Contains(err.Error(), text) {
		t.Errorf("matn özgardi: %q", err)
	}
}

// Otladkada xato joyi oddiy ijrodagidek: otladka belgilari ham, himoya ham ustunni surmaydi.
func TestScript_DebugColumn(t *testing.T) {
	reg := testRegistry(t)
	reg.Modules = map[string]string{"m": "export {\n  f: func(x) { y := x; return string(1) + decimal(y) }\n}"}
	for _, src := range []string{
		`v := [string(1), decimal("x")]`,
		"x := 1\nif x == 1 { y := string(x); v := [y, decimal(\"x\")] }",
		"x := 0\r\nfor i in [1, 2] { s := string(i) + string(2); x = i / x }",
		`m := import("m"); a := string(1); m.f("z")`,
	} {
		places := func(d Debugger) string {
			_, err := Run(reg, src, ScriptContext{Debug: d})
			if err == nil {
				t.Fatalf("%s: xato kutilgan", src)
			}
			return strings.Join(safeColRe.FindAllString(err.Error(), -1), "")
		}
		if plain, debug := places(nil), places(&recDebugger{}); plain == "" || debug != plain {
			t.Errorf("%s:\n  oddiy: %q\n  otladka: %q", src, plain, debug)
		}
	}
}
