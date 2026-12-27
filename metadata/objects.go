package metadata

import (
	"reflect"
	"sort"
)

// ObjectGroup - bitta turdagi obyektlar. Kind - sanoqda ("calculation_registers"), Prefix - nom oldida ("CalcRegister").
type ObjectGroup struct {
	Kind   string
	Prefix string
	Names  []string // alifbo tartibida
}

type objectGroupDef struct {
	kind, prefix string
	of           func(*SchemaRegistry) any // nomi kalit bölgan xarita
}

// objectGroupDefs - sxemadagi hamma obyekt turi, körsatiladigan tartibda (TestObjectGroups_Complete). Sörov tilida
// bor turlarning prefiksi undagidek (query.Schema).
var objectGroupDefs = []objectGroupDef{
	{"catalogs", "Catalog", func(r *SchemaRegistry) any { return r.Catalogs }},
	{"documents", "Document", func(r *SchemaRegistry) any { return r.Documents }},
	{"document_extensions", "DocumentExtension", func(r *SchemaRegistry) any { return r.DocumentExtensions }},
	{"registers", "Register", func(r *SchemaRegistry) any { return r.Registers }},
	{"information_registers", "InfoRegister", func(r *SchemaRegistry) any { return r.InformationRegisters }},
	{"charts_of_accounts", "Chart", func(r *SchemaRegistry) any { return r.ChartsOfAccounts }},
	{"subconto_types", "SubcontoType", func(r *SchemaRegistry) any { return r.SubcontoTypes }},
	{"accounting_registers", "Ledger", func(r *SchemaRegistry) any { return r.AccountingRegisters }},
	{"charts_of_accounts_mappings", "ChartOfAccountsMapping", func(r *SchemaRegistry) any { return r.ChartsOfAccountsMappings }},
	{"charts_of_characteristics", "ChartOfCharacteristics", func(r *SchemaRegistry) any { return r.ChartsOfCharacteristics }},
	{"charts_of_calculations", "ChartOfCalculations", func(r *SchemaRegistry) any { return r.ChartsOfCalculations }},
	{"calculation_registers", "CalculationRegister", func(r *SchemaRegistry) any { return r.CalculationRegisters }},
	{"tasks", "Task", func(r *SchemaRegistry) any { return r.Tasks }},
	{"constants", "Constant", func(r *SchemaRegistry) any {
		m := make(map[string]bool, len(r.Constants))
		for _, c := range r.Constants {
			m[c.Field.Name] = true
		}
		return m
	}},
	{"journals", "Journal", func(r *SchemaRegistry) any { return r.Journals }},
	{"reports", "Report", func(r *SchemaRegistry) any { return r.Reports }},
	{"datasets", "Dataset", func(r *SchemaRegistry) any { return r.Datasets }},
	{"bi_charts", "BIChart", func(r *SchemaRegistry) any { return r.Charts }},
	{"dashboards", "Dashboard", func(r *SchemaRegistry) any { return r.Dashboards }},
	{"processors", "Processor", func(r *SchemaRegistry) any { return r.Processors }},
	{"modules", "Module", func(r *SchemaRegistry) any { return r.Modules }},
	{"http_services", "HTTPService", func(r *SchemaRegistry) any { return r.HTTPServices }},
	{"scheduled_jobs", "ScheduledJob", func(r *SchemaRegistry) any { return r.ScheduledJobs }},
	{"exchange_plans", "ExchangePlan", func(r *SchemaRegistry) any { return r.ExchangePlans }},
	{"update_handlers", "UpdateHandler", func(r *SchemaRegistry) any { return r.UpdateHandlers }},
	{"subsystems", "Subsystem", func(r *SchemaRegistry) any { return r.Subsystems }},
	{"roles", "Role", func(r *SchemaRegistry) any { return r.Roles }},
}

// ObjectGroups - sxemadagi obyektlar tur böyiça; böş turlar qaytmaydi.
func (reg *SchemaRegistry) ObjectGroups() []ObjectGroup {
	var out []ObjectGroup
	for _, d := range objectGroupDefs {
		keys := reflect.ValueOf(d.of(reg)).MapKeys()
		if len(keys) == 0 {
			continue
		}
		g := ObjectGroup{Kind: d.kind, Prefix: d.prefix, Names: make([]string, len(keys))}
		for i, k := range keys {
			g.Names[i] = k.String()
		}
		sort.Strings(g.Names)
		out = append(out, g)
	}
	return out
}
