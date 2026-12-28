package postgres

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/lib/pq"
)

// Tarmoq jim qolsa (ulaniş oçiq, lekin javob kelmaydi) ikki tomon ham bir-birini çeksiz kutadi (O34):
//   - lib/pq kontekst bekor bölganda bazaga "töxta" xabarini yuboradi, özi esa öşa ulanişda javobni öqişda qoladi. Şu fayl
//     drayverni örab, javobni yana silentGrace kutadi va soketni yopadi: sörov xato bilan qaytadi, puldagi örin boşaydi;
//   - baza ölik ulanişning tranzaksiyasini va qulflarini TCP keepalive gaça uşlaydi (Linux'da standart 2 soat). Şuning uçun
//     har ulanişga idle_in_transaction_session_timeout qöyiladi, tahrirga esa undan qisqa muddat (pgTx.Bound).

const (
	silentGrace  = 2 * time.Second  // "töxta" xabaridan keyin: sog'lom tarmoqda javob millisekundlarda keladi
	commitGrace  = 10 * time.Second // COMMIT yuborilgan: javobi qimmatroq, usiz yozilgan-yozilmagani nomaʼlum
	connectWait  = 30 * time.Second // ulaniş va kiriş, DSN'dagi connect_timeout bundan qisqa bölişi mumkin
	idleInTxWait = time.Minute      // tranzaksiya oçiq, dastur esa buyruq yubormayapti
)

// OpenDB - dsn böyiça *sql.DB. Ulaniş birinçi sörovda oçiladi.
func OpenDB(dsn string) (*sql.DB, error) {
	c, err := newConnector(dsn)
	if err != nil {
		return nil, err
	}
	return sql.OpenDB(c), nil
}

type connector struct {
	*pq.Connector
	dial                    func(ctx context.Context, network, address string) (net.Conn, error)
	connect, silent, commit time.Duration
}

func newConnector(dsn string) (*connector, error) {
	pc, err := pq.NewConnector(dsn)
	if err != nil {
		return nil, err
	}
	c := &connector{Connector: pc, dial: (&net.Dialer{}).DialContext, connect: connectWait, silent: silentGrace, commit: commitGrace}
	pc.Dialer(dialer{c})
	return c, nil
}

// socket - Connect oçgan ulanişning soketi; drayver uni bermaydi, şuning uçun kontekst orqali olinadi.
type socket struct {
	mu     sync.Mutex
	conn   net.Conn
	closed bool
}

type socketKey struct{}

func (s *socket) set(c net.Conn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn = c; s.closed {
		_ = c.Close()
	}
}

func (s *socket) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed = true; s.conn != nil {
		_ = s.conn.Close()
	}
}

type dialer struct{ c *connector }

func (d dialer) Dial(network, address string) (net.Conn, error) {
	return d.DialContext(context.Background(), network, address)
}

func (d dialer) DialTimeout(network, address string, timeout time.Duration) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return d.DialContext(ctx, network, address)
}

func (d dialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	conn, err := d.c.dial(ctx, network, address)
	if err != nil {
		return nil, err
	}
	if s, ok := ctx.Value(socketKey{}).(*socket); ok {
		s.set(conn)
		return conn, nil
	}
	// Drayverning "töxta" xabari uçun alohida ulanişi: u baza yopişini muddatsiz kutadi.
	return conn, conn.SetDeadline(time.Now().Add(d.c.connect))
}

// Connect - driver.Connector. Muddat yoki bekor bölgan kontekst kiriş (parol, TLS) paytida ham işlaydi: drayver kontekstga
// faqat TCP ulanişda qaraydi.
func (c *connector) Connect(ctx context.Context) (driver.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, c.connect)
	defer cancel()
	s := &socket{}
	stop := context.AfterFunc(ctx, s.close)
	defer stop()
	raw, err := c.Connector.Connect(context.WithValue(ctx, socketKey{}, s))
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	pc, ok := raw.(pqConn)
	if !ok {
		_ = raw.Close()
		return nil, fmt.Errorf("lib/pq ulanişi kutilgan imkoniyatlarsiz: %T", raw)
	}
	// DSN'da yoki bazada berilgan muddat ustun; 0 (çeklanmagan) esa almaştiriladi.
	_, err = pc.ExecContext(ctx, fmt.Sprintf("SELECT set_config(n, '%dms', false) FROM (VALUES ('idle_in_transaction_session_timeout')) AS v(n) WHERE current_setting(n) = '0'", idleInTxWait.Milliseconds()), nil)
	if err == nil && !stop() {
		err = ctx.Err()
	}
	if err != nil {
		_ = pc.Close()
		return nil, err
	}
	return &guardedConn{pqConn: pc, c: c, socket: s}, nil
}

// pqConn, pqRows - drayver ulanişi va natijasining database/sql işlatadigan hamma imkoniyati: qobiqda ham bor
// (TestGuarded_KeepsDriverFeatures).
type pqConn interface {
	driver.Conn
	driver.ConnBeginTx
	driver.ConnPrepareContext
	driver.ExecerContext
	driver.Pinger
	driver.QueryerContext
	driver.SessionResetter
	driver.Validator
}

type pqRows interface {
	driver.RowsNextResultSet
	driver.RowsColumnTypeDatabaseTypeName
	driver.RowsColumnTypeLength
	driver.RowsColumnTypePrecisionScale
	driver.RowsColumnTypeScanType
}

type guardedConn struct {
	pqConn
	c      *connector
	socket *socket
}

// watch - ctx bekor bölganidan keyin stop grace içida kelmasa soket yopiladi. Bunday ulanişni drayver ham yaroqsiz deb
// belgilaydi, u pulga qaytmaydi.
func (g *guardedConn) watch(ctx context.Context, grace time.Duration) (stop func()) {
	if ctx.Done() == nil {
		return func() {}
	}
	done := make(chan struct{})
	off := context.AfterFunc(ctx, func() {
		t := time.NewTimer(grace)
		defer t.Stop()
		select {
		case <-done:
		case <-t.C:
			g.socket.close()
		}
	})
	return sync.OnceFunc(func() { off(); close(done) })
}

func (g *guardedConn) Ping(ctx context.Context) error {
	defer g.watch(ctx, g.c.silent)()
	return g.pqConn.Ping(ctx)
}

// PrepareContext - tayyorlangan sörovning özi alohida kuzatilmaydi: platforma uni faqat tranzaksiyada işlatadi (COPY), u yerda
// kuzatuv BeginTx'dan.
func (g *guardedConn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	defer g.watch(ctx, g.c.silent)()
	return g.pqConn.PrepareContext(ctx, query)
}

func (g *guardedConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	defer g.watch(ctx, g.c.silent)()
	return g.pqConn.ExecContext(ctx, query, args)
}

func (g *guardedConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	stop := g.watch(ctx, g.c.silent)
	raw, err := g.pqConn.QueryContext(ctx, query, args)
	if err != nil {
		stop()
		return nil, err
	}
	rows, ok := raw.(pqRows)
	if !ok {
		stop()
		return nil, errors.Join(fmt.Errorf("lib/pq natijasi kutilgan imkoniyatlarsiz: %T", raw), raw.Close())
	}
	return &guardedRows{pqRows: rows, stop: stop}, nil
}

type guardedRows struct {
	pqRows
	stop func()
}

func (r *guardedRows) Close() error {
	defer r.stop()
	return r.pqRows.Close()
}

func (g *guardedConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	stop := g.watch(ctx, g.c.silent)
	tx, err := g.pqConn.BeginTx(ctx, opts)
	if err != nil {
		stop()
		return nil, err
	}
	return &guardedTx{Tx: tx, g: g, ctx: ctx, stop: stop}, nil
}

type guardedTx struct {
	driver.Tx
	g    *guardedConn
	ctx  context.Context
	stop func()
}

func (t *guardedTx) Commit() error {
	t.stop()
	defer t.g.watch(t.ctx, t.g.c.commit)()
	return t.Tx.Commit()
}

func (t *guardedTx) Rollback() error {
	defer t.stop()
	return t.Tx.Rollback()
}
