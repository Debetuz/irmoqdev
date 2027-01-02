package storage

import (
	"context"
	"time"
)

// Ilova fayllar (B29, 2026-12-01; 1C "Присоединенные файлы", OneBase namunasi): ma'lumotnoma elementi,
// hujjat yoki topshiriqqa biriktirilgan fayllar `irmoq_attachments` jadvalida (kerak bo'lganda yaratiladi -
// sxema DDL'iga va versiyasiga kirmaydi). Mazmuni bazada (SQLite BLOB, PostgreSQL BYTEA): zaxira nusxa,
// SQLite -> PostgreSQL ko'chirish va bitta faylli dastur uchun alohida papka kerak emas.
type Attachment struct {
	ID          string    `json:"id"`
	Table       string    `json:"-"` // egasi jadvali (masalan catalog_items)
	ObjectID    string    `json:"-"`
	FileName    string    `json:"file_name"`
	ContentType string    `json:"content_type"`
	Size        int64     `json:"size"`
	SHA256      string    `json:"sha256"`
	CreatedAt   time.Time `json:"created_at"`
	CreatedBy   string    `json:"created_by,omitempty"`
}

// AttachmentStore - ixtiyoriy interfeys: haqiqiy backend'lar (postgres, sqlite) tatbiq qiladi.
type AttachmentStore interface {
	// EnsureAttachments - jadvalni yaratadi; AttachmentTx dan OLDIN, tranzaksiyadan taşqarida çaqiriladi (AGENTS 86).
	EnsureAttachments(ctx context.Context) error
	AddAttachment(ctx context.Context, a Attachment, data []byte) error
	ListAttachments(ctx context.Context, table, objectID string) ([]Attachment, error)
	// GetAttachment - fayl mazmuni bilan; topilmasa ErrNotFound.
	GetAttachment(ctx context.Context, id string) (Attachment, []byte, error)
	// DeleteAttachment - topilmasa ErrNotFound.
	DeleteAttachment(ctx context.Context, id string) error
	// DeleteAttachmentsOf - obyektning barcha fayllari (obyekt jismoniy o'chirilganda).
	DeleteAttachmentsOf(ctx context.Context, table, objectID string) error
	// AllAttachments - barcha fayllar (ko'chirish uchun), fn har biriga mazmuni bilan chaqiriladi.
	AllAttachments(ctx context.Context, fn func(Attachment, []byte) error) error
}

// AttachmentTx - storage.Tx tomoni: fayl, uning egasi tekşiruvi va tarix hodisasi bitta tranzaksiyada (O224).
type AttachmentTx interface {
	AddAttachment(ctx context.Context, a Attachment, data []byte) error
	// DeleteAttachment - topilmasa ErrNotFound.
	DeleteAttachment(ctx context.Context, id string) error
	DeleteAttachmentsOf(ctx context.Context, table, objectID string) error
}

// RowLocker - storage.Tx tomoni: bitta qator tranzaksiya tugagunça boşqa yozuvçidan yopiladi, şunda keyingi öqiş bilan yoziş
// orasida u özgarmaydi. Qator yöq bölsa xato emas. SQLite'da yozuvçi bitta, qulf kerak emas. Tartib: avval qator, keyin
// GuardSettings (ötkaziş ham şunday).
type RowLocker interface {
	LockRow(ctx context.Context, table, id string) error
}
