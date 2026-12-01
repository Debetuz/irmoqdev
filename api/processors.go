package api

import (
	"fmt"
	"maps"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Ishlov (Processor, 2026-10-02): POST /api/v1/processors/{name}/run {"params": {...}} — Tengo skriptini
// bajaradi (qarang businesslogic/processor.go). Skript yaratmoqchi bo'lgan ma'lumotnoma elementlari ishlov
// TUGAGACH BITTA tranzaksiyada yoziladi (biri yiqilsa — hech biri). Javob: {"log": [...], "created": N,
// "items": [{"catalog": "...", "id": "..."}]}. Parametrlar sxemadagi `params:` bo'yicha (hammasi majburiy;
// decimal — MATN). Ruxsat: rolning `processors: {Nom: [run]}`.

type processorRunRequest struct {
	Params map[string]any `json:"params"`
}

func (s *Server) handleProcessorRun(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	p, ok := s.reg().Processor(name)
	if !ok {
		writeError(w, fmt.Errorf("%w: processor %q sxemada yo'q", storage.ErrNotFound, name))
		return
	}
	body, err := decodeJSONFields(r)
	if err != nil {
		writeError(w, err)
		return
	}
	var req processorRunRequest
	if raw, ok := body["params"]; ok {
		m, isMap := raw.(map[string]any)
		if !isMap {
			writeError(w, fmt.Errorf("\"params\" JSON obyekt bo'lishi kerak"))
			return
		}
		req.Params = m
	}
	for _, f := range p.Params {
		if _, ok := req.Params[f.Name]; !ok {
			writeError(w, fmt.Errorf("parametr %q berilmagan", f.Name))
			return
		}
	}
	params, err := coerceFields(fieldMap(p.Params), req.Params)
	if err != nil {
		writeError(w, err)
		return
	}

	consts, err := s.scriptConstants(r)
	if err != nil {
		writeError(w, err)
		return
	}
	res, err := businesslogic.RunProcessor(s.reg(), businesslogic.ProcessorContext{Processor: p, Params: params, Query: s.scriptQuery(r.Context()), Constants: consts})
	if err != nil {
		writeError(w, err)
		return
	}

	items := make([]map[string]any, 0, len(res.Creates))
	if len(res.Creates) > 0 {
		recs := make([]storage.Record, len(res.Creates))
		for i, c := range res.Creates {
			id, err := uuid.NewV7()
			if err != nil {
				writeError(w, err)
				return
			}
			recs[i] = storage.Record{Table: postgres.CatalogTable(c.Catalog), ID: id.String(), Fields: c.Fields}
			items = append(items, map[string]any{"catalog": c.Catalog, "id": id.String()})
		}
		if err := s.insertAll(r, recs); err != nil {
			writeError(w, fmt.Errorf("processor %q: yaratilgan elementlarni yozishda xato: %w", name, err))
			return
		}
	}
	log := res.Log
	if log == nil {
		log = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"log": log, "created": len(items), "items": items})
}

// insertAll — yozuvlarni bitta tranzaksiyada qo'shadi (jadval bo'yicha guruhlab BulkInsert).
func (s *Server) insertAll(r *http.Request, recs []storage.Record) error {
	tx, err := s.Store.BeginTx(r.Context())
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(r.Context())
		}
	}()
	byTable := map[string][]storage.Record{}
	var order []string
	for _, rec := range recs {
		if _, ok := byTable[rec.Table]; !ok {
			order = append(order, rec.Table)
		}
		byTable[rec.Table] = append(byTable[rec.Table], rec)
	}
	for _, t := range order {
		if err := tx.BulkInsert(r.Context(), t, byTable[t]); err != nil {
			return err
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	committed = true
	return nil
}

// processorsJSON — /metadata uchun.
func (s *Server) processorsJSON() []map[string]any {
	out := make([]map[string]any, 0, len(s.reg().Processors))
	for _, n := range slices.Sorted(maps.Keys(s.reg().Processors)) {
		p := s.reg().Processors[n]
		out = append(out, map[string]any{"name": p.Name, "synonyms": synJSON(p.Synonyms), "fields": fieldsJSON(p.Params)})
	}
	return out
}
