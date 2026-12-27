package businesslogic

import (
	"strings"
	"testing"

	"github.com/d5/tengo/v2"
	"github.com/d5/tengo/v2/token"
)

// Ma'lumotnoma Tengo'ning o'ziga mos: hamma builtin tavsiflangan, kalit so'zlar haqiqiy, matnda qöş nuqta yöq.
func TestLangRef_MatchesTengo(t *testing.T) {
	known := map[string]bool{}
	for _, it := range LangRef {
		if it.Kind == "builtin" {
			known[it.Name] = true
		}
	}
	for _, f := range tengo.GetAllBuiltinFunctions() {
		if !known[f.Name] {
			t.Errorf("builtin %q tavsiflanmagan", f.Name)
		}
	}
	for _, k := range TengoKeywords {
		if token.Lookup(k) == token.Ident && k != "true" && k != "false" && k != "undefined" {
			t.Errorf("%q Tengo kalit so'zi emas", k)
		}
	}
	text, err := LangRefText("")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "..add") || strings.Contains(line, "..set") {
			t.Errorf("qöş nuqta: %s", line)
		}
	}
}
