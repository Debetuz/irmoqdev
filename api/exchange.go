package api

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Almashuv rejalari (2026-12-07; 1C "План обмена", sxema: metadata/exchange.go). Faqat administrator.
//
//	GET    /api/v1/exchange                                     rejalar, shu baza kodi, tugunlar, kutilayotganlar
//	PUT    /api/v1/exchange/base-prefix                         {"prefix": "B1"} - hujjat raqamlari prefiksi
//	PUT    /api/v1/exchange/{plan}/self                         {"code", "title", "center"} - shu bazaning tugun kodi, markazmi
//	DELETE /api/v1/exchange/{plan}/met[/{id}]                   uçraşgan tahrir körib çiqildi (exchange_center.go)
//	PUT    /api/v1/exchange/{plan}/nodes/{code}                 {"title", "url", "user", "password", "clear_password"}
//	DELETE /api/v1/exchange/{plan}/nodes/{code}
//	GET    /api/v1/exchange/{plan}/nodes/{code}/export[?full=true]   xabar (JSON)
//	POST   /api/v1/exchange/{plan}/nodes/{code}/import          xabarni qabul qilish
//	POST   /api/v1/exchange/{plan}/nodes/{code}/sync            url bo'lsa: yuborish va olish (HTTP)
//
// O'zgarishlar saqlash qatlamidagi `irmoq_changes` jurnalidan (storage/changes.go) olinadi; xabarda
// obyektning JORIY to'liq holati (ma'lumotnoma qatori; hujjat sarlavhasi va tabel qismlari). Tasdiq: har
// xabarda qabul qiluvchidan oxirgi olingan seq (`received`) qaytadi - shu chegaragacha bo'lgan o'zgarishlar
// tugunga yetgan deb hisoblanadi, tasdiqlanmagani keyingi xabarda qayta yuboriladi (qo'llash idempotent).
// Boshqa tugundan kelgan o'zgarish o'sha tugunga qaytarilmaydi (`origin`). Hujjat qabul qiluvchida qayta
// o'tkaziladi: o'tkazilgan bo'lsa avval o'tkazish bekor qilinadi, ma'lumot yoziladi, so'ng manbada o'tkazilgan
// bo'lsa yana o'tkaziladi - registr harakatlari uzatilmaydi.

const (
	exchangeFormat    = "irmoq-exchange/1"
	exchangeFormat2   = "irmoq-exchange/2" // markaz bilan: uçraşuvni sezmaydigan eski platforma bunday xabarni rad etadi
	exchangeKeyPrefix = "exchange/"
	exchangeBodyLimit = 256 << 20 // import xabari chegarasi
)

// Testlar kiçraytiradi.
var (
	exchangeBatchLimit = 20000 // bitta xabarga kiradigan jurnal yozuvlari
	exchangeSendLimit  = 50    // bitta sinxronlaşda neça xabar yuboriladi (qabul ham şuncha)
)

var (
	errExchangeConfig = errors.New("almashuv sozlanmagan")
	errExchangeReset  = errors.New("o'zgarishlar jurnali qayta boshlangan")
	errExchangeBusy   = errors.New("hujjat hozir qabul qilinmoqda, özgarişlar yuborilmadi - 10-15 daqiqadan keyin qayta sinxronlang")
	// Xabar yetib bordi, lekin narigi baza uni eskirgan deb ötkazib yubordi (exchangeSync).
	errExchangeUndelivered = errors.New("narigi baza özgarişlarni qabul qilmadi, ular navbatda qoldi - qayta sinxronlang")
	errExchangeVersion     = errors.New("konfiguratsiya versiyasi farq qiladi - ikkala bazani bir xil yangilang")
	errExchangeUnreachable = errors.New("narigi baza javob bermadi")
	// Şu bazadagi boşqa serverning xabari yölda (exNode.inFlight): exchangeSync kutadi, xato faqat mijoz kutmay uzilganda qaytadi.
	errExchangeSending = errors.New("boşqa serverning sinxronlaş xabari yölda")
	exchangeCodeRe     = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)
	exchangeIDRe       = regexp.MustCompile(`^[0-9A-Za-z-]{1,64}$`)
)

// exchangeBusyError - errExchangeBusy sababçisi bölgan hujjat.
type exchangeBusyError struct{ doc docRefInfo }

func (e *exchangeBusyError) Error() string {
	if e.doc.Name == "" { // nariği baza hujjatni aytmadi (almaşuv foydalanuvçisining huquqi yetmaydi)
		return errExchangeBusy.Error()
	}
	name := e.doc.ID
	if n, _ := e.doc.Number.(string); n != "" {
		name = "№ " + n
	}
	return fmt.Sprintf("Document.%s %s: %v", e.doc.Name, name, errExchangeBusy)
}
func (e *exchangeBusyError) Unwrap() error { return errExchangeBusy }

type exNode struct {
	Code         string     `json:"code"`
	Title        string     `json:"title,omitempty"`
	URL          string     `json:"url,omitempty"`
	User         string     `json:"user,omitempty"`
	Password     string     `json:"password,omitempty"`
	Key          string     `json:"key,omitempty"`         // kod bilan ulangan: bizning kalitimiz, şifrlangan (exchange_link.go)
	KeyHash      string     `json:"key_hash,omitempty"`    // kod bilan ulangan: tugun şu kalit bilan kiradi
	AckedUpto    int64      `json:"acked_upto"`            // tugun tasdiqlagan bizning seq
	AckedStart   bool       `json:"acked_start,omitempty"` // AckedUpto hali tasdiq emas: tugun oçilgandagi jurnal oxiri
	ReceivedUpto int64      `json:"received_upto"`         // tugundan qabul qilingan uning seq'i
	SentUpto     int64      `json:"sent_upto"`
	FullPending  bool       `json:"full_pending"` // birinchi (to'liq) yuborish hali tasdiqlanmagan
	FullUpto     int64      `json:"full_upto"`
	GotFull      bool       `json:"got_full"` // tugundan to'liq xabar qabul qilingan
	LastExport   *time.Time `json:"last_export,omitempty"`
	LastImport   *time.Time `json:"last_import,omitempty"`
	LastSync     *time.Time `json:"last_sync,omitempty"`
	LastError    string     `json:"last_error,omitempty"`
	// Avtomatik sinxronlaş (exchange_auto.go).
	Auto      *exAuto    `json:"auto,omitempty"`
	AutoSet   *time.Time `json:"auto_set,omitempty"`   // jadval belgilangan payt
	SyncedAt  *time.Time `json:"synced_at,omitempty"`  // ikki tomon ham ötgan oxirgi sinxronlaş (LastSync - yiqilgani ham)
	SyncTry   *time.Time `json:"sync_try,omitempty"`   // oxirgi uriniş; SyncedAt dan keyin va xatosiz - hozir ketyapti
	SyncFails int        `json:"sync_fails,omitempty"` // ketma-ket yiqilganlari
	// Sending - sinxronlaş xabari yölda, javobi kutilmoqda (inFlight).
	Sending *exSending `json:"sending,omitempty"`
	// LastError ning sabablari (noteErrors): jadval ularni explainError bilan foydalanuvçi tilida körsatadi.
	SendError    *errorCause `json:"send_error,omitempty"`
	ReceiveError *errorCause `json:"receive_error,omitempty"`
	// SendErrorUpto - yuboriş yiqilganda jurnalning oxirgi raqami: şungaça yozilgan özgarişlar tasdiqlanmaguniça SendError turadi (dropDelivered).
	SendErrorUpto int64 `json:"send_error_upto,omitempty"`
	// SendErrorSync - SendError ni qaysi sinxronlaş hal qiladi: uni yozgani yoki undan keyin xabarini yetkazgani. Oldinroq yuborgan sinxronlaş
	// yakunida keyingisining ogohlantirişini öçirmaydi.
	SendErrorSync string    `json:"send_error_sync,omitempty"`
	Center        bool      `json:"center,omitempty"` // eng yangi xabarida özini markaz degan
	CenterAt      time.Time `json:"center_at"`        // öşa xabar tuzilgan payt (tugunning soati)
	// Tiklangan baza (exchange_restored.go).
	Log      int64 `json:"log,omitempty"`      // jurnalimizning şu tugun biladigan davri
	PeerLog  int64 `json:"peer_log,omitempty"` // tugun jurnalining davri, ReceivedUpto şu davrniki
	Restored bool  `json:"restored,omitempty"` // şu baza eski nusxadan tiklangan: tugundan töliq xabar kutiladi
	Drift    int64 `json:"drift,omitempty"`    // davr almaşganda: haqiqatan olganimiz ReceivedUpto dan qança farq qiladi (compare)
	// ReceivedAt - ReceivedUpto ni olib kelgan xabar tuzilgan payt (tugunning soati), nil - raqam xabardan emas (meet) yoki eski platformadan.
	ReceivedAt *time.Time `json:"received_at,omitempty"`
	Sent       []exSent   `json:"sent,omitempty"`       // tasdiqlanmagan xabarlarimiz (foreign)
	SentKnown  int64      `json:"sent_known,omitempty"` // şu raqamgaça Sent töliq emas: eski platforma yuborgan yoki röyxatga sig'magan
	// Uçraşgan tahrirlar yozuvlari obyektlardan alohida tasdiqlanadi (exMet.Seq).
	MetSeq      int64 `json:"met_seq,omitempty"`      // bizda tugunga atalgan oxirgi yozuv
	MetAcked    int64 `json:"met_acked,omitempty"`    // tugun şu raqamgaça oldi
	MetReceived int64 `json:"met_received,omitempty"` // tugundan şu raqamgaça oldik
	// Partial - sahifalarga bölingan xabarning oxirgi sahifasi hali qabul qilinmagan: guruhlar aylanasi öşanda oçiladi (breakGroupCycles).
	Partial bool `json:"partial,omitempty"`
	// PartialSeqs - oldingi sahifalarda boşqa guruh içida kelgan guruhlar va ularning tuğundagi tahrir raqami (cycleMark): oxirgi sahifada ular yöq.
	PartialSeqs map[string]int64 `json:"partial_seqs,omitempty"`
	// Prefix - kod bilan ulangan kompyuterga berilgan raqam prefiksi (nextNodePrefix): uning hujjatlari bizniki bilan bir xil raqam olmaydi.
	Prefix string `json:"prefix,omitempty"`
	// Constants - ulanganda böşatilgan konstanta -> serverdagi qiymati: yozuvi kelgaç qöyiladi (placeConstants).
	Constants map[string]string `json:"constants,omitempty"`
}

// exSending - yöldagi sinxronlaş xabari.
type exSending struct {
	Sync string    `json:"sync"` // sinxronlaş belgisi: javobni va yakunni faqat öşa sinxronlaş yozadi
	At   time.Time `json:"at"`
	// Before - şu xabarsiz ham yuborilgan raqam: undan oldingi SentUpto yoki orada narigi baza sörovi yoxud fayl uçun tuzilgan
	// xabarniki. Javob kelguniça tugunning öz xabari bundan kattasini tasdiqlamaydi (ack): raqam qayta işlatilgan bölsa, u eski
	// jurnalniki bölişi mumkin.
	Before int64 `json:"before"`
}

// exchangeSendingSpare - sörov muddatiga qöşimça: boşqa serverning soati sal farq qilişi mumkin.
const exchangeSendingSpare = 30 * time.Second

// inFlight - yöldagi xabar; nil - yöq. Sörov muddati ötgani hisobga olinmaydi: server javobni kutmay öçgan.
func (n *exNode) inFlight() *exSending {
	if n.Sending == nil || time.Since(n.Sending.At) > exchangeHTTP.Timeout+exchangeSendingSpare {
		return nil
	}
	return n.Sending
}

type exSelf struct {
	Code   string `json:"code"`
	Title  string `json:"title,omitempty"`
	Center bool   `json:"center,omitempty"` // tahrirlar uçraşsa şu bazaniki qoladi (exchange_center.go)
}

type exObject struct {
	Kind     string                      `json:"kind"`
	Object   string                      `json:"object"`
	ID       string                      `json:"id"`
	Fields   map[string]any              `json:"fields"`
	Sections map[string][]map[string]any `json:"sections,omitempty"`
	// Seq - yuboruvçi bazadagi oxirgi özgarişi raqami (qabul qiluvçining özidan kelgani kirmaydi, 0 - Upto gaça özgarmagan).
	// Qayta ötkaziş ham kirmaydi: u tahrir emas. Yöq - eski platforma yuborgan.
	Seq *int64 `json:"seq,omitempty"`
	// BasedOn - hujjat asos qilib olgan hujjatlar (irmoq_doc_links, O118). Mazmunga kirmaydi (canon): faqat qöşiladi, tahrir emas.
	BasedOn []exLink `json:"based_on,omitempty"`
}

type exLink struct {
	Doc string `json:"doc"`
	ID  string `json:"id"`
}

type exMessage struct {
	Format   string `json:"format"`
	Plan     string `json:"plan"`
	From     string `json:"from"`
	To       string `json:"to"`
	Schema   string `json:"schema"`
	Upto     int64  `json:"upto"`
	Received int64  `json:"received"`
	Drift    int64  `json:"drift,omitempty"` // exNode.Drift: yuboruvçi haqiqatan Received+Drift gaça olgan
	// ReceivedFull — yuboruvchi qabul qiluvchidan to'liq xabarni allaqachon olgan.
	ReceivedFull bool       `json:"received_full,omitempty"`
	Full         bool       `json:"full,omitempty"`
	More         bool       `json:"more,omitempty"`
	Created      time.Time  `json:"created"`
	Objects      []exObject `json:"objects"`
	Center       bool       `json:"center,omitempty"` // yuboruvçi - markaz
	Met          []exMet    `json:"met,omitempty"`    // yuboruvçi sezgan uçraşgan tahrirlar
	MetUpto      int64      `json:"met_upto,omitempty"`
	MetReceived  int64      `json:"met_received,omitempty"`
	exPeer
}

type exResult struct {
	Applied    int              `json:"applied"`
	Unchanged  int              `json:"unchanged"`         // mazmuni shu bazadagidek - qo'llanmadi
	Skipped    bool             `json:"skipped,omitempty"` // eski (allaqachon qabul qilingan) xabar
	Posted     int              `json:"posted"`
	Met        int              `json:"met"` // uçraşgan tahrirlar röyxatiga tuşgani
	PostErrors []map[string]any `json:"post_errors"`
	Errors     []map[string]any `json:"errors"`
	Renumbered []exRenumbered   `json:"renumbered,omitempty"` // raqami band çiqib, yangi raqam olgan hujjatlar
	// Received / ReceivedFull — qabul qiluvchi yuboruvchidan shu raqamgacha oldi (yuboruvchi uchun tasdiq).
	Received     int64 `json:"received"`
	ReceivedFull bool  `json:"received_full"`
	MetReceived  int64 `json:"met_received"`
	exPeer
}

// ack — tugun bizdan `received`gacha olganini tasdiqladi (yuborilganidan katta raqam e'tiborsiz).
func (n *exNode) ack(received int64, gotFull bool) {
	if x := n.inFlight(); received > n.SentUpto || x != nil && received > x.Before {
		return
	}
	n.AckedStart = n.AckedStart && received <= n.AckedUpto // teng raqam tasdiq bölmasligi mumkin: taşlangan xabarda u AckedUpto ning özi
	n.AckedUpto = max(n.AckedUpto, received)
	n.Sent = slices.DeleteFunc(slices.Clone(n.Sent), func(x exSent) bool { return x.Upto <= n.AckedUpto })
	if n.FullPending && gotFull && n.LastExport != nil && received >= n.FullUpto {
		n.FullPending, n.AckedStart = false, false
	}
}

func (n *exNode) ackMet(received int64) {
	if received <= n.MetSeq {
		n.MetAcked = max(n.MetAcked, received)
	}
}

// hear - tugunning markaz belgisi: eng yangi tuzilgan xabardagisi. Keçikkan fayl eskisini qaytarmaydi, böş xabar esa yangisini yetkazadi.
func (n *exNode) hear(msg *exMessage) {
	if !msg.Created.Before(n.CenterAt) {
		n.Center, n.CenterAt = msg.Center, msg.Created
	}
}

// exchangePlansMeta — /metadata uchun: rejalar nomi va sinonimi.
func exchangePlansMeta(reg *metadata.SchemaRegistry) []map[string]any {
	out := []map[string]any{}
	names := make([]string, 0, len(reg.ExchangePlans))
	for n := range reg.ExchangePlans {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		out = append(out, map[string]any{"name": n, "synonyms": synJSON(reg.ExchangePlans[n].Synonyms)})
	}
	return out
}

func nodeKey(plan, code string) string { return exchangeKeyPrefix + plan + "/node/" + code }
func selfKey(plan string) string       { return exchangeKeyPrefix + plan + "/self" }

const basePrefixKeyName = exchangeKeyPrefix + "base_prefix"

// ---------------------------------------------------------------------------
// Baza prefiksi (raqamlar) - kontekstga har so'rovda qo'yiladi.
// ---------------------------------------------------------------------------

type basePrefixCache struct {
	mu     sync.Mutex
	loaded bool
	value  string
}

func (c *basePrefixCache) set(v string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.value, c.loaded = v, true
}

func (s *Server) basePrefix(ctx context.Context) string {
	s.basePfx.mu.Lock()
	defer s.basePfx.mu.Unlock()
	if !s.basePfx.loaded {
		if ss, ok := s.Store.(storage.SettingsStore); ok {
			if v, ok, err := ss.Setting(ctx, basePrefixKeyName); err == nil && ok {
				s.basePfx.value = v
			}
		}
		s.basePfx.loaded = true
	}
	return s.basePfx.value
}

// withBasePrefix — hujjat raqamiga baza prefiksi (metadata.NumberingDef.BasePrefix) uchun kontekst.
func (s *Server) withBasePrefix(ctx context.Context) context.Context {
	if s.Store == nil {
		return ctx
	}
	return metadata.WithBasePrefix(ctx, s.basePrefix(ctx))
}

func (s *Server) basePrefixMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") && !strings.HasPrefix(r.URL.Path, "/hs/") {
			next.ServeHTTP(w, r)
			return
		}
		r2 := r.WithContext(s.withBasePrefix(r.Context()))
		next.ServeHTTP(w, r2)
		r.Pattern = r2.Pattern // log va metrikalar marshrut nomini tashqi so'rovdan o'qiydi
	})
}

func (s *Server) handleExchangeBasePrefix(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Prefix string `json:"prefix"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	body.Prefix = strings.ToUpper(strings.TrimSpace(body.Prefix))
	if body.Prefix != "" && !metadata.ValidBasePrefix(body.Prefix) {
		writeError(w, fmt.Errorf("prefiks 1-3 ta lotin harf yoki raqam bo'lishi kerak"))
		return
	}
	ss, err := s.settingsStore()
	if err != nil {
		writeError(w, err)
		return
	}
	if err := ss.SetSetting(r.Context(), basePrefixKeyName, body.Prefix); err != nil {
		writeError(w, err)
		return
	}
	s.basePfx.set(body.Prefix)
	writeJSON(w, http.StatusOK, map[string]any{"prefix": body.Prefix})
}

// ---------------------------------------------------------------------------
// Sozlamalar
// ---------------------------------------------------------------------------

func (s *Server) exchangePlan(name string) (*metadata.ExchangePlanDef, error) {
	if p := s.reg().ExchangePlans[name]; p != nil {
		return p, nil
	}
	return nil, fmt.Errorf("%w: almashuv rejasi %q", storage.ErrNotFound, name)
}

func (s *Server) loadJSONSetting(ctx context.Context, key string, v any) (bool, error) {
	ss, err := s.settingsStore()
	if err != nil {
		return false, err
	}
	raw, ok, err := ss.Setting(ctx, key)
	if err != nil || !ok || raw == "" {
		return false, err
	}
	return true, json.Unmarshal([]byte(raw), v)
}

func (s *Server) saveJSONSetting(ctx context.Context, key string, v any) error {
	ss, err := s.settingsStore()
	if err != nil {
		return err
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return ss.SetSetting(ctx, key, string(b))
}

func (s *Server) exchangeSelf(ctx context.Context, plan string) (exSelf, error) {
	var self exSelf
	ok, err := s.loadJSONSetting(ctx, selfKey(plan), &self)
	if err != nil {
		return self, err
	}
	if !ok || self.Code == "" {
		return self, fmt.Errorf("%w: %s rejasida shu bazaning kodi berilmagan", errExchangeConfig, plan)
	}
	return self, nil
}

func (s *Server) exchangeNode(ctx context.Context, plan, code string) (*exNode, error) {
	var n exNode
	ok, err := s.loadJSONSetting(ctx, nodeKey(plan, code), &n)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errNoNode(plan, code)
	}
	return &n, nil
}

const exchangeLockKey = exchangeKeyPrefix + "lock"

// lockNodes - tugunlar holatini özgartiriş uçun: bitta bazadagi ikkinçi server şu yerda birinçisining Commit'ini kutadi
// (lockRepostQueue kabi).
func lockNodes(ctx context.Context, tx storage.Tx) (storage.SettingsStore, error) {
	ts, ok := tx.(storage.SettingsStore)
	if !ok {
		return nil, fmt.Errorf("bu ombor sozlamalarni tranzaksiyada yozmaydi")
	}
	return ts, ts.SetSetting(ctx, exchangeLockKey, "")
}

// changeNode - tugunning bazadagi hozirgi holatiga fn özgarişini qöşadi. Amal boşida öqilgan holat töliq yozilmaydi: orada
// boşqa server tasdiq qabul qilgan yoki tugunni öçirgan bölişi mumkin (O23).
func changeNode(ctx context.Context, tx storage.Tx, plan, code string, fn func(n *exNode) error) (*exNode, error) {
	ts, err := lockNodes(ctx, tx)
	if err != nil {
		return nil, err
	}
	raw, _, err := ts.Setting(ctx, nodeKey(plan, code))
	if err != nil {
		return nil, err
	}
	if raw == "" {
		return nil, errNoNode(plan, code)
	}
	var n exNode
	if err := json.Unmarshal([]byte(raw), &n); err != nil {
		return nil, err
	}
	if err := fn(&n); err != nil {
		return nil, err
	}
	return &n, writeSetting(ctx, ts, nodeKey(plan, code), n)
}

func (s *Server) updateNode(ctx context.Context, plan, code string, fn func(n *exNode)) (n *exNode, err error) {
	err = s.inTx(ctx, func(tx storage.Tx) (err error) {
		n, err = changeNode(ctx, tx, plan, code, func(n *exNode) error { fn(n); return nil })
		return err
	})
	return n, err
}

func errNoNode(plan, code string) error {
	return fmt.Errorf("%w: %s rejasida %q tuguni", storage.ErrNotFound, plan, code)
}

// exchangeNodes — barcha rejalar tugunlari (reja -> tugunlar, kod bo'yicha tartiblangan).
func (s *Server) exchangeNodes(ctx context.Context) (map[string][]*exNode, error) {
	out := map[string][]*exNode{}
	sl, ok := s.Store.(storage.SettingsLister)
	if !ok {
		return out, nil
	}
	all, err := sl.AllSettings(ctx)
	if err != nil {
		return nil, err
	}
	return parseNodes(all), nil
}

// nodesIn - exchangeNodes, lekin lockNodes qöyilgan tranzaksiya içidan.
func nodesIn(ctx context.Context, tx storage.Tx) (map[string][]*exNode, error) {
	rd, err := storage.ReaderOf(tx)
	if err != nil {
		return nil, err
	}
	recs, err := rd.Find(ctx, storage.Query{Table: storage.SettingsTable, Where: []storage.Condition{{Column: "key", Op: storage.OpContains, Value: exchangeKeyPrefix}}})
	if err != nil {
		return nil, err
	}
	all := map[string]string{}
	for _, r := range recs {
		k, _ := r.Fields["key"].(string)
		all[k], _ = r.Fields["value"].(string)
	}
	return parseNodes(all), nil
}

func parseNodes(all map[string]string) map[string][]*exNode {
	out := map[string][]*exNode{}
	for k, v := range all {
		rest, ok := strings.CutPrefix(k, exchangeKeyPrefix)
		if !ok {
			continue
		}
		plan, code, ok := strings.Cut(rest, "/node/")
		if !ok || v == "" {
			continue
		}
		var n exNode
		if json.Unmarshal([]byte(v), &n) == nil && n.Code == code {
			out[plan] = append(out[plan], &n)
		}
	}
	for _, list := range out {
		sort.Slice(list, func(i, j int) bool { return list[i].Code < list[j].Code })
	}
	return out
}

func (s *Server) changeLog() (storage.ChangeLog, error) {
	cl, ok := s.Store.(storage.ChangeLog)
	if !ok {
		return nil, fmt.Errorf("bu ombor o'zgarishlar jurnalini yuritmaydi")
	}
	return cl, nil
}

// purgeExchangeChanges — barcha tugunlar tasdiqlagan yozuvlar o'chiriladi. Tugun yo'q bo'lsa jurnal ham
// saqlanmaydi (yangi tugun birinchi marta to'liq oladi).
func (s *Server) purgeExchangeChanges(ctx context.Context) {
	cl, err := s.changeLog()
	if err != nil {
		return
	}
	nodes, err := s.exchangeNodes(ctx)
	if err != nil {
		return
	}
	min := int64(-1)
	for plan, list := range nodes {
		if s.reg().ExchangePlans[plan] == nil {
			continue
		}
		for _, n := range list {
			if min < 0 || n.AckedUpto < min {
				min = n.AckedUpto
			}
		}
	}
	if min < 0 {
		if max, err := cl.MaxChangeSeq(ctx); err == nil {
			min = max
		}
	}
	if min > 0 {
		_ = cl.PurgeChanges(ctx, min)
	}
}

func secretValue(p string) string {
	if strings.HasPrefix(p, "${env:") && strings.HasSuffix(p, "}") {
		return os.Getenv(p[len("${env:") : len(p)-1])
	}
	return p
}

// ---------------------------------------------------------------------------
// Ro'yxat va sozlash
// ---------------------------------------------------------------------------

func (s *Server) handleExchangeList(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	nodes, err := s.exchangeNodes(ctx)
	if err != nil {
		writeError(w, err)
		return
	}
	reg := s.reg()
	names := make([]string, 0, len(reg.ExchangePlans))
	for n := range reg.ExchangePlans {
		names = append(names, n)
	}
	sort.Strings(names)
	plans := []map[string]any{}
	for _, name := range names {
		p := reg.ExchangePlans[name]
		content := []string{}
		for _, it := range p.Content {
			content = append(content, map[string]string{"catalog": "Catalog.", "document": "Document."}[it.Kind]+it.Object)
		}
		var self exSelf
		_, _ = s.loadJSONSetting(ctx, selfKey(name), &self)
		list := []map[string]any{}
		for _, n := range nodes[name] {
			pending, _ := s.exchangePending(ctx, p, n)
			m := map[string]any{"code": n.Code, "title": n.Title, "url": n.URL, "user": n.User, "has_password": n.Password != "",
				"linked":     n.Key != "" || n.KeyHash != "",
				"acked_upto": n.AckedUpto, "received_upto": n.ReceivedUpto, "sent_upto": n.SentUpto, "full_pending": n.FullPending, "restored": n.Restored,
				"pending": pending, "last_error": n.LastError, "send_error": n.SendError, "receive_error": n.ReceiveError, "center": n.Center,
				"auto": n.Auto, "next_sync": n.nextSync(s.now(), true)}
			for k, t := range map[string]*time.Time{"last_export": n.LastExport, "last_import": n.LastImport, "last_sync": n.LastSync} {
				if t != nil {
					m[k] = *t
				}
			}
			list = append(list, m)
		}
		invites, err := s.openInvites(ctx, name)
		if err != nil {
			writeError(w, err)
			return
		}
		met := []exMet{}
		all, err := s.exchangeMets(ctx, name)
		if err != nil {
			writeError(w, err)
			return
		}
		for _, m := range all {
			if !m.Seen {
				met = append(met, m)
			}
		}
		plans = append(plans, map[string]any{"name": name, "synonyms": synJSON(p.Synonyms), "content": content, "self": self, "nodes": list, "met": met, "invites": invites})
	}
	writeJSON(w, http.StatusOK, map[string]any{"plans": plans, "base_prefix": s.basePrefix(ctx)})
}

// exchangePending — tugunga hali yuborilmagan (tasdiqlanmagan) o'zgargan obyektlar soni (chegara bilan).
func (s *Server) exchangePending(ctx context.Context, p *metadata.ExchangePlanDef, n *exNode) (int, error) {
	cl, err := s.changeLog()
	if err != nil {
		return 0, err
	}
	chs, err := cl.ChangesAfter(ctx, n.AckedUpto, exchangeBatchLimit)
	if err != nil {
		return 0, err
	}
	seen := map[string]bool{}
	for _, c := range chs {
		if c.Origin != n.Code && p.Has(c.Kind, c.Object) {
			seen[c.Kind+"/"+c.Object+"/"+c.ObjectID] = true
		}
	}
	return len(seen), nil
}

func (s *Server) handleExchangeSelf(w http.ResponseWriter, r *http.Request) {
	plan, err := s.exchangePlan(r.PathValue("plan"))
	if err != nil {
		writeError(w, err)
		return
	}
	var req struct {
		Code   string `json:"code"`
		Title  string `json:"title"`
		Center *bool  `json:"center"` // berilmasa özgarmaydi
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	defer s.lockExchangeConfig()()
	var body exSelf
	if _, err := s.loadJSONSetting(r.Context(), selfKey(plan.Name), &body); err != nil {
		writeError(w, err)
		return
	}
	body.Code, body.Title = req.Code, req.Title
	if req.Center != nil {
		body.Center = *req.Center
	}
	if !exchangeCodeRe.MatchString(body.Code) {
		writeError(w, fmt.Errorf("tugun kodi 1-32 ta lotin harf, raqam, _ yoki - bo'lishi kerak"))
		return
	}
	if len(body.Title) > 200 {
		writeError(w, fmt.Errorf("nom juda uzun"))
		return
	}
	if _, err := s.exchangeNode(r.Context(), plan.Name, body.Code); err == nil {
		writeError(w, fmt.Errorf("%q - boshqa tugunning kodi", body.Code))
		return
	}
	// Şu bazadagi ikkinçi server ayni paytda tugun qöşayotgan bölişi mumkin: tekşiruv va yoziş bitta qulf ostida.
	err = s.inTx(r.Context(), func(tx storage.Tx) error {
		ts, err := lockNodes(r.Context(), tx)
		if err != nil {
			return err
		}
		nodes, err := nodesIn(r.Context(), tx)
		if err != nil {
			return err
		}
		if err := exchangeTopology(body, len(nodes[plan.Name])); err != nil {
			return err
		}
		if body.Center && slices.ContainsFunc(nodes[plan.Name], func(n *exNode) bool { return n.Center }) {
			return errExchangeTwoCenters
		}
		return writeSetting(r.Context(), ts, selfKey(plan.Name), body)
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *Server) handleExchangeNodePut(w http.ResponseWriter, r *http.Request) {
	plan, err := s.exchangePlan(r.PathValue("plan"))
	if err != nil {
		writeError(w, err)
		return
	}
	code := r.PathValue("code")
	if !exchangeCodeRe.MatchString(code) {
		writeError(w, fmt.Errorf("tugun kodi 1-32 ta lotin harf, raqam, _ yoki - bo'lishi kerak"))
		return
	}
	var body struct {
		Title         string `json:"title"`
		URL           string `json:"url"`
		User          string `json:"user"`
		Password      string `json:"password"`
		ClearPassword bool   `json:"clear_password"`
		// Auto - berilmasa özgarmaydi, null - öçiriladi.
		Auto json.RawMessage `json:"auto"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	if body.URL != "" {
		u, err := url.Parse(body.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			writeError(w, fmt.Errorf("url http:// yoki https:// bilan boshlanadigan to'liq manzil bo'lishi kerak"))
			return
		}
	}
	if len(body.Title) > 200 || len(body.User) > 128 || len(body.Password) > 512 || len(body.URL) > 500 {
		writeError(w, fmt.Errorf("qiymat juda uzun"))
		return
	}
	var auto *exAuto
	if len(body.Auto) > 0 {
		if auto, err = parseAuto(body.Auto); err != nil {
			writeError(w, err)
			return
		}
		if auto != nil && strings.TrimSpace(body.URL) == "" {
			writeError(w, errors.New("avtomatik sinxronlaş uçun tugun manzili (url) kerak"))
			return
		}
	}
	defer s.lockExchangeConfig()()
	ctx := r.Context()
	var self exSelf
	if _, err := s.loadJSONSetting(ctx, selfKey(plan.Name), &self); err != nil {
		writeError(w, err)
		return
	}
	if strings.EqualFold(self.Code, code) {
		writeError(w, fmt.Errorf("%q - shu bazaning o'z kodi", code))
		return
	}
	edit := func(n *exNode) {
		n.Title, n.URL, n.User = strings.TrimSpace(body.Title), strings.TrimSpace(body.URL), strings.TrimSpace(body.User)
		if body.Password != "" {
			n.Password = body.Password
		}
		if body.ClearPassword {
			n.Password = ""
		}
		if len(body.Auto) > 0 && !reflect.DeepEqual(n.Auto, auto) {
			now := s.now().UTC()
			n.Auto, n.AutoSet = auto, &now
		}
		n.SyncTry, n.SyncFails = nil, 0 // manzil yoki parol tuzatilgan bölişi mumkin: keyingi uriniş kutib turmaydi
	}
	n, err := s.updateNode(ctx, plan.Name, code, edit)
	created := errors.Is(err, storage.ErrNotFound)
	if created {
		if n, err = s.newNode(ctx, code); err != nil {
			writeError(w, err)
			return
		}
		edit(n)
		err = s.inTx(ctx, func(tx storage.Tx) error {
			ts, err := lockNodes(ctx, tx)
			if err != nil {
				return err
			}
			nodes, err := nodesIn(ctx, tx)
			if err != nil {
				return err
			}
			var self exSelf
			if raw, _, err := ts.Setting(ctx, selfKey(plan.Name)); err != nil {
				return err
			} else if raw != "" {
				if err := json.Unmarshal([]byte(raw), &self); err != nil {
					return err
				}
			}
			// Şu bazadagi boşqa server tugunni hozirgina oçgan (va unga yuborgan ham) bölişi mumkin: holati ustidan yozilmaydi.
			if i := slices.IndexFunc(nodes[plan.Name], func(x *exNode) bool { return x.Code == code }); i >= 0 {
				n, created = nodes[plan.Name][i], false
				edit(n)
				return writeSetting(ctx, ts, nodeKey(plan.Name, code), n)
			}
			if err := exchangeTopology(self, len(nodes[plan.Name])+1); err != nil {
				return err
			}
			return writeSetting(ctx, ts, nodeKey(plan.Name, code), n)
		})
	}
	if err != nil {
		writeError(w, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, map[string]any{"code": n.Code, "title": n.Title, "url": n.URL, "user": n.User, "has_password": n.Password != ""})
}

func (s *Server) handleExchangeNodeDelete(w http.ResponseWriter, r *http.Request) {
	plan, err := s.exchangePlan(r.PathValue("plan"))
	if err != nil {
		writeError(w, err)
		return
	}
	defer s.lockExchangeConfig()()
	if _, err := s.exchangeNode(r.Context(), plan.Name, r.PathValue("code")); err != nil {
		writeError(w, err)
		return
	}
	mets, err := s.exchangeMets(r.Context(), plan.Name)
	if err != nil {
		writeError(w, err)
		return
	}
	mets = slices.DeleteFunc(mets, func(m exMet) bool { return m.Node != r.PathValue("code") })
	if err := s.inTx(r.Context(), func(tx storage.Tx) error {
		ts, err := lockNodes(r.Context(), tx)
		if err != nil {
			return err
		}
		// Şu kod keyin boşqa bazaga berilsa, eski yozuvlar unga ketmasin.
		if err := rewriteMets(r.Context(), ts, plan.Name, mets, func(m *exMet) { m.Node, m.Seq = "", 0 }); err != nil {
			return err
		}
		return ts.SetSetting(r.Context(), nodeKey(plan.Name, r.PathValue("code")), "")
	}); err != nil {
		writeError(w, err)
		return
	}
	s.purgeExchangeChanges(r.Context())
	w.WriteHeader(http.StatusNoContent)
}

// ---------------------------------------------------------------------------
// Eksport
// ---------------------------------------------------------------------------

func (s *Server) handleExchangeExport(w http.ResponseWriter, r *http.Request) {
	plan, err := s.exchangePlan(r.PathValue("plan"))
	if err != nil {
		writeError(w, err)
		return
	}
	s.exchangeMu.Lock()
	defer s.exchangeMu.Unlock()
	msg, err := s.exchangeBuild(r.Context(), plan, r.PathValue("code"), r.URL.Query().Get("full") == "true", "")
	if err != nil {
		writeError(w, err)
		return
	}
	fname := fmt.Sprintf("%s-%s-%s-%d.json", plan.Name, msg.From, msg.To, msg.Upto)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q; filename*=UTF-8''%s", fname, url.PathEscape(fname)))
	writeJSON(w, http.StatusOK, msg)
}

// exchangeBuild — tugun uchun xabar (exchangeMu ostida). Tugun holatiga sent_upto yoziladi. sync - sinxronlaş belgisi: xabarning
// javobi kutiladi, boşqa sinxronlaşniki yölda bölsa errExchangeSending. Fayl yoki narigi baza sörovi uçun "".
func (s *Server) exchangeBuild(ctx context.Context, plan *metadata.ExchangePlanDef, code string, full bool, sync string) (*exMessage, error) {
	// Qayta ötkaziş paytida hujjatlar vaqtinça bekor qilingan: boşqa bazaga şu oraliq holat ketmasin.
	ctx, release, err := s.gate.enter(noGateWait(ctx))
	if err != nil {
		return nil, err
	}
	defer release()
	self, err := s.exchangeSelf(ctx, plan.Name)
	if err != nil {
		return nil, err
	}
	if err := s.checkExchangeTopology(ctx, plan.Name, self); err != nil {
		return nil, err
	}
	if err := s.noteRestored(ctx); err != nil {
		return nil, err
	}
	n, err := s.exchangeNode(ctx, plan.Name, code)
	if err != nil {
		return nil, err
	}
	if sync != "" && n.inFlight() != nil {
		return nil, errExchangeSending
	}
	cl, err := s.changeLog()
	if err != nil {
		return nil, err
	}
	queued := &queueReader{s: s}
	full = full || n.FullPending
	msg := &exMessage{Format: exchangeFormat, Plan: plan.Name, From: self.Code, To: n.Code, Schema: s.reg().Version,
		Received: n.ReceivedUpto, Drift: n.Drift, ReceivedFull: n.GotFull, Full: full, Created: time.Now().UTC(), Objects: []exObject{}, Center: self.Center, MetReceived: n.MetReceived, exPeer: n.peer()}
	if self.Center || n.Center {
		msg.Format = exchangeFormat2
	}
	if msg.Met, msg.MetUpto, err = s.outgoingMets(ctx, plan, n); err != nil {
		return nil, err
	}
	if n.Restored {
		return s.exchangeEmpty(ctx, plan, n, msg, sync)
	}
	reg := s.reg()
	last := map[string]int64{} // obyekt (id) -> Seq
	note := func(chs []storage.Change) {
		for _, c := range chs {
			if c.Origin != n.Code && c.Origin != storage.ChangeOriginRepost {
				last[c.ObjectID] = c.Seq
			}
		}
	}
	var objs []*exObject      // nil - orada öçirilgan
	place := map[string]int{} // obyekt -> objs dagi örni
	add := func(kind, object, id string, obj *exObject) {
		key := kind + "/" + object + "/" + id
		if i, ok := place[key]; ok {
			objs[i] = obj
			return
		}
		place[key] = len(objs)
		objs = append(objs, obj)
	}
	if full {
		// To'liq: avval chegara (shundan keyingi o'zgarishlar keyingi xabarga), so'ng barcha obyektlar.
		upto := n.AckedUpto
		for {
			chs, err := cl.ChangesAfter(ctx, upto, exchangeBatchLimit)
			if err != nil {
				return nil, err
			}
			if len(chs) == 0 {
				break
			}
			note(chs)
			upto = chs[len(chs)-1].Seq
		}
		msg.Upto = upto
		for _, it := range plan.Content {
			table := postgres.CatalogTable(it.Object)
			if it.Kind == "document" {
				table = postgres.DocumentTable(it.Object)
			}
			recs, err := s.Store.Find(ctx, storage.Query{Table: table, OrderBy: []string{"id"}})
			if err != nil {
				return nil, err
			}
			for _, rec := range recs {
				var obj *exObject
				if it.Kind == "document" { // röyxat tahrir ortasida öqilgan bölişi mumkin: navbati kelganda qayta öqiladi
					obj, err = s.exchangeCurrent(ctx, reg, it.Kind, it.Object, rec.ID, queued)
				} else {
					obj, err = s.exchangeOutgoing(ctx, reg, it.Kind, it.Object, rec, queued)
				}
				if err != nil {
					return nil, err
				}
				add(it.Kind, it.Object, rec.ID, obj)
			}
		}
	} else {
		if max, err := cl.MaxChangeSeq(ctx); err == nil && max < n.AckedUpto {
			return nil, fmt.Errorf("%w: %s tuguni tasdiqlagan raqam (%d) jurnaldagidan katta - to'liq yuboring (full=true)", errExchangeReset, n.Code, n.AckedUpto)
		}
		chs, err := cl.ChangesAfter(ctx, n.AckedUpto, exchangeBatchLimit)
		if err != nil {
			return nil, err
		}
		msg.Upto = n.AckedUpto
		if len(chs) > 0 {
			msg.Upto = chs[len(chs)-1].Seq
		}
		msg.More = len(chs) == exchangeBatchLimit
		note(chs)
		seen := map[string]bool{}
		for _, c := range chs {
			key := c.Kind + "/" + c.Object + "/" + c.ObjectID
			if seen[key] || c.Origin == n.Code || !plan.Has(c.Kind, c.Object) {
				continue
			}
			seen[key] = true
			obj, err := s.exchangeCurrent(ctx, reg, c.Kind, c.Object, c.ObjectID, queued)
			if err != nil {
				return nil, err
			}
			add(c.Kind, c.Object, c.ObjectID, obj)
		}
		if msg.More { // sahifadagi yozuv hozirgi mazmuni bilan ketadi: havolasi keyingi sahifada birinçi marta keladigan yozuvga bölişi mumkin
			ahead, err := changesAhead(ctx, cl, plan, n.Code, msg.Upto)
			if err != nil {
				return nil, err
			}
			for i := 0; i < len(objs); i++ { // qöşilgani ham qaraladi
				for id := range objs[i].values() {
					c, ok := ahead[id]
					if !ok {
						continue
					}
					delete(ahead, id)
					if _, in := place[c.Kind+"/"+c.Object+"/"+id]; in {
						continue
					}
					obj, err := s.exchangeCurrent(ctx, reg, c.Kind, c.Object, id, queued)
					if err != nil {
						return nil, err
					}
					last[id] = c.Seq
					add(c.Kind, c.Object, id, obj)
				}
			}
		}
	}
	// Obyektlar jurnaldan KEYIN öqildi: orada özgargani xabarda yangi mazmuni, lekin eski raqami bilan ketardi va keyingi xabarda
	// yangi tahrir bölib körinardi. Şuning uçun jurnalning davomi ham şu xabarga qöşiladi. Sahifalangan xabarda (More) bunday emas.
	for try := 0; try < 10 && !msg.More; try++ {
		chs, err := cl.ChangesAfter(ctx, msg.Upto, exchangeBatchLimit)
		if err != nil {
			return nil, err
		}
		if len(chs) == 0 {
			break
		}
		note(chs)
		msg.Upto = chs[len(chs)-1].Seq
		again := map[string]bool{}
		for _, c := range chs {
			key := c.Kind + "/" + c.Object + "/" + c.ObjectID
			if _, in := place[key]; again[key] || !plan.Has(c.Kind, c.Object) || !in && c.Origin == n.Code {
				continue
			}
			again[key] = true
			obj, err := s.exchangeCurrent(ctx, reg, c.Kind, c.Object, c.ObjectID, queued)
			if err != nil {
				return nil, err
			}
			add(c.Kind, c.Object, c.ObjectID, obj)
		}
	}
	for _, obj := range objs {
		if obj != nil {
			seq := last[obj.ID]
			obj.Seq = &seq
			msg.Objects = append(msg.Objects, *obj)
		}
	}
	if err := s.exchangeLinks(ctx, plan, msg.Objects); err != nil {
		return nil, err
	}
	if err := s.noteSent(ctx, plan.Name, code, sync, msg); err != nil {
		return nil, err
	}
	return msg, nil
}

// changesAhead - jurnalning upto dan keyingi qismida code tuguniga ketadigan yozuvlar (id -> oxirgi özgarişi).
func changesAhead(ctx context.Context, cl storage.ChangeLog, plan *metadata.ExchangePlanDef, code string, upto int64) (map[string]storage.Change, error) {
	out := map[string]storage.Change{}
	for {
		chs, err := cl.ChangesAfter(ctx, upto, exchangeBatchLimit)
		if err != nil || len(chs) == 0 {
			return out, err
		}
		for _, c := range chs {
			if c.Origin != code && c.Origin != storage.ChangeOriginRepost && plan.Has(c.Kind, c.Object) {
				out[c.ObjectID] = c
			}
		}
		upto = chs[len(chs)-1].Seq
	}
}

// values - obyektning hamma matn qiymatlari, hujjat qatorlarida ham (nil - butunlay öçirilgan obyekt).
func (o *exObject) values() iter.Seq[string] {
	return func(yield func(string) bool) {
		if o == nil {
			return
		}
		each := func(fields map[string]any) bool {
			for _, v := range fields {
				if x, ok := v.(string); ok && !yield(x) {
					return false
				}
			}
			return true
		}
		if !each(o.Fields) {
			return
		}
		for _, rows := range o.Sections {
			for _, row := range rows {
				if !each(row) {
					return
				}
			}
		}
	}
}

// noteSent - tuzilgan xabar tugun holatiga yoziladi. sync - exchangeBuild dagidek.
func (s *Server) noteSent(ctx context.Context, plan, code, sync string, msg *exMessage) error {
	now := time.Now().UTC()
	blocked := false
	_, err := s.updateNode(ctx, plan, code, func(n *exNode) {
		if sync != "" {
			if blocked = n.inFlight() != nil; blocked { // xabar tuzilayotganda boşqa server öziniki bilan ulgurdi
				return
			}
			n.Sending = &exSending{Sync: sync, At: now, Before: n.SentUpto}
		} else if n.Sending != nil {
			n.Sending.Before = max(n.Sending.Before, msg.Upto)
		}
		n.sent(msg)
		n.SentUpto, n.LastExport = max(n.SentUpto, msg.Upto), &now // töliqdan keyingi birinçi sahifa kiçikroq bölişi mumkin
		if msg.Full {
			n.FullUpto = msg.Upto
		}
	})
	if blocked && err == nil {
		err = errExchangeSending
	}
	return err
}

// exchangeLinks - hujjatlarga asosini yozadi. Rejaga kirmagan ota qabul qiluvçida heç qaçon bölmaydi, u yuborilmaydi.
func (s *Server) exchangeLinks(ctx context.Context, plan *metadata.ExchangePlanDef, objs []exObject) error {
	ls, ok := s.Store.(storage.DocLinkStore)
	if !ok {
		return nil
	}
	at := map[storage.DocKey]int{}
	var ids []string
	for i, o := range objs {
		if o.Kind == "document" {
			at[storage.DocKey{Doc: o.Object, ID: o.ID}] = i
			ids = append(ids, o.ID)
		}
	}
	for part := range slices.Chunk(ids, 500) {
		links, err := ls.DocLinks(ctx, part)
		if err != nil {
			return err
		}
		for _, l := range links {
			i, ok := at[l.Child]
			// Bolasi boşqa bölakda bölsa, bog'laniş öşa bölakda ham keladi.
			if ok && slices.Contains(part, l.Child.ID) && plan.Has("document", l.Parent.Doc) {
				objs[i].BasedOn = append(objs[i].BasedOn, exLink{l.Parent.Doc, l.Parent.ID})
			}
		}
	}
	return nil
}

// saveLinks - xabardagi bog'lanişlar; mazmuni özgarmagan hujjatniki ham: 0.68 gaça ular almaşinmagan.
func saveLinks(ctx context.Context, tx storage.Tx, objs []exObject) error {
	lt, ok := tx.(storage.DocLinkTx)
	if !ok {
		return nil
	}
	for _, o := range objs {
		for _, l := range o.BasedOn {
			if err := lt.PutDocLink(ctx, storage.DocLink{Child: storage.DocKey{Doc: o.Object, ID: o.ID}, Parent: storage.DocKey{Doc: l.Doc, ID: l.ID}}); err != nil {
				return err
			}
		}
	}
	return nil
}

// exchangeCurrent - obyektning hozirgi holati bazadan; butunlay öçirilgan bölsa nil. Hujjat almaşuvning oraliq holatisiz öqiladi
// (docGate.read): aks holda boşqa bazaga qoralama ketardi (O29).
func (s *Server) exchangeCurrent(ctx context.Context, reg *metadata.SchemaRegistry, kind, object, id string, queued *queueReader) (obj *exObject, err error) {
	read := func() error {
		return s.exchangeOneVersion(ctx, kind, object, id, func(rec *storage.Record) (err error) {
			obj = nil
			if rec != nil {
				obj, err = s.exchangeOutgoing(ctx, reg, kind, object, *rec, queued)
			}
			return err
		})
	}
	if kind == "document" {
		err = s.docs.read(ctx, id, read)
	} else {
		err = read()
	}
	return obj, err
}

// exchangeOneVersion - fn obyektning qolgan qismlarini öqiydi (rec nil - yozuv yöq). Hujjat sarlavhasi, jadval qismlari va kelişuvi
// alohida öqiladi: orada hujjat özgargan bölsa (har yoziş versiyani oşiradi) fn yangi sarlavha bilan qayta çaqiriladi.
func (s *Server) exchangeOneVersion(ctx context.Context, kind, object, id string, fn func(rec *storage.Record) error) error {
	table := postgres.CatalogTable(object)
	if kind == "document" {
		table = postgres.DocumentTable(object)
	}
	var was *storage.Record
	for {
		recs, err := s.Store.Find(ctx, storage.Query{Table: table, Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: id}}})
		if err != nil {
			return err
		}
		if len(recs) == 0 {
			return fn(nil)
		}
		if was != nil && recordVersion(*was) == recordVersion(recs[0]) {
			return nil
		}
		if err := fn(&recs[0]); err != nil || kind != "document" {
			return err
		}
		was = &recs[0]
	}
}

// exchangeOutgoing - boşqa bazaga ketadigan holat. Töxtagan qayta ötkaziş navbati vaqtinça bekor qilgan hujjat (queued)
// ötkazilgan bölib ketadi: aks holda u boşqa bazada ham jimgina qoralama bölib qolardi. Kelişuvi şart hujjat navbatda
// özgartirilib, qayta kelişilmagan bölsa - qoralama: navbat ham uni ötkazmaydi (O13). Şu bazadagi boşqa server hozir almaşuv
// xabarini qabul qilayotgan bölsa (hujjatning tiklaş yozuvi bor, unposted.go) hujjat ötadimi, hali nomaʼlum: xabar berilmaydi
// (exchangeBusyError) va yuborilgan raqam surilmaydi (O23). Bitta serverda ham şunday: exchangeMu qabul tugaşini kutadi.
func (s *Server) exchangeOutgoing(ctx context.Context, reg *metadata.SchemaRegistry, kind, object string, rec storage.Record, queued *queueReader) (*exObject, error) {
	found, err := s.exchangeObject(ctx, reg, kind, object, rec)
	obj := &found
	if err != nil || kind != "document" || obj.Fields["posted"] == true || obj.Fields["deleted"] == true {
		return obj, err
	}
	if open, err := s.openUnposted(ctx, object, obj.ID, rec.Fields["number"]); err != nil || open {
		if open {
			err = &exchangeBusyError{docRefInfo{Name: object, ID: obj.ID, Number: rec.Fields["number"], Date: rec.Fields[metadata.DocumentDateColumn]}}
		}
		return obj, err
	}
	// Navbat hujjat va tiklaş yozuvidan KEYIN öqiladi: xabar tuzilayotganda hujjat unga tuşgan yoki undan çiqqan bölişi mumkin.
	// Undan keyin çiqsa hujjat ham özgargan, exchangeOneVersion uni qayta öqiydi.
	it, err := queued.waiting(ctx, obj.ID)
	if err != nil || it == nil {
		return obj, err
	}
	if posts, err := s.queuePosts(ctx, reg, object, obj.ID, it); err != nil || !posts {
		return obj, err
	}
	obj.Fields["posted"] = true
	return obj, nil
}

// queuePosts - töxtagan navbat (it) hujjatni yana ötkazadimi: kelişuvi şart hujjat özgartirilgan bölsa - yöq.
func (s *Server) queuePosts(ctx context.Context, reg *metadata.SchemaRegistry, object, id string, it *repostItem) (bool, error) {
	doc := reg.Documents[object]
	header, sections, err := s.fetchDocument(ctx, doc, id)
	if err != nil {
		return false, err
	}
	if _, err := s.approvalGateQueued(ctx, doc, it, header.Fields, sections); err != nil {
		if status, _ := classify(err); status >= http.StatusInternalServerError {
			return false, err
		}
		return false, nil
	}
	return true, nil
}

func exportValue(v any) any {
	switch x := v.(type) {
	case time.Time:
		// Mikrosekund: PostgreSQL shu aniqlikda saqlaydi - ikki backend bir xil matn bersin.
		return x.UTC().Round(time.Microsecond).Format(time.RFC3339Nano)
	case []byte:
		return string(x)
	}
	return v
}

func (s *Server) exchangeObject(ctx context.Context, reg *metadata.SchemaRegistry, kind, object string, rec storage.Record) (exObject, error) {
	obj := exObject{Kind: kind, Object: object, ID: rec.ID, Fields: map[string]any{}}
	for k, v := range rec.Fields {
		if k == "id" || k == "version" {
			continue
		}
		obj.Fields[k] = exportValue(v)
	}
	if obj.ID == "" {
		obj.ID, _ = rec.Fields["id"].(string)
	}
	if kind != "document" {
		obj.fillText(reg)
		return obj, nil
	}
	doc := reg.Documents[object]
	obj.Sections = map[string][]map[string]any{}
	for _, sec := range doc.TabularOrder {
		rows, err := s.Store.Find(ctx, storage.Query{Table: postgres.DocumentSectionTable(object, sec),
			Where: []storage.Condition{{Column: "doc_id", Op: storage.OpEq, Value: obj.ID}}, OrderBy: []string{"line_no"}})
		if err != nil {
			return obj, err
		}
		out := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			m := map[string]any{}
			for k, v := range row.Fields {
				if k != "doc_id" {
					m[k] = exportValue(v)
				}
			}
			out = append(out, m)
		}
		obj.Sections[sec] = out
	}
	obj.fillText(reg)
	return obj, nil
}

// fillText - matndagi NULL örniga "". Keyingi versiyada qöşilgan ixtiyoriy matn eski bazada NULL bölib qoladi, yangi yaratilgan bazada esa
// ustun NOT NULL: almaştirilmasa xabar rad etilardi, soliştirişda ham bir xil yozuv farqli körinardi.
func (o *exObject) fillText(reg *metadata.SchemaRegistry) {
	o.eachField(reg, func(f metadata.FieldDef, fields map[string]any) {
		col := strings.ToLower(f.Name)
		if v, ok := fields[col]; ok && v == nil && f.Type == metadata.TypeString {
			fields[col] = ""
		}
	})
}

// eachField - obyektning har maydoni, hujjat jadvallarining har qatorida ham.
func (o *exObject) eachField(reg *metadata.SchemaRegistry, fn func(f metadata.FieldDef, fields map[string]any)) {
	walk := func(defs []metadata.FieldDef, fields map[string]any) {
		for _, f := range defs {
			fn(f, fields)
		}
	}
	switch o.Kind {
	case "catalog":
		walk(reg.Catalogs[o.Object].Attributes, o.Fields)
	case "document":
		doc := reg.Documents[o.Object]
		walk(doc.HeaderFields, o.Fields)
		for sec, rows := range o.Sections {
			for _, row := range rows {
				walk(doc.TabularSections[sec], row)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Import
// ---------------------------------------------------------------------------

func (s *Server) handleExchangeImport(w http.ResponseWriter, r *http.Request) {
	plan, err := s.exchangePlan(r.PathValue("plan"))
	if err != nil {
		writeError(w, err)
		return
	}
	var msg exMessage
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, exchangeBodyLimit))
	dec.UseNumber()
	if err := dec.Decode(&msg); err != nil {
		writeError(w, fmt.Errorf("xabar o'qilmadi: %w", err))
		return
	}
	s.exchangeMu.Lock()
	defer s.exchangeMu.Unlock()
	res, err := s.exchangeApply(r.Context(), principalName(r), plan, r.PathValue("code"), &msg)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

type noApprovalGateKey struct{}

// exchangeApply — xabarni qo'llaydi (exchangeMu ostida).
func (s *Server) exchangeApply(ctx context.Context, user string, plan *metadata.ExchangePlanDef, code string, msg *exMessage) (*exResult, error) {
	user = cmp.Or(user, storage.AuditUser(ctx)) // foydalanuvçisiz: tugunning öz kaliti yoki avtomatik sinxronlaş
	self, err := s.exchangeSelf(ctx, plan.Name)
	if err != nil {
		return nil, err
	}
	if err := s.noteRestored(ctx); err != nil {
		return nil, err
	}
	n, err := s.exchangeNode(ctx, plan.Name, code)
	if err != nil {
		return nil, err
	}
	reg := s.reg()
	switch {
	case msg.Format != exchangeFormat && msg.Format != exchangeFormat2:
		return nil, fmt.Errorf("xabar formati %q (kutilgan %s)", msg.Format, exchangeFormat)
	case msg.Plan != plan.Name:
		return nil, fmt.Errorf("xabar %q rejasi uchun", msg.Plan)
	case !strings.EqualFold(msg.From, n.Code) || !strings.EqualFold(msg.To, self.Code):
		return nil, fmt.Errorf("xabar %s -> %s uchun, bu yerda %s -> %s kutilgan", msg.From, msg.To, n.Code, self.Code)
	case msg.Schema != reg.Version:
		return nil, fmt.Errorf("%w (xabarda %s, bazada %s)", errExchangeVersion, msg.Schema, reg.Version)
	}
	n.hear(msg)
	msg.Center = n.Center
	if self.Center && n.Center {
		_, _ = s.updateNode(ctx, plan.Name, code, func(n *exNode) { n.hear(msg) })
		return nil, errExchangeTwoCenters
	}
	if err := s.checkExchangeTopology(ctx, plan.Name, self); err != nil {
		return nil, err
	}
	if (self.Center || n.Center) && slices.ContainsFunc(msg.Objects, func(o exObject) bool { return o.Seq == nil }) {
		return nil, fmt.Errorf("%w: %s bazasida IRMOQ eski, markaz bilan almaşuv uçun uni ham yangilang", errExchangeConfig, n.Code)
	}
	if msg.Met, err = checkMets(plan, msg.Met); err != nil {
		return nil, err
	}
	res := &exResult{PostErrors: []map[string]any{}, Errors: []map[string]any{}}
	ctx = storage.WithChangeOrigin(ctx, n.Code)
	ctx = storage.WithAuditUser(ctx, user)
	ctx = context.WithValue(ctx, noApprovalGateKey{}, true)

	saved := context.WithoutCancel(ctx) // xabar qöllangan bölsa holati ham yozilsin
	last := false                       // sahifalarning oxirgisi: yangi hech narsa yöq, lekin oldingilaridan qolgan aylana oçilişi kerak
	for try := 1; ; try++ {
		var old bool
		if n, old, err = s.meetNode(saved, plan.Name, self, n, msg.exPeer, msg.Received, !msg.Full); err != nil {
			return nil, err
		}
		if old || !n.knows(msg.exPeer) || msg.Received > n.SentUpto { // jurnalimizning boşqa davri yoki biz bunça yubormaganmiz: tasdiqqa işonilmaydi
			msg.Received, msg.ReceivedFull = n.AckedUpto, !n.FullPending
		}
		if old || !n.knows(msg.exPeer) { // uçraşuv yozuvlari ham: olindi desak, nusxada yöqlari qayta kelmasdi
			msg.Met, msg.MetUpto, msg.MetReceived = nil, 0, n.MetAcked
		}
		// Yuboruvçi keyinroq bizdan köprog'ini olganini tasdiqlagan - demak bu xabar öşandan oldin tuzilgan (faylda qolib ketgan).
		// Undagi özgarişlar tasdiqlanmagan, yuboruvçi ularni hozirgi mazmuni bilan qayta yuboradi.
		late := !n.FullPending && msg.Received < n.AckedUpto
		// Bizning oldingi davrimizni aytgan xabar tiklaşdan oldin tuzilgan yoki narigi baza hali bilmaydi: qabul qilinmaydi, u buni
		// bizning xabarimizdan biladi va qayta yuboradi.
		stale := old || !n.knows(msg.exPeer) || n.Restored && !msg.Full || late || msg.Upto < n.ReceivedUpto
		if stale || (msg.Upto == n.ReceivedUpto && msg.Upto > 0 && !msg.Full) {
			res.Skipped, last = true, !stale && n.Partial && !msg.More
			break
		}
		err := s.exchangeApplyObjects(ctx, user, plan, self, n, msg, res)
		if err == nil {
			break
		}
		if try < 3 && errors.Is(err, errExchangeMoved) { // solişturilgandan keyin yozuv özgardi: yangi mazmuni bilan qaytadan
			if n, err = s.exchangeNode(ctx, plan.Name, code); err != nil {
				return nil, err
			}
			res = &exResult{PostErrors: []map[string]any{}, Errors: []map[string]any{}}
			continue
		}
		cause := s.exchangeCause(saved, err)
		_, _ = s.updateNode(saved, plan.Name, code, func(n *exNode) {
			now := time.Now().UTC()
			n.noteErrors(n.SendError, cause)
			n.LastImport = &now
		})
		return nil, err
	}
	checked := n
	err = s.inTx(saved, func(tx storage.Tx) (err error) {
		var cut []exMet
		if last {
			if err := lockTrees(saved, tx, planTrees(reg, plan)); err != nil {
				return err
			}
			if cut, err = s.breakGroupCycles(saved, tx, reg, plan, self, checked, msg, nil); err != nil {
				return err
			}
		}
		n, err = changeNode(saved, tx, plan.Name, code, func(n *exNode) error {
			n.ackSince(checked, msg.Received, msg.ReceivedFull, msg.MetReceived) // tasdiq: tugun bizdan şu raqamgaça olgan
			n.noteErrors(n.SendError, nil)
			now := time.Now().UTC()
			n.LastImport = &now
			n.hear(msg)
			if last && n.ReceivedUpto == checked.ReceivedUpto { // orada keyingi sahifa kelgan bölsa, yakuni hali oldinda
				n.Partial, n.PartialSeqs = false, nil
			}
			if !res.Skipped || n.Log != checked.Log || n.PeerLog != checked.PeerLog { // davr almaşgan: yozuvlar yangi davrda qayta keladi
				return nil
			}
			res.Met, err = saveMets(saved, tx, plan.Name, n, cut, msg) // obyektlari eski xabarda ham yozuvlar yangi bölişi mumkin
			return err
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	s.noteRenumbered(saved, user, res.Renumbered)
	if res.Met > 0 || len(msg.Met) > 0 {
		s.trimMets(saved, plan.Name)
	}
	s.dropDelivered(saved, plan.Name, n)
	res.Received, res.ReceivedFull, res.MetReceived, res.exPeer = n.ReceivedUpto, n.GotFull, n.MetReceived, n.peer()
	s.purgeExchangeChanges(ctx)
	return res, nil
}

// dropDelivered - yuboriş ogohlantirişini oladi, agar u yozilgan paytdagi hamma özgariş endi tasdiqlangan bölsa. Raqam emas, jurnal
// qaraladi: bekor bölgan tranzaksiya olgan raqam jurnalda yöq va uni heç kim tasdiqlamaydi. Yiqilsa keyingi xabarda qayta qaraladi.
func (s *Server) dropDelivered(ctx context.Context, plan string, n *exNode) {
	if n.SendError == nil || n.FullPending {
		return
	}
	cl, err := s.changeLog()
	if err != nil {
		return
	}
	if left, err := cl.ChangesAfter(ctx, n.AckedUpto, 1); err != nil || len(left) > 0 && left[0].Seq <= n.SendErrorUpto {
		return
	}
	_, _ = s.updateNode(ctx, plan, n.Code, func(x *exNode) {
		if x.SendErrorUpto == n.SendErrorUpto && x.SendErrorSync == n.SendErrorSync {
			x.noteErrors(nil, x.ReceiveError)
		}
	})
}

// exchangeFields — JSON qiymatlarini saqlash turlariga: butun son - int64, qolgani o'zgarishsiz (decimal,
// vaqt va havolalar matn; backend vaqt matnini RFC3339 sifatida qabul qiladi).
func exchangeFields(src map[string]any, skip ...string) map[string]any {
	out := make(map[string]any, len(src))
outer:
	for k, v := range src {
		for _, s := range skip {
			if k == s {
				continue outer
			}
		}
		if n, ok := v.(json.Number); ok {
			if i, err := strconv.ParseInt(string(n), 10, 64); err == nil {
				out[k] = i
			} else {
				out[k] = string(n)
			}
			continue
		}
		out[k] = v
	}
	return out
}

// exchangeCatalogOrder — xabardagi ma'lumotnomalar: boshqasiga havola qilgani keyin (FK), har birida ota
// element bolasidan oldin.
func exchangeCatalogOrder(reg *metadata.SchemaRegistry, objs []exObject) []exObject {
	byCat := map[string][]exObject{}
	var names []string
	for _, o := range objs {
		if o.Kind != "catalog" {
			continue
		}
		if byCat[o.Object] == nil {
			names = append(names, o.Object)
		}
		byCat[o.Object] = append(byCat[o.Object], o)
	}
	sort.Strings(names)
	deps := map[string][]string{}
	selfRef := map[string][]string{}
	for _, name := range names {
		c := reg.Catalogs[name]
		if c == nil {
			continue
		}
		for _, f := range c.Attributes {
			if rc, ok := f.RefCatalog(); ok {
				if rc.Name == name {
					selfRef[name] = append(selfRef[name], f.Name)
				} else if byCat[rc.Name] != nil {
					deps[name] = append(deps[name], rc.Name)
				}
			}
		}
	}
	var out []exObject
	done, visiting := map[string]bool{}, map[string]bool{}
	var visit func(string)
	visit = func(name string) {
		if done[name] || visiting[name] {
			return
		}
		visiting[name] = true
		for _, d := range deps[name] {
			visit(d)
		}
		visiting[name] = false
		done[name] = true
		rows := byCat[name]
		if len(selfRef[name]) > 0 {
			rows = parentsFirst(rows, selfRef[name])
		}
		out = append(out, rows...)
	}
	for _, name := range names {
		visit(name)
	}
	return out
}

func parentsFirst(rows []exObject, refFields []string) []exObject {
	ids := map[string]bool{}
	for _, r := range rows {
		ids[r.ID] = true
	}
	placed := map[string]bool{}
	var out []exObject
	for len(out) < len(rows) {
		progress := false
		for _, r := range rows {
			if placed[r.ID] {
				continue
			}
			ready := true
			for _, f := range refFields {
				if p, _ := r.Fields[f].(string); p != "" && p != r.ID && ids[p] && !placed[p] {
					ready = false
				}
			}
			if ready {
				placed[r.ID], progress = true, true
				out = append(out, r)
			}
		}
		if !progress { // halqa - qolganlari öz tartibida, ixtiyoriy havolasi keyin yoziladi (lateRefs)
			for _, r := range rows {
				if !placed[r.ID] {
					placed[r.ID] = true
					out = append(out, r)
				}
			}
		}
	}
	return out
}

// canonicalIDs - id va havolalar yagona yozuvda (metadata.CanonicalUUID). Taşqi dastur katta harf yoki defissiz yuborsa,
// SQLite ularni şundayligiça saqlardi: obyekt röyxatda bor, oçilganda esa topilmasdi (O236).
func (o *exObject) canonicalIDs(reg *metadata.SchemaRegistry) {
	o.ID = metadata.CanonicalUUID(o.ID)
	for i := range o.BasedOn {
		o.BasedOn[i].ID = metadata.CanonicalUUID(o.BasedOn[i].ID)
	}
	o.eachField(reg, func(f metadata.FieldDef, fields map[string]any) {
		if f.Type != metadata.TypeRef && f.Type != metadata.TypeUUID {
			return
		}
		col := strings.ToLower(f.Name)
		if v, ok := fields[col].(string); ok {
			fields[col] = metadata.CanonicalUUID(v)
		}
	})
}

// posted - hujjat manbada ötkazilgan (belgilangani ötkazilmaydi).
func (o exObject) posted() bool { return o.Fields["posted"] == true && o.Fields["deleted"] != true }

// exchangeApplyObjects - node: xabar eskirmaganini tekşirgan holat.
func (s *Server) exchangeApplyObjects(ctx context.Context, user string, plan *metadata.ExchangePlanDef, self exSelf, node *exNode, msg *exMessage, res *exResult) error {
	// Boşlangan xabar aloqa uzilsa ham oxirigaça qöllanadi: orada hujjatlar vaqtinça bekor qilingan (unposted.go).
	request := ctx
	ctx = context.WithoutCancel(ctx)
	var later []unpostedItem // baza javob bermadi: pastdagi qulflar boşatilgaç fonda tiklanadi
	defer func(ctx context.Context) {
		for _, x := range later {
			s.restoreInBackground(ctx, x)
		}
	}(ctx)
	// Qayta ötkaziş paytida xabar qabul qilinmaydi: keyingi sinxronlaşda qayta yuboriladi.
	ctx, release, err := s.gate.enter(noGateWait(ctx))
	if err != nil {
		return err
	}
	defer release()
	reg := s.reg()
	linked := false
	for i := range msg.Objects {
		o := &msg.Objects[i]
		if !plan.Has(o.Kind, o.Object) {
			return fmt.Errorf("xabarda rejaga kirmagan obyekt: %s.%s", o.Kind, o.Object)
		}
		o.canonicalIDs(reg)
		o.fillText(reg) // eski platformadagi baza NULL yuborişi mumkin
		if !exchangeIDRe.MatchString(o.ID) {
			return fmt.Errorf("xabarda noto'g'ri id (%s.%s %q)", o.Kind, o.Object, o.ID)
		}
		for _, l := range o.BasedOn {
			if o.Kind != "document" || !plan.Has("document", l.Doc) || !exchangeIDRe.MatchString(l.ID) {
				return fmt.Errorf("xabarda notöğri bog'laniş (%s.%s %s: asosi %s %q)", o.Kind, o.Object, o.ID, l.Doc, l.ID)
			}
		}
		linked = linked || len(o.BasedOn) > 0
	}
	if ls, ok := s.Store.(storage.DocLinkStore); ok && linked { // jadval tranzaksiyadan oldin yaratiladi
		if err := ls.EnsureDocLinks(ctx); err != nil {
			return err
		}
	}
	// Mazmuni shu bazadagidek obyektlar qo'llanmaydi (qayta yozilmaydi, hujjat qayta o'tkazilmaydi): to'liq
	// xabar qaytib kelganda yoki takroriy yuborishda.
	var differs, changed []exObject
	var settled []docRef // manbada ötkazilmagan: şu bazadagi töxtagan navbat ham ötkazmasin
	settle := func(o exObject, version int64) {
		if o.Kind == "document" && !o.posted() {
			settled = append(settled, docRef{Doc: o.Object, ID: o.ID, Version: version})
		}
	}
	queued, err := s.queuedIDs(ctx)
	if err != nil {
		return err
	}
	local, compared := map[string]*exObject{}, map[string]int64{} // qaror şu versiyaga berilgan
	var contested []exObject
	for _, o := range msg.Objects {
		was, version, err := s.exchangeLocal(ctx, reg, o)
		if err != nil {
			return err
		}
		held := false // navbat vaqtinça bekor qilgan: boşqa bazaga ham ötkazilgan bölib ketadi (exchangeOutgoing)
		if it := queued[o.ID]; was != nil && o.Kind == "document" && it != nil && was.Fields["posted"] != true && was.Fields["deleted"] != true {
			if held, err = s.queuePosts(ctx, reg, o.Object, o.ID, it); err != nil {
				return err
			}
		}
		same := was != nil && was.canon() == o.canon()
		if same && !held {
			res.Unchanged++
			settle(o, version)
			continue
		}
		if held {
			was.Fields["posted"] = true
			same = was.canon() == o.canon() // mazmuni bir xil: qabul hujjatni navbatni kutmay ötkazadi, tanlaydigan narsa yöq
		}
		differs, local[o.ID], compared[o.ID] = append(differs, o), was, version
		if !same {
			contested = append(contested, o)
		}
	}
	takes, err := s.exchangeChoose(ctx, self, node, msg, contested, local)
	if err != nil {
		return err
	}
	var mets []exMet
	echo := map[string]bool{}
	for _, o := range differs {
		take := takes[o.ID]
		if take.met != nil {
			mets = append(mets, *take.met)
		}
		if take.keep {
			res.Unchanged++
			continue
		}
		settle(o, 0)
		echo[o.ID] = take.echo
		changed = append(changed, o)
	}
	ctx = storage.WithChangeEcho(ctx, echo)
	catalogs := exchangeCatalogOrder(reg, changed)
	var docs []exObject
	for _, o := range changed {
		if o.Kind == "document" {
			docs = append(docs, o)
		}
	}
	// Xabar atomik qöllanadi (2026-12-20): yoki hammasi, yoki hech narsa. Ötkazişdan çiqariş va qayta ötkaziş
	// alohida tranzaksiyalarda (posting/document paketlari), şuning uçun yiqilişda kompensatsiya: şu xabar uçun
	// ötkazişdan çiqarilgan hujjatlar eski mazmuni bilan qayta ötkaziladi, xabar "qabul qilingan" deb belgilanmaydi
	// (keyingi sinxronlaşda qayta yuboriladi). Avval: bitta hujjatni ötkazişdan çiqarib bölmasa u jim taşlab ketilardi
	// (uning özgarişi endi hech qaçon kelmasdi), maʼlumot tranzaksiyasi yiqilsa hujjatlar ötkazilmagan qolardi.
	//
	// open - ötkazilişi şart, hali ötkazilmagan hujjatlar (bazada ham yozuvi bor, 0.62): avval eski mazmuni bilan, xabar
	// yozilgaç manbada ötkazilganlari yangi mazmuni bilan. Dastur öçirilsa RestoreUnposted ularni işga tuşişda ötkazadi.
	var open []unpostedItem
	frees := map[string]func(){}
	defer func() {
		for _, free := range frees {
			free()
		}
	}()
	finish := func(done func(unpostedItem), keep func(unpostedItem) bool) []unpostedItem {
		left := s.restoreAll(ctx, open, func(x unpostedItem) {
			done(x)
			if free := frees[x.u.ID]; free != nil { // katta xabarda hujjatni oçiş hammasi tugaşini kutmasin
				free()
			}
		})
		open = nil
		for _, x := range left {
			var err error
			if keep(x) {
				err = s.queueUnposted(ctx, x.doc, x.u, x.err)
			} else {
				err = s.inTx(ctx, func(tx storage.Tx) error { return x.u.drop(ctx, tx) })
			}
			if err != nil {
				later = append(later, x)
			}
		}
		return left
	}
	always, nothing := func(unpostedItem) bool { return true }, func(unpostedItem) {}
	compensate := func(cause error) error {
		var failed []string
		for _, x := range finish(nothing, always) {
			failed = append(failed, fmt.Sprintf("Document.%s %s: %s", x.doc.Name, x.u.ID, hookMessage(ctx, x.err)))
		}
		if len(failed) > 0 {
			return fmt.Errorf("%w; xabar qabul qilinmadi, quyidagi hujjatlar qayta ötmadi va qayta ötkaziş navbatiga tuşdi: %s", cause, strings.Join(failed, "; "))
		}
		if noReply(cause) {
			return fmt.Errorf("%w; xabar qabul qilingani tasdiqlanmadi, keyingi sinxronlaşda qayta yuboriladi", cause)
		}
		return fmt.Errorf("%w; xabar qabul qilinmadi, baza xabardan oldingi holatda (keyingi sinxronlaşda qayta yuboriladi)", cause)
	}
	defer func() {
		if p := recover(); p != nil { // dastur xatosi: hujjatlar ötkaziladi, xato esa odatdagidek jurnalga tuşadi
			finish(nothing, always)
			panic(p)
		}
	}()
	origin := storage.ChangeOrigin(ctx)
	visible := map[string]bool{} // şu bazada ötkazilgan edi: ötmasa navbatda körinadi
	// 0) O'tkazilgan hujjatlar avval o'tkazishdan chiqariladi (yangi ma'lumot bilan qayta o'tkaziladi). Ma'lumot
	// tranzaksiyasi hujjatni shu yerda o'qilgan versiya bilan yozadi: oraliqda shu bazada kimdir uni o'zgartirsa yoki
	// o'tkazsa, eskirgan versiya - butun xabar bekor (aks holda harakatlar ikki marta yozilardi).
	versions := map[string]int64{}
	for _, o := range docs {
		// Hujjat ötkazilgunça tahrirdagidek band (docgate.go): xodim şu orada saqlagan mazmun kelişuvsiz ötib ketmasin.
		// Kimdir ötkazilganini tahrirlayotgan bölsa xabar keyingi sinxronlaşga qoladi.
		free, err := s.docs.edit(o.ID)
		if err != nil {
			return compensate(fmt.Errorf("Document.%s %s: %w", o.Object, o.ID, err))
		}
		frees[o.ID] = free
		doc := reg.Documents[o.Object]
		old, sections, err := s.fetchDocument(ctx, doc, o.ID)
		if gone := errors.Is(err, storage.ErrNotFound); gone && local[o.ID] == nil {
			continue
		} else if gone {
			return compensate(errExchangeMoved)
		}
		if err != nil {
			return compensate(err)
		}
		if local[o.ID] == nil || compared[o.ID] != recordVersion(old) {
			return compensate(errExchangeMoved)
		}
		versions[o.ID] = recordVersion(old)
		if err := s.approvalBeforeWrite(ctx, doc, o.ID); err != nil {
			return compensate(err)
		}
		if old.Fields["posted"] != true {
			// Boşqa server uni şu payt vaqtinça bekor qilgan bölişi mumkin: u ham ötkazilgan edi.
			open, err := s.openUnposted(ctx, o.Object, o.ID, old.Fields["number"])
			if err != nil {
				return compensate(err)
			}
			visible[o.ID] = open || queued[o.ID] != nil
			continue
		}
		u, err := newUnposted(doc, old, sections, user)
		if err != nil {
			return compensate(err)
		}
		u.Origin = origin
		same := func(fields map[string]any) error { // yozuvdagi mazmun aynan bekor qilinayotgani bölsin
			if v, _ := fields["version"].(int64); v != recordVersion(old) {
				return storage.ErrStaleState
			}
			return nil
		}
		uctx := document.WithUnpostTx(document.WithRowCheck(document.WithSchema(ctx, s.reg()), same), u.save)
		if err := document.Unpost(uctx, s.Store, doc, o.ID); err != nil {
			if u.unsure && noReply(err) { // Commit bajarilgan bölişi mumkin
				open = append(open, unpostedItem{doc: doc, u: u})
			}
			return compensate(fmt.Errorf("Document.%s %s: o'tkazishdan chiqarilmadi: %w", doc.Name, o.ID, err))
		}
		u.unsure = false
		open = append(open, unpostedItem{doc: doc, u: u})
		versions[o.ID], visible[o.ID] = u.Version, true
		if s.editPause != nil {
			s.editPause()
		}
	}
	var accepted []unpostedItem // manbada ötkazilganlar
	for _, o := range docs {
		if o.posted() {
			accepted = append(accepted, unpostedItem{doc: reg.Documents[o.Object], u: &unpostedDoc{
				Token: uuid.NewString(), Version: versions[o.ID] + 1, // yangi hujjatda 1
				exObject: exObject{Kind: o.Kind, Object: o.Object, ID: o.ID, Fields: map[string]any{metadata.DocumentDateColumn: o.Fields[metadata.DocumentDateColumn]}},
				User:     user, At: time.Now().UTC(), Origin: origin, Accepted: true}})
		}
	}
	// 1) Ma'lumot bitta tranzaksiyada.
	var renamed []exRenumbered
	err = s.inTx(ctx, func(tx storage.Tx) error {
		if err := lockTrees(ctx, tx, planTrees(reg, plan)); err != nil { // qatorlardan oldin (treeLock)
			return err
		}
		rd, err := storage.ReaderOf(tx)
		if err != nil {
			return err
		}
		put := func(table, id string, fields map[string]any, exists bool, version int64) error {
			if exists {
				delete(fields, "created_at")
				return tx.Update(ctx, table, id, fields, version)
			}
			return tx.BulkInsert(ctx, table, []storage.Record{{Table: table, ID: id, Fields: fields}})
		}
		late := newLateRefs(catalogs, local)
		for _, o := range catalogs {
			table := postgres.CatalogTable(o.Object)
			recs, err := rd.Find(ctx, storage.Query{Table: table, Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: o.ID}}})
			if err == nil && (len(recs) > 0 != (local[o.ID] != nil) || len(recs) > 0 && recordVersion(recs[0]) != compared[o.ID]) {
				err = errExchangeMoved
			}
			if err == nil {
				fields := exchangeFields(o.Fields, "id", "version", "updated_at")
				late.hold(reg.Catalogs[o.Object], table, o.ID, fields, compared[o.ID]+1) // yangi yozuvda 1
				err = put(table, o.ID, fields, len(recs) > 0, compared[o.ID])
				if errors.Is(err, storage.ErrStaleState) {
					err = errExchangeMoved
				}
			}
			if err != nil {
				return fmt.Errorf("Catalog.%s %s: %w", o.Object, o.ID, err)
			}
			res.Applied++
		}
		if err := late.write(ctx, tx); err != nil {
			return err
		}
		nums, err := s.placeNumbers(ctx, rd, tx, docs, local, echo, self.Center && !node.Restored)
		if err != nil {
			return fmt.Errorf("hujjat raqamlari: %w", err)
		}
		freed := nums.freed
		res.Renumbered = nums.changed
		for _, o := range docs { // raqamni narigi baza almaştirgan: şu bazadagi hujjat tarixida ham körinsin
			if was := local[o.ID]; was != nil && nums.given[o.ID] == "" {
				old, _ := was.Fields["number"].(string)
				if n, _ := o.Fields["number"].(string); old != "" && n != "" && old != n {
					renamed = append(renamed, exRenumbered{Document: o.Object, ID: o.ID, Old: old, New: n})
				}
			}
		}
		cut, err := s.breakGroupCycles(ctx, tx, reg, plan, self, node, msg, changed)
		if err != nil {
			return err
		}
		mets = append(mets, cut...)
		for _, o := range docs {
			doc := reg.Documents[o.Object]
			if n := nums.given[o.ID]; n != "" {
				o.Fields["number"] = n
			}
			fields := exchangeFields(o.Fields, "id", "version", "updated_at")
			fields["posted"] = false
			version, ok := versions[o.ID] // yöq - yangi hujjat
			if freed[o.ID] {
				version++
			}
			if err := put(postgres.DocumentTable(doc.Name), o.ID, fields, ok, version); err != nil {
				return fmt.Errorf("Document.%s %s: %w", doc.Name, o.ID, err)
			}
			if err := putSections(ctx, tx, doc, o.ID, o.Sections); err != nil {
				return err
			}
			res.Applied++
		}
		// Qulflar tartibi hamma joyda bir xil: hujjat, navbat, tiklaş yozuvi, tugun holati.
		if err := settleQueued(ctx, tx, settled...); err != nil {
			return err
		}
		for _, x := range open { // eski mazmun endi kerak emas
			if err := x.u.drop(ctx, tx); err != nil {
				return err
			}
		}
		for _, x := range accepted {
			if freed[x.u.ID] {
				x.u.Version++
			}
			if err := x.u.save(ctx, tx); err != nil {
				return err
			}
		}
		// Qabul raqami maʼlumot bilan birga yoziladi. Xabar solişturilgandan keyin boşqa server şu tugundan boşqasini qabul qilgan
		// bölsa bunisi rad etiladi: eski xabar yangi mazmunni almaştirardi yoki yangisi «özgarişsiz» deb ötkazib yuborilardi.
		_, err = changeNode(ctx, tx, plan.Name, node.Code, func(n *exNode) error {
			if n.ReceivedUpto != node.ReceivedUpto || n.PeerLog != node.PeerLog || n.Log != node.Log {
				return fmt.Errorf("%s tugunidan şu payt boşqa xabar qabul qilindi: %w", n.Code, storage.ErrStaleState)
			}
			n.ReceivedUpto, n.ReceivedAt, n.Drift, n.GotFull, n.Restored = msg.Upto, &msg.Created, 0, n.GotFull || msg.Full, n.Restored && !msg.Full
			n.page(msg)
			res.Met, err = saveMets(ctx, tx, plan.Name, n, mets, msg)
			return err
		})
		if err != nil {
			return err
		}
		return saveLinks(ctx, tx, msg.Objects) // tugun qulfi ostida: ikki server bir xil bog'lanişlarni turli tartibda yozmaydi
	})
	if err != nil {
		if noReply(err) { // xabar yozilgan bölişi mumkin: qaysi yozuvlar bazada bölsa, öşalar bajariladi
			for _, x := range accepted {
				if x.u.unsure {
					open = append(open, x)
				}
			}
		}
		return compensate(err)
	}
	open = accepted
	for _, x := range open {
		x.u.unsure = false
	}
	s.noteRenumbered(ctx, user, renamed)
	if s.editWritten != nil {
		s.editWritten()
	}
	for _, o := range docs {
		s.approvalAfterWrite(ctx, reg.Documents[o.Object], o.ID, user) // şu bazadagi kelişuv eski mazmunga berilgan
		if !o.posted() {
			frees[o.ID]()
		}
	}
	// 2) Manbada o'tkazilganlar shu yerda o'tkaziladi. Bu yerdagi xato xabarni bekor qilmaydi: ma'lumot manbadagidek
	// qabul qilingan, hujjat esa shu bazada o'tkazilmagan qoladi va post_errors'da ko'rsatiladi (masalan bu bazada
	// qoldiq yetmasa) - aks holda bitta hujjat butun almashuvni to'xtatib qo'yardi. Şu bazada ötkazilgan edi yoki javobni
	// oladigan odam yöq bölsa u qayta ötkaziş navbatiga ham tuşadi (0.62).
	left := finish(func(unpostedItem) { res.Posted++ }, func(x unpostedItem) bool {
		status, _ := classify(x.err)
		return visible[x.u.ID] || request.Err() != nil || status >= http.StatusInternalServerError || errors.Is(x.err, errRestoreChanged)
	})
	numbers := map[string]any{}
	for _, o := range docs {
		numbers[o.ID] = o.Fields["number"]
	}
	for _, x := range left {
		res.PostErrors = append(res.PostErrors, map[string]any{"document": x.doc.Name, "id": x.u.ID, "number": numbers[x.u.ID], "error": hookMessage(ctx, x.err)})
	}
	for _, kind := range []string{"catalog", "document"} {
		objs := map[string]bool{}
		for _, o := range msg.Objects {
			if o.Kind == kind {
				objs[o.Object] = true
			}
		}
		for name := range objs {
			s.live.publish(liveEvent{Type: "change", Data: map[string]any{"kind": kind, "object": name, "action": "exchange"}, filter: func(p *principal) bool {
				return p == nil || p.can(map[string]string{"catalog": metadata.PermCatalogs, "document": metadata.PermDocuments}[kind], name, metadata.ActionRead)
			}})
		}
	}
	return nil
}

// exchangeLocal - kelgan obyektning şu bazadagi mazmuni va versiyasi; nil - yöq.
func (s *Server) exchangeLocal(ctx context.Context, reg *metadata.SchemaRegistry, o exObject) (local *exObject, version int64, err error) {
	err = s.exchangeOneVersion(ctx, o.Kind, o.Object, o.ID, func(rec *storage.Record) error {
		local = nil
		if rec == nil {
			return nil
		}
		obj, err := s.exchangeObject(ctx, reg, o.Kind, o.Object, *rec)
		local, version = &obj, recordVersion(*rec)
		return err
	})
	if err != nil || local == nil {
		return nil, 0, err
	}
	return local, version, nil
}

// canon - soliştiriş uçun mazmun (updated_at hisobga olinmaydi).
func (o exObject) canon() string {
	f := map[string]any{}
	for k, v := range o.Fields {
		if k != "updated_at" {
			f[k] = v
		}
	}
	if len(o.Sections) == 0 { // jadval qismi yöq hujjat: xabarda maydon umuman yöq, bazadan esa böş map
		o.Sections = nil
	}
	b, _ := json.Marshal(map[string]any{"f": f, "s": o.Sections})
	return string(b)
}

// ---------------------------------------------------------------------------
// HTTP orqali sinxronlash (boshqa IRMOQ bazasi bilan)
// ---------------------------------------------------------------------------

// exchangeLateRetries - eskirgan xabar neça marta qayta tuziladi; undan keyin yuboriş töxtaydi (errExchangeUndelivered).
const exchangeLateRetries = 3

var exchangeHTTP = &http.Client{
	Timeout: 5 * time.Minute,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return errors.New("yo'naltirishga ruxsat yo'q")
	},
}

// lockExchangeConfig - sinxronlaş va almaşuv sozlamasi (şu baza, tugunlar) navbati. Sinxronlaş tarmoq sörovida exchangeMu ni
// boşatadi, lekin tugun manzili öşanda ham özgarmasligi kerak: eski bazadan kelgan xabar yangisiniki bölib yozilardi.
func (s *Server) lockExchangeConfig() (unlock func()) {
	s.exchangeSyncMu.Lock()
	s.exchangeMu.Lock()
	return func() {
		s.exchangeMu.Unlock()
		s.exchangeSyncMu.Unlock()
	}
}

func (s *Server) handleExchangeSync(w http.ResponseWriter, r *http.Request) {
	plan, err := s.exchangePlan(r.PathValue("plan"))
	if err != nil {
		writeError(w, err)
		return
	}
	ctx := r.Context()
	res := s.syncNode(ctx, principalName(r), plan, r.PathValue("code"))
	if res.err != nil {
		writeError(w, res.err)
		return
	}
	for key, e := range map[string]error{"busy": res.send, "receive_error": res.receive} {
		if e != nil {
			res.out[key] = s.errorCause(ctx, principalOf(r), e)
		}
	}
	writeJSON(w, http.StatusOK, res.out)
}

// syncResult - send, receive: yarmi ötgan sinxronlaşning sabablari (exchangeSync), fails - ketma-ket yiqilganlari, şunisi bilan.
type syncResult struct {
	out                map[string]any
	send, receive, err error
	fails              int
}

// syncNode - bitta tugun bilan sinxronlaş va natijasini tugunga yoziş: tugma ham, avtomatik ham (exchange_auto.go).
func (s *Server) syncNode(ctx context.Context, user string, plan *metadata.ExchangePlanDef, code string) syncResult {
	defer s.lockExchangeConfig()()
	sync := uuid.NewString()
	out, send, receive, err := s.exchangeSync(ctx, user, plan, code, sync)
	if errors.Is(err, errExchangeSending) { // mijoz navbatni kutmadi: bu sinxronlaş tugun holatiga heç narsa qöşmaydi
		return syncResult{err: err}
	}
	sendCause, receiveCause := s.exchangeCause(ctx, send), s.exchangeCause(ctx, receive)
	last, lastErr := int64(0), error(nil)
	if send != nil {
		last, lastErr = s.lastChange(context.WithoutCancel(ctx))
	}
	saved, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second) // mijoz uzilsa ham yoziladi, baza jim qolsa kutilmaydi
	defer cancel()
	n, saveErr := s.updateNode(saved, plan.Name, code, func(n *exNode) {
		now := s.now().UTC()
		n.LastSync = &now
		if send == nil && receive == nil && err == nil {
			n.SyncedAt, n.SyncFails = &now, 0
		} else {
			n.SyncTry = &now
			n.SyncFails++
		}
		if n.Sending != nil && n.Sending.Sync == sync {
			n.Sending = nil // javobsiz qolgan xabarni tugunning keyingi xabari tasdiqlaydi
		}
		lastReceive := receiveCause
		if err != nil && receive == nil { // yuboriş yiqildi, olişga navbat kelmadi: uning oxirgi xatosi turadi
			lastReceive = n.ReceiveError
		}
		if sendCause == nil && n.SendErrorSync != "" && n.SendErrorSync != sync { // bizning xabarimizdan keyin boşqa server yubora olmadi
			n.noteErrors(n.SendError, lastReceive)
			return
		}
		n.noteErrors(sendCause, lastReceive)
		if n.SendErrorUpto, n.SendErrorSync = last, sync; lastErr != nil {
			n.SendErrorUpto = n.SentUpto
		}
		if sendCause == nil {
			n.SendErrorSync = ""
		}
	})
	if saveErr == nil && sendCause == nil { // boşqa serverniki qolgan bölsa: yuborilmagan narsa bormi
		s.dropDelivered(saved, plan.Name, n)
	}
	if saveErr == nil && receive == nil && len(n.Constants) > 0 {
		if err := s.placeConstants(saved, plan.Name, code); err != nil { // keyingi sinxronlaşda qayta uriniladi
			slog.Warn("almaşuv: konstantalar qöyilmadi", "plan", plan.Name, "node", code, "error", err)
		}
	}
	res := syncResult{out: out, send: send, receive: receive, err: err}
	if n != nil {
		res.fails = n.SyncFails
	}
	return res
}

// lastChange - jurnalning oxirgi raqami. Muddati alohida: jurnal jim qolsa, undan keyingi yakuniy yozuvga vaqt qoladi.
func (s *Server) lastChange(ctx context.Context) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cl, err := s.changeLog()
	if err != nil {
		return 0, err
	}
	return cl.MaxChangeSeq(ctx)
}

// exchangeCause - tugunga yoziladigan xato sababi (nil - xato yöq). Tranzaksiyadan oldin hisoblanadi: bazadan öqişi mumkin.
// Röyxatni faqat administrator köradi.
func (s *Server) exchangeCause(ctx context.Context, err error) *errorCause {
	if err == nil {
		return nil
	}
	c := s.errorCause(ctx, &principal{Admin: true}, err)
	return &c
}

// noteErrors - tugunning oxirgi xatolari: yuboriş va oliş (nil - xato yöq).
func (n *exNode) noteErrors(send, receive *errorCause) {
	n.LastError, n.SendError, n.ReceiveError = "", send, receive
	for _, c := range []*errorCause{send, receive} {
		if c != nil {
			n.LastError = strings.TrimPrefix(n.LastError+"; "+c.Error, "; ")
		}
	}
}

// exchangeSync - yuboradi, keyin oladi. Band hujjat (errExchangeBusy) yoki qabul qilinmagan xabar (errExchangeUndelivered) faqat öz
// yönalişini töxtatadi: natija xato (send, receive) bilan BIRGA qaytadi, aks holda qabul qilinib ötmagan hujjatlar röyxati
// (post_errors) yöqolardi. Yuborişda ogohlantiriş bölsa, oliş har qanday xato bilan yiqilsa ham natija qaytadi. Boşqa xatoda
// err ham bor: u send yoki receive ning özi, natija nil.
//
// exchangeMu ostida çaqiriladi, lekin narigi baza javobini kutganda qulf boşatiladi (O84): şu payt narigi bazaning öz xabari
// qabul qilinişi mumkin. Şuning uçun tugun holati har qadamda bazadan qayta öqiladi.
//
// sync - şu sinxronlaş belgisi. Bitta bazada ikki server bölsa, tugunga yuborilgan xabar bir vaqtda bitta: ikkinçisi birinçisining
// javobini kutadi (build). Ikkalasi birga yuborilsa, narigi baza ikkinçisini takroriy deb ötkazib yuborar, biz esa buni raqam qayta
// işlatilganidan ajratolmasdik.
func (s *Server) exchangeSync(ctx context.Context, user string, plan *metadata.ExchangePlanDef, code, sync string) (out map[string]any, send, receive, err error) {
	call := func(method, u, token string, body []byte, out any) error {
		s.exchangeMu.Unlock()
		defer s.exchangeMu.Lock()
		return exchangeCall(ctx, method, u, token, body, out)
	}
	build := func() (*exMessage, error) {
		for {
			msg, err := s.exchangeBuild(ctx, plan, code, false, sync)
			if !errors.Is(err, errExchangeSending) {
				return msg, err
			}
			s.exchangeMu.Unlock()
			select {
			case <-ctx.Done():
			case <-time.After(200 * time.Millisecond):
			}
			s.exchangeMu.Lock()
			if ctx.Err() != nil {
				return nil, fmt.Errorf("%w: %w", errExchangeSending, ctx.Err())
			}
		}
	}
	failed := func(err error) (map[string]any, error, error, error) { return nil, err, nil, err }
	self, err := s.exchangeSelf(ctx, plan.Name)
	if err != nil {
		return failed(err)
	}
	n, err := s.exchangeNode(ctx, plan.Name, code)
	if err != nil {
		return failed(err)
	}
	if n.URL == "" {
		return failed(fmt.Errorf("%w: %s tugunining manzili (url) berilmagan - fayl orqali almashing", errExchangeConfig, n.Code))
	}
	if err := s.checkExchangeTopology(ctx, plan.Name, self); err != nil {
		return failed(err)
	}
	base := strings.TrimRight(n.URL, "/") + "/api/v1/exchange/" + url.PathEscape(plan.Name) + "/nodes/" + url.PathEscape(self.Code)
	token := ""
	if n.Key != "" {
		if token, err = s.nodeToken(plan.Name, n); err != nil {
			return failed(err)
		}
	} else if n.User != "" {
		b, _ := json.Marshal(map[string]string{"username": n.User, "password": secretValue(n.Password)})
		var lr struct {
			Token string `json:"token"`
		}
		if err := call(http.MethodPost, strings.TrimRight(n.URL, "/")+"/api/v1/auth/login", "", b, &lr); err != nil {
			return failed(fmt.Errorf("%s: kirish: %w", n.Code, err))
		}
		token = lr.Token
	}
	out = map[string]any{}
	sent, received := []any{}, []any{}
	// fail - oliş yiqildi: yuboriş ogohlantirişi bölsa, u yöqolmaydi.
	fail := func(err error) (map[string]any, error, error, error) {
		if send == nil {
			return nil, nil, err, err
		}
		out["received"] = received
		return out, send, err, nil
	}
	tries, round, pages := 0, 0, 1
	told := int64(0) // narigi bazaga "şu raqamgaça oldik" deb aytganimiz
again:
	send = nil
	// 1) Yuborish (ko'p bo'lsa bir necha xabar).
	for i := 0; i < exchangeSendLimit; i++ {
		msg, err := build()
		if errors.Is(err, errExchangeBusy) {
			send = err
			break
		}
		if err != nil {
			return failed(err)
		}
		b, err := json.Marshal(msg)
		if err != nil {
			return failed(err)
		}
		var res exResult
		if err := call(http.MethodPost, base+"/import", token, b, &res); err != nil {
			return failed(fmt.Errorf("%s: yuborish: %w", n.Code, err))
		}
		sent, told = append(sent, res), msg.Received
		// Javob tasdiq beradi: keyingi xabar tasdiqlanmaganlardan boshlanadi.
		if n, err = s.exchangeAnswer(ctx, plan.Name, self, code, sync, msg, &res); err != nil {
			return failed(err)
		}
		// Narigi baza tiklangan ekan (endi töliq xabar) yoki xabar yölda ekan bizga öz xabarini yetkazdi va bizniki eskirdi: yangisi tuziladi.
		late := n.FullPending && !msg.Full && !n.Restored || res.Skipped && (res.Received < msg.Upto || msg.Full && !res.ReceivedFull)
		if late && tries < exchangeLateRetries && i+1 < exchangeSendLimit {
			tries++
			continue
		}
		// Özgarişlar yetib bormadi: urinişlar tugadi yoki şu baza eski nusxadan tiklangan (avval narigi bazadan töliq xabar oladi). Narigi
		// baza davrni bilmaydigan eski platformada bölsa, buni faqat u olgan raqam biz yuborganimizdan kattaligi bildiradi.
		if late || n.Restored || res.Skipped && res.Received > n.SentUpto {
			queued := len(msg.Objects) > 0 || n.FullPending
			if !queued && (msg.More || n.Restored) { // sahifa töla bölişi yuboradigan narsa borligini bildirmaydi
				if queued, err = s.exchangeQueuedAfter(ctx, plan, code, msg.Upto); err != nil {
					return failed(err)
				}
			}
			if queued {
				send = fmt.Errorf("%s: %w", n.Code, errExchangeUndelivered)
			}
			break
		}
		if !msg.More {
			break
		}
	}
	out["sent"] = sent
	// 2) Oliş: bitta xabar. Davomi bölsa, avval şu olinganini tasdiqlaymiz (1-qadam): aks holda narigi baza öşa sahifani qaytaradi.
	var msg exMessage
	if err := call(http.MethodGet, base+"/export", token, nil, &msg); errors.Is(err, errExchangeBusy) {
		receive = fmt.Errorf("%s: %w", n.Code, err)
	} else if err != nil {
		return fail(fmt.Errorf("%s: olish: %w", n.Code, err))
	} else {
		res, err := s.exchangeApply(ctx, user, plan, code, &msg)
		if err != nil {
			return fail(err)
		}
		received = append(received, res)
	}
	// Şu baza tiklangan ekan: yana bir aylanişda narigi baza buni biladi va töliq xabar beradi, keyingisida öz özgarişlarimiz ketadi.
	wait := n.Restored
	if n, err = s.exchangeNode(ctx, plan.Name, code); err != nil {
		return fail(err)
	}
	if !errors.Is(send, errExchangeBusy) && receive == nil {
		switch {
		case (n.Restored || wait) && round < 2:
			round++
			goto again
		case msg.More && n.ReceivedUpto != told && pages < exchangeSendLimit:
			pages++
			goto again
		}
	}
	out["received"] = received
	s.purgeExchangeChanges(ctx)
	return out, send, receive, nil
}

// exchangeAnswer - narigi bazaning şu sinxronlaş (sync) xabariga javobi: tasdiqlar va davrlar tugunga yoziladi. Hammasi bitta
// tranzaksiyada: orada boşqa server xabar tuzsa SentUpto kötarilar, narigi bazaning raqami kattaligi bilinmay qolardi.
func (s *Server) exchangeAnswer(ctx context.Context, plan string, self exSelf, code, sync string, msg *exMessage, res *exResult) (n *exNode, err error) {
	var was exNode
	err = s.inTx(ctx, func(tx storage.Tx) (err error) {
		n, err = changeNode(ctx, tx, plan, code, func(n *exNode) error {
			was = *n
			if n.Sending == nil || n.Sending.Sync != sync { // javob muddatidan keyin keldi va boşqa server öz xabarini yubordi: natijani uniki hal qiladi
				return fmt.Errorf("%s: şu tugun bilan boşqa server sinxronladi: %w", n.Code, storage.ErrStaleState)
			}
			if err := n.checkPeer(res.exPeer); err != nil {
				return err
			}
			before := n.Sending.Before
			n.Sending, n.SendErrorSync = nil, sync
			switch {
			case n.Log != msg.Log || n.PeerLog != msg.PeerLog: // xabar yölda ekan davr almaşdi: uning raqamlari endi heç narsani bildirmaydi
			case !res.Skipped:
				n.SentUpto = max(n.SentUpto, msg.Upto) // yetib borgani aniq
			case !msg.Full && len(msg.Objects) > 0 && res.Received >= msg.Upto && msg.Upto > before:
				// Narigi baza bu raqamlarni allaqaçon olgan, biz esa ularni hali heç kimga yubormagan edik: şu baza eski nusxadan tiklangan
				// va raqamlar qayta işlatilgan. Tasdiqlansa özgarişlar jurnaldan öçib, heç qaçon yetib bormasdi. Davrni meet almaştiradi.
				n.SentUpto = before
			}
			if old := n.meet(res.exPeer, res.Received, false, self.first(n)); !old && n.knows(res.exPeer) {
				n.ack(res.Received, res.ReceivedFull)
				n.ackMet(res.MetReceived)
			}
			return nil
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	n.logMeet(plan, &was)
	return n, nil
}

// exchangeQueuedAfter - jurnalning seq'dan keyingi qismida tugunga yuboriladigan obyekt bormi. Tugunning öziniki qaytarilmaydi,
// butunlay öçirilgani esa yuborilmaydi (exchangeBuild). Faqat hozirgaça yozilgani qaraladi va exchangeMu (çaqiruvçi uşlab turgan)
// boşatiladi: uzun jurnal boşqa xabarlarni kuttirmaydi.
func (s *Server) exchangeQueuedAfter(ctx context.Context, plan *metadata.ExchangePlanDef, code string, seq int64) (bool, error) {
	s.exchangeMu.Unlock()
	defer s.exchangeMu.Lock()
	cl, err := s.changeLog()
	if err != nil {
		return false, err
	}
	last, err := cl.MaxChangeSeq(ctx)
	if err != nil {
		return false, err
	}
	reg, queued, seen := s.reg(), &queueReader{s: s}, map[string]bool{}
	for seq < last {
		chs, err := cl.ChangesAfter(ctx, seq, exchangeBatchLimit)
		if err != nil || len(chs) == 0 {
			return false, err
		}
		for _, c := range chs {
			key := c.Kind + "/" + c.Object + "/" + c.ObjectID
			if seen[key] || c.Origin == code || !plan.Has(c.Kind, c.Object) {
				continue
			}
			seen[key] = true
			obj, err := s.exchangeCurrent(ctx, reg, c.Kind, c.Object, c.ObjectID, queued)
			if errors.Is(err, errExchangeBusy) {
				return true, nil
			}
			if obj != nil || err != nil {
				return err == nil, err
			}
		}
		seq = chs[len(chs)-1].Seq
	}
	return false, nil
}

func exchangeCall(ctx context.Context, method, u, token string, body []byte, out any) error {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := exchangeHTTP.Do(req)
	if err != nil {
		if ctx.Err() != nil { // foydalanuvçi kutmadi
			return err
		}
		return fmt.Errorf("%w: %w", errExchangeUnreachable, err)
	}
	defer resp.Body.Close()
	lr := io.LimitReader(resp.Body, exchangeBodyLimit)
	if resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(lr, 4096))
		// Oradagi proksi javobi: bazaning özi işlamayapti. Bazaning öz javobida kod bor.
		gateway := resp.StatusCode >= 502 && resp.StatusCode <= 504
		var e struct {
			Error string `json:"error"`
			Code  string `json:"code"`
			Info  struct {
				Document docRefInfo `json:"document"`
			} `json:"info"`
		}
		if json.Unmarshal(raw, &e) == nil && e.Error != "" {
			if e.Code == "exchange_busy" {
				return &exchangeBusyError{e.Info.Document}
			}
			for code, known := range map[string]error{"exchange_no_center": errExchangeNoCenter, "exchange_two_centers": errExchangeTwoCenters,
				"exchange_code": errExchangeCode, "exchange_relink": errExchangeRelink} {
				if e.Code == code {
					return known
				}
			}
			if e.Code == "exchange_version" {
				return fmt.Errorf("%w (%s)", errExchangeVersion, e.Error)
			}
			if e.Code == "stale_state" { // u yerda boşqa server şu payt xabar qabul qildi
				return fmt.Errorf("%s: %w", e.Error, storage.ErrStaleState)
			}
			if gateway && !slices.Contains(errorCodes, e.Code) {
				return fmt.Errorf("%w: HTTP %d: %s", errExchangeUnreachable, resp.StatusCode, e.Error)
			}
			return fmt.Errorf("HTTP %d: %s", resp.StatusCode, e.Error)
		}
		if gateway {
			return fmt.Errorf("%w: HTTP %d", errExchangeUnreachable, resp.StatusCode)
		}
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	dec := json.NewDecoder(lr)
	dec.UseNumber()
	return dec.Decode(out)
}
