// tgpost - telegram/ papkasidagi postni IrmoqDev kanaliga bot orqali yuboradi (GitHub Actions uçun).
//
//	tgpost -date 2026-12-28      şu sanaga belgilangan postlar
//	tgpost -file 001-irmoqdev-nima  bitta post, sanasidan qatʼi nazar
//	tgpost -release v0.59.0      telegram/v0.59.0.md; fayl bölmasa qisqa xabar
//	tgpost -notes v0.68.0 -out dist/notes.md  GitHub relizi matni: tört tilda yangilik va CHANGELOG bölimi
//	tgpost -news                 docs/news/ sahifalarini (tört til) postlardan qayta yiğadi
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
	fresh      = "yangi" // xabar raqami örnida: şu xabar tuzatilmaydi, yangisi yuboriladi
	onlyRus    = "rus"   // kanal: faqat rusça bitta xabar (jamlanma)
	now        = "hozir" // sana örnida: şu qator main'ga push qilinganda yuboriladi (telegram.yml), keyin takrorlanmaydi
)

// post - bitta yangilik tört tilda: cyr (özbek kirill), lat (yangi lotin), ru, en. Kanalga kirill va rusçasi ketadi, GitHub'ga
// törttalasi. 2027-01-01 gaça çiqqan postlarda faqat cyr va lat bor, ular kanalda ham şunday turibdi.
// image - kirill, image2 - ikkinçi xabardagi til (rus, eski postda lotin) interfeysi rasmi. ids - kanaldagi xabarlar raqami: post allaqaçon çiqqan bölsa yangisi
// yuborilmaydi, şu xabarlar tuzatiladi.
type post struct {
	name, date, image, image2 string
	cyr, lat, ru, en          string
	version                   string // reliz posti: rasmga yoziladigan raqam
	ids                       []int
	rusOnly                   bool // kanal: rus - faqat ru matni, bitta xabar
}

// second - kanaldagi ikkinçi til.
func (p post) second() string {
	if p.ru != "" {
		return p.ru
	}
	return p.lat
}

// message - Telegram'ga ketadigan bitta xabar.
type message struct {
	text, image string
	version     string // böş bölmasa rasmga yoziladi (cover)
	silent      bool   // bildirişnomasiz
	id          int    // 0 - yangi xabar, aks holda tuzatiladigan xabar raqami
}

// messages - rasmsiz post bitta xabar. Rasmli post ikkita: kirill matni kirill interfeys rasmi bilan, keyin ikkinçi til
// öz interfeysi rasmi bilan (bildirişnomasiz). Faqat rusça post - bitta xabar.
func (p post) messages() []message {
	out := []message{{text: p.cyr + "\n\n➖➖➖\n\n" + p.second()}}
	if p.image != "" {
		out = []message{{text: p.cyr, image: p.image, version: p.version}, {text: p.second(), image: p.image2, version: p.version, silent: true}}
	}
	if p.rusOnly {
		out = []message{{text: p.ru, image: p.image2, version: p.version}}
	}
	for i := range min(len(out), len(p.ids)) {
		out[i].id = p.ids[i]
	}
	return out
}

func hasCyrillic(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return unicode.Is(unicode.Cyrillic, r) })
}

// uzbekCyr - rus alifbosida yöq harflar: tillar tartibi adaşganini şundan bilamiz.
func uzbekCyr(s string) bool { return strings.ContainsAny(s, "ўқғҳЎҚҒҲ") }

// parsePost - "sana:", "rasm:", "rasm_rus:" va "xabar:" qatorlari, "---", keyin "===" bilan ajratilgan matnlar: özbek kirill,
// yangi lotin, rus, ingliz. "kanal: rus" - bitta, rusça matn. Ikki matnli (kirill, lotin) va "rasm_lotin:" li fayl - 2027-01-01 gaça çiqqan post.
func parsePost(name, src string) (post, error) {
	p := post{name: name}
	head, body, ok := strings.Cut("\n"+strings.ReplaceAll(src, "\r\n", "\n"), "\n---\n")
	if !ok {
		return p, fmt.Errorf("%s: sarlavhadan keyin --- qatori yöq", name)
	}
	texts := strings.Split(body, "\n===\n")
	for i := range texts {
		texts[i] = strings.TrimSpace(texts[i])
	}
	second := "rasm_rus"
	if len(texts) == 2 {
		second = "rasm_lotin"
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
		case second:
			p.image2 = v
		case "xabar":
			for _, x := range strings.Split(v, ",") {
				if strings.TrimSpace(x) == fresh {
					p.ids = append(p.ids, 0)
					continue
				}
				id, err := strconv.Atoi(strings.TrimSpace(x))
				if err != nil || id <= 0 {
					return p, fmt.Errorf("%s: xabar raqami notöğri: %q", name, v)
				}
				p.ids = append(p.ids, id)
			}
		case "kanal":
			if v != onlyRus {
				return p, fmt.Errorf("%s: kanal qatorida faqat %q bölişi mumkin: %q", name, onlyRus, v)
			}
			p.rusOnly = true
		default:
			return p, fmt.Errorf("%s: nomaʼlum qator %q (sana, rasm, %s, xabar, kanal)", name, line, second)
		}
	}
	if p.rusOnly {
		p.ru = texts[0]
		if len(texts) != 1 || p.image != "" || !hasCyrillic(p.ru) || uzbekCyr(p.ru) {
			return p, fmt.Errorf("%s: kanal: rus postida bitta rusça matn va faqat rasm_rus böladi", name)
		}
		return p, p.check()
	}
	if (p.image == "") != (p.image2 == "") {
		return p, fmt.Errorf("%s: rasm (kirill interfeys) va %s birga beriladi", name, second)
	}
	p.cyr = texts[0]
	switch len(texts) {
	case 2:
		p.lat = texts[1]
	case 4:
		p.lat, p.ru, p.en = texts[1], texts[2], texts[3]
		if !hasCyrillic(p.ru) || uzbekCyr(p.ru) || p.en == "" || hasCyrillic(p.en) {
			return p, fmt.Errorf("%s: uçinçi matn rusça, törtinçisi inglizça bölişi kerak", name)
		}
	default:
		return p, fmt.Errorf("%s: %d ta matn bor, === bilan ajratilgan 4 ta kerak: özbek kirill, yangi lotin, rus, ingliz", name, len(texts))
	}
	if !hasCyrillic(p.cyr) || p.lat == "" || hasCyrillic(p.lat) {
		return p, fmt.Errorf("%s: birinçi matn özbek kirill, ikkinçisi yangi lotin bölişi kerak", name)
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
	linkRe = regexp.MustCompile(`\[([^\]\n]+)\]\((https?://[^)\s"]+)\)`)
)

// toHTML - **qalin**, `kod` va [matn](havola) Telegram HTML'iga, qolgani oddiy matn.
func toHTML(s string) string {
	s = linkRe.ReplaceAllString(html.EscapeString(s), `<a href="$2">$1</a>`)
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

// plainRelease - telegram/ da fayli yöq reliz uçun qisqa xabar.
func plainRelease(tag string) post {
	ver, link := strings.TrimPrefix(tag, "v"), repoURL+"/releases/tag/"+tag
	p := post{name: tag,
		cyr: fmt.Sprintf("**IrmoqDev %s чиқди**\n\nЎзгаришлар рўйхати ва юклаб олиш: %s", ver, link),
		lat: fmt.Sprintf("**IrmoqDev %s çiqdi**\n\nÖzgarişlar röyxati va yuklab oliş: %s", ver, link),
		ru:  fmt.Sprintf("**Вышел IrmoqDev %s**\n\nСписок изменений и загрузка: %s", ver, link),
		en:  fmt.Sprintf("**IrmoqDev %s is out**\n\nChange list and download: %s", ver, link)}
	p.addCover()
	return p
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
			p, err = plainRelease(release), nil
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
	notes := flag.String("notes", "", "GitHub relizi matni kerak bölgan teg (-out fayliga)")
	out := flag.String("out", "", "-notes natijasi fayli")
	news := flag.Bool("news", false, "docs/news/ sahifalarini qayta yiğiş")
	root := flag.String("root", ".", "repozitoriy ildizi")
	flag.Parse()
	switch {
	case *news:
		return writeNews(*root)
	case *notes != "":
		text, err := releaseNotes(*root, *notes)
		if err != nil {
			return err
		}
		return os.WriteFile(*out, []byte(text), 0o644)
	}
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
