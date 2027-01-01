// Package storage IRMOQ platformasining 2-qatlami: StorageEngine.
//
// Bu paket "qanday yozish kerak"ni biladi: SQL dialekt, tranzaksiya, driver.
// Bizneс ma'nosini bilmaydi — Metadata Engine ustidan (metadata paketi) hech
// qachon import qilmaydi, faqat neytral Record/Query orqali gaplashadi.
//
// DB'ning xom xatosi hech qachon yuqoriga (Business Logic'ga) uzatilmaydi —
// har bir backend (masalan storage/postgres) uni shu paketdagi neytral
// turlarga o'giradi (§1.2, Master Decision Log).
package storage

import (
	"errors"
	"fmt"
)

var (
	// ErrDuplicate — unique constraint buzildi (masalan bir xil ID yoki
	// unique-field kollizyasi).
	ErrDuplicate = errors.New("record already exists")

	// ErrNotFound — so'ralgan yozuv topilmadi.
	ErrNotFound = errors.New("record not found")

	// ErrStaleState — optimistic concurrency: yozuv boshqa tranzaksiya
	// tomonidan allaqachon o'zgartirilgan. Chaqiruvchi Smart Retry qoidasiga
	// ko'ra BUTUN Tengo bosqichidan qayta boshlashi kerak (§1.4).
	ErrStaleState = errors.New("stale state — retry kerak")

	// ErrInsufficientStock — biznes xato (masalan qoldiq yetarli emas).
	// Bu TRANSIENT emas — retry qilinmaydi, darhol to'xtatiladi (§1.4).
	ErrInsufficientStock = errors.New("qoldiq yetarli emas — business xato, retry emas")

	// ErrAppendOnly — Append-Only jadvalga (Register / AccountingRegister
	// harakatlari) Update/Delete qilishga urinish. Bu jadvallar faqat INSERT
	// qabul qiladi — tuzatish sторно (qarama-qarshi) yozuv qo'shish orqali
	// bo'ladi, mavjud qatorni o'zgartirish orqali emas (Sync Decision Log,
	// Conflict Resolution: Append-Only).
	ErrAppendOnly = errors.New("append-only jadval: faqat INSERT, Update/Delete taqiqlangan")

	// ErrResultTooLarge — so'rov natijasi QueryOptions.MaxRows dan oshdi (filtr yoki LIMIT bering).
	ErrResultTooLarge = errors.New("so'rov natijasi juda katta — filtr yoki LIMIT bering")

	// ErrBusy - baza boşqa yozuv bilan band va kutiş vaqti tugadi (SQLite: bitta yozuvçi, busy_timeout). Amal
	// bajarilmagan, şu sörovni birozdan keyin qaytariş mumkin. Avval bu xom "database is locked (SQLITE_BUSY)" matni
	// bilan 400 bölib qaytar, mijoz dasturi uni doimiy xato deb qabul qilardi (2026-12-27 sinovi).
	ErrBusy = errors.New("baza band — birozdan keyin qayta urining")

	// ErrDeadlock - ErrBusy ning bir turi: ikki tranzaksiya bir-birini kutib qoldi va baza bizniki bekor qildi. Bazada iz yöq,
	// amalni boşidan bajarsa böladi (TxRestartable).
	ErrDeadlock = fmt.Errorf("%w (ikki amal bir-birini kutib qoldi)", ErrBusy)
)

// ChartMarksError - hisobning balansdan taşqari belgisi almaşsa, eski provodka qoidaga zid bölib qoladi: bir tomoni balansda,
// ikkinçisi balansdan taşqarida yoki balans hisobi yolğiz. Bunday almaştiriş rad etiladi.
type ChartMarksError struct {
	Chart, Ledger, Debit, Credit string // Debit, Credit - hisob kodi, "-" - böş tomon
}

func (e *ChartMarksError) Error() string {
	return fmt.Sprintf("ChartOfAccounts.%s: off_balance belgisini almaştirib bölmaydi: AccountingRegister.%s da Dt %s Kt %s provodkasi bor, "+
		"yangi belgi bilan u balansni buzadi. Belgini qaytaring yoki avval şu provodkalarning hujjatlarini bekor qiling", e.Chart, e.Ledger, e.Debit, e.Credit)
}

// IDError - identifikator örnida boşqa matn (UUID emas). Bunday yozuv bölişi mumkin emas, şuning uçun
// errors.Is(err, ErrNotFound): PostgreSQL uuid ustunida tur xatosi berardi (400), SQLite esa "topilmadi" (404) -
// bitta sörovga ikki xil javob (C-F27).
type IDError struct{ Value string }

func (e *IDError) Error() string {
	return fmt.Sprintf("%v: %q identifikator emas", ErrNotFound, e.Value)
}
func (e *IDError) Is(target error) bool { return target == ErrNotFound }

// ValueError - qiymat ustunga yoki amalga töğri kelmaydi (son sigʼmaydi, nolga böliş). Msg - drayver matnisiz sabab.
type ValueError struct {
	Msg string
	Err error
}

func (e *ValueError) Error() string { return e.Msg }
func (e *ValueError) Unwrap() error { return e.Err }

// ErrTextManyRows - qiymat örnidagi içki sörov natijasi noaniq (ValueError matni, ikkala backend'da bitta).
const ErrTextManyRows = "qiymat örnidagi içki sörov bittadan köp qator qaytardi - şartni aniqlaştiring yoki LIMIT 1 yozing"

// ErrDriver - bazaning kutilmagan xatosi (aloqa uzildi, disk tölgan, platforma notöğri SQL yozgan). Matni foydalanuvçiga
// yaramaydi: API uni 500 bilan umumiy xabarga almaştiradi, asl matn xatolar jurnalida qoladi.
var ErrDriver = errors.New("bazada kutilmagan xato")

// ErrCommitUnknown - COMMIT javobi kelmadi va baza qaytmadi: özgariş saqlangan ham, saqlanmagan ham bölişi mumkin.
var ErrCommitUnknown = errors.New("baza javob bermadi, özgariş saqlangani nomaʼlum")

// ErrBadReference — yozuvdagi havola mavjud bo'lmagan yozuvga ishora qiladi (FK buzilishi).
// *RefError errors.Is(err, ErrBadReference) bilan aniqlanadi; moslik uchun errors.Is(err, ErrNotFound)
// ham true (FK buzilishi avval shunday xaritalangan — 2026-10-01'gacha).
var ErrBadReference = errors.New("noto'g'ri havola")

// RefError — FK buzilishining tafsiloti: qaysi jadval/maydon va qaysi qiymat topilmadi.
// Bo'sh maydonlar backend aniqlay olmagan degani (masalan o'chirishda "hali tayanilgan").
type RefError struct {
	Table, Column, Value, RefTable string
}

func (e *RefError) Error() string {
	switch {
	case e.Column != "" && e.RefTable != "":
		return fmt.Sprintf("noto'g'ri havola: %s.%s = %q — %s'da bunday yozuv yo'q", e.Table, e.Column, e.Value, e.RefTable)
	case e.Column != "":
		return fmt.Sprintf("noto'g'ri havola: %s.%s = %q", e.Table, e.Column, e.Value)
	default:
		return "noto'g'ri havola (bog'langan yozuv yo'q yoki unga tayanilgan)"
	}
}

func (e *RefError) Is(target error) bool { return target == ErrBadReference || target == ErrNotFound }
