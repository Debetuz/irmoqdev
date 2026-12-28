package uitest

import (
	"os"
	"strings"
	"testing"
)

// Jurnal davri tanlovi (Codex 7-qism, 9-topilma): böş qiymat sana maydonlarini yaşiradi - nomi ham şuni aytadi («Davr
// filtrisiz»), "dan - gaça" emas; `all` da maydonlar bor va böş.
func TestUI_JournalPeriodNames(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		writeJournal(t, dir, "NoPeriod", "documents: [Receipt]\nfilters: [supplier]\n")
		writeJournal(t, dir, "AllDays", "documents: [Receipt]\nfilters: [supplier]\nperiod: all\n")
	})
	p := newPage(t, a.url)
	for name, dates := range map[string]string{"NoPeriod": "0", "AllDays": "2"} {
		p.open("/#/journal/" + name)
		p.until(name+": sana maydonlari "+dates+" ta va böş", `location.hash.endsWith(`+js(name)+`) && !!document.querySelector("main .list-filter") &&
		  (() => { const d = [...document.querySelectorAll("main .list-filter input[type=date]")]; return d.length === `+dates+` && d.every((x) => !x.value); })()`)
	}
	for lang, want := range map[string]string{"ru": "без фильтра по периоду", "uz-Cyrl": "давр фильтрисиз", "uz-Latn": "davr filtrisiz", "en": "no period filter"} {
		b, err := os.ReadFile("../../api/ui/i18n/" + lang + ".json")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), `"cfg.lf.period_none": "`+want+`"`) {
			t.Errorf("%s: böş davr tanlovining nomi %q emas", lang, want)
		}
	}
}
