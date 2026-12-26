package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
		if p.image != "" {
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(p.image))); err != nil {
				t.Errorf("%s: %v", p.name, err)
			}
		}
	}
}

func TestPick(t *testing.T) {
	dir := t.TempDir()
	for n, s := range map[string]string{"a": "sana: 2026-12-28\n---\nbir", "b": "sana: 2026-12-29\n---\nikki", "README": "yöriqnoma"} {
		if err := os.WriteFile(filepath.Join(dir, n+".md"), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := pick(dir, "2026-12-28", "", "")
	if err != nil || len(got) != 1 || got[0].text != "bir" {
		t.Errorf("sana böyiça = %+v, %v", got, err)
	}
	if got, err = pick(dir, "2026-12-30", "", ""); err != nil || len(got) != 0 {
		t.Errorf("böş kun = %+v, %v", got, err)
	}
	if got, err = pick(dir, "", "", "v9.9.9"); err != nil || !strings.Contains(got[0].text, "/releases/tag/v9.9.9") {
		t.Errorf("faylsiz reliz = %+v, %v", got, err)
	}
	if _, err = pick(dir, "", "../a", ""); err == nil {
		t.Error("papkadan taşqaridagi fayl rad etilişi kerak")
	}
}

func TestParsePost_Errors(t *testing.T) {
	for name, s := range map[string]string{
		"ajratgiç yöq": "sana: 2026-12-28\nmatn", "sana": "sana: 28.12.2026\n---\nx", "nomaʼlum": "vaqt: 10\n---\nx",
		"böş": "sana: 2026-12-28\n---\n", "rasm izohi uzun": "rasm: a.png\n---\n" + strings.Repeat("ў", maxCaption+1),
	} {
		if _, err := parsePost("x", s); err == nil {
			t.Errorf("%s: xato kutilgan edi", name)
		}
	}
}

func TestSend(t *testing.T) {
	var path, text, photo string
	reply, code := `{"ok":true}`, 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, text, photo = r.URL.Path, r.FormValue("text")+r.FormValue("caption"), ""
		if f, h, err := r.FormFile("photo"); err == nil {
			_ = f.Close()
			photo = h.Filename
		}
		if r.FormValue("chat_id") != "@kanal" || r.FormValue("parse_mode") != "HTML" {
			t.Errorf("maydonlar: %v", r.Form)
		}
		w.WriteHeader(code)
		_, _ = w.Write([]byte(reply))
	}))
	defer srv.Close()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.png"), []byte("rasm"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := sender{base: srv.URL, token: "SIR", channel: "@kanal", root: root}
	if err := s.send(post{name: "x", text: "**A & B** `new-app.cmd <Nom>`"}); err != nil {
		t.Fatal(err)
	}
	if path != "/botSIR/sendMessage" || text != "<b>A &amp; B</b> <code>new-app.cmd &lt;Nom&gt;</code>" {
		t.Errorf("%s %q", path, text)
	}
	if err := s.send(post{name: "x", text: "salom", image: "a.png"}); err != nil {
		t.Fatal(err)
	}
	if path != "/botSIR/sendPhoto" || text != "salom" || photo != "a.png" {
		t.Errorf("%s %q %q", path, text, photo)
	}
	reply, code = `{"ok":false,"description":"chat not found"}`, 400
	if err := s.send(post{name: "x", text: "a"}); err == nil || !strings.Contains(err.Error(), "chat not found") {
		t.Errorf("rad = %v", err)
	}
	srv.Close() // tarmoq xatosi matnida kalit bölmasin
	if err := s.send(post{name: "x", text: "a"}); err == nil || strings.Contains(err.Error(), "SIR") {
		t.Errorf("tarmoq xatosi = %v", err)
	}
}
