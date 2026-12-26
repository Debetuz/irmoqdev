// tgpost - telegram/ papkasidagi postni IRMOQ kanaliga bot orqali yuboradi (GitHub Actions uçun).
//
//	tgpost -date 2026-12-28      şu sanaga belgilangan postlar
//	tgpost -file 001-tanishuv    bitta post, sanasidan qatʼi nazar
//	tgpost -release v0.59.0      telegram/v0.59.0.md; fayl bölmasa qisqa xabar
//
// Kalit faqat muhitdan: TELEGRAM_BOT_TOKEN; bölmasa heç narsa yuborilmaydi. Kanal: TELEGRAM_CHANNEL (@irmoqdev).
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf16"
)

const (
	maxText    = 4096 // Telegram çegaralari (UTF-16 birligida)
	maxCaption = 1024
	repoURL    = "https://github.com/Debetuz/irmoqdev"
)

type post struct{ name, date, image, text string }

// parsePost - "sana:" va "rasm:" qatorlari, "---", keyin matn.
func parsePost(name, src string) (post, error) {
	p := post{name: name}
	head, body, ok := strings.Cut("\n"+strings.ReplaceAll(src, "\r\n", "\n"), "\n---\n")
	if !ok {
		return p, fmt.Errorf("%s: sarlavhadan keyin --- qatori yöq", name)
	}
	for _, line := range strings.Split(strings.TrimSpace(head), "\n") {
		if line == "" { // sarlavhasiz post (reliz)
			continue
		}
		k, v, _ := strings.Cut(line, ":")
		switch v = strings.TrimSpace(v); k {
		case "sana":
			if _, err := time.Parse(time.DateOnly, v); err != nil {
				return p, fmt.Errorf("%s: sana YYYY-MM-DD emas: %q", name, v)
			}
			p.date = v
		case "rasm":
			p.image = v
		default:
			return p, fmt.Errorf("%s: nomaʼlum qator %q (sana, rasm)", name, line)
		}
	}
	p.text = strings.TrimSpace(body)
	limit := maxText
	if p.image != "" {
		limit = maxCaption
	}
	if n := len(utf16.Encode([]rune(p.text))); n == 0 || n > limit {
		return p, fmt.Errorf("%s: matn uzunligi %d, ruxsat 1-%d", name, n, limit)
	}
	return p, nil
}

func readPost(dir, name string) (post, error) {
	name = strings.TrimSuffix(name, ".md")
	if name != filepath.Base(name) {
		return post{}, fmt.Errorf("post nomi papkasiz beriladi: %q", name)
	}
	b, err := os.ReadFile(filepath.Join(dir, name+".md"))
	if err != nil {
		return post{}, err
	}
	return parsePost(name, string(b))
}

// readAll - papkadagi hamma post (README.md dan taşqari), nom tartibida.
func readAll(dir string) ([]post, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.md"))
	if err != nil {
		return nil, err
	}
	var out []post
	for _, f := range files {
		if filepath.Base(f) == "README.md" {
			continue
		}
		p, err := readPost(dir, filepath.Base(f))
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

var (
	boldRe = regexp.MustCompile(`\*\*([^*\n]+)\*\*`)
	codeRe = regexp.MustCompile("`([^`\n]+)`")
)

// toHTML - **qalin** va `kod` Telegram HTML'iga, qolgani oddiy matn.
func toHTML(s string) string {
	s = html.EscapeString(s)
	return codeRe.ReplaceAllString(boldRe.ReplaceAllString(s, "<b>$1</b>"), "<code>$1</code>")
}

type sender struct{ base, token, channel, root string }

func (s sender) send(p post) error {
	method, textKey := "sendMessage", "text"
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	if p.image != "" {
		method, textKey = "sendPhoto", "caption"
		b, err := os.ReadFile(filepath.Join(s.root, filepath.FromSlash(p.image)))
		if err != nil {
			return err
		}
		f, err := w.CreateFormFile("photo", filepath.Base(p.image))
		if err != nil {
			return err
		}
		if _, err := f.Write(b); err != nil {
			return err
		}
	}
	for k, v := range map[string]string{"chat_id": s.channel, textKey: toHTML(p.text), "parse_mode": "HTML"} {
		if err := w.WriteField(k, v); err != nil {
			return err
		}
	}
	if err := w.Close(); err != nil {
		return err
	}
	c := &http.Client{Timeout: time.Minute}
	resp, err := c.Post(s.base+"/bot"+s.token+"/"+method, w.FormDataContentType(), &body)
	if err != nil { // *url.Error matnida manzil, demak kalit ham bor - faqat sababi olinadi
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("%s: %w", p.name, err)
	}
	defer resp.Body.Close()
	var r struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("%s: %w", p.name, err)
	}
	if json.Unmarshal(b, &r) != nil || !r.OK {
		return fmt.Errorf("%s: Telegram rad etdi (%d): %s", p.name, resp.StatusCode, r.Description)
	}
	return nil
}

// pick - buyruqqa mos postlar.
func pick(dir, date, file, release string) ([]post, error) {
	switch {
	case file != "":
		p, err := readPost(dir, file)
		return []post{p}, err
	case release != "":
		p, err := readPost(dir, release)
		if errors.Is(err, os.ErrNotExist) {
			p, err = post{name: release, text: fmt.Sprintf("**IRMOQ %s чиқди**\n\nЎзгаришлар рўйхати ва юклаб олиш: %s/releases/tag/%s",
				strings.TrimPrefix(release, "v"), repoURL, release)}, nil
		}
		return []post{p}, err
	case date != "":
		all, err := readAll(dir)
		var out []post
		for _, p := range all {
			if p.date == date {
				out = append(out, p)
			}
		}
		return out, err
	}
	return nil, errors.New("-date, -file yoki -release kerak")
}

func run() error {
	date := flag.String("date", "", "şu sanaga belgilangan postlar (YYYY-MM-DD)")
	file := flag.String("file", "", "bitta post nomi")
	release := flag.String("release", "", "reliz tegi (v0.59.0)")
	root := flag.String("root", ".", "repozitoriy ildizi")
	flag.Parse()
	posts, err := pick(filepath.Join(*root, "telegram"), *date, *file, *release)
	if err != nil {
		return err
	}
	s := sender{base: "https://api.telegram.org", token: os.Getenv("TELEGRAM_BOT_TOKEN"), channel: os.Getenv("TELEGRAM_CHANNEL"), root: *root}
	if s.channel == "" {
		s.channel = "@irmoqdev"
	}
	if len(posts) == 0 {
		fmt.Println("yuboriladigan post yöq")
	}
	for _, p := range posts {
		if s.token == "" {
			fmt.Printf("TELEGRAM_BOT_TOKEN yöq, yuborilmadi: %s\n", p.name)
			continue
		}
		if err := s.send(p); err != nil {
			return err
		}
		fmt.Printf("yuborildi: %s -> %s\n", p.name, s.channel)
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "tgpost:", err)
		os.Exit(1)
	}
}
