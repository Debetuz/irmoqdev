package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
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
	Hints   []query.Hint         `json:"hints,omitempty"` // adaştiradigan joylar (O103); natijaga taʼsir qilmaydi
}

// canQuery - sörov konsoli oçiladimi. Sörov tili RLS'ni aylanib ötadi: qator çeklovi bor foydalanuvçiga berilmaydi (fail-closed).
func (p *principal) canQuery() bool { return p.canSystem(metadata.SystemQuery) && !p.restricted() }

var errQueryRestricted = errors.New("so'rov konsoli qator cheklovi bor foydalanuvchiga ochilmaydi")

func (s *Server) handleQuery(w http.ResponseWriter, r *http.Request) {
	if principalOf(r).restricted() {
		writeRowForbidden(w, errQueryRestricted)
		return
	}
	var req queryRequest
	if err := decodeJSONNumbers(r, &req); err != nil {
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

	reg := s.reg()
	res, err := query.Run(ctx, s.Store, reg, req.Query, req.Params, opts)
	if err != nil {
		writeError(w, err)
		return
	}
	rows := res.Rows
	if rows == nil {
		rows = [][]any{}
	}
	writeJSON(w, http.StatusOK, queryResponse{Columns: res.Columns, Rows: rows, Totals: res.Totals, Hints: query.Hints(req.Query, reg)})
}

// GET /api/v1/query/schema — so'rov tili manbalari va ustunlari (2026-09-24):
// muharrirdagi avtoto'ldirish shundan quriladi. Ro'yxat `query` paketining
// HAQIQIY jadval tavsiflaridan olinadi (query/schema_info.go), shuning uchun
// takliflar til bilan hech qachon ajralib ketmaydi.
func (s *Server) handleQuerySchema(w http.ResponseWriter, r *http.Request) {
	if principalOf(r).restricted() { // sörov yubora olmaydi, jadval va ustun nomlari ham kerak emas
		writeRowForbidden(w, errQueryRestricted)
		return
	}
	writeJSON(w, http.StatusOK, query.Schema(s.reg()))
}

// POST /api/v1/configurator/query {text, same} - matnni sörov konstruktori holatiga öqiydi (O91). same berilsa, text
// u bilan bir xil sörovmi - konstruktor hamma narsani olganini şu bilan tekşiradi. Oçib bölmasa - reason, matnga tegilmaydi.
func (s *Server) handleOpenQuery(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text string `json:"text"`
		Same string `json:"same"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	b, err := query.Open(req.Text)
	switch {
	case errors.Is(err, query.ErrBuilderUnion):
		writeJSON(w, http.StatusOK, map[string]any{"reason": "union"})
		return
	case errors.Is(err, query.ErrBuilderNewline):
		writeJSON(w, http.StatusOK, map[string]any{"reason": "newline"})
		return
	case err != nil:
		writeError(w, err)
		return
	}
	q, err := query.Parse(req.Text)
	if err != nil {
		writeError(w, err)
		return
	}
	out := map[string]any{"query": b}
	if req.Same != "" {
		was, err := query.Parse(req.Same)
		out["same"] = err == nil && query.Same(q, was)
	}
	params := map[string]string{} // sinov maydonlari turi
	if plan, err := query.Resolve(q, s.reg()); err != nil {
		out["error"] = err.Error() // sxemada yöq nom oçişga xalal bermaydi, konstruktor buni qöyişdan oldin aytadi
	} else {
		for _, p := range plan.Params {
			params[p.Name] = p.Type.String()
		}
	}
	out["params"] = params
	writeJSON(w, http.StatusOK, out)
}
