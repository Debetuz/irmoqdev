package standalone

import (
	"os/exec"
	"strings"
	"testing"
)

// Mijoz kompyuteridagi tayyor dastur statistika yubormaydi (AGENTS.md 52): standalone telemetry paketini
// bilvosita ham import qilmasligi kerak.
func TestStandalone_NoTelemetry(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Skipf("go list: %v", err)
	}
	for _, p := range strings.Fields(string(out)) {
		if p == "github.com/Debetuz/irmoqdev/internal/telemetry" {
			t.Fatal("standalone internal/telemetry ni import qilmasligi kerak")
		}
	}
}
