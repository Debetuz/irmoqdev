package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// Fon ishlovi (2026-12-07): background / timeout kalitlari.
func TestLoad_ProcessorBackground(t *testing.T) {
	load := func(extra string) (*SchemaRegistry, error) {
		return LoadFS(fstest.MapFS{"processors/p.yaml": {Data: []byte("kind: processor\nname: P\nscript_inline: |\n  log(\"ok\")\n" + extra)}}, ".")
	}
	reg, err := load("background: true\ntimeout: 2h\n")
	if err != nil {
		t.Fatal(err)
	}
	p := reg.Processors["P"]
	if !p.Background || p.Timeout != 2*time.Hour || p.RunTimeout() != 2*time.Hour {
		t.Errorf("p: %+v", p)
	}
	if reg, err = load("background: true\n"); err != nil || reg.Processors["P"].RunTimeout() != DefaultBackgroundTimeout {
		t.Errorf("standart vaqt chegarasi: %v %v", err, reg)
	}
	if reg, err = load(""); err != nil || reg.Processors["P"].Background {
		t.Errorf("oddiy ishlov: %v", err)
	}
	for name, extra := range map[string]string{
		"background'siz timeout": "timeout: 5m\n",
		"noto'g'ri davomiylik":   "background: true\ntimeout: besh\n",
		"juda katta":             "background: true\ntimeout: 48h\n",
		"juda kichik":            "background: true\ntimeout: 10ms\n",
	} {
		if _, err := load(extra); err == nil || !strings.Contains(err.Error(), "timeout") {
			t.Errorf("%s: xato kutilgan: %v", name, err)
		}
	}
}
