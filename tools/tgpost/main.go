// tgpost - telegram/ papkasidagi postni IrmoqDev kanaliga bot orqali yuboradi (GitHub Actions uçun).
//
//	tgpost -date 2026-12-28      şu sanaga belgilangan postlar
//	tgpost -file 001-irmoqdev-nima  bitta post, sanasidan qatʼi nazar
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
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
)

const (
	maxText    = 4096 // Telegram çegaralari (UTF-16 birligida)
	maxCaption = 1024
	repoURL    = "https://github.com/Debetuz/irmoqdev"
	manual     = "qölda" // sana örnida: jadval böyiça yuborilmaydi, faqat -file bilan
	now        = "hozir" // sana örnida: şu qator main'ga push qilinganda yuboriladi (telegram.yml), keyin takrorlanmaydi
)

// post - bitta post ikki yozuvda: cyr (özbek kirill) va lat (yangi lotin).
// image, imageLat - şu yozuvdagi interfeys rasmi. ids - kanaldagi xabarlar raqami: post allaqaçon çiqqan bölsa yangisi
// yuborilmaydi, şu xabarlar tuzatiladi.
type post struct {
	name, date, image, imageLat, cyr, lat string
	version                               string // reliz posti: rasmga yoziladigan raqam
	ids                                   []int
}

// message - Telegram'ga ketadigan bitta xabar.
type message struct {
	text, image string
	version     string // böş bölmasa rasmga yoziladi (cover)
	silent      bool   // bildirişnomasiz
	id          int    // 0 - yangi xabar, aks holda tuzatiladigan xabar raqami
}

// messages - rasmsiz post bitta xabar. Rasmli post ikkita: kirill matni kirill interfeys rasmi bilan, keyin lotin matni
// lotin interfeys rasmi bilan (bildirişnomasiz).
func (p post) messages() []message {
	out := []message{{text: p.cyr + "\n\n➖➖➖\n\n" + p.lat}}
	if p.image != "" {
		out = []message{{text: p.cyr, image: p.image, version: p.version}, {text: p.lat, image: p.imageLat, version: p.version, silent: true}}
	}
	for i := range min(len(out), len(p.ids)) {
		out[i].id = p.ids[i]
	}
	return out
}

func hasCyrillic(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return unicode.Is(unicode.Cyrillic, r) })
}

// parsePost - "sana:", "rasm:", "rasm_lotin:" va "xabar:" qatorlari, "---", kirill matn, "===", yangi lotin matn. Ikkala yozuv ham şart.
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
			if v == manual || v == now {
				p.date = v
				continue
			}
			if _, err := time.Parse(time.DateOnly, v); err != nil {
				return p, fmt.Errorf("%s: sana YYYY-MM-DD emas: %q", name, v)
			}
			p.date = v
		case "rasm":
			p.image = v
		case "rasm_lotin":
			p.imageLat = v
		case "xabar":
			for _, x := range strings.Split(v, ",") {
				id, err := strconv.Atoi(strings.TrimSpace(x))
				if err != nil || id <= 0 {
					return p, fmt.Errorf("%s: xabar raqami notöğri: %q", name, v)
				}
				p.ids = append(p.ids, id)
			}
		default:
			return p, fmt.Errorf("%s: nomaʼlum qator %q (sana, rasm, rasm_lotin, xabar)", name, line)
		}
	}
	if (p.image == "") != (p.imageLat == "") {
		return p, fmt.Errorf("%s: rasm (kirill interfeys) va rasm_lotin (lotin interfeys) birga beriladi", name)
	}
	cyr, lat, _ := strings.Cut(body, "\n===\n")
	p.cyr, p.lat = strings.TrimSpace(cyr), strings.TrimSpace(lat)
	if !hasCyrillic(p.cyr) || p.lat == "" || hasCyrillic(p.lat) {
		return p, fmt.Errorf("%s: avval kirill, === qatoridan keyin yangi lotin matn kerak", name)
	}
	p.addCover()
	return p, p.check()
}

// check - xabarlar soni va uzunligi Telegram çegarasida.
func (p post) check() error {
	if n := len(p.messages()); len(p.ids) > 0 && len(p.ids) != n {
		return fmt.Errorf("%s: xabar qatorida %d ta raqam kerak", p.name, n)
	}
	for _, m := range p.messages() {
		limit := maxText
		if m.image != "" {
			limit = maxCaption
		}
		if n := len(utf16.Encode([]rune(m.text))); n > limit {
			return fmt.Errorf("%s: xabar uzunligi %d, ruxsat %d", p.name, n, limit)
		}
	}
	return nil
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
	for i, m := range p.messages() {
		if err := s.sendMessage(m); err != nil {
			return fmt.Errorf("%s, %d-xabar: %w", p.name, i+1, err)
		}
	}
	return nil
}

// sendMessage - yangi xabar yuboradi yoki (id berilgan bölsa) kanaldagi xabarni tuzatadi.
func (s sender) sendMessage(p message) error {
	method, fields := "sendMessage", map[string]string{"text": toHTML(p.text), "parse_mode": "HTML"}
	switch {
	case p.image != "" && p.id != 0: // matnli xabarga ham rasm qöşadi
		media, err := json.Marshal(map[string]string{"type": "photo", "media": "attach://photo", "caption": toHTML(p.text), "parse_mode": "HTML"})
		if err != nil {
			return err
		}
		method, fields = "editMessageMedia", map[string]string{"media": string(media)}
	case p.image != "":
		method, fields = "sendPhoto", map[string]string{"caption": toHTML(p.text), "parse_mode": "HTML"}
	case p.id != 0:
		method = "editMessageText"
	}
	fields["chat_id"] = s.channel
	if p.id != 0 {
		fields["message_id"] = strconv.Itoa(p.id)
	} else {
		fields["disable_notification"] = strconv.FormatBool(p.silent)
	}
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	if p.image != "" {
		var b []byte
		var err error
		name := filepath.Base(p.image)
		if p.version != "" {
			b, err = cover(s.root, p.image, p.version)
			name = strings.TrimSuffix(name, filepath.Ext(name)) + ".png"
		} else {
			b, err = os.ReadFile(filepath.Join(s.root, filepath.FromSlash(p.image)))
		}
		if err != nil {
			return err
		}
		f, err := w.CreateFormFile("photo", name)
		if err != nil {
			return err
		}
		if _, err := f.Write(b); err != nil {
			return err
		}
	}
	for k, v := range fields {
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
		return err
	}
	defer resp.Body.Close()
	var r struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if json.Unmarshal(b, &r) != nil || !r.OK {
		if p.id != 0 && strings.Contains(r.Description, "message is not modified") {
			return nil // xabar allaqaçon şu holatda
		}
		return fmt.Errorf("Telegram rad etdi (%d): %s", resp.StatusCode, r.Description)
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
			ver, link := strings.TrimPrefix(release, "v"), repoURL+"/releases/tag/"+release
			p, err = post{name: release,
				cyr: fmt.Sprintf("**IrmoqDev %s чиқди**\n\nЎзгаришлар рўйхати ва юклаб олиш: %s", ver, link),
				lat: fmt.Sprintf("**IrmoqDev %s çiqdi**\n\nÖzgarişlar röyxati va yuklab oliş: %s", ver, link)}, nil
			p.addCover()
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
			fmt.Printf("%sTELEGRAM_BOT_TOKEN yöq, yuborilmadi: %s\n", annotate("warning"), p.name)
			continue
		}
		if err := s.send(p); err != nil {
			return err
		}
		fmt.Printf("yuborildi: %s -> %s\n", p.name, s.channel)
	}
	return nil
}

// annotate - GitHub Actions'da xabar iş sahifasining özida körinadi (jurnalni oçmasdan).
func annotate(level string) string {
	if os.Getenv("GITHUB_ACTIONS") == "true" {
		return "::" + level + "::"
	}
	return ""
}

func main() {
	if err := run(); err != nil {
		fmt.Printf("%stgpost: %v\n", annotate("error"), err)
		os.Exit(1)
	}
}
