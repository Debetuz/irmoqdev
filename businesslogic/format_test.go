package businesslogic

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestFormatScript(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"bloklar", "if a {\nx := 1\n      } else {\n   x = 2   \n }\n", "if a {\n  x := 1\n} else {\n  x = 2\n}\n"},
		{"bir qatorda ikki qavs", "movements.Cash.add({movement_kind: \"receipt\",\nqty: 1\n})\nx := 1", "movements.Cash.add({movement_kind: \"receipt\",\n  qty: 1\n})\nx := 1"},
		{"davom qatori", "x := a +\nb &&\nc\ny := 1", "x := a +\n  b &&\n  c\ny := 1"},
		{"davomdagi blok", "if a &&\nb {\nc()\n}", "if a &&\n  b {\n    c()\n  }"},
		{"funksiya", "f := func(x) {\nfor v in x {\nif v > 1 {\nreturn v\n}\n}\n}", "f := func(x) {\n  for v in x {\n    if v > 1 {\n      return v\n    }\n  }\n}"},
		{"köp qatorli matn", "if a {\nq := `SELECT\n      x   \n   FROM y`\n z := 1\n}", "if a {\n  q := `SELECT\n      x   \n   FROM y`\n  z := 1\n}"},
		{"köp qatorli izoh", "if a {\n/* bir\n      ikki */\n   b()\n}", "if a {\n  /* bir\n      ikki */\n  b()\n}"},
		{"matndagi qavs", "x := \"{[(\"\ny := '{' // }\nif a {\nb()\n}", "x := \"{[(\"\ny := '{' // }\nif a {\n  b()\n}"},
		{"tab usuli", "if a {\n\t\tb()\n\tif c {\n d()\n}\n}", "if a {\n\tb()\n\tif c {\n\t\td()\n\t}\n}"},
		{"törtlik probel", "if a {\n    b()\n        c()\n}", "if a {\n    b()\n    c()\n}"},
		{"CRLF", "if a {\r\nb()  \r\n}\r\n", "if a {\r\n  b()\r\n}\r\n"},
		{"böş qatorlar", "a := 1\n   \n\nb := 2", "a := 1\n\n\nb := 2"},
	} {
		got, err := FormatScript(c.in)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s:\n%q\nkutilgan\n%q", c.name, got, c.want)
		}
		if again, err := FormatScript(got); err != nil || again != got {
			t.Errorf("%s: ikkinçi tekislaş özgartirdi: %q %v", c.name, again, err)
		}
	}
	if _, err := FormatScript("if a {\n"); err == nil {
		t.Error("buzuq skript xato berişi kerak")
	}
}

// Repozitoriy konfiguratsiyalaridagi har skript tekislanadi: token'lar özgarmaydi (FormatScript özi tekşiradi) va
// ikkinçi tekislaş heç narsani özgartirmaydi.
func TestFormatScript_RepositoryScripts(t *testing.T) {
	n := 0
	check := func(where, src string) {
		if _, _, err := parseTengo(src); err != nil {
			return
		}
		out, err := FormatScript(src)
		if err != nil {
			t.Errorf("%s: %v", where, err)
			return
		}
		again, err := FormatScript(out)
		if err != nil || again != out {
			t.Errorf("%s: ikkinçi tekislaş özgartirdi: %v", where, err)
		}
		n++
	}
	var walk func(path string, node *yaml.Node)
	walk = func(path string, node *yaml.Node) {
		if node.Kind == yaml.ScalarNode && node.Style&yaml.LiteralStyle != 0 {
			check(path, node.Value)
		}
		for _, c := range node.Content {
			walk(path, c)
		}
	}
	for _, root := range []string{"../configs", "../examples", "../packages"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			switch {
			case strings.HasSuffix(path, ".tengo"):
				src, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				check(path, string(src))
			case strings.HasSuffix(path, ".yaml"):
				src, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				var doc yaml.Node
				if yaml.Unmarshal(src, &doc) == nil {
					walk(path, &doc)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if n < 100 {
		t.Errorf("tekşirilgan skript kam: %d", n)
	}
}
