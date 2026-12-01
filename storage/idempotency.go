package storage

import (
	"context"
	"time"
)

// Idempotentlik kaliti (B59, 2026-12-01; EIP Idempotent Receiver, DDIA). Mijoz `Idempotency-Key` sarlavhasi
// bilan yozadigan so'rovni qayta yuborsa (tarmoq uzildi, javob kelmadi), ikkinchi yozuv paydo bo'lmasligi
// kerak. Kalit va javob asosiy yozuv bilan BITTA tranzaksiyada saqlanadi (IdempotencyTx.PutIdempotency):
// "yozuv bor, kalit yo'q" yoki aksincha holat bo'lmaydi. Jadval `irmoq_idempotency` kerak bo'lganda
// yaratiladi (sxema DDL'iga kirmaydi), yozuvlar IdempotencyTTL dan keyin eskirgan hisoblanadi.

// IdempotencyTTL — kalit qancha vaqt eslab qolinadi.
const IdempotencyTTL = 24 * time.Hour

// IdemRecord — saqlangan javob: so'rov xeshi (shu kalit boshqa tana bilan kelsa - rad), holat va tana.
type IdemRecord struct {
	Hash   string
	Status int
	Body   string
}

// IdempotencyStore — Engine'ning ixtiyoriy imkoniyati (postgres, sqlite).
type IdempotencyStore interface {
	// GetIdempotency — (scope, key) bo'yicha saqlangan javob; topilmasa yoki eskirgan bo'lsa nil.
	GetIdempotency(ctx context.Context, scope, key string) (*IdemRecord, error)
}

// IdempotencyTx — Tx'ning ixtiyoriy imkoniyati: kalitni shu tranzaksiyada yozadi. Kalit allaqachon bo'lsa
// ErrDuplicate (parallel ikki so'rovdan ikkinchisi - tranzaksiya Rollback bo'ladi, yozuv takrorlanmaydi).
type IdempotencyTx interface {
	PutIdempotency(ctx context.Context, scope, key string, rec IdemRecord) error
}
