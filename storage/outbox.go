package storage

import (
	"context"
	"errors"
	"time"
)

// Tashqi tizimlarga xabar navbati (outbox, 2026-12-07; EIP Guaranteed Delivery / Transactional Outbox). Hujjat
// o'tkazilganda skript qo'ygan xabarlar o'tkazish bilan BITTA tranzaksiyada `irmoq_outbox` ga yoziladi (OutboxTx);
// yuboruvchi (api/outbox.go) Commit'dan keyin ularni oladi (ClaimOutbox), yuboradi va natijani yozadi (FinishOutbox).
// Jadval kerak bo'lganda yaratiladi (sxema DDL'iga kirmaydi): EnsureOutbox - tranzaksiyadan OLDIN.

// Outbox holatlari.
const (
	OutboxPending  = "pending"  // yuborilishini kutmoqda (next_at dan keyin)
	OutboxSending  = "sending"  // yuboruvchi olgan (locked_until gacha); jarayon to'xtasa muddatdan keyin qayta olinadi
	OutboxSent     = "sent"     // tashqi tizim 2xx qaytardi
	OutboxFailed   = "failed"   // urinishlar tugadi yoki tashqi tizim qayta urinib bo'lmaydigan xato qaytardi
	OutboxCanceled = "canceled" // hujjat o'tkazishdan chiqarildi yoki administrator bekor qildi
)

// OutboxMessage — navbat yozuvi.
type OutboxMessage struct {
	ID           string            `json:"id"`
	Endpoint     string            `json:"endpoint"`
	Method       string            `json:"method"`
	Path         string            `json:"path"`
	Body         string            `json:"body"`
	Headers      map[string]string `json:"headers,omitempty"`
	Key          string            `json:"key,omitempty"`
	RecorderType string            `json:"recorder_type,omitempty"`
	RecorderID   string            `json:"recorder_id,omitempty"`
	Status       string            `json:"status"`
	Attempts     int               `json:"attempts"`
	NextAt       time.Time         `json:"next_at"`
	LastError    string            `json:"last_error,omitempty"`
	RespStatus   int               `json:"response_status,omitempty"`
	RespBody     string            `json:"response_body,omitempty"`
	CreatedAt    time.Time         `json:"created_at"`
	SentAt       *time.Time        `json:"sent_at,omitempty"`
}

// OutboxFilter — ro'yxat filtri (bo'sh maydon - filtrsiz).
type OutboxFilter struct {
	Status       string
	Endpoint     string
	RecorderType string
	RecorderID   string
	Limit        int
	Offset       int
}

// OutboxResult — bitta yuborish urinishi natijasi.
type OutboxResult struct {
	Status     string // OutboxSent | OutboxPending (qayta urinish) | OutboxFailed
	NextAt     time.Time
	Error      string
	RespStatus int
	RespBody   string
	At         time.Time
	Path, Body string // haqiqatan yuborilgani (OutboxSent): yölda ekan hujjat qayta ötkazilib, yozuvdagi matn almaşgan bölişi mumkin
}

// OutboxStore — Engine'ning ixtiyoriy imkoniyati (postgres, sqlite).
type OutboxStore interface {
	// EnsureOutbox — jadvalni yaratadi (bir marta; tranzaksiyadan tashqarida).
	EnsureOutbox(ctx context.Context) error
	// ListOutbox — yangilari birinchi; jadval yo'q bo'lsa bo'sh.
	ListOutbox(ctx context.Context, f OutboxFilter) ([]OutboxMessage, error)
	// GetOutbox — id bo'yicha; yo'q bo'lsa ErrNotFound.
	GetOutbox(ctx context.Context, id string) (*OutboxMessage, error)
	// ClaimOutbox — vaqti kelgan (pending, next_at <= now) yoki muddati o'tgan sending xabarlarni oladi: holat sending,
	// locked_until = now + lease. Ikki yuboruvchi bir xabarni olmaydi (shartli UPDATE).
	ClaimOutbox(ctx context.Context, now time.Time, limit int, lease time.Duration) ([]OutboxMessage, error)
	// FinishOutbox - urinish natijasi (attempts + 1). Xabar sending bo'lmasa jim o'tadi; yuborilayotganda bekor qilingan xabarga faqat "sent" yoziladi,
	// boşqa natijada uning ijarasi tugaydi.
	FinishOutbox(ctx context.Context, id string, r OutboxResult) error
	// RetryOutbox - failed/canceled xabarni yana pending qiladi (urinishlar nolga); yölda turib bekor qilingani yana sending; sent - xato.
	RetryOutbox(ctx context.Context, id string, now time.Time) error
	// CancelOutbox — pending/failed xabarni bekor qiladi; sent/sending - xato.
	CancelOutbox(ctx context.Context, id string) error
	// ExpediteOutbox — kutayotgan (pending) xabarlarning navbatdagi urinishini hozirga suradi (endpoint bo'sh - hammasi):
	// manzil sozlangach yoki "Hozir yuborish" bosilganda. Qaytaradi: nechta.
	ExpediteOutbox(ctx context.Context, endpoint string, now time.Time) (int, error)
}

// OutboxTx — Tx'ning ixtiyoriy imkoniyati.
type OutboxTx interface {
	// PutOutbox — xabarlarni shu tranzaksiyada yozadi. Key berilgan va shu manzilga shu kalit bilan pending/sending/sent
	// xabar bor bo'lsa - o'tkazib yuboriladi (takror yuborilmaydi). Qaytaradi: yozilganlar soni.
	PutOutbox(ctx context.Context, msgs []OutboxMessage) (int, error)
	// CancelOutboxFor - hujjatning hali yuborilmagan (pending va sending) xabarlarini bekor qiladi (Unpost). Jadval yo'q bo'lsa 0.
	CancelOutboxFor(ctx context.Context, recorderType, recorderID string) (int, error)
}

// ErrOutboxState — amal xabarning joriy holatida mumkin emas (masalan yuborilganni bekor qilish).
var ErrOutboxState = errors.New("outbox: amal xabarning joriy holatida mumkin emas")
