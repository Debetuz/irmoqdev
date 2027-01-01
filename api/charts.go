package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Hisoblar rejasi — 1C modeli (2026-09-18): ro'yxat BAZADAN o'qiladi, unda
// ikki tur hisob bor — oldindan belgilangan (sxemadan seed qilingan,
// "predefined": true, `name` — skript identifikatori) va buxgalter dasturda
// qo'shgan hisoblar (POST /charts/{name}). Oldindan belgilangan hisobni
// dasturda o'zgartirib bo'lmaydi (sxemada o'zgartiriladi); dasturda qo'shilgan
// hisobning nomi, kodi va faolligi tahrirlanadi. Subschyot FAQAT guruh hisob
// ostiga qo'shiladi (foydalanuvchi qarori — mavjud skriptlar to'satdan
// buzilmasin: barg hisob guruhga aylanib qolmaydi).

// errPredefinedAccount — oldindan belgilangan hisobni dasturda o'zgartirishga
// urinish (409).
var errPredefinedAccount = errors.New("oldindan belgilangan hisob — uni faqat sxemada (YAML) o'zgartirish mumkin")

// errAccountCodeExists — kod hisoblar rejasida band (409). storage.ErrDuplicate
// o'rniga alohida: uning matni inglizcha, xabar esa buxgalterga ko'rinadi.
var errAccountCodeExists = errors.New("hisob kodi band")

func (s *Server) lookupChart(name string) (*metadata.ChartOfAccountsDef, error) {
	chart, ok := s.reg().ChartOfAccounts(name)
	if !ok {
		return nil, fmt.Errorf("%w: chart_of_accounts %q sxemada yo'q", storage.ErrNotFound, name)
	}
	return chart, nil
}

// chartRecords — hisoblar rejasining bazadagi barcha qatorlari, kod bo'yicha.
func (s *Server) chartRecords(ctx context.Context, chart *metadata.ChartOfAccountsDef) ([]storage.Record, error) {
	recs, err := s.Store.Find(ctx, storage.Query{Table: postgres.ChartTable(chart.Name), OrderBy: []string{"code"}})
	if err != nil {
		return nil, fmt.Errorf("chart_of_accounts %q: o'qishda xato: %w", chart.Name, err)
	}
	return recs, nil
}

// findAccount — ref (oldindan belgilangan hisob nomi, kod yoki ID) bo'yicha.
func findAccount(recs []storage.Record, ref string) (storage.Record, bool) {
	low := strings.ToLower(ref)
	for _, pass := range []func(storage.Record) bool{
		func(r storage.Record) bool { n, _ := r.Fields["name"].(string); return n != "" && n == ref },
		func(r storage.Record) bool { c, _ := r.Fields["code"].(string); return c == ref },
		func(r storage.Record) bool { return strings.ToLower(r.ID) == low },
	} {
		for _, r := range recs {
			if pass(r) {
				return r, true
			}
		}
	}
	return storage.Record{}, false
}

// accountJSON — bitta hisobning JSON ko'rinishi (bazadagi qatordan).
func accountJSON(r storage.Record, byID map[string]storage.Record) map[string]any {
	str := func(k string) string { v, _ := r.Fields[k].(string); return v }
	b := func(k string) bool { v, _ := r.Fields[k].(bool); return v }
	subconto := []string{}
	if raw := str("required_subconto"); raw != "" {
		_ = json.Unmarshal([]byte(raw), &subconto)
	}
	parentID := strings.ToLower(str("parent_id"))
	parentName, parentCode := "", ""
	if p, ok := byID[parentID]; ok {
		parentName, _ = p.Fields["name"].(string)
		parentCode, _ = p.Fields["code"].(string)
	}
	return map[string]any{
		"id":                strings.ToLower(r.ID),
		"name":              str("name"),
		"code":              str("code"),
		"title":             str("title"),
		"is_group":          b("is_group"),
		"is_active":         b("is_active"),
		"predefined":        b("predefined"),
		"parent_id":         parentID,
		"parent_name":       parentName,
		"parent_code":       parentCode,
		"required_subconto": subconto,
		"off_balance":       b("off_balance"),
		"version":           r.Fields["version"],
	}
}

func indexByID(recs []storage.Record) map[string]storage.Record {
	out := make(map[string]storage.Record, len(recs))
	for _, r := range recs {
		out[strings.ToLower(r.ID)] = r
	}
	return out
}

// GET /api/v1/charts/{name} — hisoblar rejasidagi BARCHA hisoblar (oldindan
// belgilangan va dasturda qo'shilgan), kod bo'yicha tartibda.
func (s *Server) handleChartList(w http.ResponseWriter, r *http.Request) {
	chart, err := s.lookupChart(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	recs, err := s.chartRecords(r.Context(), chart)
	if err != nil {
		writeError(w, err)
		return
	}
	byID := indexByID(recs)
	out := make([]map[string]any, len(recs))
	for i, rec := range recs {
		out[i] = accountJSON(rec, byID)
	}
	writeJSON(w, http.StatusOK, out)
}

// GET /api/v1/charts/{name}/{account} — bitta hisob: oldindan belgilangan
// hisob nomi (masalan "acc_2910"), kod ("2910.01") yoki ID bo'yicha.
func (s *Server) handleChartAccountGet(w http.ResponseWriter, r *http.Request) {
	chart, err := s.lookupChart(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	ref := r.PathValue("account")
	recs, err := s.chartRecords(r.Context(), chart)
	if err != nil {
		writeError(w, err)
		return
	}
	rec, ok := findAccount(recs, ref)
	if !ok {
		writeError(w, fmt.Errorf("%w: chart_of_accounts %q, hisob %q", storage.ErrNotFound, chart.Name, ref))
		return
	}
	writeJSON(w, http.StatusOK, accountJSON(rec, indexByID(recs)))
}

// accountCreateRequest — POST /charts/{name} tanasi.
type accountCreateRequest struct {
	Code             string   `json:"code"`
	Title            string   `json:"title"`
	Parent           string   `json:"parent"` // ixtiyoriy: ota GURUH hisob (nom, kod yoki ID)
	IsGroup          bool     `json:"is_group"`
	IsActive         *bool    `json:"is_active"` // standart: true
	RequiredSubconto []string `json:"required_subconto"`
	OffBalance       *bool    `json:"off_balance"` // balansdan taşqari; ota hisob bölsa uniki
}

// POST /api/v1/charts/{name} — buxgalter dasturda yangi hisob (yoki
// subschyot) qo'shadi. Javob — 201 va yaratilgan hisob.
func (s *Server) handleChartAccountCreate(w http.ResponseWriter, r *http.Request) {
	chart, err := s.lookupChart(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	var req accountCreateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	req.Code = strings.TrimSpace(req.Code)
	req.Title = strings.TrimSpace(req.Title)
	if req.Code == "" {
		writeError(w, fmt.Errorf("hisob kodi (\"code\") bo'sh bo'lishi mumkin emas"))
		return
	}
	if req.Title == "" {
		writeError(w, fmt.Errorf("hisob nomi (\"title\") bo'sh bo'lishi mumkin emas"))
		return
	}
	subconto, err := s.validateSubcontoNames(req.RequiredSubconto)
	if err != nil {
		writeError(w, err)
		return
	}
	if req.IsGroup && len(subconto) > 0 {
		writeError(w, fmt.Errorf("guruh hisobga provodka yozilmaydi — unga subkonto berilmaydi"))
		return
	}

	recs, err := s.chartRecords(r.Context(), chart)
	if err != nil {
		writeError(w, err)
		return
	}
	var parentID any
	off := req.OffBalance != nil && *req.OffBalance
	if strings.TrimSpace(req.Parent) != "" {
		parent, ok := findAccount(recs, strings.TrimSpace(req.Parent))
		if !ok {
			writeError(w, fmt.Errorf("ota hisob %q topilmadi", req.Parent))
			return
		}
		if isGroup, _ := parent.Fields["is_group"].(bool); !isGroup {
			code, _ := parent.Fields["code"].(string)
			writeError(w, fmt.Errorf("ota hisob %s guruh emas — subschyot faqat guruh hisob ostiga qo'shiladi (barg hisobga yozuvchi skriptlar buzilmasligi uchun)", code))
			return
		}
		parentID = strings.ToLower(parent.ID)
		parentOff, _ := parent.Fields["off_balance"].(bool)
		if req.OffBalance != nil && off != parentOff {
			writeError(w, fmt.Errorf("\"off_balance\" ota hisobnikidan farq qiladi: balansdan taşqari belgisi butun guruhda bir xil"))
			return
		}
		off = parentOff
	}
	if off && (!chart.HasOffBalance() || parentID == nil && !chart.DeclaresOffBalance()) {
		writeError(w, fmt.Errorf("hisoblar rejasi %q da balansdan taşqari hisob yöq: avval sxemada kamida bittasiga off_balance: true yozing", chart.Name))
		return
	}
	if _, dup := findAccount(recs, req.Code); dup {
		writeError(w, &accountCodeError{code: req.Code, err: fmt.Errorf("%w: kod %q hisoblar rejasida allaqachon bor", errAccountCodeExists, req.Code)})
		return
	}

	id, err := uuid.NewV7()
	if err != nil {
		writeError(w, fmt.Errorf("UUIDv7 generatsiyasida xato: %w", err))
		return
	}
	subJSON, _ := json.Marshal(subconto)
	active := true
	if req.IsActive != nil {
		active = *req.IsActive
	}
	fields := map[string]any{
		"code":              req.Code,
		"title":             req.Title,
		"is_group":          req.IsGroup,
		"is_active":         active,
		"predefined":        false,
		"required_subconto": string(subJSON),
		"parent_id":         parentID,
	}
	if chart.HasOffBalance() {
		fields["off_balance"] = off
	}
	table := postgres.ChartTable(chart.Name)
	if err := s.Store.Insert(r.Context(), storage.Record{Table: table, ID: id.String(), Fields: fields}); err != nil {
		writeError(w, fmt.Errorf("chart_of_accounts %q: hisob %q yozilmadi: %w", chart.Name, req.Code, err))
		return
	}
	s.writeAccount(w, r.Context(), chart, id.String(), http.StatusCreated)
}

// PUT /api/v1/charts/{name}/{account} — dasturda qo'shilgan hisobni
// tahrirlash: "code", "title", "is_active" (qaysilari berilsa), "version"
// MAJBURIY (optimistic concurrency). Oldindan belgilangan hisob — 409.
func (s *Server) handleChartAccountUpdate(w http.ResponseWriter, r *http.Request) {
	chart, err := s.lookupChart(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	raw, err := decodeJSONFields(r)
	if err != nil {
		writeError(w, err)
		return
	}
	rawVersion, ok := raw["version"]
	if !ok {
		writeError(w, fmt.Errorf("tana maydoni \"version\" berilmagan (optimistic concurrency uchun majburiy)"))
		return
	}
	version, err := parseVersion(rawVersion)
	if err != nil {
		writeError(w, err)
		return
	}
	delete(raw, "version")

	fields := map[string]any{}
	for k, v := range raw {
		switch k {
		case "code", "title":
			sv, ok := v.(string)
			if !ok || strings.TrimSpace(sv) == "" {
				writeError(w, fmt.Errorf("%q bo'sh bo'lmagan matn bo'lishi kerak", k))
				return
			}
			fields[k] = strings.TrimSpace(sv)
		case "is_active":
			bv, ok := v.(bool)
			if !ok {
				writeError(w, fmt.Errorf("\"is_active\" true yoki false bo'lishi kerak"))
				return
			}
			fields[k] = bv
		default:
			writeError(w, fmt.Errorf("maydon %q tahrirlanmaydi (faqat code, title, is_active)", k))
			return
		}
	}
	if len(fields) == 0 {
		writeError(w, fmt.Errorf("o'zgartiriladigan maydon berilmagan"))
		return
	}

	recs, err := s.chartRecords(r.Context(), chart)
	if err != nil {
		writeError(w, err)
		return
	}
	rec, ok := findAccount(recs, r.PathValue("account"))
	if !ok {
		writeError(w, fmt.Errorf("%w: chart_of_accounts %q, hisob %q", storage.ErrNotFound, chart.Name, r.PathValue("account")))
		return
	}
	if predefined, _ := rec.Fields["predefined"].(bool); predefined {
		writeError(w, fmt.Errorf("%w (%v)", errPredefinedAccount, rec.Fields["code"]))
		return
	}
	if code, ok := fields["code"].(string); ok {
		if other, dup := findAccount(recs, code); dup && !strings.EqualFold(other.ID, rec.ID) {
			writeError(w, &accountCodeError{code: code, err: fmt.Errorf("%w: kod %q hisoblar rejasida allaqachon bor", errAccountCodeExists, code)})
			return
		}
	}
	if err := s.Store.Update(r.Context(), postgres.ChartTable(chart.Name), rec.ID, fields, version); err != nil {
		writeError(w, fmt.Errorf("chart_of_accounts %q: hisob tahrirlanmadi: %w", chart.Name, err))
		return
	}
	s.writeAccount(w, r.Context(), chart, rec.ID, http.StatusOK)
}

func (s *Server) writeAccount(w http.ResponseWriter, ctx context.Context, chart *metadata.ChartOfAccountsDef, id string, status int) {
	recs, err := s.chartRecords(ctx, chart)
	if err != nil {
		writeError(w, err)
		return
	}
	rec, ok := findAccount(recs, id)
	if !ok {
		writeError(w, fmt.Errorf("%w: hisob %s yozilgandan keyin topilmadi", storage.ErrNotFound, id))
		return
	}
	writeJSON(w, status, accountJSON(rec, indexByID(recs)))
}

// validateSubcontoNames — subkonto turlari sxemada bormi, takrorlanmaganmi.
// Tartib saqlanadi (provodkadagi subkonto tartibi shunga tayanadi).
func (s *Server) validateSubcontoNames(names []string) ([]string, error) {
	out := make([]string, 0, len(names))
	seen := map[string]bool{}
	for _, n := range names {
		if _, ok := s.reg().SubcontoTypes[n]; !ok {
			known := make([]string, 0, len(s.reg().SubcontoTypes))
			for k := range s.reg().SubcontoTypes {
				known = append(known, k)
			}
			sort.Strings(known)
			return nil, fmt.Errorf("noma'lum subkonto turi %q (sxemada bor: %v)", n, known)
		}
		if seen[n] {
			return nil, fmt.Errorf("subkonto turi %q takrorlangan", n)
		}
		seen[n] = true
		out = append(out, n)
	}
	return out, nil
}
