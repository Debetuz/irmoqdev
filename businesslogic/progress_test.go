package businesslogic

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

func TestRunProcessor_ProgressAndCancel(t *testing.T) {
	reg := &metadata.SchemaRegistry{}
	var got [][3]any
	p := &metadata.ProcessorDef{Name: "P", TengoScript: `progress(1, 10)
progress(20, 10, "oxiri")`}
	if _, err := RunProcessor(reg, ProcessorContext{Processor: p, Progress: func(d, tot int64, m string) { got = append(got, [3]any{d, tot, m}) }}); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != [3]any{int64(1), int64(10), ""} || got[1] != [3]any{int64(20), int64(10), "oxiri"} {
		t.Errorf("progress: %v", got)
	}
	// Progress funksiyasisiz (oddiy ishlov) - xato emas.
	if _, err := RunProcessor(reg, ProcessorContext{Processor: p}); err != nil {
		t.Errorf("progress'siz: %v", err)
	}
	for src, msg := range map[string]string{`progress(1)`: "2 yoki 3", `progress(-1, 2)`: "manfiy", `progress("a", 2)`: "butun son", `progress(1, 2, 3)`: "satr"} {
		_, err := RunProcessor(reg, ProcessorContext{Processor: &metadata.ProcessorDef{Name: "P", TengoScript: src}})
		if err == nil || !strings.Contains(err.Error(), msg) {
			t.Errorf("%s: %v", src, err)
		}
	}
	// Bekor qilish: cheksiz tsikl ctx bekor qilingach ErrCanceled bilan to'xtaydi.
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(100 * time.Millisecond); cancel() }()
	start := time.Now()
	_, err := RunProcessor(reg, ProcessorContext{Processor: &metadata.ProcessorDef{Name: "P", TengoScript: `for true {}`}, Ctx: ctx, Timeout: time.Minute})
	if !errors.Is(err, ErrCanceled) || time.Since(start) > 10*time.Second {
		t.Errorf("bekor qilish: %v (%s)", err, time.Since(start))
	}
	// Vaqt chegarasi.
	_, err = RunProcessor(reg, ProcessorContext{Processor: &metadata.ProcessorDef{Name: "P", TengoScript: `for true {}`}, Ctx: context.Background(), Timeout: 150 * time.Millisecond})
	if err == nil || !strings.Contains(err.Error(), "tugamadi") {
		t.Errorf("vaqt chegarasi: %v", err)
	}
}
