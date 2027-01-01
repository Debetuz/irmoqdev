package yamlscript

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const doc = `# Sotuv hujjati
kind: document   # turi
name: Sale

header:
  - {name: customer, type: string}   # xaridor

before_write: |   # tekşiruv
    x := 1

    if x > 0 { y := 2 }
  # keyingi bölim izohi

on_change:
  # narx
  rows.item: |
    a := 1

  customer: "b := 2"
form_commands:
- name: fill
  script: |
    c := 3
# fayl oxiri
`

func edit(t *testing.T, src string, path string, code string) string {
	t.Helper()
	out, err := Set([]byte(src), strings.Split(path, "/"), code)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return string(out)
}

// Faqat skript qatorlari özgaradi: qolgan bayt - izoh, böş qator, uslub - joyida.
func TestSet_KeepsEverythingElse(t *testing.T) {
	for _, c := range []struct{ name, path, code, old, new string }{
		{"blok", "before_write", "z := 9\n\nreject(\"a\")", "    x := 1\n\n    if x > 0 { y := 2 }\n", "    z := 9\n\n    reject(\"a\")\n"},
		{"xarita içida", "on_change/rows.item", "a := 5\r\nb := 6\r\n", "    a := 1\n", "    a := 5\n    b := 6\n"},
		{"qöştirnoqli", "on_change/customer", "b := 3", `customer: "b := 2"` + "\n", "customer: |\n    b := 3\n"},
		{"röyxat içida", "form_commands/0/script", "c := 4", "    c := 3\n", "    c := 4\n"},
		{"böş joy bilan boşlanadi", "form_commands/0/script", "  c := 4\nd := 5", "script: |\n    c := 3\n", "script: |2\n      c := 4\n    d := 5\n"},
		{"öçiriş", "on_change/customer", " \n", "  customer: \"b := 2\"\n", ""},
		{"hodisa öçiriş", "before_write", "", "before_write: |   # tekşiruv\n    x := 1\n\n    if x > 0 { y := 2 }\n", ""},
		{"yangi maydon", "on_change/note", "n := 1", "  customer: \"b := 2\"\n", "  customer: \"b := 2\"\n  note: |\n    n := 1\n"},
	} {
		want := strings.Replace(doc, c.old, c.new, 1)
		if c.name == "blok" {
			want = strings.Replace(want, "|   # tekşiruv", "| # tekşiruv", 1)
		}
		if got := edit(t, doc, c.path, c.code); got != want {
			t.Errorf("%s:\n%s\nkutilgan:\n%s", c.name, got, want)
		}
		crlf := strings.ReplaceAll(doc, "\n", "\r\n")
		if got := edit(t, crlf, c.path, c.code); got != strings.ReplaceAll(want, "\n", "\r\n") {
			t.Errorf("%s (CRLF):\n%q", c.name, got)
		}
	}
}

func TestSet_NewKeyAndContainer(t *testing.T) {
	src := "kind: document\nname: A\n\n# oxiri\n\n"
	if got, want := edit(t, src, "on_open", "x := 1"), "kind: document\nname: A\n\n# oxiri\non_open: |\n  x := 1\n\n"; got != want {
		t.Errorf("yangi hodisa:\n%q", got)
	}
	got := edit(t, "name: A", "on_change/rows.on", "x := 1")
	if got != "name: A\non_change:\n  rows.on: |\n    x := 1\n" {
		t.Errorf("yangi xarita:\n%q", got)
	}
	if got = edit(t, got, "on_change/rows.on", ""); got != "name: A\n" {
		t.Errorf("böş qolgan on_change olib taşlanişi kerak:\n%q", got)
	}
	if got = edit(t, src, "on_open", ""); got != src {
		t.Errorf("yöq kalitni öçiriş faylni özgartirmaydi:\n%q", got)
	}
	out, err := Append([]byte(doc), "form_commands", "name", "calc", "script", "k := 1\n")
	if want := strings.Replace(doc, "    c := 3\n", "    c := 3\n- name: calc\n  script: |\n    k := 1\n", 1); err != nil || string(out) != want {
		t.Errorf("yangi buyruq: %v\n%s", err, out)
	}
	out, err = Append([]byte("name: A\n"), "based_on", "source", "Sale", "script_inline", "k := 1\n")
	if want := "name: A\nbased_on:\n  - source: Sale\n    script_inline: |\n      k := 1\n"; err != nil || string(out) != want {
		t.Errorf("yangi asos: %v\n%s", err, out)
	}
}

// Bölim izohi kalit qatorida bölsa ham oxirgi hodisa bilan birga yöqolmaydi; BOM esa fayl qayta yozilganda ham qoladi.
func TestSet_KeepsKeyCommentAndBOM(t *testing.T) {
	src := "name: A\non_change: # maydon hodisalari\n  item: |\n    x := 1\nheader: []\n"
	got := edit(t, src, "on_change/item", "")
	if want := "name: A\non_change: # maydon hodisalari\nheader: []\n"; got != want {
		t.Errorf("kalit izohi:\n%q", got)
	}
	if got = edit(t, got, "on_change/item", "x := 1"); got != src {
		t.Errorf("qayta qöşiş:\n%q", got)
	}
	// Bir qatorli yozuvning izohi va birinçi kalit bilan birga turgan BOM ham qoladi.
	if got = edit(t, "name: A\non_change: {item: \"x := 1\"} # izoh\nheader: []\n", "on_change/item", ""); got != "name: A\non_change: # izoh\nheader: []\n" {
		t.Errorf("bir qatorli bölim izohi:\n%q", got)
	}
	if got = edit(t, "\ufeffbefore_write: |\n  x := 1\nname: A\n", "before_write", ""); got != "\ufeffname: A\n" {
		t.Errorf("birinçi kalit:\n%q", got)
	}
	for _, src := range []string{"\ufeffname: A\non_change: {item: \"x := 1\"}\n", "\ufeffname: A\nbefore_write: |\n  x := 1\n"} {
		path := "on_change/item"
		if strings.Contains(src, "before_write") {
			path = "before_write"
		}
		if got := edit(t, src, path, "x := 2"); !strings.HasPrefix(got, "\ufeffname: A\n") || strings.Count(got, "\ufeff") != 1 || !strings.Contains(got, "x := 2") {
			t.Errorf("BOM:\n%q", got)
		}
	}
}

// Qatorlar böyiça almaştirib bölmaydigan yozuvda ham qolgan maʼlumot va izohlar yöqolmaydi.
func TestSet_Fallback(t *testing.T) {
	src := "# bosh\nname: A\non_change: {a: \"x := 1\", b: \"y := 2\"} # bir qatorda\nform_commands:\n  - script: \"z := 1\"\n    name: c\npost_question: \"m := 1\n  n := 2\"\n"
	for path, code := range map[string]string{"on_change/a": "q := 1\nr := 2", "on_change/c": "q := 1", "form_commands/0/script": "q := 1", "post_question": "q := 3", "on_change/b": ""} {
		out := edit(t, src, path, code)
		var got map[string]any
		if err := yaml.Unmarshal([]byte(out), &got); err != nil || !strings.Contains(out, "# bosh") || !strings.Contains(out, "# bir qatorda") {
			t.Errorf("%s: %v\n%s", path, err, out)
		}
		d, _ := parse([]byte(out))
		n, _ := Lookup(d.Content[0], strings.Split(path, "/"))
		if code == "" && n != nil || code != "" && (n == nil || n.Value != Text(code)) {
			t.Errorf("%s: matn yozilmadi\n%s", path, out)
		}
	}
}

func TestSet_Refuses(t *testing.T) {
	src := "name: A\nbase: &b\n  before_write: x\nw: &s |\n  a := 1\nbefore_delete: *s\n<<: *b\nheader: []\n"
	for _, p := range []string{"before_delete", "before_write", "w"} {
		if _, err := Set([]byte(src), []string{p}, "y := 1"); !errors.Is(err, ErrShared) {
			t.Errorf("%s: langarli matn rad etilişi kerak: %v", p, err)
		}
	}
	for _, p := range []string{"header", "header/0/script", "yoq/0/script"} {
		if _, err := Set([]byte(src), strings.Split(p, "/"), "y := 1"); err == nil {
			t.Errorf("%s: xato kutilgan edi", p)
		}
	}
}

// Repozitoriydagi hamma konfiguratsiya: har skriptni öz matni bilan almaştiriş faylni özgartirmaydi, yangi matn esa faqat öz
// joyiga tuşadi va izohlar yöqolmaydi.
func TestSet_RealConfigs(t *testing.T) {
	keys := map[string]bool{"script_inline": true, "before_write": true, "post_question": true, "before_delete": true, "before_unpost": true, "on_open": true}
	n := 0
	for _, dir := range []string{"../../configs", "../../packages"} {
		_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || filepath.Ext(p) != ".yaml" {
				return nil //nolint:nilerr // yöq papka
			}
			raw, _ := os.ReadFile(p)
			root, err := parse(raw)
			if err != nil {
				return nil //nolint:nilerr // xarita bölmagan fayl
			}
			var walk func(n *yaml.Node, path []string)
			walk = func(node *yaml.Node, path []string) {
				switch node.Kind {
				case yaml.MappingNode:
					for i := 0; i+1 < len(node.Content); i += 2 {
						walk(node.Content[i+1], append(path[:len(path):len(path)], node.Content[i].Value))
					}
				case yaml.SequenceNode:
					for i, c := range node.Content {
						walk(c, append(path[:len(path):len(path)], strconv.Itoa(i)))
					}
				case yaml.ScalarNode:
					if !keys[path[len(path)-1]] && !(len(path) > 1 && path[len(path)-2] == "on_change") || node.Style&yaml.LiteralStyle == 0 || !strings.HasSuffix(node.Value, "\n") {
						return
					}
					n++
					if out, err := Set(raw, path, node.Value); err != nil || string(out) != string(raw) {
						t.Errorf("%s %v: öz matni bilan fayl özgardi (%v)", p, path, err)
					}
					out, err := Set(raw, path, "zz := 1\nyy := 2\n")
					if err != nil || strings.Count(string(out), "\n") != strings.Count(string(raw), "\n")-strings.Count(strings.TrimRight(node.Value, "\n"), "\n")+1 {
						t.Errorf("%s %v: qatorlar soni kutilgandek emas (%v)", p, path, err)
					}
				}
			}
			walk(root.Content[0], nil)
			return nil
		})
	}
	if n < 50 {
		t.Errorf("tekşirilgan skriptlar kam: %d", n)
	}
}

// Qatorlar böyiça tahrir işlaydigan yana holatlar: fayl qayta yozilmaydi, izoh va tekislangan qiymatlar joyida qoladi.
func TestSet_InPlace(t *testing.T) {
	const pre = "name:   A   # tekis\n\n"
	for _, c := range []struct{ name, src, path, code, want string }{
		{"tab bilan boşlanadi", "on_open: |\n  a := 1\nx: 1\n", "on_open", "\tb := 1\nc := 2\n", "on_open: |2\n  \tb := 1\n  c := 2\nx: 1\n"},
		{"böş qatordan keyin tab", "x: 1\n", "on_open", "\n\tb := 1\n", "x: 1\non_open: |2\n\n  \tb := 1\n"},
		{"soni yozilgan blok", "on_open: |2\n    a := 1\n  b := 2\nx: 1\n", "on_open", "c := 3", "on_open: |\n  c := 3\nx: 1\n"},
		{"soni yozilgan blokni öçiriş", "on_change:\n  a: |2-\n      a := 1\n    b := 2\n  c: d\n", "on_change/a", "", "on_change:\n  c: d\n"},
		{"böş kalit", "on_open:\nx: 1\n", "on_open", "c := 3", "on_open: |\n  c := 3\nx: 1\n"},
		{"böş kalit, izohli", "on_open:   # keyin\nx: 1\n", "on_open", "c := 3", "on_open: | # keyin\n  c := 3\nx: 1\n"},
		{"böş kalit fayl oxirida", "x: 1\non_open:", "on_open", "c := 3", "x: 1\non_open: |\n  c := 3\n"},
		{"böş xarita", "on_change:\nx: 1\n", "on_change/a", "c := 3", "on_change:\n  a: |\n    c := 3\nx: 1\n"},
		{"oxirgisi öçadi, izoh qoladi", "on_change:\n  # narx qoidasi\n  a: \"b := 1\"\nx: 1\n", "on_change/a", "", "on_change:\n  # narx qoidasi\nx: 1\n"},
	} {
		if got := edit(t, pre+c.src, c.path, c.code); got != pre+c.want {
			t.Errorf("%s:\n%q\nkutilgan:\n%q", c.name, got, pre+c.want)
		}
	}
	out, err := Append([]byte(pre+"based_on:\nx: 1\n"), "based_on", "source", "Sale", "script_inline", "k := 1\n")
	if want := pre + "based_on:\n  - source: Sale\n    script_inline: |\n      k := 1\nx: 1\n"; err != nil || string(out) != want {
		t.Errorf("böş röyxat: %v\n%q", err, out)
	}
}

// Bir neça hujjatli faylda daraxtni qayta yoziş keyingi hujjatlarni yöqotardi; langarli ota tugun ostidagi matn ham umumiy.
func TestSet_NeverLoses(t *testing.T) {
	src := "name: A\non_change: {a: \"x := 1\"}\n---\nname: B\n"
	if out, err := Set([]byte(src), []string{"on_change", "a"}, "y := 1"); err == nil {
		t.Errorf("ikkinçi hujjat yöqolardi:\n%s", out)
	}
	src = "name: A\nform_commands: &c\n  - name: x\n    script: a := 1\nbase: *c\n"
	if out, err := Set([]byte(src), []string{"form_commands", "0", "script"}, "y := 1"); !errors.Is(err, ErrShared) {
		t.Errorf("langarli röyxat: %v\n%s", err, out)
	}
}

// Qatorlari CR yoki Unicode belgisi bilan tugagan fayl ham tahrirlanadi (yoki xato qaytadi), dastur yiqilmaydi.
func TestSet_OtherLineEnds(t *testing.T) {
	const src = "kind: document\nname: A\nnote: b # izoh\nbefore_write: |\n  a := 1\nbefore_delete: |\n  b := 2\n"
	for _, eol := range []string{"\r", "\u2028", "\u0085", "\r\n"} {
		for _, text := range []string{strings.ReplaceAll(src, "\n", eol), strings.Replace(src, "\n", eol, 3)} {
			for _, code := range []string{"c := 3", ""} {
				out, err := Set([]byte(text), []string{"before_write"}, code)
				if err != nil {
					continue
				}
				var v map[string]any
				if err := yaml.Unmarshal(out, &v); err != nil || v["name"] != "A" || v["before_delete"] == nil || (v["before_write"] != nil) != (code != "") {
					t.Errorf("%q, %q: %v %q", eol, code, err, out)
				}
			}
		}
	}
}
