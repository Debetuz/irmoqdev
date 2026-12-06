package storage

import (
	"context"
	"time"
)

// O'zgarishlar jurnali (2026-12-07, almashuv rejalari - metadata/exchange.go). Almashuv rejasiga kirgan
// ma'lumotnoma yoki hujjatga tranzaksiyada yozilsa, Commit'dan OLDIN shu tranzaksiyada `irmoq_changes`ga
// (obyekt turi, nomi, id, manba tugun) qator qo'shiladi - versiyalar bilan bir xil mexanizm (HistoryDirty),
// shuning uchun har qanday yozish yo'li qamraladi va tranzaksiya bekor bo'lsa yozuv ham yo'q. `seq` o'suvchi:
// tugunga yuborilgan va tasdiqlangan chegara shu raqam bilan saqlanadi. PostgreSQL'da yozuvchilar Commit
// oldidan maslahat qulfi bilan ketma-ketlashtiriladi - kichik seq kattasidan keyin ko'rinib qolmasin.
// Jadval sxema DDL'iga kirmaydi (kerak bo'lganda yaratiladi).

// ChangesTable — o'zgarishlar jurnali jadvali.
const ChangesTable = "irmoq_changes"

// Change — jurnal yozuvi.
type Change struct {
	Seq      int64
	Kind     string // catalog | document
	Object   string
	ObjectID string
	Origin   string // shu o'zgarishni olib kelgan tugun kodi; mahalliy o'zgarishda ""
	At       time.Time
}

// ChangeLog — o'zgarishlar jurnalini o'qish va tozalash.
type ChangeLog interface {
	// ChangesAfter — seq > after, seq bo'yicha tartiblangan, ko'pi bilan limit ta.
	ChangesAfter(ctx context.Context, after int64, limit int) ([]Change, error)
	// MaxChangeSeq — eng katta seq (jurnal bo'sh bo'lsa 0).
	MaxChangeSeq(ctx context.Context) (int64, error)
	// PurgeChanges — seq <= upto yozuvlarni o'chiradi (barcha tugunlar tasdiqlagan).
	PurgeChanges(ctx context.Context, upto int64) error
}

type changeOriginKey struct{}

// WithChangeOrigin — kontekstdagi yozuvlar boshqa tugundan kelgan (o'sha tugunga qayta yuborilmaydi).
func WithChangeOrigin(ctx context.Context, node string) context.Context {
	return context.WithValue(ctx, changeOriginKey{}, node)
}

// ChangeOrigin — kontekstdagi manba tugun ("" - mahalliy o'zgarish).
func ChangeOrigin(ctx context.Context) string {
	s, _ := ctx.Value(changeOriginKey{}).(string)
	return s
}
