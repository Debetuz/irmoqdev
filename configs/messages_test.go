package configs

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"gopkg.in/yaml.v3"

	"github.com/Debetuz/irmoqdev/version"
)

// Xabarlar jadvali: nom := t("ru", "uz-Cyrl", "uz-Latn", "en") yoki nom: t(...).
var (
	messageRow  = regexp.MustCompile(`(?m)^\s*(\w+)(?: :=|:) t\((.*)\),?$`)
	tengoString = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)
	messageUse  = regexp.MustCompile(`(?:import\("(?:kassa_)?msg"\)|\bmsg)\.(\w+)\(`)
	argRef      = regexp.MustCompile(`\{(\d)\}`)
	quotedName  = regexp.MustCompile(`"([^"{}]+)"`)
	latinWord   = regexp.MustCompile(`[A-Za-z]+`)
)

// Har xabar 4 tilda, {n} örinlari va yozuvi töğri, tilga olingan bölim, hujjat va konstanta nomlari ekrandagidek; har
// çaqiruvdagi argumentlar soni matndagiga teng, işlatilmagan xabar yöq.
func TestMessages_EveryLanguage(t *testing.T) {
	names := map[string]map[string]bool{} // til -> ekrandagi nomlar
	for _, l := range langs {
		names[l] = map[string]bool{}
	}
	for _, dir := range []string{"savdo", "../packages/kassa"} {
		eachFile(t, dir, ".yaml", func(path, src string) {
			var n yaml.Node
			if err := yaml.Unmarshal([]byte(src), &n); err != nil {
				t.Fatalf("%s: %v", path, err)
			}
			collectNames(&n, names)
		})
	}
	for dir, module := range map[string]string{"savdo": "savdo/modules/msg.tengo", "../packages/kassa": "../packages/kassa/modules/kassa_msg.tengo"} {
		raw, err := os.ReadFile(module)
		if err != nil {
			t.Fatal(err)
		}
		src := strings.ReplaceAll(string(raw), "\r\n", "\n")
		args := map[string]int{} // xabar -> argumentlar soni
		for _, m := range messageRow.FindAllStringSubmatch(src, -1) {
			args[m[1]] = checkMessage(t, module+": "+m[1], m[2], names)
		}
		if want := strings.Count(src, " t("); len(args) == 0 || len(args) != want {
			t.Errorf("%s: %d ta xabar öqildi, faylda %d ta", module, len(args), want)
		}
		used := map[string]bool{}
		for _, ext := range []string{".yaml", ".tengo"} {
			eachFile(t, dir, ext, func(path, src string) {
				if strings.Contains(path, "/tests/") {
					return
				}
				for _, m := range messageUse.FindAllStringSubmatchIndex(src, -1) {
					name := src[m[2]:m[3]]
					used[name] = true
					want, ok := args[name]
					switch got := countArgs(src[m[1]:]); {
					case ok && got != want:
						t.Errorf("%s: %s ga %d ta argument berilgan, matnda %d ta", path, name, got, want)
					case !ok && !strings.Contains(src+string(raw), name+": "+name+","): // short, no_regime - funksiya
						t.Errorf("%s: %s xabari yöq", path, name)
					}
				}
			})
		}
		for name := range args {
			if !used[name] && strings.Count(src, name) == 1 {
				t.Errorf("%s: %s işlatilmagan", module, name)
			}
		}
	}
}

// checkMessage - bitta xabarning 4 matni; qaytadi: argumentlar soni.
func checkMessage(t *testing.T, what, row string, names map[string]map[string]bool) int {
	t.Helper()
	texts := tengoString.FindAllString(row, -1)
	if len(texts) != len(langs) {
		t.Errorf("%s: %d ta matn, %d ta til kerak", what, len(texts), len(langs))
		return 0
	}
	first := ""
	n := 0
	for i, l := range langs {
		s, err := strconv.Unquote(texts[i])
		if err != nil || strings.TrimSpace(s) == "" {
			t.Errorf("%s (%s): matn böş yoki notöğri: %v", what, l, err)
			continue
		}
		var refs []string
		for _, m := range argRef.FindAllStringSubmatch(s, -1) {
			refs = append(refs, m[1])
			k, _ := strconv.Atoi(m[1])
			n = max(n, k)
		}
		slices.Sort(refs)
		if all := strings.Join(refs, " "); i == 0 {
			first = all
		} else if all != first {
			t.Errorf("%s (%s): örinlar {%s}, rusçada {%s}", what, l, all, first)
		}
		plain := argRef.ReplaceAllString(s, "")
		cyr := strings.IndexFunc(plain, func(r rune) bool { return unicode.Is(unicode.Cyrillic, r) }) >= 0
		switch l {
		case "uz-Latn":
			if bad := oldLatin.FindString(plain); bad != "" {
				t.Errorf("%s: eski lotin yozuvi (%q): %s", what, bad, s)
			}
			fallthrough
		case "en":
			if cyr {
				t.Errorf("%s (%s): kirill harfi bor: %s", what, l, s)
			}
		default:
			for _, w := range latinWord.FindAllString(plain, -1) {
				if w != "MXIK" && w != "x" {
					t.Errorf("%s (%s): lotin harfi bor (%s): %s", what, l, w, s)
				}
			}
			if l == "ru" && strings.ContainsAny(strings.ToLower(plain), "ўқғҳ") {
				t.Errorf("%s: rusça matnda özbekça harf: %s", what, s)
			}
		}
		if strings.ContainsAny(plain, "\u2013\u2014") {
			t.Errorf("%s (%s): uzun tire: %s", what, l, s)
		}
		for _, m := range quotedName.FindAllStringSubmatch(s, -1) {
			if !names[l][m[1]] {
				t.Errorf("%s (%s): ekranda %q degan nom yöq", what, l, m[1])
			}
		}
	}
	return n
}

// collectNames - synonyms jadvallaridagi nomlar.
func collectNames(n *yaml.Node, names map[string]map[string]bool) {
	if n.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(n.Content); i += 2 {
			if set := names[n.Content[i].Value]; set != nil && n.Content[i+1].Kind == yaml.ScalarNode {
				set[n.Content[i+1].Value] = true
			}
		}
	}
	for _, c := range n.Content {
		collectNames(c, names)
	}
}

// countArgs - oçilgan qavsdan keyingi argumentlar soni (iç-iç qavs va satrlar hisobga olinadi).
func countArgs(s string) int {
	s = tengoString.ReplaceAllString(s, "_")
	n, depth, filled := 1, 0, false
	for _, r := range s {
		switch {
		case strings.ContainsRune("([{", r):
			depth++
		case strings.ContainsRune(")]}", r):
			if depth == 0 {
				if !filled {
					return 0
				}
				return n
			}
			depth--
		case r == ',' && depth == 0:
			n++
		}
		filled = filled || !unicode.IsSpace(r)
	}
	return n
}

func eachFile(t *testing.T, dir, ext string, f func(path, src string)) {
	t.Helper()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ext {
			return err
		}
		raw, err := os.ReadFile(path)
		if err == nil {
			f(filepath.ToSlash(path), string(raw))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Köp tilli xabar IRMOQ 0.71 da paydo böldi: eski platformada bunday reject "msg matn bölişi kerak" degan xato beradi. 0.71
// çiqmaguncha min_platform ni köpariş mumkin emas (sxema yuklanmaydi), çiqqaç - şart: şu test reliz qadamida eslatadi.
func TestMessages_MinPlatformAtRelease(t *testing.T) {
	if version.Compare(version.Version, "0.71.0") < 0 {
		t.Skip("0.71 hali çiqmagan")
	}
	for _, path := range []string{"savdo/app.yaml", "../packages/kassa/package.yaml"} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var m struct {
			MinPlatform string `yaml:"min_platform"`
		}
		if err := yaml.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		if version.Compare(m.MinPlatform, "0.71") < 0 {
			t.Errorf("%s: min_platform %q, xabarlar jadvali uçun 0.71 kerak", path, m.MinPlatform)
		}
	}
}
