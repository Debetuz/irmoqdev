package api

import (
	"net/http"
	"sort"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
)

// GET /api/v1/configurator/langref - Tengo til ma'lumotnomasi va sxema nomlari (B52; Konfiguratorda
// avtoto'ldirish va hover). schema: global nom -> shu global ostidagi sxema obyektlari
// (movements -> registrlar, entries -> buxgalteriya registrlari, catalogs -> ma'lumotnomalar, ...).
func (s *Server) handleLangRef(w http.ResponseWriter, r *http.Request) {
	reg := s.reg()
	names := func(m any) []string {
		var out []string
		switch x := m.(type) {
		case map[string]*metadata.RegisterDef:
			for n := range x {
				out = append(out, n)
			}
		case map[string]*metadata.AccountingRegisterDef:
			for n := range x {
				out = append(out, n)
			}
		case map[string]*metadata.CalculationRegisterDef:
			for n := range x {
				out = append(out, n)
			}
		case map[string]*metadata.CatalogDef:
			for n := range x {
				out = append(out, n)
			}
		case map[string]*metadata.DocumentDef:
			for n := range x {
				out = append(out, n)
			}
		}
		sort.Strings(out)
		return out
	}
	var balanceRegs, recorderInfo, consts []string
	for n, rg := range reg.Registers {
		if rg.Kind == metadata.KindBalance {
			balanceRegs = append(balanceRegs, n)
		}
	}
	for n, ir := range reg.InformationRegisters {
		if ir.Recorder {
			recorderInfo = append(recorderInfo, n)
		}
	}
	for _, c := range reg.Constants {
		consts = append(consts, c.Field.Name)
	}
	sort.Strings(balanceRegs)
	sort.Strings(recorderInfo)
	sort.Strings(consts)
	regs := names(reg.Registers)
	writeJSON(w, http.StatusOK, map[string]any{
		"items":    businesslogic.LangRef,
		"keywords": businesslogic.TengoKeywords,
		"schema": map[string][]string{
			"movements":       regs,
			"doc_movements":   regs,
			"balances":        balanceRegs,
			"entries":         names(reg.AccountingRegisters),
			"ledger_balances": names(reg.AccountingRegisters),
			"records":         recorderInfo,
			"calculations":    names(reg.CalculationRegisters),
			"catalogs":        names(reg.Catalogs),
			"documents":       names(reg.Documents),
			"constants":       consts,
		},
	})
}
