package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Ma'lumot registri (InformationRegister) endpoint'lari — 2026-09-14.
// Periodik registr: POST — yangi qator (INSERT, bir xil period+o'lchov —
// 409), slice-last — "sana holatiga eng so'nggi qiymat". Noperiodik: POST —
// UPSERT (o'lchov bo'yicha doim bitta joriy qator). Tahrirlash/o'chirish
// endpoint'i YO'Q — storage.Engine.Upsert doc-izohidagi qoidalar.

// errRecorderOnly — hujjatga bo'ysunuvchi (recorder: true) registrga API
// orqali to'g'ridan-to'g'ri yozish urinishi (2026-09-14) — 409.
var errRecorderOnly = errors.New("to'g'ridan-to'g'ri yozish taqiqlangan")

func (s *Server) lookupInfoRegister(name string) (*metadata.InformationRegisterDef, error) {
	ir, ok := s.reg().InformationRegister(name)
	if !ok {
		return nil, fmt.Errorf("%w: information_register %q sxemada yo'q", storage.ErrNotFound, name)
	}
	return ir, nil
}

// infoKnownFields — o'lchovlar + maydonlar (+ periodik bo'lsa period).
func infoKnownFields(ir *metadata.InformationRegisterDef) map[string]metadata.FieldDef {
	known := make(map[string]metadata.FieldDef, len(ir.Dimensions)+len(ir.Fields)+1)
	for _, f := range ir.Dimensions {
		known[f.Name] = f
	}
	for _, f := range ir.Fields {
		known[f.Name] = f
	}
	if ir.Periodic {
		known["period"] = implicitTimestampField("period")
	}
	return known
}

// infoFilterFields — GET filtrlari uchun: infoKnownFields + recorder ustunlari
// (recorder: true registrda — "shu hujjat yozgan qatorlar").
func infoFilterFields(ir *metadata.InformationRegisterDef) map[string]metadata.FieldDef {
	known := infoKnownFields(ir)
	if ir.Recorder {
		known["recorder_id"] = implicitStringField("recorder_id")
		known["recorder_type"] = implicitStringField("recorder_type")
		known["line_no"] = metadata.FieldDef{Name: "line_no", Type: metadata.TypeInt64}
	}
	return known
}

func infoDimNames(ir *metadata.InformationRegisterDef) []string {
	out := make([]string, len(ir.Dimensions))
	for i, f := range ir.Dimensions {
		out[i] = f.Name
	}
	return out
}

// GET /api/v1/info-registers/{name}?<o'lchov/maydon/period>=...&limit=N&offset=M
// — barcha qatorlar (periodikda — butun tarix). Tartib: o'lchovlar, periodikda
// so'ng period (PK — unikal, offset sahifalari barqaror).
func (s *Server) handleInfoRegisterFind(w http.ResponseWriter, r *http.Request) {
	ir, err := s.lookupInfoRegister(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	order := infoDimNames(ir)
	if ir.Periodic {
		order = append(order, "period")
	}
	q := storage.Query{Table: postgres.InfoRegisterTable(ir.Name), OrderBy: order}
	known, hidden := infoFilterFields(ir), s.hiddenFor(r, metadata.PermInfoRegisters, ir.Name)
	if _, err := hideListFields(&q, r, hidden, known, nil); err != nil {
		writeListError(w, err)
		return
	}
	if err := applyListFilters(&q, r, known); err != nil {
		writeError(w, err)
		return
	}
	if !s.applyRowScope(w, r, &q, metadata.PermInfoRegisters, ir.Name) {
		return
	}
	recs, err := s.Store.Find(r.Context(), q)
	if err != nil {
		writeError(w, fmt.Errorf("information_register %q: o'qishda xato: %w", ir.Name, err))
		return
	}
	out := make([]map[string]any, len(recs))
	for i, rec := range recs {
		out[i] = recordJSON(rec)
	}
	writeJSON(w, http.StatusOK, maskList(expandCharsList(out, charFieldNames(ir.Fields)), hidden))
}

// POST /api/v1/info-registers/{name} — tana: barcha o'lchovlar va maydonlar
// (periodikda "period" ham, RFC3339). Periodik — 201 (INSERT), noperiodik —
// 200 (UPSERT). Javob — bazadan qayta o'qilgan qator (decimal kanonik
// ko'rinishda).
func (s *Server) handleInfoRegisterWrite(w http.ResponseWriter, r *http.Request) {
	ir, err := s.lookupInfoRegister(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	if ir.Recorder {
		writeError(w, fmt.Errorf("%w: InformationRegister.%s hujjatga bo'ysunadi (recorder: true) — qatorlar faqat hujjatni o'tkazish (POST /api/v1/documents/{name}/{id}/post) orqali yoziladi", errRecorderOnly, ir.Name))
		return
	}
	raw, err := decodeJSONFields(r)
	if err != nil {
		writeError(w, err)
		return
	}
	known := infoKnownFields(ir)
	for name := range known {
		if _, ok := raw[name]; !ok {
			writeError(w, missingField(metadata.PermInfoRegisters, ir.Name, name))
			return
		}
	}
	fields, err := coerceKeyFields(known, raw)
	if err != nil {
		writeError(w, document.AtObject(err, metadata.PermInfoRegisters, ir.Name))
		return
	}
	if !s.writeHiddenOK(w, r, metadata.PermInfoRegisters, ir.Name, fields) {
		return
	}
	if !s.rowWriteOK(r, metadata.PermInfoRegisters, ir.Name, nil, fields) {
		writeRowForbidden(w, nil)
		return
	}

	table := postgres.InfoRegisterTable(ir.Name)
	rec := storage.Record{Table: table, Fields: fields}
	status := http.StatusCreated
	if ir.Periodic {
		// Taqiqlash sanasi (2026-12-01, B2): yopilgan davrga davriy yozuv qo'shib bo'lmaydi.
		if p, ok := fields["period"].(time.Time); ok {
			if lerr := storage.CheckPeriodLock(r.Context(), s.Store, p); lerr != nil {
				writeError(w, lerr)
				return
			}
		}
		err = s.insertDated(r.Context(), []storage.Record{rec})
	} else {
		status = http.StatusOK
		err = s.Store.Upsert(r.Context(), rec, infoDimNames(ir))
	}
	if err != nil {
		writeError(w, fmt.Errorf("information_register %q: yozib bo'lmadi: %w", ir.Name, err))
		return
	}

	where := make([]storage.Condition, 0, len(ir.Dimensions)+1)
	for _, d := range infoDimNames(ir) {
		where = append(where, storage.Condition{Column: d, Op: storage.OpEq, Value: fields[d]})
	}
	if ir.Periodic {
		where = append(where, storage.Condition{Column: "period", Op: storage.OpEq, Value: fields["period"]})
	}
	recs, err := s.Store.Find(r.Context(), storage.Query{Table: table, Where: where})
	if err != nil || len(recs) != 1 {
		writeError(w, fmt.Errorf("information_register %q: yozilgan qator qayta o'qilmadi (%d ta): %v", ir.Name, len(recs), err))
		return
	}
	writeJSON(w, status, maskMap(expandChars(recordJSON(recs[0]), charFieldNames(ir.Fields)), s.hiddenFor(r, metadata.PermInfoRegisters, ir.Name)))
}

// insertDated - davriy registrga qölda yozilgan qatorlar (hammasi yoki heç biri). Taqiqlaş sanasi Commit oldidan, sozlamalarning
// umumiy qulfi ostida qayta tekşiriladi: yozuvdan oldingi tekşiruvdan keyin davr yopilgan bölişi mumkin (O49, AGENTS 86).
func (s *Server) insertDated(ctx context.Context, recs []storage.Record) error {
	return s.inTx(ctx, func(tx storage.Tx) error {
		if err := s.writeAllTx(ctx, tx, recs, nil); err != nil {
			return err
		}
		if err := storage.GuardSettings(ctx, tx, false); err != nil {
			return err
		}
		var first time.Time
		for _, rec := range recs {
			if p, ok := rec.Fields["period"].(time.Time); ok && (first.IsZero() || p.Before(first)) {
				first = p
			}
		}
		return storage.CheckPeriodLock(ctx, tx, first)
	})
}

// POST /api/v1/info-registers/{name}/slice-last — tana: {"keys": [{"item":
// "..."}] (ixtiyoriy — bo'lmasa barcha kalitlar), "as_of": "RFC3339"
// (ixtiyoriy)}. Faqat periodik registr; natija — har kalit uchun bitta qator
// (qatori bo'lmagan kalit — natijada yo'q).
func (s *Server) handleInfoRegisterSliceLast(w http.ResponseWriter, r *http.Request) {
	ir, err := s.lookupInfoRegister(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	if !ir.Periodic {
		writeError(w, fmt.Errorf("information_register %q noperiodik — slice-last faqat periodik registr uchun (joriy qatorlar: GET /api/v1/info-registers/%s)", ir.Name, ir.Name))
		return
	}
	raw, err := decodeJSONRawObject(r)
	if err != nil {
		writeError(w, err)
		return
	}
	for k := range raw {
		if k != "keys" && k != "as_of" {
			writeError(w, fmt.Errorf("noma'lum tana maydoni %q (ruxsat: keys, as_of)", k))
			return
		}
	}

	q := storage.SliceLastQuery{Register: ir.Name, Dimensions: infoDimNames(ir)}
	if v, ok := raw["as_of"]; ok {
		str, isStr := v.(string)
		if !isStr {
			writeError(w, fmt.Errorf("\"as_of\" RFC3339 matn bo'lishi kerak"))
			return
		}
		t, err := time.Parse(time.RFC3339, str)
		if err != nil {
			writeError(w, fmt.Errorf("\"as_of\" RFC3339 sifatida tahlil qilinmadi: %w", err))
			return
		}
		q.AsOf = &t
	}
	if v, ok := raw["keys"]; ok {
		list, isList := v.([]any)
		if !isList {
			writeError(w, fmt.Errorf("\"keys\" — JSON massiv bo'lishi kerak"))
			return
		}
		for i, item := range list {
			m, isMap := item.(map[string]any)
			if !isMap {
				writeError(w, fmt.Errorf("keys[%d] — JSON obyekt bo'lishi kerak", i))
				return
			}
			dims := make(map[string]any, len(m))
			for name, val := range m {
				f, ok := ir.Dim(name)
				if !ok {
					writeError(w, fmt.Errorf("keys[%d]: noma'lum o'lchov %q", i, name))
					return
				}
				cv, err := coerceValue(f, val)
				if err != nil {
					writeError(w, fmt.Errorf("keys[%d].%s: %w", i, name, err))
					return
				}
				dims[name] = cv
			}
			if len(dims) != len(ir.Dimensions) {
				writeError(w, fmt.Errorf("keys[%d]: barcha o'lchovlar (%v) berilishi kerak", i, infoDimNames(ir)))
				return
			}
			q.Keys = append(q.Keys, storage.BalanceKey{Dims: dims})
		}
	}

	recs, err := s.Store.SliceLast(r.Context(), q)
	if err != nil {
		writeError(w, fmt.Errorf("information_register %q: slice-last xatosi: %w", ir.Name, err))
		return
	}
	sc := principalOf(r).scope(metadata.PermInfoRegisters, ir.Name, metadata.ActionRead)
	out := make([]map[string]any, 0, len(recs))
	for _, rec := range recs {
		if sc.matches(rec.Fields) { // RLS: doiradan tashqari kalit natijada yo'q
			out = append(out, recordJSON(rec))
		}
	}
	writeJSON(w, http.StatusOK, maskList(out, s.hiddenFor(r, metadata.PermInfoRegisters, ir.Name)))
}

// GET /api/v1/info-registers/{name}/audit?limit=N&offset=M — audit_trail: true registr o'zgarishlari jurnali
// (eng yangisi birinchi): {id, action: INSERT|UPDATE, pk, diff, user, at}. Faqat admin (authz.go).
func (s *Server) handleInfoRegisterAudit(w http.ResponseWriter, r *http.Request) {
	ir, err := s.lookupInfoRegister(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	if !ir.AuditTrail {
		writeError(w, fmt.Errorf("information_register %q: audit_trail yoqilmagan", ir.Name))
		return
	}
	reader, ok := s.Store.(storage.AuditReader)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "bu saqlash backend'i audit jurnalini o'qiy olmaydi", "code": "invalid_request"})
		return
	}
	q := storage.AuditQuery{Table: postgres.InfoRegisterTable(ir.Name), Limit: 100}
	for key, vals := range r.URL.Query() {
		n, err := strconv.Atoi(vals[0])
		if (key != "limit" && key != "offset") || err != nil || n < 0 {
			writeError(w, fmt.Errorf("query parametri %q noto'g'ri (faqat limit, offset — manfiy bo'lmagan son)", key))
			return
		}
		if key == "limit" {
			q.Limit = n
		} else {
			q.Offset = n
		}
	}
	entries, err := reader.ListAudit(r.Context(), q)
	if err != nil {
		writeError(w, fmt.Errorf("audit jurnali: %w", err))
		return
	}
	out := make([]map[string]any, len(entries))
	for i, e := range entries {
		out[i] = map[string]any{"id": e.ID, "action": e.Action, "pk": e.PK, "diff": e.Diff, "user": e.User, "at": e.CreatedAt.Format(time.RFC3339Nano)}
	}
	writeJSON(w, http.StatusOK, out)
}
