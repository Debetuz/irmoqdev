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

// Mayda summa köp qatorga (2026-12-27 sinovi): 0.05 ni 10 ta teng qatorga taqsimlaganda avval 0.01 x 9 va -0.04
// çiqar edi. Endi heç bir ulus manfiy emas, yig'indi aynan summa. Böş röyxatga nol bölmagan summa - xato.
func TestAllocate_NoOppositeSignShare(t *testing.T) {
	run := func(src string) (*tengo.Compiled, error) {
		s := tengo.NewScript([]byte(src))
		_ = s.Add("decimal", NewDecimalConstructor())
		_ = s.Add("allocate", NewAllocateFunction())
		c, err := s.Compile()
		if err != nil {
			t.Fatalf("compile: %v", err)
		}
		return c, c.RunContext(context.Background())
	}
	c, err := run(`
parts := allocate(decimal("0.05"), [1, 1, 1, 1, 1, 1, 1, 1, 1, 1])
sum := decimal("0")
neg := 0
list := ""
for p in parts {
	sum = sum + p
	if p < decimal("0") { neg++ }
	list += string(p) + " "
}
total := string(sum)
`)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if got := c.Get("neg").Int(); got != 0 {
		t.Errorf("manfiy uluslar: %d (%s)", got, c.Get("list").String())
	}
	if got := c.Get("total").String(); got != "0.05" {
		t.Errorf("yig'indi %q, kutilgan 0.05 (%s)", got, c.Get("list").String())
	}
	// Manfiy summa (qaytariş): uluslar musbat bölmasin.
	c, err = run(`
parts := allocate(decimal("-0.05"), [1, 1, 1, 1, 1, 1, 1, 1, 1, 1])
sum := decimal("0")
pos := 0
for p in parts {
	sum = sum + p
	if p > decimal("0") { pos++ }
}
total := string(sum)
`)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if c.Get("pos").Int() != 0 || c.Get("total").String() != "-0.05" {
		t.Errorf("manfiy summa: musbat uluslar %d, yig'indi %s", c.Get("pos").Int(), c.Get("total").String())
	}
	if _, err := run(`parts := allocate(decimal("100"), [])`); err == nil {
		t.Error("böş röyxatga 100 ni taqsimlaş xato berişi kerak")
	}
	if _, err := run(`parts := allocate(decimal("0"), [])`); err != nil {
		t.Errorf("böş röyxatga nol: xato kutilmagan: %v", err)
	}
}
