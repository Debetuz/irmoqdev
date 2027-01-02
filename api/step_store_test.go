package api

import (
	"context"
	"strings"
	"sync/atomic"

	"github.com/Debetuz/irmoqdev/storage"
)

// stepStore - amalning aniq bir qadamida boşqa amalni bajaradigan ombor qobig'i: poyga uxlab turmasdan, har safar bir xil
// takrorlanadi. at - har qadamdan OLDIN çaqiriladi: "begin", "lock <registrlar>", "insert <jadval>", "delete <jadval>".
type stepStore struct {
	storage.Engine
	stepStoreExtra
	at            func(step string)
	between, inTx func() // ListLedgerTurnover'dan keyin: tranzaksiyadan taşqarida va içida
	reads, checks atomic.Int32
}

// stepStoreExtra, stepTx - ombor va tranzaksiyaning server söraydigan qöşimça imkoniyatlari qobiqda ham bor.
type stepStoreExtra interface {
	storage.SettingsStore
	storage.SettingsLister
	storage.UnpostLogStore
	storage.PostedStamper
	storage.TxLimiter
	storage.EventPreparer
	rvChecker
}

type stepTx struct {
	*lostTx
	storage.IdempotencyTx
	storage.TxLocker
	storage.TxPreparer
	storage.PostedStamper
	h *stepStore
}

func (h *stepStore) wrap(s *Server) {
	h.Engine, h.stepStoreExtra = s.Store, s.Store.(stepStoreExtra)
	s.Store = h
}

// once - step boşi mos kelgan birinçi qadamda fn ni bir marta bajaradi.
func (h *stepStore) once(step string, fn func()) *atomic.Bool {
	fired := &atomic.Bool{}
	h.at = func(s string) {
		if strings.HasPrefix(s, step) && fired.CompareAndSwap(false, true) {
			fn()
		}
	}
	return fired
}

func (h *stepStore) step(s string) {
	if h.at != nil {
		h.at(s)
	}
}

func (h *stepStore) ListLedgerTurnover(ctx context.Context, q storage.LedgerTurnoverQuery) ([]storage.LedgerTurnoverRow, error) {
	rows, err := h.Engine.ListLedgerTurnover(ctx, q)
	h.reads.Add(1)
	if fn := h.between; fn != nil {
		fn()
	}
	return rows, err
}

func (h *stepStore) BeginTx(ctx context.Context) (storage.Tx, error) {
	h.step("begin")
	tx, err := (&lostStore{Engine: h.Engine}).BeginTx(ctx)
	if err != nil {
		return nil, err
	}
	l := tx.(*lostTx)
	return &stepTx{lostTx: l, IdempotencyTx: l.Tx.(storage.IdempotencyTx), TxLocker: l.Tx.(storage.TxLocker), TxPreparer: l.Tx.(storage.TxPreparer), PostedStamper: l.Tx.(storage.PostedStamper), h: h}, nil
}

func (t *stepTx) HoldsWriter() bool {
	o, ok := t.lostTx.Tx.(interface{ HoldsWriter() bool })
	return ok && o.HoldsWriter()
}

func (t *stepTx) Lock(ctx context.Context, keys []storage.LockKey) error {
	regs := "lock"
	for _, k := range keys {
		regs += " " + k.Register
	}
	t.h.step(regs)
	return t.lostTx.Lock(ctx, keys)
}

// GuardSettings - qulf olingandan keyingi qadam: şundan Commit'gaça sozlama özgarmasligi kerak.
func (t *stepTx) GuardSettings(ctx context.Context, exclusive bool) error {
	err := t.lostTx.GuardSettings(ctx, exclusive)
	t.h.step("settings")
	return err
}

func (t *stepTx) BulkInsert(ctx context.Context, table string, recs []storage.Record) error {
	t.h.step("insert " + table)
	return t.lostTx.BulkInsert(ctx, table, recs)
}

func (t *stepTx) DeleteWhere(ctx context.Context, table string, where []storage.Condition) (int64, error) {
	t.h.step("delete " + table)
	return t.lostTx.DeleteWhere(ctx, table, where)
}

func (t *stepTx) ListLedgerTurnover(ctx context.Context, q storage.LedgerTurnoverQuery) ([]storage.LedgerTurnoverRow, error) {
	rows, err := t.lostTx.ListLedgerTurnover(ctx, q)
	t.h.checks.Add(1)
	if fn := t.h.inTx; fn != nil {
		fn()
	}
	return rows, err
}
