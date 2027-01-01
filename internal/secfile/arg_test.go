package secfile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestArg(t *testing.T) {
	file := filepath.Join(t.TempDir(), "x.dsn")
	if err := os.WriteFile(file, []byte("\ufeffhost=a password=b\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(filepath.Dir(file), "bosh")
	if err := os.WriteFile(empty, []byte("\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("X_DSN", "host=e")
	for in, want := range map[string]string{"host=x password=y": "host=x password=y", "@" + file: "host=a password=b", "env:X_DSN": "host=e",
		"env:X_YOQ": "", "@" + empty: "", "@" + file + ".yoq": ""} {
		if got, err := Arg(in); got != want || (err != nil) != (want == "") {
			t.Errorf("%s: %q %v", in, got, err)
		}
	}
}
