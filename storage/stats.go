package storage

import "context"

// Baza hajmi va "serverga o'tish vaqti" ogohlantirishi (2026-09-19).
//
// Serversiz SQLite kichik/o'rta hajmda tez (birinchi yilda odatda PostgreSQL'dan ham tez), lekin bitta yozuvchi
// va bitta fayl: hajm o'sib, ko'p foydalanuvchi bir vaqtda yoza boshlaganda PostgreSQL'ga o'tish kerak bo'ladi.
// Bu yerda faqat NEYTRAL o'lchov turlari va baholash; hisoblash — backend'da, ko'rsatish — api/UI'da.

// StorageStats — baza hajmi ko'rsatkichlari.
type StorageStats struct {
	Backend   string // "sqlite" | "postgres"
	SizeBytes int64  // baza fayli / ma'lumotlar bazasi hajmi (SQLite'da WAL'siz)
	// MovementRows — registr harakatlari va buxgalteriya provodkalari (register_*, ledger_*) qatorlari:
	// bazaning asosiy o'sish manbai (append-only). Backend hisoblay olmasa 0.
	MovementRows int64
}

// StatsProvider — Engine'ning ixtiyoriy imkoniyati (SQLite va PostgreSQL amalga oshiradi).
type StatsProvider interface {
	Stats(ctx context.Context) (StorageStats, error)
}

// Ogohlantirish darajalari.
const (
	AdviceOK     = "ok"     // hozircha jim
	AdviceNotice = "notice" // kuzatib boring: hajm sezilarli
	AdviceMove   = "move"   // serverga (PostgreSQL) o'tish vaqti
)

// SQLite chegaralari. Baza (1M harakat ≈ 1 GB, docs/bench) va o'lchovlarga asoslangan TAXMINIY qiymatlar:
// haqiqiy sekinlashuv sxemaga, jamlanmalar (totals) yoqilganiga va bir vaqtdagi foydalanuvchilar soniga bog'liq,
// shuning uchun ular "majburiy" emas, faqat eslatma. Bitta joyda saqlanadi — o'lchov yangilansa shu yerda o'zgaradi.
const (
	SQLiteNoticeRows  int64 = 2_000_000
	SQLiteMoveRows    int64 = 5_000_000
	SQLiteNoticeBytes int64 = 2 << 30 // 2 GiB
	SQLiteMoveBytes   int64 = 5 << 30 // 5 GiB
)

// Advice — baholash natijasi.
type Advice struct {
	Level string // AdviceOK | AdviceNotice | AdviceMove
}

// Assess — backend'ning hajmiga qarab daraja. PostgreSQL uchun har doim AdviceOK (u ana shu o'tishning maqsadi).
func Assess(s StorageStats) Advice {
	if s.Backend != "sqlite" {
		return Advice{Level: AdviceOK}
	}
	switch {
	case s.MovementRows >= SQLiteMoveRows || s.SizeBytes >= SQLiteMoveBytes:
		return Advice{Level: AdviceMove}
	case s.MovementRows >= SQLiteNoticeRows || s.SizeBytes >= SQLiteNoticeBytes:
		return Advice{Level: AdviceNotice}
	}
	return Advice{Level: AdviceOK}
}
