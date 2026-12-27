package metadata

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// Muallif öqiydigan hujjatlarda har bir YAML kaliti bölişi kerak (`kalit` yoki "kalit:"). Yangi kalit
// qöşilsa - docs/schema_keys.md yoki mavzu qöllanmasiga yozing.
func TestDocs_EveryYAMLKeyIsDocumented(t *testing.T) {
	var src, docs strings.Builder
	read := func(b *strings.Builder, pattern string, skip func(string) bool) {
		files, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if skip != nil && skip(filepath.Base(f)) {
				continue
			}
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			b.Write(data)
			b.WriteByte('\n')
		}
	}
	read(&src, "*.go", func(n string) bool { return strings.HasSuffix(n, "_test.go") })
	// Ichki tahlil va reja fayllari muallif hujjati hisoblanmaydi.
	internal := regexp.MustCompile(`qarorlar|reja|plan|tahlil|design`)
	for _, p := range []string{"../docs/*.md", "../*/README.md", "../README*.md", "../cmd/irmoqdemo/schema/AGENTS.md", "../api/*/README.md"} {
		read(&docs, p, internal.MatchString)
	}

	keys := map[string]bool{}
	for _, m := range regexp.MustCompile(`yaml:"([a-z_0-9]+)[",]`).FindAllStringSubmatch(src.String(), -1) {
		keys[m[1]] = true
	}
	text := docs.String()
	var missing []string
	for k := range keys {
		if !regexp.MustCompile(`(?m)(^|[\s{,\[(` + "`" + `.\-])` + k + `(:|` + "`" + `)`).MatchString(text) {
			missing = append(missing, k)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("%d ta YAML kaliti hujjatlarda yöq: %s", len(missing), strings.Join(missing, ", "))
	}
}
