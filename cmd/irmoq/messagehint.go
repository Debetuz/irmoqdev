package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/Debetuz/irmoqdev/internal/schemacheck"
	"github.com/Debetuz/irmoqdev/metadata"
)

// messageHint - nomlari bir neça tilda yozilgan konfiguratsiyada skript xabari bitta tilda qolgan bölsa, `irmoq check` maslahat
// beradi (Q2, 2027-01-02): boşqa tilda işlaydigan foydalanuvçi aynan xatoni tuşunmaydi. Xato emas: buyruq kodi özgarmaydi.
func messageHint(w io.Writer, reg *metadata.SchemaRegistry, dirs []string) {
	if reg == nil || !multilingual(reg) {
		return
	}
	fsys, err := schemacheck.DirFS(dirs...)
	if err != nil {
		return // skript tekşiruvi buni aytib bölgan
	}
	list := schemacheck.PlainMessages(fsys)
	if len(list) == 0 {
		return
	}
	shown := list[:min(len(list), 3)]
	more := ""
	if n := len(list) - len(shown); n > 0 {
		more = fmt.Sprintf(" va yana %d ta", n)
	}
	fmt.Fprintf(w, "MASLAHAT: nomlar bir neça tilda, %d ta xabar esa (reject, user_message, ask) bitta tilda: %s%s.\n", len(list), strings.Join(shown, ", "), more)
	fmt.Fprintln(w, "  Matn örniga til -> matn jadvalini bering, foydalanuvçi xabarni öz tilida köradi:")
	fmt.Fprintln(w, `    reject({ru: "...", "uz-Cyrl": "...", "uz-Latn": "...", en: "..."})`)
}

func multilingual(reg *metadata.SchemaRegistry) bool {
	langs := map[string]bool{}
	add := func(ls metadata.LocalizedString) {
		for l := range ls {
			langs[l] = true
		}
	}
	for _, c := range reg.Catalogs {
		add(c.Synonyms)
	}
	for _, d := range reg.Documents {
		add(d.Synonyms)
	}
	return len(langs) > 1
}
