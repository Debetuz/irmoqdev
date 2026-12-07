package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

func (s *Server) lookupRegister(name string) (*metadata.RegisterDef, error) {
	reg, ok := s.reg().Register(name)
	if !ok {
		return nil, fmt.Errorf("%w: register %q sxemada yo'q", storage.ErrNotFound, name)
	}
	return reg, nil
}

// registerKnownFields — Dimensions+Resources+Attributes + implicit
// (recorder_id/recorder_type/period) ustunlar — filtrlash uchun.
func registerKnownFields(reg *metadata.RegisterDef) map[string]metadata.FieldDef {
	known := make(map[string]metadata.FieldDef)
	for _, f := range reg.Dimensions {
		known[f.Name] = f
	}
	for _, f := range reg.Resources {
		known[f.Name] = f
	}
	for _, f := range reg.Attributes {
		known[f.Name] = f
	}
	known["recorder_id"] = implicitStringField("recorder_id")
	known["recorder_type"] = implicitStringField("recorder_type")
	known["period"] = implicitTimestampField("period")
	known[metadata.MovementKindColumn] = metadata.FieldDef{Name: metadata.MovementKindColumn, Type: metadata.TypeEnum, Values: metadata.MovementKinds}
	return known
}

// GET /api/v1/registers/{name}?<dim/res/attr>=<qiymat>&recorder_id=...&limit=N&offset=M
//
// Tartib — "period", so'ng "id" (bitta hujjatning barcha harakatlari BIR XIL
// period'ga ega — "id" tie-breaker'siz offset sahifalari barqaror bo'lmas edi).
//
// FAQAT O'QISH — bu registrga yozish MUMKIN EMAS bu API orqali (qarang
// doc.go): harakatlar FAQAT Document.Post orkestratsiyasi (movements.<Nom>.
// add) orqali yoziladi, chunki registr jadvali Append-Only va har bir
// yozuv business skript natijasi (lock/micro-check/Smart Retry bilan) —
// bu yerda "to'g'ridan-to'g'ri INSERT" endpointi ATAYLAB yo'q.
func (s *Server) handleRegisterFind(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	reg, err := s.lookupRegister(name)
	if err != nil {
		writeError(w, err)
		return
	}

	q := storage.Query{Table: postgres.RegisterTable(reg.Name), OrderBy: []string{"period", "id"}}
	if err := applyListFilters(&q, r, registerKnownFields(reg)); err != nil {
		writeError(w, err)
		return
	}
	if !s.applyRowScope(w, r, &q, metadata.PermRegisters, reg.Name) {
		return
	}

	recs, err := s.Store.Find(r.Context(), q)
	if err != nil {
		writeError(w, fmt.Errorf("register %q: o'qishda xato: %w", reg.Name, err))
		return
	}
	out := make([]map[string]any, len(recs))
	for i, rec := range recs {
		out[i] = recordJSON(rec)
	}
	writeJSON(w, http.StatusOK, out)
}

// POST /api/v1/registers/{name}/balances — storage.Engine.BatchGetBalances
// ustidan yupqa qobiq. Tana: {"resources": ["quantity"], "keys": [{"item":
// "uuid..."}], "as_of": "2026-01-01T00:00:00Z" (ixtiyoriy)} — "register"
// maydoni YO'Q (yo'l parametridan olinadi). Natija — so'ralgan "keys" bilan
// BIR XIL tartibda massiv (topilmagan kalit uchun Found=false, Resources
// bo'sh — storage.Engine.BatchGetBalances semantikasi: "harakat bo'lmagan"
// bilan "qoldiq nolga teng"ni farqlash, qarang storage/types.go).
func (s *Server) handleRegisterBalances(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")

	var req balanceQueryRequest
	if err := decodeJSONBalances(r, &req); err != nil {
		writeError(w, err)
		return
	}
	req.Register = name
	if !s.keysAllowed(r, metadata.PermRegisters, name, req.Keys) {
		writeRowForbidden(w, nil)
		return
	}

	bq, err := buildBalanceQuery(s.reg(), req)
	if err != nil {
		writeError(w, err)
		return
	}

	balances, err := s.Store.BatchGetBalances(r.Context(), bq)
	if err != nil {
		writeError(w, fmt.Errorf("register %q: balans so'rovida xato: %w", bq.Register, err))
		return
	}
	writeJSON(w, http.StatusOK, balanceResults(bq, req.Keys, balances))
}

// GET /api/v1/registers/{name}/balances?limit=N&offset=M&as_of=<RFC3339>&
// hide_zero=true&resources=a,b&<o'lchov>=<qiymat> — registrning "barcha
// qoldiqlari" ro'yxati, o'lchov kalitlari bo'yicha SAHIFALANGAN (2026-09-19;
// 1C: Остатки virtual jadvali). POST .../balances (kalitlarni chaqiruvchi
// beradi) bilan BIR generator (storage: balanceSQL) — natijalar bir xil.
// Tartib — o'lchovlar bo'yicha. Javob: [{"key": {o'lchov: qiymat}, "resources":
// {resurs: decimal matn}}]. `resources` bo'sh bo'lsa — registrning barcha resurslari.
func (s *Server) handleRegisterBalancesList(w http.ResponseWriter, r *http.Request) {
	reg, err := s.lookupRegister(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	lq := storage.ListBalancesQuery{Register: reg.Name}
	for _, d := range reg.Dimensions {
		lq.Dimensions = append(lq.Dimensions, d.Name)
	}
	for _, f := range reg.Resources {
		lq.Resources = append(lq.Resources, f.Name)
	}
	filter := map[string]any{}
	for key, vals := range r.URL.Query() {
		if len(vals) == 0 {
			continue
		}
		raw := vals[0]
		switch key {
		case "limit", "offset":
			n, err := strconv.Atoi(raw)
			if err != nil || n < 0 {
				writeError(w, fmt.Errorf("query parametri %q butun (manfiy bo'lmagan) son bo'lishi kerak, olingani: %q", key, raw))
				return
			}
			if key == "limit" {
				lq.Limit = n
			} else {
				lq.Offset = n
			}
		case "as_of":
			t, err := time.Parse(time.RFC3339, raw)
			if err != nil {
				writeError(w, fmt.Errorf("query parametri \"as_of\" RFC3339 sifatida tahlil qilinmadi: %w", err))
				return
			}
			lq.AsOf = &t
		case "hide_zero":
			b, err := strconv.ParseBool(raw)
			if err != nil {
				writeError(w, fmt.Errorf("query parametri \"hide_zero\" true yoki false bo'lishi kerak, olingani: %q", raw))
				return
			}
			lq.HideZero = b
		case "resources":
			lq.Resources = nil
			for _, n := range strings.Split(raw, ",") {
				if _, ok := reg.Res(n); !ok {
					writeError(w, fmt.Errorf("register %q: noma'lum resurs %q", reg.Name, n))
					return
				}
				lq.Resources = append(lq.Resources, n)
			}
		case "dimensions": // o'lchovlar qism-to'plami bo'yicha guruhlash (2026-12-07, подбор: tovar kesimida qoldiq)
			lq.Dimensions = nil
			for _, n := range strings.Split(raw, ",") {
				if _, ok := reg.Dim(n); !ok {
					writeError(w, fmt.Errorf("register %q: noma'lum o'lchov %q", reg.Name, n))
					return
				}
				lq.Dimensions = append(lq.Dimensions, n)
			}
		default:
			f, ok := reg.Dim(key)
			if !ok {
				writeError(w, fmt.Errorf("noma'lum query parametri %q (o'lchov emas)", key))
				return
			}
			v, err := parseQueryValue(f, raw)
			if err != nil {
				writeError(w, fmt.Errorf("query parametri %q: %w", key, err))
				return
			}
			filter[key] = v
		}
	}
	filter, ok := s.scopedFilter(w, r, metadata.PermRegisters, reg.Name, filter, []map[string]any{})
	if !ok {
		return
	}
	if len(filter) > 0 {
		lq.Filter = filter
	}
	rows, err := s.Store.ListBalances(r.Context(), lq)
	if err != nil {
		writeError(w, fmt.Errorf("register %q: qoldiqlar ro'yxatida xato: %w", reg.Name, err))
		return
	}
	out := make([]map[string]any, len(rows))
	for i, row := range rows {
		out[i] = map[string]any{"key": row.Dims, "resources": row.Resources}
	}
	writeJSON(w, http.StatusOK, out)
}

// decodeJSONBalances — balanceQueryRequest'ni JSON'dan o'qiydi; "keys"
// ichidagi har bir xarita raqamlarni json.Number sifatida saqlashi kerak
// (coerceValue bilan mos kelishi uchun) — shuning uchun oddiy decodeJSON
// o'rniga qo'lda, UseNumber() bilan.
func decodeJSONBalances(r *http.Request, req *balanceQueryRequest) error {
	if r.Body == nil {
		return fmt.Errorf("so'rov tanasi bo'sh")
	}
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()
	if err := dec.Decode(req); err != nil {
		return fmt.Errorf("so'rov tanasi (JSON) noto'g'ri: %w", err)
	}
	return nil
}
