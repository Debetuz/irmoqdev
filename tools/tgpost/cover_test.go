package main

import (
	"bytes"
	"image"
	"image/draw"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Reliz posti 0.68.0 dan boşlab rasmli, raqami tegdan; eskilari va boşqa postlar özgarmaydi.
func TestReleasePostHasCover(t *testing.T) {
	dir := t.TempDir()
	write := func(name, src string) {
		if err := os.WriteFile(filepath.Join(dir, name+".md"), []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const body = "---\nматн\n===\nmatn\n===\nтекст\n===\ntext"
	write("v0.68.0", body)
	write("v0.67.0", body)
	write("v0.69.0", "rasm: a.png\nrasm_rus: b.png\n"+body)
	write("v0.70.0", "---\n"+strings.Repeat("ў", maxCaption+1)+"\n===\nmatn\n===\nтекст\n===\ntext")
	for name, want := range map[string]string{
		"v0.68.0": coverCyr + "|" + coverRus + "|0.68.0", "v0.67.0": "||", "v0.69.0": "a.png|b.png|0.69.0",
		"v9.9.9": coverCyr + "|" + coverRus + "|9.9.9", // faylsiz reliz
	} {
		got, err := pick(dir, "", "", name)
		if err != nil {
			t.Fatal(name, err)
		}
		if p := got[0]; p.image+"|"+p.image2+"|"+p.version != want {
			t.Errorf("%s: %s|%s|%s, kutilgan %s", name, p.image, p.image2, p.version, want)
		}
	}
	if _, err := pick(dir, "", "", "v0.70.0"); err == nil || !strings.Contains(err.Error(), "ruxsat 1024") {
		t.Errorf("rasm izohiga siğmaydigan reliz matni relizdan oldin aytilişi kerak: %v", err)
	}
}

func rgba(src image.Image) *image.RGBA {
	out := image.NewRGBA(src.Bounds())
	draw.Draw(out, out.Bounds(), src, src.Bounds().Min, draw.Src)
	return out
}

// Raqam haqiqiy rasmning böş joyiga tuşadi: undan taşqarida heç narsa özgarmaydi.
func TestCover(t *testing.T) {
	root := filepath.Join("..", "..")
	for _, name := range []string{coverCyr, coverRus} {
		src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		was, _, err := image.Decode(bytes.NewReader(src))
		if err != nil {
			t.Fatal(err)
		}
		for _, ver := range []string{"0.68.0", "10.68.12"} {
			b, err := cover(root, name, ver)
			if err != nil {
				t.Fatal(err)
			}
			if dir := os.Getenv("IRMOQ_COVER_DIR"); dir != "" { // köz bilan köriş uçun
				_ = os.WriteFile(filepath.Join(dir, ver+"-"+filepath.Base(name)+".png"), b, 0o600)
			}
			img, _, err := image.Decode(bytes.NewReader(b))
			if err != nil {
				t.Fatal(err)
			}
			if img.Bounds() != was.Bounds() {
				t.Fatalf("ölçam %v, kutilgan %v", img.Bounds(), was.Bounds())
			}
			var box image.Rectangle
			a, b2 := rgba(was), rgba(img)
			for y := range img.Bounds().Dy() {
				for x := range img.Bounds().Dx() {
					if a.RGBAAt(x, y) != b2.RGBAAt(x, y) {
						box = box.Union(image.Rect(x, y, x+1, y+1))
					}
				}
			}
			// Böş joy: çiziq (y 440) ostida, tangalargaça (x 510).
			if free := image.Rect(60, 445, 510, 540); box.Dx() < 150 || box.Dy() < 40 || !box.In(free) {
				t.Errorf("%s %s: raqam %v da, böş joy %v", name, ver, box, free)
			}
		}
	}
	if _, err := cover(root, coverCyr, "1000000.1000000.1000000"); err == nil {
		t.Error("siğmaydigan raqam xato berişi kerak")
	}
}

// Reliz posti haqiqatan raqamli rasm bilan ketadi: ikki xabar, rasm andozaning özi emas.
func TestSendReleaseCover(t *testing.T) {
	root := filepath.Join("..", "..")
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f, h, err := r.FormFile("photo")
		if err != nil {
			t.Error(err)
			return
		}
		defer f.Close()
		_, kind, err := image.Decode(f)
		got = append(got, r.URL.Path+" "+h.Filename+" "+kind+" "+r.FormValue("caption"))
		if err != nil {
			t.Error(err)
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	p := post{name: "v0.68.0", cyr: "матн", lat: "matn", ru: "текст", en: "text"}
	p.addCover()
	if err := (sender{base: srv.URL, token: "K", channel: "@kanal", root: root}).send(p); err != nil {
		t.Fatal(err)
	}
	if want := "/botK/sendPhoto reliz_kirill.png png матн|/botK/sendPhoto reliz_rus.png png текст"; strings.Join(got, "|") != want {
		t.Errorf("%s\nkutilgan %s", strings.Join(got, "|"), want)
	}
}
