package businesslogic

import (
	"context"
	"testing"

	"github.com/d5/tengo/v2"
)

func TestAllocate_P11(t *testing.T) {
	s := tengo.NewScript([]byte(`
parts := allocate(decimal("100"), [1, 1, 1])
out0 := string(parts[0])
out1 := string(parts[1])
out2 := string(parts[2])
sum := string(parts[0] + parts[1] + parts[2])
`))
	_ = s.Add("decimal", NewDecimalConstructor())
	_ = s.Add("allocate", NewAllocateFunction())
	c, err := s.Compile()
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if err := c.RunContext(context.Background()); err != nil {
		t.Fatalf("run: %v", err)
	}
	if got := c.Get("out0").String(); got != "33.33" {
		t.Fatalf("out0 = %q, want 33.33", got)
	}
	if got := c.Get("out1").String(); got != "33.33" {
		t.Fatalf("out1 = %q, want 33.33", got)
	}
	if got := c.Get("out2").String(); got != "33.34" {
		t.Fatalf("out2 = %q, want 33.34", got)
	}
	if got := c.Get("sum").String(); got != "100" {
		t.Fatalf("sum = %q, want 100", got)
	}
}
