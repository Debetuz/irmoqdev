package businesslogic

import (
	"strings"
	"testing"
)

// Buxgalter AGENTS.md dagi poçta misoli (append bilan skip röyxati) haqiqatan işlaydi.
func TestMailReceive_SkipFromLoop(t *testing.T) {
	script := `olingan := []
for id in ["77:1"] { olingan = append(olingan, id) }
for m in mail.receive("orders", {skip: olingan}) { log(m.id) }`
	reg, p := mailProcessor(t, script)
	f := &fakeMail{}
	if _, err := RunProcessor(reg, ProcessorContext{Processor: p, Mail: f}); err != nil {
		t.Fatal(err)
	}
	if strings.Join(f.got.Skip, ",") != "77:1" {
		t.Fatalf("skip: %v", f.got.Skip)
	}
}
