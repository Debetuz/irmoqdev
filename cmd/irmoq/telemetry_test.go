package main

import (
	"path/filepath"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

func TestAppKeyAndVariant(t *testing.T) {
	reg := &metadata.SchemaRegistry{App: &metadata.AppDef{
		Synonyms: metadata.LocalizedString{"ru": "Кирпичный завод", "en": "Brick factory"},
		Update:   &metadata.AppUpdateDef{Product: "gishtzavod"},
	}}
	if k := appKey(reg); k != "gishtzavod" {
		t.Fatal(k)
	}
	reg.App.Update = nil
	if k := appKey(reg); k != "Brick factory" {
		t.Fatal(k)
	}
	if appKey(nil) != "" || appKey(&metadata.SchemaRegistry{}) != "" {
		t.Fatal("app.yaml'siz kalit bo'ş bo'lişi kerak")
	}
	cases := []struct {
		dir, hint, want string
	}{
		{filepath.Join("DemoFor_Irmoq", "GishtZavod", "config"), filepath.Join("dist", "GishtZavod.exe"), ""},
		{filepath.Join("DemoFor_Irmoq", "GishtZavod", "config"), filepath.Join("dist", "GishtZavod_Demo.exe"), "demo"},
		{filepath.Join("apps", "GishtZavod", "config_demo"), "", "demo"},
		{filepath.Join("apps", "GishtZavod", "config"), filepath.Join("data", "demo.db"), "demo"},
	}
	for _, c := range cases {
		if v := appVariant(c.dir, c.hint); v != c.want {
			t.Errorf("%s %s: %q", c.dir, c.hint, v)
		}
	}
}
