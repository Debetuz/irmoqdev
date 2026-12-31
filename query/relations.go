package query

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// typ — resolver'dagi tur: storage turi + (havola bo'lsa) qaysi obyektga ishora qilishi (havola bo'ylab o'tish va solishtirish uchun).
type typ struct {
	storage.ColType
	refKind string // "catalog" | "document" | "chart" | "" (havola emas)
	refName string
	// json — ПВХ xususiyatlari ustuni (PostgreSQL'da JSONB): SQL'da matnga keltiriladi (2026-12-07; aks holda
	// PostgreSQL satr ustuniga qo'yiladigan COLLATE "C" jsonb'da xato beradi).
	json bool
}

func plain(k storage.ValueKind) typ { return typ{ColType: storage.ColType{Kind: k}} }

func refTyp(kind, name string) typ {
	return typ{ColType: storage.ColType{Kind: storage.ValUUID}, refKind: kind, refName: name}
}

func (t typ) String() string {
	if t.refKind != "" {
		return "ref(" + t.refKind + "." + t.refName + ")"
	}
	return t.ColType.String()
}

type column struct {
	name string
	t    typ
}

// relation — so'rovda manba bo'lib kela oladigan jadvalning mantiqiy tavsifi: ustunlar (tizim ustunlari bilan) va tur.
type relation struct {
	plan   storage.PlanTable // Alias bo'sh — manba qo'shilganda to'ldiriladi
	label  string            // xatolarda: "Catalog.Items"
	cols   []column
	byName map[string]int // kichik harfli nom -> cols indeksi
}

func newRelation(kind, name, section, label string) *relation {
	return &relation{plan: storage.PlanTable{Kind: kind, Name: name, Section: section}, label: label, byName: map[string]int{}}
}

func (r *relation) add(name string, t typ) {
	r.byName[strings.ToLower(name)] = len(r.cols)
	r.cols = append(r.cols, column{name: name, t: t})
}

func (r *relation) addField(f metadata.FieldDef) { r.add(f.Name, fieldTyp(f)) }

func (r *relation) col(name string) (column, bool) {
	i, ok := r.byName[strings.ToLower(name)]
	if !ok {
		return column{}, false
	}
	return r.cols[i], true
}

func (r *relation) colNames() string {
	names := make([]string, len(r.cols))
	for i, c := range r.cols {
		names[i] = c.name
	}
	return strings.Join(names, ", ")
}

// fieldTyp — metadata maydonini so'rov turiga aylantiradi (havola — UUID + nishon; enum — string).
func fieldTyp(f metadata.FieldDef) typ {
	switch f.Type {
	case metadata.TypeString, metadata.TypeEnum:
		return plain(storage.ValString)
	case metadata.TypeInt64:
		return plain(storage.ValInt)
	case metadata.TypeDecimal:
		return typ{ColType: storage.ColType{Kind: storage.ValDecimal, Precision: f.Precision, Scale: f.Scale}}
	case metadata.TypeBool:
		return plain(storage.ValBool)
	case metadata.TypeTimestamp:
		return plain(storage.ValTimestamp)
	case metadata.TypeRef:
		if _, ok := f.RefChartOfCharacteristics(); ok {
			return typ{ColType: storage.ColType{Kind: storage.ValString}, json: true} // JSON matn (ПВХ xususiyatlari)
		}
		if c, ok := f.RefCatalog(); ok {
			return refTyp("catalog", c.Name)
		}
		if d, ok := f.RefDocument(); ok {
			return refTyp("document", d.Name)
		}
		if c, ok := f.RefChartOfAccounts(); ok {
			return refTyp("chart", c.Name)
		}
	}
	return plain(storage.ValUUID)
}

// schemaIndex — sxema obyektlarini katta-kichik harfga sezgir bo'lmagan qidirish (loyiha qoidasi: nomlar registrga sezgir emas).
type schemaIndex struct {
	reg                                                       *metadata.SchemaRegistry
	catalogs, documents, registers, infoRegs, ledgers, charts map[string]string
	datasets                                                  map[string]string // 0.30 BI-1
	cache                                                     map[string]*relation
}

func newSchemaIndex(reg *metadata.SchemaRegistry) *schemaIndex {
	return &schemaIndex{
		reg:       reg,
		catalogs:  lowerNames(reg.Catalogs),
		documents: lowerNames(reg.Documents),
		registers: lowerNames(reg.Registers),
		infoRegs:  lowerNames(reg.InformationRegisters),
		ledgers:   lowerNames(reg.AccountingRegisters),
		charts:    lowerNames(reg.ChartsOfAccounts),
		datasets:  lowerNames(reg.Datasets),
		cache:     map[string]*relation{},
	}
}

// lowerNames — obyekt nomlarining kichik harfli ko'rinishi -> asl nom.
func lowerNames[V any](m map[string]V) map[string]string {
	out := make(map[string]string, len(m))
	for n := range m {
		out[strings.ToLower(n)] = n
	}
	return out
}

func sortedValues(m map[string]string) string {
	out := make([]string, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	sort.Strings(out)
	if len(out) == 0 {
		return "(yo'q)"
	}
	return strings.Join(out, ", ")
}

// relationFor — FROM yo'lidan (Catalog.X, Document.X.rows, …) jadval tavsifini topadi. Virtual jadvallar (4-bosqich) hali yo'q.
func (ix *schemaIndex) relationFor(path []string) (*relation, error) {
	kind := strings.ToLower(path[0])
	need := func(min, max int, form string) error {
		if len(path) < min || len(path) > max {
			return fmt.Errorf("%s shaklida yozilishi kerak (%q ko'rsatilgan)", form, strings.Join(path, "."))
		}
		return nil
	}
	pick := func(m map[string]string, label string) (string, error) {
		if len(path) < 2 {
			return "", fmt.Errorf("%s.<nom> shaklida yozilishi kerak (%q ko'rsatilgan)", label, path[0])
		}
		n, ok := m[strings.ToLower(path[1])]
		if !ok {
			return "", fmt.Errorf("%s.%s topilmadi (mavjud: %s)", label, path[1], sortedValues(m))
		}
		return n, nil
	}
	virtual := func() error {
		return fmt.Errorf("%q — noma'lum virtual jadval yoki noto'g'ri yozuv (Register.X.Balance/Turnover, InfoRegister.X.SliceLast qavs bilan)", strings.Join(path, "."))
	}

	switch kind {
	case "catalog":
		if err := need(2, 2, "Catalog.<nom>"); err != nil {
			return nil, err
		}
		n, err := pick(ix.catalogs, "Catalog")
		if err != nil {
			return nil, err
		}
		return ix.catalog(n), nil
	case "document":
		if err := need(2, 3, "Document.<nom>[.<tabel qismi>]"); err != nil {
			return nil, err
		}
		n, err := pick(ix.documents, "Document")
		if err != nil {
			return nil, err
		}
		if len(path) == 2 {
			return ix.document(n), nil
		}
		def := ix.reg.Documents[n]
		for _, sec := range def.TabularOrder {
			if strings.EqualFold(sec, path[2]) {
				return ix.section(n, sec), nil
			}
		}
		return nil, fmt.Errorf("Document.%s.%s topilmadi (tabel qismlari: %s)", n, path[2], strings.Join(def.TabularOrder, ", "))
	case "register":
		n, err := pick(ix.registers, "Register")
		if err != nil {
			return nil, err
		}
		if len(path) > 2 {
			return nil, virtual()
		}
		return ix.register(n), nil
	case "inforegister":
		n, err := pick(ix.infoRegs, "InfoRegister")
		if err != nil {
			return nil, err
		}
		if len(path) > 2 {
			return nil, virtual()
		}
		return ix.infoRegister(n), nil
	case "ledger":
		n, err := pick(ix.ledgers, "Ledger")
		if err != nil {
			return nil, err
		}
		if len(path) > 2 {
			return nil, virtual()
		}
		return ix.ledger(n), nil
	case "chart":
		if err := need(2, 2, "Chart.<nom>"); err != nil {
			return nil, err
		}
		n, err := pick(ix.charts, "Chart")
		if err != nil {
			return nil, err
		}
		return ix.chart(n), nil
	case "dataset": // 0.30 BI-1: nusxa jadvali (jonli dataset addSource'da içki so'rov bo'ladi)
		if err := need(2, 2, "Dataset.<nom>"); err != nil {
			return nil, err
		}
		n, err := pick(ix.datasets, "Dataset")
		if err != nil {
			return nil, err
		}
		return ix.dataset(n), nil
	}
	return nil, fmt.Errorf("noma'lum manba turi %q (Catalog, Document, Register, InfoRegister, Ledger, Chart, Dataset)", path[0])
}

// relationForRef — havola bo'ylab o'tishda nishon jadval.
func (ix *schemaIndex) relationForRef(kind, name string) (*relation, error) {
	switch kind {
	case "catalog":
		return ix.catalog(name), nil
	case "document":
		return ix.document(name), nil
	case "chart":
		return ix.chart(name), nil
	}
	return nil, fmt.Errorf("havola turi %q noma'lum", kind)
}

func (ix *schemaIndex) cached(key string, build func() *relation) *relation {
	if r, ok := ix.cache[key]; ok {
		return r
	}
	r := build()
	ix.cache[key] = r
	return r
}

func (ix *schemaIndex) catalog(name string) *relation {
	return ix.cached("catalog:"+name, func() *relation {
		def := ix.reg.Catalogs[name]
		r := newRelation("catalog", name, "", "Catalog."+name)
		r.add("id", refTyp("catalog", name))
		for _, f := range def.Attributes {
			r.addField(f)
		}
		r.add("version", plain(storage.ValInt))
		r.add("deleted", plain(storage.ValBool))
		r.add("created_at", plain(storage.ValTimestamp))
		r.add("updated_at", plain(storage.ValTimestamp))
		return r
	})
}

func (ix *schemaIndex) document(name string) *relation {
	return ix.cached("document:"+name, func() *relation {
		def := ix.reg.Documents[name]
		r := newRelation("document", name, "", "Document."+name)
		r.add("id", refTyp("document", name))
		for _, f := range def.HeaderFields {
			r.addField(f)
		}
		if def.Numbering != nil {
			r.add("number", plain(storage.ValString))
		}
		r.add(metadata.DocumentDateColumn, plain(storage.ValTimestamp)) // hujjat sanasi (2026-12-06)
		r.add("posted", plain(storage.ValBool))
		r.add("deleted", plain(storage.ValBool))
		r.add("version", plain(storage.ValInt))
		r.add("created_at", plain(storage.ValTimestamp))
		r.add("updated_at", plain(storage.ValTimestamp))
		if len(def.States) > 0 {
			r.add("state", plain(storage.ValString))
		}
		return r
	})
}

func (ix *schemaIndex) section(doc, section string) *relation {
	return ix.cached("section:"+doc+"."+section, func() *relation {
		def := ix.reg.Documents[doc]
		r := newRelation("document_section", doc, section, "Document."+doc+"."+section)
		r.add("doc_id", refTyp("document", doc))
		r.add("line_no", plain(storage.ValInt))
		for _, f := range def.TabularSections[section] {
			r.addField(f)
		}
		return r
	})
}

func (ix *schemaIndex) register(name string) *relation {
	return ix.cached("register:"+name, func() *relation {
		def := ix.reg.Registers[name]
		r := newRelation("register", name, "", "Register."+name)
		r.add("id", plain(storage.ValUUID))
		r.add("recorder_id", plain(storage.ValUUID))
		r.add("recorder_type", plain(storage.ValString))
		r.add("line_no", plain(storage.ValInt))
		r.add("period", plain(storage.ValTimestamp))
		r.add("movement_kind", plain(storage.ValString))
		for _, f := range def.Dimensions {
			r.addField(f)
		}
		for _, f := range def.Resources {
			r.addField(f)
		}
		for _, f := range def.Attributes {
			r.addField(f)
		}
		r.add("created_at", plain(storage.ValTimestamp))
		return r
	})
}

func (ix *schemaIndex) infoRegister(name string) *relation {
	return ix.cached("inforegister:"+name, func() *relation {
		def := ix.reg.InformationRegisters[name]
		r := newRelation("info_register", name, "", "InfoRegister."+name)
		if def.Recorder {
			r.add("recorder_id", plain(storage.ValUUID))
			r.add("recorder_type", plain(storage.ValString))
			r.add("line_no", plain(storage.ValInt))
		}
		if def.Periodic {
			r.add("period", plain(storage.ValTimestamp))
		}
		for _, f := range def.Dimensions {
			r.addField(f)
		}
		for _, f := range def.Fields {
			r.addField(f)
		}
		r.add("created_at", plain(storage.ValTimestamp))
		if !def.Periodic {
			r.add("updated_at", plain(storage.ValTimestamp))
		}
		return r
	})
}

func (ix *schemaIndex) ledger(name string) *relation {
	return ix.cached("ledger:"+name, func() *relation {
		def := ix.reg.AccountingRegisters[name]
		r := newRelation("ledger", name, "", "Ledger."+name)
		r.add("id", plain(storage.ValUUID))
		r.add("recorder_id", plain(storage.ValUUID))
		r.add("recorder_type", plain(storage.ValString))
		r.add("line_no", plain(storage.ValInt))
		r.add("period", plain(storage.ValTimestamp))
		r.add("debit_account", refTyp("chart", def.ChartName))
		r.add("credit_account", refTyp("chart", def.ChartName))
		for _, f := range def.Resources {
			r.addField(f)
		}
		for _, f := range def.Attributes {
			r.addField(f)
		}
		r.add("created_at", plain(storage.ValTimestamp))
		// subconto_dt/subconto_ct (JSON) ustunlari ATAYLAB ko'rinmaydi: subconto bo'yicha ochilish virtual jadvallar orqali (4-bosqich).
		return r
	})
}

func (ix *schemaIndex) chart(name string) *relation {
	return ix.cached("chart:"+name, func() *relation {
		r := newRelation("chart", name, "", "Chart."+name)
		r.add("id", refTyp("chart", name))
		r.add("name", plain(storage.ValString))
		r.add("code", plain(storage.ValString))
		r.add("title", plain(storage.ValString))
		r.add("is_group", plain(storage.ValBool))
		r.add("is_active", plain(storage.ValBool))
		r.add("parent_id", refTyp("chart", name))
		r.add("predefined", plain(storage.ValBool))
		if ix.reg.ChartsOfAccounts[name].HasOffBalance() {
			r.add("off_balance", plain(storage.ValBool))
		}
		r.add("version", plain(storage.ValInt))
		r.add("created_at", plain(storage.ValTimestamp))
		r.add("updated_at", plain(storage.ValTimestamp))
		return r
	})
}

// dataset — BI nusxa jadvali `bi_<nom>` (0.30 BI-1): e'lon qilingan ustunlar (havolalar bo'ylab o'tiş işlaydi).
func (ix *schemaIndex) dataset(name string) *relation {
	return ix.cached("dataset:"+name, func() *relation {
		r := newRelation("dataset", name, "", "Dataset."+name)
		for _, f := range ix.reg.Datasets[name].Fields() {
			r.addField(f)
		}
		return r
	})
}

// liveDataset — `Dataset.X` jonli (source: query) bo'lsa uning so'rovi; aks holda "".
func (ix *schemaIndex) liveDataset(path []string) (string, string, bool) {
	if len(path) != 2 || !strings.EqualFold(path[0], "Dataset") {
		return "", "", false
	}
	n, ok := ix.datasets[strings.ToLower(path[1])]
	if !ok {
		return "", "", false
	}
	d := ix.reg.Datasets[n]
	if d.Snapshot() {
		return "", "", false
	}
	return n, d.Query, true
}
