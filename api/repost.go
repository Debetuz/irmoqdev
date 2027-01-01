package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/internal/sequence"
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
// (storage.LockSettings) yana orqaga suradi va davom ettiriş öşa sanadan boşlanadi.

const (
	settingSequenceFrom = storage.SettingSequenceFrom // RFC3339; bo'sh — ketma-ketlik buzilmagan (guruhlari - storage.SequenceMark)
	settingRepostQueue  = storage.SettingRepostQueue  // JSON navbat; bo'sh — navbat yo'q
	settingRepostCheck  = "repost_check"              // JSON: jami qoldig'i hali tekşirilmagan hujjatlar (recheckRepost); böş - yöq
	settingRepostLock   = "repost_queue_lock"         // qiymatsiz: navbatni özgartiruvçi tranzaksiyalar navbati (lockRepostQueue)
	settingRepostLast   = "repost_last"               // JSON: oxirgi qayta ötkaziş natijasi (repostReport)
	settingRepostClear  = "repost_cleared"            // JSON: belgi oxirgi marta qölda olib taşlangani (repostClear)
)

// errRepostRunning - qayta ötkaziş hozir bajarilmoqda: ikkinçisi ham, boşqa ötkaziş va bekor qilişlar ham (postgate.go)
// tugaşini kutadi.
var errRepostRunning = errors.New("qayta o'tkazish hozir bajarilmoqda - tugashini kuting")

// errRepostPartial - navbatda jorij qoldiqni sörov bilan öqiydigan hujjat bor: sanagaça tiklab bölmaydi.
var errRepostPartial = errors.New("sanagaça tiklab bölmaydi")

// errRepostStopped - töxtagan navbatdagi hujjat guruhlab ötkazilmaydi: qoldiqlar töliq emas, uni navbat tartib bilan ötkazadi.
var errRepostStopped = errors.New("hujjat töxtagan qayta ötkaziş navbatida")

// RepostShutdownWait - yopilayotgan dastur qayta ötkaziş tugaşini şunça kutadi; ulgurmasa navbat bazada qoladi va
// keyingi işga tuşişda «Davom etiş» bilan tugatiladi.
const RepostShutdownWait = 10 * time.Minute

// RepostRunning - hujjatlar hozir qayta ötkazilmoqdami.
func (s *Server) RepostRunning() bool { return s.gate.busy() }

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
	To       *time.Time       `json:"to,omitempty"` // sanagaça tiklangan bölsa
}

// readRepostReport - oxirgi natija; nil - hali bölmagan.
func readRepostReport(ctx context.Context, ss storage.SettingsStore) (*repostReport, error) {
	v, ok, err := ss.Setting(ctx, settingRepostLast)
	if err != nil || !ok || v == "" {
		return nil, err
	}
	var rep repostReport
	if err := json.Unmarshal([]byte(v), &rep); err != nil {
		return nil, fmt.Errorf("oxirgi qayta o'tkazish natijasi buzilgan: %w", err)
	}
	return &rep, nil
}

func (s *Server) saveRepostReport(ctx context.Context, ss storage.SettingsStore, res repostResult, to *time.Time) error {
	b, err := json.Marshal(repostReport{At: time.Now().UTC(), Done: len(res.failed) == 0, Reposted: res.done, Failed: orEmpty(res.failed), Late: orEmpty(res.late), To: to})
	if err != nil {
		return err
	}
	return ss.SetSetting(ctx, settingRepostLast, string(b))
}

// lastRepost - oxirgi natija; ötmaganlar röyxatidan keyin ötkazilgan yoki öçirilganlari (left'da yöqlari) çiqariladi.
func (s *Server) lastRepost(ctx context.Context, ss storage.SettingsStore, left []repostItem) (*repostReport, error) {
	rep, err := readRepostReport(ctx, ss)
	if err != nil || rep == nil {
		return nil, err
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
	return rep, nil
}

type repostItem struct {
	Doc    string    `json:"doc"`
	ID     string    `json:"id"`
	Period time.Time `json:"period"`
	Seq    string    `json:"seq,omitempty"`   // birinçi harakat id'si (UUIDv7 - ötkaziş tartibi); ötkazilmaganida böş
	Print  string    `json:"print,omitempty"` // kelişuvli hujjat: ötkazilgan mazmunining izi (approval_print.go)
	Date   time.Time `json:"date"`            // hujjat sanasi (dateQueue): keyin surilgan bölsa Period yangilanadi; nol - 0.62 gaça yozilgan navbat
	Done   bool      `json:"done,omitempty"`  // foydalanuvçi hal qildi (settleQueued): endi navbatniki emas
}

type repostQueue struct {
	From  time.Time    `json:"from"`
	All   bool         `json:"all,omitempty"` // hamma hujjat, faqat tartibga bog'liqlari emas (0.59)
	Items []repostItem `json:"items"`
	// To - şu paytgaça (kiradi); nil - oxirigaça. Mark - boşlanişdagi buzilgan sana (faqat To bilan kerak).
	To   *time.Time `json:"to,omitempty"`
	Mark string     `json:"mark,omitempty"`
	// Keys - navbat boğlagan guruhlar (`sequence_by`, repostscope.go); böş - butun baza. Stray - qayta ötkazilgan hujjat
	// yozib yuborgan, navbatga kirmagan guruhlar: tugagaç belgi ularda qoladi.
	Keys  []storage.SequenceKey `json:"keys,omitempty"`
	Stray []storage.SequenceKey `json:"stray,omitempty"`

	continued bool // töxtab davom ettirilgan: orada hujjatlar özgargan bölişi mumkin (repost_beyond.go)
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
	return readRepostQueue(ctx, ss)
}

// lockRepostQueue - navbatni tranzaksiya içida özgartiriş uçun öqiydi. Avval qulf qatori yoziladi: PostgreSQL'da ikkinçi
// tranzaksiya şu yerda birinçisining Commit'ini kutadi va navbatning yangi holatini köradi (SQLite'da yozuvçi bitta).
func lockRepostQueue(ctx context.Context, ts storage.SettingsStore) (*repostQueue, error) {
	if err := ts.SetSetting(ctx, settingRepostLock, ""); err != nil {
		return nil, err
	}
	return readRepostQueue(ctx, ts)
}

// waiting - navbatda ötkazilişini kutayotgan hujjat; nil - bunday hujjat yoki navbatning özi yöq.
func (q *repostQueue) waiting(id string) *repostItem {
	if q == nil {
		return nil
	}
	for i := range q.Items {
		if it := &q.Items[i]; it.ID == id && !it.Done {
			return it
		}
	}
	return nil
}

// queuedIDs - töxtagan navbatga tegişli hujjatlar; nil - navbat yöq. Ular orasida ötkazilgani ham bor: ötkazilmagani -
// vaqtinça bekor qilingan.
func (s *Server) queuedIDs(ctx context.Context) (map[string]*repostItem, error) {
	if _, ok := s.Store.(storage.SettingsStore); !ok {
		return nil, nil
	}
	q, err := s.loadRepostQueue(ctx)
	if err != nil || q == nil {
		return nil, err
	}
	ids := make(map[string]*repostItem, len(q.Items))
	for i, it := range q.Items {
		if !it.Done {
			ids[it.ID] = &q.Items[i]
		}
	}
	return ids, nil
}

// docRef - hujjat: sxemadagi nomi va id'si. Version (0 dan katta) - amal hujjatning özini yozmaydi, u şu versiyada öqilgan.
type docRef struct {
	Doc, ID string
	Version int64
}

// settleQueued - hujjat ataylab ötkazilmagan holda qoldirildi (ötkazişdan çiqarildi, öçirişga belgilandi, almaşuv manbasida
// ötkazilmagan): töxtagan navbat uni endi qayta ötkazmaydi. Bekor qiliş tranzaksiyasi içida çaqiriladi: aks holda atayin
// qoralama bilan uzilişdan qolgan qoralamani farqlab bölmaydi. Element röyxatda qoladi - navbat boşlanğiçi surilmasin.
// Oldingi, uzilgan amaldan qolgan tiklaş yozuvi ham kerak emas (unposted.go).
//
// Navbatdan çiqqan hujjatning özi ham şu tranzaksiyada yozilgan bölişi şart: navbatdagisi boşqa bazaga ötkazilgan bölib
// ketadi, özgariş jurnalga tuşmasa u yerda ötkazilganiça qolardi (O23); qölda ötkazilayotgani esa versiyada töxtaydi (O25).
// Çaqiruvçi yozmagan bölsa (docRef.Version) şu yerda yoziladi. Qulflar tartibi hamma joyda bir xil: hujjat, navbat, tiklaş
// yozuvi, tugun holati (exchange.go) - aks holda ikki server bir-birini kutib qolardi.
func settleQueued(ctx context.Context, tx storage.Tx, docs ...docRef) error {
	ts, ok := tx.(storage.SettingsStore)
	if !ok {
		return nil
	}
	// Odatda navbat ham, yozuv ham yöq: qulfsiz qaraladi, bekor qilişlar bir-birini kutmaydi. Yozuv oldin öqiladi:
	// queueUnposted uni bitta tranzaksiyada navbatga almaştiradi.
	open := map[string]bool{}
	for _, d := range docs {
		v, _, err := ts.Setting(ctx, unpostedKey(d.Doc, d.ID))
		if err != nil {
			return err
		}
		open[d.ID] = v != ""
	}
	q, err := readRepostQueue(ctx, ts)
	if err != nil {
		return err
	}
	docs = slices.DeleteFunc(slices.Clone(docs), func(d docRef) bool { return !open[d.ID] && q.waiting(d.ID) == nil })
	if len(docs) == 0 {
		return nil
	}
	for _, d := range docs {
		if d.Version > 0 {
			if err := tx.Update(ctx, postgres.DocumentTable(d.Doc), d.ID, map[string]any{"posted": false}, d.Version); err != nil {
				return fmt.Errorf("Document.%s %s: %w", d.Doc, d.ID, err)
			}
		}
	}
	if q, err = lockRepostQueue(ctx, ts); err != nil {
		return err
	}
	changed := false
	for _, d := range docs {
		if err := storage.DropSetting(ctx, tx, unpostedKey(d.Doc, d.ID)); err != nil {
			return err
		}
		if it := q.waiting(d.ID); it != nil {
			it.Done, changed = true, true
		}
	}
	if !changed {
		return nil
	}
	return writeSetting(ctx, ts, settingRepostQueue, q)
}

func readRepostQueue(ctx context.Context, ss storage.SettingsStore) (*repostQueue, error) {
	v, _, err := ss.Setting(ctx, settingRepostQueue)
	if err != nil {
		return nil, err
	}
	return decodeRepostQueue(v)
}

// queueReader - har hujjat uçun navbatning bazadagi hozirgi holati; matni özgarmagan bölsa qayta yoyilmaydi (navbat katta
// bölişi mumkin).
type queueReader struct {
	s   *Server
	raw string
	q   *repostQueue
}

func (r *queueReader) waiting(ctx context.Context, id string) (*repostItem, error) {
	ss, err := r.s.settings()
	if err != nil {
		return nil, err
	}
	v, _, err := ss.Setting(ctx, settingRepostQueue)
	if err != nil {
		return nil, err
	}
	if v != r.raw {
		q, err := decodeRepostQueue(v)
		if err != nil {
			return nil, err
		}
		r.raw, r.q = v, q
	}
	return r.q.waiting(id), nil
}

func decodeRepostQueue(v string) (*repostQueue, error) {
	if v == "" {
		return nil, nil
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
		if len(left) > 0 && q.To != nil {
			out["to"] = q.To // davom ettirişda uzaytiriş mumkin
		}
		if v, _, err := ss.Setting(r.Context(), settingRepostClear); err != nil {
			writeError(w, err)
			return
		} else if v != "" {
			out["cleared"] = json.RawMessage(v)
		}
		// Guruhlari maʼlum bölsa - faqat şularga boğliq hujjatlar qayta ötkaziladi.
		if mark, err := storage.ReadSequence(r.Context(), ss); err != nil {
			slog.Warn("ketma-ketlik belgisi", "error", err) // sahifa oçilsin: belgini almaştiriş yöli şu yerda
		} else if keys := s.scopedKeys(mark); keys != nil {
			if out["sequence_keys"], err = s.describeKeys(r.Context(), keys); err != nil {
				writeError(w, err)
				return
			}
			out["sequence_keys_total"] = len(keys)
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
	From     string  `json:"from"`
	Continue bool    `json:"continue"`
	To       *string `json:"to"`  // YYYY-MM-DD (kun oxirigaça) yoki RFC3339; böş - oxirigaça. Continue: berilmasa çegara öşa, berilsa uzaytiriladi
	All      bool    `json:"all"` // tartibga bog'liq bölmagan hujjatlar ham (masalan ötkaziş skripti özgargan)
}

// POST /api/v1/repost {from?, continue?} — faqat admin.
func (s *Server) handleRepost(w http.ResponseWriter, r *http.Request) {
	var req repostRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	out, err := s.execRepost(r.Context(), req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// execRepost - qayta ötkaziş: sahifadagi tugma va reglament işi (repostJob) uçun bitta yöl. Natija - javob tanasi.
func (s *Server) execRepost(ctx context.Context, req repostRequest) (map[string]any, error) {
	ss, err := s.settings()
	if err != nil {
		return nil, err
	}
	if err := s.gate.begin(); err != nil {
		return nil, err
	}
	s.publishRepost(true)
	defer func() {
		s.gate.end()
		s.publishRepost(false)
	}()
	// Sahifa yopilsa ham jarayon oxirigaça boradi, navbat va belgini tozalaş bilan birga: yarmida uzilsa bekor qilingan
	// hujjatlar ötkazilmagan holda qolardi.
	ctx = context.WithoutCancel(ctx)
	q, err := s.loadRepostQueue(ctx)
	if err != nil {
		return nil, err
	}
	var left []repostItem
	if q != nil {
		if left, err = s.unpostedItems(ctx, q); err != nil {
			return nil, err
		}
	}
	if len(left) > 0 && !req.Continue {
		return nil, fmt.Errorf("%w: oldingi qayta o'tkazish tugallanmagan (%d ta hujjat) - {\"continue\": true} bilan davom ettiring", storage.ErrStaleState, len(left))
	}
	if q != nil && req.Continue {
		if req.To != nil {
			if err := q.extend(*req.To); err != nil {
				return nil, err
			}
		}
		if q, err = s.refreshQueue(ctx, q, left); err != nil {
			return nil, err
		}
		if err := s.checkRepostPartial(q); err != nil {
			return nil, err
		}
		if err := s.saveRepostQueue(ctx, q); err != nil {
			return nil, err
		}
	} else { // navbat yöq yoki undagi hamma hujjatni foydalanuvçi özi ötkazgan
		fromStr := req.From
		if fromStr == "" {
			if fromStr, _, err = ss.Setting(ctx, settingSequenceFrom); err != nil {
				return nil, err
			}
		}
		if fromStr == "" {
			return nil, fmt.Errorf("\"from\" berilmagan va ketma-ketlik buzilmagan — qayta o'tkazish kerak emas")
		}
		from, err := time.Parse(time.RFC3339Nano, fromStr)
		if err != nil {
			return nil, fmt.Errorf("\"from\" RFC3339 emas: %w", err)
		}
		if err := storage.CheckPeriodLock(ctx, s.Store, from); err != nil {
			return nil, err
		}
		q = &repostQueue{From: from, All: req.All}
		if req.To != nil {
			if q.To, err = parseRepostTo(*req.To, from); err != nil {
				return nil, err
			}
		}
		if q.Mark, _, err = ss.Setting(ctx, settingSequenceFrom); err != nil {
			return nil, err
		}
		mark, err := storage.ReadSequence(ctx, ss)
		if err != nil {
			return nil, err
		}
		if keys := s.startScope(mark, from, q.All); keys != nil {
			sc, err := s.collectScope(ctx, keys, from, q.To)
			if err != nil {
				return nil, err
			}
			q.Items, q.Keys = sc.items, sc.keys
		} else if q.Items, err = s.collectRepost(ctx, from, q.To, q.All); err != nil {
			return nil, err
		}
		if err := s.checkRepostPartial(q); err != nil {
			return nil, err
		}
		if err := s.saveRepostQueue(ctx, q); err != nil {
			return nil, err
		}
	}

	s.gate.hold(q.Items)
	started := time.Now()
	res, err := s.runRepost(ctx, q)
	if err != nil {
		return nil, err
	}
	if err := s.saveRepostReport(ctx, ss, res, q.To); err != nil {
		return nil, err
	}
	if len(res.failed) > 0 {
		if left, err = s.unpostedItems(ctx, q); err != nil {
			return nil, err
		}
		return map[string]any{"done": false, "reposted": res.done, "pending": len(left), "failed": res.failed[0], "failed_list": res.failed, "late": orEmpty(res.late)}, nil
	}
	// Tugadi: navbat tozalanadi, buzilish belgisi (agar shu sanadan keyin bo'lsa) olib tashlanadi.
	if err := ss.SetSetting(ctx, settingRepostQueue, ""); err != nil {
		return nil, err
	}
	if err := s.finishSequence(ctx, ss, q); err != nil {
		return nil, err
	}
	return map[string]any{"done": true, "reposted": res.done, "pending": 0, "late": orEmpty(res.late), "to": q.To, "ms": time.Since(started).Milliseconds()}, nil
}

// repostJob - reglament işi (`action: repost`, 0.59): ketma-ketlik buzilgan yoki oldingi qayta ötkaziş töxtagan bölsa
// tiklaydi, aks holda heç narsa qilmaydi. Ötmay qolgan hujjat - iş xatosi, sabablari tarixda.
func (s *Server) repostJob(ctx context.Context) (map[string]any, error) {
	ss, err := s.settings()
	if err != nil {
		return nil, err
	}
	from, _, err := ss.Setting(ctx, settingSequenceFrom)
	if err != nil {
		return nil, err
	}
	q, err := s.loadRepostQueue(ctx)
	if err != nil {
		return nil, err
	}
	var left []repostItem
	if q != nil {
		if left, err = s.unpostedItems(ctx, q); err != nil {
			return nil, err
		}
	}
	if from == "" && len(left) == 0 {
		return map[string]any{"created": 0, "log": []string{"ketma-ketlik buzilmagan"}}, nil
	}
	out, err := s.execRepost(ctx, repostRequest{Continue: len(left) > 0})
	if err != nil {
		return nil, err
	}
	lines := []string{fmt.Sprintf("%v ta hujjat qayta ötkazildi", out["reposted"])}
	add := func(what string, list []map[string]any) {
		for _, f := range list {
			lines = append(lines, fmt.Sprintf("%s: %v %v: %v", what, f["doc"], f["number"], f["error"]))
		}
	}
	late, _ := out["late"].([]map[string]any)
	add("vaqtini tekşiring", late)
	failed, _ := out["failed_list"].([]map[string]any)
	add("ötmadi", failed)
	res := map[string]any{"created": 0, "log": lines}
	if len(failed) > 0 {
		return res, fmt.Errorf("%d ta hujjat ötmadi, sahifa: Система - Восстановление последовательности", len(failed))
	}
	return res, nil
}

// parseRepostTo - "sanagaça" çegarasi; böş matn - çegara yöq.
func parseRepostTo(v string, from time.Time) (*time.Time, error) {
	if v == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339Nano, v)
	if err != nil {
		if t, err = time.Parse("2006-01-02", v); err != nil {
			return nil, fmt.Errorf("\"to\" YYYY-MM-DD yoki RFC3339 bölişi kerak: %w", err)
		}
		t = t.AddDate(0, 0, 1).Add(-time.Microsecond) // kun oxirigaça (PostgreSQL aniqligi - mikrosoniya)
	}
	if t.Before(from) {
		return nil, fmt.Errorf("\"to\" (%s) \"from\" dan (%s) oldin", t.Format("02.01.2006"), from.Format("02.01.2006"))
	}
	return &t, nil
}

// checkRepostPartial - sanagaça tiklaşda keyingi davrni sörov orqali körib qoladigan hujjat bölmasin (hali heç narsa
// bekor qilinmagan).
func (s *Server) checkRepostPartial(q *repostQueue) error {
	if q.To == nil {
		return nil
	}
	reg, seen := s.reg(), map[string]bool{}
	for _, it := range q.Items {
		if seen[it.Doc] {
			continue
		}
		seen[it.Doc] = true
		if r := reg.Documents[it.Doc].ReadsCurrentByQuery(reg); r != "" {
			return fmt.Errorf("%w: Document.%s skripti Register.%s jorij qoldig'ini sörov (query.run) bilan öqiydi - `balances` işlating yoki \"to\" siz qayta ötkazing",
				errRepostPartial, it.Doc, r)
		}
	}
	return nil
}

// finishSequence - qayta ötkaziş töliq tugadi: buzilgan sana belgisi yangilanadi. Oxirigaça tiklangan bölsa olinadi.
// Sanagaça bölsa çegaradan keyingi birinçi tartibga bog'liq hujjatga suriladi: u eski natijada qolgan. Belgi boşida yöq
// bölsa (keyingilarining natijasi ham özgarmagan) qöyilmaydi; navbatning özi bekor qilişda qöygani esa taşlanadi.
func (s *Server) finishSequence(ctx context.Context, ss storage.SettingsStore, q *repostQueue) error {
	if len(q.Keys) > 0 {
		left := q.Stray
		if q.To != nil {
			after, keys := q.To.Add(time.Microsecond), slices.Clone(q.Keys)
			for i := range keys {
				keys[i].From = after
			}
			sc, err := s.collectScope(ctx, keys, after, nil)
			if err != nil {
				return err
			}
			left = storage.MergeSequenceKeys(left, sc.first(keys))
		}
		return storage.SetSequence(ctx, s.Store, scopeMark(left))
	}
	cur, _, err := ss.Setting(ctx, settingSequenceFrom)
	if err != nil {
		return err
	}
	if q.To == nil {
		if cur == "" {
			return nil
		}
		if t, err := time.Parse(time.RFC3339Nano, cur); err == nil && t.Before(q.From) {
			return nil
		}
		return storage.SetSequence(ctx, s.Store, storage.SequenceMark{})
	}
	next := q.Mark
	t, err := time.Parse(time.RFC3339Nano, q.Mark)
	marked := q.Mark != "" && err == nil
	if q.All || q.Mark != "" && !(marked && (t.Before(q.From) || t.After(*q.To))) {
		after, err := s.collectRepost(ctx, q.To.Add(time.Microsecond), nil, false)
		if err != nil {
			return err
		}
		if next = ""; len(after) > 0 {
			next = after[0].Period.UTC().Format(time.RFC3339Nano)
		}
		if marked && t.Before(q.From) { // undan oldingi buzilişga tegilmagan
			next = q.Mark
		}
	}
	if next == cur { // guruhlari ham joyida qoladi
		return nil
	}
	mark := storage.SequenceMark{}
	if next != "" {
		if mark.From, err = time.Parse(time.RFC3339Nano, next); err != nil {
			return fmt.Errorf("ketma-ketlik belgisi noto'g'ri saqlangan (%q): %w", next, err)
		}
	}
	return storage.SetSequence(ctx, s.Store, mark)
}

// repostClear - belgi qayta ötkazmasdan olib taşlangani izi.
type repostClear struct {
	At     time.Time `json:"at"`
	User   string    `json:"user"`
	Reason string    `json:"reason"`
	From   string    `json:"from"` // olib taşlangan buzilgan sana
}

// POST /api/v1/repost/clear {reason} — faqat admin. Buzilgan sana belgisi hujjatlarga tegmasdan olinadi (1C «chegarani
// qölda suriş»): administrator farqni biladi va qabul qiladi. Sabab majburiy, izi sozlamada qoladi. Töxtagan navbat bölsa
// rad etiladi: ötkazilmagan hujjatlar esdan çiqib ketardi.
func (s *Server) handleRepostClear(w http.ResponseWriter, r *http.Request) {
	ss, err := s.settings()
	if err != nil {
		writeError(w, err)
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	req.Reason = strings.TrimSpace(req.Reason)
	if n := utf8.RuneCountInString(req.Reason); n == 0 || n > 500 {
		writeError(w, fmt.Errorf("\"reason\" (sabab) majburiy, köpi bilan 500 belgi"))
		return
	}
	ctx, release, err := s.gate.enter(noGateWait(r.Context()))
	if err != nil {
		writeError(w, err)
		return
	}
	defer release()
	q, err := s.loadRepostQueue(ctx)
	if err != nil {
		writeError(w, err)
		return
	}
	if q != nil {
		left, err := s.unpostedItems(ctx, q)
		if err != nil {
			writeError(w, err)
			return
		}
		if len(left) > 0 {
			writeError(w, fmt.Errorf("%w: qayta o'tkazish tugallanmagan (%d ta hujjat) - avval uni davom ettiring", storage.ErrStaleState, len(left)))
			return
		}
	}
	from, _, err := ss.Setting(ctx, settingSequenceFrom)
	if err != nil {
		writeError(w, err)
		return
	}
	if from == "" {
		writeError(w, fmt.Errorf("ketma-ketlik buzilmagan - olib taşlanadigan belgi yöq"))
		return
	}
	b, err := json.Marshal(repostClear{At: time.Now().UTC(), User: principalName(r), Reason: req.Reason, From: from})
	if err != nil {
		writeError(w, err)
		return
	}
	// Avval iz, keyin belgi: yarmida uzilsa belgi joyida qoladi.
	if err := ss.SetSetting(ctx, settingRepostClear, string(b)); err != nil {
		writeError(w, err)
		return
	}
	if err := storage.SetSequence(ctx, s.Store, storage.SequenceMark{}); err != nil {
		writeError(w, err)
		return
	}
	s.handleRepostStatus(w, r)
}

// publishRepost - hamma oçiq sahifaga: qayta ötkaziş boşlandi yoki tugadi (interfeys ogohlantirişni körsatadi).
func (s *Server) publishRepost(running bool) {
	s.live.publish(liveEvent{Type: "repost", Data: map[string]any{"running": running}})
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

// collectRepost — from va undan keyin harakati bor o'tkazilgan hujjatlar, (sana, id) tartibida. Faqat natijasi tartibga
// bog'liqlari (metadata.DocumentDef.OrderDependent, 0.59): kassa va bank hujjatlariga tegilmaydi. all - hammasi.
// to (nil - çegarasiz) ham kiradi.
func (s *Server) collectRepost(ctx context.Context, from time.Time, to *time.Time, all bool) ([]repostItem, error) {
	return s.collectRows(ctx, from, to, all, nil)
}

// collectRows - collectRepost, har harakat qatori row ga ham beriladi (jadval, hujjat, maydonlar).
func (s *Server) collectRows(ctx context.Context, from time.Time, to *time.Time, all bool, row func(table string, doc [2]string, fields map[string]any)) ([]repostItem, error) {
	reg := s.reg()
	periods, seqs := map[[2]string]time.Time{}, map[[2]string]string{}
	add := func(table, doc string) error {
		where := []storage.Condition{
			{Column: "recorder_type", Op: storage.OpEq, Value: doc},
			{Column: "period", Op: storage.OpGte, Value: from},
		}
		if to != nil {
			where = append(where, storage.Condition{Column: "period", Op: storage.OpLte, Value: *to})
		}
		recs, err := s.Store.Find(ctx, storage.Query{Table: table, Where: where})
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
			if row != nil {
				row(table, k, rec.Fields)
			}
			if cur, seen := periods[k]; !seen || p.Before(cur) {
				periods[k] = p
			}
			if mid := rec.ID; mid != "" && (seqs[k] == "" || mid < seqs[k]) {
				seqs[k] = mid
			}
		}
		return nil
	}
	for _, dn := range sortedDocNames(reg) {
		d := reg.Documents[dn]
		if !all && !d.OrderDependent(reg) {
			continue
		}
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
		items = append(items, repostItem{Doc: k[0], ID: k[1], Period: p, Seq: seqs[k]})
	}
	sortRepost(items)
	return items, nil
}

// sortRepost - sana, bir xil sanada esa asl ötkaziliş tartibi (harakat id'si): şunda oldin ötgan hujjat yana ötadi. Ötkazilmagan
// hujjatda harakat yöq - öz id'si (yaratiliş payti) olinadi; ikkalasi ham UUIDv7, demak vaqt böyiça soliştiriladi.
func sortRepost(items []repostItem) {
	sort.Slice(items, func(i, j int) bool {
		if !items[i].Period.Equal(items[j].Period) {
			return items[i].Period.Before(items[j].Period)
		}
		a, b := cmp.Or(items[i].Seq, items[i].ID), cmp.Or(items[j].Seq, items[j].ID)
		if a != b {
			return a < b
		}
		return items[i].ID < items[j].ID
	})
}

// unpostedItems - navbatdagi haqiqatan ötkazilmagan hujjatlar: foydalanuvçi özi ötkazgan, ataylab bekor qilgan (Done),
// öçirgan yoki öçirişga belgilaganlari kirmaydi. Navbat töxtagandan keyin sanasi surilgan hujjatning Period'i yangi sana böladi.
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
		if !ok || it.Done {
			continue
		}
		was := it.Date
		if was.IsZero() { // eski navbat: ötkazilganda hujjat sanasi harakat sanasi bilan bir xil edi
			was = it.Period
		}
		if !d.IsZero() && !d.Equal(was) {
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
	cur, err := storage.ReadSequence(ctx, ss)
	if err != nil {
		return nil, err
	}
	if !cur.From.IsZero() && cur.From.Before(from) {
		from = cur.From
	}
	for _, it := range left {
		if it.Period.Before(from) {
			from = it.Period
		}
	}
	if err := storage.CheckPeriodLock(ctx, s.Store, from); err != nil {
		return nil, err
	}
	next := &repostQueue{From: from, All: q.All, To: q.To, continued: true}
	var items []repostItem
	if keys := s.refreshScope(q, cur, left); keys != nil {
		for _, k := range keys { // töxtagan joydan oldingi guruh ham böladi (elektr uzilgan navbat)
			if k.From.Before(from) {
				from = k.From
			}
		}
		if err := storage.CheckPeriodLock(ctx, s.Store, from); err != nil {
			return nil, err
		}
		sc, err := s.collectScope(ctx, keys, from, q.To)
		if err != nil {
			return nil, err
		}
		next.From, next.Keys, items = from, sc.keys, sc.items
	} else if items, err = s.collectRepost(ctx, from, q.To, q.All); err != nil {
		return nil, err
	}
	items = append(items, left...)
	sortRepost(items)
	mark := q.Mark
	if q.To != nil && mark == "" { // töxtaş paytida özgariş bölgan bölişi mumkin: keyingi davr ham eskirgan deb olinadi
		mark = from.UTC().Format(time.RFC3339Nano)
	}
	next.Items, next.Mark = items, mark
	return next, nil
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

// repostFailure - ötmagan hujjat va sababi (failed_list). Natija faqat administratorga beriladi (handleRepost,
// handleRepostStatus) - nomlar yaşirilmaydi.
func (s *Server) repostFailure(ctx context.Context, it repostItem, number any, e error) map[string]any {
	c := s.errorCause(ctx, nil, e)
	out := map[string]any{"doc": it.Doc, "id": it.ID, "number": number, "period": it.Period, "error": c.Error, "code": c.Code}
	if c.Detail != "" {
		out["detail"] = c.Detail
	}
	if c.Info != nil {
		out["info"] = c.Info
	}
	return out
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
	scope := newScopeSet(q.Keys)
	var res repostResult
	ctx = storage.WithChangeOrigin(ctx, storage.ChangeOriginRepost)
	isPosted := func(it *repostItem, doc *metadata.DocumentDef) (posted bool, number any, err error) {
		recs, err := s.Store.Find(ctx, storage.Query{Table: postgres.DocumentTable(doc.Name), Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: it.ID}}, Limit: 1})
		if err != nil {
			return false, nil, err
		}
		if len(recs) == 0 {
			return false, nil, nil
		}
		posted, _ = recs[0].Fields["posted"].(bool)
		return posted, recs[0].Fields["number"], nil
	}
	describe := func(it repostItem, number any, e error) map[string]any { return s.repostFailure(ctx, it, number, e) }
	// Hujjatning özidagi sabab (qoldiq, davr, skript xatosi) - boşqa hujjatlar davom etadi; tizim xatosida töxtaladi.
	business := func(e error) bool {
		status, _ := classify(e)
		return status < http.StatusInternalServerError && ctx.Err() == nil
	}
	dated, err := s.dateQueue(ctx, q)
	if err != nil {
		return res, err
	}
	printed, err := s.printQueue(ctx, q)
	if err != nil {
		return res, err
	}
	if dated || printed {
		if err := s.saveRepostQueue(ctx, q); err != nil {
			return res, err
		}
	}
	if q.continued && q.To != nil {
		if err := s.saveRecheck(ctx, q); err != nil {
			return res, err
		}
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
	if s.RepostPause != nil {
		s.RepostPause()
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
		if q.To != nil && it.Period.After(*q.To) {
			return number, &repostBeyondError{To: *q.To, Date: it.Period}, nil
		}
		approved, e := s.approvalGateQueued(ctx, doc, it, header.Fields, sections)
		if e != nil {
			return number, e, nil
		}
		if _, e = posting.PostDocument(ctx, reg, s.Store, posting.Input{
			Document: doc, DocumentID: it.ID, Period: it.Period, Operative: false, Header: hv, Sections: sv, ExpectVersion: recordVersion(header),
			BalancesUpTo: q.To, Check: approved, OwnSequence: true,
		}); e == nil {
			res.done++
			if len(q.Keys) > 0 {
				stray, err := sequence.Posted(ctx, s.Store, doc, it.ID, scope.covers)
				if err != nil { // hujjat ötgan, guruhlari öqilmadi: şu sanadan boşlab hamma narsa eskirgan deb olinadi
					stray = []storage.SequenceKey{{From: it.Period}}
				}
				q.Stray = storage.MergeSequenceKeys(q.Stray, stray)
			}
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
	back, err := s.recheckRepost(ctx, q)
	if err != nil {
		return res, err
	}
	res.done -= len(back)
	for _, it := range q.Items {
		f := back[it.ID]
		if f == nil {
			f = reason[[2]string{it.Doc, it.ID}]
		}
		res.failed = append(res.failed, f)
	}
	if len(res.failed) > 0 {
		if err := s.advanceRepost(ctx, q); err != nil {
			return res, err
		}
	}
	return res, nil
}

// advanceRepost - töxtagan navbatni saqlaydi va buzilgan sana belgisini undagi birinçi hujjatga suradi.
func (s *Server) advanceRepost(ctx context.Context, q *repostQueue) error {
	if err := s.advanceScope(ctx, q); err != nil {
		return err
	}
	if err := s.saveRepostQueue(ctx, q); err != nil {
		return err
	}
	if len(q.Keys) == 0 {
		return s.advanceSequence(ctx, q)
	}
	return nil
}

// advanceSequence - töxtagan navbatda `sequence_from` ni navbatning birinçi hujjati sanasiga suradi: undan oldingilari
// tartib bilan qayta ötkazilgan. Belgi navbat boşlangan sanadan oldin bölsa (foydalanuvçi keçroq sanani tanlagan) -
// tegilmaydi.
func (s *Server) advanceSequence(ctx context.Context, q *repostQueue) error {
	ss, err := s.settings()
	if err != nil || len(q.Items) == 0 {
		return err
	}
	cur, _, err := ss.Setting(ctx, settingSequenceFrom)
	if err != nil {
		return err
	}
	if t, err := time.Parse(time.RFC3339Nano, cur); err == nil && t.Before(q.From) {
		return nil
	}
	return storage.SetSequence(ctx, s.Store, storage.SequenceMark{From: q.first()})
}

// advanceScope - guruhli navbat uçun advanceSequence: har guruh navbatning birinçi hujjati sanasiga suriladi (keyinroq
// boğlangan guruh öz sanasida qoladi), navbatdan taşqari eskirganlari qöşiladi.
func (s *Server) advanceScope(ctx context.Context, q *repostQueue) error {
	if len(q.Keys) == 0 || len(q.Items) == 0 {
		return nil
	}
	for i := range q.Keys {
		if q.Keys[i].From.Before(q.first()) {
			q.Keys[i].From = q.first()
		}
	}
	return storage.SetSequence(ctx, s.Store, scopeMark(storage.MergeSequenceKeys(q.Keys, q.Stray)))
}
