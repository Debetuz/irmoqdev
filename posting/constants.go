package posting

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// LoadConstants — konstantalarning amaldagi qiymatlari (2026-12-01): bazadagi
// qiymat, u berilmagan (NULL) bo'lsa — sxemadagi `default`, u ham bo'lmasa nil.
// Qiymatlar kanonik Go turida: string (ref/uuid/enum ham), int64, bool,
// decimal.Decimal, time.Time. Konstanta e'lon qilinmagan sxemada — bo'sh map.
// Skriptlar (o'tkazish, asosida kiritish, ishlov) va API shu funksiyadan foydalanadi.
func LoadConstants(ctx context.Context, reg *metadata.SchemaRegistry, store storage.Engine) (map[string]any, error) {
	out := make(map[string]any, len(reg.Constants))
	if len(reg.Constants) == 0 {
		return out, nil
	}
	recs, err := store.Find(ctx, storage.Query{
		Table: metadata.ConstantsTable,
		Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: metadata.ConstantsRowID}},
	})
	if err != nil {
		return nil, fmt.Errorf("konstantalarni o'qishda xato: %w", err)
	}
	var row map[string]any
	if len(recs) > 0 {
		row = recs[0].Fields
	}
	for _, c := range reg.Constants {
		v := row[c.Field.Name]
		if v == nil && c.HasDefault {
			v = c.Default
		}
		cv, err := canonicalConstant(c.Field, v)
		if err != nil {
			return nil, fmt.Errorf("konstanta %q: %w", c.Field.Name, err)
		}
		out[c.Field.Name] = cv
	}
	return out, nil
}

func canonicalConstant(f metadata.FieldDef, v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	switch f.Type {
	case metadata.TypeDecimal:
		switch x := v.(type) {
		case string:
			return decimal.NewFromString(x)
		case decimal.Decimal:
			return x, nil
		}
		return decimal.NewFromString(fmt.Sprint(v))
	case metadata.TypeInt64:
		switch x := v.(type) {
		case int64:
			return x, nil
		case string:
			return strconv.ParseInt(x, 10, 64)
		}
	case metadata.TypeBool:
		switch x := v.(type) {
		case bool:
			return x, nil
		case string:
			return x == "true", nil
		case int64:
			return x != 0, nil
		}
	case metadata.TypeTimestamp:
		if t, ok := v.(time.Time); ok {
			return t.UTC(), nil
		}
	}
	if s, ok := v.(string); ok {
		return s, nil
	}
	return v, nil
}
