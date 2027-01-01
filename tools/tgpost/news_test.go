package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/version"
)

// docs/news/ postlardan yiğiladi: post yoki CHANGELOG sanasi özgarsa, sahifalar ham qayta yiğilişi kerak.
func TestNewsPagesAreCurrent(t *testing.T) {
	root := filepath.Join("..", "..")
	pages, err := newsPages(root)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range pages {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(newsDir), name))
		if err != nil || strings.ReplaceAll(string(b), "\r\n", "\n") != want {
			t.Errorf("%s/%s eskirgan: go run ./tools/tgpost -news (%v)", newsDir, name, err)
		}
	}
}

// Joriy versiyaning yangiligi tört tilda yozilgan: aks holda relizda qisqa xabar çiqib ketadi.
func TestCurrentVersionHasPost(t *testing.T) {
	root := filepath.Join("..", "..")
	p, err := readPost(filepath.Join(root, "telegram"), "v"+version.Version)
	if err != nil || p.ru == "" || p.en == "" {
		t.Fatalf("telegram/v%s.md tört tilda kerak: %v", version.Version, err)
	}
	notes, err := releaseNotes(root, p.name)
	if err != nil {
		t.Fatal(err)
	}
	at := -1
	for _, l := range langs {
		i := strings.Index(notes, "## "+l.name+"\n")
		if i <= at {
			t.Errorf("reliz matnida %s yöq yoki tartibi buzilgan", l.name)
		}
		at = i
	}
	if len([]rune(notes)) > 125000 {
		t.Errorf("reliz matni %d belgi, GitHub çegarasi 125000", len([]rune(notes)))
	}
}

func TestReleaseNotes(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "telegram"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, s string) {
		if err := os.WriteFile(filepath.Join(root, name), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("CHANGELOG.md", "# X\r\n\r\n## 1.2.0 (2027-02-03)\r\n\r\n- **Bir.** boşi\r\n  davomi.\r\n- ikki\r\n\r\n```\r\na\r\nb\r\n```\r\nabzas\r\noxiri\r\n\r\n## 1.1.0 (2027-01-01)\r\n\r\n- eski\r\n")
	write("telegram/v1.2.0.md", "---\n**IrmoqDev 1.2.0 чиқди**\n\n🔹 бир\n🔹 икки\n\nЮклаб олиш: "+repoURL+"/releases\n===\n**S**\n\nbir\n===\n**З**\n\nодин\n\nРаньше [здесь](https://t.me/irmoqdev/46)\n===\n**T**\n\none")
	got, err := releaseNotes(root, "v1.2.0")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"## Ўзбекча\n\n- бир\n- икки\n\n## Özbekça\n\nbir\n\n## Русский\n\nодин\n\n## English\n\none\n\n---",
		"- **Bir.** boşi davomi.\n- ikki\n\n```\na\nb\n```\nabzas oxiri\n\n</details>", "blob/v1.2.0/docs/BUILD_APP.md"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q yöq:\n%s", want, got)
		}
	}
	if strings.Contains(got, "eski") {
		t.Error("oldingi versiya bölimi qöşilib ketgan")
	}
	if got, err = releaseNotes(root, "v1.1.0"); err != nil || !strings.Contains(got, "Change list") { // post fayli yöq
		t.Errorf("faylsiz reliz: %v\n%s", err, got)
	}
	if _, err = releaseNotes(root, "v3.0.0"); err == nil {
		t.Error("CHANGELOG'da yöq versiya rad etilişi kerak")
	}
}
