package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// deadline_warn (2026-12-17): daqiqa / "Nm" / "Nh" / "Nd", faqat sana maydonida.
func TestDeadlineWarn(t *testing.T) {
	doc := func(field string) fstest.MapFS {
		return fstest.MapFS{"documents/d.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: D\nheader:\n  - " + field + "\n")}}
	}
	for raw, want := range map[string]int{"30": 30, "45m": 45, "2h": 120, "3d": 4320, "366d": 366 * 24 * 60} {
		reg, err := LoadFS(doc("{name: due, type: timestamp, deadline_warn: "+raw+"}"), ".")
		if err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		if got := reg.Documents["D"].HeaderFields[0].DeadlineWarn; got != want {
			t.Errorf("%s: %d, kutilgan %d", raw, got, want)
		}
	}
	if reg, err := LoadFS(doc("{name: due, type: timestamp}"), "."); err != nil || reg.Documents["D"].HeaderFields[0].DeadlineWarn != 0 {
		t.Errorf("standart 0: %v", err)
	}
	for _, field := range []string{
		"{name: due, type: string, length: 5, deadline_warn: 30}",
		"{name: due, type: timestamp, deadline_warn: 0}",
		"{name: due, type: timestamp, deadline_warn: -5}",
		"{name: due, type: timestamp, deadline_warn: 2w}",
		"{name: due, type: timestamp, deadline_warn: 367d}",
		"{name: due, type: timestamp, deadline_warn: [1]}",
	} {
		if _, err := LoadFS(doc(field), "."); err == nil || !strings.Contains(err.Error(), "deadline_warn") {
			t.Errorf("%s: deadline_warn xatosi kutilgan, olingan: %v", field, err)
		}
	}
}
