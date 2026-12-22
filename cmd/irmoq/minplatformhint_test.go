package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

func TestMinPlatformHint(t *testing.T) {
	need := metadata.PlatformNeed{Version: "0.55.0", Key: "where", File: "journals/bank.yaml"}
	for _, c := range []struct {
		min  string
		hint bool
	}{{"0.48", true}, {"", true}, {"0.55", false}, {"0.55.0", false}, {"0.60", false}} {
		var b bytes.Buffer
		minPlatformHint(&b, &metadata.SchemaRegistry{App: &metadata.AppDef{MinPlatform: c.min}, NeededPlatform: need})
		if got := b.Len() > 0; got != c.hint {
			t.Errorf("min_platform %q: maslahat=%v, kutilgan %v", c.min, got, c.hint)
		}
		if c.hint && (!strings.Contains(b.String(), `min_platform: "0.55"`) || !strings.Contains(b.String(), "where")) {
			t.Errorf("maslahat matni: %s", b.String())
		}
	}
}
