package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"sync"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// Avtomatik sinxronlaş: tugun sozlamasida vaqti belgilanadi, sxemada emas - har bazaga öziga mosi kerak (kimgadir har daqiqada,
// kimgadir 10 soatda bir). "Sinxronlaş" tugmasi bilan bitta yöldan yuradi (syncNode).
//
// Vaqti ötib ketgani (dastur öçiq edi) bir marta bajariladi. Aloqa bölmasa keyingi uriniş uzoq oraliqni kutmaydi (exAutoRetry).

// exAuto - qaçon sinxronlanadi. Every va Times birga bölmaydi; ikkalasi ham yöq bölsa faqat oçilganda (OnStart).
type exAuto struct {
	Every   int      `json:"every,omitempty"` // daqiqa
	Times   []string `json:"times,omitempty"` // "09:00" - har kuni, server mahalliy vaqti
	OnStart bool     `json:"on_start,omitempty"`
}

const (
	exAutoMaxEvery = 7 * 24 * 60 // daqiqa
	exAutoMaxTimes = 24
)

var (
	exAutoTimeRe = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)
	// exAutoRetry - ketma-ket muvaffaqiyatsiz urinişlar orasi.
	exAutoRetry = []time.Duration{time.Minute, 2 * time.Minute, 5 * time.Minute, 15 * time.Minute}
)

// parseAuto - sozlama tanasi; nil - öçirilgan.
func parseAuto(raw json.RawMessage) (*exAuto, error) {
	var a *exAuto
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, fmt.Errorf("auto: %w", err)
	}
	if a == nil || a.Every == 0 && len(a.Times) == 0 && !a.OnStart {
		return nil, nil
	}
	if a.Every < 0 || a.Every > exAutoMaxEvery {
		return nil, fmt.Errorf("auto.every: 1 dan %d daqiqagaça bölişi kerak", exAutoMaxEvery)
	}
	if a.Every > 0 && len(a.Times) > 0 {
		return nil, errors.New("auto: every va times birga berilmaydi")
	}
	if len(a.Times) > exAutoMaxTimes {
		return nil, fmt.Errorf("auto.times: köpi bilan %d ta vaqt", exAutoMaxTimes)
	}
	for _, t := range a.Times {
		if !exAutoTimeRe.MatchString(t) {
			return nil, fmt.Errorf("auto.times: %q - SS:DD körinişida bölişi kerak", t)
		}
	}
	slices.Sort(a.Times)
	a.Times = slices.Compact(a.Times)
	return a, nil
}

// nextSync - keyingi avtomatik sinxronlaş payti; nil - rejalaştirilmagan. started=false - dastur oçilgandan beri hali qaralmagan.
func (n *exNode) nextSync(now time.Time, started bool) *time.Time {
	a := n.Auto
	if a == nil || n.URL == "" {
		return nil
	}
	// Boşlangan, natijasi hali yozilmagan: boşqa server ketkazyapti yoki dastur yarmida öçgan.
	if n.SyncTry != nil && n.SyncFails == 0 && (n.SyncedAt == nil || n.SyncTry.After(*n.SyncedAt)) && !n.SyncTry.After(now) {
		if at := n.SyncTry.Add(exchangeHTTP.Timeout + exchangeSendingSpare); at.After(now) {
			return &at
		}
	}
	if a.OnStart && !started {
		return &now
	}
	if n.SyncFails > 0 {
		wait := exAutoRetry[min(n.SyncFails, len(exAutoRetry))-1]
		if every := time.Duration(a.Every) * time.Minute; every > 0 {
			wait = min(wait, every)
		}
		at := now
		if n.SyncTry != nil && !n.SyncTry.After(now) { // soat orqaga surilgan bölsa kutilmaydi
			at = n.SyncTry.Add(wait)
		}
		return &at
	}
	if a.Every > 0 {
		at := now
		if n.SyncedAt != nil && !n.SyncedAt.After(now) {
			at = n.SyncedAt.Add(time.Duration(a.Every) * time.Minute)
		}
		return &at
	}
	if len(a.Times) == 0 {
		return nil
	}
	from := now
	for _, t := range []*time.Time{n.SyncedAt, n.AutoSet} { // oxirgi sinxronlaşdan yoki jadval belgilangandan keyingi birinçi vaqt
		if t != nil && !t.After(now) && (from.Equal(now) || t.After(from)) {
			from = *t
		}
	}
	from = from.In(now.Location())
	for day := 0; ; day++ {
		for _, t := range a.Times {
			hm, _ := time.Parse("15:04", t)
			at := time.Date(from.Year(), from.Month(), from.Day()+day, hm.Hour(), hm.Minute(), 0, 0, now.Location())
			if at.After(from) {
				return &at
			}
		}
	}
}

// exAutoState - qaysi tugunlar dastur oçilgandan beri qaralgan.
type exAutoState struct {
	mu   sync.Mutex
	seen map[string]bool
}

func (st *exAutoState) started(key string) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.seen[key]
}

func (st *exAutoState) mark(key string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.seen == nil {
		st.seen = map[string]bool{}
	}
	st.seen[key] = true
}

var errAutoTaken = errors.New("sinxronlaş vaqti emas")

// tickExchange - vaqti kelgan tugunlarni sinxronlaydi, har biri öz goroutine'ida. WaitGroup - şu tick boşlaganlari (testlar kutadi).
func (s *Server) tickExchange(ctx context.Context) *sync.WaitGroup {
	wg := &sync.WaitGroup{}
	reg := s.reg()
	if len(reg.ExchangePlans) == 0 {
		return wg
	}
	all, err := s.exchangeNodes(ctx)
	if err != nil {
		if ctx.Err() == nil {
			slog.Warn("avtomatik sinxronlaş: tugunlar öqilmadi", "error", err)
		}
		return wg
	}
	for name, nodes := range all {
		plan, ok := reg.ExchangePlans[name]
		if !ok {
			continue
		}
		for _, n := range nodes {
			key := name + "/" + n.Code
			started := s.exchangeAuto.started(key)
			if at := n.nextSync(s.now(), started); at == nil || at.After(s.now()) {
				s.exchangeAuto.mark(key)
				continue
			}
			if ctx.Err() != nil {
				return wg
			}
			// Reglament işi kabi: yopilişda kutiladi, yangilaş esa uning ustidan boşlanmaydi.
			jctx, end, err := s.jobs().begin(context.WithoutCancel(ctx), "exchange:"+key)
			if errors.Is(err, errJobsStopping) {
				return wg
			}
			if err != nil { // oldingisi hali ketyapti
				continue
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer end()
				s.autoSync(jctx, plan.Name, n.Code, started)
			}()
		}
	}
	return wg
}

func (s *Server) autoSync(ctx context.Context, planName, code string, started bool) {
	key := planName + "/" + code
	var err error
	defer func() {
		if err != nil {
			slog.Warn("avtomatik sinxronlaş", "node", key, "error", err)
		}
	}()
	defer recoverJob("avtomatik sinxronlaş "+key, &err)
	// Bitta bazada ikki server bölişi mumkin: vaqt tranzaksiyada band qilinadi, ikkinçisi özgargan vaqtni köradi.
	err = s.inTx(ctx, func(tx storage.Tx) error {
		_, err := changeNode(ctx, tx, planName, code, func(n *exNode) error {
			now := s.now()
			if at := n.nextSync(now, started); at == nil || at.After(now) {
				return errAutoTaken
			}
			now = now.UTC()
			n.SyncTry = &now
			return nil
		})
		return err
	})
	s.exchangeAuto.mark(key)
	if errors.Is(err, errAutoTaken) || errors.Is(err, storage.ErrNotFound) { // tugun şu orada öçirilgan bölişi ham mumkin
		err = nil
		return
	}
	if err != nil {
		return
	}
	plan, err := s.exchangePlan(planName)
	if err != nil {
		return
	}
	// Xato tugunda turadi va sahifada körinadi, jurnalga faqat birinçisi yoziladi: server bir hafta öçiq tursa jurnal tölib ketmasin.
	res := s.syncNode(storage.WithAuditUser(ctx, "job:exchange"), "", plan, code)
	if res.fails == 1 {
		err = errors.Join(res.err, res.send, res.receive)
	}
}
