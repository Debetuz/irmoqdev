package businesslogic

import (
	"context"
	"errors"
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

// Ötkaziş muddati (storage.TxEngine) tugasa skript ham töxtaydi: u ScriptTimeout'gaça davom etib sörovni ushlab turmaydi.
func TestRun_ContextStopsScript(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	start := time.Now()
	_, err := Run(balancesRegistry(t), `for { }`, ScriptContext{Ctx: ctx})
	if !errors.Is(err, context.Canceled) || time.Since(start) > 5*time.Second {
		t.Fatalf("%v, %s", err, time.Since(start))
	}
}
