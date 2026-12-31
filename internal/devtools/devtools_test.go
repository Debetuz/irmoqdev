// Package devtools - faqat test: git hook'lar (.githooks, scripts/check.sh) va reja bandlarini böliş (scripts/band.sh)
// vaqtinçalik repozitoriyda, haqiqiy git orqali tekşiriladi.
package devtools

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type repo struct {
	t   *testing.T
	dir string
}

// run git'ni işga tuşiradi. Muhitdagi GIT_* olib taşlanadi: test git hook içida yursa, ular haqiqiy repozitoriyni körsatadi.
func (r repo) run(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = r.dir
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "GIT_") {
			cmd.Env = append(cmd.Env, e)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (r repo) must(args ...string) string {
	r.t.Helper()
	out, err := r.run(args...)
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return out
}

// refused - buyruq rad etilişi va sababi aytilişi kerak.
func (r repo) refused(want string, args ...string) {
	r.t.Helper()
	out, err := r.run(args...)
	if err == nil {
		r.t.Fatalf("git %v ötib ketdi, kutilgan: %q\n%s", args, want, out)
	}
	if !strings.Contains(out, want) {
		r.t.Fatalf("git %v: %q yöq:\n%s", args, want, out)
	}
}

func (r repo) write(name, text string) {
	r.t.Helper()
	path := filepath.Join(r.dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
		r.t.Fatal(err)
	}
}

const planFile = "docs/irmoq_improvement_plan.md"

func newRepo(t *testing.T) repo {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git topilmadi")
	}
	r := repo{t, filepath.Join(t.TempDir(), "asosiy")}
	for _, f := range []string{".githooks/pre-commit", ".githooks/commit-msg", "scripts/check.sh", "scripts/band.sh"} {
		b, err := os.ReadFile(filepath.Join("..", "..", f))
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(b, []byte("\r")) {
			t.Fatalf("%s CRLF bilan: hook Windows'da işga tuşmaydi (.gitattributes)", f)
		}
		r.write(f, string(b))
	}
	r.write("go.mod", "module sinov\n\ngo 1.24\n")
	r.write("a.go", "package sinov\n\n// eski \u2014 izoh\nfunc A() int { return 1 }\n")
	r.write(planFile, "- [ ] O7. Birinçi iş\n- [x] O8. Tugagan iş\n- [ ] O12. Ikkinçi iş\n")
	r.must("init", "-q", "-b", "main")
	r.must("config", "user.name", "Sinov")
	r.must("config", "user.email", "sinov@example.com")
	r.must("config", "alias.band", "!bash scripts/band.sh")
	r.must("add", "-A")
	r.must("commit", "-q", "-m", "boş")
	r.must("update-ref", "refs/remotes/origin/main", "HEAD")
	return r
}

func TestGitHooks(t *testing.T) {
	r := newRepo(t)
	r.must("config", "core.hooksPath", ".githooks")

	r.write("b.go", "package sinov\n\nfunc B() int { return 2 }\n")
	r.must("add", "-A")
	r.must("commit", "-m", "Yangi funksiya (Codex tekşiruvi böyiça, CLAUDE.md)")

	r.write("b.go", "package sinov\n\nfunc B()   int { return 2 }\n")
	r.must("add", "-A")
	r.refused("gofmt: b.go", "commit", "-m", "x")

	r.write("b.go", "package sinov\n\nimport \"fmt\"\n\nfunc B() { fmt.Printf(\"%d\", \"matn\") }\n")
	r.must("add", "-A")
	r.refused("go vet", "commit", "-m", "x")

	r.write("b.go", "package sinov\n\n// B \u2013 izoh\nfunc B() int { return 2 }\n")
	r.must("add", "-A")
	r.refused("b.go:3", "commit", "-m", "x")
	r.must("checkout", "-q", "HEAD", "--", "b.go")

	// Eski qatorni özgartirgan odam undagi eski tire uçun töxtatilmaydi.
	r.write("a.go", "package sinov\n\n// eski \u2014 izoh, töldirildi\nfunc A() int { return 1 }\n")
	r.must("commit", "-qam", "Izoh")

	for _, msg := range []string{"Iş\n\nCo-Authored-By: Kimdir <a@example.com>", "Iş\n\n\U0001F916 Generated with X", "Iş \u2014 tire"} {
		r.refused("XATO: commit xabarida", "commit", "--allow-empty", "-m", msg)
	}
}

func TestPlanItems(t *testing.T) {
	a := newRepo(t)
	a.must("switch", "-q", "-c", "birinçi")
	b := repo{t, filepath.Join(filepath.Dir(a.dir), "ikkinçi")}
	a.must("worktree", "add", "-q", "-b", "ikkinçi", b.dir, "main")

	// Boşqa papkada hali commit qilinmagan raqam ham band.
	b.write(planFile, "- [ ] O7. Birinçi iş\n- [ ] O20. Yozilyapti\n")
	if out := a.must("band", "new", "Yangi iş"); strings.TrimSpace(out) != "O21" {
		t.Fatalf("O21 kutilgan: %s", out)
	}
	if out := b.must("band", "new", "Yana biri"); strings.TrimSpace(out) != "O22" {
		t.Fatalf("O22 kutilgan: %s", out)
	}

	a.must("band", "take", "O7")
	b.refused("O7 band: birinçi", "band", "take", "O7")
	b.refused("sizniki emas", "band", "free", "O7")
	b.refused("yopilgan", "band", "take", "O8")
	b.refused("rejada yöq", "band", "take", "O99")
	if out := b.must("band", "list"); !strings.Contains(out, "O7  birinçi") || !strings.Contains(out, "O23") {
		t.Fatalf("röyxat: %s", out)
	}

	// Birinçi sessiyaning papkasi boşqa şoxçaga ötdi, eski şoxçasi main'da: band eskirgan, uni oliş mumkin.
	a.must("switch", "-q", "main")
	b.must("band", "take", "O7")
	a.must("switch", "-q", "birinçi")
	a.refused("O7 band: ikkinçi", "band", "take", "O7")
	b.must("band", "free", "O7")
	a.must("band", "take", "O7")
}
