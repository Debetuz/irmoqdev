package storage

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

func TestBalanceKey_HashDeterministic(t *testing.T) {
	a := BalanceKey{Dims: map[string]any{"warehouse": "wh1", "product": "p1"}}
	b := BalanceKey{Dims: map[string]any{"product": "p1", "warehouse": "wh1"}} // teskari tartib
	if a.Hash() != b.Hash() {
		t.Errorf("kalit nomlari tartibi hash'ga ta'sir qilmasligi kerak: %q != %q", a.Hash(), b.Hash())
	}
}

// Matn harf kattaligi bilan farqlanadi, UUID (va havola) esa yöq - turga qarab, qiymat körinişiga qarab emas.
func TestRegisterKeys_CaseByType(t *testing.T) {
	const lower, upper = "01a28f00-0000-7000-8000-00000000abcd", "01A28F00-0000-7000-8000-00000000ABCD"
	form := KeysOf(nil)
	hash := func(typ metadata.DataType, v any) string {
		return BalanceKey{Dims: map[string]any{"d": form.Value(typ, v)}}.Hash()
	}
	for _, typ := range []metadata.DataType{metadata.TypeUUID, metadata.TypeRef} {
		for _, s := range []string{upper, "{" + upper + "}", strings.ReplaceAll(upper, "-", "")} {
			if hash(typ, s) != hash(typ, lower) {
				t.Errorf("%s: %q va %q bitta kalit bölişi kerak", typ, s, lower)
			}
		}
	}
	for _, typ := range []metadata.DataType{metadata.TypeString, metadata.TypeEnum} {
		if hash(typ, "A") == hash(typ, "a") || hash(typ, upper) == hash(typ, lower) {
			t.Errorf("%s: harf kattaligi yöqoldi", typ)
		}
	}
	if form.Value(metadata.TypeUUID, "B1") != "B1" || form.Value(metadata.TypeUUID, nil) != nil {
		t.Error("UUID bölmagan qiymat özgardi")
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
