package storage

import (
	"errors"
	"testing"
	"time"
)

func TestBalanceKey_HashDeterministic(t *testing.T) {
	a := BalanceKey{Dims: map[string]any{"warehouse": "wh1", "product": "p1"}}
	b := BalanceKey{Dims: map[string]any{"product": "p1", "warehouse": "wh1"}} // teskari tartib
	if a.Hash() != b.Hash() {
		t.Errorf("kalit nomlari tartibi hash'ga ta'sir qilmasligi kerak: %q != %q", a.Hash(), b.Hash())
	}
}

func TestBalanceKey_HashCaseInsensitive(t *testing.T) {
	// Postgres UUID ustunini matnga aylantirsa har doim kichik harfda
	// qaytaradi — chaqiruvchi RAM'da katta harfli UUID tuzgan bo'lsa ham,
	// hash mos kelishi kerak (qarang: types.go, writeTaggedValue izohi).
	a := BalanceKey{Dims: map[string]any{"product": "ABC-123"}}
	b := BalanceKey{Dims: map[string]any{"product": "abc-123"}}
	if a.Hash() != b.Hash() {
		t.Errorf("string qiymatlar registrga sezgir bo'lmasligi kerak: %q != %q", a.Hash(), b.Hash())
	}
}

func TestBalanceKey_HashDistinguishesTypes(t *testing.T) {
	// string("1") va int64(1) bir xil hash bermasligi kerak — tur tegi
	// shu uchun bor.
	s := BalanceKey{Dims: map[string]any{"x": "1"}}
	i := BalanceKey{Dims: map[string]any{"x": int64(1)}}
	if s.Hash() == i.Hash() {
		t.Error("string va int64 bir xil qiymat uchun bir xil hash berdi")
	}
}

func TestBalanceKey_HashIntAndInt64Match(t *testing.T) {
	a := BalanceKey{Dims: map[string]any{"x": int(7)}}
	b := BalanceKey{Dims: map[string]any{"x": int64(7)}}
	if a.Hash() != b.Hash() {
		t.Errorf("int va int64 bir xil sonli qiymat uchun bir xil hash berishi kerak: %q != %q", a.Hash(), b.Hash())
	}
}

func TestBalanceKey_HashDistinguishesDifferentKeys(t *testing.T) {
	a := BalanceKey{Dims: map[string]any{"warehouse": "wh1"}}
	b := BalanceKey{Dims: map[string]any{"warehouse": "wh2"}}
	if a.Hash() == b.Hash() {
		t.Error("har xil qiymatlar bir xil hash berdi")
	}
}

func TestBalanceKey_HashHandlesTimeAndBoolAndNil(t *testing.T) {
	tm := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	k := BalanceKey{Dims: map[string]any{
		"active": true,
		"at":     tm,
		"note":   nil,
	}}
	if k.Hash() == "" {
		t.Error("Hash bo'sh qaytmasligi kerak")
	}
	// Bir xil vaqt, boshqa location — UTC'ga normallashtirilgani uchun bir
	// xil hash berishi kerak.
	tokyo := tm.In(mustLoadLocation(t, "Asia/Tokyo"))
	k2 := BalanceKey{Dims: map[string]any{"active": true, "at": tokyo, "note": nil}}
	if k.Hash() != k2.Hash() {
		t.Errorf("bir xil vaqt turli location bilan har xil hash berdi: %q != %q", k.Hash(), k2.Hash())
	}
}

func mustLoadLocation(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Skipf("tizimda %s vaqt zonasi topilmadi: %v", name, err)
	}
	return loc
}

func TestErrors_AreDistinctAndWrappable(t *testing.T) {
	errs := []error{ErrDuplicate, ErrNotFound, ErrStaleState, ErrInsufficientStock, ErrAppendOnly}
	for i := range errs {
		for j := range errs {
			if i == j {
				continue
			}
			if errors.Is(errs[i], errs[j]) {
				t.Errorf("errs[%d] (%v) errs[%d] (%v) bilan chalkashib ketmasligi kerak", i, errs[i], j, errs[j])
			}
		}
	}

	wrapped := errWrap("Insert", ErrDuplicate)
	if !errors.Is(wrapped, ErrDuplicate) {
		t.Error("wrap qilingan xato errors.Is orqali ErrDuplicate'ga mos kelishi kerak")
	}
}

func errWrap(op string, err error) error {
	return &wrapErr{op: op, err: err}
}

type wrapErr struct {
	op  string
	err error
}

func (e *wrapErr) Error() string { return e.op + ": " + e.err.Error() }
func (e *wrapErr) Unwrap() error { return e.err }
