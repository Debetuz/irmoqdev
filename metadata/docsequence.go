package metadata

import (
	"regexp"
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
	scriptDynReadRe = regexp.MustCompile(`\bbalances\s*\[|\]\s*\.\s*(?:get|list)\s*\(`)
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
	own := []string{d.TengoScript}
	for _, x := range d.Extensions {
		own = append(own, x.TengoScript)
	}
	mods := importedModules(reg, own)
	all := stripComments(strings.Join(append(own, mods...), "\n"))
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
