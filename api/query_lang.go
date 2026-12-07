package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/Debetuz/irmoqdev/query"
	"github.com/Debetuz/irmoqdev/storage"
)

// POST /api/v1/query — so'rov tili (docs/query_language.md): matn sxema bilan tekshiriladi, bazada FAQAT O'QISH rejimida bajariladi,
// natija turlar bilan qaytadi (decimal — aniq MATN, vaqt — RFC3339). TOTALS bo'lsa `totals` daraxti ham.
//
//	{"query": "SELECT i.title, i.price FROM Catalog.Items AS i WHERE i.price >= &Min", "params": {"Min": "10.50"}, "max_rows": 1000}
//
// Parametrlar: decimal — MATN (float rad etiladi), sana — RFC3339 matn, uuid — matn, butun — son.
// Xatolar: sintaksis/sxema xatosi — 400 (kod `query_error`, matnda qator:ustun); natija chegarasidan oshsa — 413 (`result_too_large`).

const queryTimeout = 30 * time.Second

var errQueryEmpty = errors.New("so'rov matni ('query') bo'sh")

type queryRequest struct {
	Query   string         `json:"query"`
	Params  map[string]any `json:"params"`
	MaxRows int            `json:"max_rows"`
}

type queryResponse struct {
	Columns []storage.PlanColumn `json:"columns"`
	Rows    [][]any              `json:"rows"`
	Totals  *query.TotalsResult  `json:"totals,omitempty"`
}

func (s *Server) handleQuery(w http.ResponseWriter, r *http.Request) {
	// So'rov tili RLS'ni aylanib o'tadi: qator cheklovi bor foydalanuvchiga berilmaydi (fail-closed).
	if principalOf(r).restricted() {
		writeRowForbidden(w, fmt.Errorf("so'rov konsoli qator cheklovi bor foydalanuvchiga ochilmaydi"))
		return
	}
	var req queryRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if req.Query == "" {
		writeError(w, errQueryEmpty)
		return
	}
	if query.IsDML(req.Query) {
		writeError(w, fmt.Errorf("INSERT/UPDATE/DELETE - POST /api/v1/query/exec orqali (konsolda tasdiq bilan)"))
		return
	}
	opts := storage.QueryOptions{MaxRows: req.MaxRows}
	if opts.MaxRows <= 0 || opts.MaxRows > storage.DefaultMaxQueryRows {
		opts.MaxRows = storage.DefaultMaxQueryRows
	}
	ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
	defer cancel()

	res, err := query.Run(ctx, s.Store, s.reg(), req.Query, req.Params, opts)
	if err != nil {
		writeError(w, err)
		return
	}
	rows := res.Rows
	if rows == nil {
		rows = [][]any{}
	}
	writeJSON(w, http.StatusOK, queryResponse{Columns: res.Columns, Rows: rows, Totals: res.Totals})
}

// GET /api/v1/query/schema — so'rov tili manbalari va ustunlari (2026-09-24):
// muharrirdagi avtoto'ldirish shundan quriladi. Ro'yxat `query` paketining
// HAQIQIY jadval tavsiflaridan olinadi (query/schema_info.go), shuning uchun
// takliflar til bilan hech qachon ajralib ketmaydi.
func (s *Server) handleQuerySchema(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, query.Schema(s.reg()))
}
