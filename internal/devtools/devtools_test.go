// Package devtools - faqat test: git hook'lar (.githooks, scripts/check.sh) va reja bandlarini böliş (scripts/band.sh)
// vaqtinçalik repozitoriyda, haqiqiy git orqali tekşiriladi.
package devtools

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type repo struct {
	t   *testing.T
	dir string
}

// run git'ni işga tuşiradi. Muhitdagi GIT_* olib taşlanadi: test git hook içida yursa, ular haqiqiy repozitoriyni körsatadi.
// IRMOQ_CHECK_LOG ham: u bilan yurgan check.sh testlari tekşiruvning öz jurnallari ustidan yozardi.
func (r repo) run(args ...string) (string, error) { return r.exec(nil, "git", args...) }

func (r repo) exec(env []string, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = r.dir
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "GIT_") && !strings.HasPrefix(e, "IRMOQ_CHECK_LOG=") {
			cmd.Env = append(cmd.Env, e)
		}
	}
	cmd.Env = append(append(cmd.Env, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1"), env...)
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
	for _, f := range []string{".githooks/pre-commit", ".githooks/commit-msg", "scripts/check.sh", "scripts/band.sh", "scripts/lock.sh"} {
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

// Hook commitga tayyorlangan holatni tekşiradi: papkadagi tuzatiş xatoni yaşirmaydi, papkadagi boşqa iş töxtatmaydi.
func TestGitHooks_StagedState(t *testing.T) {
	r := newRepo(t)
	r.must("config", "core.hooksPath", ".githooks")
	const good, broken = "package sinov\n\nfunc B() int { return 2 }\n", "package sinov\n\nimport \"fmt\"\n\nfunc B() { fmt.Printf(\"%d\", \"matn\") }\n"
	r.write("b.go", broken)
	r.must("add", "b.go")
	r.write("b.go", good)
	r.refused("go vet", "commit", "-m", "x")
	r.must("add", "b.go")
	r.write("b.go", broken)
	r.must("commit", "-m", "Yangi funksiya")

	// Commitga qöşilmagan fayldagi funksiya: papkada yiğiladi, commitda yöq.
	r.write("b.go", "package sinov\n\nfunc B() int { return c() }\n")
	r.write("c.go", "package sinov\n\nfunc c() int { return 3 }\n")
	r.must("add", "b.go")
	r.refused("go vet", "commit", "-m", "x")
	r.must("add", "c.go")
	r.must("commit", "-m", "Ikki fayl")

	// Faqat fayl öçirilgan commit, foydalanuvçisi boşqa paketda bölsa ham.
	r.write("ichki/d.go", "package ichki\n\nfunc D() int { return 4 }\n\nfunc E() int { return 5 }\n")
	r.write("ichki/f.go", "package ichki\n\nfunc F() int { return 6 }\n")
	r.write("e.go", "package sinov\n\nimport \"sinov/ichki\"\n\nvar X = ichki.F()\n")
	r.must("add", "-A")
	r.must("commit", "-m", "Paket")
	r.must("rm", "-q", "c.go")
	r.refused("go vet", "commit", "-m", "x")
	r.must("reset", "-q", "--hard")
	r.must("rm", "-q", "ichki/f.go")
	r.refused("go vet", "commit", "-m", "x")
	r.must("reset", "-q", "--hard")
	r.must("rm", "-q", "e.go", "ichki/d.go", "ichki/f.go")
	r.must("commit", "-m", "Paket öçirildi")

	// go:embed fayli va go.mod ham yiğişga kiradi: papkada turgani commitdan tuşib qolganini yaşirmaydi.
	r.write("matn.txt", "salom")
	r.write("e.go", "package sinov\n\nimport _ \"embed\"\n\n//go:embed matn.txt\nvar matn string\n")
	r.must("add", "-A")
	r.must("commit", "-m", "Örnatilgan fayl")
	r.must("rm", "-q", "--cached", "matn.txt")
	r.refused("matn.txt", "commit", "-m", "x")
	r.write("e.go", "package sinov\n\nimport _ \"embed\"\n\n//go:embed matn.txt\nvar matn2 string\n")
	r.must("add", "e.go")
	r.refused("matn.txt", "commit", "-m", "x")
	r.must("add", "matn.txt")
	r.must("commit", "-m", "Örnatilgan fayl joyida")
	// Öçirilgan faylning nusxasi papkada qoldi va git uni eʼtiborsiz qoldiradi.
	r.write(".git/info/exclude", "matn.txt\nfoyda.go\n")
	r.must("rm", "-q", "--cached", "matn.txt")
	r.refused("matn.txt", "commit", "-m", "x")
	r.must("reset", "-q")
	r.write("foyda.go", "package sinov\n\nfunc foyda() int { return 7 }\n")
	r.write("g.go", "package sinov\n\nvar Y = foyda()\n")
	r.must("add", "-f", "foyda.go", "g.go")
	r.must("commit", "-m", "Foyda")
	r.must("rm", "-q", "--cached", "foyda.go")
	r.refused("go vet", "commit", "-m", "x")
	r.must("reset", "-q")
	r.write("go.mod", "module sinov\n\ngo 1.24\n\nbuzuq\n")
	r.must("add", "go.mod")
	r.write("go.mod", "module sinov\n\ngo 1.24\n")
	r.refused("go.mod", "commit", "-m", "x")
	r.must("add", "go.mod")

	for _, name := range []string{"Kimdir", "Claude Martin", "Gemini Grokova"} {
		r.must("commit", "--allow-empty", "-m", "Iş\n\nSigned-off-by: "+name+" <a@example.com>")
	}
	for _, sign := range []string{"Claude <a@example.com>", "Claude Opus 5 <a@example.com>", "GitHub Copilot <a@example.com>", "codex[bot] <a@example.com>", "Bot <x@openai.com>"} {
		r.refused("XATO: commit xabarida", "commit", "--allow-empty", "-m", "Iş\n\nSigned-off-by: "+sign)
	}
}

// Yoqiş boşqa hook'larni bildirmay almaştirmaydi; Linux'da işlaşi uçun fayllar git'da "bajariladigan" bölişi şart.
func TestGitHooks_Enable(t *testing.T) {
	r := newRepo(t)
	hooks := func(want string, code int, args ...string) {
		t.Helper()
		out, err := r.exec(nil, "bash", append([]string{"scripts/check.sh", "hooks"}, args...)...)
		if exitCode(err) != code || !strings.Contains(out, want) {
			t.Fatalf("hooks %v: %v, kutilgan %d %q\n%s", args, err, code, want, out)
		}
	}
	r.must("config", "core.hooksPath", "meniki")
	hooks("meniki", 1)
	if got := strings.TrimSpace(r.must("config", "core.hooksPath")); got != "meniki" {
		t.Fatalf("eski hook'lar almaştirildi: %s", got)
	}
	hooks("yoqildi", 0, "--force")
	hooks("yoqildi", 0)
	r.must("config", "--unset", "core.hooksPath")
	r.write(".git/hooks/pre-push", "#!/bin/sh\n")
	hooks("pre-push", 1)
	push := filepath.Join(r.dir, ".git", "hooks", "pre-push")
	if err := os.Remove(push); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(r.dir, "a.go"), push); err != nil {
		t.Logf("havola qilib bölmadi, bu qismi tekşirilmadi: %v", err)
	} else {
		hooks("pre-push", 1)
		if err := os.Remove(push); err != nil {
			t.Fatal(err)
		}
	}
	r.write(".git/config.lock", "")
	hooks("XATO", 1)
	if err := os.Remove(filepath.Join(r.dir, ".git", "config.lock")); err != nil {
		t.Fatal(err)
	}
	// Papkaning öz sozlamasi umumiysidan ustun: hook'lar yoqilmaydi, "yoqildi" ham deyilmaydi.
	r.must("config", "extensions.worktreeConfig", "true")
	r.must("config", "--worktree", "core.hooksPath", "meniki")
	hooks("meniki", 1, "--force")

	out, err := repo{t, filepath.Join("..", "..")}.run("ls-files", "-s", ".githooks")
	if err != nil {
		t.Skipf("git repozitoriysi emas: %s", out)
	}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if !strings.HasPrefix(line, "100755 ") {
			t.Errorf("bajariladigan emas (git update-index --chmod=+x): %s", line)
		}
	}
}

func exitCode(err error) int {
	var e *exec.ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &e):
		return e.ExitCode()
	}
	return -1
}

// testRepo - check.sh kutadigan tuzilişdagi kiçik loyiha: api va internal/uitest da 20 tadan test.
func testRepo(t *testing.T) repo {
	t.Helper()
	r := newRepo(t)
	for _, dir := range []string{"api", "internal/uitest"} {
		var b strings.Builder
		fmt.Fprintf(&b, "package %s\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n", filepath.Base(dir))
		if dir == "api" {
			b.WriteString("\nvar _ = os.Getenv\n")
		} else { // haqiqiy brauzer testlari kabi: muhitda ruxsat bölmasa darrov çiqadi
			b.WriteString("\nfunc TestMain(m *testing.M) {\n\tif os.Getenv(\"IRMOQ_UITEST\") == \"\" {\n\t\tos.Exit(0)\n\t}\n\tos.Exit(m.Run())\n}\n")
		}
		for i := range 20 {
			fmt.Fprintf(&b, "\nfunc Test%d(t *testing.T) {}\n", i)
		}
		r.write(dir+"/a_test.go", b.String())
	}
	for _, dir := range []string{"cmd/irmoq", "launcher", "standalone", "internal/webview2"} { // töliq tekşiruv ularni -tags webview bilan ham qaraydi
		r.write(dir+"/a.go", "package "+filepath.Base(dir)+"\n")
	}
	r.must("add", "-A")
	r.must("commit", "-q", "-m", "testlar")
	r.must("update-ref", "refs/remotes/origin/main", "HEAD")
	return r
}

func (r repo) check(env []string, code int, args ...string) string {
	r.t.Helper()
	out, err := r.exec(env, "bash", append([]string{"scripts/check.sh"}, args...)...)
	if exitCode(err) != code {
		r.t.Fatalf("check.sh %v: %v, kutilgan kod %d\n%s", args, err, code, out)
	}
	return out
}

func (r repo) has(out string, want ...string) {
	r.t.Helper()
	for _, w := range want {
		if !strings.Contains(out, w) {
			r.t.Fatalf("%q yöq:\n%s", w, out)
		}
	}
}

func TestCheckQuick(t *testing.T) {
	r := testRepo(t)
	other := "linux"
	if runtime.GOOS == other {
		other = "windows"
	}
	// Şu tizimda yiğilmaydigan fayldagi test "ötdi" emas, yurmagani aytiladi; yozilişi boşqaça (tb) test ham yuradi.
	r.write("api/boshqa_"+other+"_test.go", "package api\n\nimport \"testing\"\n\nfunc TestBegona(t *testing.T) {}\n")
	r.write("internal/uitest/yangi_test.go", "package uitest\n\nimport \"testing\"\n\nfunc TestYangi(tb *testing.T) {}\n")
	before := r.must("status", "--porcelain")
	index, err := os.ReadFile(filepath.Join(r.dir, ".git", "index"))
	if err != nil {
		t.Fatal(err)
	}
	out := r.check([]string{"IRMOQ_CHECK_LOG=.git"}, 0, "quick")
	r.has(out, "TestBegona", "yurmadi", "internal/uitest, özgargan test fayllari: 1 ötdi")
	if after, _ := os.ReadFile(filepath.Join(r.dir, ".git", "index")); !bytes.Equal(index, after) || r.must("status", "--porcelain") != before {
		t.Fatal("tekşiruv haqiqiy indeksni özgartirdi")
	}

	// Papkalar röyxati çala olinsa yoki git yiqilsa, qolgani "ötdi" bölib körinmaydi.
	r.write("api/boshqa_"+other+"_test.go", "package api\n")
	path := r.fake("go", `if [ "$1 $2 $#" = "list ./... 2" ]; then echo sinov; exit 1; fi; exec "$asl" "$@"`)
	r.has(r.check([]string{path}, 1, "quick"), "ötdi (", "paketlar röyxati töliq olinmadi")
	// Ikkinçi vaqtinçalik papka oçilmasa, "$PWD/" jurnal papkasi hisoblanib, oxirida öçirilmaydi.
	path = r.fake("mktemp", `if mkdir "$0.bor" 2>/dev/null; then exec "$asl" "$@"; fi; exit 1`)
	r.has(r.check([]string{path}, 1, "quick"), "vaqtinçalik papka oçilmadi")
	if _, err := os.Stat(filepath.Join(r.dir, "a.go")); err != nil {
		t.Fatal(err)
	}
	r.write(".git/info/attributes", "a.go filter=yoq\n")
	r.must("config", "filter.yoq.required", "true")
	r.must("config", "filter.yoq.clean", "false")
	r.write("a.go", "package sinov\n\nfunc A() int { return 10 }\n")
	r.has(r.check(nil, 1, "quick"), "git")
}

// fake PATH boşiga haqiqiy dastur örnini bosadigan skript qöyadi (asl - haqiqiysining yöli) va yangi PATH'ni qaytaradi.
func (r repo) fake(name, script string) string {
	r.t.Helper()
	out, err := r.exec(nil, "bash", "-c", `command -v "$1"`, "-", name)
	if err != nil {
		r.t.Fatal(err)
	}
	dir := r.t.TempDir()
	repo{r.t, dir}.write(name, "#!/bin/bash\nasl='"+strings.TrimSpace(out)+"'\n"+script+"\n")
	return "PATH=" + dir + string(os.PathListSeparator) + os.Getenv("PATH")
}

// PostgreSQL testlari yurmagan töliq tekşiruv "ötdi" emas (kod 4). Qulf band bölsa tekşiruv kutadi; jurnal papkasi
// nisbiy yöl bilan berilsa va içida eski narsalar bölsa ham işlaydi.
func TestCheckFull_NoPostgres(t *testing.T) {
	r := testRepo(t)
	r.write(".git/info/exclude", "jurnal*\n")
	r.write("jurnal0/api1.names/eski", "")
	holder := exec.Command("bash", "-c", ". scripts/lock.sh; exec 9>>.git/irmoq-check.flock; os_lock 9 || exit 1; echo olindi; read -r _")
	holder.Dir = r.dir
	stdin, err := holder.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := holder.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := holder.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stdin.Close(); holder.Wait() })
	if line, err := bufio.NewReader(stdout).ReadString('\n'); err != nil || strings.TrimSpace(line) != "olindi" {
		t.Fatalf("qulf olinmadi: %q %v", line, err)
	}

	var wg sync.WaitGroup
	var outs [2]string
	var errs [2]error
	said := func(i int) string {
		b, _ := os.ReadFile(filepath.Join(r.dir, fmt.Sprint("jurnal-", i)))
		return string(b)
	}
	for i := range outs {
		wg.Go(func() {
			_, errs[i] = r.exec([]string{"IRMOQ_PG_BIN=/yoq", "IRMOQ_CHECK_LOG=jurnal" + fmt.Sprint(i)}, "bash", "-c", "exec bash scripts/check.sh full >jurnal-"+fmt.Sprint(i)+" 2>&1")
			outs[i] = said(i)
		})
	}
	// Qulf bizda ekan, ikkalasi ham kutadi va işni boşlamaydi.
	for deadline := time.Now().Add(time.Minute); !strings.Contains(said(0), "kutilmoqda") || !strings.Contains(said(1), "kutilmoqda"); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Errorf("tekşiruv qulfni kutmadi:\n%s\n%s", said(0), said(1))
			break
		}
	}
	if both := said(0) + said(1); strings.Contains(both, "gofmt") {
		t.Errorf("qulf band bölsa ham iş boşlandi:\n%s", both)
	}
	stdin.Close()
	wg.Wait()
	for i, out := range outs {
		if exitCode(errs[i]) != 4 {
			t.Fatalf("kod %v, kutilgan 4:\n%s", errs[i], out)
		}
		r.has(out, "TÖLIQ EMAS", "api1: 7 ötdi", "api3: 6 ötdi", "ui2: 10 ötdi")
	}
}

// Vaqtinçalik PostgreSQL röyxatga yozilmasa oçilmaydi; yopilmasa - tekşiruv yaşil emas va yozuvi keyingisi uçun qoladi.
func TestCheckFull_PostgresCleanup(t *testing.T) {
	r := testRepo(t)
	bin := filepath.Join(t.TempDir(), "pg bin")
	pg := repo{t, bin}
	for _, name := range []string{"initdb", "createdb"} {
		pg.write(name, "#!/bin/bash\necho "+name+" >>\"${0%/*}/chaqirildi\"\n")
	}
	// holat: 0 - işlab turibdi, 3 - yopilgan; qotgan - töxtamaydigan server papkasi.
	pg.write("pg_ctl", "#!/bin/bash\n[ \"${*: -1}\" = status ] || exit 0\n[ \"$2\" != \"$(cat \"${0%/*}/qotgan\")\" ] || exit 0\nexit \"$(cat \"${0%/*}/holat\")\"\n")
	pg.write("holat", "3")
	pg.write("qotgan", "")
	out, err := r.exec(nil, "bash", "-c", `cd "$1" && pwd && mktemp -d "${TMPDIR:-/tmp}/irmoq-pg.XXXXXX"`, "-", bin)
	if err != nil {
		t.Fatal(out)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n") // yöllarda böş joy bölişi mumkin
	env, left := []string{"IRMOQ_PG_BIN=" + lines[0]}, lines[1]+"/data"
	registry := filepath.Join(r.dir, ".git", "irmoq-check.pg")

	r.write(".git/irmoq-check.pg/papka", "")
	r.has(r.check(env, 1, "full"), "PostgreSQL oçilmadi")
	if _, err := os.Stat(filepath.Join(bin, "chaqirildi")); err == nil {
		t.Fatal("röyxatga yozilmagan server oçildi")
	}
	if err := os.RemoveAll(registry); err != nil {
		t.Fatal(err)
	}

	r.write(".git/irmoq-check.pg", left+"\n")
	pg.write("holat", "0")
	r.has(r.check(env, 1, "full"), "yopilmadi: "+left, "YIQILDI")
	b, err := os.ReadFile(registry)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Split(strings.TrimSpace(string(b)), "\n"); len(got) != 2 || got[0] != left {
		t.Fatalf("yopilmagan serverlar röyxatdan tuşib qoldi: %q", b)
	}
	// Şu tekşiruvning öz serveri yopildi, oldingisidan qolgani esa yöq: testlar yuradi, lekin tekşiruv yaşil emas.
	pg.write("holat", "3")
	pg.write("qotgan", left)
	r.has(r.check(env, 1, "full"), "yopilmadi: "+left, "api1: 7 ötdi", "oldingi tekşiruvdan qolgan", "YIQILDI")
	if b, _ := os.ReadFile(registry); strings.TrimSpace(string(b)) != left {
		t.Fatalf("röyxatda faqat qotgan server qolişi kerak: %q", b)
	}
	pg.write("qotgan", "")
	r.has(r.check(env, 0, "full"), "ÖTDI")
	if b, _ := os.ReadFile(registry); len(b) != 0 {
		t.Fatalf("yopilgan serverlar röyxatda qoldi: %q", b)
	}
	if out, err := r.exec(nil, "bash", "-c", `[ ! -e "$1" ]`, "-", left); err != nil {
		t.Fatalf("yopilgan server papkasi qoldi: %s %v", left, out)
	}
}

// Eski versiyaning qulfi (papka, `irmoq-check.lock`): egasi tirik bölsa tekşiruv kutadi, majburan töxtatilgan bölsa undan qolgan
// PostgreSQL yopiladi, yopilmasa - tekşiruv yaşil emas.
func TestCheckFull_OldLock(t *testing.T) {
	r := testRepo(t)
	r.write(".git/info/exclude", "jurnal*\n")
	pg := repo{t, filepath.Join(t.TempDir(), "pg")}
	for _, name := range []string{"initdb", "createdb"} {
		pg.write(name, "#!/bin/bash\n")
	}
	pg.write("pg_ctl", "#!/bin/bash\n[ \"${*: -1}\" = status ] || exit 0\n[ \"$2\" != \"$(cat \"${0%/*}/qotgan\")\" ] || exit 0\nexit 3\n")
	out, err := r.exec(nil, "bash", "-c", `cd "$1" && pwd && mktemp -d`, "-", pg.dir)
	if err != nil {
		t.Fatal(out)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	env, left := []string{"IRMOQ_PG_BIN=" + lines[0]}, lines[1]+"/data"
	pg.write("qotgan", left)

	holder := exec.Command("bash", "-c", `mkdir .git/irmoq-check.lock && echo "$1" >.git/irmoq-check.lock/pg && echo boşqa >.git/irmoq-check.lock/where && echo $$ >.git/irmoq-check.lock/pid && echo olindi; read -r _`, "-", left)
	holder.Dir = r.dir
	stdin, err := holder.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := holder.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := holder.Start(); err != nil {
		t.Fatal(err)
	}
	if line, err := bufio.NewReader(stdout).ReadString('\n'); err != nil || strings.TrimSpace(line) != "olindi" {
		t.Fatalf("eski qulf qöyilmadi: %q %v", line, err)
	}
	said := func() string { b, _ := os.ReadFile(filepath.Join(r.dir, "jurnal-0")); return string(b) }
	var runErr error
	var wg sync.WaitGroup
	wg.Go(func() {
		_, runErr = r.exec(env, "bash", "-c", "exec bash scripts/check.sh full >jurnal-0 2>&1")
	})
	for deadline := time.Now().Add(time.Minute); !strings.Contains(said(), "kutilmoqda"); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) || strings.Contains(said(), "gofmt") {
			t.Errorf("tekşiruv eski qulfni kutmadi:\n%s", said())
			break
		}
	}
	stdin.Close() // egasi tugadi, qulfi va serveri qoldi
	_ = holder.Wait()
	wg.Wait()
	if exitCode(runErr) != 1 {
		t.Errorf("kod %v, kutilgan 1", runErr)
	}
	r.has(said(), "yopilmadi: "+left, "oldingi tekşiruvdan qolgan", "YIQILDI")
	pg.write("qotgan", "")
	r.has(r.check(env, 0, "full"), "ÖTDI")
	if out, err := r.exec(nil, "bash", "-c", `[ ! -e "$1" ] && [ ! -e .git/irmoq-check.lock ] && [ ! -s .git/irmoq-check.pg ]`, "-", left); err != nil {
		t.Fatalf("eski tekşiruvdan qolgani tozalanmadi: %s", out)
	}

	// Teskarisi: eski versiya faqat papkani biladi, şuning uçun yangi tekşiruv ham ketayotganda uni egasi bilan uşlab turadi.
	seen := r.fake("go", `l=$(git rev-parse --git-common-dir)/irmoq-check.lock
kill -0 "$(cat "$l/pid")" 2>/dev/null && [ -s "$l/where" ] && echo "qulf bor" || echo "qulf yöq"
exit 1`)
	r.has(r.check(append(env, seen), 1, "full"), "qulf bor")
	// Majburan töxtatilgan yangi tekşiruvdan qolgan papka: pid raqami boşqa dasturga tegib qolgan bölsa ham kutilmaydi.
	if out, err := r.exec(env, "bash", "-c", `d=.git/irmoq-check.lock; [ ! -e $d ] && mkdir $d && echo $$ >$d/pid && : >$d/flock && bash scripts/check.sh full && [ ! -e $d ]`); err != nil || strings.Contains(out, "kutilmoqda") {
		t.Fatalf("qolgan papka tozalanmadi: %v\n%s", err, out)
	}
}

// Qulf egasi majburan öldirilsa (kompyuter öçişi, TerminateProcess) uni bir neça kutuvçidan biri oladi. Git Bash'da blokirovka qiluvçi
// flock bunday qulfni faqat kutuvçi YOLG'IZ bölganda taniydi: ikkitasi bir-birini abadiy kutgan (2027-01-01, törtta papka qotgan edi).
func TestLock_KilledOwner(t *testing.T) {
	r := newRepo(t)
	t.Cleanup(func() { // qulf buzilgan bölsa qotgan jarayonlar papkani uşlab qolmasin
		if t.Failed() {
			_, _ = r.exec(nil, "bash", "-c", `for d in /proc/[0-9]*; do [ "$d" = /proc/$$ ] || [ "$(readlink "$d/cwd")" != "$(pwd -P)" ] || kill -9 "${d#/proc/}"; done`)
		}
	})
	next := func(what string, lines <-chan string) string {
		t.Helper()
		select {
		case s := <-lines:
			return s
		case <-time.After(30 * time.Second):
			t.Fatalf("%s: javob yöq, jarayon qotib qoldi", what)
			return ""
		}
	}
	start := func(after string) (<-chan string, string) { // çiqiş qatorlari (oxirida - qanday tugagani) va jarayon raqami
		t.Helper()
		// os.Process.Kill Git'ning bash.exe öramasini öldirardi, qulf esa içki jarayonda: uning Windows raqami alohida olinadi.
		c := exec.Command("bash", "-c", "cat /proc/$$/winpid 2>/dev/null || echo $$; . scripts/lock.sh; exec 9>>.git/qulf; os_lock 9 band || exit; echo olindi; "+after)
		c.Dir = r.dir
		if _, err := c.StdinPipe(); err != nil {
			t.Fatal(err)
		}
		stdout, err := c.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		lines := make(chan string, 10)
		go func() {
			for in := bufio.NewScanner(stdout); in.Scan(); {
				lines <- strings.TrimSpace(in.Text())
			}
			_ = c.Wait()
			lines <- c.ProcessState.String()
		}()
		return lines, next("işga tuşiş", lines)
	}
	owner, pid := start("read -r _")
	if got := next("egasi", owner); got != "olindi" {
		t.Fatalf("qulf olinmadi: %q", got)
	}
	var waiters []<-chan string
	for range 2 {
		w, _ := start(":")
		if got := next("kutuvçi", w); got != "band" { // xabar kutiş siklining içidan: bir marta urinib, rad javobini oldi
			t.Fatalf("band qulf: %q", got)
		}
		waiters = append(waiters, w)
	}
	select {
	case got := <-waiters[0]:
		t.Fatalf("band qulfda: %q", got)
	case got := <-waiters[1]:
		t.Fatalf("band qulfda: %q", got)
	case <-time.After(500 * time.Millisecond): // yana ikki-uç urinişda ham berilmaydi, xabar takrorlanmaydi
	}
	n, err := strconv.Atoi(pid)
	if err != nil {
		t.Fatal(err)
	}
	p, err := os.FindProcess(n)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Kill(); err != nil {
		t.Fatal(err)
	}
	for _, w := range waiters {
		if got := next("egasi öldi, kutuvçi", w); got != "olindi" {
			t.Errorf("kutuvçi qulfni olmadi: %q", got)
		}
		if got := next("kutuvçi tugaşi", w); got != "exit status 0" {
			t.Errorf("kutuvçi: %s", got)
		}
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

	// Raqam böşatilgan, rejaga yozilmagan bölsa ham boşqa işga berilmaydi. Şu şoxçada yopilgan band qayta olinmaydi.
	a.must("band", "free", "O21")
	b.must("band", "free", "O22")
	b.write(planFile, "- [ ] O7. Birinçi iş\n- [x] O12. Ikkinçi iş\n")
	if out := b.must("band", "new", "Uçinçi"); strings.TrimSpace(out) != "O23" {
		t.Fatalf("O23 kutilgan: %s", out)
	}
	b.refused("yopilgan", "band", "take", "O12")
	a.must("band", "take", "O12")
}

// Eskirgan bandni bir vaqtda töplanib olişga uringan sessiyalardan faqat bittasi oladi.
func TestPlanItems_StaleRace(t *testing.T) {
	a := newRepo(t)
	var all []repo
	for i := range 4 {
		w := repo{t, filepath.Join(filepath.Dir(a.dir), fmt.Sprint("p", i))}
		a.must("worktree", "add", "-q", "-b", fmt.Sprint("s", i), w.dir, "main")
		all = append(all, w)
	}
	for round := range 3 {
		if err := os.WriteFile(filepath.Join(a.dir, ".git", "irmoq-bandlar", "O7"), []byte("yoq-shoxcha\n2026-01-01\nBirinçi iş\n"), 0o644); err != nil && round > 0 {
			t.Fatal(err)
		} else if err != nil {
			a.must("switch", "-q", "-c", "asosiy")
			a.must("band", "list")
			if err := os.WriteFile(filepath.Join(a.dir, ".git", "irmoq-bandlar", "O7"), []byte("yoq-shoxcha\n2026-01-01\nBirinçi iş\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		var wg sync.WaitGroup
		var won atomic.Int32
		for _, w := range all {
			wg.Go(func() {
				if _, err := w.run("band", "take", "O7"); err == nil {
					won.Add(1)
				}
			})
		}
		wg.Wait()
		if n := won.Load(); n != 1 {
			t.Fatalf("bandni %d sessiya oldi", n)
		}
	}
}

// Go fayli Windows nusxasida ham LF (O189): avval `gofmt -l .` butun daraxtni (1396 fayl) körsatardi, `gofmt -w .` esa hammasini
// qayta yozardi.
func TestGitAttributes_GoFilesStayLF(t *testing.T) {
	r := newRepo(t)
	b, err := os.ReadFile(filepath.Join("..", "..", ".gitattributes"))
	if err != nil {
		t.Fatal(err)
	}
	r.write(".gitattributes", string(b))
	r.must("config", "core.autocrlf", "true")
	r.must("add", "-A")
	r.must("commit", "-q", "-m", "atributlar")
	for _, f := range []string{"a.go", "scripts/band.sh"} {
		path := filepath.Join(r.dir, f)
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		r.must("checkout", "--", f)
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(got, []byte("\r")) {
			t.Errorf("%s: core.autocrlf=true nusxasida CRLF böldi", f)
		}
	}
}

// Brauzer testlari bitta ham testni boşlamay yiqilsa (Chrome işga tuşmadi), CI sahifasida sababi yozilişi kerak:
// 2027-01-02 da annotatsiya böş çiqqan, jurnal esa GitHub'ga kirmasdan oçilmaydi.
func TestCITest_FailureWithoutTest(t *testing.T) {
	r := newRepo(t)
	b, err := os.ReadFile(filepath.Join("..", "..", "tools", "citest.sh"))
	if err != nil {
		t.Fatal(err)
	}
	r.write("tools/citest.sh", string(b))
	r.write("internal/uitest/a_test.go", "package uitest\n\nimport (\n\t\"fmt\"\n\t\"os\"\n\t\"testing\"\n)\n\n"+
		"func TestMain(m *testing.M) {\n\tfmt.Println(\"uitest: Chrome 100% tayyor emas\")\n\tos.Exit(1)\n}\n\nfunc TestA(t *testing.T) {}\n")
	out, err := r.exec([]string{"GITHUB_ACTIONS=true", "TMPDIR=" + filepath.ToSlash(t.TempDir())}, "bash", "tools/citest.sh", "ui")
	if exitCode(err) != 1 {
		t.Fatalf("kod %v, kutilgan 1:\n%s", err, out)
	}
	r.has(out, "::error title=yiqilgan testlar (ui)::uitest: Chrome 100%25 tayyor emas")
}
