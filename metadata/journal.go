package metadata

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Hujjatlar jurnali (2026-12-01; 1C журнал документов, OneBase `journals/`): bir nechta hujjat
// turini bitta ro'yxatda ko'rsatadi. Faqat interfeys: bazaga ta'siri yo'q,
// ruxsatlar har hujjat turi bo'yicha (ko'rish huquqi yo'q tur jurnalda ko'rinmaydi).
//
//	kind: journal
//	name: WarehouseDocs
//	synonyms: {ru: "Складские документы", ...}
//	documents: [Purchase, Transfer, WriteOff, Inventory]
//	columns: [warehouse]
//
// 1C "Банковские выписки" kabi jurnal (2026-12-06) - davr, filtrlar, hujjat turiga qarab ustun va
// pastida registr qoldig'i (kun boshidagi qoldiq / kirim / chiqim / kun oxiridagi qoldiq):
//
//	period: day                      # davr filtri (day - standart bugun, month - joriy oy)
//	filters: [cash_account]          # sarlavha maydonlari bo'yicha tanlov (hujjatda maydon bo'lmasa - u tur chiqmaydi)
//	columns:
//	  - counterparty                 # umumiy sarlavha maydoni
//	  - {name: income, synonyms: {ru: "Поступление"}, from: {CashIn: amount}}
//	  - {name: expense, synonyms: {ru: "Списание"}, from: {CashOut: amount}}
//	summary:
//	  register: Cash                 # balance turidagi registr
//	  resource: amount
//	  dimensions: {cash_account: cash_account}   # registr o'lchovi: jurnal filtri
//
// Jurnal formasi (2026-12-08):
//
//	date_only: true                  # sana ustunida vaqt ko'rsatilmaydi (bank ko'chirmasi kabi)
//	commands: [Processor.BankStatementImport, Report.CashFlow]   # asboblar panelidagi tugmalar
//
// Qat'iy shart (2026-12-20, 1C "Документы по банку" / "Документы по кассе"): jurnal faqat havola
// qilingan ma'lumotnoma rekviziti berilgan qiymatga teng hujjatlarni ko'rsatadi. Filtr tanlovi va
// jurnaldan yaratilgan hujjatning shu maydoni ham shu qiymat bilan cheklanadi:
//
//	where:
//	  cash_account: {kind: bank}     # sarlavha maydoni (ref: Catalog.X) -> {X rekviziti: qiymat}
//
// Asboblar panelida har hujjat turi uchun "yaratish" tugmasi chiqadi (turlar 5 tadan ko'p bo'lsa - ro'yxat);
// filtr maydoni tepada, tanlansa jurnal darhol yangilanadi va shu maydonning umumiy ustuni yashiriladi.
type JournalDef struct {
	Name      string
	Synonyms  LocalizedString
	Documents []string
	// Columns — umumiy ustunlar: hujjatlarning sarlavha maydonlari (qaysi hujjatda bo'lmasa — bo'sh).
	Columns []string
	// Cols — barcha ustunlar e'lon tartibida (umumiylar va hujjat turiga qarab olinadiganlar).
	Cols    []JournalColumn
	Filters []string
	// Where — qat'iy shart: sarlavha maydoni -> {ma'lumotnoma rekviziti: qiymat} (2026-12-20).
	Where   map[string]map[string]string
	Period  string // "" | day | month | all
	Summary *JournalSummary
	// DateOnly — sana ustunida vaqtsiz (2026-12-08).
	DateOnly bool
	// Commands — asboblar paneli tugmalari: "Processor.X" (ishlov oynasi) yoki "Report.X" (hisobot).
	Commands []string
	// CommandPanel — jurnal buyruqlar paneli (0.31): kalitlar create:<hujjat> (yaratiş tugmasi; turlar 5 tadan
	// köp bo'lsa - bitta "create" röyxati), processor:<nom>, report:<nom>.
	CommandPanel *CommandPanelDef
	rawPanel     *rawCommandPanel
}

// JournalColumn — jurnal ustuni. From bo'sh bo'lsa - umumiy sarlavha maydoni (Name);
// aks holda har hujjat turi uchun o'z maydoni (ro'yxatda yo'q tur uchun katak bo'sh).
type JournalColumn struct {
	Name     string
	Synonyms LocalizedString
	From     map[string]string
}

// JournalSummary — jurnal pastidagi qoldiq va aylanma (registr "qoldiq va aylanmalar" generatoridan).
type JournalSummary struct {
	Register   string
	Resource   string
	Dimensions map[string]string // registr o'lchovi -> jurnal filtri
}

// Jurnal davr turlari.
const (
	JournalPeriodDay   = "day"
	JournalPeriodMonth = "month"
	JournalPeriodAll   = "all" // davr maydonlari bor, lekin oçilganda böş: hamma hujjat körinadi
)

type rawJournal struct {
	Kind      string                       `yaml:"kind"`
	Name      string                       `yaml:"name"`
	Synonyms  map[string]string            `yaml:"synonyms"`
	Documents []string                     `yaml:"documents"`
	Columns   []rawJournalColumn           `yaml:"columns"`
	Filters   []string                     `yaml:"filters"`
	Where     map[string]map[string]string `yaml:"where"`
	Period    string                       `yaml:"period"`
	Summary   *rawJournalSummary           `yaml:"summary"`
	DateOnly  bool                         `yaml:"date_only"`
	Commands  []string                     `yaml:"commands"`
	// 0.31 buyruqlar paneli (cmdpanel.go, jurnal kalitlari)
	CommandPanel *rawCommandPanel `yaml:"command_panel"`
}

type rawJournalSummary struct {
	Register   string            `yaml:"register"`
	Resource   string            `yaml:"resource"`
	Dimensions map[string]string `yaml:"dimensions"`
}

// rawJournalColumn — ustun: oddiy matn (sarlavha maydoni nomi) yoki {name, synonyms, from}.
type rawJournalColumn struct {
	Name     string
	Synonyms map[string]string
	From     map[string]string
	mapped   bool
	badKey   string
}

// rawJournalColumnMap - ustunning xarita körinişi.
type rawJournalColumnMap struct {
	Name     string            `yaml:"name"`
	Synonyms map[string]string `yaml:"synonyms"`
	From     map[string]string `yaml:"from"`
}

func (c *rawJournalColumn) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		return n.Decode(&c.Name)
	}
	if n.Kind != yaml.MappingNode {
		return fmt.Errorf("jurnal ustuni matn yoki {name, synonyms, from} bo'lishi kerak")
	}
	var v rawJournalColumnMap
	for i := 0; i+1 < len(n.Content); i += 2 {
		switch k := n.Content[i].Value; k {
		case "name", "synonyms", "from":
		default:
			if c.badKey == "" {
				c.badKey = k
			}
		}
	}
	if err := n.Decode(&v); err != nil {
		return err
	}
	c.Name, c.Synonyms, c.From, c.mapped = v.Name, v.Synonyms, v.From, true
	return nil
}

func parseJournal(el errorList, rj rawJournal) *JournalDef {
	if !checkObjectName(el, "name", "Journal", rj.Name) {
		return nil
	}
	if len(rj.Documents) == 0 {
		el.addf("documents", "Journal.%s: kamida bitta hujjat bo'lishi kerak", rj.Name)
	}
	j := &JournalDef{Name: rj.Name, Synonyms: parseSynonyms(el, "synonyms", "Journal."+rj.Name, rj.Synonyms),
		Documents: rj.Documents, Filters: rj.Filters, Where: rj.Where, Period: rj.Period, DateOnly: rj.DateOnly, Commands: rj.Commands, rawPanel: rj.CommandPanel}
	switch rj.Period {
	case "", JournalPeriodDay, JournalPeriodMonth, JournalPeriodAll:
	default:
		el.addf("period", "Journal.%s: period day, month yoki all bo'lishi kerak (berilgani: %q)", rj.Name, rj.Period)
	}
	seen := map[string]bool{}
	for i, rc := range rj.Columns {
		p := fmt.Sprintf("columns[%d]", i)
		if rc.badKey != "" {
			el.addf(p, "Journal.%s: ustunda noma'lum kalit %q (name, synonyms, from)", rj.Name, rc.badKey)
		}
		if !identRe.MatchString(rc.Name) {
			el.addf(p, "Journal.%s: ustun nomi %q identifikator bo'lishi kerak", rj.Name, rc.Name)
			continue
		}
		if seen[rc.Name] {
			el.addf(p, "Journal.%s: ustun %q takrorlangan", rj.Name, rc.Name)
			continue
		}
		seen[rc.Name] = true
		col := JournalColumn{Name: rc.Name}
		if rc.mapped {
			col.Synonyms = parseSynonyms(el, p+".synonyms", "Journal."+rj.Name, rc.Synonyms)
			if len(rc.From) == 0 {
				// {name: x} - from'siz obyekt shakli ham umumiy maydon.
				col.From = nil
			} else {
				col.From = rc.From
			}
		}
		j.Cols = append(j.Cols, col)
		if col.From == nil {
			j.Columns = append(j.Columns, col.Name)
		}
	}
	if rs := rj.Summary; rs != nil {
		j.Summary = &JournalSummary{Register: rs.Register, Resource: rs.Resource, Dimensions: rs.Dimensions}
		if rs.Register == "" || rs.Resource == "" {
			el.addf("summary", "Journal.%s: summary uchun register va resource majburiy", rj.Name)
		}
	}
	return j
}

func linkJournals(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	for _, name := range sortedKeys(reg.Journals) {
		j := reg.Journals[name]
		fel := el.withFile(fileOf["Journal."+name])
		seen := map[string]bool{}
		for i, d := range j.Documents {
			if _, ok := reg.Documents[d]; !ok {
				fel.addf(fmt.Sprintf("documents[%d]", i), "Journal.%s: Document.%s topilmadi", name, d)
			}
			if seen[d] {
				fel.addf(fmt.Sprintf("documents[%d]", i), "Journal.%s: %s takrorlangan", name, d)
			}
			seen[d] = true
		}
		cmdSeen := map[string]bool{}
		for i, c := range j.Commands {
			p := fmt.Sprintf("commands[%d]", i)
			kind, obj, _ := strings.Cut(c, ".")
			ok := false
			switch kind {
			case "Processor":
				_, ok = reg.Processors[obj]
			case "Report":
				_, ok = reg.Reports[obj]
			default:
				fel.addf(p, "Journal.%s: buyruq %q - Processor.<nom> yoki Report.<nom> bo'lishi kerak", name, c)
				continue
			}
			if !ok {
				fel.addf(p, "Journal.%s: buyruq %q topilmadi", name, c)
			}
			if cmdSeen[c] {
				fel.addf(p, "Journal.%s: buyruq %q takrorlangan", name, c)
			}
			cmdSeen[c] = true
		}
		j.CommandPanel = linkJournalPanel(fel, j, seen)
		inJournal := func(d string) bool { return seen[d] }
		// headerIn — maydon jurnalning qaysi hujjatlarida bor (turi bilan).
		headerIn := func(field string) []FieldDef {
			var out []FieldDef
			for _, d := range j.Documents {
				if doc, ok := reg.Documents[d]; ok {
					if f, ok := doc.Header(field); ok {
						out = append(out, f)
					}
				}
			}
			return out
		}
		for i, c := range j.Cols {
			p := fmt.Sprintf("columns[%d]", i)
			if c.From == nil {
				if len(headerIn(c.Name)) == 0 {
					fel.addf(p, "Journal.%s: %q hech bir hujjatning sarlavha maydoni emas", name, c.Name)
				}
				continue
			}
			var first *FieldDef
			for _, d := range sortedKeys(c.From) {
				field := c.From[d]
				if !inJournal(d) {
					fel.addf(p+".from", "Journal.%s: %q ustuni: %s jurnal hujjatlari ro'yxatida yo'q", name, c.Name, d)
					continue
				}
				doc := reg.Documents[d]
				if doc == nil {
					continue
				}
				f, ok := doc.Header(field)
				if !ok {
					fel.addf(p+".from", "Journal.%s: %q ustuni: Document.%s'da %q sarlavha maydoni yo'q", name, c.Name, d, field)
					continue
				}
				if first == nil {
					ff := f
					first = &ff
				} else if !sameJournalType(*first, f) {
					fel.addf(p+".from", "Journal.%s: %q ustuni: maydonlar turi har xil (%s va %s)", name, c.Name, first.Type, f.Type)
				}
			}
		}
		linkJournalWhere(fel, reg, j)
		filterType := map[string]FieldDef{}
		for i, fl := range j.Filters {
			p := fmt.Sprintf("filters[%d]", i)
			fs := headerIn(fl)
			if len(fs) == 0 {
				fel.addf(p, "Journal.%s: filtr %q hech bir hujjatning sarlavha maydoni emas", name, fl)
				continue
			}
			switch fs[0].Type {
			case TypeRef, TypeEnum, TypeString, TypeBool:
			default:
				fel.addf(p, "Journal.%s: filtr %q turi %s - faqat ref, enum, string yoki bool", name, fl, fs[0].Type)
				continue
			}
			for _, f := range fs[1:] {
				if !sameJournalType(fs[0], f) {
					fel.addf(p, "Journal.%s: filtr %q hujjatlarda har xil turda", name, fl)
					break
				}
			}
			filterType[fl] = fs[0]
		}
		if s := j.Summary; s != nil && s.Register != "" && s.Resource != "" {
			r, ok := reg.Registers[s.Register]
			if !ok {
				fel.addf("summary.register", "Journal.%s: Register.%s topilmadi", name, s.Register)
				continue
			}
			if r.Kind != KindBalance {
				fel.addf("summary.register", "Journal.%s: Register.%s balance turida emas (qoldiq hisoblanmaydi)", name, s.Register)
			}
			if _, ok := r.Res(s.Resource); !ok {
				fel.addf("summary.resource", "Journal.%s: Register.%s'da %q resursi yo'q", name, s.Register, s.Resource)
			}
			dims := make([]string, 0, len(s.Dimensions))
			for k := range s.Dimensions {
				dims = append(dims, k)
			}
			sort.Strings(dims)
			for _, dim := range dims {
				fl := s.Dimensions[dim]
				df, ok := r.Dim(dim)
				if !ok {
					fel.addf("summary.dimensions", "Journal.%s: Register.%s'da %q o'lchovi yo'q", name, s.Register, dim)
					continue
				}
				ft, ok := filterType[fl]
				if !ok {
					fel.addf("summary.dimensions", "Journal.%s: %q o'lchovi uchun %q jurnal filtrlari (filters) ro'yxatida yo'q", name, dim, fl)
					continue
				}
				if !sameJournalType(df, ft) {
					fel.addf("summary.dimensions", "Journal.%s: %q o'lchovi va %q filtri turi mos emas", name, dim, fl)
				}
			}
		}
	}
}

// linkJournalWhere — `where:` sharti: maydon jurnalning HAR BIR hujjatida ma'lumotnomaga havola (bir xil),
// rekvizit o'sha ma'lumotnomada bor, enum bo'lsa qiymat ro'yxatda. Hujjatda maydon bo'lmasa, u jurnalda
// hech qachon ko'rinmas edi - bu xato (jim bo'sh ro'yxat o'rniga).
func linkJournalWhere(el errorList, reg *SchemaRegistry, j *JournalDef) {
	for _, field := range sortedKeys(j.Where) {
		p := "where." + field
		conds := j.Where[field]
		if len(conds) == 0 {
			el.addf(p, "Journal.%s: where.%s: kamida bitta rekvizit sharti kerak", j.Name, field)
			continue
		}
		var cat *CatalogDef
		ok := true
		for _, d := range j.Documents {
			doc, found := reg.Documents[d]
			if !found {
				continue
			}
			f, has := doc.Header(field)
			c, isCat := f.RefCatalog()
			if !has || !isCat {
				el.addf(p, "Journal.%s: where.%s: Document.%s'da bu maydon ma'lumotnomaga havola (ref: Catalog.X) emas", j.Name, field, d)
				ok = false
				continue
			}
			if cat == nil {
				cat = c
			} else if cat != c {
				el.addf(p, "Journal.%s: where.%s: hujjatlarda maydon har xil ma'lumotnomaga havola", j.Name, field)
				ok = false
			}
		}
		if !ok || cat == nil {
			continue
		}
		for _, attr := range sortedKeys(conds) {
			var af *FieldDef
			for i := range cat.Attributes {
				if cat.Attributes[i].Name == attr {
					af = &cat.Attributes[i]
				}
			}
			if af == nil {
				el.addf(p+"."+attr, "Journal.%s: where.%s: Catalog.%s'da %q rekviziti yo'q", j.Name, field, cat.Name, attr)
				continue
			}
			switch af.Type {
			case TypeEnum:
				if !slices.Contains(af.Values, conds[attr]) {
					el.addf(p+"."+attr, "Journal.%s: where.%s.%s: %q qiymati ro'yxatda yo'q (%s)", j.Name, field, attr, conds[attr], strings.Join(af.Values, ", "))
				}
			case TypeString, TypeBool:
			default:
				el.addf(p+"."+attr, "Journal.%s: where.%s.%s: rekvizit turi %s - faqat enum, string yoki bool", j.Name, field, attr, af.Type)
			}
		}
	}
}

// sameJournalType — jurnal ustuni/filtri uchun ikki maydon bir turdami (havola - bir xil obyektga).
func sameJournalType(a, b FieldDef) bool {
	if a.Type != b.Type {
		return false
	}
	if a.Type == TypeRef {
		return a.RefTarget == b.RefTarget
	}
	return true
}

// ParseJournalSpec — jurnal spetsifikatsiyasi (YAML yoki JSON) sxemadagi kabi tekşiriladi (0.31, Konfigurator jurnal
// formasi muharririning jonli körinişi). Sxemaga qo'şilmaydi.
func ParseJournalSpec(reg *SchemaRegistry, data []byte) (*JournalDef, error) {
	var errs SchemaErrors
	el := errorList{errs: &errs}
	var rj rawJournal
	if err := yaml.Unmarshal(data, &rj); err != nil {
		return nil, SchemaErrors{{Msg: "jurnal: " + err.Error()}}
	}
	j := parseJournal(el, rj)
	if j != nil {
		r2 := *reg
		r2.Journals = map[string]*JournalDef{j.Name: j}
		linkJournals(el, &r2, map[string]string{})
	}
	if len(errs) > 0 {
		return nil, sortErrors(errs)
	}
	return j, nil
}
