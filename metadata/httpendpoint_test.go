package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestLoad_HTTPEndpoints(t *testing.T) {
	reg, err := LoadFS(fstest.MapFS{"app.yaml": &fstest.MapFile{Data: []byte("kind: app\nhttp_endpoints:\n  - {name: gemini, synonyms: {ru: \"Gemini\"}}\n  - {name: hetzner, changes_data: true}\n")}}, ".")
	if err != nil {
		t.Fatal(err)
	}
	if ep := reg.HTTPEndpoint("GEMINI"); ep == nil || ep.Name != "gemini" || ep.Synonyms["ru"] != "Gemini" || len(reg.HTTPEndpoints()) != 2 {
		t.Errorf("http_endpoints = %+v", reg.HTTPEndpoints())
	}
	if reg.HTTPEndpoint("gemini").ChangesData || !reg.HTTPEndpoint("Hetzner").ChangesData || reg.NeededPlatform.Version != "0.73.0" {
		t.Errorf("changes_data: %+v, kerakli platforma %+v", reg.HTTPEndpoints(), reg.NeededPlatform)
	}
	if reg.HTTPEndpoint("yoq") != nil || (&SchemaRegistry{}).HTTPEndpoint("gemini") != nil {
		t.Error("mavjud bo'lmagan manzil topildi")
	}
	for bad, want := range map[string]string{
		"kind: app\nhttp_endpoints: [{name: \"1x\"}]\n":               "identifikator",
		"kind: app\nhttp_endpoints: [{name: a}, {name: A}]\n":         "takrorlanmoqda",
		"kind: app\nhttp_endpoints: [{name: a, url: \"http://x\"}]\n": "url",
	} {
		if _, err := LoadFS(fstest.MapFS{"app.yaml": &fstest.MapFile{Data: []byte(bad)}}, "."); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: xato = %v, %q kutilgan", bad, err, want)
		}
	}
}
