package storage

import (
	"strings"
	"testing"
)

func TestUnusedSweep(t *testing.T) {
	const id = "01945b6e-7c1a-7f00-8a3b-0123456789ab"
	for name, c := range map[string]struct {
		v    string
		used bool
	}{
		"maydonning özi":           {id, true},
		"katta harf":               {strings.ToUpper(id), true},
		"JSON içida":               {`{"photo":"` + id + `","n":"1-2"}`, true},
		"matn oxirida":             {"a-b-c-d-e-" + id, true},
		"boşqa UUIDʼdan keyin":     {"01945b6e-7c1a-7f00-8a3b-0123456789ff," + id, true},
		"defis bilan yopişgan":     {"-" + id + "-", true},
		"böş":                      {"", false},
		"kalta matn":               {"01945b6e-7c1a", false},
		"oxiri kesilgan":           {id[:35], false},
		"uzun, lekin oxiri kesiq":  {"xxxxxxxx" + id[:35], false},
		"bir belgisi boşqa":        {id[:35] + "c", false},
		"faqat defislar":           {strings.Repeat("-", 90), false},
		"defis joyida boşqa belgi": {strings.ReplaceAll(id, "-", "_") + "-", false},
	} {
		s := NewUnusedSweep([]Attachment{{ID: id}})
		s.Seen([]byte(c.v))
		if s.Done() != c.used {
			t.Errorf("%s: işlatilgan=%v, kutilgan %v", name, s.Done(), c.used)
		}
	}
}
