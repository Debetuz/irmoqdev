package metadata

import (
	"fmt"
	"strings"
)

// Funksional opsiyalar (2026-12-12; 1C "Функциональные опции" va УК "Еще больше возможностей" namunasi).
// Opsiya - bool konstanta + `feature:` bölimi:
//
//	- name: use_characteristics
//	  type: bool
//	  default: false
//	  feature:
//	    section: Sales                       # bölim (subsystem) - "Еще больше возможностей" sahifasida guruh
//	    group: {ru: "Товары", en: "Goods"}   # bölim içidagi kiçik sarlavha
//	    help: {ru: "Учет характеристик ..."} # "?" yordam matni
//	    hides: [Catalog.Characteristics, Document.Sale.rows.characteristic]
//
// Opsiya öçiq bo'lsa `hides` dagi obyekt va maydonlar INTERFEYSDAN yaşiriladi (/metadata ularni bermaydi):
// menyu, qidiruv, "Создать", formalar. Maʼlumot öçirilmaydi, bu ruxsat ham emas (API ularni rad etmaydi) -
// skript `constants.<nom>` orqali mantiqni özgartiradi. Yaşiriladigan maydon ixtiyoriy (optional), bool yoki
// hisoblanadigan (formula) bo'lişi şart - aks holda yaşirilgan majburiy maydon saqlaşni buzadi.
// Register.Nom.ölçov va Report.Nom.ustun (0.58) - jurnal, qoldiq va hisobot ustuni; bu yerda ixtiyoriylik şart emas,
// çunki ular qölda kiritilmaydi. Yaşirilgan maydon şu manbali hisobot filtrida ham körinmaydi.
// Opsiya eʼlon qilinmagan konfiguratsiyada hech narsa özgarmaydi.

// FeatureDef - konstantaning `feature:` bölimi.
type FeatureDef struct {
	Section string // bölim (SubsystemDef.Name), bo'sh - "Общие"
	Group   LocalizedString
	Help    LocalizedString
	Hides   []FeatureHide
}

// FeatureHide - opsiya öçiq bo'lganda yaşiriladigan obyekt yoki maydon.
type FeatureHide struct {
	Kind    string // Catalog, Document, Register, ...
	Object  string
	Section string // hujjat tabel qismi (maydon uçun, ixtiyoriy)
	Field   string // bo'sh - butun obyekt
	Raw     string // YAML'dagi yozuv
}

type rawFeature struct {
	Section string            `yaml:"section"`
	Group   map[string]string `yaml:"group"`
	Help    map[string]string `yaml:"help"`
	Hides   []string          `yaml:"hides"`
}

// featureObjectKinds - butunlay yaşirsa bo'ladigan obyekt turlari.
var featureObjectKinds = map[string]bool{
	"Catalog": true, "Document": true, "Register": true, "InformationRegister": true, "AccountingRegister": true,
	"ChartOfAccounts": true, "Report": true, "Dashboard": true, "Processor": true, "Task": true, "Journal": true,
}

// featureFieldKinds - maydonini yaşirsa bo'ladigan obyekt turlari.
var featureFieldKinds = map[string]bool{"Catalog": true, "Document": true, "Register": true, "InformationRegister": true, "Report": true}

func parseFeature(el errorList, path, owner string, rf *rawFeature) *FeatureDef {
	if rf == nil {
		return nil
	}
	fd := &FeatureDef{Section: strings.TrimSpace(rf.Section),
		Group: parseSynonyms(el, path+".group", owner, rf.Group),
		Help:  parseSynonyms(el, path+".help", owner, rf.Help)}
	for i, h := range rf.Hides {
		p := fmt.Sprintf("%s.hides[%d]", path, i)
		parts := strings.Split(strings.TrimSpace(h), ".")
		if len(parts) < 2 || len(parts) > 4 || !featureObjectKinds[parts[0]] {
			el.addf(p, "%s: %q - kutilgan shakl Kind.Nom, Catalog.Nom.maydon, Document.Nom[.tabel_qismi].maydon, Register.Nom.ölçov, InformationRegister.Nom.ölçov yoki Report.Nom.ustun", owner, h)
			continue
		}
		fh := FeatureHide{Kind: parts[0], Object: parts[1], Raw: h}
		switch len(parts) {
		case 3:
			fh.Field = parts[2]
		case 4:
			fh.Section, fh.Field = parts[2], parts[3]
		}
		if fh.Field != "" && !featureFieldKinds[fh.Kind] {
			el.addf(p, "%s: %q - maydonni faqat Catalog, Document, Register, InformationRegister va Report da yaşiriş mumkin", owner, h)
			continue
		}
		if fh.Section != "" && fh.Kind != "Document" {
			el.addf(p, "%s: %q - tabel qismi faqat Document da", owner, h)
			continue
		}
		fd.Hides = append(fd.Hides, fh)
	}
	return fd
}

// checkFeatures - opsiya bool konstantada, bölim va `hides` dagi obyekt/maydonlar mavjud, yaşiriladigan
// maydon ixtiyoriy (bool, formula). Link'dan keyin (obyektlar hal qilingan).
func checkFeatures(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	for _, c := range reg.Constants {
		fd := c.Feature
		if fd == nil {
			continue
		}
		owner := "Constant." + c.Field.Name
		fel := el.withFile(fileOf[owner])
		if c.Field.Type != TypeBool {
			fel.addf("feature", "%s: feature faqat bool konstantada bo'ladi", owner)
			continue
		}
		if fd.Section != "" && reg.Subsystems[fd.Section] == nil {
			fel.addf("feature.section", "%s: bölim %q topilmadi", owner, fd.Section)
		}
		for i, h := range fd.Hides {
			if msg := reg.checkFeatureHide(h); msg != "" {
				fel.addf(fmt.Sprintf("feature.hides[%d]", i), "%s: %q - %s", owner, h.Raw, msg)
			}
		}
	}
}

func (reg *SchemaRegistry) checkFeatureHide(h FeatureHide) string {
	var exists bool
	var fields []FieldDef
	switch h.Kind {
	case "Catalog":
		c := reg.Catalogs[h.Object]
		exists = c != nil
		if exists {
			fields = c.Attributes
		}
	case "Document":
		d := reg.Documents[h.Object]
		exists = d != nil
		if exists {
			fields = d.HeaderFields
			if h.Section != "" {
				sec, ok := d.TabularSections[h.Section]
				if !ok {
					return fmt.Sprintf("tabel qismi %q topilmadi", h.Section)
				}
				fields = sec
			}
		}
	case "Register":
		r := reg.Registers[h.Object]
		if r != nil && h.Field != "" {
			for _, f := range r.Dimensions {
				if f.Name == h.Field {
					return ""
				}
			}
			return "ölçov topilmadi"
		}
		exists = r != nil
	case "InformationRegister":
		ir := reg.InformationRegisters[h.Object]
		if ir != nil && h.Field != "" {
			for _, f := range append(append([]FieldDef{}, ir.Dimensions...), ir.Fields...) {
				if f.Name != h.Field {
					continue
				}
				// Qölda yoziladigan registrda majburiy maydon yaşirilsa formani saqlab bölmaydi; recorder: true da
				// qatorni faqat hujjat skripti yozadi.
				if !ir.Recorder && !f.Optional && f.Type != TypeBool {
					return "majburiy maydonni yaşirib bo'lmaydi (registr recorder: true yoki maydon optional: true bo'lişi kerak)"
				}
				return ""
			}
			return "maydon topilmadi"
		}
		exists = ir != nil
	case "AccountingRegister":
		exists = reg.AccountingRegisters[h.Object] != nil
	case "ChartOfAccounts":
		exists = reg.ChartsOfAccounts[h.Object] != nil
	case "Report":
		if reg.Reports[h.Object] != nil {
			return "" // ustun - checkFeatureReports da (sörov ustunlari keyin maʼlum böladi)
		}
	case "Dashboard":
		exists = reg.Dashboards[h.Object] != nil
	case "Processor":
		exists = reg.Processors[h.Object] != nil
	case "Task":
		exists = reg.Tasks[h.Object] != nil
	case "Journal":
		exists = reg.Journals[h.Object] != nil
	}
	if !exists {
		return "obyekt topilmadi"
	}
	if h.Field == "" {
		return ""
	}
	for _, f := range fields {
		if f.Name == h.Field {
			if !f.Optional && f.Type != TypeBool && f.Formula == nil {
				return "majburiy maydonni yaşirib bo'lmaydi (optional: true, bool yoki formula bo'lişi kerak)"
			}
			return ""
		}
	}
	return "maydon topilmadi"
}

// checkFeatureReports - yaşiriladigan hisobot ustuni mavjudmi (resolveQueryReports dan keyin).
func checkFeatureReports(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	for _, c := range reg.Features() {
		owner := "Constant." + c.Field.Name
		for i, h := range c.Feature.Hides {
			r := reg.Reports[h.Object]
			if h.Kind != "Report" || h.Field == "" || r == nil {
				continue
			}
			if _, ok := r.Field(h.Field); !ok {
				el.withFile(fileOf[owner]).addf(fmt.Sprintf("feature.hides[%d]", i), "%s: %q - ustun topilmadi", owner, h.Raw)
			}
		}
	}
}

// Features - opsiya eʼlon qilingan konstantalar (eʼlon tartibida).
func (r *SchemaRegistry) Features() []ConstantDef {
	var out []ConstantDef
	for _, c := range r.Constants {
		if c.Feature != nil {
			out = append(out, c)
		}
	}
	return out
}
