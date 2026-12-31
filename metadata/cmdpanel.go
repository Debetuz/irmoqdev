package metadata

import (
	"fmt"
	"regexp"
	"strings"
)

// CommandPanelDef — forma buyruqlar paneli (0.31, Forma muharriri 2): tugmalar tartibi, yaşirinlari va "Ещё" menyusiga
// olinganlari. Kalitlar: save, post, post_close, unpost, mark, copy, attachments, history, structure, moves, list, cmd:<form_commands nomi>,
// print:<bosma şakl>, based_on:<hujjat>. Faqat taqdimot; ruxsat va holat (o'tkazilgan, belgilangan) baribir hal qiladi.
type CommandPanelDef struct {
	Order  []string
	Hidden []string
	More   []string
	// Titles — tugma matni (sinonim) shu formada: kalit -> {til: matn} (0.32; 1C buyruq "Заголовок"). Berilmasa -
	// obyekt sinonimi yoki standart matn.
	Titles map[string]LocalizedString
}

type rawCommandPanel struct {
	Order  []string                     `yaml:"order"`
	Hidden []string                     `yaml:"hidden"`
	More   []string                     `yaml:"more"`
	Titles map[string]map[string]string `yaml:"titles"`
}

// panelTitles — titles kalitlari (tartiblangan, check uçun) va sinonimlar.
func panelTitles(el errorList, who string, raw *rawCommandPanel) ([]string, map[string]LocalizedString) {
	if len(raw.Titles) == 0 {
		return nil, nil
	}
	keys := sortedKeys(raw.Titles)
	out := map[string]LocalizedString{}
	for _, k := range keys {
		if syn := parseSynonyms(el, "command_panel.titles."+k, who, raw.Titles[k]); syn != nil {
			out[k] = syn
		}
	}
	return keys, out
}

var cmdKeyRe = regexp.MustCompile(`^(save|post|post_close|unpost|mark|copy|attachments|history|structure|moves|list|(cmd|print|based_on|related):[A-Za-z_][A-Za-z0-9_]*)$`)

func parseCommandPanel(el errorList, who string, raw *rawCommandPanel, formCommands []FormCommandDef, printForms []PrintFormDef, related []RelatedDef) *CommandPanelDef {
	if raw == nil {
		return nil
	}
	cmds, prints := map[string]bool{}, map[string]bool{}
	for _, c := range formCommands {
		cmds[c.Name] = !c.NoButton
	}
	for _, p := range printForms {
		prints[p.Name] = true
	}
	rels := map[string]bool{}
	for _, r := range related {
		rels[r.Name] = true
	}
	check := func(key string, list []string) {
		seen := map[string]bool{}
		for i, k := range list {
			p := fmt.Sprintf("command_panel.%s[%d]", key, i)
			kind, name, _ := strings.Cut(k, ":")
			switch {
			case !cmdKeyRe.MatchString(k):
				el.addf(p, "%s: buyruq kaliti %q noma'lum (save, post, post_close, unpost, mark, copy, attachments, history, structure, moves, list, cmd:X, print:X, based_on:X, related:X)", who, k)
			case kind == "cmd" && !cmds[name]:
				el.addf(p, "%s: %q - form_commands'da bunday buyruq yo'q", who, k)
			case kind == "related" && !rels[name]:
				el.addf(p, "%s: %q - related'da bunday tugma yo'q", who, k)
			case kind == "print" && !prints[name]:
				el.addf(p, "%s: %q - bunday bosma şakl yo'q", who, k)
			case seen[k]:
				el.addf(p, "%s: %q takrorlangan", who, k)
			}
			seen[k] = true
		}
	}
	check("order", raw.Order)
	check("hidden", raw.Hidden)
	check("more", raw.More)
	tk, titles := panelTitles(el, who, raw)
	check("titles", tk)
	return &CommandPanelDef{Order: raw.Order, Hidden: raw.Hidden, More: raw.More, Titles: titles}
}

var journalCmdKeyRe = regexp.MustCompile(`^(create|(create|processor|report):[A-Za-z_][A-Za-z0-9_]*)$`)

// linkJournalPanel — jurnal buyruqlar paneli (0.31): create:<jurnal hujjati>, processor:<nom>/report:<nom> - jurnalning
// commands röyxatidagi buyruq, "create" - hujjat turlari köp bo'lganda bitta yaratiş röyxati.
func linkJournalPanel(el errorList, j *JournalDef, docs map[string]bool) *CommandPanelDef {
	raw := j.rawPanel
	if raw == nil {
		return nil
	}
	who := "Journal." + j.Name
	cmds := map[string]bool{}
	for _, c := range j.Commands {
		kind, name, _ := strings.Cut(c, ".")
		cmds[strings.ToLower(kind)+":"+name] = true
	}
	check := func(key string, list []string) {
		seen := map[string]bool{}
		for i, k := range list {
			p := fmt.Sprintf("command_panel.%s[%d]", key, i)
			kind, name, _ := strings.Cut(k, ":")
			switch {
			case !journalCmdKeyRe.MatchString(k):
				el.addf(p, "%s: buyruq kaliti %q noma'lum (create, create:<hujjat>, processor:<nom>, report:<nom>)", who, k)
			case kind == "create" && name != "" && !docs[name]:
				el.addf(p, "%s: %q - bu hujjat jurnalda yo'q", who, k)
			case (kind == "processor" || kind == "report") && !cmds[k]:
				el.addf(p, "%s: %q - jurnal commands röyxatida yo'q", who, k)
			case seen[k]:
				el.addf(p, "%s: %q takrorlangan", who, k)
			}
			seen[k] = true
		}
	}
	check("order", raw.Order)
	check("hidden", raw.Hidden)
	check("more", raw.More)
	tk, titles := panelTitles(el, who, raw)
	check("titles", tk)
	return &CommandPanelDef{Order: raw.Order, Hidden: raw.Hidden, More: raw.More, Titles: titles}
}
