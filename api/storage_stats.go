package api

import (
	"context"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// Baza hajmi va "serverga o'tish vaqti" ogohlantirishi (2026-09-19).
// GET /api/v1/storage — backend, hajm, harakatlar soni va daraja (ok | notice | move). Backend
// storage.StatsProvider'ni amalga oshirmasa (masalan test fake'i) — daraja "ok", hajm yo'q.
// Hisoblash (SQLite'da jadvallarni sanash) qimmat bo'lishi mumkin — natija statsTTL davomida keshlanadi.

const statsTTL = 10 * time.Minute

// storageStatsState — Server ichidagi kesh (Server'ning nol qiymati ishlaydi).
type storageStatsState struct {
	mu   sync.Mutex
	at   time.Time
	resp storageStatsResponse
	ok   bool
}

type storageStatsResponse struct {
	Backend      string `json:"backend,omitempty"`
	SizeBytes    int64  `json:"size_bytes"`
	MovementRows int64  `json:"movement_rows"`
	Advice       string `json:"advice"`
	// Chegaralar — UI matnida "N dan oshsa" deb ko'rsatish uchun (faqat SQLite).
	NoticeRows int64 `json:"notice_rows,omitempty"`
	MoveRows   int64 `json:"move_rows,omitempty"`
}

// storageStats — keshlangan (yoki yangi) o'lchov.
func (s *Server) storageStats(ctx context.Context) storageStatsResponse {
	st := &s.statsState
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.ok && s.now().Sub(st.at) < statsTTL {
		return st.resp
	}
	resp := storageStatsResponse{Advice: storage.AdviceOK}
	if p, ok := s.Store.(storage.StatsProvider); ok {
		if stats, err := p.Stats(ctx); err == nil {
			resp.Backend = stats.Backend
			resp.SizeBytes = stats.SizeBytes
			resp.MovementRows = stats.MovementRows
			resp.Advice = storage.Assess(stats).Level
			if stats.Backend == "sqlite" {
				resp.NoticeRows, resp.MoveRows = storage.SQLiteNoticeRows, storage.SQLiteMoveRows
			}
		} else {
			log.Printf("api: baza hajmini o'lchab bo'lmadi: %v", err)
			return resp // keshlanmaydi — keyingi so'rovda qayta uriniladi
		}
	}
	st.resp, st.at, st.ok = resp, s.now(), true
	return resp
}

// GET /api/v1/storage
func (s *Server) handleStorage(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.storageStats(r.Context()))
}

// LogStorageAdvice — ishga tushishda bir marta: hajm katta bo'lsa konsolga ogohlantirish yozadi.
func (s *Server) LogStorageAdvice() {
	st := s.storageStats(context.Background())
	switch st.Advice {
	case storage.AdviceNotice:
		log.Printf("DIQQAT: SQLite bazasi kattalashmoqda (%d ta harakat, %.1f GB). Tezlikni kuzatib boring; %d ta harakatdan keyin PostgreSQL serveriga o'tish tavsiya etiladi (ko'chirish: dasturni -transfer-to \"<PostgreSQL DSN>\" bayrog'i bilan ishga tushiring).",
			st.MovementRows, float64(st.SizeBytes)/(1<<30), st.MoveRows)
	case storage.AdviceMove:
		log.Printf("OGOHLANTIRISH: SQLite bazasi katta (%d ta harakat, %.1f GB) — PostgreSQL serveriga o'tish vaqti keldi. Ko'chirish: dasturni -transfer-to \"<PostgreSQL DSN>\" bayrog'i bilan ishga tushiring (BO'SH PostgreSQL bazasiga; ilovani to'xtatib).",
			st.MovementRows, float64(st.SizeBytes)/(1<<30))
	}
}
