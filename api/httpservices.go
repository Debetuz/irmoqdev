package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// HTTP servislar (2026-12-01; qarang metadata/httpservice.go): `/hs/<Servis>/<yo'l>`.
// Ruxsat: rolda `http_services: {<Servis>: [run]}` (admin — har doim). Kirish odatdagi
// sessiya yoki API token (Bearer) bilan — integratsiyalar uchun token tavsiya etiladi.
// Skript `query` orqali istalgan ma'lumotni o'qiy oladi, shuning uchun qator cheklovi
// (row_access/hidden_fields) bor foydalanuvchiga servislar ochilmaydi (fail-closed).
//
// Javob: skript `respond(status, body)` bergan status va tana. Skript buferga
// yozgan elementlar va hujjatlar BITTA tranzaksiyada yoziladi; yozish xato bersa —
// hech narsa yozilmaydi va xato qaytadi (skript javobi emas). Yaratilganlar
// `X-Irmoq-Created` sarlavhasida (JSON) qaytadi; javob tanasi obyekt bo'lsa unga `created` ham qo'shiladi.
// `reject(msg)` — 422 (odatdagidek).

const httpServiceMaxBody = 1 << 20 // 1 MB

func (s *Server) handleHTTPService(w http.ResponseWriter, r *http.Request) {
	svcName := r.PathValue("service")
	svc, ok := s.reg().HTTPServices[svcName]
	if !ok {
		for n, v := range s.reg().HTTPServices { // nom katta-kichik harfga sezgir emas (boshqa obyektlar kabi)
			if strings.EqualFold(n, svcName) {
				svc, ok = v, true
				break
			}
		}
	}
	if !ok {
		writeError(w, fmt.Errorf("%w: HTTP servis %q sxemada yo'q", storage.ErrNotFound, svcName))
		return
	}
	if principalOf(r).restricted() {
		writeRowForbidden(w, fmt.Errorf("HTTP servislar qator cheklovi bor foydalanuvchiga ochilmaydi"))
		return
	}
	rest := r.PathValue("rest")
	hd, params, mismatch := svc.Match(r.Method, rest)
	if hd == nil {
		if mismatch {
			writeJSON(w, http.StatusMethodNotAllowed, errorBody{Error: fmt.Sprintf("HTTP servis %s: /%s uchun %s metodi yo'q", svc.Name, rest, r.Method), Code: "invalid_request"})
			return
		}
		writeError(w, fmt.Errorf("%w: HTTP servis %s: /%s ishlovchisi yo'q", storage.ErrNotFound, svc.Name, rest))
		return
	}

	idem, ok := s.idemBegin(w, r) // B59: Idempotency-Key (faqat yozuvi bor so'rovda saqlanadi)
	if !ok {
		return
	}
	var body any
	if r.Body != nil {
		data, err := io.ReadAll(io.LimitReader(r.Body, httpServiceMaxBody+1))
		if err != nil {
			writeError(w, fmt.Errorf("so'rov tanasini o'qib bo'lmadi: %w", err))
			return
		}
		if len(data) > httpServiceMaxBody {
			writeJSON(w, http.StatusRequestEntityTooLarge, errorBody{Error: "so'rov tanasi 1 MB dan katta", Code: "invalid_request"})
			return
		}
		if len(data) > 0 {
			dec := json.NewDecoder(bytes.NewReader(data))
			dec.UseNumber()
			if err := dec.Decode(&body); err != nil {
				writeError(w, fmt.Errorf("so'rov tanasi JSON emas: %w", err))
				return
			}
			body = jsonNumbersForScript(body)
		}
	}
	query := map[string]string{}
	for k, v := range r.URL.Query() {
		if len(v) > 0 {
			query[k] = v[0]
		}
	}
	user := ""
	if p := principalOf(r); p != nil {
		user = p.Name
	}
	consts, err := s.scriptConstants(r)
	if err != nil {
		writeError(w, err)
		return
	}
	res, err := businesslogic.RunHTTPService(s.reg(), businesslogic.HTTPServiceContext{
		Ctx: r.Context(), Service: svc, Handler: hd,
		Request:   businesslogic.HTTPRequest{Method: r.Method, Path: rest, Params: params, Query: query, Body: body, User: user},
		Query:     s.scriptQuery(r.Context()),
		Constants: consts,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	created, err := s.writeHTTPServiceCreates(r, res, idem)
	if err != nil {
		if s.idemFail(w, r, idem, err) {
			return
		}
		writeError(w, fmt.Errorf("HTTP servis %s: yozishda xato: %w", svc.Name, err))
		return
	}
	for _, c := range created { // B72: jonli ro'yxat
		if cat, ok := c["catalog"].(string); ok {
			s.publishChange("catalog", cat, c["id"].(string), "create", "")
		} else if d, ok := c["document"].(string); ok {
			s.publishChange("document", d, c["id"].(string), "create", "")
		}
	}
	s.publishNotifications(res.Notifications, "hs:"+svc.Name)
	if len(created) > 0 {
		if b, err := json.Marshal(created); err == nil {
			w.Header().Set("X-Irmoq-Created", string(b))
		}
	}
	if !res.HasBody {
		w.WriteHeader(res.Status)
		return
	}
	writeJSON(w, res.Status, res.Body)
}

// writeHTTPServiceCreates — bufer (elementlar, keyin hujjatlar) bitta tranzaksiyada.
func (s *Server) writeHTTPServiceCreates(r *http.Request, res *businesslogic.HTTPServiceResult, idem *idemReq) ([]map[string]any, error) {
	if len(res.Creates) == 0 && len(res.Documents) == 0 {
		return nil, nil
	}
	ctx := r.Context()
	type docIn struct {
		header   map[string]any
		sections map[string][]map[string]any
	}
	docs := make([]docIn, len(res.Documents))
	for i, dc := range res.Documents {
		doc, _ := s.reg().Document(dc.Document)
		h, err := coerceDocumentHeader(doc, jsonNumbersForCoerce(dc.Header).(map[string]any))
		if err != nil {
			return nil, fmt.Errorf("documents.%s.add: %w", dc.Document, err)
		}
		raw := map[string][]map[string]any{}
		for sec, v := range dc.Sections {
			list, ok := v.([]any)
			if !ok {
				return nil, fmt.Errorf("documents.%s.add: sections.%s massiv bo'lishi kerak", dc.Document, sec)
			}
			rows := make([]map[string]any, len(list))
			for j, e := range list {
				m, ok := jsonNumbersForCoerce(e).(map[string]any)
				if !ok {
					return nil, fmt.Errorf("documents.%s.add: sections.%s[%d] map bo'lishi kerak", dc.Document, sec, j)
				}
				rows[j] = m
			}
			raw[sec] = rows
		}
		secs, err := coerceDocumentSections(doc, raw)
		if err != nil {
			return nil, fmt.Errorf("documents.%s.add: %w", dc.Document, err)
		}
		docs[i] = docIn{h, secs}
	}

	tx, err := s.Store.BeginTx(ctx)
	if err != nil {
		return nil, err
	}
	done := false
	defer func() {
		if !done {
			_ = tx.Rollback(ctx)
		}
	}()
	var created []map[string]any
	byTable := map[string][]storage.Record{}
	var order []string
	for _, c := range res.Creates {
		id, err := uuid.NewV7()
		if err != nil {
			return nil, err
		}
		t := postgres.CatalogTable(c.Catalog)
		if _, ok := byTable[t]; !ok {
			order = append(order, t)
		}
		byTable[t] = append(byTable[t], storage.Record{Table: t, ID: id.String(), Fields: c.Fields})
		created = append(created, map[string]any{"catalog": c.Catalog, "id": id.String()})
	}
	for _, t := range order {
		if err := tx.BulkInsert(ctx, t, byTable[t]); err != nil {
			return nil, err
		}
	}
	for i, dc := range res.Documents {
		doc, _ := s.reg().Document(dc.Document)
		id, err := document.CreateTx(ctx, tx, doc, docs[i].header, docs[i].sections)
		if err != nil {
			return nil, err
		}
		created = append(created, map[string]any{"document": dc.Document, "id": id})
	}
	if m, ok := res.Body.(map[string]any); ok && len(created) > 0 {
		if _, taken := m["created"]; !taken {
			m["created"] = created // qulaylik: mijoz yaratilgan id'larni tanadan ham oladi
		}
	}
	if idem != nil { // B59: kalit va javob shu tranzaksiyada
		var body any
		if res.HasBody {
			body = res.Body
		}
		if err := idem.put(ctx, tx, res.Status, body); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	done = true
	return created, nil
}

// jsonNumbersForScript — so'rov tanasidagi json.Number: butun — int64, kasr — matn (decimal aniqligi).
func jsonNumbersForScript(v any) any {
	switch x := v.(type) {
	case json.Number:
		if i, err := x.Int64(); err == nil {
			return i
		}
		return x.String()
	case []any:
		for i := range x {
			x[i] = jsonNumbersForScript(x[i])
		}
		return x
	case map[string]any:
		for k := range x {
			x[k] = jsonNumbersForScript(x[k])
		}
		return x
	}
	return v
}

// jsonNumbersForCoerce — skriptdan kelgan butun sonlar coerceFields kutgan json.Number'ga
// (float — o'zgarishsiz: decimal/int maydonida coerce uni rad etadi, AGENTS.md qoida 1).
func jsonNumbersForCoerce(v any) any {
	switch x := v.(type) {
	case int64:
		return json.Number(strconv.FormatInt(x, 10))
	case int:
		return json.Number(strconv.Itoa(x))
	case []any:
		out := make([]any, len(x))
		for i := range x {
			out[i] = jsonNumbersForCoerce(x[i])
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = jsonNumbersForCoerce(e)
		}
		return out
	}
	return v
}

// httpServicesJSON — /metadata uchun: servislar va ishlovchilar ro'yxati.
func (s *Server) httpServicesJSON() []map[string]any {
	out := make([]map[string]any, 0, len(s.reg().HTTPServices))
	for _, n := range slices.Sorted(maps.Keys(s.reg().HTTPServices)) {
		h := s.reg().HTTPServices[n]
		hs := make([]map[string]any, len(h.Handlers))
		for i, hd := range h.Handlers {
			hs[i] = map[string]any{"method": hd.Method, "path": hd.Path}
		}
		out = append(out, map[string]any{"name": h.Name, "synonyms": synJSON(h.Synonyms), "handlers": hs})
	}
	return out
}
