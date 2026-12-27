package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/storage"
)

// Band baza neytral xatoga aylanadi (2026-12-27 sinovi): boşqa jarayon yoziş qulfini uşlab turganda ikkinçi yozuvçi
// busy_timeout (5 s) dan keyin storage.ErrBusy oladi - xom "database is locked (SQLITE_BUSY)" emas. API uni 503
// "busy" qilib qaytaradi (api/response.go), mijoz sörovni qaytariş mumkinligini biladi.
func TestBusyIsNeutralError(t *testing.T) {
	if testing.Short() {
		t.Skip("5 soniya kutadi")
	}
	path := filepath.Join(testutil.TempDir(t), "busy.db")
	first, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := Open(path) // boşqa jarayon örnida: alohida ulanişlar puli
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	ctx := context.Background()
	tx, err := first.BeginTx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tx2, err := second.BeginTx(ctx)
	if err == nil {
		_ = tx2.Rollback(ctx)
		t.Fatal("ikkinçi yozuvçi qulf band bölgani holda boşlandi")
	}
	if !errors.Is(err, storage.ErrBusy) {
		t.Fatalf("storage.ErrBusy kutilgan, olingan: %v", err)
	}
}
