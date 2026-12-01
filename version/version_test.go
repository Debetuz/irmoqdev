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
