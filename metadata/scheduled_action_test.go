package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// scheduled_job: `processor` yoki `action: repost` - aynan bittasi (0.59).
func TestScheduledJobAction(t *testing.T) {
	for _, c := range []struct{ body, want string }{
		{"action: repost\n", ""},
		{"action: backup\n", "action"},
		{"action: repost\nprocessor: P\n", "processor"},
		{"action: repost\nparams: {a: 1}\n", "params"},
		{"", "processor"},
	} {
		_, err := LoadFS(fstest.MapFS{"scheduled/n.yaml": {Data: []byte("kind: scheduled_job\nname: N\nschedule: \"0 2 * * *\"\n" + c.body)},
			"processors/p.yaml": {Data: []byte("kind: processor\nname: P\nscript_inline: |\n  log(1)\n")}}, ".")
		if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%q: %v", c.body, err)
		}
	}
}
