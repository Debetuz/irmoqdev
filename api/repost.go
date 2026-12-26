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
// Navbat `irmoq_settings`da saqlanadi. Öz sanasida ötmagan hujjat (masalan orqa sanadagi özgariş tufayli öşa paytda
// qoldiq yetmaydi) qolganlarini töxtatmaydi va oxirida qayta sinaladi (0.56.2, runRepost). Şunda ham ötmasa, faqat öşa
// hujjat ötkazilmagan holda navbatda qoladi va javobda körsatiladi; foydalanuvchi sababni tuzatib `{"continue": true}`
// bilan davom ettiradi.
// Hujjat sanasi - uning harakatlaridagi eng erta `period`.
//
// Bajariliş sahifaga bog'liq emas (0.56.2): sahifa yopilsa ham oxirigaça boradi, ikkinçi işga tuşiriş rad etiladi
// (errRepostRunning), dastur yopilayotganda server uning tugaşini kutadi (WaitRepost). Oxirgi natija sozlamada qoladi
// (`repost_last`): sahifa yopilgan bölsa ham kimlar öz sanasida ötmagani keyin körinadi.
//
// Navbat töxtab turganda foydalanuvçi hujjatlarni özgartiradi (0.56.1): qolganlarini özi ötkazadi, yangisini yozadi,
// sanani suradi. Şuning uçun davom ettirişda navbat qaytadan tuziladi (refreshQueue), sanoq esa navbat uzunligidan
// emas, haqiqatan ötkazilmagan hujjatlardan olinadi (unpostedItems). Töxtaganda `sequence_from` navbatning birinçi
// hujjati sanasiga suriladi: undan oldingilari tartibga keltirilgan; oldinroq sanali özgarişni odatdagi belgilaş
// (markSequence, document.Unpost) yana orqaga suradi va davom ettiriş öşa sanadan boşlanadi.

const (
	settingSequenceFrom = storage.SettingSequenceFrom // RFC3339; bo'sh — ketma-ketlik buzilmagan
	settingRepostQueue  = "repost_queue"              // JSON navbat; bo'sh — navbat yo'q
	settingRepostLast   = "repost_last"               // JSON: oxirgi qayta ötkaziş natijasi (repostReport)
)

// errRepostRunning - qayta ötkaziş hozir bajarilmoqda (masalan sahifa yopilib, qayta oçilgan). Ikkitasi birga işlasa,
// biri ötkazgan hujjatni ikkinçisi bekor qilardi.
var errRepostRunning = errors.New("qayta o'tkazish hozir bajarilmoqda - tugashini kuting")

// RepostShutdownWait - yopilayotgan dastur qayta ötkaziş tugaşini şunça kutadi; ulgurmasa navbat bazada qoladi va
// keyingi işga tuşişda «Davom etiş» bilan tugatiladi.
const RepostShutdownWait = 10 * time.Minute

// RepostRunning - hujjatlar hozir qayta ötkazilmoqdami.
func (s *Server) RepostRunning() bool { return s.repostBusy.Load() }

// WaitRepost - bajarilayotgan qayta ötkaziş tugaşini kutadi (ko'pi bilan limit). Dastur yopilayotganda çaqiriladi:
// yarmida uzilsa bekor qilingan hujjatlar ötkazilmagan holda qoladi. Natija: tugagan bölsa true.
func (s *Server) WaitRepost(limit time.Duration) bool {
	for end := time.Now().Add(limit); s.RepostRunning(); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			return false
		}
	}
	return true
}

// repostReport - oxirgi qayta ötkaziş natijasi (GET /api/v1/repost, `last`).
type repostReport struct {
	At       time.Time        `json:"at"`
	Done     bool             `json:"done"`
	Reposted int              `json:"reposted"`
	Failed   []map[string]any `json:"failed_list"`
	Late     []map[string]any `json:"late"`
}

func (s *Server) saveRepostReport(ctx context.Context, ss storage.SettingsStore, res repostResult) error {
	b, err := json.Marshal(repostReport{At: time.Now().UTC(), Done: len(res.failed) == 0, Reposted: res.done, Failed: orEmpty(res.failed), Late: orEmpty(res.late)})
	if err != nil {
		return err
	}
	return ss.SetSetting(ctx, settingRepostLast, string(b))
}

// lastRepost - oxirgi natija; ötmaganlar röyxatidan keyin ötkazilgan yoki öçirilganlari (left'da yöqlari) çiqariladi.
func (s *Server) lastRepost(ctx context.Context, ss storage.SettingsStore, left []repostItem) (*repostReport, error) {
	v, ok, err := ss.Setting(ctx, settingRepostLast)
	if err != nil || !ok || v == "" {
		return nil, err
	}
	var rep repostReport
	if err := json.Unmarshal([]byte(v), &rep); err != nil {
		return nil, fmt.Errorf("oxirgi qayta o'tkazish natijasi buzilgan: %w", err)
	}
	open := make(map[string]bool, len(left))
	for _, it := range left {
		open[it.ID] = true
	}
	failed := []map[string]any{}
	for _, f := range rep.Failed {
		if id, _ := f["id"].(string); open[id] || f["posted"] == true {
			failed = append(failed, f)
		}
	}
	rep.Failed = failed
	return &rep, nil
}

type repostItem struct {
	Doc    string    `json:"doc"`
	ID     string    `json:"id"`
	Period time.Time `json:"period"`
	Date   time.Time `json:"date"` // hujjat sanasi (navbatga tuşgan payt): keyin surilgan bölsa Period yangilanadi; nol - eski navbat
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

// GET /api/v1/repost - holat: buzilgan sana, navbat, hozir bajarilayotgani va oxirgi natija (UI ogohlantirishi uchun).
func (s *Server) handleRepostStatus(w http.ResponseWriter, r *http.Request) {
	ss, err := s.settings()
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"sequence_from": nil, "pending": 0, "running": false, "last": nil})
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
	out := map[string]any{"sequence_from": nilIfEmpty(from), "running": s.RepostRunning(), "last": nil}
	var left []repostItem
	if q != nil {
		if left, err = s.unpostedItems(r.Context(), q); err != nil {
			writeError(w, err)
			return
		}
	}
	out["pending"] = len(left)
	// Holat hammaga oçiq (ogohlantiriş uçun), natija röyxatida esa hujjat raqami va qoldiq bor - faqat administratorga.
	if p := principalOf(r); p == nil || p.Admin {
		last, err := s.lastRepost(r.Context(), ss, left)
		if err != nil {
			writeError(w, err)
			return
		}
		if last != nil {
			out["last"] = last
		}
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
	if !s.repostBusy.CompareAndSwap(false, true) {
		writeError(w, errRepostRunning)
		return
	}
	defer s.repostBusy.Store(false)
	// Sahifa yopilsa ham jarayon oxirigaça boradi, navbat va belgini tozalaş bilan birga: yarmida uzilsa bekor qilingan
	// hujjatlar ötkazilmagan holda qolardi.
	ctx := context.WithoutCancel(r.Context())
	q, err := s.loadRepostQueue(ctx)
	if err != nil {
		writeError(w, err)
		return
	}
	var left []repostItem
	if q != nil {
		if left, err = s.unpostedItems(ctx, q); err != nil {
			writeError(w, err)
			return
		}
	}
	if len(left) > 0 && !req.Continue {
		writeError(w, fmt.Errorf("%w: oldingi qayta o'tkazish tugallanmagan (%d ta hujjat) - {\"continue\": true} bilan davom ettiring", storage.ErrStaleState, len(left)))
		return
	}
	if q != nil && req.Continue {
		if q, err = s.refreshQueue(ctx, q, left); err != nil {
			writeError(w, err)
			return
		}
		if err := s.saveRepostQueue(ctx, q); err != nil {
			writeError(w, err)
			return
		}
	} else { // navbat yöq yoki undagi hamma hujjatni foydalanuvçi özi ötkazgan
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
	res, err := s.runRepost(ctx, q)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := s.saveRepostReport(ctx, ss, res); err != nil {
		writeError(w, err)
		return
	}
	if len(res.failed) > 0 {
		if left, err = s.unpostedItems(ctx, q); err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"done": false, "reposted": res.done, "pending": len(left), "failed": res.failed[0], "failed_list": res.failed, "late": orEmpty(res.late)})
		return
	}
	// Tugadi: navbat tozalanadi, buzilish belgisi (agar shu sanadan keyin bo'lsa) olib tashlanadi.
	if err := ss.SetSetting(ctx, settingRepostQueue, ""); err != nil {
		writeError(w, err)
		return
	}
	cur, _, err := ss.Setting(ctx, settingSequenceFrom)
	if err != nil {
		writeError(w, err)
		return
	}
	if cur != "" {
		if t, err := time.Parse(time.RFC3339Nano, cur); err != nil || !t.Before(q.From) {
			if err := ss.SetSetting(ctx, settingSequenceFrom, ""); err != nil {
				writeError(w, err)
				return
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"done": true, "reposted": res.done, "pending": 0, "late": orEmpty(res.late), "ms": time.Since(started).Milliseconds()})
}

func orEmpty(l []map[string]any) []map[string]any {
	if l == nil {
		return []map[string]any{}
	}
	return l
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
	sortRepost(items)
	return items, nil
}

// sortRepost - (sana, id) tartibi.
func sortRepost(items []repostItem) {
	sort.Slice(items, func(i, j int) bool {
		if !items[i].Period.Equal(items[j].Period) {
			return items[i].Period.Before(items[j].Period)
		}
		return items[i].ID < items[j].ID // UUIDv7 — yaratilish tartibi
	})
}

// unpostedItems - navbatdagi haqiqatan ötkazilmagan hujjatlar: foydalanuvçi özi ötkazgan, öçirgan yoki öçirişga
// belgilaganlari kirmaydi. Navbat töxtagandan keyin sanasi surilgan hujjatning Period'i yangi sana böladi.
func (s *Server) unpostedItems(ctx context.Context, q *repostQueue) ([]repostItem, error) {
	draft := map[[2]string]time.Time{} // ötkazilmagan hujjat -> uning sanasi
	seen := map[string]bool{}
	for _, it := range q.Items {
		if seen[it.Doc] {
			continue
		}
		seen[it.Doc] = true
		doc, ok := s.reg().Documents[it.Doc]
		if !ok {
			return nil, fmt.Errorf("navbatdagi hujjat turi %q sxemada yo'q", it.Doc)
		}
		recs, err := s.Store.Find(ctx, storage.Query{Table: postgres.DocumentTable(doc.Name), Where: []storage.Condition{
			{Column: "posted", Op: storage.OpEq, Value: false},
			{Column: "deleted", Op: storage.OpEq, Value: false},
		}})
		if err != nil {
			return nil, err
		}
		for _, rec := range recs {
			id := rec.ID
			d, _ := rec.Fields[metadata.DocumentDateColumn].(time.Time)
			draft[[2]string{it.Doc, id}] = d
		}
	}
	left := make([]repostItem, 0, len(q.Items))
	for _, it := range q.Items {
		d, ok := draft[[2]string{it.Doc, it.ID}]
		if !ok {
			continue
		}
		if !it.Date.IsZero() && !d.IsZero() && !d.Equal(it.Date) {
			it.Period, it.Date = d, d
		}
		left = append(left, it)
	}
	return left, nil
}

// refreshQueue - davom ettiriş uçun navbat: ötkazilmay qolganlar (left) va buzilgan sanadan keyingi HAMMA ötkazilgan
// hujjat - foydalanuvçi töxtaş paytida özi ötkazgan yoki yangi yozganlari ham.
func (s *Server) refreshQueue(ctx context.Context, q *repostQueue, left []repostItem) (*repostQueue, error) {
	ss, err := s.settings()
	if err != nil {
		return nil, err
	}
	from := q.From
	if len(q.Items) > 0 {
		from = q.Items[0].Period
	}
	cur, _, err := ss.Setting(ctx, settingSequenceFrom)
	if err != nil {
		return nil, err
	}
	if t, err := time.Parse(time.RFC3339Nano, cur); err == nil && t.Before(from) {
		from = t
	}
	for _, it := range left {
		if it.Period.Before(from) {
			from = it.Period
		}
	}
	if err := storage.CheckPeriodLock(ctx, s.Store, from); err != nil {
		return nil, err
	}
	items, err := s.collectRepost(ctx, from)
	if err != nil {
		return nil, err
	}
	items = append(items, left...)
	sortRepost(items)
	return &repostQueue{From: from, Items: items}, nil
}

func sortedDocNames(reg *metadata.SchemaRegistry) []string {
	out := make([]string, 0, len(reg.Documents))
	for n := range reg.Documents {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// repostResult - bitta qayta ötkaziş natijasi.
type repostResult struct {
	done   int              // qayta ötkazilgan hujjatlar
	late   []map[string]any // öz sanasida ötmagan, oxirida ötkazilganlari (hammasi ötkazilgan)
	failed []map[string]any // ötmay qolganlari
}

// runRepost — 1) navbatdagi hali o'tkazilgan hujjatlarni TESKARI tartibda bekor qiladi; 2) o'tkazilmaganlarini
// XRONOLOGIK tartibda qayta o'tkazadi. Har o'tkazilgan hujjat navbatdan chiqariladi (saqlanadi).
//
// Öz sanasida ötmagan hujjat navbatni TÖXTATMAYDI (0.56.2): qolganlari ötadi, u esa oxirida qayta sinaladi. Bu
// hujjatlarning hammasi navbatdan oldin ötkazilgan edi - demak hammasi turganda qoldiq yetadi va oxirida ular ham ötadi
// (yetmasligi faqat kun içidagi tartibdan: tölov 10:04, pul 15:45 da kelgan). Qoldiq tekşiruvi har safar işlaydi.
// Haqiqatan ötmaydigan hujjat (navbat turganda özgartirilgan) yolğiz özi ötkazilmagan holda qoladi.
func (s *Server) runRepost(ctx context.Context, q *repostQueue) (repostResult, error) {
	reg := s.reg()
	var res repostResult
	isPosted := func(it *repostItem, doc *metadata.DocumentDef) (posted bool, number any, err error) {
		recs, err := s.Store.Find(ctx, storage.Query{Table: postgres.DocumentTable(doc.Name), Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: it.ID}}, Limit: 1})
		if err != nil {
			return false, nil, err
		}
		if len(recs) == 0 {
			return false, nil, nil
		}
		if it.Date.IsZero() {
			it.Date, _ = recs[0].Fields[metadata.DocumentDateColumn].(time.Time)
		}
		posted, _ = recs[0].Fields["posted"].(bool)
		return posted, recs[0].Fields["number"], nil
	}
	describe := func(it repostItem, number any, e error) map[string]any {
		_, code := classify(e)
		return map[string]any{"doc": it.Doc, "id": it.ID, "number": number, "period": it.Period, "error": e.Error(), "code": code}
	}
	// Hujjatning özidagi sabab (qoldiq, davr, skript xatosi) - boşqa hujjatlar davom etadi; tizim xatosida töxtaladi.
	business := func(e error) bool {
		status, _ := classify(e)
		return status < http.StatusInternalServerError && ctx.Err() == nil
	}
	// 1) Bekor qilish (oxiridan). Bekor bölmagan hujjat va undan oldingilari ötkazilgan holda qoladi, keyingilari esa
	// 2-qadamda joyiga qaytadi.
	for i := len(q.Items) - 1; i >= 0; i-- {
		it := &q.Items[i]
		doc, ok := reg.Documents[it.Doc]
		if !ok {
			return res, fmt.Errorf("navbatdagi hujjat turi %q sxemada yo'q", it.Doc)
		}
		posted, number, err := isPosted(it, doc)
		if err != nil {
			return res, err
		}
		if !posted {
			continue
		}
		// Bekor qilish bosqichida qoldiq vaqtincha manfiy bo'ladi (hujjatlar darhol qayta o'tkaziladi) - non_negative
		// bu yerda tekshirilmaydi, qayta o'tkazishda tekshiriladi (2026-12-19). «Keyingi hujjat» ham bloklamaydi
		// (0.56.1): keyingilarining hammasi şu navbatda, sanasi bir xil hujjatlarda esa ötkaziş tartibi navbat (yaratiliş)
		// tartibidan farq qilişi mumkin - bloklansa navbat hamişa şu yerda töxtab qolardi.
		uctx := document.WithLaterAsSequence(document.WithoutBalanceCheck(ctx))
		if err := document.Unpost(document.WithSchema(uctx, s.reg()), s.Store, doc, it.ID); err != nil {
			f := describe(*it, number, err)
			f["posted"] = true // bekor bölmadi: ötkazilgan holda qoldi
			res.failed = append(res.failed, f)
			if !business(err) {
				_ = s.saveRepostQueue(ctx, q)
				return res, nil
			}
			break
		}
	}
	// 2) Qayta o'tkazish (boshidan). postOne: hujjat ötdi yoki navbatdan çiqdi - e nil.
	postOne := func(it *repostItem) (number any, e, err error) {
		doc := reg.Documents[it.Doc]
		posted, _, err := isPosted(it, doc)
		if err != nil || posted {
			return nil, nil, err
		}
		header, sections, err := s.fetchDocument(ctx, doc, it.ID)
		if errors.Is(err, storage.ErrNotFound) { // hujjat o'chirilgan - navbatdan chiqariladi
			return nil, nil, nil
		}
		if err != nil {
			return nil, nil, err
		}
		if del, _ := header.Fields["deleted"].(bool); del {
			return nil, nil, nil
		}
		hv := make(map[string]any, len(header.Fields))
		for k, v := range header.Fields {
			hv[k] = v
		}
		sv := make(map[string][]map[string]any, len(sections))
		for k, rows := range sections {
			sv[k] = rows
		}
		number = header.Fields["number"]
		if _, e = posting.PostDocument(ctx, reg, s.Store, posting.Input{
			Document: doc, DocumentID: it.ID, Period: it.Period, Operative: false, Header: hv, Sections: sv, ExpectVersion: recordVersion(header),
		}); e == nil {
			res.done++
		}
		return number, e, nil
	}
	reason := map[[2]string]map[string]any{} // ötmagan hujjat -> BIRINÇI sababi (öz sanasidagisi)
	for {
		var kept []repostItem // şu aylanişda ötmaganlari
		rest := q.Items
		progress := false
		for len(rest) > 0 {
			it := rest[0]
			number, e, err := postOne(&it)
			if err != nil {
				return res, err
			}
			k := [2]string{it.Doc, it.ID}
			if e != nil {
				if !business(e) {
					_ = s.saveRepostQueue(ctx, q)
					res.failed = append(res.failed, describe(it, number, e))
					return res, nil
				}
				if reason[k] == nil {
					reason[k] = describe(it, number, e)
				}
				kept = append(kept, it)
				rest = rest[1:]
				continue
			}
			progress = true
			if r := reason[k]; r != nil {
				res.late = append(res.late, r)
			}
			rest = rest[1:]
			q.Items = append(append([]repostItem(nil), kept...), rest...)
			if err := s.saveRepostQueue(ctx, q); err != nil {
				return res, err
			}
		}
		q.Items = kept
		if len(kept) == 0 || !progress {
			break
		}
	}
	for _, it := range q.Items {
		res.failed = append(res.failed, reason[[2]string{it.Doc, it.ID}])
	}
	if len(res.failed) > 0 {
		if err := s.saveRepostQueue(ctx, q); err != nil {
			return res, err
		}
		s.advanceSequence(ctx, q)
	}
	return res, nil
}

// advanceSequence - töxtagan navbatda `sequence_from` ni navbatning birinçi hujjati sanasiga suradi: undan oldingilari
// tartib bilan qayta ötkazilgan. Belgi navbat boşlangan sanadan oldin bölsa (foydalanuvçi keçroq sanani tanlagan) -
// tegilmaydi.
func (s *Server) advanceSequence(ctx context.Context, q *repostQueue) {
	ss, err := s.settings()
	if err != nil || len(q.Items) == 0 {
		return
	}
	cur, _, err := ss.Setting(ctx, settingSequenceFrom)
	if err != nil {
		return
	}
	if t, err := time.Parse(time.RFC3339Nano, cur); err == nil && t.Before(q.From) {
		return
	}
	_ = ss.SetSetting(ctx, settingSequenceFrom, q.Items[0].Period.UTC().Format(time.RFC3339Nano))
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
