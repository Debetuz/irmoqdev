package api

import (
	"bytes"
	"fmt"
	"net/http"
	"sort"

	"gopkg.in/yaml.v3"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Rol dizayneri (2026-10-08): Konfiguratorda ruxsatlar matritsasi (obyekt x amal). Front STRUKTURALANGAN JSON yuboradi,
// server FAQAT rol faylidagi `permissions:` kalitini almashtiradi (row_access, hidden_fields, izohlar saqlanadi) va butun
// sxemani tekshiradi; xato bo'lsa fayl eski holatiga qaytadi (forma dizayneri bilan bir xil naqsh).

type rolePayload struct {
	// Permissions va System birga yoziladi; ikkalasi ham yuborilmasa fayldagi ruxsatlar özgarmaydi.
	Permissions map[string]map[string][]string `json:"permissions"`
	System      []string                       `json:"system"`
	// RowAccess / HiddenFields: kalit yuborilmasa (nil) — fayldagi qiymat o'zgarmaydi; bo'sh obyekt — kalit olib tashlanadi.
	RowAccess    map[string]any `json:"row_access"`
	HiddenFields map[string]any `json:"hidden_fields"`
	Rev          partRevs       `json:"rev"` // tahrir boşlangan holat (configurator_rev.go)
}

// roleRevKeys - rol dizayneri yozadigan kalitlar.
var roleRevKeys = []string{"permissions", "row_access", "hidden_fields"}

// setTopKey — YAML xaritasida kalitni almashtiradi; value bo'sh (nil, bo'sh map/slice) bo'lsa kalit olib tashlanadi.
func setTopKey(m *yaml.Node, key string, value any) error {
	empty := value == nil
	switch v := value.(type) {
	case map[string]any:
		empty = len(v) == 0
	case []string:
		empty = len(v) == 0
	case string:
		empty = v == ""
	}
	idx := mapKey(m, key)
	if empty {
		if idx >= 0 {
			m.Content = append(m.Content[:idx], m.Content[idx+2:]...)
		}
		return nil
	}
	val := &yaml.Node{}
	if err := val.Encode(value); err != nil {
		return err
	}
	if idx >= 0 {
		m.Content[idx+1] = val
	} else {
		m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, val)
	}
	return nil
}

// yamlTopValue — YAML xaritasidagi kalit qiymati (yo'q bo'lsa nil).
func yamlTopValue(doc *yaml.Node, key string) any {
	var whole map[string]any // butun xarita: `<<` bilan meros olingan kalit ham, özini öz içiga olgan langar esa xato böladi
	if doc.Content[0].Decode(&whole) == nil {
		return whole[key]
	}
	var v any
	if i := mapKey(doc.Content[0], key); i >= 0 && doc.Content[0].Content[i+1].Decode(&v) == nil {
		return v
	}
	return nil
}

// roleFieldNames — guruh -> obyekt -> maydon nomlari (RLS va maskalash uchun tanlov ro'yxatlari).
func roleFieldNames(reg *metadata.SchemaRegistry) map[string]map[string][]string {
	names := func(fs ...[]metadata.FieldDef) []string {
		var out []string
		for _, l := range fs {
			for _, f := range l {
				out = append(out, f.Name)
			}
		}
		return out
	}
	out := map[string]map[string][]string{metadata.PermCatalogs: {}, metadata.PermDocuments: {}, metadata.PermRegisters: {}, metadata.PermInfoRegisters: {}}
	for n, c := range reg.Catalogs {
		out[metadata.PermCatalogs][n] = names(c.Attributes)
	}
	for n, d := range reg.Documents {
		out[metadata.PermDocuments][n] = names(d.HeaderFields)
	}
	for n, r := range reg.Registers {
		out[metadata.PermRegisters][n] = names(r.Dimensions)
	}
	for n, r := range reg.InformationRegisters {
		out[metadata.PermInfoRegisters][n] = names(r.Dimensions, r.Fields)
	}
	return out
}

// roleObjectNames — guruh bo'yicha sxemadagi obyekt nomlari (tartiblangan).
func roleObjectNames(reg *metadata.SchemaRegistry) map[string][]string {
	keys := func(n int, f func(add func(string))) []string {
		var out []string
		f(func(s string) { out = append(out, s) })
		sort.Strings(out)
		return out
	}
	return map[string][]string{
		metadata.PermCatalogs: keys(len(reg.Catalogs), func(a func(string)) {
			for k := range reg.Catalogs {
				a(k)
			}
		}),
		metadata.PermDocuments: keys(len(reg.Documents), func(a func(string)) {
			for k := range reg.Documents {
				a(k)
			}
		}),
		metadata.PermRegisters: keys(len(reg.Registers), func(a func(string)) {
			for k := range reg.Registers {
				a(k)
			}
		}),
		metadata.PermInfoRegisters: keys(len(reg.InformationRegisters), func(a func(string)) {
			for k := range reg.InformationRegisters {
				a(k)
			}
		}),
		metadata.PermAccountingRegisters: keys(len(reg.AccountingRegisters), func(a func(string)) {
			for k := range reg.AccountingRegisters {
				a(k)
			}
		}),
		metadata.PermCharts: keys(len(reg.ChartsOfAccounts), func(a func(string)) {
			for k := range reg.ChartsOfAccounts {
				a(k)
			}
		}),
		metadata.PermReports: keys(len(reg.Reports), func(a func(string)) {
			for k := range reg.Reports {
				a(k)
			}
		}),
		metadata.PermDashboards: keys(len(reg.Dashboards), func(a func(string)) {
			for k := range reg.Dashboards {
				a(k)
			}
		}),
		metadata.PermTasks: keys(len(reg.Tasks), func(a func(string)) {
			for k := range reg.Tasks {
				a(k)
			}
		}),
		metadata.PermProcessors: keys(len(reg.Processors), func(a func(string)) {
			for k := range reg.Processors {
				a(k)
			}
		}),
		metadata.PermCalcRegisters: keys(len(reg.CalculationRegisters), func(a func(string)) {
			for k := range reg.CalculationRegisters {
				a(k)
			}
		}),
		metadata.PermMappings: keys(len(reg.ChartsOfAccountsMappings), func(a func(string)) {
			for k := range reg.ChartsOfAccountsMappings {
				a(k)
			}
		}),
	}
}

// GET /api/v1/configurator/roles/{name} — DISKDAGI joriy holat + sxemadagi obyektlar.
func (s *Server) handleConfiguratorRoleGet(w http.ResponseWriter, r *http.Request) {
	sf, err := s.schemaFiles()
	if err != nil {
		writeError(w, err)
		return
	}
	// Fayl sxemadan OLDIN öqiladi: orada saqlansa belgi eskisi bölib qoladi va ustidan yozilmaydi.
	name := r.PathValue("name")
	var rowAccess, hidden any
	var rev partRevs
	if rel, err := findFile(sf, "roles", name); err == nil {
		if raw, err := sf.Read(rel); err == nil {
			var doc yaml.Node
			if yaml.Unmarshal(raw, &doc) == nil && len(doc.Content) > 0 && doc.Content[0].Kind == yaml.MappingNode {
				rowAccess, hidden = yamlTopValue(&doc, "row_access"), yamlTopValue(&doc, "hidden_fields")
				rev = topRevs(&doc, roleRevKeys...)
			}
		}
	}
	reg, err := sf.Load()
	if err != nil {
		writeError(w, fmt.Errorf("sxema yuklanmadi: %w", err))
		return
	}
	role, ok := reg.Roles[name]
	if !ok {
		writeError(w, fmt.Errorf("%w: Role %s", storage.ErrNotFound, name))
		return
	}
	grants, system := role.Grants()
	objects := roleObjectNames(reg)
	groups := []map[string]any{}
	for _, g := range metadata.PermissionGroups() {
		gr := grants[g.Group]
		if gr == nil {
			gr = map[string][]string{}
		}
		groups = append(groups, map[string]any{"group": g.Group, "actions": g.Actions, "implied": g.Implied, "objects": objects[g.Group], "grants": gr})
	}
	if system == nil {
		system = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"rev": rev, "name": role.Name, "groups": groups, "system": system,
		"row_access": rowAccess, "hidden_fields": hidden, "fields": roleFieldNames(reg), "ledgers": roleLedgerInfo(reg)})
}

// PUT /api/v1/configurator/roles/{name} — `permissions:` ni almashtiradi.
func (s *Server) handleConfiguratorRolePut(w http.ResponseWriter, r *http.Request) {
	sf, err := s.schemaFiles()
	if err != nil {
		writeError(w, err)
		return
	}
	var p rolePayload
	if err := decodeJSON(r, &p); err != nil {
		writeError(w, err)
		return
	}
	full, err := findFile(sf, "roles", r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	old, err := sf.Read(full)
	if err != nil {
		writeError(w, fmt.Errorf("fayl o'qilmadi: %w", err))
		return
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(old, &doc); err != nil || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		writeError(w, fmt.Errorf("mavjud YAML tahlil qilinmadi"))
		return
	}
	var writes []string
	if p.Permissions != nil || p.System != nil {
		writes = append(writes, "permissions")
	}
	if p.RowAccess != nil {
		writes = append(writes, "row_access")
	}
	if p.HiddenFields != nil {
		writes = append(writes, "hidden_fields")
	}
	if err := topRevs(&doc, roleRevKeys...).check(p.Rev, full, writes...); err != nil {
		writeError(w, err)
		return
	}
	// Bo'sh ro'yxatli yozuvlar tashlanadi; kalitlar tartiblanadi (yaml.v3 map'ni kalit bo'yicha yozadi).
	perms := map[string]any{}
	for group, objs := range p.Permissions {
		clean := map[string][]string{}
		for obj, acts := range objs {
			if len(acts) > 0 {
				clean[obj] = acts
			}
		}
		if len(clean) > 0 {
			perms[group] = clean
		}
	}
	if len(p.System) > 0 {
		perms["system"] = p.System
	}
	mapping := doc.Content[0]
	var permsVal any = perms
	if len(perms) == 0 {
		permsVal = nil
	}
	if p.Permissions != nil || p.System != nil {
		if err := setTopKey(mapping, "permissions", permsVal); err != nil {
			writeError(w, err)
			return
		}
	}
	if p.RowAccess != nil {
		if err := setTopKey(mapping, "row_access", p.RowAccess); err != nil {
			writeError(w, err)
			return
		}
	}
	if p.HiddenFields != nil {
		if err := setTopKey(mapping, "hidden_fields", p.HiddenFields); err != nil {
			writeError(w, err)
			return
		}
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		writeError(w, err)
		return
	}
	_ = enc.Close()
	if err := writeSchemaFile(sf, full, buf.Bytes(), "rol sxemaga mos emas (o'zgarish bekor qilindi)"); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rev": topRevs(&doc, roleRevKeys...).only(writes...), "note": "Rol yozildi va sxema TO'G'RI ekani tekshirildi. Kuchga kirishi uchun ▶ (qayta yuklash) bosing."})
}

// roleLedgerInfo — buxgalteriya registri -> sxemadagi hisoblar (kod/nom) va subkonto turlari (qoida tanlovlari uchun).
func roleLedgerInfo(reg *metadata.SchemaRegistry) map[string]any {
	var subs []string
	for n := range reg.SubcontoTypes {
		subs = append(subs, n)
	}
	sort.Strings(subs)
	out := map[string]any{}
	for n, ar := range reg.AccountingRegisters {
		var accs []string
		if ch := ar.Chart(); ch != nil {
			for _, a := range ch.Accounts {
				if a.Code != "" {
					accs = append(accs, a.Code)
				} else {
					accs = append(accs, a.Name)
				}
			}
			sort.Strings(accs)
		}
		out[n] = map[string]any{"accounts": accs, "subconto_types": subs}
	}
	return out
}
