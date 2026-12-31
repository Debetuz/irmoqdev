package businesslogic

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// B52: skriptga kodda qo'shiladigan har global til ma'lumotnomasida tavsiflangan bo'lishi shart
// (OneBase langref to'liqlik testi kabi) - aks holda Konfigurator avtoto'ldirishi uni bilmaydi.
func TestLangRefComplete(t *testing.T) {
	known := map[string]bool{}
	for _, it := range LangRef {
		if it.Kind == "global" {
			known[it.Name] = true
		}
		if it.Doc["ru"] == "" || it.Doc["uz-Cyrl"] == "" || it.Signature == "" && it.Kind != "keyword" {
			t.Errorf("%s (%s): tavsif yoki imzo bo'sh", it.Name, it.Kind)
		}
	}
	files, _ := filepath.Glob("*.go")
	addRe := regexp.MustCompile(`\.Add\("(\w+)"`)
	listRe := regexp.MustCompile(`(?m)^\s*\{"(\w+)", `)
	mapRe := regexp.MustCompile(`map\[string\]interface\{\}\{([^}]*)\}`)
	keyRe := regexp.MustCompile(`"(\w+)":`)
	found := map[string]string{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || f == "langref.go" || f == "snippets.go" { // namunalar - global emas, TestSnippets tekşiradi
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src := string(data)
		for _, m := range addRe.FindAllStringSubmatch(src, -1) {
			found[m[1]] = f
		}
		for _, m := range listRe.FindAllStringSubmatch(src, -1) {
			found[m[1]] = f
		}
		for _, m := range mapRe.FindAllStringSubmatch(src, -1) {
			if strings.Contains(m[1], "UserFunction") || strings.Contains(m[1], "Constructor") || strings.Contains(m[1], "emit") {
				for _, k := range keyRe.FindAllStringSubmatch(m[1], -1) {
					found[k[1]] = f
				}
			}
		}
	}
	if len(found) < 20 {
		t.Fatalf("global'lar topilmadi (%d) - test qidiruvi eskirgan", len(found))
	}
	for name, f := range found {
		if !known[name] {
			t.Errorf("%s: %q global'i LangRef'da tavsiflanmagan (businesslogic/langref.go)", f, name)
		}
	}
}
