package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/document"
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
		writeError(w, document.AtObject(err, fieldGroupConstants, fieldGroupConstants))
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
		Field    string                      `json:"field"`
		Header   map[string]any              `json:"header"`
		Row      map[string]any              `json:"row"`
		Sections map[string][]map[string]any `json:"sections"`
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
	s.runFormScript(w, r, doc, script, req.Header, req.Sections, businesslogic.OnChangeContext{Section: section, Row: jsonPlain(req.Row)})
}

// handleDocumentOnOpen - forma oçildi (`on_open`): tana {id, header, sections}, id böş - yangi hujjat. Javob on_change
// bilan bir xil şaklda. Yangi hujjat uçun yoziş huquqi, saqlangani uçun öqiş huquqi va qator doirasi tekşiriladi.
func (s *Server) handleDocumentOnOpen(w http.ResponseWriter, r *http.Request) {
	doc, err := s.lookupDocument(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	var req struct {
		ID       string                      `json:"id"`
		Header   map[string]any              `json:"header"`
		Sections map[string][]map[string]any `json:"sections"`
	}
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()
	if err := dec.Decode(&req); err != nil {
		writeError(w, fmt.Errorf("so'rov tanasi JSON emas: %w", err))
		return
	}
	if doc.OnOpen == "" {
		writeError(w, fmt.Errorf("%w: Document.%s da on_open yöq", storage.ErrNotFound, doc.Name))
		return
	}
	p, action := principalOf(r), metadata.ActionRead
	if req.ID == "" {
		action = metadata.ActionWrite
	}
	if !p.can(metadata.PermDocuments, doc.Name, action) {
		writeError(w, &deniedError{doc: doc.Name, action: action})
		return
	}
	if req.ID != "" {
		rec, err := s.fetchHeader(r.Context(), doc, req.ID)
		if err == nil && !p.scope(metadata.PermDocuments, doc.Name, action).matches(rec.Fields) {
			err = errRowClosed
		}
		if err != nil {
			writeError(w, err)
			return
		}
		req.ID = rec.ID
	}
	s.runFormScript(w, r, doc, doc.OnOpen, req.Header, req.Sections, businesslogic.OnChangeContext{Open: true, ID: req.ID, User: principalName(r)})
}

// handleDocumentCommand — forma buyrug'i (2026-12-07, form_commands:): skript on_change muhitida
// bajariladi, natija ({header, sections}) formaga qo'llanadi; bazaga hech narsa yozilmaydi.
// Ruxsat — hujjatga yozish (forma tahrirlash amali).
func (s *Server) handleDocumentCommand(w http.ResponseWriter, r *http.Request) {
	reg := s.reg()
	doc, ok := reg.Documents[r.PathValue("name")]
	if !ok {
		writeError(w, fmt.Errorf("%w: document %q", storage.ErrNotFound, r.PathValue("name")))
		return
	}
	var req struct {
		Command  string                      `json:"command"`
		Header   map[string]any              `json:"header"`
		Sections map[string][]map[string]any `json:"sections"`
	}
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()
	if err := dec.Decode(&req); err != nil {
		writeError(w, fmt.Errorf("so'rov tanasi JSON emas: %w", err))
		return
	}
	cmd, ok := doc.FormCommand(req.Command)
	if !ok {
		writeError(w, fmt.Errorf("%w: Document.%s'da %q buyrug'i yo'q", storage.ErrNotFound, doc.Name, req.Command))
		return
	}
	s.runFormScript(w, r, doc, cmd.Script, req.Header, req.Sections, businesslogic.OnChangeContext{Timer: cmd.Every > 0})
}

// runFormScript — on_change, on_open va forma buyruqlari uchun umumiy bajaruvchi; fc da faqat hodisaning özi (Section, Row, Open, ...).
func (s *Server) runFormScript(w http.ResponseWriter, r *http.Request, doc *metadata.DocumentDef, script string,
	header map[string]any, sections map[string][]map[string]any, fc businesslogic.OnChangeContext) {
	res, err := s.formScript(r, doc, script, header, sections, fc)
	if err != nil {
		writeError(w, err)
		return
	}
	if !fc.Open { // on_open xabarlarini forma javob tanasidan oladi: boşqa hujjatga ötilganda yopiladi
		addUserMessages(r.Context(), res.Messages)
	}
	maskMap(res.Header, s.hiddenFor(r, metadata.PermDocuments, doc.Name)) // formada bu maydon yöq, qiymati ham kerak emas
	rest := *res
	rest.Row = nil
	s.grantRowImages(r, docImageNames(doc), rest, fc.Section, res.Row, header, sections, fc.Row)
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) formScript(r *http.Request, doc *metadata.DocumentDef, script string, header map[string]any,
	sections map[string][]map[string]any, fc businesslogic.OnChangeContext) (*businesslogic.OnChangeResult, error) {
	consts, err := s.scriptConstants(r)
	if err != nil {
		return nil, err
	}
	secs := make(map[string][]map[string]interface{}, len(sections))
	for name, rows := range sections {
		if _, ok := doc.TabularSections[name]; !ok {
			return nil, fmt.Errorf("Document.%s'da %q tabel qismi yo'q", doc.Name, name)
		}
		plain := make([]map[string]interface{}, 0, len(rows))
		for _, rr := range rows {
			plain = append(plain, jsonPlain(rr))
		}
		secs[name] = plain
	}
	fc.Target, fc.Header, fc.Sections, fc.Constants = doc, jsonPlain(header), secs, consts
	if fc.Ctx == nil {
		fc.Ctx = context.WithoutCancel(r.Context()) // xabar tili
	}
	fc.Query = s.scriptQuery(r.Context())
	fc.QueryPrivileged = s.scriptQueryPrivileged(r.Context())
	return businesslogic.RunOnChange(s.reg(), script, fc)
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

// handleDocumentCompute — hisoblanadigan maydonlar (2026-12-07): forma joriy qiymatlarini yuboradi, server
// formulalarni hisoblab faqat hisoblangan maydonlarni qaytaradi ({header: {...}, sections: {qism: [{...}]}}).
// Hech narsa saqlanmaydi; saqlashda server baribir qayta hisoblaydi (forma qiymatiga tayanmaydi).
func (s *Server) handleDocumentCompute(w http.ResponseWriter, r *http.Request) {
	doc, ok := s.reg().Documents[r.PathValue("name")]
	if !ok {
		writeError(w, fmt.Errorf("%w: document %q", storage.ErrNotFound, r.PathValue("name")))
		return
	}
	var req struct {
		Header   map[string]any              `json:"header"`
		Sections map[string][]map[string]any `json:"sections"`
	}
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()
	if err := dec.Decode(&req); err != nil {
		writeError(w, fmt.Errorf("so'rov tanasi JSON emas: %w", err))
		return
	}
	if req.Header == nil {
		req.Header = map[string]any{}
	}
	for sec := range req.Sections {
		if _, ok := doc.TabularSections[sec]; !ok {
			writeError(w, fmt.Errorf("noma'lum tabel qismi %q", sec))
			return
		}
	}
	if err := document.PreviewFormulas(doc, req.Header, req.Sections); err != nil {
		writeError(w, err)
		return
	}
	outH := map[string]any{}
	for _, f := range doc.HeaderFields {
		if f.Formula != nil {
			outH[f.Name] = req.Header[f.Name]
		}
	}
	outS := map[string][]map[string]any{}
	for sec, rows := range req.Sections {
		var cols []string
		for _, f := range doc.TabularSections[sec] {
			if f.Formula != nil {
				cols = append(cols, f.Name)
			}
		}
		list := make([]map[string]any, len(rows))
		for i, row := range rows {
			m := map[string]any{}
			for _, c := range cols {
				m[c] = row[c]
			}
			list[i] = m
		}
		outS[sec] = list
	}
	writeJSON(w, http.StatusOK, map[string]any{"header": outH, "sections": outS})
}
