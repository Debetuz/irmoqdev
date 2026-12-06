package api

import (
	"net/http"

	"github.com/Debetuz/irmoqdev/internal/bankimport"
)

// handleBankStatementImport — P6 (2026-12-02): `1CClientBankExchange` bank ko'chirmasini
// o'qiydi va JSON ko'rinishida to'lov hujjatlari ro'yxatini qaytaradi.
func (s *Server) handleBankStatementImport(w http.ResponseWriter, r *http.Request) {
	if r.Body == nil {
		writeJSON(w, http.StatusBadRequest, errorBody{Code: "invalid_request", Error: "so'rov tanasi bo'sh"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<20) // 8 MB chegara
	st, err := bankimport.Parse1CClientBankExchange(r.Body)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorBody{Code: "invalid_request", Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, st)
}
