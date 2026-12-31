package storage

import (
	"fmt"
	"strings"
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
	At       time.Time       // faqat PastShortages: minus boşlangan payt; nol - hujjatning öz sanasi yoki hozirgi qoldiq
	Err      error           // ErrInsufficientStock texnik matn bilan
}

func (e *ShortageError) Error() string { return e.Err.Error() }
func (e *ShortageError) Unwrap() error { return e.Err }

// ShortagesError - bir amalda bir neça yetişmovçilik (0.61). errors.As(*ShortageError) birinçisini, errors.Is
// ErrInsufficientStock ni topaveradi.
type ShortagesError struct {
	List []*ShortageError // kamida ikkita, harakatlar tartibida
}

// shortagesInText - texnik matnga (jurnal, «Batafsil») çiqadigan soni; qolgani faqat son bilan.
const shortagesInText = 10

func (e *ShortagesError) Error() string {
	var b strings.Builder
	for i, s := range e.List {
		if i == shortagesInText {
			fmt.Fprintf(&b, "; yana %d ta", len(e.List)-i)
			break
		}
		if i > 0 {
			b.WriteString("; ")
		}
		b.WriteString(s.Error())
	}
	return b.String()
}

func (e *ShortagesError) Unwrap() []error {
	out := make([]error, len(e.List))
	for i, s := range e.List {
		out[i] = s
	}
	return out
}

// Shortages - topilgan yetişmovçiliklar bitta xato bölib: böş - nil, bitta - öşa ShortageError, köp - ShortagesError.
func Shortages(list []*ShortageError) error {
	switch len(list) {
	case 0:
		return nil
	case 1:
		return list[0]
	}
	return &ShortagesError{List: list}
}

// PeriodLockedError - hujjat sanasi (Doc) yoki hisob-kitob yozuvining röyxatga olingan kuni (Entry) yopilgan davrda; ikkalasi
// nol bölişi mumkin (keyingi davr yopilgan). Role - taqiq şu rolniki (rolelock.go); böş - umumiy sana.
type PeriodLockedError struct {
	Doc, Entry, Lock time.Time
	Role             string
	Err              error // ErrPeriodLocked texnik matn bilan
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

// UnpostedError - yopilayotgan davrda ötkazilişi kerak, lekin ötkazilmay qolgan hujjat.
type UnpostedError struct {
	Doc, ID string
	Err     error // ErrUnpostedInPeriod texnik matn bilan
}

func (e *UnpostedError) Error() string { return e.Err.Error() }
func (e *UnpostedError) Unwrap() error { return e.Err }
