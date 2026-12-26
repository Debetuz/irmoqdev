package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// Boşqa kunga qöyilgan hujjatning soati (B4, 0.59).
func TestDocumentTimeOfDay(t *testing.T) {
	const doc = "kind: document\nname: Memo\nheader:\n  - {name: note, type: string, length: 20}\n"
	for extra, want := range map[string]string{
		"":                            "12:00:00",
		"closes_period: true\n":       "23:59:59",
		"time_of_day: start\n":        "00:00:00",
		"time_of_day: end\n":          "23:59:59",
		"time_of_day: 08:30\n":        "08:30:00", // qöştirnoqsiz ham matn bölib öqiladi
		"time_of_day: 9:05\n":         "09:05:00",
		"time_of_day: \"18:00:05\"\n": "18:00:05",
		"time_of_day: keep\n":         "",
	} {
		reg, err := LoadFS(fstest.MapFS{"m.yaml": {Data: []byte(doc + extra)}}, ".")
		if err != nil {
			t.Errorf("%q: %v", extra, err)
			continue
		}
		if got := reg.Documents["Memo"].TimeOfDay; got != want {
			t.Errorf("%q: %q, kutilgan %q", extra, got, want)
		}
	}
	for _, bad := range []string{"25:00", "tuşdan keyin", "1230"} {
		_, err := LoadFS(fstest.MapFS{"m.yaml": {Data: []byte(doc + "time_of_day: " + bad + "\n")}}, ".")
		if err == nil || !strings.Contains(err.Error(), "time_of_day") {
			t.Errorf("%q: xato kutilgan edi: %v", bad, err)
		}
	}
}
