package metadata

// Подбор (2026-12-07, P2): tabel qismiga ma'lumotnomadan ko'plab element tanlash - har biriga miqdor,
// yonida qoldiq va narx. Hujjat YAML'ida:
//
//	pick:
//	  - section: rows
//	    item: item              # tabel ustuni: ref: Catalog.X
//	    quantity: quantity      # tabel ustuni: decimal yoki int
//	    price: price            # ixtiyoriy: narx ustuni (decimal)
//	    price_from: price       # ixtiyoriy: Catalog.X rekviziti (decimal) - narx shundan olinadi
//	    balance: Stock.quantity # ixtiyoriy: qoldiq registri va resursi (registrda Catalog.X'ga o'lchov bo'lishi shart)
//
// Faqat interfeys: tanlangan qatorlar formaga qo'yiladi, saqlash odatdagidek.

import (
	"fmt"
	"strings"
)

// PickDef — bitta tabel qismi uchun подбор.
type PickDef struct {
	Section   string
	Item      string
	Quantity  string
	Price     string
	PriceFrom string
	Balance   string // "Registr.resurs"

	// Link'dan keyin:
	Catalog         string
	BalanceRegister string
	BalanceDim      string
	BalanceResource string
}

type rawPick struct {
	Section   string `yaml:"section"`
	Item      string `yaml:"item"`
	Quantity  string `yaml:"quantity"`
	Price     string `yaml:"price"`
	PriceFrom string `yaml:"price_from"`
	Balance   string `yaml:"balance"`
}

func parsePicks(el errorList, docName string, raw []rawPick) []PickDef {
	var out []PickDef
	seen := map[string]bool{}
	for i, rp := range raw {
		p := fmt.Sprintf("pick[%d]", i)
		if rp.Section == "" || rp.Item == "" || rp.Quantity == "" {
			el.addf(p, "Document.%s: pick: section, item va quantity majburiy", docName)
			continue
		}
		if seen[rp.Section] {
			el.addf(p, "Document.%s: pick: %q tabel qismi ikki marta", docName, rp.Section)
			continue
		}
		seen[rp.Section] = true
		out = append(out, PickDef{Section: rp.Section, Item: rp.Item, Quantity: rp.Quantity, Price: rp.Price,
			PriceFrom: rp.PriceFrom, Balance: rp.Balance})
	}
	return out
}

func findField(fields []FieldDef, name string) (FieldDef, bool) {
	for _, f := range fields {
		if f.Name == name {
			return f, true
		}
	}
	return FieldDef{}, false
}

// linkPicks — ustunlar, ma'lumotnoma rekviziti va qoldiq registrini tekshiradi (havolalar hal qilingandan keyin).
func linkPicks(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	for _, name := range sortedKeys(reg.Documents) {
		d := reg.Documents[name]
		fel := el.withFile(fileOf["Document."+name])
		for i := range d.Picks {
			pk := &d.Picks[i]
			p := fmt.Sprintf("pick[%d]", i)
			cols, ok := d.TabularSections[pk.Section]
			if !ok {
				fel.addf(p+".section", "Document.%s: pick: %q tabel qismi yo'q", name, pk.Section)
				continue
			}
			itemF, ok := findField(cols, pk.Item)
			cat, isCat := itemF.RefCatalog()
			if !ok || !isCat {
				fel.addf(p+".item", "Document.%s: pick: %s.%s ma'lumotnomaga havola ustuni bo'lishi kerak", name, pk.Section, pk.Item)
				continue
			}
			pk.Catalog = cat.Name
			if f, ok := findField(cols, pk.Quantity); !ok || (f.Type != TypeDecimal && f.Type != TypeInt64) {
				fel.addf(p+".quantity", "Document.%s: pick: %s.%s son (decimal/int) ustuni bo'lishi kerak", name, pk.Section, pk.Quantity)
			}
			if pk.Price != "" {
				if f, ok := findField(cols, pk.Price); !ok || f.Type != TypeDecimal {
					fel.addf(p+".price", "Document.%s: pick: %s.%s decimal ustun bo'lishi kerak", name, pk.Section, pk.Price)
				}
			}
			if pk.PriceFrom != "" {
				if pk.Price == "" {
					fel.addf(p+".price_from", "Document.%s: pick: price_from faqat price bilan", name)
				} else if f, ok := findField(cat.Attributes, pk.PriceFrom); !ok || f.Type != TypeDecimal {
					fel.addf(p+".price_from", "Document.%s: pick: Catalog.%s'da %q decimal rekviziti yo'q", name, cat.Name, pk.PriceFrom)
				}
			}
			if pk.Balance != "" {
				rn, res, ok := strings.Cut(pk.Balance, ".")
				rg, okR := reg.Registers[rn]
				if !ok || !okR || rg.Kind != KindBalance {
					fel.addf(p+".balance", "Document.%s: pick: balance %q - \"QoldiqRegistri.resurs\" bo'lishi kerak", name, pk.Balance)
					continue
				}
				if _, ok := findField(rg.Resources, res); !ok {
					fel.addf(p+".balance", "Document.%s: pick: Register.%s'da %q resursi yo'q", name, rn, res)
					continue
				}
				dim := ""
				for _, f := range rg.Dimensions {
					if c, ok := f.RefCatalog(); ok && c.Name == cat.Name {
						dim = f.Name
						break
					}
				}
				if dim == "" {
					fel.addf(p+".balance", "Document.%s: pick: Register.%s'da Catalog.%s'ga o'lchov yo'q", name, rn, cat.Name)
					continue
				}
				pk.BalanceRegister, pk.BalanceDim, pk.BalanceResource = rn, dim, res
			}
		}
	}
}
