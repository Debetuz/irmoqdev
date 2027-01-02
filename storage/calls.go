package storage

import (
	"context"
	"time"
)

// Telefon roboti jurnali va liniya ijarasi (O148). Jadvallar sxema DDL'iga kirmaydi: birinçi marta liniya yoqilganda oçiladi
// (EnsureCalls, tranzaksiyadan OLDIN). Robot eʼlon qilinmagan bazada ular yöq.

// PhoneCallRecord - bitta qönğiroq. Detail - suhbat matni, takliflar va yaratilgan hujjatlar (JSON); muddati ötganda tozalanadi.
type PhoneCallRecord struct {
	ID        string    `json:"id"`
	Line      string    `json:"line"`
	Phone     string    `json:"phone"` // tarmoq bergan raqam; yaşirin - ""
	StartedAt time.Time `json:"started_at"`
	Seconds   int64     `json:"seconds"` // gaplaşilgan vaqt; 0 - göşak kötarilmagan
	EndReason string    `json:"end_reason"`
	Test      bool      `json:"test"` // sozlama oynasidan mikrofon bilan
	Orders    int64     `json:"orders"`
	AudioIn   int64     `json:"audio_in"`
	TextIn    int64     `json:"text_in"`
	AudioOut  int64     `json:"audio_out"`
	TextOut   int64     `json:"text_out"`
	Cost      string    `json:"cost"` // decimal matn; narx berilmagan bölsa ""
	Detail    string    `json:"detail,omitempty"`
}

// PhoneCallFilter - jurnal filtri (böş maydon - filtrsiz).
type PhoneCallFilter struct {
	Line   string
	Phone  string // raqamning bir qismi
	From   time.Time
	To     time.Time
	Limit  int
	Offset int
}

// PhoneUsage - davrdagi sarf: gaplaşilgan qönğiroqlar soni, soniyalar va summa.
type PhoneUsage struct {
	Calls   int64
	Seconds int64
	Cost    string
}

// CallStore - Engine'ning ixtiyoriy imkoniyati (postgres, sqlite).
type CallStore interface {
	// EnsureCalls - jadvallarni oçadi (bir marta; tranzaksiyadan taşqarida).
	EnsureCalls(ctx context.Context) error
	// SaveCall - yozuvni qöşadi yoki yangilaydi (ID böyiça).
	SaveCall(ctx context.Context, c PhoneCallRecord) error
	// ListCalls - yangilari birinçi, Detail siz; jadval yöq bölsa böş.
	ListCalls(ctx context.Context, f PhoneCallFilter) ([]PhoneCallRecord, error)
	// GetCall - Detail bilan; yöq bölsa ErrNotFound.
	GetCall(ctx context.Context, id string) (*PhoneCallRecord, error)
	// CallUsage - since dan beri liniya sarfi; phone: nil - hamma qönğiroq, "" - yaşirin raqamlar. Sinov qönğiroqlari faqat
	// phone nil bölganda hisobga kiradi: ular ham pul.
	CallUsage(ctx context.Context, line string, phone *string, since time.Time) (PhoneUsage, error)
	// PurgeCalls - liniyaning before dan eski suhbat matnlarini tozalaydi; qönğiroqning özi (vaqt, sarf) qoladi.
	PurgeCalls(ctx context.Context, line string, before time.Time) (int, error)
	// LeaseLine - liniyani ttl ga holder ga beradi: böş, muddati ötgan yoki özining ijarasi bölsa true. Bitta bazaga ulangan
	// ikki server bir loginda röyxatdan ötmaydi. Muddat baza soati bilan: serverlar soati farq qilişi mumkin.
	LeaseLine(ctx context.Context, line, holder string, ttl time.Duration) (bool, error)
	// BasePlace - bazaning joyi (kompyuter va fayl, yoki PostgreSQL klasteri va baza raqami): sinov uçun oçilgan nusxa asosiy
	// baza örniga mijozlarga javob bermasin. Xotiradagi bazada "".
	BasePlace(ctx context.Context) (string, error)
	// ReleaseLine - öz ijarasini boşatadi.
	ReleaseLine(ctx context.Context, line, holder string) error
}
