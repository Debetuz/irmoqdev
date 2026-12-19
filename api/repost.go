package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"time"

	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/posting"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Ketma-ketlikni tiklash (2026-12-01, Savdo P6/S4; 1C "Восстановление последовательности",
// UNF "Пересчет себестоимости"): hujjat orqa sana bilan o'tkazilganda keyingi hujjatlar (masalan
// FIFO tannarxi) eskirgan holatda qoladi. Server shu holatni belgilaydi (`sequence_from` —
// buzilgan eng erta sana) va admin `POST /api/v1/repost` bilan shu sanadan keyingi barcha
// o'tkazilgan hujjatlarni TESKARI tartibda bekor qilib, XRONOLOGIK tartibda (o'sha sana bilan,
// operativ emas) qayta o'tkazadi.
//
// Navbat `irmoq_settings`da saqlanadi: biror hujjat o'tmasa (masalan orqa sanadagi o'zgarish
// tufayli qoldiq yetmaydi) jarayon to'xtaydi, qolgan hujjatlar o'tkazilmagan holda qoladi va
// javobda ko'rsatiladi; foydalanuvchi sababni tuzatib `{"continue": true}` bilan davom ettiradi.
// Hujjat sanasi — uning harakatlaridagi eng erta `period` (hujjatning o'zida sana maydoni yo'q).

const (
	settingSequenceFrom = storage.SettingSequenceFrom // RFC3339; bo'sh — ketma-ketlik buzilmagan
	settingRepostQueue  = "repost_queue"              // JSON navbat; bo'sh — navbat yo'q
)

type repostItem struct {
	Doc    string    `json:"doc"`
	ID     string    `json:"id"`
	Period time.Time `json:"period"`
}

type repostQueue struct {
	From  time.Time    `json:"from"`
	Items []repostItem `json:"items"`
}

func (s *Server) settings() (storage.SettingsStore, error) {
	ss, ok := s.Store.(storage.SettingsStore)
	if !ok {
		return nil, fmt.Errorf("bu baza tizim sozlamalarini qo'llab-quvvatlamaydi")
	}
	return ss, nil
}

func (s *Server) loadRepostQueue(ctx context.Context) (*repostQueue, error) {
	ss, err := s.settings()
	if err != nil {
		return nil, err
	}
	v, ok, err := ss.Setting(ctx, settingRepostQueue)
	if err != nil || !ok || v == "" {
		return nil, err
	}
	var q repostQueue
	if err := json.Unmarshal([]byte(v), &q); err != nil {
		return nil, fmt.Errorf("qayta o'tkazish navbati buzilgan: %w", err)
	}
	return &q, nil
}

// GET /api/v1/repost — holat: buzilgan sana va navbat (UI ogohlantirishi uchun).
func (s *Server) handleRepostStatus(w http.ResponseWriter, r *http.Request) {
	ss, err := s.settings()
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"sequence_from": nil, "pending": 0})
		return
	}
	from, _, err := ss.Setting(r.Context(), settingSequenceFrom)
	if err != nil {
		writeError(w, err)
		return
	}
	q, err := s.loadRepostQueue(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	out := map[string]any{"sequence_from": nilIfEmpty(from), "pending": 0}
	if q != nil {
		out["pending"] = len(q.Items)
	}
	writeJSON(w, http.StatusOK, out)
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

type repostRequest struct {
	From     string `json:"from"`
	Continue bool   `json:"continue"`
}

// POST /api/v1/repost {from?, continue?} — faqat admin.
func (s *Server) handleRepost(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ss, err := s.settings()
	if err != nil {
		writeError(w, err)
		return
	}
	var req repostRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	q, err := s.loadRepostQueue(ctx)
	if err != nil {
		writeError(w, err)
		return
	}
	if q != nil && !req.Continue {
		writeError(w, fmt.Errorf("%w: oldingi qayta o'tkazish tugallanmagan (%d ta hujjat) — {\"continue\": true} bilan davom ettiring", storage.ErrStaleState, len(q.Items)))
		return
	}
	if q == nil {
		fromStr := req.From
		if fromStr == "" {
			if fromStr, _, err = ss.Setting(ctx, settingSequenceFrom); err != nil {
				writeError(w, err)
				return
			}
		}
		if fromStr == "" {
			writeError(w, fmt.Errorf("\"from\" berilmagan va ketma-ketlik buzilmagan — qayta o'tkazish kerak emas"))
			return
		}
		from, err := time.Parse(time.RFC3339Nano, fromStr)
		if err != nil {
			writeError(w, fmt.Errorf("\"from\" RFC3339 emas: %w", err))
			return
		}
		if err := storage.CheckPeriodLock(ctx, s.Store, from); err != nil {
			writeError(w, err)
			return
		}
		items, err := s.collectRepost(ctx, from)
		if err != nil {
			writeError(w, err)
			return
		}
		q = &repostQueue{From: from, Items: items}
		if err := s.saveRepostQueue(ctx, q); err != nil {
			writeError(w, err)
			return
		}
	}

	started := time.Now()
	failed, done, err := s.runRepost(ctx, q)
	if err != nil {
		writeError(w, err)
		return
	}
	if failed != nil {
		writeJSON(w, http.StatusOK, map[string]any{"done": false, "reposted": done, "pending": len(q.Items), "failed": failed})
		return
	}
	// Tugadi: navbat tozalanadi, buzilish belgisi (agar shu sanadan keyin bo'lsa) olib tashlanadi.
	_ = ss.SetSetting(ctx, settingRepostQueue, "")
	if cur, _, _ := ss.Setting(ctx, settingSequenceFrom); cur != "" {
		if t, err := time.Parse(time.RFC3339Nano, cur); err != nil || !t.Before(q.From) {
			_ = ss.SetSetting(ctx, settingSequenceFrom, "")
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"done": true, "reposted": done, "pending": 0, "ms": time.Since(started).Milliseconds()})
}

func (s *Server) saveRepostQueue(ctx context.Context, q *repostQueue) error {
	ss, err := s.settings()
	if err != nil {
		return err
	}
	b, err := json.Marshal(q)
	if err != nil {
		return err
	}
	return ss.SetSetting(ctx, settingRepostQueue, string(b))
}

// collectRepost — from va undan keyin harakati bor barcha o'tkazilgan hujjatlar, (sana, id) tartibida.
func (s *Server) collectRepost(ctx context.Context, from time.Time) ([]repostItem, error) {
	reg := s.reg()
	periods := map[[2]string]time.Time{}
	add := func(table, doc string) error {
		recs, err := s.Store.Find(ctx, storage.Query{Table: table, Where: []storage.Condition{
			{Column: "recorder_type", Op: storage.OpEq, Value: doc},
			{Column: "period", Op: storage.OpGte, Value: from},
		}})
		if err != nil {
			return fmt.Errorf("%s: %w", table, err)
		}
		for _, rec := range recs {
			id, _ := rec.Fields["recorder_id"].(string)
			p, ok := rec.Fields["period"].(time.Time)
			if id == "" || !ok {
				continue
			}
			k := [2]string{doc, id}
			if cur, seen := periods[k]; !seen || p.Before(cur) {
				periods[k] = p
			}
		}
		return nil
	}
	for _, dn := range sortedDocNames(reg) {
		d := reg.Documents[dn]
		for _, rd := range d.PostRegisterDefs() {
			if err := add(postgres.RegisterTable(rd.Name), dn); err != nil {
				return nil, err
			}
		}
		for _, ld := range d.PostLedgerDefs() {
			if err := add(postgres.LedgerTable(ld.Name), dn); err != nil {
				return nil, err
			}
		}
		for _, ir := range d.PostInfoRegisterDefs() {
			if ir.Periodic {
				if err := add(postgres.InfoRegisterTable(ir.Name), dn); err != nil {
					return nil, err
				}
			}
		}
	}
	items := make([]repostItem, 0, len(periods))
	for k, p := range periods {
		items = append(items, repostItem{Doc: k[0], ID: k[1], Period: p})
	}
	sort.Slice(items, func(i, j int) bool {
		if !items[i].Period.Equal(items[j].Period) {
			return items[i].Period.Before(items[j].Period)
		}
		return items[i].ID < items[j].ID // UUIDv7 — yaratilish tartibi
	})
	return items, nil
}

func sortedDocNames(reg *metadata.SchemaRegistry) []string {
	out := make([]string, 0, len(reg.Documents))
	for n := range reg.Documents {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// runRepost — 1) navbatdagi hali o'tkazilgan hujjatlarni TESKARI tartibda bekor qiladi; 2) o'tkazilmaganlarini
// XRONOLOGIK tartibda qayta o'tkazadi. Har o'tkazilgan hujjat navbatdan chiqariladi (saqlanadi). Biror hujjat
// o'tmasa — to'xtaydi va uni qaytaradi (navbat qolgan hujjatlar bilan saqlangan).
func (s *Server) runRepost(ctx context.Context, q *repostQueue) (failed map[string]any, done int, err error) {
	reg := s.reg()
	isPosted := func(it repostItem, doc *metadata.DocumentDef) (bool, error) {
		recs, err := s.Store.Find(ctx, storage.Query{Table: postgres.DocumentTable(doc.Name), Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: it.ID}}, Limit: 1})
		if err != nil {
			return false, err
		}
		if len(recs) == 0 {
			return false, nil
		}
		p, _ := recs[0].Fields["posted"].(bool)
		return p, nil
	}
	fail := func(it repostItem, e error) map[string]any {
		_, code := classify(e)
		return map[string]any{"doc": it.Doc, "id": it.ID, "period": it.Period, "error": e.Error(), "code": code}
	}
	// 1) Bekor qilish (oxiridan).
	for i := len(q.Items) - 1; i >= 0; i-- {
		it := q.Items[i]
		doc, ok := reg.Documents[it.Doc]
		if !ok {
			return nil, done, fmt.Errorf("navbatdagi hujjat turi %q sxemada yo'q", it.Doc)
		}
		posted, err := isPosted(it, doc)
		if err != nil {
			return nil, done, err
		}
		if !posted {
			continue
		}
		// Bekor qilish bosqichida qoldiq vaqtincha manfiy bo'ladi (hujjatlar darhol qayta o'tkaziladi) - non_negative
		// bu yerda tekshirilmaydi, qayta o'tkazishda tekshiriladi (2026-12-19).
		if err := document.Unpost(document.WithSchema(document.WithoutBalanceCheck(ctx), s.reg()), s.Store, doc, it.ID); err != nil {
			return fail(it, err), done, nil
		}
	}
	// 2) Qayta o'tkazish (boshidan).
	for len(q.Items) > 0 {
		it := q.Items[0]
		doc := reg.Documents[it.Doc]
		posted, err := isPosted(it, doc)
		if err != nil {
			return nil, done, err
		}
		if !posted {
			header, sections, err := s.fetchDocument(ctx, doc, it.ID)
			if err != nil {
				if errors.Is(err, storage.ErrNotFound) { // hujjat o'chirilgan — navbatdan chiqariladi
					q.Items = q.Items[1:]
					_ = s.saveRepostQueue(ctx, q)
					continue
				}
				return nil, done, err
			}
			if del, _ := header.Fields["deleted"].(bool); !del {
				hv := make(map[string]any, len(header.Fields))
				for k, v := range header.Fields {
					hv[k] = v
				}
				sv := make(map[string][]map[string]any, len(sections))
				for k, rows := range sections {
					sv[k] = rows
				}
				if _, err := posting.PostDocument(ctx, reg, s.Store, posting.Input{
					Document: doc, DocumentID: it.ID, Period: it.Period, Operative: false, Header: hv, Sections: sv, ExpectVersion: recordVersion(header),
				}); err != nil {
					return fail(it, err), done, nil
				}
				done++
			}
		}
		q.Items = q.Items[1:]
		if err := s.saveRepostQueue(ctx, q); err != nil {
			return nil, done, err
		}
	}
	return nil, done, nil
}

// markSequence — hujjat `period` bilan o'tkazildi: yozgan registrlarida undan KEYINGI boshqa hujjat
// harakatlari bo'lsa, ketma-ketlik shu sanadan buzilgan deb belgilanadi (eng erta sana saqlanadi).
// Xato o'tkazishni buzmaydi (faqat belgi).
func (s *Server) markSequence(ctx context.Context, doc *metadata.DocumentDef, id string, period time.Time) {
	ss, ok := s.Store.(storage.SettingsStore)
	if !ok || doc.ClosesPeriod { // davr yopilishi tannarx ketma-ketligiga ta'sir qilmaydi (B57)
		return
	}
	later := false
	check := func(table string) {
		if later {
			return
		}
		recs, err := s.Store.Find(ctx, storage.Query{Table: table, Where: []storage.Condition{
			{Column: "period", Op: storage.OpGt, Value: period},
			{Column: "recorder_id", Op: storage.OpNeq, Value: id},
		}, Limit: 1})
		if err == nil && len(recs) > 0 {
			later = true
		}
	}
	// Faqat qoldiq registrlari va buxgalteriya: aylanma registrida tartib natijaga ta'sir qilmaydi.
	for _, rd := range doc.PostRegisterDefs() {
		if rd.Kind == metadata.KindBalance {
			check(postgres.RegisterTable(rd.Name))
		}
	}
	for _, ld := range doc.PostLedgerDefs() {
		check(postgres.LedgerTable(ld.Name))
	}
	if !later {
		return
	}
	cur, _, err := ss.Setting(ctx, settingSequenceFrom)
	if err != nil {
		return
	}
	if cur != "" {
		if t, err := time.Parse(time.RFC3339Nano, cur); err == nil && !period.Before(t) {
			return
		}
	}
	_ = ss.SetSetting(ctx, settingSequenceFrom, period.UTC().Format(time.RFC3339Nano))
}
