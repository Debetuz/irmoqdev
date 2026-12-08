package metadata

import (
	"fmt"
	"regexp"
	"strings"
)

// CommandPanelDef — forma buyruqlar paneli (0.31, Forma muharriri 2): tugmalar tartibi, yaşirinlari va "Ещё" menyusiga
// olinganlari. Kalitlar: save, post, unpost, mark, copy, attachments, history, list, cmd:<form_commands nomi>,
// print:<bosma şakl>, based_on:<hujjat>. Faqat taqdimot; ruxsat va holat (o'tkazilgan, belgilangan) baribir hal qiladi.
type CommandPanelDef struct {
	Order  []string
	Hidden []string
	More   []string
}

type rawCommandPanel struct {
	Order  []string `yaml:"order"`
	Hidden []string `yaml:"hidden"`
	More   []string `yaml:"more"`
}

var cmdKeyRe = regexp.MustCompile(`^(save|post|unpost|mark|copy|attachments|history|list|(cmd|print|based_on):[A-Za-z_][A-Za-z0-9_]*)$`)

func parseCommandPanel(el errorList, who string, raw *rawCommandPanel, formCommands []FormCommandDef, printForms []PrintFormDef) *CommandPanelDef {
	if raw == nil {
		return nil
	}
	cmds, prints := map[string]bool{}, map[string]bool{}
	for _, c := range formCommands {
		cmds[c.Name] = true
	}
	for _, p := range printForms {
		prints[p.Name] = true
	}
	check := func(key string, list []string) {
		seen := map[string]bool{}
		for i, k := range list {
			p := fmt.Sprintf("command_panel.%s[%d]", key, i)
			kind, name, _ := strings.Cut(k, ":")
			switch {
			case !cmdKeyRe.MatchString(k):
				el.addf(p, "%s: buyruq kaliti %q noma'lum (save, post, unpost, mark, copy, attachments, history, list, cmd:X, print:X, based_on:X)", who, k)
			case kind == "cmd" && !cmds[name]:
				el.addf(p, "%s: %q - form_commands'da bunday buyruq yo'q", who, k)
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
	return &CommandPanelDef{Order: raw.Order, Hidden: raw.Hidden, More: raw.More}
}
