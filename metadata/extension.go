package metadata

import (
	"sort"
	"strings"
)

// Hujjat kengaytmasi (2026-12-01, B40; 1C "расширение конфигурации" g'oyasi): asos konfiguratsiyaning
// hujjatini o'zgartirmasdan unga qo'shimcha o'tkazish mantig'ini qo'shadi. Masalan Savdo "Standart"
// nashri o'zgarmaydi, "Boshqaruv hisobi" nashri esa alohida papkada (overlay) hujjatlarga provodka
// qo'shadi:
//
//	kind: document_extension
//	name: SaleManagement
//	extends: Sale
//	post_ledgers: [Management]
//	script_inline: |
//	  for m in doc_movements { ... entries.Management.add({...}) }
//
// Kengaytma skripti asos skriptdan KEYIN, xuddi shu kontekstda (header, tabel qismlari, balances,
// query, constants, document_id, period) bajariladi va qo'shimcha `doc_movements` global'ini oladi:
// asos skript (va oldingi kengaytmalar) yozgan registr harakatlari. Shunday qilib provodkalar asos
// hisob-kitobidan (masalan FIFO tannarxidan) olinadi, takroran hisoblanmaydi. Kengaytmaning
// post_registers / post_ledgers / post_info_registers ro'yxatlari hujjatnikiga qo'shiladi (o'tkazishni
// bekor qilish ularni ham o'chiradi). Bir hujjatga bir nechta kengaytma - nom tartibida.
// Pay-as-you-go: `document_extension` fayli bo'lmasa hech narsa o'zgarmaydi.

// DocumentExtensionDef — hujjat kengaytmasi.
type DocumentExtensionDef struct {
	Name              string
	Extends           string
	PostRegisters     []string
	PostLedgers       []string
	PostInfoRegisters []string
	TengoScript       string
	// PrintForms - hujjatga qo'shiladigan bosma shakllar (2026-12-16, B55 taşqi kontur): asos hujjat fayli
	// o'zgarmaydi. Nomi hujjatning öz bosma shakllari bilan to'qnashmasligi kerak.
	rawPrintForms []rawPrintForm
}

type rawDocumentExtension struct {
	Kind              string         `yaml:"kind"`
	Name              string         `yaml:"name"`
	Extends           string         `yaml:"extends"`
	PostRegisters     []string       `yaml:"post_registers"`
	PostLedgers       []string       `yaml:"post_ledgers"`
	PostInfoRegisters []string       `yaml:"post_info_registers"`
	ScriptInline      string         `yaml:"script_inline"`
	PrintForms        []rawPrintForm `yaml:"print_forms"`
}

func parseDocumentExtension(el errorList, r rawDocumentExtension) *DocumentExtensionDef {
	if !checkObjectName(el, "name", "DocumentExtension", r.Name) {
		return nil
	}
	x := &DocumentExtensionDef{Name: r.Name, Extends: r.Extends, TengoScript: r.ScriptInline, rawPrintForms: r.PrintForms}
	if strings.TrimSpace(r.Extends) == "" {
		el.addf("extends", "DocumentExtension.%s: extends (kengaytiriladigan hujjat) berilmagan", r.Name)
	}
	if strings.TrimSpace(r.ScriptInline) == "" && len(r.PrintForms) == 0 {
		el.addf("script_inline", "DocumentExtension.%s: script_inline bo'sh (yoki print_forms bering)", r.Name)
	}
	if strings.TrimSpace(r.ScriptInline) == "" && len(r.PostRegisters)+len(r.PostLedgers)+len(r.PostInfoRegisters) > 0 {
		el.addf("script_inline", "DocumentExtension.%s: post_* ro'yxati bor, lekin script_inline bo'sh", r.Name)
	}
	x.PostRegisters = dedupStrings(el, "post_registers", "DocumentExtension."+r.Name, r.PostRegisters)
	x.PostLedgers = dedupStrings(el, "post_ledgers", "DocumentExtension."+r.Name, r.PostLedgers)
	x.PostInfoRegisters = dedupStrings(el, "post_info_registers", "DocumentExtension."+r.Name, r.PostInfoRegisters)
	return x
}

// applyDocumentExtensions — Parse'dan keyin, Link'dan oldin: kengaytmalarni hujjatlarga ulaydi
// (ro'yxatlar birlashtiriladi, takrorlar tashlanadi; skriptlar nom tartibida).
func applyDocumentExtensions(el errorList, reg *SchemaRegistry, exts map[string]*DocumentExtensionDef, fileOf map[string]string) {
	names := make([]string, 0, len(exts))
	for n := range exts {
		names = append(names, n)
	}
	sort.Strings(names)
	merge := func(dst []string, add []string) []string {
		for _, a := range add {
			dup := false
			for _, d := range dst {
				dup = dup || d == a
			}
			if !dup {
				dst = append(dst, a)
			}
		}
		return dst
	}
	for _, n := range names {
		x := exts[n]
		d, ok := reg.Documents[x.Extends]
		if !ok {
			el.withFile(fileOf[n]).addf("extends", "DocumentExtension.%s: Document.%s topilmadi", x.Name, x.Extends)
			continue
		}
		d.PostRegisters = merge(d.PostRegisters, x.PostRegisters)
		d.PostLedgers = merge(d.PostLedgers, x.PostLedgers)
		d.PostInfoRegisters = merge(d.PostInfoRegisters, x.PostInfoRegisters)
		if strings.TrimSpace(x.TengoScript) != "" {
			d.Extensions = append(d.Extensions, x)
		}
		if len(x.rawPrintForms) > 0 {
			xel := el.withFile(fileOf[n])
			pfs := parsePrintForms(xel, d.Name, x.rawPrintForms, d.HeaderFields, d.TabularSections, d.Numbering != nil)
			for _, pf := range pfs {
				dup := false
				for _, old := range d.PrintForms {
					dup = dup || strings.EqualFold(old.Name, pf.Name)
				}
				if dup {
					xel.addf("print_forms", "DocumentExtension.%s: Document.%s da %q bosma shakli allaqachon bor", x.Name, d.Name, pf.Name)
					continue
				}
				d.PrintForms = append(d.PrintForms, pf)
			}
		}
	}
}
