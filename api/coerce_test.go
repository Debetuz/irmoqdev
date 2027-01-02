package api

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// coerceValue/coerceFields/jsonKindOf — DB'siz unit testlar (2026-09-14,
// "qo'shimcha test qamrovi"). Eng muhimi — AGENTS.md rule 1'ning HTTP
// chegarasidagi davomi: decimal maydon uchun JSON SON (json.Number) rad
// etilishi.

func TestCoerceValue_Accepted(t *testing.T) {
	ts := "2026-09-14T10:30:00Z"
	wantTime, _ := time.Parse(time.RFC3339, ts)
	cases := []struct {
		name string
		f    metadata.FieldDef
		in   any
		want any
	}{
		{"decimal matn", metadata.FieldDef{Type: metadata.TypeDecimal}, "123.450", "123.450"},
		{"int son", metadata.FieldDef{Type: metadata.TypeInt64}, json.Number("42"), int64(42)},
		{"bool", metadata.FieldDef{Type: metadata.TypeBool}, true, true},
		{"timestamp", metadata.FieldDef{Type: metadata.TypeTimestamp}, ts, wantTime},
		{"timestamp nano", metadata.FieldDef{Type: metadata.TypeTimestamp}, "2026-09-14T10:30:00.123456789Z", time.Date(2026, 9, 14, 10, 30, 0, 123456000, time.UTC)},
		{"string", metadata.FieldDef{Type: metadata.TypeString}, "abc", "abc"},
		{"uuid", metadata.FieldDef{Type: metadata.TypeUUID}, "0190c0de-0000-7000-8000-000000000001", "0190c0de-0000-7000-8000-000000000001"},
		{"ref", metadata.FieldDef{Type: metadata.TypeRef}, "0190c0de-0000-7000-8000-000000000002", "0190c0de-0000-7000-8000-000000000002"},
		{"enum", metadata.FieldDef{Type: metadata.TypeEnum, Values: []string{"Draft", "Done"}}, "Done", "Done"},
		{"null", metadata.FieldDef{Type: metadata.TypeDecimal}, nil, nil},
	}
	for _, c := range cases {
		got, err := coerceValue(c.f, c.in)
		if err != nil {
			t.Errorf("%s: kutilmagan xato: %v", c.name, err)
			continue
		}
		if gt, ok := got.(time.Time); ok {
			if !gt.Equal(c.want.(time.Time)) {
				t.Errorf("%s: got=%v want=%v", c.name, got, c.want)
			}
			continue
		}
		if got != c.want {
			t.Errorf("%s: got=%#v want=%#v", c.name, got, c.want)
		}
	}
}

func TestCoerceValue_Rejected(t *testing.T) {
	cases := []struct {
		name string
		f    metadata.FieldDef
		in   any
	}{
		// AGENTS.md rule 1: decimal JSON SON sifatida — HAR DOIM rad.
		{"decimal JSON son", metadata.FieldDef{Type: metadata.TypeDecimal}, json.Number("123.45")},
		{"decimal butun JSON son", metadata.FieldDef{Type: metadata.TypeDecimal}, json.Number("100")},
		{"decimal noto'g'ri matn", metadata.FieldDef{Type: metadata.TypeDecimal}, "12,5"},
		{"int kasr", metadata.FieldDef{Type: metadata.TypeInt64}, json.Number("1.5")},
		{"int matn", metadata.FieldDef{Type: metadata.TypeInt64}, "42"},
		{"bool matn", metadata.FieldDef{Type: metadata.TypeBool}, "true"},
		{"timestamp noto'g'ri format", metadata.FieldDef{Type: metadata.TypeTimestamp}, "14.09.2026"},
		{"timestamp son", metadata.FieldDef{Type: metadata.TypeTimestamp}, json.Number("1757845800")},
		{"string son", metadata.FieldDef{Type: metadata.TypeString}, json.Number("1")},
		{"ref obyekt", metadata.FieldDef{Type: metadata.TypeRef}, map[string]any{"id": "x"}},
		{"enum ruxsat etilmagan", metadata.FieldDef{Type: metadata.TypeEnum, Values: []string{"Draft"}}, "Done"},
		{"enum son", metadata.FieldDef{Type: metadata.TypeEnum, Values: []string{"Draft"}}, json.Number("0")},
	}
	for _, c := range cases {
		if got, err := coerceValue(c.f, c.in); err == nil {
			t.Errorf("%s: xato kutilgandi, olingan qiymat: %#v", c.name, got)
		}
	}
}

func TestCoerceValue_TimestampTruncatedToMicrosecond(t *testing.T) {
	f := metadata.FieldDef{Type: metadata.TypeTimestamp}
	cases := []struct {
		name string
		in   string
		want int // nanoseconds component
	}{
		{"nanoseconds trimmed", "2026-09-14T10:30:00.123456789Z", 123456000},
		{"microseconds kept", "2026-09-14T10:30:00.123456Z", 123456000},
		{"seconds only", "2026-09-14T10:30:00Z", 0},
	}
	for _, c := range cases {
		got, err := coerceValue(f, c.in)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if g := got.(time.Time).Nanosecond(); g != c.want {
			t.Errorf("%s: Nanosecond()=%d, want %d", c.name, g, c.want)
		}
	}
}

func TestCoerceValue_DecimalNumberErrorMentionsType(t *testing.T) {
	_, err := coerceValue(metadata.FieldDef{Type: metadata.TypeDecimal}, json.Number("1.1"))
	if err == nil || !strings.Contains(err.Error(), "JSON MATN") || !strings.Contains(err.Error(), "son") {
		t.Fatalf("mijozga tushunarli xabar kutilgandi (JSON MATN talabi + olingan tur), olingani: %v", err)
	}
}

func TestCoerceFields_UnknownFieldAndWrappedError(t *testing.T) {
	known := map[string]metadata.FieldDef{
		"amount": {Name: "amount", Type: metadata.TypeDecimal},
	}
	if _, err := coerceFields(known, map[string]any{"amout": "1.00"}); err == nil || !strings.Contains(err.Error(), "amout") {
		t.Fatalf("noma'lum maydon nomi xabarda bo'lishi kerak: %v", err)
	}
	if _, err := coerceFields(known, map[string]any{"amount": json.Number("1")}); err == nil || !strings.Contains(err.Error(), "amount") {
		t.Fatalf("xato maydon nomi bilan o'ralishi kerak: %v", err)
	}
	out, err := coerceFields(known, map[string]any{"amount": "1.00"})
	if err != nil || out["amount"] != "1.00" {
		t.Fatalf("to'g'ri qiymat: out=%v err=%v", out, err)
	}
}

func TestJSONKindOf(t *testing.T) {
	cases := map[string]any{
		"matn":   "x",
		"son":    json.Number("1"),
		"bool":   false,
		"massiv": []any{},
		"obyekt": map[string]any{},
		"null":   nil,
		"int":    7,
	}
	for want, v := range cases {
		if got := jsonKindOf(v); got != want {
			t.Errorf("jsonKindOf(%#v) = %q, kutilgan %q", v, got, want)
		}
	}
}
