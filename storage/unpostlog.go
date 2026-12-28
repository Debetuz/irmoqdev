package storage

import (
	"context"
	"time"
)

// O'tkazishdan chiqarish izi (B60, 2026-12-01; Fowler Analysis Patterns "Reversal" vazifasi). 2026-09-05 qarori
// bo'yicha Unpost harakatlarni haqiqatan o'chiradi (storno emas). Bu jurnal o'chirilayotgan har harakat,
// provodka va yozuvning nusxasini SHU tranzaksiyada saqlaydi: kim, qachon, qaysi hujjat. Jadval `sys_unpost_log`
// kerak bo'lganda yaratiladi (sxema DDL'iga va versiyasiga kirmaydi) va Append-Only (`sys_` prefiksi).

// UnpostLogTable — jurnal jadvali.
const UnpostLogTable = "sys_unpost_log"

// UnpostEntry — bitta o'tkazishdan chiqarish.
type UnpostEntry struct {
	ID        string                      `json:"id"`
	Document  string                      `json:"document"`
	DocID     string                      `json:"doc_id"`
	Number    string                      `json:"number,omitempty"`
	Reason    string                      `json:"reason"` // unpost | deletion_mark
	User      string                      `json:"user,omitempty"`
	Rows      map[string][]map[string]any `json:"rows"` // jadval -> o'chirilgan qatorlar
	CreatedAt time.Time                   `json:"created_at"`
}

// UnpostLogQuery — jurnalni o'qish (eng yangisi birinchi). DocID bo'sh — hammasi.
type UnpostLogQuery struct {
	DocID         string
	Limit, Offset int
}

// UnpostLogTx — Tx'ning ixtiyoriy imkoniyati: yozuvni shu tranzaksiyada qo'shadi.
type UnpostLogTx interface {
	LogUnpost(ctx context.Context, e UnpostEntry) error
}

// UnpostLogStore — Engine'ning ixtiyoriy imkoniyati: o'qish va (ko'chirishda) qo'shish.
//
// EnsureUnpostLog - jadvalni oçiq tranzaksiyadan OLDIN bir marta yaratadi: tranzaksiya içida yaratilsa, yangi bazada bir vaqtga
// tuşgan ikki amaldan ikkinçisi birinçisini kutib, "takror" xatosini oladi (PostgreSQL, 2026-12-28).
type UnpostLogStore interface {
	EnsureUnpostLog(ctx context.Context) error
	ListUnpostLog(ctx context.Context, q UnpostLogQuery) ([]UnpostEntry, error)
	AppendUnpostLog(ctx context.Context, e UnpostEntry) error
}
