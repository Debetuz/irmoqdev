package sqlgen

import (
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

func TestBindArgs(t *testing.T) {
	params := []storage.PlanParam{
		{Name: "D", Type: storage.ColType{Kind: storage.ValDecimal, Precision: 18, Scale: 2}},
		{Name: "N", Type: storage.ColType{Kind: storage.ValInt}},
		{Name: "U", Type: storage.ColType{Kind: storage.ValUUID}},
		{Name: "T", Type: storage.ColType{Kind: storage.ValTimestamp}},
	}
	got, err := BindArgs(params, map[string]any{"D": "10.500", "N": float64(7), "U": "00000000-0000-4000-8000-0000000000A1", "T": "2026-01-02T03:04:05+05:00"})
	if err != nil {
		t.Fatal(err)
	}
	if got[0] != "10.5" || got[1] != int64(7) || got[2] != "00000000-0000-4000-8000-0000000000a1" {
		t.Errorf("normallashtirish: %#v", got)
	}
	if tm := got[3].(time.Time); !tm.Equal(time.Date(2026, 1, 1, 22, 4, 5, 0, time.UTC)) || tm.Location() != time.UTC {
		t.Errorf("vaqt UTC'ga keltirilmadi: %v", tm)
	}
	for name, args := range map[string]map[string]any{
		"float decimal":  {"D": 10.5, "N": 1, "U": "00000000-0000-4000-8000-0000000000a1", "T": "2026-01-01T00:00:00Z"},
		"kasrli butun":   {"D": "1", "N": 1.5, "U": "00000000-0000-4000-8000-0000000000a1", "T": "2026-01-01T00:00:00Z"},
		"noto'g'ri uuid": {"D": "1", "N": 1, "U": "x", "T": "2026-01-01T00:00:00Z"},
		"yetishmaydi":    {"D": "1"},
	} {
		if _, err := BindArgs(params, args); err == nil {
			t.Errorf("%s: xato kutilgan edi", name)
		}
	}
}

func TestDecode(t *testing.T) {
	dec2 := storage.ColType{Kind: storage.ValDecimal, Precision: 18, Scale: 2}
	if v, err := Decode(dec2, []byte("10.5")); err != nil || v != "10.50" {
		t.Errorf("decimal shkalaga keltirish: %v %v", v, err)
	}
	if v, err := Decode(dec2, "10.5000"); err != nil || v != "10.50" {
		t.Errorf("ortiqcha nollar: %v %v", v, err)
	}
	if _, err := Decode(dec2, "10.555"); err == nil || !strings.Contains(err.Error(), "sig'maydi") {
		t.Errorf("shkalaga sig'maydigan qiymat XATO bo'lishi kerak (jim yumaloqlash yo'q): %v", err)
	}
	if _, err := Decode(dec2, 1.5); err == nil {
		t.Error("float natija rad etilishi kerak")
	}
	if v, _ := Decode(storage.ColType{Kind: storage.ValBool}, int64(1)); v != true {
		t.Errorf("bool: %v", v)
	}
	if v, _ := Decode(storage.ColType{Kind: storage.ValTimestamp}, "2026-01-01T00:00:00.500000000Z"); v.(time.Time).Nanosecond() != 500000000 {
		t.Errorf("vaqt: %v", v)
	}
	if v, err := Decode(storage.ColType{Kind: storage.ValString}, nil); v != nil || err != nil {
		t.Errorf("NULL: %v %v", v, err)
	}
}
