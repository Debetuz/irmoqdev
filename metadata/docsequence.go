package metadata

import (
	"regexp"
	"slices"
	"strings"
)

// Hujjat natijasi hujjatlar tartibiga bog'liqmi (0.59): ketma-ketlikni tiklaş navbatiga (api/repost.go) faqat şundaylari
// kiradi. Kassa va bank hujjati bog'liq emas: qoldig'i yig'indi, uni qayta ötkaziş natijasini özgartirmaydi, kun içidagi
// vaqt aniq kiritilmagan bölsa esa rad etilişi mumkin.
//
// Registrga YOZIŞI eʼlondan maʼlum (post_registers), nimani ÖQIŞI esa faqat skriptda. Şuning uçun skript, kengaytmalar va
// ulangan modullar matni köriladi (izohlarsiz), şubha bölsa hujjat navbatda qoladi: ortiqça qayta ötkaziş faqat vaqt oladi, tuşib
// qolgan hujjat esa eskirgan tannarx bilan jimgina qolardi. Hujjatdagi `sequence: true|false` şu xulosani almaştiradi.

var (
	scriptImportRe = regexp.MustCompile(`\bimport\(\s*"([^"]+)"\s*\)`)
	// Provodka qoldig'i (uning ketma-ketligi kuzatilmaydi), sörovda provodka yoki registr nomi özgaruvçidan yiğilgani.
	scriptAnyReadRe = regexp.MustCompile(`\bledger_balances\b|(?i:\bLedger\.\w|\b(?:Register|Ledger)\.["` + "`" + `])`)
	// Registr özgaruvçi nom bilan tanlangan: `balances[n].get(...)`; modulda butun `balances` boşqa nomda keladi.
	scriptRegQueryRe = regexp.MustCompile(`(?i)\bRegister\.(\w*)(?:\.\w+\s*\(\s*(&)?)?`)
	scriptDynReadRe  = regexp.MustCompile(`\bbalances\s*\[|\]\s*\.\s*(?:get|list)\s*\(`)
	scriptInfoRe     = regexp.MustCompile(`(?i)\bInfoRegister\.(\w*)`)
)

// writesOrdered - hujjat tartibga bog'liq registrga yozadi (SequenceRule); şunday registr nomi yoki "".
func (d *DocumentDef) writesOrdered() string {
	for _, r := range d.postRegs {
		if on, _ := r.SequenceRule(); on {
			return r.Name
		}
	}
	return ""
}

// OrderDependent - hujjat ketma-ketlikni tiklaşda qayta ötkazilişi kerakmi.
func (d *DocumentDef) OrderDependent(reg *SchemaRegistry) bool {
	if d.writesOrdered() != "" {
		return true
	}
	if d.Sequence != nil {
		return *d.Sequence
	}
	if d.ClosesPeriod {
		return true
	}
	all := d.postingText(reg)
	if scriptAnyReadRe.MatchString(all) || scriptDynReadRe.MatchString(all) {
		return true
	}
	for name, r := range reg.Registers {
		if on, _ := r.SequenceRule(); on && regexp.MustCompile(`(?i)\b`+regexp.QuoteMeta(name)+`\b`).MatchString(all) {
			return true
		}
	}
	return false
}

// SequenceScope - hujjat turi öz guruhidan (RegisterDef.SequenceBy) taşqari nimaga boğliq.
type SequenceScope struct {
	All  bool            // hamma narsaga: provodka qoldig'i, nomi özgaruvçidagi registr, davr yopiş
	Regs map[string]bool // butunligiça: registr nomi yoki "InfoRegister.X"
}

// SequenceScopes - tartibga boğliq hujjat turlari uçun SequenceScope; nil - heç bir registrda `sequence_by` yöq.
//
// Hujjat özi yozgan registrda faqat öz guruhini öqiydi - bu `sequence_by` eʼlonining şarti. Qolgan yöllar matndan
// aniqlanadi: sörov (guruh filtri tekşirilmaydi, şuning uçun butun registr), özi yozmaydigan tartibga boğliq registr va
// navbatdagi boşqa hujjat yozadigan oddiy yoki maʼlumot registri (masalan oxirgi tannarx): natija şu orqali boşqa guruhga
// ötadi, şuning uçun yozuvçi ham, öquvçi ham bitta boğlanişga kiradi.
func (reg *SchemaRegistry) SequenceScopes() map[string]SequenceScope {
	grouped := false
	for _, r := range reg.Registers {
		grouped = grouped || len(r.SequenceBy) > 0
	}
	if !grouped {
		return nil
	}
	out := map[string]SequenceScope{}
	writers := map[string][]string{} // oddiy registr yoki maʼlumot registri -> yozadigan hujjatlar
	for name, d := range reg.Documents {
		if !d.OrderDependent(reg) {
			continue
		}
		out[name] = SequenceScope{Regs: map[string]bool{}}
		for _, r := range d.postRegs {
			if on, _ := r.SequenceRule(); !on {
				writers[r.Name] = append(writers[r.Name], name)
			}
		}
		for _, r := range d.PostInfoRegisterDefs() {
			writers["InfoRegister."+r.Name] = append(writers["InfoRegister."+r.Name], name)
		}
	}
	ordered := map[string]*regexp.Regexp{}
	for name, r := range reg.Registers {
		if on, _ := r.SequenceRule(); on {
			ordered[name] = regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(name) + `\b`)
		}
	}
	linked := map[string]bool{}
	for name, sc := range out {
		d := reg.Documents[name]
		text := d.postingText(reg)
		sc.All = d.ClosesPeriod || d.writesOrdered() == "" && d.Sequence != nil || scriptAnyReadRe.MatchString(text) || scriptDynReadRe.MatchString(text)
		for r, re := range ordered {
			if !slices.ContainsFunc(d.postRegs, func(p *RegisterDef) bool { return p.Name == r }) && re.MatchString(text) {
				sc.Regs[r] = true
			}
		}
		query := func(re *regexp.Regexp, prefix string) {
			for _, m := range re.FindAllStringSubmatch(text, -1) {
				if m[1] == "" { // nomi özgaruvçidan
					sc.All = true
					continue
				}
				for r := range ordered {
					if prefix == "" && strings.EqualFold(r, m[1]) {
						sc.Regs[r] = true
					}
				}
				for w := range writers {
					if strings.EqualFold(w, prefix+m[1]) {
						sc.Regs[w], linked[w] = true, true
					}
				}
			}
		}
		query(scriptRegQueryRe, "")
		query(scriptInfoRe, "InfoRegister.")
		out[name] = sc
	}
	for w := range linked {
		for _, name := range writers[w] {
			out[name].Regs[w] = true
		}
	}
	return out
}

// postingText - ötkaziş skripti, kengaytmalar va ulangan modullar matni, izohlarsiz.
func (d *DocumentDef) postingText(reg *SchemaRegistry) string {
	own := []string{d.TengoScript}
	for _, x := range d.Extensions {
		own = append(own, x.TengoScript)
	}
	mods := importedModules(reg, own)
	return stripComments(strings.Join(append(own, mods...), "\n"))
}

// ReadsCurrentByQuery - skript tartibga bog'liq registrning JORIY qoldig'ini sörov bilan öqiydimi (sanasi yöq yoki NULL,
// harakatlar jadvalining özi); registr nomi yoki "". Bunday hujjatni sanagaça tiklab bölmaydi: sörov keyingi davrni ham
// köradi, `balances` esa yöq (posting/upto.go).
func (d *DocumentDef) ReadsCurrentByQuery(reg *SchemaRegistry) string {
	for _, m := range scriptRegQueryRe.FindAllStringSubmatch(d.postingText(reg), -1) {
		if m[2] != "" {
			continue
		}
		if m[1] == "" {
			return "?" // nomi özgaruvçidan
		}
		for name, r := range reg.Registers {
			if on, _ := r.SequenceRule(); on && strings.EqualFold(name, m[1]) {
				return name
			}
		}
	}
	return ""
}

// stripComments - Tengo izohlarini olib taşlaydi (izohdagi registr nomi hali öqiş emas); satr içidagi `//` qoladi.
func stripComments(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '"' || c == '`' || c == '\'':
			j := i + 1
			for j < len(s) && s[j] != c {
				if s[j] == '\\' && c != '`' {
					j++
				}
				j++
			}
			j = min(j+1, len(s))
			b.WriteString(s[i:j])
			i = j - 1
		case strings.HasPrefix(s[i:], "//"):
			for i < len(s) && s[i] != '\n' {
				i++
			}
			b.WriteByte('\n')
		case strings.HasPrefix(s[i:], "/*"):
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				return b.String()
			}
			i += end + 3
			b.WriteByte(' ')
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// importedModules - skriptlar ulagan modullar matni, modul içidagi import'lar bilan.
func importedModules(reg *SchemaRegistry, scripts []string) []string {
	var out []string
	seen := map[string]bool{}
	for queue := scripts; len(queue) > 0; queue = queue[1:] {
		for _, m := range scriptImportRe.FindAllStringSubmatch(queue[0], -1) {
			if text, ok := reg.Modules[m[1]]; ok && !seen[m[1]] {
				seen[m[1]] = true
				out = append(out, text)
				queue = append(queue, text)
			}
		}
	}
	return out
}
