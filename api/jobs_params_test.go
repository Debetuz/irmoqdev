package api

import (
	"net/http"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Reja işi parametrlari (2026-12-27 sinovi): `int` parametrga YAML soni berilsa iş bajariladi (avval son matnga
// aylanib, "int - JSON SON sifatida berilişi şart" xatosi bilan har safar yiqilar edi), notoğri qiymat va nomaʼlum
// şablon esa yuklaşda rad etiladi.
func jobParamsFS(params string) fstest.MapFS {
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	return fstest.MapFS{
		"catalogs/units.yaml": f("kind: catalog\nname: Units\nattributes:\n  - {name: title, type: string, length: 50}\n"),
		"processors/make_units.yaml": f("kind: processor\nname: MakeUnits\nparams:\n  - {name: n, type: int}\n  - {name: rate, type: decimal, precision: 10, scale: 2}\n" +
			"  - {name: as_of, type: timestamp}\n  - {name: enabled, type: bool}\n" +
			"script_inline: |\n  for i := 0; i < params.n; i++ {\n      catalogs.Units.add({title: \"u\" + string(i) + \" \" + string(params.rate)})\n  }\n"),
		"scheduled/nightly.yaml": f("kind: scheduled_job\nname: Nightly\nschedule: \"30 2 * * *\"\nprocessor: MakeUnits\nparams: " + params + "\n"),
	}
}

func TestSQLite_JobIntParam(t *testing.T) {
	reg, err := metadata.LoadFS(jobParamsFS(`{n: 3, rate: 12.5, as_of: "{{today}}", enabled: true}`), ".")
	if err != nil {
		t.Fatal(err)
	}
	ts := testServerSQLiteReg(t, reg, nil, nil)
	resp, run := doJSON(t, http.MethodPost, ts.URL+"/api/v1/jobs/Nightly/run", nil)
	if resp.StatusCode != http.StatusOK || run["ok"] != true {
		t.Fatalf("iş bajarilmadi: %d %v", resp.StatusCode, run)
	}
	_, rows := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Units", nil)
	if len(rows) != 3 {
		t.Fatalf("3 ta birlik kutilgan: %v", rows)
	}
}

func TestJobParamValuesCheckedAtLoad(t *testing.T) {
	for params, want := range map[string]string{
		`{n: abc, rate: 1, as_of: "{{today}}", enabled: true}`:         `"n"`,
		`{n: "1", rate: 1, as_of: "{{today}}", enabled: true}`:         `"n"`,
		`{n: 1, rate: narx, as_of: "{{today}}", enabled: true}`:        `"rate"`,
		`{n: 1, rate: 1, as_of: "{{todya}}", enabled: true}`:           `{{todya}}`,
		`{n: 1, rate: 1, as_of: "ertaga", enabled: true}`:              `"as_of"`,
		`{n: 1, rate: 1, as_of: "{{today}}", enabled: balki}`:          `"enabled"`,
		`{n: "{{today}}", rate: 1, as_of: "{{today}}", enabled: true}`: `"n"`,
	} {
		_, err := metadata.LoadFS(jobParamsFS(params), ".")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: yuklaşda %s haqida xato kutilgan, olingan: %v", params, want, err)
		}
	}
	for _, params := range []string{
		`{n: 0, rate: "12.50", as_of: "2026-12-31T00:00:00Z", enabled: false}`,
		`{n: 7, rate: 3, as_of: "{{ today | minus_days:20 }}", enabled: true}`,
	} {
		if _, err := metadata.LoadFS(jobParamsFS(params), "."); err != nil {
			t.Errorf("%s: yuklanişi kerak: %v", params, err)
		}
	}
}
