package storage

import "context"

// Hujjatlar bog'lanişi (2026-12-25, 1C "Структура подчиненности"). "Asosida kiritiş" bilan yaratilgan
// hujjat qaysi hujjatdan kelib çiqqani şu yerda saqlanadi: sxemada havola maydoni bölmasa ham (masalan
// tölov sotuv asosida) zanjir uzilmaydi. Yozuv hujjat bilan BITTA tranzaksiyada. Jadval `irmoq_doc_links`
// kerak bölganda yaratiladi (sxema DDL'iga kirmaydi).

// DocKey — hujjat turi va identifikatori.
type DocKey struct{ Doc, ID string }

// DocLink — Child hujjati Parent asosida yaratilgan.
type DocLink struct{ Child, Parent DocKey }

// DocLinkStore — Engine'ning ixtiyoriy imkoniyati (postgres, sqlite).
type DocLinkStore interface {
	// EnsureDocLinks — jadvalni yaratadi; PutDocLink'dan OLDIN, tranzaksiyadan taşqarida çaqiriladi.
	EnsureDocLinks(ctx context.Context) error
	// DocLinks — ids'dagi hujjatlar qatnaşgan bog'lanişlar (ota yoki bola tomonida).
	DocLinks(ctx context.Context, ids []string) ([]DocLink, error)
	AllDocLinks(ctx context.Context) ([]DocLink, error)
	AddDocLink(ctx context.Context, l DocLink) error
	// DeleteDocLinksOf — butunlay öçirilgan hujjatning bog'lanişlari.
	DeleteDocLinksOf(ctx context.Context, k DocKey) error
}

// DocLinkTx — Tx'ning ixtiyoriy imkoniyati: bog'laniş hujjat yozuvi bilan birga.
type DocLinkTx interface {
	PutDocLink(ctx context.Context, l DocLink) error
}
