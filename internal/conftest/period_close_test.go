package conftest

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"
)

// Oyni yopiş paketi (packages/period_close) eng kiçik buxgalteriya dasturida (examples/period-close-mini).
func TestPeriodCloseMiniConfigTests(t *testing.T) {
	results, err := Run(context.Background(), Options{SchemaDir: filepath.Join("..", "..", "examples", "period-close-mini")})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	_ = Write(&buf, "pretty", results)
	for _, r := range results {
		if !r.Passed() {
			t.Fatalf("period-close-mini testi o'tmadi:\n%s", buf.String())
		}
	}
	if len(results) < 1 {
		t.Fatalf("period-close-mini testlari: %d", len(results))
	}
}
