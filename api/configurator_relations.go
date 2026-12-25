package api

import (
	"net/http"
	"regexp"
	"sort"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Obyektlar bog'lanişi (2026-12-26): Konfigurator sxemasi uçun.
//
//	GET /api/v1/configurator/relations -> {edges: [{from: {kind, name}, to: {kind, name}, type, fields}]}
//
// Yönaliş: from - tayanadigan obyekt, to - u işlatadigan obyekt. type: ref (maydon havolasi, fields - qaysi maydonlar),
// writes (hujjat ötkazilganda registrga yozadi), based_on (asosida kiritiladi), owner (egasi), source (hisobot, jurnal,
// buxgalteriya registrining hisoblar rejasi). Manba - diskdagi sxema, "▶" gaça ham yangi holat körinadi.

type relationNode struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

type relationEdge struct {
	From   relationNode `json:"from"`
	To     relationNode `json:"to"`
	Type   string       `json:"type"`
	Fields []string     `json:"fields,omitempty"`
}

func (s *Server) handleConfiguratorRelations(w http.ResponseWriter, _ *http.Request) {
	sf, err := s.schemaFiles()
	if err != nil {
		writeError(w, err)
		return
	}
	reg, err := sf.Load()
	if err != nil {
		reg = s.reg() // sxema taşqarida buzilgan: daraxt ham şu holatda işlayotgan reyestrni körsatadi
	}
	writeJSON(w, http.StatusOK, map[string]any{"edges": schemaRelations(reg)})
}

// relationKinds - havola va sörov matnidagi tur nomi -> obyekt turi.
var relationKinds = map[string]string{
	"catalog": "catalog", "document": "document", "register": "register", "registerturnover": "register",
	"inforegister": "information_register", "informationregister": "information_register",
	"ledger": "accounting_register", "accountingregister": "accounting_register", "chart": "chart_of_accounts",
	"chartofaccounts": "chart_of_accounts", "chartofcharacteristics": "chart_of_characteristics",
	"chartofcalculations": "chart_of_calculations", "calculationregister": "calculation_register",
}

var querySourceRe = regexp.MustCompile(`(?i)\b(Catalog|Document|Register|InfoRegister|Ledger|Chart)\.([\p{L}_][\p{L}\p{N}_]*)`)

func schemaRelations(reg *metadata.SchemaRegistry) []relationEdge {
	edges := map[string]*relationEdge{}
	add := func(kind, name, toKind, toName, typ, field string) {
		if toKind == "" || toName == "" {
			return
		}
		key := strings.Join([]string{kind, name, toKind, toName, typ}, "\x00")
		e := edges[key]
		if e == nil {
			e = &relationEdge{From: relationNode{kind, name}, To: relationNode{toKind, toName}, Type: typ}
			edges[key] = e
		}
		if field != "" {
			e.Fields = append(e.Fields, field)
		}
	}
	// target - "Catalog.Items" -> (catalog, Items). "Document.*" aniq obyekt emas.
	target := func(s string) (string, string) {
		kind, name, ok := strings.Cut(s, ".")
		if !ok || name == "*" {
			return "", ""
		}
		return relationKinds[strings.ToLower(kind)], name
	}
	fields := func(kind, name, prefix string, list []metadata.FieldDef) {
		for _, f := range list {
			if kind == "catalog" && f.Name == metadata.OwnerField {
				continue // egasi - alohida bog'laniş turi
			}
			for _, ref := range append([]string{f.RefTarget}, f.Refs...) {
				toKind, toName := target(ref)
				add(kind, name, toKind, toName, "ref", prefix+f.Name)
			}
		}
	}
	for n, d := range reg.Documents {
		fields("document", n, "", d.HeaderFields)
		for _, sec := range d.TabularOrder {
			fields("document", n, sec+".", d.TabularSections[sec])
		}
		for kind, list := range map[string][]string{"register": d.PostRegisters, "information_register": d.PostInfoRegisters,
			"accounting_register": d.PostLedgers, "calculation_register": d.PostCalcRegisters} {
			for _, r := range list {
				add("document", n, kind, r, "writes", "")
			}
		}
		for _, b := range d.BasedOn {
			if src, ok := b.Source(); ok {
				add("document", n, "document", src.Name, "based_on", "")
			}
		}
	}
	for n, c := range reg.Catalogs {
		fields("catalog", n, "", c.Attributes)
		add("catalog", n, "catalog", c.Owner, "owner", "")
	}
	for n, r := range reg.Registers {
		fields("register", n, "", r.Dimensions)
		fields("register", n, "", r.Attributes)
	}
	for n, r := range reg.InformationRegisters {
		fields("information_register", n, "", r.Dimensions)
		fields("information_register", n, "", r.Fields)
	}
	for n, r := range reg.AccountingRegisters {
		fields("accounting_register", n, "", r.Attributes)
		if c := r.Chart(); c != nil {
			add("accounting_register", n, "chart_of_accounts", c.Name, "source", "")
		}
	}
	for n, r := range reg.CalculationRegisters {
		fields("calculation_register", n, "", r.Attributes)
		if c := r.Chart(); c != nil {
			add("calculation_register", n, "chart_of_calculations", c.Name, "source", "")
		}
	}
	for n, tk := range reg.Tasks {
		fields("task", n, "", tk.HeaderFields)
	}
	for n, p := range reg.Processors {
		fields("processor", n, "", p.Params)
	}
	for n, j := range reg.Journals {
		for _, d := range j.Documents {
			add("journal", n, "document", d, "source", "")
		}
	}
	for n, rep := range reg.Reports {
		toKind, toName := target(rep.Source)
		add("report", n, toKind, toName, "source", "")
		for _, m := range querySourceRe.FindAllStringSubmatch(rep.Query, -1) {
			if name, ok := registryName(reg, relationKinds[strings.ToLower(m[1])], m[2]); ok {
				add("report", n, relationKinds[strings.ToLower(m[1])], name, "source", "")
			}
		}
	}
	out := make([]relationEdge, 0, len(edges))
	for _, e := range edges {
		out = append(out, *e)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		return a.From.Kind+"\x00"+a.From.Name+"\x00"+a.Type+"\x00"+a.To.Kind+"\x00"+a.To.Name <
			b.From.Kind+"\x00"+b.From.Name+"\x00"+b.Type+"\x00"+b.To.Kind+"\x00"+b.To.Name
	})
	return out
}

// registryName - sörovdagi nom (harf kattaligi farqsiz) -> obyektning öz nomi.
func registryName(reg *metadata.SchemaRegistry, kind, name string) (string, bool) {
	switch kind {
	case "catalog":
		return foldKey(reg.Catalogs, name)
	case "document":
		return foldKey(reg.Documents, name)
	case "register":
		return foldKey(reg.Registers, name)
	case "information_register":
		return foldKey(reg.InformationRegisters, name)
	case "accounting_register":
		return foldKey(reg.AccountingRegisters, name)
	case "chart_of_accounts":
		return foldKey(reg.ChartsOfAccounts, name)
	}
	return "", false
}

func foldKey[T any](m map[string]T, name string) (string, bool) {
	if _, ok := m[name]; ok {
		return name, true
	}
	for k := range m {
		if strings.EqualFold(k, name) {
			return k, true
		}
	}
	return "", false
}
