package storage

import (
	"context"
	"time"
)

// Obyekt tarixi (2026-12-01; 1C "История изменений"): kim, qachon hujjat yoki ma'lumotnoma elementini
// yaratdi, tahrirladi, o'tkazdi, bekor qildi, o'chirishga belgiladi. `irmoq_events` jadvalida (kerak
// bo'lganda yaratiladi, sxema DDL'iga kirmaydi). Faqat qo'shiladi — o'zgartirilmaydi va o'chirilmaydi.
// Ixtiyoriy interfeys: haqiqiy backend'lar tatbiq qiladi.

// ObjectEvent — tarixdagi bitta yozuv.
type ObjectEvent struct {
	ID       string    `json:"id"`
	Kind     string    `json:"kind"`   // catalog | document
	Object   string    `json:"object"` // obyekt turi nomi (masalan Sale)
	ObjectID string    `json:"object_id"`
	Action   string    `json:"action"` // create | update | post | unpost | mark | unmark | state | state_off
	User     string    `json:"user"`
	At       time.Time `json:"at"`
	Detail   string    `json:"detail,omitempty"`
}

// EventLog — obyekt tarixi ombori.
type EventLog interface {
	AppendEvent(ctx context.Context, ev ObjectEvent) error
	// ListEvents — bitta obyekt tarixi, eng yangisi birinchi (limit <= 0 — 200).
	ListEvents(ctx context.Context, kind, object, objectID string, limit int) ([]ObjectEvent, error)
}

// EventsLister — barcha tarix yozuvlari (transfer: SQLite -> PostgreSQL ko'chirishda).
type EventsLister interface {
	AllEvents(ctx context.Context) ([]ObjectEvent, error)
}

// StateMark — hujjatning oxirgi bosqich o'zgarishi (B71): qachon va marshrutdan tashqarimi.
type StateMark struct {
	At       time.Time
	OffRoute bool
}

// StateMarksReader — hujjat turi bo'yicha har hujjatning oxirgi bosqich o'zgarishi ("qayerda qotib qoldi" hisoboti).
type StateMarksReader interface {
	LatestStateMarks(ctx context.Context, object string) (map[string]StateMark, error)
}
