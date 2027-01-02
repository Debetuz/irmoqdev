package version

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"gopkg.in/yaml.v3"
)

// O185: sarlavha va işlab çiquvçi nomi YAML'ga va app.yaml matniga aynan tuşadi.
func TestNewApp_TitleText(t *testing.T) {
	t.Parallel()
	out := filepath.Join(t.TempDir(), "x")
	exe, _ := fakeIrmoq(t, "99.0.0")
	const title = `A\new $1 $& C:\b`
	if log, err := runScript(t, "new-app.ps1", "Sinov", "-Title", title, "-Vendor", `V\x $1`, "-OutDir", out, "-Irmoq", exe); err != nil {
		t.Fatalf("%v: %s", err, log)
	}
	raw, err := os.ReadFile(filepath.Join(out, "config", "app.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var app struct {
		Synonyms map[string]string `yaml:"synonyms"`
		Vendor   string            `yaml:"vendor"`
		Version  string            `yaml:"version"`
	}
	if err := yaml.Unmarshal(raw, &app); err != nil {
		t.Fatalf("%v\n%s", err, regexp.MustCompile(`(?m)^(synonyms|vendor).*$`).FindAllString(string(raw), -1))
	}
	if app.Synonyms["ru"] != title || app.Synonyms["en"] != title || app.Vendor != `V\x $1` || app.Version != "1.0.0" {
		t.Errorf("app.yaml: %+v", app)
	}
}

// O185: xatoda yarimta papka qolmaydi, -Force bilan eski konfiguratsiya ham saqlanadi.
func TestNewApp_FailureLeavesNothing(t *testing.T) {
	t.Parallel()
	out := filepath.Join(t.TempDir(), "x")
	exe, _ := fakeIrmoq(t, "99.0.0")
	if log, err := runScript(t, "new-app.ps1", "Sinov", "-Category", "Yomon Nom", "-OutDir", out, "-Irmoq", exe); err == nil {
		t.Fatalf("xato kutilgan edi: %s", log)
	}
	if list, _ := os.ReadDir(out); len(list) != 0 {
		t.Errorf("papka qoldi: %v", list)
	}
	mine := filepath.Join(out, "config", "mine.yaml")
	if err := os.MkdirAll(filepath.Dir(mine), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mine, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if log, err := runScript(t, "new-app.ps1", "Sinov", "-Force", "-Logo", filepath.Join(out, "yoq.svg"), "-OutDir", out, "-Irmoq", exe); err == nil {
		t.Fatalf("xato kutilgan edi: %s", log)
	}
	if _, err := os.Stat(mine); err != nil {
		t.Errorf("eski konfiguratsiya: %v", err)
	}
	if list, _ := os.ReadDir(out); len(list) != 1 {
		t.Errorf("ortiqça papka: %v", list)
	}
}
