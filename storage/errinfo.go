package storage

import (
	"fmt"
	"time"

	"github.com/shopspring/decimal"
)

// Tuzilgan xatolar (0.58): matn (Error) avvalgidek texnik qoladi, maʼlumot esa alohida maydonlarda - API uni `info` da
// beradi va interfeys xabarni foydalanuvçi tilida, sinonim va nomlar bilan tuzadi (api/errinfo.go). errors.Is oldingi
// belgilar (ErrInsufficientStock, ErrPeriodLocked, ErrSequenceBroken) bilan işlayveradi.

// KeyValue - bitta ölçov qiymati.
type KeyValue struct {
	Name  string
	Value any
}

// ShortageError - `non_negative` resurs manfiy bölib qolardi: qaysi registr, qaysi kalit, qaysi resurs, qança yetmaydi.
type ShortageError struct {
	Register string
	Dims     []KeyValue // registrdagi eʼlon tartibida
	Resource string
	Missing  decimal.Decimal // musbat son
	Err      error           // ErrInsufficientStock texnik matn bilan
}

func (e *ShortageError) Error() string { return e.Err.Error() }
func (e *ShortageError) Unwrap() error { return e.Err }

// PeriodLockedError - hujjat sanasi yopilgan davrda. Doc nol bölişi mumkin (keyingi davr yopilgan). Role - taqiq şu
// rolniki (rolelock.go); böş - umumiy sana.
type PeriodLockedError struct {
	Doc, Lock time.Time
	Role      string
	Err       error // ErrPeriodLocked texnik matn bilan
}

func (e *PeriodLockedError) Error() string { return e.Err.Error() }
func (e *PeriodLockedError) Unwrap() error { return e.Err }

// NotNullError - majburiy ustunga böş qiymat yozildi. Table va Column - bazadagi nomlar: API ularni maydonning ekrandagi
// nomiga aylantiradi (api/errinfo.go), texnik matn esa «Batafsil» uçun özgarmaydi.
type NotNullError struct {
	Table, Column string
	Err           error
}

func (e *NotNullError) Error() string { return fmt.Sprintf("%s.%s to'ldirilmagan", e.Table, e.Column) }
func (e *NotNullError) Unwrap() error { return e.Err }

// SequenceError - hujjatlar ketma-ketligi From dan buzilgan.
type SequenceError struct {
	From time.Time
	To   time.Time // yopilayotgan davr oxiri: şu paytgaça tiklaş kifoya
	Err  error     // ErrSequenceBroken texnik matn bilan
}

func (e *SequenceError) Error() string { return e.Err.Error() }
func (e *SequenceError) Unwrap() error { return e.Err }
