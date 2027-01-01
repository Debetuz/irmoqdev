package version

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// readmeFiles - GitHub bosh sahifasining til nusxalari. Birinçisi asosiy, qolganlari unga soliştiriladi.
var readmeFiles = []string{"README.md", "README.uz-Latn.md", "README.ru.md", "README.en.md"}

var readmeLink = regexp.MustCompile(`\]\(([^)\s]+)\)|href="([^"]+)"`)

var readmeLangExt = regexp.MustCompile(`\.(uz-Latn|ru|en)\.md$`)

type readmeShape struct {
	sections int      // "## " bölimlari
	fences   []string // kod bloklarining tili, tartibi bilan
	links    []string // til nusxalariga havoladan boşqa hamma havola
	langs    []string // til nusxalariga havolalar
	body     string
}

func readReadme(t *testing.T, name string) readmeShape {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", name))
	if err != nil {
		t.Fatal(err)
	}
	s := readmeShape{body: strings.ReplaceAll(string(data), "\r\n", "\n")}
	inCode := false
	for _, line := range strings.Split(s.body, "\n") {
		if lang, ok := strings.CutPrefix(line, "```"); ok {
			if !inCode {
				s.fences = append(s.fences, lang)
			}
			inCode = !inCode
			continue
		}
		if inCode {
			continue
		}
		if strings.HasPrefix(line, "## ") {
			s.sections++
		}
		for _, m := range readmeLink.FindAllStringSubmatch(line, -1) {
			link := m[1] + m[2]
			if slices.Contains(readmeFiles, link) {
				s.langs = append(s.langs, link)
				continue
			}
			if !strings.Contains(link, "://") {
				if _, err := os.Stat(filepath.Join("..", filepath.FromSlash(link))); err != nil {
					t.Errorf("%s: havoladagi fayl yöq: %s", name, link)
				}
			}
			// Qöllanma yoki yangilik sahifasining til nusxasi asosiysi bilan bir havola hisoblanadi.
			s.links = append(s.links, readmeLangExt.ReplaceAllString(link, ".md"))
		}
	}
	slices.Sort(s.links)
	return s
}

// Bitta README özgarib, qolgan tillardagisi orqada qolmasin: bölimlar, kod bloklari va havolalar bir xil.
func TestReadme_LanguagesMatch(t *testing.T) {
	base := readReadme(t, readmeFiles[0])
	for _, name := range readmeFiles {
		t.Run(name, func(t *testing.T) {
			got := readReadme(t, name)
			if got.sections != base.sections {
				t.Errorf("bölimlar soni %d, %s da %d", got.sections, readmeFiles[0], base.sections)
			}
			if !slices.Equal(got.fences, base.fences) {
				t.Errorf("kod bloklari %q, %s da %q", got.fences, readmeFiles[0], base.fences)
			}
			if !slices.Equal(got.links, base.links) {
				t.Errorf("havolalar mos emas:\n  bor:   %q\n  kerak: %q", got.links, base.links)
			}
			for _, other := range readmeFiles {
				if other != name && !slices.Contains(got.langs, other) {
					t.Errorf("%s ga havola yöq", other)
				}
			}
			// Loyiha nomi sahifada - IrmoqDev (2027-01-01); IRMOQ_... - muhit özgaruvçilari.
			if !strings.HasPrefix(got.body, "# IrmoqDev\n") {
				t.Error("sarlavha «# IrmoqDev» emas")
			}
			if strings.Contains(strings.ReplaceAll(got.body, "IRMOQ_", ""), "IRMOQ") {
				t.Error("matnda IRMOQ qolgan, nomi IrmoqDev")
			}
		})
	}
}
