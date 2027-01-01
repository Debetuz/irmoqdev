package api

import (
	"maps"
	"net/http"
	"slices"

	"github.com/Debetuz/irmoqdev/metadata"
)

// readableNames - foydalanuvçi öqiy oladigan obyektlar nomi (/metadata dagidek: begona obyektning nomi ham berilmaydi, O134).
func readableNames[T any](p *principal, group string, objects map[string]T) []string {
	out := make([]string, 0, len(objects))
	for _, n := range slices.Sorted(maps.Keys(objects)) {
		if p.can(group, n, metadata.ActionRead) {
			out = append(out, n)
		}
	}
	return out
}

// GET /api/v1/schema — yuklangan sxemaning qisqacha ko'rinishi: mijoz
// (masalan kelajakdagi sayt/Telegram bot — AGENTS.md, "yupqa klient")
// qaysi catalog/register/document/chart/ledger nomlari mavjudligini
// so'rovsiz, oldindan bilishi uchun. FAQAT bu API qamrab olgan 5 ta
// kind: turi to'liq ro'yxatlanadi (qarang doc.go) — qolgan 8 tasi uchun
// faqat son (son > 0 bo'lsa ham, ular uchun HECH QANDAY endpoint yo'qligi
// "unsupported_kinds"da alohida eslatiladi).
func (s *Server) handleSchema(w http.ResponseWriter, r *http.Request) {
	p := principalOf(r)
	catalogs := readableNames(p, metadata.PermCatalogs, s.reg().Catalogs)
	registers := readableNames(p, metadata.PermRegisters, s.reg().Registers)
	documents := readableNames(p, metadata.PermDocuments, s.reg().Documents)
	charts := readableNames(p, metadata.PermCharts, s.reg().ChartsOfAccounts)
	ledgers := readableNames(p, metadata.PermAccountingRegisters, s.reg().AccountingRegisters)
	infoRegisters := readableNames(p, metadata.PermInfoRegisters, s.reg().InformationRegisters)

	writeJSON(w, http.StatusOK, map[string]any{
		"version":        s.reg().Version,
		"catalogs":       catalogs,
		"registers":      registers,
		"documents":      documents,
		"charts":         charts,
		"ledgers":        ledgers,
		"info_registers": infoRegisters, // 2026-09-14
		"unsupported_kinds": map[string]int{
			"subconto_type": len(s.reg().SubcontoTypes),
		},
	})
}
