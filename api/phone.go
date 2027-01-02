package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/internal/sip"
	"github.com/Debetuz/irmoqdev/internal/vault"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Telefon roboti (O148, AGENTS 89): `phone_lines:` eʼlon qilingan va administrator yoqqan bölsa, dastur SIP operatorga mijoz
// bölib ulanadi va kiruvçi qönğiroqqa ovozli SI javob beradi.
//
//	phone.go        sozlama, çeklovlar, liniya sikli va ijarasi
//	phone_talk.go   bitta suhbat: ovoz, SI, rozilik tartibi, jurnal
//	phone_tools.go  asboblar: rol huquqi, qisqa raqamlar, yoziş çeklovi
//
// Liniya eʼlon qilinmagan yoki öçiq bölsa: port, jadval va goroutine yöq. Dastur özi qönğiroq QILMAYDI - bunday kod yöq.

const (
	settingPhonePrefix = "phone_line."
	phoneLeaseTTL      = 60 * time.Second
	phoneBaseWait      = phoneLeaseTTL / 6 // liniya sikli bazaning bitta javobini şunça kutadi
	phoneMaxPanics     = 3
)

// phoneConfig - administrator sozlamasi. Password va Key bazada şifrlangan (internal/vault).
type phoneConfig struct {
	Enabled  bool                 `json:"enabled"`
	Host     string               `json:"host,omitempty"`
	User     string               `json:"user,omitempty"`
	Password string               `json:"password,omitempty"`
	Own      []string             `json:"own,omitempty"` // özimizning boşqa raqamlarimiz
	Key      string               `json:"key,omitempty"`
	Model    string               `json:"model,omitempty"`
	Voice    string               `json:"voice,omitempty"`
	Place    string               `json:"place,omitempty"` // liniya yoqilgan baza (storage.CallStore.BasePlace)
	Limits   phoneLimits          `json:"limits"`
	Prices   metadata.PhonePrices `json:"prices"` // böş maydon - sxemadagi narx
	NotifyTo string               `json:"notify_to,omitempty"`
}

// phoneLimits - 0 (böş) bölsa odatdagi qiymat (withDefaults).
type phoneLimits struct {
	CallMinutes   int    `json:"call_minutes"`   // bitta suhbat
	DayMinutes    int    `json:"day_minutes"`    // hammasi, oxirgi 24 soatda
	NumberMinutes int    `json:"number_minutes"` // bitta raqam, 24 soatda
	NumberCalls   int    `json:"number_calls"`
	HiddenMinutes int    `json:"hidden_minutes"` // yaşirin raqamlar jami
	DayCost       string `json:"day_cost"`       // $; böş - çeklovsiz
	KeepDays      int    `json:"keep_days"`      // suhbat matni saqlanadigan muddat
}

func (l phoneLimits) withDefaults() phoneLimits {
	def := func(v *int, d int) {
		if *v <= 0 {
			*v = d
		}
	}
	def(&l.CallMinutes, 10)
	def(&l.DayMinutes, 60)
	def(&l.NumberMinutes, 15)
	def(&l.NumberCalls, 5)
	def(&l.HiddenMinutes, 20)
	def(&l.KeepDays, 90)
	return l
}

// phoneTimes - suhbat vaqtlari; testlar qisqartiradi.
type phoneTimes struct {
	silence, silenceEnd     time.Duration // mijoz jim: eslatma, keyin tugaş
	tool, toolWait          time.Duration // asbob çegarasi; SI ga "keyin" deyiladigan payt
	answer                  time.Duration // needs_offer mijoz matnini kutadi
	write                   time.Duration // buyurtmani yoziş çegarasi: baza qulfi bundan uzoq kutilmaydi
	lastCall                time.Duration // tugaşdan oldin ogohlantiriş
	bye                     time.Duration // xayrlaşuv gapi kelmasa
	save, renew, retry, min time.Duration
	idle                    time.Duration // yoqilmagan liniya sozlamasi şunçada bir öqiladi (boşqa serverda yoqilgan bölişi mumkin)
}

var phoneDefaultTimes = phoneTimes{silence: 20 * time.Second, silenceEnd: 15 * time.Second, tool: 5 * time.Second, toolWait: 7 * time.Second, answer: 2 * time.Second, write: 15 * time.Second,
	lastCall: time.Minute, bye: 4 * time.Second, save: time.Minute, renew: 20 * time.Second, retry: 20 * time.Second, min: 30 * time.Second, idle: time.Minute}

type phoneState struct {
	holder  string // ijara egasi: dasturning şu nusxasi
	times   phoneTimes
	liveURL string // SI manzili; böş - odatdagi (testlar soxta server beradi)
	listen  string // SIP porti; böş - istalgan

	mu    sync.Mutex
	root  context.Context
	lines map[string]*phoneLine
	gone  map[string]*phoneLine // sxemadan olib taşlangan, hali yopilib bölmagan bölişi mumkin

	putMu sync.Mutex // sozlama saqlaş
	mics  sync.Map   // mikrofon sinovi ketayotgan liniyalar

	vaultMu sync.Mutex
	vault   *vault.Vault
}

func (s *Server) phone() *phoneState {
	s.phoneInit.Do(func() {
		s.phoneSt = &phoneState{holder: uuid.NewString(), times: phoneDefaultTimes, liveURL: s.PhoneAI, lines: map[string]*phoneLine{}, gone: map[string]*phoneLine{}}
	})
	return s.phoneSt
}

// Liniya holatlari (sip.State kodlariga qöşimça).
const (
	phoneOff        = "off"
	phoneNoLogin    = "no_login"    // operator yoki SI maʼlumoti kiritilmagan
	phoneOtherKey   = "other_key"   // sirlar boşqa kompyuterda yoki boşqa Windows hisobida şifrlangan
	phoneKeyFile    = "key_file"    // şifr kalitining özi oçilmadi (vault.ErrUnreadable, fayl yopiq)
	phoneOtherPlace = "other_place" // baza nusxasi: liniya asosiy bazada yoqilgan
	phoneLeased     = "leased"      // liniyani dasturning boşqa nusxasi yurityapti
	phoneBaseError  = "base_error"
	phoneBroken     = "broken" // ketma-ket xatodan keyin töxtatilgan
)

// phoneLine - bitta liniyaning sikli.
type phoneLine struct {
	def    string
	cancel context.CancelFunc
	done   chan struct{}
	calls  atomic.Int32 // ketayotgan haqiqiy suhbatlar
	turn   sync.Mutex   // qönğiroq: oldingisining vaqti va sarfi jurnalga tuşgunça keyingisi çeklovni hisoblamaydi

	purged time.Time // faqat sikl goroutine'ida

	mu     sync.Mutex
	till   time.Time // ijara muddati
	code   string
	trunk  *sip.Trunk
	panics int // ketma-ket
	told   map[string]time.Time
}

func (l *phoneLine) set(code string, t *sip.Trunk) {
	l.mu.Lock()
	l.code, l.trunk = code, t
	l.mu.Unlock()
}

// state - sozlama oynasi uçun holat.
func (l *phoneLine) state() (code string, status int, refused string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.trunk != nil {
		st := l.trunk.State()
		return st.Code, st.Status, st.Refused
	}
	return l.code, 0, ""
}

// holds - ijara hali bizda: baza javob bermay qolsa, muddati ötgaç yangi qönğiroq olinmaydi (uni boşqa server olgan bölişi mumkin).
func (l *phoneLine) holds() bool { return l.left() > 0 }

// left - ijaradan qolgan vaqt.
func (l *phoneLine) left() time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	return time.Until(l.till)
}

// connected - liniya operator bilan işlayapti (ulanmoqda yoki ulangan).
func (l *phoneLine) connected() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.trunk != nil
}

// ---- sozlama ----

func (s *Server) phoneConfig(ctx context.Context, line string) (phoneConfig, error) {
	var cfg phoneConfig
	ss, ok := s.Store.(storage.SettingsStore)
	if !ok {
		return cfg, nil
	}
	raw, found, err := ss.Setting(ctx, settingPhonePrefix+strings.ToLower(line))
	if err != nil || !found || raw == "" {
		return cfg, err
	}
	return cfg, json.Unmarshal([]byte(raw), &cfg)
}

func (s *Server) phoneSaveConfig(ctx context.Context, line string, cfg phoneConfig) error {
	ss, ok := s.Store.(storage.SettingsStore)
	if !ok {
		return errors.New("baza sozlamalarni saqlamaydi")
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	return ss.SetSetting(ctx, settingPhonePrefix+strings.ToLower(line), string(raw))
}

// phoneVault - sirlar kaliti; fayl birinçi kerak bölganda tuziladi. open - vault.Open yoki yangi sir saqlanayotganda vault.Renew.
func (s *Server) phoneVault(open func(file string) (*vault.Vault, error)) (*vault.Vault, error) {
	st := s.phone()
	st.vaultMu.Lock()
	defer st.vaultMu.Unlock()
	if st.vault == nil {
		v, err := open(s.SecretFile)
		if err != nil {
			return nil, err
		}
		st.vault = v
	}
	return st.vault, nil
}

// phoneSecret - sozlamadagi sirning nomi: şifr şunga bog'langan, boşqa maydonga köçirib bölmaydi.
func phoneSecret(line, field string) string {
	return settingPhonePrefix + strings.ToLower(line) + "." + field
}

func (s *Server) phoneUnseal(line string, cfg phoneConfig) (password, key string, err error) {
	if key, err = s.phoneKey(line, cfg); err != nil {
		return "", "", err
	}
	v, err := s.phoneVault(vault.Open)
	if err != nil {
		return "", "", err
	}
	password, err = v.Unseal(phoneSecret(line, "password"), cfg.Password)
	return password, key, err
}

// phoneKey - SI kaliti: suhbat va sinovga operator paroli kerak emas (baza köçganda avval kalitning özi kiritilişi mumkin).
func (s *Server) phoneKey(line string, cfg phoneConfig) (string, error) {
	v, err := s.phoneVault(vault.Open)
	if err != nil {
		return "", err
	}
	return v.Unseal(phoneSecret(line, "key"), cfg.Key)
}

// phoneLost - sirlar nega oçilmagani: liniya holati va interfeys matni (phone.st_<kod>).
func phoneLost(err error) string {
	if errors.Is(err, vault.ErrOtherKey) || errors.Is(err, vault.ErrBroken) {
		return phoneOtherKey
	}
	return phoneKeyFile
}

func (c phoneConfig) notifyTo() string {
	if c.NotifyTo != "" {
		return c.NotifyTo
	}
	return "role:" + metadata.AdminRole
}

// prices - sozlamadagi narx, bölmasa sxemadagi.
func (c phoneConfig) prices(l *metadata.PhoneLineDef) metadata.PhonePrices {
	p := c.Prices
	for _, x := range [][2]*string{{&p.AudioIn, &l.Prices.AudioIn}, {&p.TextIn, &l.Prices.TextIn}, {&p.AudioOut, &l.Prices.AudioOut}, {&p.TextOut, &l.Prices.TextOut}} {
		if *x[0] == "" {
			*x[0] = *x[1]
		}
	}
	return p
}

// phoneCost - sarf, $ (decimal matn); hamma narx böş bölsa "" - nomaʼlum.
func phoneCost(p metadata.PhonePrices, c *storage.PhoneCallRecord) string {
	sum, known := decimal.Zero, false
	for _, x := range []struct {
		price string
		n     int64
	}{{p.AudioIn, c.AudioIn}, {p.TextIn, c.TextIn}, {p.AudioOut, c.AudioOut}, {p.TextOut, c.TextOut}} {
		if d, err := decimal.NewFromString(x.price); err == nil {
			known = true
			sum = sum.Add(d.Mul(decimal.NewFromInt(x.n)).Shift(-6))
		}
	}
	if !known {
		return ""
	}
	return sum.Round(6).String()
}

// Qönğiroq olinmagan (yoki uzilgan) sabablar; sip.End* ga qöşimça. Matni - phone.end_<kod> kataloglarda.
const (
	phoneEndRobot    = "robot"   // xayrlaşildi
	phoneEndSilence  = "silence" // mijoz jim
	phoneEndTime     = "time"    // vaqt tugadi
	phoneEndMoney    = "money"   // summa çeklovi suhbat içida tugadi
	phoneEndAILost   = "ai_lost" // SI aloqasi uzildi
	phoneEndAI       = "ai"      // SI ulanmadi, göşak kötarilmagan
	phoneEndScript   = "script"  // start işlovi xato berdi
	phoneEndRefused  = "refused" // start işlovi rad etdi (call.refuse)
	phoneEndNumber   = "limit_number"
	phoneEndHidden   = "limit_hidden"
	phoneEndDay      = "limit_day"
	phoneEndDayMoney = "limit_money"
	phoneEndRunning  = "running" // suhbat ketmoqda (yoki dastur kutilmaganda öçgan)
)

// phoneAllowance - çeklovlardan qolgan vaqt va summa; deny - göşak kötarilmaydi. Hisob bazadagi jurnaldan: dastur qayta oçilsa
// ham nolga tuşmaydi.
func (s *Server) phoneAllowance(ctx context.Context, cs storage.CallStore, line string, cfg phoneConfig, phone string, test bool) (left time.Duration, money *decimal.Decimal, deny string, err error) {
	lim, since := cfg.Limits.withDefaults(), s.now().Add(-24*time.Hour)
	all, err := cs.CallUsage(ctx, line, nil, since)
	if err != nil {
		return 0, nil, "", err
	}
	left = time.Duration(lim.CallMinutes) * time.Minute
	cut := func(minutes int, used int64, why string) {
		if rest := time.Duration(minutes)*time.Minute - time.Duration(used)*time.Second; rest < left {
			if left = rest; left < s.phone().times.min && deny == "" {
				deny = why
			}
		}
	}
	cut(lim.DayMinutes, all.Seconds, phoneEndDay)
	if d, err := decimal.NewFromString(lim.DayCost); err == nil && d.IsPositive() {
		spent, _ := decimal.NewFromString(all.Cost)
		rest := d.Sub(spent)
		if money = &rest; !rest.IsPositive() && deny == "" {
			deny = phoneEndDayMoney
		}
	}
	if !test {
		own, err := cs.CallUsage(ctx, line, &phone, since)
		if err != nil {
			return 0, nil, "", err
		}
		if phone == "" {
			cut(lim.HiddenMinutes, own.Seconds, phoneEndHidden)
		} else {
			cut(lim.NumberMinutes, own.Seconds, phoneEndNumber)
			if own.Calls >= int64(lim.NumberCalls) && deny == "" {
				deny = phoneEndNumber
			}
		}
	}
	return left, money, deny, nil
}

// ---- liniya sikli ----

// StartPhone - liniyalarni yuritadi (ctx bekor qilinguniça). Liniya eʼlon qilinmagan bölsa faqat ctx eslab qolinadi:
// konfiguratsiya qayta yuklanganda qöşilişi mumkin (phoneReload).
func (s *Server) StartPhone(ctx context.Context) {
	st := s.phone()
	st.mu.Lock()
	st.root = ctx
	st.mu.Unlock()
	for _, l := range s.reg().PhoneLines() {
		s.phoneRestart(l.Name)
	}
}

// phoneReload - sxema qayta yuklandi: yangi liniya işga tuşadi, olib taşlangani yopiladi. Qolganlarida yangi eʼlon (rol,
// asboblar) keyingi qönğiroqdan işlaydi.
func (s *Server) phoneReload() {
	st := s.phone()
	st.mu.Lock()
	for key, l := range st.lines {
		if s.reg().PhoneLine(l.def) == nil {
			l.cancel()
			delete(st.lines, key)
			st.gone[key] = l
		}
	}
	st.mu.Unlock()
	for _, l := range s.reg().PhoneLines() {
		if s.phoneLine(l.Name) == nil {
			s.phoneRestart(l.Name)
		}
	}
}

// phoneRestart - sozlama saqlangaç: eski ulaniş yopiladi, yangisi oçiladi.
func (s *Server) phoneRestart(line string) {
	st, key := s.phone(), strings.ToLower(line)
	st.mu.Lock()
	defer st.mu.Unlock()
	old := st.lines[key]
	if old == nil {
		old = st.gone[key] // qaytgan liniya: eskisi yopilmaguniça kutiladi
	}
	delete(st.lines, key)
	delete(st.gone, key)
	if old != nil {
		old.cancel()
	}
	if st.root == nil || st.root.Err() != nil {
		return // StartPhone çaqirilmagan (test, bir martalik buyruq) yoki dastur yopilmoqda
	}
	ctx, cancel := context.WithCancel(st.root)
	l := &phoneLine{def: line, cancel: cancel, done: make(chan struct{}), code: sip.StateConnecting, told: map[string]time.Time{}}
	st.lines[key] = l
	go func() {
		defer close(l.done)
		defer cancel()
		if old != nil {
			<-old.done // ikki ulaniş bir loginda röyxatdan ötmasin
		}
		for ctx.Err() == nil {
			wait := s.phoneServe(ctx, l)
			if wait == 0 {
				return
			}
			select {
			case <-ctx.Done():
			case <-time.After(wait):
			}
		}
	}()
}

func (s *Server) phoneLine(line string) *phoneLine {
	st := s.phone()
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.lines[strings.ToLower(line)]
}

// stopPhone - hamma liniyani yopadi (göşaklar qöyiladi, operator röyxatidan öçiladi); qaytgan kanal tugagaç yopiladi.
func (s *Server) stopPhone() <-chan struct{} {
	st, done := s.phone(), make(chan struct{})
	st.mu.Lock()
	st.root = nil
	lines := make([]*phoneLine, 0, len(st.lines)+len(st.gone))
	for _, m := range []map[string]*phoneLine{st.lines, st.gone} {
		for _, l := range m {
			l.cancel()
			lines = append(lines, l)
		}
	}
	st.mu.Unlock()
	go func() {
		defer close(done)
		for _, l := range lines {
			<-l.done
		}
	}()
	return done
}

// phonePurge - muddati ötgan suhbat matnlari öçiriladi, soatiga bir marta. Liniya öçiq bölsa ham: matn sinovdan ham qoladi.
func (s *Server) phonePurge(ctx context.Context, cs storage.CallStore, l *phoneLine, cfg phoneConfig) {
	if time.Since(l.purged) < time.Hour {
		return
	}
	l.purged = time.Now()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if n, err := cs.PurgeCalls(ctx, l.def, s.now().AddDate(0, 0, -cfg.Limits.withDefaults().KeepDays)); err != nil {
		slog.Warn("telefon jurnali tozalanmadi", "line", l.def, "err", err)
	} else if n > 0 {
		slog.Info("telefon jurnali: eski suhbat matnlari öçirildi", "line", l.def, "count", n)
	}
}

// phoneServe - liniyani bir marta yuritadi: ijara, operatorga ulaniş. Qaytadi - qançadan keyin yana urinib köriladi; 0 - töxtatilgan.
func (s *Server) phoneServe(ctx context.Context, l *phoneLine) (wait time.Duration) {
	st := s.phone()
	defer func() {
		if v := recover(); v != nil {
			if wait = st.times.retry; !s.phonePanic(l, "liniya", v, nil) {
				wait = 0
			}
		}
	}()
	def := s.reg().PhoneLine(l.def)
	cs, ok := s.Store.(storage.CallStore)
	if def == nil || !ok {
		return 0
	}
	failed := func(err error) time.Duration {
		if ctx.Err() == nil {
			l.set(phoneBaseError, nil)
			slog.Warn("telefon liniyasi", "line", def.Name, "err", err)
		}
		return st.times.retry
	}
	off := func(code, why string) time.Duration { // sozlama kutiladi: uni şu bazadagi boşqa server özgartirişi ham mumkin
		if old, _, _ := l.state(); why != "" && old != code {
			slog.Warn("telefon liniyasi yoqilmadi: "+why, "line", def.Name)
		}
		l.set(code, nil)
		return st.times.idle
	}
	cfg, err := s.phoneConfig(ctx, def.Name)
	if err != nil {
		return failed(err)
	}
	s.phonePurge(ctx, cs, l, cfg)
	if !cfg.Enabled {
		return off(phoneOff, "")
	}
	password, key, err := s.phoneUnseal(def.Name, cfg)
	if err != nil {
		return off(phoneLost(err), err.Error())
	}
	if cfg.Host == "" || cfg.User == "" || key == "" {
		return off(phoneNoLogin, "operator yoki SI maʼlumoti kiritilmagan")
	}
	place, err := cs.BasePlace(ctx)
	if err != nil {
		return failed(err)
	}
	if place != cfg.Place { // sinov uçun oçilgan nusxa haqiqiy mijozlarga eski narx bilan javob bermasin
		return off(phoneOtherPlace, "u boşqa bazada yoqilgan, bu - nusxa")
	}
	if err := cs.EnsureCalls(ctx); err != nil {
		return failed(err)
	}
	lease := func(limit time.Duration) (bool, error) {
		at := time.Now() // muddat sörov ketgan paytdan: bazaniki undan erta tugamaydi
		lctx, cancel := context.WithTimeout(ctx, limit)
		defer cancel()
		ok, err := cs.LeaseLine(lctx, def.Name, st.holder, phoneLeaseTTL)
		if ok && err == nil {
			l.mu.Lock()
			l.till = at.Add(phoneLeaseTTL)
			l.mu.Unlock()
		}
		return ok, err
	}
	if ok, err = lease(phoneBaseWait); err != nil {
		return failed(err)
	} else if !ok {
		l.set(phoneLeased, nil)
		return st.times.retry
	}
	defer func() {
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		_ = cs.ReleaseLine(rctx, def.Name, st.holder)
	}()
	broken := make(chan struct{})
	var once sync.Once
	onPanic := func(where string, v any, stack []byte) {
		if !s.phonePanic(l, where, v, stack) {
			once.Do(func() { close(broken) })
		}
	}
	t, err := sip.Start(sip.Config{Host: cfg.Host, User: cfg.User, Password: password, Own: cfg.Own, Listen: st.listen, MaxCalls: 1,
		Log:     func(f string, a ...any) { slog.Info("telefon: "+fmt.Sprintf(f, a...), "line", def.Name) },
		OnPanic: onPanic},
		func(c *sip.Call) {
			now := s.reg().PhoneLine(l.def) // sxema qayta yuklangan bölişi mumkin
			if now == nil || !l.holds() {
				c.Reject(sip.EndShutdown)
				return
			}
			s.phoneAnswer(ctx, l, now, c, false, onPanic)
		})
	if err != nil {
		return off(phoneNoLogin, err.Error())
	}
	l.set("", t)
	stopped := phoneOff
	defer func() {
		l.set(stopped, nil)
		t.Close()
		t.Wait() // oxirgi suhbat jurnalga tuşsin: yangi ulaniş çeklovni şundan hisoblaydi
	}()
	tick := time.NewTicker(st.times.renew)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return 0
		case <-broken:
			stopped = phoneBroken
			s.phoneTell(l, cfg, "stopped", "phone.n_stopped", "")
			return 0
		case <-tick.C:
		}
		// Ijara muddatida yangilanmasa liniya şu zahoti yopiladi: baza sekin bölsa ham ikki server birga javob bermasin.
		switch ok, err := lease(min(phoneBaseWait, l.left())); {
		case err != nil:
			if !l.holds() { // liniyani boşqa nusxa olgan bölişi mumkin
				stopped = phoneBaseError
				return failed(err)
			}
			continue
		case !ok:
			stopped = phoneLeased
			return st.times.retry
		}
		// Sozlamani boşqa server özgartirgan bölişi mumkin: öçirilgani darhol, qolgani suhbat tugagaç kuçga kiradi.
		cctx, cancel := context.WithTimeout(ctx, phoneBaseWait)
		now, err := s.phoneConfig(cctx, def.Name)
		cancel()
		if err != nil {
			continue
		}
		if !now.Enabled || !now.sameLink(cfg) && l.calls.Load() == 0 {
			return time.Millisecond
		}
		s.phonePurge(ctx, cs, l, now)
	}
}

// sameLink - operatorga ulaniş maʼlumoti bir xil; qolgan sozlama har qönğiroqda qayta öqiladi.
func (c phoneConfig) sameLink(o phoneConfig) bool {
	return c.Enabled == o.Enabled && c.Host == o.Host && c.User == o.User && c.Password == o.Password && c.Place == o.Place && slices.Equal(c.Own, o.Own)
}

// phonePanic - kod xatosi uşlandi: dastur işlayveradi. false - ketma-ket köp, liniya töxtatiladi.
func (s *Server) phonePanic(l *phoneLine, where string, v any, stack []byte) bool {
	l.mu.Lock()
	l.panics++
	n := l.panics
	l.mu.Unlock()
	slog.Error("telefon roboti: kod xatosi", "line", l.def, "where", where, "panic", fmt.Sprint(v), "count", n, "stack", string(stack))
	return n < phoneMaxPanics
}

// phoneTell - masʼul xodimga bildirişnoma; bir xil xabar 10 daqiqada bir marta.
func (s *Server) phoneTell(l *phoneLine, cfg phoneConfig, key, text, phone string, kv ...string) {
	l.mu.Lock()
	again := time.Since(l.told[key]) < 10*time.Minute
	if !again {
		if len(l.told) > 1000 {
			clear(l.told)
		}
		l.told[key] = time.Now()
	}
	l.mu.Unlock()
	if again {
		return
	}
	lang := s.mainLang()
	if phone == "" {
		phone = s.tgTL(lang, "phone.hidden")
	}
	name := l.def
	if d := s.reg().PhoneLine(l.def); d != nil {
		if n := d.Synonyms.Get(lang); n != "" {
			name = n
		}
	}
	s.publishNotifications([]businesslogic.Notification{{To: cfg.notifyTo(), Message: s.tgTL(lang, text, append(kv, "phone", phone, "line", name)...)}}, "phone:"+l.def)
}

// phoneTail - jurnal faylida raqamning faqat oxirgi 4 xonasi.
func phoneTail(p string) string {
	if p == "" {
		return "yaşirin"
	}
	return "*" + p[max(0, len(p)-4):]
}
