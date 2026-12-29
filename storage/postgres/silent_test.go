package postgres

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"net"
	"net/url"
	"os"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lib/pq"

	"github.com/Debetuz/irmoqdev/storage"
)

// mutedConn - jim tarmoq: yozilgani yöqoladi, öqiş soket yopilgunça kutadi.
type mutedConn struct {
	net.Conn
	mute   *atomic.Bool
	closed chan struct{}
	once   sync.Once
}

func (m *mutedConn) Read(b []byte) (int, error) {
	n, err := 0, error(nil)
	if !m.mute.Load() {
		n, err = m.Conn.Read(b)
	}
	if m.mute.Load() {
		<-m.closed
		return 0, net.ErrClosed
	}
	return n, err
}

func (m *mutedConn) Write(b []byte) (int, error) {
	if m.mute.Load() {
		return len(b), nil
	}
	return m.Conn.Write(b)
}

func (m *mutedConn) Close() error {
	m.once.Do(func() { close(m.closed) })
	return m.Conn.Close()
}

const (
	testGrace  = 200 * time.Millisecond
	testCommit = 500 * time.Millisecond
)

// silentDB - bitta ulanişli pul; mute tarmoqni jim qiladi.
func silentDB(t *testing.T, params map[string]string) (*sql.DB, *atomic.Bool) {
	t.Helper()
	dsn := os.Getenv("IRMOQ_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("IRMOQ_TEST_DATABASE_URL yöq")
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	for k, v := range params {
		q.Set(k, v)
	}
	u.RawQuery = q.Encode()
	c, err := newConnector(u.String())
	if err != nil {
		t.Fatal(err)
	}
	mute, dial := &atomic.Bool{}, c.dial
	c.silent, c.commit = testGrace, testCommit
	c.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		conn, err := dial(ctx, network, address)
		if err != nil {
			return nil, err
		}
		return &mutedConn{Conn: conn, mute: mute, closed: make(chan struct{})}, nil
	}
	db := sql.OpenDB(c)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { mute.Store(false); _ = db.Close() })
	return db, mute
}

func pid(t *testing.T, db *sql.DB) (n int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := db.QueryRowContext(ctx, "SELECT pg_backend_pid()").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Tarmoq jim: kontekst tugagaç amal silent (COMMIT - commit) ortidan xato bilan qaytadi va yagona ulaniş boşaydi.
func TestSilentNetwork(t *testing.T) {
	const deadline = 150 * time.Millisecond
	begin := func(ctx context.Context, db *sql.DB) *sql.Tx {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		return tx
	}
	for name, tc := range map[string]struct {
		grace time.Duration
		op    func(ctx context.Context, db *sql.DB, silence func()) error
	}{
		"ulaniş": {0, func(ctx context.Context, db *sql.DB, silence func()) error {
			db.SetMaxIdleConns(0) // tayyor ulaniş yopiladi, yangisi jim tarmoqda oçiladi
			silence()
			return db.PingContext(ctx)
		}},
		"ping": {testGrace, func(ctx context.Context, db *sql.DB, silence func()) error {
			silence()
			return db.PingContext(ctx)
		}},
		"exec": {testGrace, func(ctx context.Context, db *sql.DB, silence func()) error {
			silence()
			_, err := db.ExecContext(ctx, "SELECT 1")
			return err
		}},
		"sörov": {testGrace, func(ctx context.Context, db *sql.DB, silence func()) error {
			silence()
			var n int
			return db.QueryRowContext(ctx, "SELECT $1::int", 1).Scan(&n)
		}},
		"natijani öqiş": {testGrace, func(ctx context.Context, db *sql.DB, silence func()) error {
			rows, err := db.QueryContext(ctx, "SELECT repeat('x', 1000) FROM generate_series(1, 200000)")
			if err != nil {
				return err
			}
			defer rows.Close()
			for silence(); rows.Next(); {
			}
			return rows.Err()
		}},
		"prepare": {testGrace, func(ctx context.Context, db *sql.DB, silence func()) error {
			silence()
			_, err := db.PrepareContext(ctx, "SELECT 1")
			return err
		}},
		"begin": {testGrace, func(ctx context.Context, db *sql.DB, silence func()) error {
			silence()
			_, err := db.BeginTx(ctx, nil)
			return err
		}},
		"tranzaksiya içida": {testGrace, func(ctx context.Context, db *sql.DB, silence func()) error {
			tx := begin(ctx, db)
			defer tx.Rollback()
			silence()
			_, err := tx.Exec("SELECT 1") // öz konteksti yöq: tranzaksiyaniki yetarli
			return err
		}},
		"copy": {testGrace, func(ctx context.Context, db *sql.DB, silence func()) error {
			tx := begin(ctx, db)
			defer tx.Rollback()
			if _, err := tx.Exec("CREATE TEMP TABLE jim (a int) ON COMMIT DROP"); err != nil {
				return err
			}
			stmt, err := tx.Prepare(pq.CopyIn("jim", "a"))
			if err != nil {
				return err
			}
			defer stmt.Close()
			if _, err := stmt.Exec(1); err != nil {
				return err
			}
			silence()
			_, err = stmt.Exec()
			return err
		}},
		"rollback": {testGrace, func(ctx context.Context, db *sql.DB, silence func()) error {
			tx := begin(ctx, db)
			silence()
			return tx.Rollback()
		}},
		"commit": {testCommit, func(ctx context.Context, db *sql.DB, silence func()) error {
			tx := begin(ctx, db)
			silence()
			return tx.Commit()
		}},
	} {
		t.Run(name, func(t *testing.T) {
			db, mute := silentDB(t, nil)
			was := pid(t, db)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var from time.Time
			done := make(chan error, 1)
			go func() {
				done <- tc.op(ctx, db, func() { mute.Store(true); from = time.Now(); time.AfterFunc(deadline, cancel) })
			}()
			select {
			case err := <-done:
				if took := time.Since(from); err == nil || took < deadline || took > deadline+tc.grace+400*time.Millisecond {
					t.Errorf("%v da qaytdi: %v", took, err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("qaytmadi")
			}
			for until := time.Now().Add(testGrace + time.Second); db.Stats().InUse > 0; time.Sleep(5 * time.Millisecond) {
				if time.Now().After(until) {
					t.Fatal("puldagi ulaniş boşamadi")
				}
			}
			mute.Store(false)
			if now := pid(t, db); now == was {
				t.Error("jim qolgan ulaniş pulga qaytgan")
			}
		})
	}
}

// Sog'lom tarmoqda ulanişga tegilmaydi: tugagan amalning konteksti keyin bekor bölsa ham (HTTP sörovi tugadi) öşa ulaniş işlaydi.
func TestSilentNetwork_HealthyKept(t *testing.T) {
	db, _ := silentDB(t, nil)
	was := pid(t, db)
	ctx, cancel := context.WithCancel(t.Context())
	var n int
	if err := db.QueryRowContext(ctx, "SELECT $1::int", 1).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "SELECT 1"); err != nil {
		t.Fatal(err)
	}
	for _, end := range []func(*sql.Tx) error{(*sql.Tx).Commit, (*sql.Tx).Rollback} {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ExecContext(ctx, "SELECT 1"); err != nil {
			t.Fatal(err)
		}
		if err := end(tx); err != nil {
			t.Fatal(err)
		}
	}
	// Tranzaksiya oçiq, uning bitta sörovining konteksti tugadi.
	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRowContext(ctx, "SELECT 1").Scan(&n); err != nil {
		t.Fatal(err)
	}
	cancel()
	time.Sleep(testCommit + 200*time.Millisecond)
	if err := tx.QueryRow("SELECT 1").Scan(&n); err != nil {
		t.Errorf("tranzaksiya uzildi: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Error(err)
	}
	if now := pid(t, db); now != was {
		t.Errorf("ulaniş almaşgan: %d -> %d", was, now)
	}
}

// Sekin sörov bekor qilinsa bazaning özi javob beradi: soket kutilmasdan yopilmaydi, xato - bekor qiliş.
func TestSilentNetwork_CancelAnswered(t *testing.T) {
	db, _ := silentDB(t, nil)
	if err := db.PingContext(t.Context()); err != nil { // ulaniş oçilişi muddatga kirmasin
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	_, err := db.ExecContext(ctx, "SELECT pg_sleep(10)")
	if pe := (*pq.Error)(nil); !errors.As(err, &pe) || pe.Code.Name() != "query_canceled" {
		t.Errorf("%v", err)
	}
}

func setting(t *testing.T, q interface{ QueryRow(string, ...any) *sql.Row }, name string) (v string) {
	t.Helper()
	if err := q.QueryRow("SELECT current_setting($1)", name).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

// Bazadagi muddatlar: har ulanişda 1 daqiqa, tahrir tranzaksiyasida undan qisqa. DSN'da berilgani uzaytirilmaydi.
func TestSilentNetwork_ServerLimits(t *testing.T) {
	const idle, stmt = "idle_in_transaction_session_timeout", "statement_timeout"
	for name, tc := range map[string]struct {
		params                   map[string]string
		idle, stmt, inIdle, inSt string
	}{
		"standart":     {nil, "1min", "0", "20s", "20s"},
		"DSN qisqa":    {map[string]string{idle: "5000", stmt: "7000"}, "5s", "7s", "5s", "7s"},
		"DSN uzunroq":  {map[string]string{idle: "3600000", stmt: "3600000"}, "1h", "1h", "20s", "20s"},
		"DSN aralaş":   {map[string]string{stmt: "19999"}, "1min", "19999ms", "20s", "19999ms"},
		"DSN çeklamas": {map[string]string{idle: "0", stmt: "0"}, "1min", "0", "20s", "20s"},
	} {
		t.Run(name, func(t *testing.T) {
			db, _ := silentDB(t, tc.params)
			check := func(what string, q interface{ QueryRow(string, ...any) *sql.Row }, i, s string) {
				t.Helper()
				if gi, gs := setting(t, q, idle), setting(t, q, stmt); gi != i || gs != s {
					t.Errorf("%s: %s, %s; kutilgan %s, %s", what, gi, gs, i, s)
				}
			}
			check("ulaniş", db, tc.idle, tc.stmt)
			tx, err := NewEngine(db).BeginTx(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if err := tx.(storage.TxBounder).Bound(t.Context(), 20*time.Second); err != nil {
				t.Fatal(err)
			}
			check("tranzaksiya", tx.(*pgTx).tx, tc.inIdle, tc.inSt)
			if err := tx.Commit(t.Context()); err != nil {
				t.Fatal(err)
			}
			check("undan keyin", db, tc.idle, tc.stmt)
		})
	}
}

// Qobiq drayverning database/sql qaraydigan imkoniyatlarini yaşirmaydi: lib/pq yangilansa va yangisi qöşilsa şu test aytadi.
func TestGuarded_KeepsDriverFeatures(t *testing.T) {
	testDB(t) // PostgreSQL yöq bölsa ötkazib yuboradi
	c, err := newConnector(os.Getenv("IRMOQ_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	conn, err := c.Connect(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	g := conn.(*guardedConn)
	rows, err := g.QueryContext(t.Context(), "SELECT 1", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	same := func(raw, wrapped any, kinds ...reflect.Type) {
		for _, k := range kinds {
			if reflect.TypeOf(raw).Implements(k) != reflect.TypeOf(wrapped).Implements(k) {
				t.Errorf("%v: drayverda %v, qobiqda %v", k, reflect.TypeOf(raw).Implements(k), reflect.TypeOf(wrapped).Implements(k))
			}
		}
	}
	same(g.pqConn, g, reflect.TypeFor[driver.ConnBeginTx](), reflect.TypeFor[driver.ConnPrepareContext](), reflect.TypeFor[driver.ExecerContext](),
		reflect.TypeFor[driver.QueryerContext](), reflect.TypeFor[driver.Pinger](), reflect.TypeFor[driver.SessionResetter](),
		reflect.TypeFor[driver.Validator](), reflect.TypeFor[driver.NamedValueChecker]())
	same(rows.(*guardedRows).pqRows, rows, reflect.TypeFor[driver.RowsNextResultSet](), reflect.TypeFor[driver.RowsColumnTypeDatabaseTypeName](),
		reflect.TypeFor[driver.RowsColumnTypeLength](), reflect.TypeFor[driver.RowsColumnTypeNullable](),
		reflect.TypeFor[driver.RowsColumnTypePrecisionScale](), reflect.TypeFor[driver.RowsColumnTypeScanType]())
}

// Bound muddatini baza bajaradi: uzoq sörov ham, buyruqsiz turgan tranzaksiya ham tugaydi va qulf boşaydi.
func TestSilentNetwork_BoundEnds(t *testing.T) {
	for name, stay := range map[string]func(tx *sql.Tx){
		"sörov":     func(tx *sql.Tx) { _, _ = tx.Exec("SELECT pg_sleep(5)") },
		"buyruqsiz": func(*sql.Tx) { time.Sleep(700 * time.Millisecond) },
	} {
		t.Run(name, func(t *testing.T) {
			db, _ := silentDB(t, nil)
			tx, err := NewEngine(db).BeginTx(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(t.Context())
			if err := tx.(storage.TxBounder).Bound(t.Context(), 300*time.Millisecond); err != nil {
				t.Fatal(err)
			}
			key := storage.LockKey{Register: "jim", Key: storage.BalanceKey{Dims: map[string]any{"a": "1"}}}
			if err := tx.Lock(t.Context(), []storage.LockKey{key}); err != nil {
				t.Fatal(err)
			}
			from := time.Now()
			stay(tx.(*pgTx).tx)
			other, err := NewEngine(testDB(t)).BeginTx(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer other.Rollback(t.Context())
			if busy, err := other.(storage.TxLocker).TryLock(t.Context(), []storage.LockKey{key}); err != nil || len(busy) > 0 {
				t.Errorf("qulf boşamadi: %v %v", busy, err)
			}
			if took := time.Since(from); took > 2*time.Second {
				t.Errorf("%v kutildi", took)
			}
		})
	}
}
