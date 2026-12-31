package metadata

import (
	"hash"
	"regexp"
	"strings"
)

// Ötkazilmaydigan hujjat turi (0.59, A4; 1C «Проведение: Запретить»). Hujjat ötkazilganda heç narsa özgarmasa, interfeys
// ötkaziş tugmalari va "Qoralama" belgisini körsatmaydi: foydalanuvçi maʼnosiz qadamni bajarmaydi.
//
// Xulosa eʼlondan çiqadi: harakat, skript, davr yopiş, taşqi çaqiruv, kelişuv, kassir ekrani yöq VA konfiguratsiyaning heç
// bir faylida şu hujjatning `posted` maydoniga qaralmaydi. Ikkinçi şart mavjud konfiguratsiyalar uçun: harakatsiz "Buyurtma"
// ötkazilgan bölsagina hisobotga kiradigan bölsa, tugma yöqolişi hisobotni böşatib qöyardi. Şubha bölsa tugma qoladi.
// `posting: true|false` xulosani almaştiradi; `posting: false` ni server ham rad etadi (api, requirePostable).

// schemaTexts - sxema xeşiga yozilayotgan hamma narsani (YAML, skript, modul) matn sifatida ham yig'adi.
type schemaTexts struct {
	hash.Hash
	texts []string
}

func (s *schemaTexts) Write(p []byte) (int, error) {
	s.texts = append(s.texts, string(p))
	return s.Hash.Write(p)
}

var postedWordRe = regexp.MustCompile(`(?i)posted`)

// setPostable - barça hujjatlar uçun Postable; ziddiyatli `posting: false` - sxema xatosi.
func setPostable(el errorList, fileOf map[string]string, reg *SchemaRegistry, texts []string) {
	var posted []string // `posted` uçraydigan matnlar
	for _, t := range texts {
		if postedWordRe.MatchString(t) {
			posted = append(posted, t)
		}
	}
	for _, name := range sortedKeys(reg.Documents) {
		d := reg.Documents[name]
		why := d.postingEffect()
		if d.Posting != nil {
			d.Postable = *d.Posting
			if why != "" && !d.Postable {
				el.withFile(fileOf["Document."+name]).addf("posting", "Document.%s: posting: false bölmaydi - hujjatda %s bor", name, why)
			}
			continue
		}
		d.Postable = why != "" || d.HasPostScript() || d.PostQuestion != "" || readsPosted(reg, name, posted)
	}
}

// postingEffect - ötkaziş nimani özgartirişi eʼlonning özidan maʼlum bölgan kalit; "" - yöq.
func (d *DocumentDef) postingEffect() string {
	switch { // kengaytma röyxatlari hujjatnikiga qöşib bölingan (applyDocumentExtensions)
	case len(d.PostRegisters) > 0:
		return "post_registers"
	case len(d.PostLedgers) > 0:
		return "post_ledgers"
	case len(d.PostInfoRegisters) > 0:
		return "post_info_registers"
	case len(d.PostCalcRegisters) > 0:
		return "post_calc_registers"
	case d.ClosesPeriod:
		return "closes_period"
	case d.PostExternal != nil:
		return "post_external"
	case d.Approval != nil:
		return "approval"
	case d.Pos != nil:
		return "pos"
	case d.BeforeUnpost != "":
		return "before_unpost"
	}
	return ""
}

// HasPostScript - ötkazişda skript bajariladi: hujjatniki yoki kengaytmasiniki.
func (d *DocumentDef) HasPostScript() bool {
	if strings.TrimSpace(d.TengoScript) != "" {
		return true
	}
	for _, x := range d.Extensions {
		if strings.TrimSpace(x.TengoScript) != "" {
			return true
		}
	}
	return false
}

// readsPosted - matnlardan birida hujjat nomi yoki unga havola orqali `posted` (`o.memo.posted`) uçraydi; matnlar - `posted` borlari.
func readsPosted(reg *SchemaRegistry, name string, texts []string) bool {
	if len(texts) == 0 {
		return false
	}
	words := map[string]bool{}
	collect := func(fs []FieldDef) {
		for _, f := range fs {
			if t, ok := f.RefDocument(); ok && t != nil && t.Name == name {
				words[regexp.QuoteMeta(f.Name)+`\s*\.\s*posted`] = true
			}
		}
	}
	for _, d := range reg.Documents {
		collect(d.HeaderFields)
		for _, sec := range d.TabularSections {
			collect(sec)
		}
	}
	for _, c := range reg.Catalogs {
		collect(c.Attributes)
	}
	alts := append([]string{regexp.QuoteMeta(name)}, sortedKeys(words)...)
	re := regexp.MustCompile(`(?i)\b(?:` + strings.Join(alts, "|") + `)\b`)
	for _, t := range texts {
		if re.MatchString(t) {
			return true
		}
	}
	return false
}
