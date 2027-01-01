package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/version"
)

// GitHub uçun matnlar: reliz sahifasi (releaseNotes) va yangiliklar sahifasi (newsPages). Manba bitta - telegram/ dagi post.

const newsDir = "docs/news"

type lang struct {
	name, file string
	text       func(post) string
	title      string
	intro      string
}

var langs = []lang{
	{"Ўзбекча", "README.md", func(p post) string { return p.cyr }, "IrmoqDev янгиликлари",
		"Ҳар версияда нима ўзгаргани оддий тилда. Юклаб олиш: [Releases](" + repoURL + "/releases). Тўлиқ техник рўйхат (лотин ёзувида): [CHANGELOG.md](../../CHANGELOG.md)."},
	{"Özbekça", "README.uz-Latn.md", func(p post) string { return p.lat }, "IrmoqDev yangiliklari",
		"Har versiyada nima özgargani oddiy tilda. Yuklab oliş: [Releases](" + repoURL + "/releases). Töliq texnik röyxat: [CHANGELOG.md](../../CHANGELOG.md)."},
	{"Русский", "README.ru.md", func(p post) string { return p.ru }, "Новости IrmoqDev",
		"Что изменилось в каждой версии, простым языком. Загрузка: [Releases](" + repoURL + "/releases). Полный технический список (на узбекском): [CHANGELOG.md](../../CHANGELOG.md)."},
	{"English", "README.en.md", func(p post) string { return p.en }, "IrmoqDev news",
		"What changed in each version, in plain language. Download: [Releases](" + repoURL + "/releases). Full technical list (in Uzbek): [CHANGELOG.md](../../CHANGELOG.md)."},
}

var (
	bulletRe = regexp.MustCompile(`(?m)^(🔹|✅) `)
	headRe   = regexp.MustCompile(`^\*\*([^*\n]+)\*\*\n*`)
	sectRe   = regexp.MustCompile(`(?m)^## (\S+)(?: \((\d{4}-\d{2}-\d{2})\))?.*$`)
	oldRusRe = regexp.MustCompile(`\(https://t\.me/irmoqdev/\d+\)$`)
	itemRe   = regexp.MustCompile(`^\s*(- |\* |\d+\. |\||>|#)`)
)

// split - Telegram matnidan GitHub uçun sarlavha va tana: belgili qatorlar röyxat böladi, yuklab oliş havolasi sahifaning
// özida bor, şuning uçun uning qatori olib taşlanadi. Kanaldagi avvalgi xabarga havola qatori ham.
func split(s string) (title, body string) {
	if m := headRe.FindStringSubmatch(s); m != nil {
		title, s = m[1], s[len(m[0]):]
	}
	var out []string
	for _, par := range strings.Split(bulletRe.ReplaceAllString(s, "- "), "\n\n") {
		if strings.HasSuffix(par, repoURL+"/releases") || oldRusRe.MatchString(par) {
			continue
		}
		out = append(out, strings.TrimSpace(par))
	}
	return title, strings.Join(out, "\n\n")
}

// changelog - versiya bölimi va sanasi. Reliz sahifasi har qator oxirini yangi qator qilib körsatadi, şuning uçun kengligi
// böyiça bölingan abzas bitta qatorga yiğiladi; kod bloki tegilmaydi.
func changelog(src, ver string) (date, text string, ok bool) {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	all := sectRe.FindAllStringSubmatchIndex(src, -1)
	for i, m := range all {
		if src[m[2]:m[3]] != ver {
			continue
		}
		end := len(src)
		if i+1 < len(all) {
			end = all[i+1][0]
		}
		if m[4] >= 0 {
			date = src[m[4]:m[5]]
		}
		return date, unwrap(strings.TrimSpace(src[m[1]:end])), true
	}
	return "", "", false
}

func unwrap(s string) string {
	var out []string
	code, join := false, false
	for _, line := range strings.Split(s, "\n") {
		fence := strings.HasPrefix(strings.TrimSpace(line), "```")
		if !code && !fence && join && strings.TrimSpace(line) != "" && !itemRe.MatchString(line) {
			out[len(out)-1] += " " + strings.TrimSpace(line)
			continue
		}
		out = append(out, line)
		if fence {
			code = !code
		}
		join = !code && !fence && strings.TrimSpace(line) != ""
	}
	return strings.Join(out, "\n")
}

// releaseNotes - GitHub relizi matni: tört tilda qisqa yangilik, keyin yig'ilgan holda CHANGELOG bölimi.
func releaseNotes(root, tag string) (string, error) {
	posts, err := pick(filepath.Join(root, "telegram"), "", "", tag)
	if err != nil {
		return "", err
	}
	src, err := os.ReadFile(filepath.Join(root, "CHANGELOG.md"))
	if err != nil {
		return "", err
	}
	_, full, ok := changelog(string(src), strings.TrimPrefix(tag, "v"))
	if !ok {
		return "", fmt.Errorf("CHANGELOG.md da %s bölimi yöq", tag)
	}
	var b strings.Builder
	for _, l := range langs {
		text := l.text(posts[0])
		if text == "" { // eski, ikki tilli post
			continue
		}
		_, body := split(text)
		if body == "" {
			body = text
		}
		fmt.Fprintf(&b, "## %s\n\n%s\n\n", l.name, body)
	}
	fmt.Fprintf(&b, "---\n\n<details>\n<summary><b>CHANGELOG</b> (özbekça, töliq texnik röyxat / полный список / full list)</summary>\n\n%s\n\n</details>\n\n", full)
	fmt.Fprintf(&b, "**new-app.cmd** (Windows, Go va C++ kerak emas / без Go и C++ / no Go or C++): [docs/BUILD_APP.md](%s/blob/%s/docs/BUILD_APP.md)\n", repoURL, tag)
	return b.String(), nil
}

// newsPages - docs/news/ sahifalari: tört tilli postlar, yangisi tepada. Reliz sanasi CHANGELOG'dan, boşqasiniki - postdan.
// Sanasi oxirgi relizdan keyingi post hali kanalga çiqmagan bölişi mumkin, u keyingi reliz bilan qöşiladi: natija faqat
// fayllarga bog'liq, bugungi kunga emas.
func newsPages(root string) (map[string]string, error) {
	posts, err := readAll(filepath.Join(root, "telegram"))
	if err != nil {
		return nil, err
	}
	src, err := os.ReadFile(filepath.Join(root, "CHANGELOG.md"))
	if err != nil {
		return nil, err
	}
	last := ""
	for i, p := range posts {
		if !releaseRe.MatchString(p.name) {
			continue
		}
		date, _, ok := changelog(string(src), strings.TrimPrefix(p.name, "v"))
		if !ok || date == "" {
			return nil, fmt.Errorf("CHANGELOG.md da %s bölimi yoki sanasi yöq", p.name)
		}
		posts[i].date, last = date, max(last, date)
	}
	posts = slices.DeleteFunc(posts, func(p post) bool {
		_, err := time.Parse(time.DateOnly, p.date)
		return p.ru == "" || p.rusOnly || err != nil || p.date > last
	})
	slices.SortStableFunc(posts, func(a, b post) int {
		if c := strings.Compare(b.date, a.date); c != 0 || !releaseRe.MatchString(a.name) || !releaseRe.MatchString(b.name) {
			return c
		}
		return version.Compare(strings.TrimPrefix(b.name, "v"), strings.TrimPrefix(a.name, "v"))
	})
	out := map[string]string{}
	for i, l := range langs {
		var nav []string
		for j, o := range langs {
			if i == j {
				nav = append(nav, "<kbd><b>"+o.name+"</b></kbd>")
			} else {
				nav = append(nav, `<kbd><a href="`+o.file+`">`+o.name+"</a></kbd>")
			}
		}
		var b strings.Builder
		fmt.Fprintf(&b, "<!-- Qölda tahrirlanmaydi: telegram/vX.Y.Z.md, keyin go run ./tools/tgpost -news -->\n\n# %s\n\n<p align=\"center\">\n%s\n</p>\n\n%s\n", l.title, strings.Join(nav, "\n"), l.intro)
		for _, p := range posts {
			title, body := split(l.text(p))
			if releaseRe.MatchString(p.name) {
				title = strings.TrimPrefix(p.name, "v")
			}
			fmt.Fprintf(&b, "\n## %s (%s)\n\n%s\n", title, p.date, body)
		}
		out[l.file] = b.String()
	}
	return out, nil
}

func writeNews(root string) error {
	pages, err := newsPages(root)
	if err != nil {
		return err
	}
	dir := filepath.Join(root, filepath.FromSlash(newsDir))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for name, text := range pages {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			return err
		}
	}
	return nil
}
