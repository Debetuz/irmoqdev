package storage_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "github.com/lib/pq"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

type txStore interface {
	storage.Engine
	storage.SettingsStore
	storage.TxLimiter
}

// eachTxStore - bir xil tekşiruv SQLite faylida va (IRMOQ_TEST_DATABASE_URL bölsa) PostgreSQL'da.
func eachTxStore(t *testing.T, fn func(t *testing.T, st txStore)) {
	t.Run("sqlite", func(t *testing.T) {
		st, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "tx.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = st.Close() })
		fn(t, st)
	})
	t.Run("postgres", func(t *testing.T) { fn(t, pgTxStore(t)) })
}

func pgTxStore(t *testing.T) txStore {
	t.Helper()
	dsn := os.Getenv("IRMOQ_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("IRMOQ_TEST_DATABASE_URL berilmagan")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec("DROP TABLE IF EXISTS irmoq_settings"); err != nil {
		t.Fatal(err)
	}
	return postgres.NewEngine(db)
}

func lockKey(item string) storage.LockKey {
	return storage.LockKey{Register: "Stock", Key: storage.BalanceKey{Dims: map[string]any{"item": item}}}
}

func lockKeys(items ...string) []storage.LockKey {
	var out []storage.LockKey
	for _, i := range items {
		out = append(out, lockKey(i))
	}
	return out
}

func begin(t *testing.T, st txStore, plan *storage.TxPlan) *storage.TxEngine {
	t.Helper()
	e, err := storage.BeginEngine(context.Background(), st, plan)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	return e
}

func limits(st txStore, change func(*storage.TxLimits)) *storage.TxPlan {
	l := st.TxLimits()
	change(&l)
	return &storage.TxPlan{Limits: l}
}

func wantSetting(t *testing.T, st txStore, key, want string) {
	t.Helper()
	if v, _, err := st.Setting(context.Background(), key); err != nil || v != want {
		t.Errorf("%s: %q %v, kutilgan %q", key, v, err, want)
	}
}

// Amallarning öz Commit'i heç narsa yozmaydi, umumiysi hammasini yozadi; oraliqda faqat tranzaksiyaning özi köradi.
func TestTxEngine_OneCommit(t *testing.T) {
	eachTxStore(t, func(t *testing.T, st txStore) {
		ctx := context.Background()
		wantSetting(t, st, "a", "")
		e := begin(t, st, &storage.TxPlan{})
		for _, k := range []string{"a", "b"} {
			tx, err := e.BeginTx(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if err := tx.(storage.SettingsStore).SetSetting(ctx, k, "1"); err != nil {
				t.Fatal(err)
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			wantSetting(t, st, k, "")
			if v, _, err := e.Setting(ctx, k); err != nil || v != "1" {
				t.Errorf("tranzaksiya öz yozuvini körmadi: %q %v", v, err)
			}
		}
		if err := e.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		wantSetting(t, st, "a", "1")
		wantSetting(t, st, "b", "1")
	})
}

// Yarmida bekor qilingan qism butun tranzaksiyani bekor qiladi: qolgani yozilib ketmasin.
func TestTxEngine_PartRolledBack(t *testing.T) {
	eachTxStore(t, func(t *testing.T, st txStore) {
		ctx := context.Background()
		wantSetting(t, st, "a", "")
		e := begin(t, st, &storage.TxPlan{})
		tx, _ := e.BeginTx(ctx)
		if err := tx.(storage.SettingsStore).SetSetting(ctx, "a", "1"); err != nil {
			t.Fatal(err)
		}
		_ = tx.Rollback(ctx)
		if _, err := e.BeginTx(ctx); err == nil {
			t.Error("bekor bölgan tranzaksiyada yangi qism boşlandi")
		}
		if err := e.Commit(ctx); err == nil {
			t.Error("yarmi bekor bölgan tranzaksiya yozildi")
		}
		e.Close()
		wantSetting(t, st, "a", "")
	})
}

// Birinçi qulf kutadi, keyingisi kutmaydi: band kalit bölsa tranzaksiya boşidan, hamma kalit boşida olinadi.
func TestTxEngine_BusyKeyRestarts(t *testing.T) {
	st := pgTxStore(t)
	ctx := context.Background()
	other, err := st.BeginTx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := other.Lock(ctx, lockKeys("b")); err != nil {
		t.Fatal(err)
	}
	plan := &storage.TxPlan{}
	e := begin(t, st, plan)
	tx, _ := e.BeginTx(ctx)
	if err := tx.Lock(ctx, lockKeys("a")); err != nil {
		t.Fatal(err)
	}
	if err := tx.Lock(ctx, lockKeys("a", "b", "c")); !errors.Is(err, storage.ErrTxRestart) {
		t.Fatalf("band kalit: %v", err)
	}
	e.Close()
	if len(plan.Keys) != 3 {
		t.Errorf("eslab qolingan kalitlar: %v", plan.Keys)
	}
	got := make(chan error, 1)
	go func() {
		e, err := storage.BeginEngine(ctx, st, plan)
		if err == nil {
			err = e.Commit(ctx)
			e.Close()
		}
		got <- err
	}()
	select {
	case err := <-got:
		t.Fatalf("band kalitni kutmadi: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	_ = other.Rollback(ctx)
	if err := <-got; err != nil {
		t.Fatal(err)
	}
	if len(plan.Keys) != 3 {
		t.Errorf("kalitlar takrorlandi: %v", plan.Keys)
	}
}

func TestTxEngine_WaitLimit(t *testing.T) {
	st := pgTxStore(t)
	ctx := context.Background()
	other, err := st.BeginTx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = other.Rollback(ctx) }()
	if err := other.Lock(ctx, lockKeys("a")); err != nil {
		t.Fatal(err)
	}
	e := begin(t, st, limits(st, func(l *storage.TxLimits) { l.Wait = 200 * time.Millisecond }))
	tx, _ := e.BeginTx(ctx)
	at := time.Now()
	err = e.Why(tx.Lock(context.WithoutCancel(ctx), lockKeys("a")))
	var te *storage.TxTimeoutError
	if !errors.As(err, &te) || !te.Waiting || !errors.Is(err, storage.ErrBusy) || time.Since(at) > 2*time.Second {
		t.Errorf("%v, %s kutildi", err, time.Since(at))
	}
}

// Qulf olingandan keyingi muddat: tranzaksiya heç narsa qilmay tursa ham (sekin skript) boşqa yozuvçilar öz vaqtida davom
// etadi, uning yozgani esa bazada qolmaydi. Muddat WithoutCancel kontekstli sörovga ham tegişli.
func TestTxEngine_HoldLimit(t *testing.T) {
	eachTxStore(t, func(t *testing.T, st txStore) {
		ctx := context.Background()
		wantSetting(t, st, "a", "")
		e := begin(t, st, limits(st, func(l *storage.TxLimits) { l.Hold = 300 * time.Millisecond }))
		tx, _ := e.BeginTx(ctx)
		if err := tx.Lock(ctx, lockKeys("a")); err != nil {
			t.Fatal(err)
		}
		if err := tx.(storage.SettingsStore).SetSetting(ctx, "a", "1"); err != nil {
			t.Fatal(err)
		}
		at := time.Now()
		other, err := st.BeginTx(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := other.Lock(ctx, lockKeys("a")); err != nil {
			t.Fatal(err)
		}
		if err := other.(storage.SettingsStore).SetSetting(ctx, "a", "2"); err != nil {
			t.Fatal(err)
		}
		if err := other.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if d := time.Since(at); d > 2*time.Second {
			t.Errorf("boşqa yozuvçi %s kutdi", d)
		}
		if _, _, err := e.Setting(context.WithoutCancel(ctx), "a"); err == nil {
			t.Error("muddati tugagan tranzaksiyada sörov bajarildi")
		}
		var te *storage.TxTimeoutError
		if err := e.Commit(ctx); !errors.As(err, &te) || te.Waiting || !errors.Is(err, storage.ErrBusy) {
			t.Errorf("Commit: %v", err)
		}
		if te := e.Context(ctx); te.Err() == nil {
			t.Error("skript konteksti hali tirik")
		}
		wantSetting(t, st, "a", "2")
	})
}

// Ikki tranzaksiya bir-birini kutib qolsa baza birini bekor qiladi: u boşidan boşlanadigan xato bilan tugaydi.
func TestTxEngine_Deadlock(t *testing.T) {
	st := pgTxStore(t)
	ctx := context.Background()
	for _, k := range []string{"a", "b"} {
		if err := st.SetSetting(ctx, k, "0"); err != nil {
			t.Fatal(err)
		}
	}
	e := begin(t, st, &storage.TxPlan{})
	if err := e.SetSetting(ctx, "a", "1"); err != nil {
		t.Fatal(err)
	}
	other, err := st.BeginTx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = other.Rollback(ctx) }()
	os := other.(storage.SettingsStore)
	if err := os.SetSetting(ctx, "b", "2"); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- e.SetSetting(ctx, "b", "1") }()
	time.Sleep(300 * time.Millisecond) // biz avval kutamiz: baza aylanani birinçi kutgan tomonda tekşiradi va öşani bekor qiladi
	if err := os.SetSetting(ctx, "a", "2"); err != nil {
		t.Fatal(err)
	}
	if err := e.Why(<-done); !storage.TxRestartable(err) || !errors.Is(err, storage.ErrBusy) {
		t.Errorf("aylana: %v", err)
	}
}

// Taqiqlaş sanasi tekşiruvdan keyin özgargan bölsa tranzaksiya yozilmaydi, boşidan boşlanadi.
func TestTxEngine_LockDateChanged(t *testing.T) {
	st := pgTxStore(t)
	ctx := context.Background()
	wantSetting(t, st, storage.SettingLockDate, "")
	e := begin(t, st, &storage.TxPlan{})
	if _, _, err := e.Setting(ctx, storage.SettingLockDate); err != nil {
		t.Fatal(err)
	}
	if err := e.SetSetting(ctx, "a", "1"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetSetting(ctx, storage.SettingLockDate, "2026-12-01"); err != nil {
		t.Fatal(err)
	}
	if err := e.Commit(ctx); !errors.Is(err, storage.ErrTxRestart) {
		t.Errorf("Commit: %v", err)
	}
	e.Close()
	wantSetting(t, st, "a", "")
}

// Sana bir marta öqiladi, lekin tranzaksiyaning özi uni özgartirsa (davrni yopuvçi hujjat) - yangisi körinadi.
func TestTxEngine_LockDateOwnWrite(t *testing.T) {
	eachTxStore(t, func(t *testing.T, st txStore) {
		ctx := context.Background()
		wantSetting(t, st, storage.SettingLockDate, "")
		e := begin(t, st, &storage.TxPlan{})
		if v, found, err := e.Setting(ctx, storage.SettingLockDate); err != nil || v != "" || found {
			t.Fatal(v, found, err)
		}
		if err := e.SetSetting(ctx, storage.SettingLockDate, "2026-12-01"); err != nil {
			t.Fatal(err)
		}
		if v, _, err := e.Setting(ctx, storage.SettingLockDate); err != nil || v != "2026-12-01" {
			t.Errorf("öz yozuvi: %q %v", v, err)
		}
		if err := e.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		wantSetting(t, st, storage.SettingLockDate, "2026-12-01")
	})
}

// Belgi umumiy qulf ostida özgargan bölsa keyingi uriniş yolg'iz qulfni darhol oladi: umumiysini kötariş ikki tranzaksiyani
// bir-biriga tirab qöyardi. Ikkala hujjatning guruhi ham belgida qoladi.
func TestTxEngine_Sequence(t *testing.T) {
	eachTxStore(t, func(t *testing.T, st txStore) {
		ctx := context.Background()
		wantSetting(t, st, "a", "")
		day := func(d int) time.Time { return time.Date(2026, 1, d, 0, 0, 0, 0, time.UTC) }
		for i, reg := range []string{"A", "B", "A"} {
			e := begin(t, st, &storage.TxPlan{})
			e.DeferSequence([]storage.SequenceKey{{Register: reg, From: day(5 + i)}})
			if i == 0 {
				if m, err := storage.ReadSequence(ctx, st); err != nil || !m.From.IsZero() {
					t.Errorf("belgi Commit'dan oldin yozildi: %v %v", m, err)
				}
			}
			if err := e.Commit(ctx); err != nil {
				t.Fatal(err)
			}
		}
		m, err := storage.ReadSequence(ctx, st)
		if err != nil || !m.From.Equal(day(5)) || len(m.Keys) != 2 || !m.Keys[1].From.Equal(day(6)) {
			t.Errorf("belgi: %+v %v", m, err)
		}
	})
}

// COMMIT javobi kelmasa ham çaqiruvçi çeksiz kutmaydi va tranzaksiya raqamini oladi: yakuni şu bilan aniqlanadi.
func TestTxEngine_CommitReply(t *testing.T) {
	eachTxStore(t, func(t *testing.T, st txStore) {
		ctx := context.Background()
		for name, c := range map[string]struct {
			commit  func(ctx context.Context, tx storage.Tx) error
			written bool
		}{
			"yozildi, javob yöq": {func(ctx context.Context, tx storage.Tx) error {
				_ = tx.Commit(ctx)
				select {} // aloqa uzilgan: drayver çeksiz kutadi
			}, true},
			"yozilmadi": {func(ctx context.Context, tx storage.Tx) error {
				_ = tx.Rollback(ctx)
				return errors.New("aloqa uzildi")
			}, false},
		} {
			t.Run(name, func(t *testing.T) {
				if err := st.SetSetting(ctx, "a", ""); err != nil {
					t.Fatal(err)
				}
				plan := limits(st, func(l *storage.TxLimits) { l.Commit = 300 * time.Millisecond })
				plan.TestCommit = c.commit
				e := begin(t, st, plan)
				if err := e.SetSetting(ctx, "a", "1"); err != nil {
					t.Fatal(err)
				}
				at := time.Now()
				err := e.Commit(ctx)
				e.Close()
				var ce *storage.CommitError
				if !errors.As(err, &ce) || time.Since(at) > 2*time.Second {
					t.Fatalf("%v, %s", err, time.Since(at))
				}
				if ce.Pending != c.written { // javob bermagan COMMIT tugagan-tugamagani nomaʼlum, xato qaytargani esa tugagan
					t.Errorf("Pending: %v", ce.Pending)
				}
				if ts, ok := st.(storage.TxStatuser); ok {
					committed, running, known, err := ts.TxStatus(ctx, ce.TxID)
					if err != nil || !known || running || committed != c.written {
						t.Errorf("TxStatus: %v %v %v %v", committed, running, known, err)
					}
				}
				want := ""
				if c.written {
					want = "1"
				}
				wantSetting(t, st, "a", want)
			})
		}
	})
}

// Sozlamalarga birinçi murojaat uzilgan bölsa (sahifa yopilgan), keyingisi işlayveradi: avval xato eslab qolinib, dastur qayta
// işga tuşgunça heç narsa ötmasdi.
func TestSettings_FirstUseCancelled(t *testing.T) {
	eachTxStore(t, func(t *testing.T, st txStore) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, _, err := st.Setting(ctx, "a"); err == nil {
			t.Fatal("uzilgan sörov xato bermadi")
		}
		wantSetting(t, st, "a", "")
	})
}

// Qöriqlanadigan sozlama yozuvi Commit gaça xotirada: tranzaksiyaning özi yangisini köradi, boşqalar esa sozlamalar qulfini
// kutmaydi (AGENTS 86). Qulf Commit oldidan, hamma qator yozilgandan keyin olinadi.
func TestTxEngine_SettingsLockLast(t *testing.T) {
	st := pgTxStore(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	wantSetting(t, st, storage.SettingLockDate, "")
	e := begin(t, st, &storage.TxPlan{})
	tx, _ := e.BeginTx(ctx)
	if err := storage.GuardSettings(ctx, tx, true); err != nil {
		t.Fatal(err)
	}
	if err := storage.ClosePeriod(ctx, tx, "d1", time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if err := storage.ReopenPeriod(ctx, tx, "d1", ""); err != nil {
		t.Fatal(err)
	}
	if err := storage.ClosePeriod(ctx, tx, "d1", time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if day, prev, ok, err := storage.ClosedPeriod(ctx, tx, "d1"); day != "2026-02-28" || prev != "" || !ok || err != nil {
		t.Errorf("öz yozuvi: %q %q %v %v", day, prev, ok, err)
	}
	other, err := st.BeginTx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = other.Rollback(ctx) }()
	if err := storage.GuardSettings(ctx, other, false); err != nil {
		t.Fatalf("boşqa ötkaziş qulfni kutdi: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- e.Commit(ctx) }()
	select {
	case err := <-done:
		t.Fatalf("Commit yolg'iz qulfsiz yozdi: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	// Commit yolg'iz qulfni birdan söraydi: umumiysini olib, keyin kötarsa, ikki şunday tahrir bir-birini kutib qolardi.
	var held int
	if err := st.(*postgres.Engine).DB().QueryRow("SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND granted AND database = (SELECT oid FROM pg_database WHERE datname = current_database())").Scan(&held); err != nil || held != 1 {
		t.Errorf("olingan qulflar: %d %v, kutilgan 1", held, err)
	}
	_ = other.Rollback(ctx)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	wantSetting(t, st, storage.SettingLockDate, "2026-02-28")
	wantSetting(t, st, "period_close:d1", "2026-02-28|")
}

// Öqilgan qöriqlanadigan sozlamalarning hammasi qulf ostida solişturiladi, faqat taqiqlaş sanasi emas.
func TestTxEngine_GuardedSettingChanged(t *testing.T) {
	st := pgTxStore(t)
	ctx := context.Background()
	wantSetting(t, st, "a", "")
	for _, key := range []string{storage.SettingSequenceFrom, "period_close:d1", storage.SettingRoleLocks} {
		e := begin(t, st, &storage.TxPlan{})
		if _, _, err := e.Setting(ctx, key); err != nil {
			t.Fatal(err)
		}
		if err := e.SetSetting(ctx, storage.SettingLockDate, "2026-01-31"); err != nil {
			t.Fatal(err)
		}
		if err := st.SetSetting(ctx, key, "yangi"); err != nil {
			t.Fatal(err)
		}
		if err := e.Commit(ctx); !errors.Is(err, storage.ErrTxRestart) {
			t.Errorf("%s: Commit: %v", key, err)
		}
		e.Close()
		wantSetting(t, st, storage.SettingLockDate, "")
	}
}

// guardHook - sozlamalar qulfidan oldin before ni bir marta bajaradigan tranzaksiya.
type guardHook struct {
	storage.Tx
	storage.SettingsStore
	before func()
}

func (g *guardHook) GuardSettings(ctx context.Context, exclusive bool) error {
	if g.before != nil {
		g.before()
		g.before = nil
	}
	return storage.GuardSettings(ctx, g.Tx, exclusive)
}

// Belgi qulfsiz qaralganda yetarli edi, umumiy qulfni kutgunça esa qayta ötkaziş uni oldi: qulfni kötariş mumkin emas, amal
// boşidan boşlanadi va endi yolg'iz qulf oladi. Aks holda keyingi hujjatlar eskirgani aytilmay qolardi.
func TestLockSettings_MarkMovedMeanwhile(t *testing.T) {
	eachTxStore(t, func(t *testing.T, st txStore) {
		if _, ok := st.(*sqlite.Engine); ok {
			t.Skip("SQLite: yozuvçi bitta, belgi tranzaksiya oçiqligida özgarmaydi")
		}
		ctx := t.Context()
		at := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
		keys := []storage.SequenceKey{{Register: "A", From: at}}
		if err := storage.SetSequence(ctx, st, storage.SequenceMark{From: at, Keys: keys}); err != nil {
			t.Fatal(err)
		}
		exclusive := false
		attempt := func(before func()) error {
			tx, err := st.BeginTx(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			mark, err := storage.LockSettings(ctx, &guardHook{Tx: tx, SettingsStore: tx.(storage.SettingsStore), before: before}, keys, &exclusive)
			if err != nil {
				t.Fatal(err)
			}
			if err := mark(); err != nil {
				return err
			}
			return tx.Commit(ctx)
		}
		err := attempt(func() {
			if err := storage.SetSequence(ctx, st, storage.SequenceMark{}); err != nil {
				t.Error(err)
			}
		})
		if !errors.Is(err, storage.ErrTxRestart) || !exclusive {
			t.Fatalf("qaytadan boşlaniş kerak edi: %v, yolg'iz qulf %v", err, exclusive)
		}
		if err := attempt(nil); err != nil {
			t.Fatal(err)
		}
		if m, err := storage.ReadSequence(ctx, st); err != nil || !m.From.Equal(at) || len(m.Keys) != 1 {
			t.Fatalf("belgi yozilmadi: %+v %v", m, err)
		}
	})
}
