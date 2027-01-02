package api

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/internal/vault"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Bazalarni bitta kod bilan ulaş. Serverda administrator kod oladi, ikkinçi kompyuterda u bitta maydonga qöyiladi: tugunlar ikkala
// bazada özi qöşiladi, manzil va parol yozilmaydi.
//
//	POST   /api/v1/exchange/{plan}/invites       {"title", "url"} -> {"code", "expires"}; kod faqat şu javobda
//	DELETE /api/v1/exchange/{plan}/invites/{id}
//	POST   /api/v1/exchange/join                 {"code", "fresh"} - ulanayotgan kompyuterda (administrator)
//	POST   /api/v1/exchange/{plan}/join          {"id", "secret", "key_hash", "schema"} - serverda, kirişsiz: kodning özi ruxsat
//
// Kod bir marta işlaydi va exInviteTTL dan keyin öladi. Keyin tugun ÖZ kaliti bilan kiradi: u faqat şu tugunning xabarini beriş va
// olişga yaraydi (withNodeKey). Serverda kod va kalitning faqat xeşi, ulangan kompyuterda kalit internal/vault bilan şifrlangan.

const (
	exInviteTTL     = 24 * time.Hour
	exInviteMax     = 50 // rejada bir vaqtda oçiq kodlar
	exCodePrefix    = "IRMOQ1-"
	exNodeKeyPrefix = "irmn_"
	exFreshMax      = 2000 // "yangi kompyuter" dagi tayyor yozuvlar çegarasi
)

var (
	errExchangeCode   = errors.New("ulaniş kodi notöğri, işlatilgan yoki muddati ötgan")
	errExchangeRelink = errors.New("ulaniş kaliti yaroqsiz - yangi kod bilan qayta ulang")
	errExchangeLinked = errors.New("bu baza allaqaçon ulangan")
	errExchangeNotNew = errors.New("bu bazada yozuvlar bor, uni yangi kompyuter deb tozalab bölmaydi")
)

// exInvite - serverda kutayotgan kod (exchange/<reja>/invite/<id>).
type exInvite struct {
	ID      string    `json:"id"`
	Hash    string    `json:"hash"`
	Code    string    `json:"code"` // ulanadigan tugunning kodi
	Title   string    `json:"title"`
	Expires time.Time `json:"expires"`
	// KeyHash - kod işlatilgan: şu kalit bilan qayta kelgan sörov (javob yölda yöqolgan) yana "ha" oladi, boşqasi yöq.
	KeyHash string `json:"key_hash,omitempty"`
}

// exCode - ulaniş kodining içi.
type exCode struct {
	URL    string `json:"u"`
	Plan   string `json:"p"`
	ID     string `json:"i"`
	Secret string `json:"s"`
}

func (c exCode) String() string {
	b, _ := json.Marshal(c)
	return exCodePrefix + base64.RawURLEncoding.EncodeToString(b)
}

func parseExCode(s string) (c exCode, err error) {
	s = strings.Join(strings.Fields(s), "") // xabardan nusxa olinganda qator bölinişi mumkin
	rest, ok := strings.CutPrefix(s, exCodePrefix)
	b, derr := base64.RawURLEncoding.DecodeString(rest)
	if !ok || derr != nil || json.Unmarshal(b, &c) != nil || c.ID == "" || c.Secret == "" || c.Plan == "" || checkNodeURL(c.URL) != nil {
		return c, errExchangeCode
	}
	return c, nil
}

func checkNodeURL(s string) error {
	if u, err := url.Parse(s); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("url http:// yoki https:// bilan boshlanadigan to'liq manzil bo'lishi kerak")
	}
	return nil
}

func randomText(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func invitePrefix(plan string) string { return exchangeKeyPrefix + plan + "/invite/" }

func sameHash(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

// exchangeInvites - rejaning kodlari, muddati ötganlari ham.
func (s *Server) exchangeInvites(ctx context.Context, plan string) ([]exInvite, error) {
	sl, ok := s.Store.(storage.SettingsLister)
	if !ok {
		return nil, nil
	}
	all, err := sl.AllSettings(ctx)
	if err != nil {
		return nil, err
	}
	out := []exInvite{}
	for _, k := range sortedKeys(all) {
		var in exInvite
		if strings.HasPrefix(k, invitePrefix(plan)) && all[k] != "" && json.Unmarshal([]byte(all[k]), &in) == nil {
			out = append(out, in)
		}
	}
	return out, nil
}

// openInvites - sahifada körinadiganlari: hali işlatilmagan va muddati ötmagan. Sir ham, xeş ham yöq.
func (s *Server) openInvites(ctx context.Context, plan string) ([]map[string]any, error) {
	list, err := s.exchangeInvites(ctx, plan)
	out := []map[string]any{}
	for _, in := range list {
		if in.KeyHash == "" && s.now().Before(in.Expires) {
			out = append(out, map[string]any{"id": in.ID, "code": in.Code, "title": in.Title, "expires": in.Expires})
		}
	}
	return out, err
}

func (s *Server) handleExchangeInvite(w http.ResponseWriter, r *http.Request) {
	plan, err := s.exchangePlan(r.PathValue("plan"))
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		Title string `json:"title"`
		URL   string `json:"url"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	body.Title, body.URL = strings.TrimSpace(body.Title), strings.TrimRight(strings.TrimSpace(body.URL), "/")
	if body.Title == "" || len(body.Title) > 200 || len(body.URL) > 500 {
		writeError(w, errors.New("title (1-200 belgi) va url kerak"))
		return
	}
	if err := checkNodeURL(body.URL); err != nil {
		writeError(w, err)
		return
	}
	defer s.lockExchangeConfig()()
	ctx := r.Context()
	list, err := s.exchangeInvites(ctx, plan.Name)
	if err != nil {
		writeError(w, err)
		return
	}
	open := 0
	for _, in := range list {
		if s.now().Before(in.Expires) {
			open++
		}
	}
	if open >= exInviteMax {
		writeError(w, fmt.Errorf("oçiq kodlar köpi bilan %d ta: keraksizlarini bekor qiling", exInviteMax))
		return
	}
	secret, err := randomText(20)
	if err != nil {
		writeError(w, err)
		return
	}
	id, err := randomText(8)
	if err != nil {
		writeError(w, err)
		return
	}
	raw := uuid.New()
	in := exInvite{ID: id, Hash: tokenHash(secret), Title: body.Title, Expires: s.now().Add(exInviteTTL).UTC(),
		Code: "N" + base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw[:5])}
	err = s.inTx(ctx, func(tx storage.Tx) error {
		ts, err := lockNodes(ctx, tx)
		if err != nil {
			return err
		}
		if err := s.beCenter(ctx, tx, ts, plan.Name); err != nil {
			return err
		}
		for _, old := range list { // muddati ötganlari yiğilib qolmaydi
			if !s.now().Before(old.Expires) {
				if err := ts.SetSetting(ctx, invitePrefix(plan.Name)+old.ID, ""); err != nil {
					return err
				}
			}
		}
		return writeSetting(ctx, ts, invitePrefix(plan.Name)+id, in)
	})
	if err != nil {
		writeError(w, err)
		return
	}
	cfg, err := loadAuthConfig(s.authFile())
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "title": in.Title, "expires": in.Expires, "code": exCode{body.URL, plan.Name, id, secret}.String(),
		"open": err == nil && !cfg.enabled()}) // foydalanuvçisi yöq baza tarmoqdan oçilmaydi (lan.go): kod işlamaydi
}

// beCenter - kod beradigan baza markaz böladi: unga bir neçta kompyuter ulanadi, tahrir uçraşsa uniki qoladi.
func (s *Server) beCenter(ctx context.Context, tx storage.Tx, ts storage.SettingsStore, plan string) error {
	var self exSelf
	if raw, _, err := ts.Setting(ctx, selfKey(plan)); err != nil {
		return err
	} else if raw != "" {
		if err := json.Unmarshal([]byte(raw), &self); err != nil {
			return err
		}
	}
	nodes, err := nodesIn(ctx, tx)
	if err != nil {
		return err
	}
	for _, n := range nodes[plan] {
		if n.Center {
			return errExchangeTwoCenters
		}
	}
	if self.Code != "" && self.Center {
		return nil
	}
	if self.Code == "" {
		self.Code = "SERVER"
	}
	self.Center = true
	return writeSetting(ctx, ts, selfKey(plan), self)
}

func (s *Server) handleExchangeInviteDelete(w http.ResponseWriter, r *http.Request) {
	plan, err := s.exchangePlan(r.PathValue("plan"))
	if err != nil {
		writeError(w, err)
		return
	}
	defer s.lockExchangeConfig()()
	err = s.inTx(r.Context(), func(tx storage.Tx) error {
		ts, err := lockNodes(r.Context(), tx)
		if err != nil {
			return err
		}
		return ts.SetSetting(r.Context(), invitePrefix(plan.Name)+r.PathValue("invite"), "")
	})
	if err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleExchangeAccept - ulanayotgan kompyuterning sörovi. Kirişsiz oçiq: sababi ham, kod bor-yöqligi ham aytilmaydi (bitta xato).
func (s *Server) handleExchangeAccept(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	if wait, blocked := s.login.blocked("join:"+ip, s.loginNow()); blocked {
		rateLimited(w, wait)
		return
	}
	var body struct {
		ID      string `json:"id"`
		Secret  string `json:"secret"`
		KeyHash string `json:"key_hash"`
		Schema  string `json:"schema"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, loginBodyLimit)).Decode(&body); err != nil {
		badRequest(w, "noto'g'ri so'rov tanasi")
		return
	}
	slot, wait := s.login.begin(r.Context(), "join:"+ip, "", s.loginNow)
	if slot == nil {
		rateLimited(w, wait)
		return
	}
	defer slot.release()
	fail := func(err error) {
		if errors.Is(err, errExchangeCode) {
			slot.fail(s.loginNow())
		}
		writeError(w, err)
	}
	plan, err := s.exchangePlan(r.PathValue("plan"))
	if err != nil || !exchangeIDRe.MatchString(body.ID) || len(body.KeyHash) != 64 {
		fail(errExchangeCode)
		return
	}
	defer s.lockExchangeConfig()()
	ctx := storage.WithAuditUser(r.Context(), "exchange")
	var out map[string]any
	err = s.inTx(ctx, func(tx storage.Tx) error {
		ts, err := lockNodes(ctx, tx)
		if err != nil {
			return err
		}
		raw, _, err := ts.Setting(ctx, invitePrefix(plan.Name)+body.ID)
		if err != nil {
			return err
		}
		var in exInvite
		if raw == "" || json.Unmarshal([]byte(raw), &in) != nil || !sameHash(in.Hash, tokenHash(body.Secret)) || !s.now().Before(in.Expires) {
			return errExchangeCode
		}
		if in.KeyHash != "" && !sameHash(in.KeyHash, body.KeyHash) {
			return errExchangeCode
		}
		if v := s.reg().Version; body.Schema != v { // kod sarflanmaydi: dastur yangilangaç şu kodning özi işlaydi
			return fmt.Errorf("%w (%s, %s)", errExchangeVersion, body.Schema, v)
		}
		if in.KeyHash == "" {
			if err := s.beCenter(ctx, tx, ts, plan.Name); err != nil {
				return err
			}
			n, err := s.newNode(ctx, in.Code)
			if err != nil {
				return err
			}
			n.Title, n.KeyHash = in.Title, body.KeyHash
			if n.Prefix, err = nextNodePrefix(ctx, ts); err != nil {
				return err
			}
			if err := writeSetting(ctx, ts, nodeKey(plan.Name, in.Code), n); err != nil {
				return err
			}
			in.KeyHash = body.KeyHash
			if err := writeSetting(ctx, ts, invitePrefix(plan.Name)+body.ID, in); err != nil {
				return err
			}
		}
		var self exSelf
		if raw, _, err = ts.Setting(ctx, selfKey(plan.Name)); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(raw), &self); err != nil {
			return err
		}
		var n exNode
		if raw, _, err = ts.Setting(ctx, nodeKey(plan.Name, in.Code)); err != nil {
			return err
		} else if raw == "" { // kod işlatilgan, tugun esa keyin öçirilgan
			return errExchangeCode
		}
		if err := json.Unmarshal([]byte(raw), &n); err != nil {
			return err
		}
		consts, err := s.planConstants(ctx, tx, plan)
		out = map[string]any{"code": in.Code, "title": in.Title, "server": self.Code, "server_title": self.Title, "prefix": n.Prefix, "constants": consts}
		return err
	})
	if err != nil {
		fail(err)
		return
	}
	slot.success()
	writeJSON(w, http.StatusOK, out)
}

// autoPrefixRe - nextNodePrefix bergan prefiks: qayta ulanganda yangisiga almaşadi, odam qöygani qoladi.
var autoPrefixRe = regexp.MustCompile(`^K[1-9][0-9]?$`)

const nodePrefixLast = exchangeKeyPrefix + "prefix_last" // oxirgi berilgan tartib raqami

// nextNodePrefix - ulanayotgan kompyuterning raqam prefiksi: K1, K2, ... Tugun öçirilsa ham qayta işlatilmaydi: u yozgan hujjatlar
// qoladi. 99 tadan keyin böş: raqam töqnaşsa placeNumbers hal qiladi.
func nextNodePrefix(ctx context.Context, ts storage.SettingsStore) (string, error) {
	own, _, err := ts.Setting(ctx, basePrefixKeyName)
	if err != nil {
		return "", err
	}
	raw, _, err := ts.Setting(ctx, nodePrefixLast)
	if err != nil {
		return "", err
	}
	last, _ := strconv.Atoi(raw)
	p := ""
	for last < 99 && (p == "" || p == own) {
		last++
		p = "K" + strconv.Itoa(last)
	}
	if p == own {
		p = ""
	}
	return p, ts.SetSetting(ctx, nodePrefixLast, strconv.Itoa(last))
}

// newNode - yangi tugun: birinçi yuboriş töliq, jurnaldagi eski yozuvlar unga kerak emas.
func (s *Server) newNode(ctx context.Context, code string) (*exNode, error) {
	n := &exNode{Code: code, FullPending: true}
	cl, err := s.changeLog()
	if err != nil {
		return nil, err
	}
	n.AckedUpto, err = cl.MaxChangeSeq(ctx)
	n.AckedStart = true
	return n, err
}

// withNodeKey - xabar beriş va oliş: tugunning öz kaliti bilan yoki odatdagi kiriş bilan (fayl orqali, eski usulda ulangan tugun).
func (s *Server) withNodeKey(next http.HandlerFunc) http.HandlerFunc {
	usual := s.withAuth(next)
	return func(w http.ResponseWriter, r *http.Request) {
		key := extractToken(r)
		if !strings.HasPrefix(key, exNodeKeyPrefix) {
			usual(w, r)
			return
		}
		plan, err := s.exchangePlan(r.PathValue("plan"))
		var n *exNode
		if err == nil {
			n, err = s.exchangeNode(r.Context(), plan.Name, r.PathValue("code"))
		}
		if err != nil && !errors.Is(err, storage.ErrNotFound) {
			writeError(w, err)
			return
		}
		if err != nil || n.KeyHash == "" || !sameHash(n.KeyHash, tokenHash(key)) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": errExchangeRelink.Error(), "code": "exchange_relink"})
			return
		}
		w, r = withUserMessages(w, s.withLang(r))
		r = r.WithContext(storage.WithAuditUser(r.Context(), "exchange:"+n.Code))
		s.setViewer(r)
		next(w, r)
	}
}

// nodeSecret - kalitning vault dagi nomi: şifr şu tugunga boğlangan.
func nodeSecret(plan, code string) string { return nodeKey(plan, code) + ".key" }

// nodeToken - ulangan tugunning kaliti.
func (s *Server) nodeToken(plan string, n *exNode) (string, error) {
	v, err := s.phoneVault(vault.Open)
	if err != nil {
		return "", fmt.Errorf("%w: %w", errExchangeRelink, err)
	}
	key, err := v.Unseal(nodeSecret(plan, n.Code), n.Key)
	if err != nil { // baza boşqa kompyuterga köçgan
		return "", fmt.Errorf("%w: %w", errExchangeRelink, err)
	}
	return key, nil
}

func (s *Server) handleExchangeJoin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Code  string `json:"code"`
		Fresh bool   `json:"fresh"` // bu kompyuter yangi: hammasi serverdan olinadi
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	c, err := parseExCode(body.Code)
	if err != nil {
		writeError(w, err)
		return
	}
	plan, err := s.exchangePlan(c.Plan)
	if err != nil { // boşqa dasturning kodi
		writeError(w, errExchangeCode)
		return
	}
	code, cleared, err := s.exchangeJoin(r.Context(), plan, c, body.Fresh)
	if err != nil {
		writeError(w, err)
		return
	}
	// Birinçi almaşuv darhol. Yiqilsa ham baza ulangan: jadval böyiça qayta uriniladi, sababi tugunda körinadi.
	res := s.syncNode(s.withBasePrefix(r.Context()), principalName(r), plan, code) // prefiks hozirgina berildi
	out := map[string]any{"plan": plan.Name, "node": code, "cleared": cleared, "synced": res.err == nil && res.send == nil && res.receive == nil}
	if err := errors.Join(res.err, res.send, res.receive); err != nil {
		out["sync_error"] = s.errorCause(r.Context(), principalOf(r), err)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) exchangeJoin(ctx context.Context, plan *metadata.ExchangePlanDef, c exCode, fresh bool) (code string, cleared int, err error) {
	defer s.lockExchangeConfig()()
	nodes, err := s.exchangeNodes(ctx)
	if err != nil {
		return "", 0, err
	}
	if len(nodes[plan.Name]) > 0 {
		return "", 0, errExchangeLinked
	}
	invites, err := s.exchangeInvites(ctx, plan.Name)
	if err != nil {
		return "", 0, err
	}
	for _, in := range invites {
		if in.ID == c.ID { // öz kodi: sörov şu qulfning özini kutib qolardi
			return "", 0, errExchangeCode
		}
	}
	starter := &starterSet{}
	if fresh {
		if starter, err = s.starterRecords(ctx, plan); err != nil {
			return "", 0, err
		}
	}
	// Kalit sörovdan OLDIN şifrlanadi: saqlab bölmasa kod bekorga sarflanmaydi.
	secret, err := randomText(32)
	if err != nil {
		return "", 0, err
	}
	key := exNodeKeyPrefix + secret
	v, err := s.phoneVault(vault.Renew)
	if err != nil {
		return "", 0, err
	}
	req, _ := json.Marshal(map[string]string{"id": c.ID, "secret": c.Secret, "key_hash": tokenHash(key), "schema": s.reg().Version})
	var got struct {
		Code        string            `json:"code"`
		Title       string            `json:"title"`
		Server      string            `json:"server"`
		ServerTitle string            `json:"server_title"`
		Prefix      string            `json:"prefix"`
		Constants   map[string]string `json:"constants"`
	}
	to := c.URL + "/api/v1/exchange/" + url.PathEscape(plan.Name) + "/join"
	for try := 0; ; try++ { // javob yölda yöqolgan bölsa server şu kalitga yana "ha" deydi
		if err = exchangeCall(ctx, http.MethodPost, to, "", req, &got); !errors.Is(err, errExchangeUnreachable) || try > 0 {
			break
		}
	}
	if err != nil {
		return "", 0, err
	}
	if !exchangeCodeRe.MatchString(got.Code) || !exchangeCodeRe.MatchString(got.Server) {
		return "", 0, errExchangeCode
	}
	if len(starter.recs) > 0 {
		if err := s.clearStarter(ctx, starter); err != nil {
			return "", 0, err
		}
	}
	n, err := s.newNode(ctx, got.Server)
	if err != nil {
		return "", 0, err
	}
	now := s.now().UTC()
	n.Title, n.URL, n.Center, n.CenterAt = got.ServerTitle, c.URL, true, now
	n.Key = v.Seal(nodeSecret(plan.Name, n.Code), key)
	n.Auto, n.AutoSet = &exAuto{Every: 15, OnStart: true}, &now
	for name := range starter.consts {
		if id := got.Constants[name]; storage.IsUUID(id) {
			if n.Constants == nil {
				n.Constants = map[string]string{}
			}
			n.Constants[name] = id
		}
	}
	prefix := ""
	err = s.inTx(ctx, func(tx storage.Tx) error {
		ts, err := lockNodes(ctx, tx)
		if err != nil {
			return err
		}
		if prefix, _, err = ts.Setting(ctx, basePrefixKeyName); err != nil {
			return err
		}
		if metadata.ValidBasePrefix(got.Prefix) && (prefix == "" || autoPrefixRe.MatchString(prefix)) {
			prefix = got.Prefix
			if err := ts.SetSetting(ctx, basePrefixKeyName, prefix); err != nil {
				return err
			}
		}
		for _, x := range starter.recs {
			if err := ts.SetSetting(ctx, storage.StarterKey(x.it.Name, x.it.ID), ""); err != nil {
				return err
			}
		}
		if err := writeSetting(ctx, ts, selfKey(plan.Name), exSelf{Code: got.Code, Title: got.Title}); err != nil {
			return err
		}
		return writeSetting(ctx, ts, nodeKey(plan.Name, n.Code), n)
	})
	if err == nil {
		s.basePfx.set(prefix)
	}
	return n.Code, len(starter.recs), err
}

// starterSet - starterRecords topgani: yozuvlar va ularga havola qilgan konstantalar (Savdo'da asosiy taşkilot).
type starterSet struct {
	recs   []*trashNode
	consts map[string]string // konstanta -> yozuv
}

// starterRecords - yangi dastur özi bilan olib kelgan yozuvlar (migratsiyadagi gruppalar kabi). Serverda ham xuddi şular bor, lekin boşqa
// id bilan: qoldirilsa har biri ikki marta körinadi. Faqat migratsiya belgilagan (storage.StarterKey) va keyin özgarmagan yozuv shunday
// hisoblanadi: tarixda hodisa yöqligi yetarli emas, Excel yoki işlov kiritgan yozuvda ham u yöq. Boşqa bitta narsa ham bölsa -
// errExchangeNotNew, heç narsa öçmaydi.
func (s *Server) starterRecords(ctx context.Context, plan *metadata.ExchangePlanDef) (*starterSet, error) {
	reg := s.reg()
	sl, ok := s.Store.(storage.SettingsLister)
	events, hasEvents := s.Store.(storage.EventLog)
	if !ok || !hasEvents {
		return nil, errExchangeNotNew
	}
	marks, err := sl.AllSettings(ctx)
	if err != nil {
		return nil, err
	}
	var out []*trashNode
	for _, it := range plan.Content {
		table := postgres.CatalogTable(it.Object)
		if it.Kind == "document" {
			table = postgres.DocumentTable(it.Object)
		}
		recs, err := s.Store.Find(ctx, storage.Query{Table: table, Limit: exFreshMax + 1})
		if err != nil {
			return nil, err
		}
		if it.Kind == "document" && len(recs) > 0 || len(out)+len(recs) > exFreshMax {
			return nil, errExchangeNotNew
		}
		for _, rec := range recs {
			if marks[storage.StarterKey(it.Object, rec.ID)] == "" || recordVersion(rec) != 1 {
				return nil, errExchangeNotNew
			}
			ev, err := events.ListEvents(ctx, "catalog", it.Object, rec.ID, 1)
			if err != nil {
				return nil, err
			}
			if len(ev) > 0 { // fayl ilova qilingan: yozuvning özi özgarmagan
				return nil, errExchangeNotNew
			}
			node := &trashNode{it: trashItem{Kind: "catalog", Name: reg.Catalogs[it.Object].Name, ID: rec.ID}, rec: rec}
			s.trashFill(&node.it, rec)
			out = append(out, node)
		}
	}
	picked := map[string]*trashNode{}
	for _, n := range out {
		picked[n.it.key()] = n
	}
	consts := map[string]string{}
	for _, n := range out {
		if err := s.trashScan(ctx, n, picked); err != nil {
			return nil, err
		}
		for _, ref := range n.refs {
			name, ok := strings.CutPrefix(ref.Object, "Constant.")
			if !ok { // rejaga kirmagan obyekt unga havola qiladi
				return nil, errExchangeNotNew
			}
			consts[name] = n.it.ID
		}
	}
	return &starterSet{recs: out, consts: consts}, nil
}

// clearStarter - starterRecords topganlarini öçiradi: avval belgi, keyin savatdagi kabi bitta tranzaksiyada. Ularga havola qilgan
// konstantalar belgi bilan birga böşaydi.
func (s *Server) clearStarter(ctx context.Context, set *starterSet) error {
	mark := func(to bool) error {
		return s.inTx(ctx, func(tx storage.Tx) error {
			if len(set.consts) > 0 {
				put := make(map[string]any, len(set.consts))
				for name, id := range set.consts {
					put[name] = id
					if to {
						put[name] = nil
					}
				}
				if err := putConstants(ctx, tx, put); err != nil {
					return err
				}
			}
			for _, n := range set.recs {
				if n.rec.Fields["deleted"] == to {
					continue
				}
				v := recordVersion(n.rec)
				if err := tx.Update(ctx, postgres.CatalogTable(n.it.Name), n.it.ID, map[string]any{"deleted": to}, v); err != nil {
					return err
				}
				n.rec.Fields["deleted"], n.rec.Fields["version"] = to, v+1
			}
			return nil
		})
	}
	if err := mark(true); err != nil {
		return err
	}
	if err := s.trashDeleteGroup(ctx, set.recs); err != nil {
		return errors.Join(err, mark(false))
	}
	return nil
}

// planConstants - serverning rejadagi maʼlumotnomalarga havola konstantalari: yangi kompyuter boşlanğiç yozuvini öçirgaç, konstantasi
// şularga ötadi.
func (s *Server) planConstants(ctx context.Context, tx storage.Tx, plan *metadata.ExchangePlanDef) (map[string]string, error) {
	row, err := constantsRow(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, c := range s.reg().Constants {
		cat, ok := c.Field.RefCatalog()
		id, set := row.Field(c.Field.Name).(string)
		if ok && set && slices.ContainsFunc(plan.Content, func(it metadata.ExchangeItem) bool { return it.Kind == "catalog" && it.Object == cat.Name }) {
			out[c.Field.Name] = id
		}
	}
	return out, nil
}

// placeConstants - ulanganda böşatilgan konstantalar serverdagi yozuvga ötadi: yozuv kelgan va bu orada odam boşqasini tanlamagan bölsa.
func (s *Server) placeConstants(ctx context.Context, plan, code string) error {
	return s.inTx(ctx, func(tx storage.Tx) error {
		rd, err := storage.ReaderOf(tx)
		if err != nil {
			return err
		}
		put := map[string]any{}
		_, err = changeNode(ctx, tx, plan, code, func(n *exNode) error {
			row, err := constantsRow(ctx, tx)
			if err != nil {
				return err
			}
			for _, c := range s.reg().Constants {
				id, wait := n.Constants[c.Field.Name]
				cat, ok := c.Field.RefCatalog()
				if !wait || !ok {
					continue
				}
				if row.Field(c.Field.Name) == nil {
					recs, err := rd.Find(ctx, storage.Query{Table: postgres.CatalogTable(cat.Name), Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: id}}})
					if err != nil {
						return err
					}
					if len(recs) == 0 {
						continue
					}
					put[c.Field.Name] = id
				}
				delete(n.Constants, c.Field.Name)
			}
			return nil
		})
		if err != nil || len(put) == 0 {
			return err
		}
		return putConstants(ctx, tx, put)
	})
}

// constantsRow - konstantalar qatori; hali saqlanmagan bölsa böş.
func constantsRow(ctx context.Context, tx storage.Tx) (storage.Record, error) {
	rd, err := storage.ReaderOf(tx)
	if err != nil {
		return storage.Record{}, err
	}
	recs, err := rd.Find(ctx, storage.Query{Table: metadata.ConstantsTable, Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: metadata.ConstantsRowID}}})
	if err != nil || len(recs) == 0 {
		return storage.Record{}, err
	}
	return recs[0], nil
}

// putConstants - konstantalarni tranzaksiya içida özgartiradi.
func putConstants(ctx context.Context, tx storage.Tx, values map[string]any) error {
	row, err := constantsRow(ctx, tx)
	if err != nil {
		return err
	}
	return tx.Update(ctx, metadata.ConstantsTable, metadata.ConstantsRowID, values, recordVersion(row))
}
