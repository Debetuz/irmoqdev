package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/posting"
	"github.com/Debetuz/irmoqdev/storage"
)

// statusFor/writeError/parseVersion/parseQueryValue — DB'siz unit testlar
// (2026-09-14, "qo'shimcha test qamrovi").

func TestStatusFor_SentinelMapping(t *testing.T) {
	cases := []struct {
		err  error
		want int
	}{
		{storage.ErrNotFound, http.StatusNotFound},
		{storage.ErrDuplicate, http.StatusConflict},
		{storage.ErrStaleState, http.StatusConflict},
		{storage.ErrAppendOnly, http.StatusConflict},
		{storage.ErrInsufficientStock, http.StatusUnprocessableEntity},
		{businesslogic.ErrRejected, http.StatusUnprocessableEntity},
		{posting.ErrAlreadyPosted, http.StatusConflict},
		{document.ErrAlreadyPosted, http.StatusConflict},
		{document.ErrNotPosted, http.StatusConflict},
		{document.ErrLaterDocumentExists, http.StatusConflict},
		{errors.New("validatsiya xatosi"), http.StatusBadRequest},
	}
	for _, c := range cases {
		// document/posting paketlari kabi IKKI qavat %w bilan o'ralgan holda
		// ham to'g'ri tanilishi kerak.
		wrapped := fmt.Errorf("api: %w", fmt.Errorf("document: %w", c.err))
		if got := statusFor(wrapped); got != c.want {
			t.Errorf("statusFor(%v) = %d, kutilgan %d", c.err, got, c.want)
		}
	}
}

func TestWriteError_JSONBody(t *testing.T) {
	rec := httptest.NewRecorder()
	writeError(rec, fmt.Errorf("catalog %q: %w", "Yoq", storage.ErrNotFound))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status: %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Fatalf("Content-Type: %q", ct)
	}
	var body errorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Error == "" {
		t.Fatalf("{\"error\": ...} shakli kutilgandi: body=%q err=%v", rec.Body.String(), err)
	}
}

func TestParseVersion(t *testing.T) {
	if v, err := parseVersion(json.Number("3")); err != nil || v != 3 {
		t.Fatalf("json.Number: v=%d err=%v", v, err)
	}
	if v, err := parseVersion("7"); err != nil || v != 7 {
		t.Fatalf("raqamli matn: v=%d err=%v", v, err)
	}
	for _, bad := range []any{"x", json.Number("1.5"), true, nil} {
		if _, err := parseVersion(bad); err == nil {
			t.Errorf("parseVersion(%#v): xato kutilgandi", bad)
		}
	}
}

func TestParseQueryValue(t *testing.T) {
	ok := []struct {
		f    metadata.FieldDef
		raw  string
		want any
	}{
		{metadata.FieldDef{Type: metadata.TypeDecimal}, "10.50", "10.50"},
		{metadata.FieldDef{Type: metadata.TypeInt64}, "-5", int64(-5)},
		{metadata.FieldDef{Type: metadata.TypeBool}, "true", true},
		{metadata.FieldDef{Type: metadata.TypeString}, "a b", "a b"},
		{metadata.FieldDef{Type: metadata.TypeEnum}, "Draft", "Draft"},
	}
	for _, c := range ok {
		got, err := parseQueryValue(c.f, c.raw)
		if err != nil || got != c.want {
			t.Errorf("parseQueryValue(%v, %q) = %#v, %v; kutilgan %#v", c.f.Type, c.raw, got, err, c.want)
		}
	}

	got, err := parseQueryValue(metadata.FieldDef{Type: metadata.TypeTimestamp}, "2026-09-14T00:00:00Z")
	if tm, isTime := got.(time.Time); err != nil || !isTime || !tm.Equal(time.Date(2026, 9, 14, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("timestamp: got=%#v err=%v", got, err)
	}

	bad := []struct {
		f   metadata.FieldDef
		raw string
	}{
		{metadata.FieldDef{Type: metadata.TypeDecimal}, "abc"},
		{metadata.FieldDef{Type: metadata.TypeInt64}, "1.5"},
		{metadata.FieldDef{Type: metadata.TypeBool}, "ha"},
		{metadata.FieldDef{Type: metadata.TypeTimestamp}, "2026-09-14"},
	}
	for _, c := range bad {
		if _, err := parseQueryValue(c.f, c.raw); err == nil {
			t.Errorf("parseQueryValue(%v, %q): xato kutilgandi", c.f.Type, c.raw)
		}
	}
}

// Har sentinel o'z barqaror kodini beradi va kod errorCodes ro'yxatida bor
// (2026-09-19, i18n 3-bosqich); javob tanasida `code` bor.
func TestClassify_CodesAndBody(t *testing.T) {
	cases := []struct {
		err  error
		code string
	}{
		{storage.ErrNotFound, "not_found"},
		{storage.ErrDuplicate, "duplicate"},
		{storage.ErrStaleState, "stale_state"},
		{storage.ErrAppendOnly, "append_only"},
		{errRecorderOnly, "recorder_only"},
		{errPredefinedAccount, "predefined_account"},
		{errAccountCodeExists, "account_code_exists"},
		{posting.ErrAlreadyPosted, "already_posted"},
		{document.ErrAlreadyPosted, "already_posted"},
		{posting.ErrMarkedForDeletion, "marked_for_deletion"},
		{document.ErrNotPosted, "not_posted"},
		{document.ErrLaterDocumentExists, "later_document"},
		{storage.ErrInsufficientStock, "insufficient_stock"},
		{businesslogic.ErrRejected, "rejected"},
		{errConfiguratorDisabled, "configurator_disabled"},
		{errors.New("noma'lum"), "invalid_request"},
	}
	known := map[string]bool{}
	for _, c := range errorCodes {
		known[c] = true
	}
	for _, c := range cases {
		_, code := classify(fmt.Errorf("api: %w", c.err))
		if code != c.code {
			t.Errorf("classify(%v) kodi = %q, kutilgan %q", c.err, code, c.code)
		}
		if !known[code] {
			t.Errorf("%q errorCodes'da yo'q", code)
		}
		rec := httptest.NewRecorder()
		writeError(rec, c.err)
		var body errorBody
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Code != c.code {
			t.Errorf("javob tanasida code=%q (kutilgan %q), err=%v", body.Code, c.code, err)
		}
	}
}
