package storage

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"
)

// TxEngine - oçiq tranzaksiya ustidagi Engine: bir neça amal (bekor qiliş, yoziş, ötkaziş) BITTA tranzaksiyada. Hamma öqiş va
// yoziş öşa tranzaksiya orqali, BeginTx yangisini oçmaydi, amallarning öz Commit'i heç narsa yozmaydi - hammasini
// TxEngine.Commit bir marta yozadi. Şu sabab document va posting kodi özgarmaydi.
//
// Qulf tartibi - AGENTS 86: birinçi Lock hamma maʼlum kalitni saralab, KUTIB oladi; keyingilari kutmaydi - band kalit bölsa
// ErrTxRestart, keyingi uriniş uni boşida oladi (TxPlan.Keys). Taqiqlaş sanasi va ketma-ketlik belgisi Commit oldidan, eng
// oxirgi qulf ostida.
//
// Muddat ikki bosqiçli (TxLimits): Wait - birinçi qulfgaça, Hold - qulf olingandan COMMIT gaça. Muddat tugasa tranzaksiya
// darhol bekor bölib qulflar boşaydi, amal esa TxTimeoutError oladi.

// TxLocker - kutmaydigan qulf. Natija - band kalitlar (böş - hammasi olindi).
type TxLocker interface {
	TryLock(ctx context.Context, keys []LockKey) (busy []LockKey, err error)
}

// LockMore - tranzaksiya boşqa qulflarni uşlab turganda bilingan kalitlar. Kutmaydi (kutsa ikki amal bir-birini kutib qoladi):
// band bölsa ErrTxRestart, çaqiruvçi hammasini boşida, bitta tartibda oladi. Tahrir qismida (partTx) Lock özi şunday.
func LockMore(ctx context.Context, tx Tx, keys []LockKey) error {
	l, ok := tx.(TxLocker)
	if !ok || len(keys) == 0 {
		return tx.Lock(ctx, keys)
	}
	busy, err := l.TryLock(ctx, keys)
	if err == nil && len(busy) > 0 {
		err = fmt.Errorf("%w: %d kalit band", ErrTxRestart, len(busy))
	}
	return err
}

// TxBounder - baza d davomida bizdan xabar olmasa tranzaksiyani özi bekor qiladi: tarmoq jim qolganda bizning bekor
// qilişimiz unga yetib bormaydi, qulflar esa boşqalarni kuttiradi. SQLite'da tarmoq yöq.
type TxBounder interface {
	Bound(ctx context.Context, d time.Duration) error
}

// TxPreparer - Commit'dan oldingi hamma yozuv (tarix, özgarişlar jurnali): şundan keyin Commit - faqat COMMIT.
type TxPreparer interface {
	PrepareCommit(ctx context.Context) error
}

// TxOutcome - tranzaksiya raqami: Commit javobi kelmasa yakuni şu bilan aniqlanadi (TxStatuser).
type TxOutcome interface {
	TxID(ctx context.Context) (string, error)
}

// TxStatuser - Engine tomoni. known false - baza bu raqam haqida bilmaydi.
type TxStatuser interface {
	TxStatus(ctx context.Context, id string) (committed, running, known bool, err error)
}

// TxLimits - umumiy tranzaksiya muddatlari.
type TxLimits struct {
	Wait   time.Duration // qulfsiz turib birinçi qulfni kutiş
	Hold   time.Duration // birinçi qulf (yoki yozuv) dan COMMIT gaça
	Commit time.Duration // COMMIT javobini kutiş
	Total  time.Duration // qaytadan boşlaşlar bilan birga: şundan keyin yangi uriniş boşlanmaydi
}

// TxLimiter - ombor muddatlari: SQLite'da yozuvçi bitta, şuning uçun u yerda Hold qisqa.
type TxLimiter interface{ TxLimits() TxLimits }

// ErrTxRestart - tranzaksiyani boşidan boşlaş kerak: skript söragan kalit band yoki sozlama özgardi. Bazada iz yöq.
var ErrTxRestart = errors.New("tranzaksiyani qaytadan boşlaş kerak")

// TxTimeoutError - tranzaksiya muddatida tugamadi va bekor qilindi: bazada iz yöq (ErrBusy).
type TxTimeoutError struct {
	Waiting bool // qulf kutilgan; false - qulf olingan, iş tugamagan
	Limit   time.Duration
}

func (e *TxTimeoutError) Error() string {
	if e.Waiting {
		return fmt.Sprintf("%s kutildi, kerakli qoldiqlar boşqa amal bilan band", e.Limit)
	}
	return fmt.Sprintf("amal %s içida tugamadi", e.Limit)
}

func (e *TxTimeoutError) Unwrap() error { return ErrBusy }

// TxPlan - urinişlar orasida saqlanadigan bilim: qaysi kalitlar kerak böldi, belgi uçun yolg'iz qulf kerakmi.
type TxPlan struct {
	Limits    TxLimits
	Keys      []LockKey
	Exclusive bool

	// Faqat test uçun: har bir amaldan keyingi xato va COMMIT örniga.
	TestFault  func() error
	TestCommit func(ctx context.Context, tx Tx) error

	started time.Time
	known   map[string]bool // Keys dagi kalitlar (lockID)
}

func (p *TxPlan) add(id string, k LockKey) {
	if p.known == nil {
		p.known = make(map[string]bool, len(p.Keys))
		for _, x := range p.Keys {
			p.known[lockID(x)] = true
		}
	}
	if !p.known[id] {
		p.known[id] = true
		p.Keys = append(p.Keys, k)
	}
}

// Expired - yangi uriniş boşlaşga vaqt qolmadi.
func (p *TxPlan) Expired() bool {
	return !p.started.IsZero() && p.Limits.Total > 0 && time.Since(p.started) >= p.Limits.Total
}

type setting struct {
	value string
	found bool
}

type TxEngine struct {
	base Engine
	tx   Tx
	rd   TxReader
	plan *TxPlan

	ctx    context.Context // muddat tugasa bekor böladi; hamma sörov şunga boğliq (Context)
	cancel context.CancelCauseFunc
	timer  *time.Timer
	hold   bool // Hold bosqiçi boşlangan

	held     map[string]bool
	first    bool // hali birorta qulf olinmagan: kutiş mumkin
	err      error
	settings map[string]setting // öqilgan qöriqlanadigan sozlamalar (GuardedSetting), bazadagi qiymati
	pending  map[string]string  // özimiz yozganlari: bazaga Commit oldidan, yolg'iz qulf ostida tuşadi
	done     bool
	seq      []SequenceKey
	checks   []func(ctx context.Context, tx Tx) error // BeforeCommit
}

// BeginEngine - tranzaksiya oçadi. Oldingi urinişda maʼlum bölgan kalitlar boşida, bitta tartibda olinadi. ctx - amalniki;
// uning bekor bölişi ham tranzaksiyani töxtatadi. Natijani çaqiruvçi defer Close bilan yopadi.
func BeginEngine(ctx context.Context, base Engine, plan *TxPlan) (*TxEngine, error) {
	if plan.Limits == (TxLimits{}) {
		plan.Limits = TxLimits{Wait: 10 * time.Second, Hold: 15 * time.Second, Commit: 10 * time.Second, Total: 30 * time.Second}
		if l, ok := base.(TxLimiter); ok {
			plan.Limits = l.TxLimits()
		}
	}
	if plan.started.IsZero() {
		plan.started = time.Now()
	}
	e := &TxEngine{base: base, plan: plan, held: map[string]bool{}, first: true, settings: map[string]setting{}, pending: map[string]string{}}
	e.ctx, e.cancel = context.WithCancelCause(ctx)
	e.timer = e.after(true, plan.Limits.Wait)
	tx, err := base.BeginTx(e.ctx)
	if err != nil {
		err = e.Why(err)
		e.stop()
		return nil, err
	}
	e.tx = tx
	rd, ok := tx.(TxReader)
	if _, lok := tx.(TxLocker); !ok || !lok {
		e.Close()
		return nil, fmt.Errorf("bu ombor tranzaksiya içida öqiy olmaydi: %T", tx)
	}
	e.rd = rd
	if b, ok := tx.(TxBounder); ok { // öz muddatimizdan uzunroq: u faqat biz bazaga yeta olmaganda işlaydi
		if err := b.Bound(e.ctx, max(plan.Limits.Wait, plan.Limits.Hold)*4/3); err != nil {
			err = e.Why(err)
			e.Close()
			return nil, err
		}
	}
	if o, ok := tx.(interface{ HoldsWriter() bool }); ok && o.HoldsWriter() { // SQLite: BEGIN IMMEDIATE - boşqa yozuvçilar allaqaçon kutmoqda
		e.holding()
	}
	if len(plan.Keys) > 0 {
		if err := e.lock(e.ctx, nil); err != nil {
			err = e.Why(err)
			e.Close()
			return nil, err
		}
	}
	return e, nil
}

func (e *TxEngine) after(waiting bool, d time.Duration) *time.Timer {
	return time.AfterFunc(d, func() { e.cancel(&TxTimeoutError{Waiting: waiting, Limit: d}) })
}

// holding - kutiş bosqiçi tugadi: endi biz boşqalarni kuttiramiz.
func (e *TxEngine) holding() {
	if !e.hold && e.timer.Stop() {
		e.hold = true
		e.timer = e.after(false, e.plan.Limits.Hold)
	}
}

func (e *TxEngine) stop() {
	e.timer.Stop()
	e.cancel(nil)
}

// txCtx - bekor bölişi va muddati tranzaksiyaniki, qiymatlari (foydalanuvçi, sxema, ...) çaqiruvçiniki. Çaqiruvçining
// WithoutCancel konteksti ham şu bilan muddatdan tuşib qolmaydi.
type txCtx struct {
	context.Context
	vals context.Context
}

func (c txCtx) Value(k any) any { return c.vals.Value(k) }

// Context - ctx ning qiymatlari va tranzaksiyaning muddati bilan kontekst: skript ham şu bilan töxtaydi.
func (e *TxEngine) Context(ctx context.Context) context.Context {
	if c, ok := ctx.(txCtx); ok && c.Context == e.ctx {
		return ctx
	}
	return txCtx{e.ctx, ctx}
}

// Why - amal xatosining asl sababi. Muddat tugagan bölsa har qanday xato (uzilgan sörov, töxtatilgan skript) şuning oqibati;
// tranzaksiya qaytadan boşlaniş kerak bölsa çaqiruvçi uni örovlarsiz taniydi.
func (e *TxEngine) Why(err error) error {
	if te := (*TxTimeoutError)(nil); errors.As(context.Cause(e.ctx), &te) {
		return te
	}
	if TxRestartable(e.err) {
		return e.err
	}
	return err
}

// TxRestartable - bazada iz yöq va qayta uriniş yordam beradi.
func TxRestartable(err error) bool {
	return errors.Is(err, ErrTxRestart) || errors.Is(err, ErrDeadlock)
}

func lockID(k LockKey) string { return k.Register + "|" + k.Key.Hash() }

// lock - birinçi çaqiruv hamma maʼlum kalitni saralab, KUTIB oladi (qulfsiz turib kutiş aylana hosil qilmaydi).
// Keyingi çaqiruvlar kutmaydi: band kalit topilsa ErrTxRestart, keyingi uriniş uni boşida oladi.
func (e *TxEngine) lock(ctx context.Context, keys []LockKey) error {
	if e.first {
		all := slices.Concat(e.plan.Keys, keys)
		if len(all) == 0 {
			return nil
		}
		e.first = false
		if err := e.tx.Lock(e.Context(ctx), all); err != nil {
			return e.fail(err)
		}
		e.holding()
		e.remember(all)
		return nil
	}
	var fresh []LockKey
	for _, k := range keys {
		if !e.held[lockID(k)] {
			fresh = append(fresh, k)
		}
	}
	if len(fresh) == 0 {
		return nil
	}
	busy, err := e.tx.(TxLocker).TryLock(e.Context(ctx), fresh)
	if err != nil {
		return e.fail(err)
	}
	e.remember(fresh)
	if len(busy) > 0 {
		return e.fail(fmt.Errorf("%w: %d kalit band", ErrTxRestart, len(busy)))
	}
	return nil
}

func (e *TxEngine) remember(keys []LockKey) {
	for _, k := range keys {
		if id := lockID(k); !e.held[id] {
			e.held[id] = true
			e.plan.add(id, k)
		}
	}
}

// writing - yozuvdan oldin: endi kutib qulf olib bölmaydi (hujjat qatori va boşqalar bizda).
func (e *TxEngine) writing() {
	e.first = false
	e.holding()
}

// fail - tranzaksiya endi yozilmaydi: PostgreSQL xatodan keyin uni özi buzadi, SQLite esa yöq - ikkalasi bir xil bölsin.
func (e *TxEngine) fail(err error) error {
	if err == nil && e.plan.TestFault != nil && e.err == nil {
		err = e.plan.TestFault()
	}
	if err != nil && e.err == nil {
		e.err = err
	}
	return err
}

// DeferSequence - eskirgan guruhlar: belgi Commit oldidan, şu tranzaksiyada yoziladi.
func (e *TxEngine) DeferSequence(keys []SequenceKey) { e.seq = MergeSequenceKeys(e.seq, keys) }

// CommitError - COMMIT yuborilgan, lekin baza uni tasdiqlamadi. TxID bölsa yakunini TxStatuser aytadi; boşqa har qanday
// xatoda (Commit ham boşqa turdagi xato qaytaradi) tranzaksiya aniq yozilmagan.
type CommitError struct {
	TxID    string
	Pending bool // COMMIT hali tugamagan: hozir bazada izi yöq bölsa ham keyin yozilişi mumkin
	Err     error
}

func (e *CommitError) Error() string { return e.Err.Error() }
func (e *CommitError) Unwrap() error { return e.Err }

var errCommitTimeout = errors.New("COMMIT javobi kelmadi")

// Commit - ketma-ketlik belgisi, taqiqlaş sanasini qulf ostida qayta tekşiriş, keyin haqiqiy Commit.
func (e *TxEngine) Commit(ctx context.Context) error {
	txid, err := e.prepare(e.Context(ctx))
	if err != nil {
		e.err = cmp.Or(e.err, err)
		return e.Why(err)
	}
	if !e.timer.Stop() { // muddat COMMIT'dan oldin tugadi: tranzaksiya bekor böldi yoki bölmoqda
		<-e.ctx.Done()
		return e.Why(context.Cause(e.ctx))
	}
	e.done = true
	commit := e.plan.TestCommit
	if commit == nil {
		commit = func(ctx context.Context, tx Tx) error { return tx.Commit(ctx) }
	}
	// Tarmoq uzilgan bölsa drayver javobni çeksiz kutadi (u tranzaksiya kontekstiga qaramaydi), şuning uçun öz muddati bilan.
	reply, cctx := make(chan error, 1), e.Context(ctx)
	go func() { reply <- commit(cctx, e.tx) }()
	limit := time.NewTimer(e.plan.Limits.Commit)
	defer limit.Stop()
	pending := false
	select {
	case err = <-reply:
	case <-limit.C:
		pending = true
		err = fmt.Errorf("%w (%s)", errCommitTimeout, e.plan.Limits.Commit)
	}
	e.cancel(nil) // kutib bölmadik: hali boşlanmagan COMMIT bekor bölsin
	if err != nil {
		return &CommitError{TxID: txid, Pending: pending, Err: err}
	}
	return nil
}

func (e *TxEngine) prepare(ctx context.Context) (txid string, err error) {
	if e.err != nil {
		return "", e.err
	}
	if err := e.finish(ctx); err != nil {
		return "", err
	}
	if p, ok := e.tx.(TxPreparer); ok {
		if err := p.PrepareCommit(ctx); err != nil {
			return "", err
		}
	}
	if o, ok := e.tx.(TxOutcome); ok {
		return o.TxID(ctx)
	}
	return "", nil
}

// Close - defer uçun: panic yoki runtime.Goexit bölsa ham ulaniş va qulflar qolib ketmasin.
func (e *TxEngine) Close() {
	if !e.done {
		e.done = true
		_ = e.tx.Rollback(e.ctx)
	}
	e.stop()
}

func (e *TxEngine) finish(ctx context.Context) error {
	ss, ok := e.tx.(SettingsStore)
	if !ok {
		return nil
	}
	// Avval qulfsiz qaraladi: odatda belgi özgarmaydi va umumiy qulf yetadi.
	mark, changed, err := e.nextMark(ctx, ss)
	if err != nil {
		return err
	}
	excl := changed || e.plan.Exclusive || len(e.pending) > 0
	if err := GuardSettings(ctx, e.tx, excl); err != nil {
		return err
	}
	if err := e.sameSettings(ctx, ss); err != nil {
		return err
	}
	for _, check := range e.checks {
		if err := check(ctx, e.tx); err != nil {
			return err
		}
	}
	for _, key := range slices.Sorted(maps.Keys(e.pending)) {
		if err := ss.SetSetting(ctx, key, e.pending[key]); err != nil {
			return err
		}
	}
	if len(e.seq) == 0 {
		return nil
	}
	if mark, changed, err = e.nextMark(ctx, ss); err != nil || !changed {
		return err
	}
	if !excl { // umumiy qulfni kötariş mumkin emas (ikki şunday tranzaksiya bir-birini kutib qoladi)
		e.plan.Exclusive = true
		return fmt.Errorf("%w: ketma-ketlik belgisi özgardi", ErrTxRestart)
	}
	return writeSequence(ctx, ss, mark)
}

// sameSettings - qulfsiz öqilgan sozlamalar qulf ostida ham öşami; yöq bölsa hamma tekşiruv qaytadan.
func (e *TxEngine) sameSettings(ctx context.Context, ss SettingsStore) error {
	for _, key := range slices.Sorted(maps.Keys(e.settings)) {
		v, _, err := ss.Setting(ctx, key)
		if err != nil {
			return err
		}
		if v != e.settings[key].value {
			return fmt.Errorf("%w: %s özgardi", ErrTxRestart, key)
		}
	}
	return nil
}

func (e *TxEngine) nextMark(ctx context.Context, ss SettingsStore) (SequenceMark, bool, error) {
	if len(e.seq) == 0 {
		return SequenceMark{}, false, nil
	}
	return nextSequence(ctx, ss, e.seq)
}

// ---- Engine: öqişlar ----

func (e *TxEngine) TimePrecision() time.Duration { return e.base.TimePrecision() }

func (e *TxEngine) Find(ctx context.Context, q Query) ([]Record, error) {
	r, err := e.rd.Find(e.Context(ctx), q)
	return r, e.fail(err)
}

func (e *TxEngine) Count(ctx context.Context, q Query) (int64, error) {
	n, err := e.rd.Count(e.Context(ctx), q)
	return n, e.fail(err)
}

// PostedStamp - storage.PostedStamper.
func (e *TxEngine) PostedStamp(ctx context.Context, q Query, key ...string) (PostedStamp, error) {
	ps, ok := e.tx.(PostedStamper)
	if !ok {
		return PostedStamp{}, e.fail(fmt.Errorf("bu ombor PostedStamp ni qöllamaydi: %T", e.tx))
	}
	st, err := ps.PostedStamp(e.Context(ctx), q, key...)
	return st, e.fail(err)
}

func (e *TxEngine) RunQuery(ctx context.Context, plan *PlanQuery, args map[string]any, opts QueryOptions) (*QueryResult, error) {
	r, err := e.rd.RunQuery(e.Context(ctx), plan, args, opts)
	return r, e.fail(err)
}

func (e *TxEngine) SliceLast(ctx context.Context, q SliceLastQuery) ([]Record, error) {
	r, err := e.rd.SliceLast(e.Context(ctx), q)
	return r, e.fail(err)
}

func (e *TxEngine) ListLedgerTurnover(ctx context.Context, q LedgerTurnoverQuery) ([]LedgerTurnoverRow, error) {
	r, err := e.tx.ListLedgerTurnover(e.Context(ctx), q)
	return r, e.fail(err)
}

func (e *TxEngine) ListRegisterTurnover(ctx context.Context, q RegisterTurnoverQuery) ([]RegisterTurnoverRow, error) {
	r, err := e.rd.ListRegisterTurnover(e.Context(ctx), q)
	return r, e.fail(err)
}

func (e *TxEngine) ListRegisterPeriodTurnover(ctx context.Context, q RegisterPeriodTurnoverQuery) ([]RegisterPeriodTurnoverRow, error) {
	r, err := e.rd.ListRegisterPeriodTurnover(e.Context(ctx), q)
	return r, e.fail(err)
}

func (e *TxEngine) BatchGetBalances(ctx context.Context, q BalanceQuery) (map[string]Balance, error) {
	r, err := e.tx.BatchGetBalances(e.Context(ctx), q)
	return r, e.fail(err)
}

func (e *TxEngine) ListBalances(ctx context.Context, q ListBalancesQuery) ([]BalanceRow, error) {
	r, err := e.tx.ListBalances(e.Context(ctx), q)
	return r, e.fail(err)
}

func (e *TxEngine) BatchGetLedgerBalances(ctx context.Context, q LedgerBalanceQuery) (map[string]LedgerBalance, error) {
	r, err := e.tx.BatchGetLedgerBalances(e.Context(ctx), q)
	return r, e.fail(err)
}

// Setting - storage.SettingsStore. Qöriqlanadigan sozlama bir marta öqiladi (bekor qiliş taqiqlaş sanasini har bir kalit uçun
// söraydi) va Commit oldidan qulf ostida bazadagisi bilan solişturiladi (sameSettings).
func (e *TxEngine) Setting(ctx context.Context, key string) (string, bool, error) {
	ss, ok := e.tx.(SettingsStore)
	if !ok {
		return "", false, nil
	}
	if v, wrote := e.pending[key]; wrote {
		return v, true, nil
	}
	if s, seen := e.settings[key]; seen {
		return s.value, s.found, nil
	}
	v, found, err := ss.Setting(e.Context(ctx), key)
	if err != nil {
		return "", false, e.fail(err)
	}
	if GuardedSetting(key) {
		e.settings[key] = setting{v, found}
	}
	return v, found, nil
}

// ---- Engine: yozişlar ----

func (e *TxEngine) Insert(ctx context.Context, rec Record) error {
	e.writing()
	return e.fail(e.tx.BulkInsert(e.Context(ctx), rec.Table, []Record{rec}))
}

func (e *TxEngine) Update(ctx context.Context, table, id string, fields map[string]any, expectVersion int64) error {
	e.writing()
	return e.fail(e.tx.Update(e.Context(ctx), table, id, fields, expectVersion))
}

func (e *TxEngine) Upsert(ctx context.Context, rec Record, keyColumns []string) error {
	return e.fail(fmt.Errorf("%w: Upsert (%s)", errInTx, rec.Table))
}

// SetSetting - storage.SettingsStore. Qöriqlanadigan sozlama hozir yozilmaydi: PostgreSQL uning uçun yolg'iz qulfni darhol olardi,
// keyingi qatorni kutgan tahrir esa öşa qatorni uşlab sozlamalar qulfini kutayotgan ötkaziş bilan bir-birini kutib qolardi.
func (e *TxEngine) SetSetting(ctx context.Context, key, value string) error {
	ss, ok := e.tx.(SettingsStore)
	if !ok {
		return e.fail(fmt.Errorf("tranzaksiya sozlamalarni saqlamaydi"))
	}
	if GuardedSetting(key) {
		e.pending[key] = value
		return e.fail(nil)
	}
	e.writing()
	return e.fail(ss.SetSetting(e.Context(ctx), key, value))
}

// EnsureOutbox - storage.OutboxStore: jadval tranzaksiyadan OLDIN yaratilgan bölişi şart (SQLite'da öz yozuvçimizni kutib
// qolardik), bu yerda faqat bori tasdiqlanadi.
func (e *TxEngine) EnsureOutbox(ctx context.Context) error {
	if ob, ok := e.base.(OutboxStore); ok {
		return ob.EnsureOutbox(e.Context(ctx))
	}
	return fmt.Errorf("saqlaş xabar navbatini qöllamaydi")
}

func (e *TxEngine) ListOutbox(context.Context, OutboxFilter) ([]OutboxMessage, error) {
	return nil, errInTx
}
func (e *TxEngine) GetOutbox(context.Context, string) (*OutboxMessage, error) { return nil, errInTx }
func (e *TxEngine) ClaimOutbox(context.Context, time.Time, int, time.Duration) ([]OutboxMessage, error) {
	return nil, errInTx
}
func (e *TxEngine) FinishOutbox(context.Context, string, OutboxResult) error       { return errInTx }
func (e *TxEngine) RetryOutbox(context.Context, string, time.Time) error           { return errInTx }
func (e *TxEngine) CancelOutbox(context.Context, string) error                     { return errInTx }
func (e *TxEngine) ExpediteOutbox(context.Context, string, time.Time) (int, error) { return 0, errInTx }

var errInTx = errors.New("bu amal oçiq tranzaksiya içida bajarilmaydi")

// BeginTx - yangi tranzaksiya oçilmaydi: amal öz Commit'ini çaqiradi, lekin u faqat "şu qism tugadi" degani.
func (e *TxEngine) BeginTx(context.Context) (Tx, error) {
	if e.err != nil {
		return nil, e.err
	}
	return &partTx{TxReader: e, e: e}, nil
}

type partTx struct {
	TxReader
	e     *TxEngine
	dirty bool
}

func (p *partTx) writing() {
	p.dirty = true
	p.e.writing()
}

func (p *partTx) Lock(ctx context.Context, keys []LockKey) error { return p.e.lock(ctx, keys) }

func (p *partTx) BatchGetBalances(ctx context.Context, q BalanceQuery) (map[string]Balance, error) {
	return p.e.BatchGetBalances(ctx, q)
}

func (p *partTx) FirstNegative(ctx context.Context, q NegativeQuery) (map[string]Balance, error) {
	r, err := p.e.tx.FirstNegative(p.e.Context(ctx), q)
	return r, p.e.fail(err)
}

func (p *partTx) ListBalances(ctx context.Context, q ListBalancesQuery) ([]BalanceRow, error) {
	return p.e.ListBalances(ctx, q)
}

func (p *partTx) BatchGetLedgerBalances(ctx context.Context, q LedgerBalanceQuery) (map[string]LedgerBalance, error) {
	return p.e.BatchGetLedgerBalances(ctx, q)
}

func (p *partTx) ListLedgerTurnover(ctx context.Context, q LedgerTurnoverQuery) ([]LedgerTurnoverRow, error) {
	return p.e.ListLedgerTurnover(ctx, q)
}

func (p *partTx) BulkInsert(ctx context.Context, table string, recs []Record) error {
	p.writing()
	return p.e.fail(p.e.tx.BulkInsert(p.e.Context(ctx), table, recs))
}

func (p *partTx) Update(ctx context.Context, table, id string, fields map[string]any, expectVersion int64) error {
	p.writing()
	return p.e.fail(p.e.tx.Update(p.e.Context(ctx), table, id, fields, expectVersion))
}

func (p *partTx) DeleteWhere(ctx context.Context, table string, where []Condition) (int64, error) {
	p.writing()
	n, err := p.e.tx.DeleteWhere(p.e.Context(ctx), table, where)
	return n, p.e.fail(err)
}

func (p *partTx) HasLaterMovement(ctx context.Context, c []LaterMovementCheck) ([]LaterMovement, error) {
	r, err := p.e.tx.HasLaterMovement(p.e.Context(ctx), c)
	return r, p.e.fail(err)
}

func (p *partTx) HasLaterLedgerEntry(ctx context.Context, c []LaterLedgerEntryCheck) ([]LaterMovement, error) {
	r, err := p.e.tx.HasLaterLedgerEntry(p.e.Context(ctx), c)
	return r, p.e.fail(err)
}

func (p *partTx) NextNumber(ctx context.Context, docType, periodKey string) (int64, error) {
	p.writing()
	n, err := p.e.tx.NextNumber(p.e.Context(ctx), docType, periodKey)
	return n, p.e.fail(err)
}

func (p *partTx) Commit(context.Context) error {
	p.dirty = false
	return p.e.err
}

// Rollback - yozilgan qismni alohida qaytarib bölmaydi: butun tranzaksiya bekor. Heç narsa yozmagan qism uçun beziyon
// (posting qayta urinişi qoldiqni qulf ostida solişturgandan keyin şunday qiladi).
func (p *partTx) Rollback(context.Context) error {
	if p.dirty {
		_ = p.e.fail(errors.New("tranzaksiyaning bir qismi bekor qilindi"))
	}
	return nil
}

// GuardSettings - qulf Commit oldiga qoldiriladi (AGENTS 86). Umumiymi yoki yolg'iz - finish hal qiladi: qism sozlama yozgan
// bölsa yolg'iz.
func (p *partTx) GuardSettings(context.Context, bool) error { return nil }

// BeforeCommit - storage.CommitChecker: sozlamalar qulfi finish'da olinadi, tekşiruv ham öşa yerda.
func (p *partTx) BeforeCommit(check func(ctx context.Context, tx Tx) error) {
	p.e.checks = append(p.e.checks, check)
}

func (p *partTx) Setting(ctx context.Context, key string) (string, bool, error) {
	return p.e.Setting(ctx, key)
}

func (p *partTx) SetSetting(ctx context.Context, key, value string) error {
	p.dirty = true
	return p.e.SetSetting(ctx, key, value)
}

func (p *partTx) LogUnpost(ctx context.Context, en UnpostEntry) error {
	lt, ok := p.e.tx.(UnpostLogTx)
	if !ok {
		return nil
	}
	p.writing()
	return p.e.fail(lt.LogUnpost(p.e.Context(ctx), en))
}

// AppendEvent - storage.EventTx.
func (p *partTx) AppendEvent(ctx context.Context, ev ObjectEvent) error {
	et, ok := p.e.tx.(EventTx)
	if !ok {
		return nil
	}
	p.writing()
	return p.e.fail(et.AppendEvent(p.e.Context(ctx), ev))
}

func (p *partTx) PutOutbox(ctx context.Context, msgs []OutboxMessage) (int, error) {
	ot, ok := p.e.tx.(OutboxTx)
	if !ok {
		return 0, p.e.fail(fmt.Errorf("tranzaksiya xabar navbatini qöllamaydi"))
	}
	p.writing()
	n, err := ot.PutOutbox(p.e.Context(ctx), msgs)
	return n, p.e.fail(err)
}

func (p *partTx) CancelOutboxFor(ctx context.Context, recorderType, recorderID string) (int, error) {
	ot, ok := p.e.tx.(OutboxTx)
	if !ok {
		return 0, nil
	}
	p.writing()
	n, err := ot.CancelOutboxFor(p.e.Context(ctx), recorderType, recorderID)
	return n, p.e.fail(err)
}
