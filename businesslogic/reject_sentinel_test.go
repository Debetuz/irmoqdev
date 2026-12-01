package businesslogic

import (
	"errors"
	"strings"
	"testing"
)

// TestReject_IsErrRejected — ataylab rad etish (reject) ErrRejected sifatida
// taniladi; boshqa skript xatolari va reject()ning noto'g'ri chaqiruvi — yo'q
// (2026-09-14, API: 422 va 400 farqi shunga tayanadi).
func TestReject_IsErrRejected(t *testing.T) {
	reg := testRegistry(t)

	_, err := Run(reg, `reject("qoldiq yetarli emas")`, ScriptContext{})
	if !errors.Is(err, ErrRejected) {
		t.Fatalf("reject() xatosi ErrRejected bo'lishi kerak edi: %v", err)
	}

	for _, script := range []string{
		`x := decimal("1") / decimal("0")`, // runtime xato (nolga bo'lish)
		`reject()`,                         // reject'ning noto'g'ri chaqiruvi
		`reject(123)`,
	} {
		_, err := Run(reg, script, ScriptContext{})
		if err == nil {
			t.Errorf("%q: xato kutilgandi", script)
			continue
		}
		if errors.Is(err, ErrRejected) {
			t.Errorf("%q: dasturiy xato ErrRejected deb tanilmasligi kerak edi: %v", script, err)
		}
	}
}

func TestReject_RejectErrorCarriesMessage(t *testing.T) {
	reg := balancesRegistry(t)
	_, err := Run(reg, `reject("omborda yetarli emas")`, ScriptContext{})
	var re *RejectError
	if !errors.As(err, &re) || re.Message != "omborda yetarli emas" {
		t.Fatalf("RejectError kutilgandi: %v", err)
	}
	if !errors.Is(err, ErrRejected) || !strings.Contains(err.Error(), "skript rad etdi: omborda yetarli emas") {
		t.Errorf("ErrRejected zanjiri/matni: %v", err)
	}
}
