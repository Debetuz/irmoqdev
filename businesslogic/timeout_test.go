package businesslogic

import (
	"strings"
	"testing"
	"time"
)

// Skript vaqt chegarasi (2026-12-01): cheksiz tsikl so'rovni osib qo'ymaydi.
func TestRun_ScriptTimeout(t *testing.T) {
	old := ScriptTimeout
	ScriptTimeout = 200 * time.Millisecond
	t.Cleanup(func() { ScriptTimeout = old })
	reg := balancesRegistry(t)
	start := time.Now()
	_, err := Run(reg, `for { }`, ScriptContext{})
	if err == nil || !strings.Contains(err.Error(), "tugamadi") {
		t.Fatalf("xato kutilgandi: %v", err)
	}
	if time.Since(start) > 5*time.Second {
		t.Errorf("juda uzoq: %v", time.Since(start))
	}
}
