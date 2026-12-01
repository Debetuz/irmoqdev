package version

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// Versiya semver shaklida va CHANGELOG.md'da shu versiya bo'limi bor.
func TestVersion_SemverAndChangelog(t *testing.T) {
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(Version) {
		t.Fatalf("Version %q semver emas", Version)
	}
	data, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("CHANGELOG.md: %v", err)
	}
	if !strings.Contains(string(data), "## "+Version+" ") {
		t.Errorf("CHANGELOG.md'da \"## %s \" bo'limi yo'q — versiya oshirilganda CHANGELOG ham yoziladi", Version)
	}
}

func TestCompare(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{{"0.7", "0.7.0", 0}, {"0.7.0", "0.8.0", -1}, {"1.10.0", "1.9.9", 1}, {"1.0", "1.0.1", -1}, {"2", "1.99", 1}} {
		if got := Compare(c.a, c.b); got != c.want {
			t.Errorf("Compare(%q,%q) = %d, kutilgan %d", c.a, c.b, got, c.want)
		}
	}
}
