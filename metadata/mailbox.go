package metadata

import (
	"strconv"
	"strings"
)

// Kiruvçi poçta qutilari (2026-12-18, POP3/IMAP). `kind: app` da:
//
//	mailboxes:
//	  - name: orders
//	    synonyms: {ru: "Заказы по почте"}
//
// Işlov skripti `mail.receive("orders")` bilan xatlarni öqiydi. Sxema faqat NOMNI e'lon qiladi; server, protokol,
// login va parol örnatişga xos - administrator sozlamasida (bazada, `${env:NOM}` ham). http_endpoints bilan bir xil
// tamoyil: parol na konfiguratsiyada, na skriptda körinadi.

// MailboxDef - bitta nomli poçta qutisi.
type MailboxDef struct {
	Name     string
	Synonyms LocalizedString
}

func parseMailboxes(el errorList, raw []rawOutboxEndpoint) []MailboxDef {
	var out []MailboxDef
	seen := map[string]bool{}
	for i, r := range raw {
		name := strings.TrimSpace(r.Name)
		path := "mailboxes[" + strconv.Itoa(i) + "]"
		if !oneCSourceNameRe.MatchString(name) {
			el.addf(path+".name", "App: mailboxes[%d].name %q - lotin harf bilan boshlanadigan identifikator bo'lishi kerak (masalan orders)", i, r.Name)
			continue
		}
		if seen[strings.ToLower(name)] {
			el.addf(path+".name", "App: mailboxes: %q nomi takrorlanmoqda", name)
			continue
		}
		seen[strings.ToLower(name)] = true
		out = append(out, MailboxDef{Name: name, Synonyms: parseSynonyms(el, path+".synonyms", "App", r.Synonyms)})
	}
	return out
}

// Mailbox - e'lon qilingan poçta qutisi (katta-kiçik harfga sezgir emas); yöq bölsa nil.
func (r *SchemaRegistry) Mailbox(name string) *MailboxDef {
	if r == nil || r.App == nil {
		return nil
	}
	for i := range r.App.Mailboxes {
		if strings.EqualFold(r.App.Mailboxes[i].Name, name) {
			return &r.App.Mailboxes[i]
		}
	}
	return nil
}

// Mailboxes - e'lon qilingan barça poçta qutilari.
func (r *SchemaRegistry) Mailboxes() []MailboxDef {
	if r == nil || r.App == nil {
		return nil
	}
	return r.App.Mailboxes
}
