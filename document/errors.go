package document

import "errors"

// FieldError sabablari (Reason).
const (
	ReasonRequired = "required" // qiymat berilmagan
	ReasonInvalid  = "invalid"  // tur, format yoki ruxsat etilmagan qiymat
	ReasonTooLong  = "too_long" // Max belgidan uzun
	ReasonBadRef   = "bad_ref"  // havola qilingan yozuv yöq
	// ReasonDivByZero - majburiy hisoblanadigan maydon formulasi nolga böldi: böluvçi maydon kiritilmagan.
	ReasonDivByZero = "div_by_zero"
)

// FieldError - bitta maydonga tegişli xato (0.58): matn (Err) avvalgidek, obyekt/jadval qismi/qator/maydon esa alohida -
// interfeys xabarni sinonimlar bilan tuzadi va formada şu maydonni belgilaydi (api/errinfo.go).
type FieldError struct {
	Group, Object string // ruxsat guruhi (metadata.PermDocuments, PermCatalogs, ...) va obyekt nomi; böş - aniqlanmagan
	Section       string // tabel qismi; böş - sarlavha
	Row           int    // qator raqami 1 dan; 0 - sarlavha
	Field         string
	Reason        string
	Max           int // ReasonTooLong
	Err           error
}

func (e *FieldError) Error() string { return e.Err.Error() }
func (e *FieldError) Unwrap() error { return e.Err }

// AtObject - err içidagi FieldError'ga obyektni yozadi (hali aniqlanmagan bölsa); err özgarişsiz qaytadi.
func AtObject(err error, group, object string) error {
	var fe *FieldError
	if errors.As(err, &fe) && fe.Object == "" {
		fe.Group, fe.Object = group, object
	}
	return err
}

// AtRow - err içidagi FieldError'ga tabel qismi va qatorni (0 dan) yozadi; err özgarişsiz qaytadi.
func AtRow(err error, section string, index int) error {
	var fe *FieldError
	if errors.As(err, &fe) && fe.Section == "" {
		fe.Section, fe.Row = section, index+1
	}
	return err
}

// LaterDocumentError - ötkazişni bekor qilişga tösiq bölgan keyingi hujjat (RecorderID) va qaysi registr böyiça.
type LaterDocumentError struct {
	Register, Ledger string // bittasi töldirilgan
	RecorderID       string
	Err              error // ErrLaterDocumentExists texnik matn bilan
}

func (e *LaterDocumentError) Error() string { return e.Err.Error() }
func (e *LaterDocumentError) Unwrap() error { return e.Err }
