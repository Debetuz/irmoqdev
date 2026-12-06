package api

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/posting"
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
	out, err := s.execProcessor(r.Context(), p, req.Params)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// execProcessor — ishlovni bajaradi (HTTP so'rovi va reglament ishi uchun umumiy, B28): parametrlar
// tekshiriladi va kanonik shaklga keltiriladi, skript ishlaydi, yaratilgan ma'lumotnoma elementlari bitta
// tranzaksiyada yoziladi. Natija: {"log", "created", "items"}.
func (s *Server) execProcessor(ctx context.Context, p *metadata.ProcessorDef, raw map[string]any) (map[string]any, error) {
	name := p.Name
	for _, f := range p.Params {
		if _, ok := raw[f.Name]; !ok {
			return nil, fmt.Errorf("parametr %q berilmagan", f.Name)
		}
	}
	params, err := coerceFields(fieldMap(p.Params), raw)
	if err != nil {
		return nil, err
	}
	consts, err := posting.LoadConstants(ctx, s.reg(), s.Store)
	if err != nil {
		return nil, err
	}
	res, err := businesslogic.RunProcessor(s.reg(), businesslogic.ProcessorContext{Processor: p, Params: params, Query: s.scriptQuery(ctx), Constants: consts, OneC: s.scriptOneC(ctx)})
	if err != nil {
		return nil, err
	}
	items := make([]map[string]any, 0, len(res.Creates))
	if len(res.Creates) > 0 || len(res.Updates) > 0 {
		recs := make([]storage.Record, len(res.Creates))
		for i, c := range res.Creates {
			id, err := uuid.NewV7()
			if err != nil {
				return nil, err
			}
			recs[i] = storage.Record{Table: postgres.CatalogTable(c.Catalog), ID: id.String(), Fields: c.Fields}
			items = append(items, map[string]any{"catalog": c.Catalog, "id": id.String()})
		}
		ups := make([]storage.Record, len(res.Updates))
		for i, u := range res.Updates {
			ups[i] = storage.Record{Table: postgres.CatalogTable(u.Catalog), ID: u.ID, Fields: u.Fields}
		}
		if err := s.writeAllCtx(ctx, recs, ups); err != nil {
			return nil, fmt.Errorf("processor %q: natijani yozishda xato: %w", name, err)
		}
	}
	// B72: ro'yxatlar yangilansin va notify(...) yuborilsin - faqat muvaffaqiyatli yozuvdan keyin.
	changed := map[string]bool{}
	for _, c := range res.Creates {
		changed[c.Catalog] = true
	}
	for _, u := range res.Updates {
		changed[u.Catalog] = true
	}
	for _, c := range slices.Sorted(maps.Keys(changed)) {
		s.publishChange("catalog", c, "", "processor", "")
	}
	s.publishNotifications(res.Notifications, storage.AuditUser(ctx))
	log := res.Log
	if log == nil {
		log = []string{}
	}
	return map[string]any{"log": log, "created": len(items), "updated": len(res.Updates), "items": items}, nil
}

// insertAll — yozuvlarni bitta tranzaksiyada qo'shadi (jadval bo'yicha guruhlab BulkInsert).
func (s *Server) insertAll(r *http.Request, recs []storage.Record) error {
	return s.insertAllCtx(r.Context(), recs)
}

func (s *Server) insertAllCtx(ctx context.Context, recs []storage.Record) error {
	return s.writeAllCtx(ctx, recs, nil)
}

// writeAllCtx - yangi yozuvlar (BulkInsert) va mavjud yozuvlarning qisman o'zgarishi (Update, versiya
// tekshiruvisiz; yo'q id - xato) BITTA tranzaksiyada.
func (s *Server) writeAllCtx(ctx context.Context, recs, updates []storage.Record) error {
	tx, err := s.Store.BeginTx(ctx)
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()
	if err := writeAllTx(ctx, tx, recs, updates); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	committed = true
	return nil
}

// writeAllTx - yozuvlar (jadval bo'yicha BulkInsert, berilgan tartibda) va yangilashlar - berilgan tranzaksiyada.
func writeAllTx(ctx context.Context, tx storage.Tx, recs, updates []storage.Record) error {
	byTable := map[string][]storage.Record{}
	var order []string
	for _, rec := range recs {
		if _, ok := byTable[rec.Table]; !ok {
			order = append(order, rec.Table)
		}
		byTable[rec.Table] = append(byTable[rec.Table], rec)
	}
	for _, t := range order {
		if err := tx.BulkInsert(ctx, t, byTable[t]); err != nil {
			return err
		}
	}
	for _, u := range updates {
		if err := tx.Update(ctx, u.Table, u.ID, u.Fields, -1); err != nil {
			return fmt.Errorf("%s %s: %w", u.Table, u.ID, err)
		}
	}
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
