package api

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

// README'dagi qamrov jadvali kodga mos (O188): AGENTS.md agentlarni şu jadvalga yuboradi. Avval u "13 turdan 6 tasi" deb
// qolib ketgan edi. Yuklagiç taniydigan har `kind:` bitta qator, qatordagi har endpoint haqiqiy marşrut.
func TestReadme_KindTable(t *testing.T) {
	data, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	_, sec, ok := strings.Cut(text, "\n## Qamrov")
	if !ok {
		t.Fatal("README.md da «Qamrov» bölimi yöq")
	}
	sec, _, _ = strings.Cut(sec, "\n## ")

	src, err := os.ReadFile("server.go")
	if err != nil {
		t.Fatal(err)
	}
	routes := map[string]bool{}
	for _, m := range regexp.MustCompile(`HandleFunc\("([^"]+)"`).FindAllStringSubmatch(string(src), -1) {
		routes[m[1]] = true
	}

	var got []string
	for _, row := range regexp.MustCompile("(?m)^\\| ((?:`[a-z_]+`(?:, )?)+) \\|(.*)$").FindAllStringSubmatch(sec, -1) {
		for _, k := range regexp.MustCompile("[a-z_]+").FindAllString(row[1], -1) {
			got = append(got, k)
		}
		for _, e := range regexp.MustCompile("`((?:(?:GET|POST|PUT|DELETE) )?/[^` ]+)`").FindAllStringSubmatch(row[2], -1) {
			method, path, found := strings.Cut(e[1], " ")
			if !found { // usulsiz: `/hs/{service}`
				method, path = "", e[1]
			}
			full := path
			if !strings.HasPrefix(path, "/hs/") {
				full = "/api/v1" + path
			}
			if method != "" {
				full = method + " " + full
			}
			if !routes[full] {
				t.Errorf("%s: %q marşruti server.go da yöq", row[1], full)
			}
		}
	}
	want := metadata.KnownKinds()
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		for _, k := range want {
			if !slices.Contains(got, k) {
				t.Errorf("README jadvalida yöq: %s", k)
			}
		}
		for _, k := range got {
			if !slices.Contains(want, k) {
				t.Errorf("README jadvalidagi %s ni yuklagiç tanimaydi", k)
			}
		}
		if len(got) != len(slices.Compact(slices.Clone(got))) {
			t.Error("jadvalda takror qator bor")
		}
	}
}
