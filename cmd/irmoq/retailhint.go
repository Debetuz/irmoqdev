package main

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
)

// retailHint - dastur çakana savdo yoki kassaga öxşasa (soha, hujjat nomlari), lekin yadrodagi kassa
// mexanizmlari va tayyor paketlar işlatilmasa - `irmoq check` maslahat beradi (2026-12-12). SI agent yoki
// dasturçi öz fiskal integratsiyasini noldan yozmasin: yadroda pos: va post_external:, packages/ da tayyor
// fiscal va kassa bor. Xato emas: buyruq kodi özgarmaydi.
func retailHint(w io.Writer, reg *metadata.SchemaRegistry) {
	if reg == nil {
		return
	}
	retail := false
	if reg.App != nil {
		switch reg.App.Category {
		case "savdo", "umumiy_ovqatlanish", "tibbiyot":
			retail = true
		}
		for _, p := range reg.App.Packages {
			if p == "kassa" || p == "fiscal" {
				return // tayyor paket ulangan
			}
		}
	}
	hasPos, hasExternal := false, false
	looks := ""
	for _, name := range slices.Sorted(maps.Keys(reg.Documents)) {
		d := reg.Documents[name]
		if d.Pos != nil {
			hasPos = true
		}
		if d.PostExternal != nil {
			hasExternal = true
		}
		if looks == "" && retailLike(name, d.Synonyms) {
			looks = name
		}
	}
	if hasPos && hasExternal {
		return
	}
	if !retail && looks == "" {
		return
	}
	why := "hujjat " + looks
	if looks == "" {
		why = "soha: " + reg.App.Category // retail - faqat App bor bo'lganda true
	}
	fmt.Fprintf(w, "MASLAHAT: dastur çakana savdo yoki kassaga öxşaydi (%s). IRMOQ'da tayyor qismlar bor:\n", why)
	if !hasPos {
		fmt.Fprintln(w, "  - yadro: hujjatda pos: - kassir ekrani (ştrix-kod, tölov, qaytim), qarang docs/kassa.md")
	}
	if !hasExternal {
		fmt.Fprintln(w, "  - yadro: hujjatda post_external: - ötkazişdan oldin fiskal çek (ЭСФ, markirovka ham), qarang docs/kassa.md")
	}
	fmt.Fprintln(w, "  - packages/fiscal: fiskal provayder adapterlari (Saraf Fiscal, test); packages/kassa: tayyor kassa")
	fmt.Fprintln(w, "    ulaş: app.yaml -> packages: [kassa]. Öz fiskal integratsiyasini yozişdan oldin şularni körib çiqing.")
}

func retailLike(name string, syn metadata.LocalizedString) bool {
	words := []string{"receipt", "pos", "kassa", "cashier", "retail", "çek", "chek"}
	n := strings.ToLower(name)
	for _, w := range words {
		if n == w || strings.HasPrefix(n, w) || strings.HasSuffix(n, w) {
			return true
		}
	}
	for _, v := range syn {
		l := strings.ToLower(v)
		for _, w := range []string{"чек", "касс", "розниц", "чакана", "kassa", "çek"} {
			if strings.Contains(l, w) {
				return true
			}
		}
	}
	return false
}
