package postgres

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"net"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Debetuz/irmoqdev/storage"
)

// commitProxy - PostgreSQL oldidagi vositaçi: qurollangan bölsa (armed) COMMIT ni yo yetkazib, javobini yutadi (deliver), yo
// yetkazmasdan ulanişni uzadi. down - keyingi ulanişlar ham ötmaydi (server butunlay uzilgan). lost - server tranzaksiyani bekor
// qilgan, mijoz esa javobni hali kutayotgan paytda çaqiriladi.
type commitProxy struct {
	armed, deliver, down atomic.Bool
	lost                 func()
}

func (p *commitProxy) open(t *testing.T) *sql.DB {
	t.Helper()
	u, err := url.Parse(os.Getenv("IRMOQ_TEST_DATABASE_URL"))
	if err != nil || u.Host == "" {
		t.Skip("IRMOQ_TEST_DATABASE_URL URL körinişida emas")
	}
	target := u.Host
	if u.Port() == "" {
		target = net.JoinHostPort(u.Hostname(), "5432")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go p.serve(c, target)
		}
	}()
	u.Host = ln.Addr().String()
	db, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func (p *commitProxy) serve(client net.Conn, target string) {
	defer client.Close()
	if p.down.Load() {
		return
	}
	server, err := net.Dial("tcp", target)
	if err != nil {
		return
	}
	defer server.Close()
	var swallow, held atomic.Bool
	go func() { // server -> mijoz
		defer func() {
			if !held.Load() {
				_ = client.Close()
			}
		}()
		buf := make([]byte, 32<<10)
		for {
			n, err := server.Read(buf)
			if err != nil || swallow.Load() { // COMMIT bajarildi, javobi yöqoldi
				return
			}
			if _, err := client.Write(buf[:n]); err != nil {
				return
			}
		}
	}()
	buf := make([]byte, 32<<10)
	for {
		n, err := client.Read(buf)
		if err != nil {
			return
		}
		if bytes.Contains(buf[:n], []byte("COMMIT\x00")) && p.armed.CompareAndSwap(true, false) {
			if !p.deliver.Load() {
				if p.lost != nil {
					held.Store(true)
					_ = server.Close()
					p.lost()
				}
				return
			}
			swallow.Store(true)
		}
		if _, err := server.Write(buf[:n]); err != nil {
			return
		}
	}
}

// COMMIT javobi yöqolsa migratsiya saqlangan-saqlanmagani bazadan bilinadi: "heç narsa saqlanmadi" deyilib, eski reyestr yangi
// tuzilmada işlab qolmasin.
func TestIntegration_MigrateSchema_LostCommitReply(t *testing.T) {
	direct, ctx := testDB(t), context.Background()
	schema := func(col string) string {
		return "kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 40}\n  - {name: " + col + ", id: n1, type: string, length: 40, optional: true}\n"
	}
	prepare := func() {
		t.Helper()
		emptyDB(t, direct)
		if _, err := MigrateSchema(ctx, direct, migSchema(t, schema("note")), false); err != nil {
			t.Fatal(err)
		}
	}
	has := func(col string) bool {
		t.Helper()
		var ok bool
		if err := direct.QueryRow("SELECT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'catalog_items' AND column_name = $1)", col).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		return ok
	}

	prepare()
	p := &commitProxy{}
	db := p.open(t)
	p.deliver.Store(true)
	p.armed.Store(true)
	changes, err := MigrateSchema(ctx, db, migSchema(t, schema("remark")), false)
	if err != nil || len(changes) != 1 {
		t.Errorf("saqlangan migratsiya xato deb qaytdi: %v %v", changes, err)
	}
	if p.armed.Load() || !has("remark") {
		t.Errorf("test şarti bajarilmadi: remark=%v", has("remark"))
	}

	prepare()
	p.deliver.Store(false)
	p.armed.Store(true)
	if _, err = MigrateSchema(ctx, db, migSchema(t, schema("remark")), false); err == nil || errors.Is(err, storage.ErrCommitUnknown) {
		t.Errorf("yetib bormagan COMMIT: %v", err)
	}
	if has("remark") {
		t.Error("yetib bormagan COMMIT bajarilgan")
	}
}

// Baza uzilib qolsa natija nomaʼlum: "heç narsa saqlanmadi" deyilmaydi.
func TestIntegration_MigrateSchema_CommitUnknown(t *testing.T) {
	direct, ctx := testDB(t), context.Background()
	emptyDB(t, direct)
	defer func(n int) { commitChecks = n }(commitChecks)
	commitChecks = 2
	p := &commitProxy{}
	db := p.open(t)
	if err := db.Ping(); err != nil {
		t.Fatal(err)
	}
	p.deliver.Store(true)
	p.armed.Store(true)
	p.down.Store(true)
	_, err := MigrateSchema(ctx, db, migSchema(t, "kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 40}\n"), false)
	if !errors.Is(err, storage.ErrCommitUnknown) || !strings.Contains(err.Error(), "nomaʼlum") {
		t.Errorf("%v", err)
	}
}
