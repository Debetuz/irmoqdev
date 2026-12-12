package metadata

import (
	"fmt"
	"strings"
)

// Tez kiritiş ekrani (K2, 2026-12-12; docs/kassa_plan.md, docs/pos_screen.md). Tabel qismli hujjat uçun
// kassir ekrani `#/pos/<Hujjat>`: skaner yoki qidiruv bilan qator qoşiş, miqdor, jami, tölov va ötkaziş.
// Ekran faqat interfeys: hujjat odatdagidek saqlanadi va ötkaziladi (on_change, formula, post_external,
// bosma şakl - hujjatniki). Pay-as-you-go: `pos:` bo'lmasa hech narsa özgarmaydi.
//
//	pos:
//	  section: rows
//	  item: item                 # qatordagi ma'lumotnoma havolasi
//	  quantity: quantity         # qatordagi decimal
//	  price: price               # ixtiyoriy - on_change (rows.item) to'ldiradi
//	  amount: amount             # ixtiyoriy - qatordagi summa (formula)
//	  total: total               # ixtiyoriy - sarlavhadagi jami (formula), bo'lmasa amount yiğindisi
//	  payments: [cash, card]     # sarlavhadagi decimal tölov maydonlari
//	  head: [terminal]           # ekranda körinadigan sarlavha maydonlari
//	  barcode: {register: Barcodes, code: barcode, item: item}   # ixtiyoriy: ştrix-kod -> tovar
//	  print: receipt             # ixtiyoriy: ötkazilgaç oçiladigan bosma şakl

// PosDef - `pos:` bölimi.
type PosDef struct {
	Section  string
	Item     string
	Quantity string
	Price    string
	Amount   string
	Total    string
	Payments []string
	Head     []string
	Barcode  *PosBarcode
	Print    string
}

// PosBarcode - ştrix-kod ma'lumot registri: Code (matn) -> Item (havola).
type PosBarcode struct {
	Register string
	Code     string
	Item     string
}

type rawPos struct {
	Section  string   `yaml:"section"`
	Item     string   `yaml:"item"`
	Quantity string   `yaml:"quantity"`
	Price    string   `yaml:"price"`
	Amount   string   `yaml:"amount"`
	Total    string   `yaml:"total"`
	Payments []string `yaml:"payments"`
	Head     []string `yaml:"head"`
	Barcode  *struct {
		Register string `yaml:"register"`
		Code     string `yaml:"code"`
		Item     string `yaml:"item"`
	} `yaml:"barcode"`
	Print string `yaml:"print"`
}

func fieldIn(fields []FieldDef, name string) (FieldDef, bool) {
	for _, f := range fields {
		if f.Name == name {
			return f, true
		}
	}
	return FieldDef{}, false
}

func parsePos(el errorList, doc string, rp *rawPos, header []FieldDef, sections map[string][]FieldDef) *PosDef {
	if rp == nil {
		return nil
	}
	p := &PosDef{Section: rp.Section, Item: rp.Item, Quantity: rp.Quantity, Price: rp.Price, Amount: rp.Amount,
		Total: rp.Total, Payments: rp.Payments, Head: rp.Head, Print: strings.TrimSpace(rp.Print)}
	pre := "Document." + doc + ": pos"
	rows, ok := sections[p.Section]
	if !ok {
		el.addf("pos.section", "%s: tabel qismi %q yo'q", pre, p.Section)
		return p
	}
	need := func(path, name string, want DataType, required bool) {
		if name == "" {
			if required {
				el.addf(path, "%s: %s majburiy", pre, path)
			}
			return
		}
		f, ok := fieldIn(rows, name)
		switch {
		case !ok:
			el.addf(path, "%s: %q - %s qatoridagi maydon emas", pre, name, p.Section)
		case f.Type != want:
			el.addf(path, "%s: %q turi %s bo'lişi kerak", pre, name, want)
		}
	}
	need("pos.item", p.Item, TypeRef, true)
	need("pos.quantity", p.Quantity, TypeDecimal, true)
	need("pos.price", p.Price, TypeDecimal, false)
	need("pos.amount", p.Amount, TypeDecimal, false)
	if f, ok := fieldIn(rows, p.Item); ok && f.Type == TypeRef && !strings.HasPrefix(f.RefTarget, "Catalog.") {
		el.addf("pos.item", "%s: %q ma'lumotnomaga havola bo'lişi kerak", pre, p.Item)
	}
	if p.Total != "" {
		if f, ok := fieldIn(header, p.Total); !ok || f.Type != TypeDecimal {
			el.addf("pos.total", "%s: %q - sarlavhadagi decimal maydon bo'lişi kerak", pre, p.Total)
		}
	}
	if len(p.Payments) == 0 {
		el.addf("pos.payments", "%s: kamida bitta tölov maydoni kerak", pre)
	}
	for i, name := range p.Payments {
		if f, ok := fieldIn(header, name); !ok || f.Type != TypeDecimal {
			el.addf(fmt.Sprintf("pos.payments[%d]", i), "%s: %q - sarlavhadagi decimal maydon bo'lişi kerak", pre, name)
		}
	}
	for i, name := range p.Head {
		if _, ok := fieldIn(header, name); !ok {
			el.addf(fmt.Sprintf("pos.head[%d]", i), "%s: %q sarlavha maydoni emas", pre, name)
		}
	}
	if rp.Barcode != nil {
		p.Barcode = &PosBarcode{Register: rp.Barcode.Register, Code: rp.Barcode.Code, Item: rp.Barcode.Item}
		if p.Barcode.Register == "" || p.Barcode.Code == "" || p.Barcode.Item == "" {
			el.addf("pos.barcode", "%s: barcode - {register, code, item} hammasi kerak", pre)
		}
	}
	return p
}

// linkPos - ştrix-kod registri, uning maydonlari va bosma şakl mavjudliği.
func linkPos(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	for _, name := range sortedKeys(reg.Documents) {
		d := reg.Documents[name]
		p := d.Pos
		if p == nil {
			continue
		}
		fel := el.withFile(fileOf["Document."+name])
		pre := "Document." + name + ": pos"
		if p.Print != "" {
			found := false
			for _, pf := range d.PrintForms {
				if pf.Name == p.Print {
					found = true
				}
			}
			if !found {
				fel.addf("pos.print", "%s: bosma şakl %q yo'q", pre, p.Print)
			}
		}
		b := p.Barcode
		if b == nil || b.Register == "" {
			continue
		}
		ir, ok := reg.InformationRegisters[b.Register]
		if !ok {
			fel.addf("pos.barcode.register", "%s: ma'lumot registri %q yo'q", pre, b.Register)
			continue
		}
		all := append(append([]FieldDef{}, ir.Dimensions...), ir.Fields...)
		if f, ok := fieldIn(all, b.Code); !ok || f.Type != TypeString {
			fel.addf("pos.barcode.code", "%s: %s.%s - matn maydon bo'lişi kerak", pre, b.Register, b.Code)
		}
		itemF, _ := fieldIn(d.TabularSections[p.Section], p.Item)
		if f, ok := fieldIn(all, b.Item); !ok || f.Type != TypeRef || f.RefTarget != itemF.RefTarget {
			fel.addf("pos.barcode.item", "%s: %s.%s - %s ga havola bo'lişi kerak", pre, b.Register, b.Item, itemF.RefTarget)
		}
	}
}
