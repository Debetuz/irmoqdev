package businesslogic

import (
	"fmt"

	"github.com/d5/tengo/v2"
	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Hujjat kengaytmasi skripti (B40, 2026-12-01; metadata/extension.go): asos skriptdan keyin bajariladi
// va `doc_movements` global'ini oladi - shu o'tkazishda shu paytgacha yozilgan registr harakatlari:
//
//	for m in doc_movements {
//	    if m.register == "Batches" && m.movement_kind == "expense" { ... m.amount ... }
//	}
//
// Har element - map: `register` (registr nomi) va harakat maydonlari (o'lchovlar, resurslar,
// rekvizitlar, movement_kind). Decimal maydonlar - Decimal (tabiiy operatorlar), qolganlari - oddiy
// qiymatlar. Ro'yxat nusxa: undagi o'zgarish harakatlarga ta'sir qilmaydi.

func docMovementsObject(reg *metadata.SchemaRegistry, prior *RunResult) (tengo.Object, error) {
	arr := &tengo.ImmutableArray{}
	for _, m := range prior.Movements {
		decimals := map[string]bool{}
		if r, ok := reg.Registers[m.Register]; ok {
			for _, group := range [][]metadata.FieldDef{r.Dimensions, r.Resources, r.Attributes} {
				for _, f := range group {
					if f.Type == metadata.TypeDecimal {
						decimals[f.Name] = true
					}
				}
			}
		}
		obj := map[string]tengo.Object{"register": &tengo.String{Value: m.Register}}
		for k, v := range m.Fields {
			if v == nil {
				obj[k] = tengo.UndefinedValue
				continue
			}
			if decimals[k] {
				d, err := decimal.NewFromString(fmt.Sprint(v))
				if err != nil {
					return nil, fmt.Errorf("doc_movements: %s.%s qiymati %q: %w", m.Register, k, v, err)
				}
				obj[k] = &Decimal{Value: d}
				continue
			}
			o, err := tengo.FromInterface(v)
			if err != nil {
				return nil, fmt.Errorf("doc_movements: %s.%s: %w", m.Register, k, err)
			}
			obj[k] = o
		}
		arr.Value = append(arr.Value, &tengo.ImmutableMap{Value: obj})
	}
	return arr, nil
}
