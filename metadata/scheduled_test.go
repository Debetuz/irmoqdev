package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestParseCron(t *testing.T) {
	loc := time.UTC
	at := func(s string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04", s, loc)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	cases := []struct {
		spec, now, next string
	}{
		{"* * * * *", "2026-12-01 10:15", "2026-12-01 10:16"},
		{"30 2 * * *", "2026-12-01 10:15", "2026-12-02 02:30"},
		{"*/15 * * * *", "2026-12-01 10:15", "2026-12-01 10:30"},
		{"0 9 * * 1-5", "2026-12-04 10:00", "2026-12-07 09:00"}, // juma -> dushanba
		{"0 0 1 * *", "2026-12-01 10:00", "2027-01-01 00:00"},
		{"0 12 * * 0", "2026-12-01 10:00", "2026-12-06 12:00"}, // yakshanba = 0
		{"0 12 * * 7", "2026-12-01 10:00", "2026-12-06 12:00"}, // yakshanba = 7
		{"5,35 8-9 * * *", "2026-12-01 08:40", "2026-12-01 09:05"},
		{"0 0 29 2 *", "2026-03-01 00:00", "2028-02-29 00:00"},  // kabisa yili
		{"0 10 15 * 1", "2026-12-01 11:00", "2026-12-07 10:00"}, // kun YOKI hafta kuni (Vixie)
	}
	for _, c := range cases {
		cs, err := ParseCron(c.spec)
		if err != nil {
			t.Fatalf("%q: %v", c.spec, err)
		}
		got := cs.Next(at(c.now))
		if !got.Equal(at(c.next)) {
			t.Errorf("%q Next(%s) = %s, kutilgan %s", c.spec, c.now, got.Format("2006-01-02 15:04 Mon"), c.next)
		}
		if !cs.Match(at(c.next)) {
			t.Errorf("%q Match(%s) = false", c.spec, c.next)
		}
	}
	for _, bad := range []string{"", "* * * *", "60 * * * *", "* 24 * * *", "* * 0 * *", "* * * 13 *", "* * * * 8", "*/0 * * * *", "a * * * *", "5-1 * * * *"} {
		if _, err := ParseCron(bad); err == nil {
			t.Errorf("%q: xato kutilgan edi", bad)
		}
	}
}

func TestLoad_ScheduledJob(t *testing.T) {
	proc := `kind: processor
name: Recalc
params:
  - {name: date, type: timestamp}
script_inline: |
  log("ok")
`
	fs := fstest.MapFS{
		"processors/recalc.yaml": {Data: []byte(proc)},
		"scheduled/nightly.yaml": {Data: []byte(`kind: scheduled_job
name: Nightly
synonyms: {ru: "Ночной пересчет"}
schedule: "30 2 * * *"
processor: Recalc
params: {date: "{{today}}"}
`)},
	}
	reg, err := LoadFS(fs, ".")
	if err != nil {
		t.Fatal(err)
	}
	j := reg.ScheduledJobs["Nightly"]
	if j == nil || !j.Enabled || j.Cron == nil || j.Processor != "Recalc" || j.Params["date"] != "{{today}}" {
		t.Fatalf("job: %+v", j)
	}

	bad := map[string]string{
		"noto'g'ri cron":      "schedule: \"99 * * * *\"\nprocessor: Recalc\nparams: {date: x}\n",
		"processor yo'q":      "schedule: \"* * * * *\"\nprocessor: Nope\n",
		"parametr berilmagan": "schedule: \"* * * * *\"\nprocessor: Recalc\n",
		"ortiqcha parametr":   "schedule: \"* * * * *\"\nprocessor: Recalc\nparams: {date: x, extra: 1}\n",
	}
	for name, body := range bad {
		fs := fstest.MapFS{
			"processors/recalc.yaml": {Data: []byte(proc)},
			"scheduled/j.yaml":       {Data: []byte("kind: scheduled_job\nname: J\n" + body)},
		}
		if _, err := LoadFS(fs, "."); err == nil || !strings.Contains(err.Error(), "ScheduledJob.J") {
			t.Errorf("%s: kutilgan xato yo'q: %v", name, err)
		}
	}
}
