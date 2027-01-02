package query

import (
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// sourceGroups - reja manbasi turi -> sörov tilidagi old qöşimçasi va ruxsat guruhi.
var sourceGroups = map[string]struct{ prefix, group string }{
	"catalog":       {"Catalog", metadata.PermCatalogs},
	"document":      {"Document", metadata.PermDocuments},
	"register":      {"Register", metadata.PermRegisters},
	"info_register": {"InfoRegister", metadata.PermInfoRegisters},
	"ledger":        {"Ledger", metadata.PermAccountingRegisters},
	"chart":         {"Chart", metadata.PermCharts},
	"dataset":       {"Dataset", metadata.PermDatasets},
}

// ClosedSources - rejaning öqiş huquqi yöq manbalari (`Register.Stock`), rejadagi tartibda. Yaşirin JOIN, ichki sörov va
// virtual jadval ham manba; jonli Dataset.X - bitta manba (storage.PlanGrantedSources). Guruhi nomaʼlum tur - yopiq.
func ClosedSources(plan *storage.PlanQuery, can func(group, object, action string) bool) []string {
	var out []string
	for _, src := range storage.PlanGrantedSources(plan) {
		g, ok := sourceGroups[src.Kind]
		if !ok {
			out = append(out, src.Kind+"."+src.Name)
		} else if !can(g.group, src.Name, metadata.ActionRead) {
			out = append(out, g.prefix+"."+src.Name)
		}
	}
	return out
}
