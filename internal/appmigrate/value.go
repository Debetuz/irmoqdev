package appmigrate

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// value - skript bergan qiymat maydon turiga mos körinişda, oddiy yoziş yölidagidek (2026-12-28, Codex topilmasi). Avval u
// matnga aylantirilardi: SQLite'da mantiqiy ustunga "true" matni tuşib, yozuv öqilmay qolardi, "12.5" esa kasr ustunining
// tekşiruvidan ötmasdi. Turga mos kelmagan qiymat ikkala bazada ham xato. Matn bölmagan maydonda "" - qiymatsiz.
func (t migTx) value(f metadata.FieldDef, v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	s := strings.TrimSpace(fmt.Sprint(v))
	bad := func(want string) error {
		return fmt.Errorf("%q maydoni uchun qiymat mos emas: %q (kutilgani - %s)", f.Name, s, want)
	}
	if _, ok := f.RefChartOfCharacteristics(); ok { // havola emas, xususiyatlar JSON matni
		return s, nil
	}
	switch f.Type {
	case metadata.TypeBool, metadata.TypeInt64, metadata.TypeDecimal, metadata.TypeTimestamp, metadata.TypeUUID, metadata.TypeRef:
		if s == "" {
			return nil, nil
		}
	}
	switch f.Type {
	case metadata.TypeBool:
		b, err := strconv.ParseBool(strings.ToLower(s))
		if err != nil {
			return nil, bad("true yoki false")
		}
		return b, nil
	case metadata.TypeInt64, metadata.TypeDecimal:
		if err := metadata.DecimalTextOK(s); err != nil {
			return nil, bad("son")
		}
		d, err := decimal.NewFromString(s)
		if err != nil {
			return nil, bad("son")
		}
		if f.Type == metadata.TypeInt64 {
			if !d.IsInteger() || !d.BigInt().IsInt64() {
				return nil, bad("butun son")
			}
			return d.IntPart(), nil
		}
		d = d.Round(int32(f.Scale))
		if d.Abs().GreaterThanOrEqual(decimal.New(1, int32(f.Precision-f.Scale))) {
			return nil, bad(fmt.Sprintf("%d xonadan oşmagan son, %d tasi kasr", f.Precision, f.Scale))
		}
		return d.StringFixed(int32(f.Scale)), nil
	case metadata.TypeTimestamp:
		// Qabul qilinadigan yozuvlar registr kalitidagidek (mintaqasizi - UTC).
		text, _ := storage.RegisterKeys{}.Value(f.Type, v).(string)
		at, err := time.Parse(time.RFC3339Nano, text)
		if err != nil {
			return nil, bad("2026-05-01T00:00:00Z")
		}
		return t.time(at), nil
	case metadata.TypeUUID, metadata.TypeRef:
		id, _ := storage.RegisterKeys{}.Value(f.Type, s).(string)
		if _, err := uuid.Parse(id); err != nil {
			return nil, bad("yozuv identifikatori, UUID")
		}
		return id, nil
	}
	return fmt.Sprint(v), nil
}

// time - vaqt qiymati: SQLite'da matn, PostgreSQL'da TIMESTAMPTZ.
func (t migTx) time(at time.Time) any {
	if t.pg {
		return at.UTC()
	}
	return at.UTC().Format("2006-01-02T15:04:05.000000000Z")
}

func fieldNamed(fields []metadata.FieldDef, name string) (metadata.FieldDef, bool) {
	for _, f := range fields {
		if f.Name == name {
			return f, true
		}
	}
	return metadata.FieldDef{}, false
}
