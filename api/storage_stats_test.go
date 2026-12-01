package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// statsStore — storage.StatsProvider'ni amalga oshiruvchi soxta Engine (faqat Stats chaqiriladi).
type statsStore struct {
	storage.Engine
	stats storage.StorageStats
	calls int
}

func (s *statsStore) Stats(context.Context) (storage.StorageStats, error) {
	s.calls++
	return s.stats, nil
}

func TestStorageEndpoint_AdviceAndCache(t *testing.T) {
	store := &statsStore{stats: storage.StorageStats{Backend: "sqlite", SizeBytes: 3 << 30, MovementRows: storage.SQLiteNoticeRows + 5}}
	srv := NewServer(demoSchema(t), store)
	now := time.Date(2026, 9, 19, 12, 0, 0, 0, time.UTC)
	srv.Now = func() time.Time { return now }
	ts := httptest.NewServer(srv.Routes())
	defer ts.Close()

	get := func() map[string]any {
		t.Helper()
		resp, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/storage", nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("/storage: %d %v", resp.StatusCode, body)
		}
		return body
	}
	b := get()
	if b["advice"] != storage.AdviceNotice || b["backend"] != "sqlite" || b["movement_rows"].(float64) != float64(storage.SQLiteNoticeRows+5) ||
		b["move_rows"].(float64) != float64(storage.SQLiteMoveRows) {
		t.Fatalf("javob: %v", b)
	}

	// TTL ichida qayta o'lchanmaydi; undan keyin — yangi qiymat.
	store.stats.MovementRows = storage.SQLiteMoveRows
	get()
	if store.calls != 1 {
		t.Errorf("kesh ishlamadi: Stats %d marta chaqirildi", store.calls)
	}
	now = now.Add(statsTTL + time.Second)
	if b := get(); b["advice"] != storage.AdviceMove || store.calls != 2 {
		t.Errorf("TTL'dan keyin yangi o'lchov kutilgandi: %v (calls=%d)", b, store.calls)
	}
}

// StatsProvider'siz backend (masalan test fake'i) — ogohlantirishsiz "ok".
func TestStorageEndpoint_NoProvider(t *testing.T) {
	srv := NewServer(demoSchema(t), nil)
	ts := httptest.NewServer(srv.Routes())
	defer ts.Close()
	resp, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/storage", nil)
	if resp.StatusCode != http.StatusOK || body["advice"] != storage.AdviceOK {
		t.Fatalf("%d %v", resp.StatusCode, body)
	}
}

// Haqiqiy SQLite bazasi: kichik demo baza ogohlantirish bermaydi, hajm o'lchanadi.
func TestSQLite_StorageEndpoint(t *testing.T) {
	ts := testServerSQLiteDemo(t, fixedNow)
	resp, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/storage", nil)
	if resp.StatusCode != http.StatusOK || body["backend"] != "sqlite" || body["advice"] != storage.AdviceOK || body["size_bytes"].(float64) <= 0 {
		t.Fatalf("%d %v", resp.StatusCode, body)
	}
}
