package winsvc

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestAbsPaths(t *testing.T) {
	got := AbsPaths([]string{"-schema", "cfg", "-db=data/x.db", "-overlay", "a,b", "-backend", "sqlite", "-addr", "0.0.0.0:8080"})
	for _, i := range []int{1, 4} {
		if !filepath.IsAbs(strings.Split(got[i], ",")[0]) {
			t.Errorf("%d: %s mutlaq emas", i, got[i])
		}
	}
	if !strings.HasPrefix(got[2], "-db=") || !filepath.IsAbs(strings.TrimPrefix(got[2], "-db=")) {
		t.Errorf("-db=: %s", got[2])
	}
	if len(strings.Split(got[4], ",")) != 2 {
		t.Errorf("overlay ro'yxat: %s", got[4])
	}
	if got[6] != "sqlite" || got[8] != "0.0.0.0:8080" {
		t.Errorf("boshqa argumentlarga tegilmasligi kerak: %v", got)
	}
	dsn := AbsPaths([]string{"-db", "host=localhost dbname=x"})
	if dsn[1] != "host=localhost dbname=x" {
		t.Errorf("DSN o'zgarmasligi kerak: %v", dsn)
	}
}

func TestLANPort(t *testing.T) {
	for args, want := range map[string]struct {
		port string
		open bool
	}{
		"-addr 0.0.0.0:8080":   {"8080", true},
		"-addr=:9000":          {"9000", true},
		"-addr 127.0.0.1:8080": {"8080", false},
		"-addr localhost:81":   {"81", false},
		"-db x.db":             {"", false},
	} {
		p, open := LANPort(strings.Fields(args))
		if p != want.port || open != want.open {
			t.Errorf("%s: %s %v", args, p, open)
		}
	}
}
