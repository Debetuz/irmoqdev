package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// twoLang - tört tillik qoidadan (2027-01-01) oldin kanalga çiqqan postlar.
var twoLang = []string{"001-irmoqdev-nima", "002-qanday-yasaladi", "003-ilk-dastur"}

// Repozitoriydagi har post yaroqli: sarlavhasi, uzunligi, rasmi. Reliz posti sanasiz (uni reliz yuboradi).
func TestRepoPosts(t *testing.T) {
	root := filepath.Join("..", "..")
	posts, err := readAll(filepath.Join(root, "telegram"))
	if err != nil {
		t.Fatal(err)
	}
	if len(posts) == 0 {
		t.Fatal("post topilmadi")
	}
	for _, p := range posts {
		if rel := strings.HasPrefix(p.name, "v"); rel == (p.date != "") {
			t.Errorf("%s: sana = %q (reliz postida sana bölmaydi, boşqasida şart)", p.name, p.date)
		}
		if p.ru == "" && !slices.Contains(twoLang, p.name) {
			t.Errorf("%s: matn tört tilda kerak (özbek kirill, yangi lotin, rus, ingliz)", p.name)
		}
		if all := p.cyr + p.lat + p.ru + p.en; strings.ContainsAny(all, "\u2013\u2014") || strings.ContainsAny(p.ru, "ёЁ") {
			t.Errorf("%s: uzun tire yoki rusça matnda \"ё\" bor", p.name)
		}
		if strings.Contains(p.cyr+p.lat+p.ru+p.en, "IRMOQ") {
			t.Errorf("%s: platforma nomi postda IrmoqDev deb yoziladi", p.name)
		}
		if s := strings.ToLower(p.cyr + p.lat); strings.Contains(s, "ярат") || strings.Contains(s, "yarat") {
			t.Errorf("%s: \"yaratiş\" örniga yasaş, tuziş, yiğiş yoki tayyorlaş yoziladi", p.name)
		}
		for _, m := range p.messages() {
			if m.image == "" {
				continue
			}
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(m.image))); err != nil {
				t.Errorf("%s: %v", p.name, err)
			}
		}
	}
}

func TestToHTML(t *testing.T) {
	if got, want := toHTML("**А & Б** `x<y` [ўқиш](https://a.b/c_d.md?x=1&y=2)"), `<b>А &amp; Б</b> <code>x&lt;y</code> <a href="https://a.b/c_d.md?x=1&amp;y=2">ўқиш</a>`; got != want {
		t.Errorf("%s\nkutilgan %s", got, want)
	}
}

func TestPick(t *testing.T) {
	dir := t.TempDir()
	for n, s := range map[string]string{"a": "sana: 2026-12-28\n---\nбир\n===\nbir", "b": "sana: 2026-12-29\n---\nикки\n===\nikki", "c": "sana: qölda\n---\nуч\n===\nuç", "README": "yöriqnoma"} {
		if err := os.WriteFile(filepath.Join(dir, n+".md"), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := pick(dir, "2026-12-28", "", "")
	if err != nil || len(got) != 1 || got[0].lat != "bir" || got[0].cyr != "бир" {
		t.Errorf("sana böyiça = %+v, %v", got, err)
	}
	if got, err = pick(dir, "2026-12-30", "", ""); err != nil || len(got) != 0 {
		t.Errorf("böş kun = %+v, %v", got, err)
	}
	if got, err = pick(dir, "", "c", ""); err != nil || got[0].lat != "uç" {
		t.Errorf("qölda = %+v, %v", got, err)
	}
	if got, err = pick(dir, "", "", "v9.9.9"); err != nil || !strings.Contains(got[0].cyr, "/releases/tag/v9.9.9") || hasCyrillic(got[0].lat) {
		t.Errorf("faylsiz reliz = %+v, %v", got, err)
	}
	if _, err = pick(dir, "", "../a", ""); err == nil {
		t.Error("papkadan taşqaridagi fayl rad etilişi kerak")
	}
}

func TestParsePost_Errors(t *testing.T) {
	for name, s := range map[string]string{
		"ajratgiç yöq": "sana: 2026-12-28\nmatn", "sana": "sana: 28.12.2026\n---\nа\n===\na", "nomaʼlum": "vaqt: 10\n---\nа\n===\na",
		"böş": "sana: 2026-12-28\n---\n", "rasm izohi uzun": "rasm: a.png\nrasm_lotin: b.png\n---\n" + strings.Repeat("ў", maxCaption+1) + "\n===\na",
		"lotini yöq": "sana: 2026-12-28\n---\nматн", "tartib teskari": "sana: 2026-12-28\n---\nmatn\n===\nматн",
		"lotin rasmi yöq": "rasm: a.png\n---\nа\n===\na", "xabar raqami": "xabar: ikki\n---\nа\n===\na",
		"uç til": "---\nа\n===\na\n===\nб", "rusça örnida özbekça": "---\nа\n===\na\n===\nқ\n===\nb", "inglizçasi kirillda": "---\nа\n===\na\n===\nб\n===\nб",
		"rus örniga lotin rasmi": "rasm: a.png\nrasm_lotin: b.png\n---\nа\n===\na\n===\nб\n===\nb",
		"kanal nomaʼlum":         "kanal: lotin\n---\nб", "faqat rusçaga ikki matn": "kanal: rus\n---\nб\n===\nb", "faqat rusça örnida özbekça": "kanal: rus\n---\nқ",
		"faqat rusçaga kirill rasmi": "kanal: rus\nrasm: a.png\nrasm_rus: b.png\n---\nб",
		"xabar soni":                 "rasm: a.png\nrasm_lotin: b.png\nxabar: 2\n---\nа\n===\na",
	} {
		if _, err := parsePost("x", s); err == nil {
			t.Errorf("%s: xato kutilgan edi", name)
		}
	}
}

// Kanalda: faqat rusça jamlanma bitta xabar, "yangi" belgili xabar tuzatilmay qaytadan yuboriladi.
func TestParsePost_RusOnlyAndFresh(t *testing.T) {
	p, err := parsePost("008-x", "sana: hozir\nkanal: rus\nrasm_rus: b.png\nxabar: 46\n---\nтекст")
	if m := p.messages(); err != nil || len(m) != 1 || m[0] != (message{text: "текст", image: "b.png", id: 46}) {
		t.Errorf("faqat rusça = %+v, %v", m, err)
	}
	p, err = parsePost("v0.68.0", "xabar: 45, yangi\n---\nа\n===\na\n===\nб\n===\nb")
	if m := p.messages(); err != nil || len(m) != 2 || m[0].id != 45 || m[1].id != 0 || m[1].text != "б" {
		t.Errorf("yangi = %+v, %v", m, err)
	}
}

func TestSend(t *testing.T) {
	var path, text, photo string
	var silent, sent []string
	reply, code := `{"ok":true}`, 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, text, photo = r.URL.Path, r.FormValue("text")+r.FormValue("caption"), ""
		if f, h, err := r.FormFile("photo"); err == nil {
			_ = f.Close()
			photo = h.Filename
		}
		silent = append(silent, r.FormValue("disable_notification"))
		sent = append(sent, r.FormValue("message_id")+" "+photo+" "+r.FormValue("media"))
		if r.FormValue("chat_id") != "@kanal" || r.FormValue("parse_mode")+r.FormValue("media") == "" {
			t.Errorf("maydonlar: %v", r.Form)
		}
		w.WriteHeader(code)
		_, _ = w.Write([]byte(reply))
	}))
	defer srv.Close()
	root := t.TempDir()
	for _, n := range []string{"a.png", "b.png"} {
		if err := os.WriteFile(filepath.Join(root, n), []byte("rasm"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s := sender{base: srv.URL, token: "SIR", channel: "@kanal", root: root}
	if err := s.send(post{name: "x", cyr: "**А & Б**", lat: "`new-app.cmd <Nom>`"}); err != nil {
		t.Fatal(err)
	}
	if path != "/botSIR/sendMessage" || text != "<b>А &amp; Б</b>\n\n➖➖➖\n\n<code>new-app.cmd &lt;Nom&gt;</code>" {
		t.Errorf("%s %q", path, text)
	}
	if err := s.sendMessage(message{text: "salom", image: "a.png"}); err != nil {
		t.Fatal(err)
	}
	if path != "/botSIR/sendPhoto" || text != "salom" || photo != "a.png" {
		t.Errorf("%s %q %q", path, text, photo)
	}
	silent = nil
	if err := s.send(post{name: "x", cyr: "салом", lat: "salom", image: "a.png", image2: "b.png"}); err != nil {
		t.Fatal(err)
	}
	if strings.Join(silent, ",") != "false,true" || path != "/botSIR/sendPhoto" || text != "salom" || photo != "b.png" {
		t.Errorf("rasmli post: %v %s %q %q", silent, path, text, photo)
	}
	// Çiqqan post: yangi xabar emas, kanaldagi 2- va 3-xabar tuzatiladi.
	sent = nil
	if err := s.send(post{name: "x", cyr: "**салом**", lat: "salom", image: "a.png", image2: "b.png", ids: []int{2, 3}}); err != nil {
		t.Fatal(err)
	}
	want := `2 a.png {"caption":"\u003cb\u003eсалом\u003c/b\u003e","media":"attach://photo","parse_mode":"HTML","type":"photo"}|` +
		`3 b.png {"caption":"salom","media":"attach://photo","parse_mode":"HTML","type":"photo"}`
	if got := strings.Join(sent, "|"); got != want || path != "/botSIR/editMessageMedia" {
		t.Errorf("tuzatiş: %s\n%s", path, got)
	}
	if err := s.send(post{name: "x", cyr: "а", lat: "a", ids: []int{7}}); err != nil || path != "/botSIR/editMessageText" {
		t.Errorf("matnni tuzatiş: %v %s", err, path)
	}
	reply, code = `{"ok":false,"description":"Bad Request: message is not modified"}`, 400
	if err := s.send(post{name: "x", cyr: "а", lat: "a", ids: []int{7}}); err != nil {
		t.Errorf("özgarmagan xabar xato emas: %v", err)
	}
	reply, code = `{"ok":false,"description":"chat not found"}`, 400
	if err := s.send(post{name: "x", cyr: "а", lat: "a"}); err == nil || !strings.Contains(err.Error(), "chat not found") {
		t.Errorf("rad = %v", err)
	}
	srv.Close() // tarmoq xatosi matnida kalit bölmasin
	if err := s.send(post{name: "x", cyr: "а", lat: "a"}); err == nil || strings.Contains(err.Error(), "SIR") {
		t.Errorf("tarmoq xatosi = %v", err)
	}
}
