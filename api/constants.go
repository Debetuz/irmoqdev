package api

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/posting"
	"github.com/Debetuz/irmoqdev/storage"
)

// Konstantalar (2026-12-01, OneBase `constants/` namunasi; qarang metadata/constants.go).
//
//	GET /api/v1/constants  -> {"values": {nom: qiymat|null}, "set": {nom: bool}, "version": n}
//	PUT /api/v1/constants  {"values": {nom: qiymat|null}, "version": n} (faqat admin)
//
// "values" — amaldagi qiymat (bazadagi, bo'lmasa sxemadagi default); "set" — bazada
// qiymat berilganmi. decimal — MATN (AGENTS.md qoida 1). null — qiymatni tozalash.

type constantsResponse struct {
	Values  map[string]any  `json:"values"`
	Set     map[string]bool `json:"set"`
	Version int64           `json:"version"`
}

func (s *Server) constantsState(r *http.Request) (*constantsResponse, error) {
	reg := s.reg()
	vals, err := posting.LoadConstants(r.Context(), reg, s.Store)
	if err != nil {
		return nil, err
	}
	out := &constantsResponse{Values: map[string]any{}, Set: map[string]bool{}}
	for k, v := range vals {
		switch x := v.(type) {
		case decimal.Decimal:
			c, _ := reg.Constant(k)
			out.Values[k] = x.StringFixed(int32(c.Field.Scale))
		default:
			out.Values[k] = x
		}
	}
	if len(reg.Constants) == 0 {
		return out, nil
	}
	recs, err := s.Store.Find(r.Context(), storage.Query{
		Table: metadata.ConstantsTable,
		Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: metadata.ConstantsRowID}},
	})
	if err != nil {
		return nil, err
	}
	for _, c := range reg.Constants {
		out.Set[c.Field.Name] = len(recs) > 0 && recs[0].Fields[c.Field.Name] != nil
	}
	if len(recs) > 0 {
		out.Version, _ = recs[0].Fields["version"].(int64)
	}
	return out, nil
}

// GET /api/v1/constants
func (s *Server) handleConstantsGet(w http.ResponseWriter, r *http.Request) {
	st, err := s.constantsState(r)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// PUT /api/v1/constants
func (s *Server) handleConstantsPut(w http.ResponseWriter, r *http.Request) {
	reg := s.reg()
	if len(reg.Constants) == 0 {
		writeError(w, fmt.Errorf("sxemada konstantalar e'lon qilinmagan"))
		return
	}
	var req struct {
		Values  map[string]any `json:"values"`
		Version int64          `json:"version"`
	}
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()
	if err := dec.Decode(&req); err != nil {
		writeError(w, fmt.Errorf("so'rov tanasi JSON emas: %w", err))
		return
	}
	known := map[string]metadata.FieldDef{}
	for _, c := range reg.Constants {
		known[c.Field.Name] = c.Field
	}
	fields, err := coerceFields(known, req.Values)
	if err != nil {
		writeError(w, err)
		return
	}
	if len(fields) == 0 {
		writeError(w, fmt.Errorf("\"values\" bo'sh"))
		return
	}
	recs, err := s.Store.Find(r.Context(), storage.Query{
		Table: metadata.ConstantsTable,
		Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: metadata.ConstantsRowID}},
	})
	if err != nil {
		writeError(w, err)
		return
	}
	if len(recs) == 0 {
		if req.Version != 0 {
			writeError(w, fmt.Errorf("%w: konstantalar hali saqlanmagan (version 0 kutilgan)", storage.ErrStaleState))
			return
		}
		err = s.Store.Insert(r.Context(), storage.Record{Table: metadata.ConstantsTable, ID: metadata.ConstantsRowID, Fields: fields})
	} else {
		err = s.Store.Update(r.Context(), metadata.ConstantsTable, metadata.ConstantsRowID, fields, req.Version)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	s.handleConstantsGet(w, r)
}

// scriptConstants — skriptlar uchun konstantalar (xato bo'lsa so'rov xatosi).
func (s *Server) scriptConstants(r *http.Request) (map[string]any, error) {
	return posting.LoadConstants(r.Context(), s.reg(), s.Store)
}

// POST /api/v1/documents/{name}/on-change {"field": "rows.item" | "warehouse", "header": {...}, "row": {...}}
// -> {"header": {...}, "row": {...}} — formaga qo'llanadigan qiymatlar (bazaga yozilmaydi).
func (s *Server) handleDocumentOnChange(w http.ResponseWriter, r *http.Request) {
	reg := s.reg()
	doc, ok := reg.Documents[r.PathValue("name")]
	if !ok {
		writeError(w, fmt.Errorf("%w: document %q", storage.ErrNotFound, r.PathValue("name")))
		return
	}
	var req struct {
		Field  string         `json:"field"`
		Header map[string]any `json:"header"`
		Row    map[string]any `json:"row"`
	}
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()
	if err := dec.Decode(&req); err != nil {
		writeError(w, fmt.Errorf("so'rov tanasi JSON emas: %w", err))
		return
	}
	script, ok := doc.OnChange[req.Field]
	if !ok {
		writeError(w, fmt.Errorf("%w: Document.%s'da %q uchun on_change yo'q", storage.ErrNotFound, doc.Name, req.Field))
		return
	}
	section := ""
	if sec, _, inSec := cutDot(req.Field); inSec {
		section = sec
	}
	consts, err := s.scriptConstants(r)
	if err != nil {
		writeError(w, err)
		return
	}
	res, err := businesslogic.RunOnChange(reg, script, businesslogic.OnChangeContext{
		Target: doc, Section: section, Header: jsonPlain(req.Header), Row: jsonPlain(req.Row),
		Query: s.scriptQuery(r.Context()), Constants: consts,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func cutDot(s string) (string, string, bool) {
	for i := 0; i < len(s); i++ {
		if s[i] == '.' {
			return s[:i], s[i+1:], true
		}
	}
	return s, "", false
}

// jsonPlain — json.Number'larni matnga aylantiradi (skript uchun decimal — matn).
func jsonPlain(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		if n, ok := v.(json.Number); ok {
			out[k] = n.String()
			continue
		}
		out[k] = v
	}
	return out
}
