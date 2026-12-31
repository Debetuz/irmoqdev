package api

import (
	"io/fs"
	"net/http"
	"path"
	"sort"
	"strings"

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
		"snippets": businesslogic.Snippets,
		"modules":  s.moduleExports(),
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

// POST /api/v1/configurator/format {text} -> {text} - skriptni tekislaş (O90). Faylga yozmaydi.
func (s *Server) handleFormatScript(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text string `json:"text"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	text, err := businesslogic.FormatScript(req.Text)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"text": text})
}

// moduleJSON - umumiy modul va u eksport qilgan funksiyalar (Konfigurator avtotöldirişi va F12).
type moduleJSON struct {
	Path    string                     `json:"path"`
	Exports []businesslogic.ModuleFunc `json:"exports"`
}

// moduleExports - diskdagi (yoki qatlamdagi) JORIY modullar. Fayl sf.Read bilan öqiladi: yopiq naşr asosi
// mazmuni çiqmaydi.
func (s *Server) moduleExports() map[string]moduleJSON {
	out := map[string]moduleJSON{}
	sf, err := s.schemaFiles()
	if err != nil {
		return out
	}
	fsys, err := sf.FS()
	if err != nil {
		return out
	}
	entries, _ := fs.ReadDir(fsys, "modules")
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(path.Ext(e.Name()), ".tengo") {
			continue
		}
		rel := "modules/" + e.Name()
		data, err := sf.Read(rel)
		if err != nil {
			continue
		}
		ex := businesslogic.ModuleExports(string(data))
		if ex == nil {
			ex = []businesslogic.ModuleFunc{}
		}
		out[strings.TrimSuffix(e.Name(), path.Ext(e.Name()))] = moduleJSON{Path: rel, Exports: ex}
	}
	return out
}
