package api

import "net/http"

// GET /api/v1/schema — yuklangan sxemaning qisqacha ko'rinishi: mijoz
// (masalan kelajakdagi sayt/Telegram bot — AGENTS.md, "yupqa klient")
// qaysi catalog/register/document/chart/ledger nomlari mavjudligini
// so'rovsiz, oldindan bilishi uchun. FAQAT bu API qamrab olgan 5 ta
// kind: turi to'liq ro'yxatlanadi (qarang doc.go) — qolgan 8 tasi uchun
// faqat son (son > 0 bo'lsa ham, ular uchun HECH QANDAY endpoint yo'qligi
// "unsupported_kinds"da alohida eslatiladi).
func (s *Server) handleSchema(w http.ResponseWriter, r *http.Request) {
	catalogs := make([]string, 0, len(s.reg().Catalogs))
	for n := range s.reg().Catalogs {
		catalogs = append(catalogs, n)
	}
	registers := make([]string, 0, len(s.reg().Registers))
	for n := range s.reg().Registers {
		registers = append(registers, n)
	}
	documents := make([]string, 0, len(s.reg().Documents))
	for n := range s.reg().Documents {
		documents = append(documents, n)
	}
	charts := make([]string, 0, len(s.reg().ChartsOfAccounts))
	for n := range s.reg().ChartsOfAccounts {
		charts = append(charts, n)
	}
	ledgers := make([]string, 0, len(s.reg().AccountingRegisters))
	for n := range s.reg().AccountingRegisters {
		ledgers = append(ledgers, n)
	}
	infoRegisters := make([]string, 0, len(s.reg().InformationRegisters))
	for n := range s.reg().InformationRegisters {
		infoRegisters = append(infoRegisters, n)
	}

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
