package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// Yozilgan, lekin böş yoki çegaradan taşqari oraliq jimgina "taymersiz" bölib qolmaydi.
func TestFormCommandEvery(t *testing.T) {
	for every, ok := range map[string]bool{`""`: false, "10s": true, "1s": true, "24h": true, "500ms": false, "25h": false, "abc": false} {
		_, err := LoadFS(fstest.MapFS{"documents/d.yaml": {Data: []byte("kind: document\nname: D\nheader:\n  - {name: note, type: string, optional: true}\n" +
			"form_commands:\n  - {name: tick, every: " + every + ", script: 'stop_timer()'}\n")}}, ".")
		if (err == nil) != ok || err != nil && !strings.Contains(err.Error(), "every") {
			t.Errorf("every: %s - %v", every, err)
		}
	}
}
