package businesslogic

import (
	"fmt"

	"github.com/d5/tengo/v2"

	"github.com/Debetuz/irmoqdev/metadata"
)

// DatasetPut — işlov skriptida `dataset.put("Nom", qatorlar)` (0.30 BI-1, docs/bi.md): `source: script` dataset nusxasi.
// Bufer: işlov muvaffaqiyatli tugagaç api nusxani almaştiradi (ustunlar va turlar dataset e'loniga qarab tekşiriladi,
// pul/miqdor - decimal(...) yoki matn, float rad etiladi).
type DatasetPut struct {
	Name string
	Rows []map[string]any
}

const datasetMaxRows = 500000

func newDatasetGlobal(list *[]DatasetPut, reg *metadata.SchemaRegistry) *tengo.ImmutableMap {
	return &tengo.ImmutableMap{Value: map[string]tengo.Object{
		"put": &tengo.UserFunction{Name: "put", Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 2 {
				return nil, fmt.Errorf("dataset.put(nom, qatorlar) 2 argument talab qiladi")
			}
			name, ok := tengo.ToString(args[0])
			if !ok || name == "" {
				return nil, fmt.Errorf("dataset.put: nom matn bo'lishi kerak")
			}
			// Yöq dataset (C-F34): avval işlov "tugadi" derdi, maʼlumot esa jurnaldagi bitta qator bilan yöqolardi.
			if reg != nil {
				if ds, ok := reg.Datasets[name]; !ok {
					return nil, fmt.Errorf("dataset.put: sxemada Dataset.%s yöq", name)
				} else if ds.Source != "script" {
					return nil, fmt.Errorf("dataset.put: Dataset.%s manbasi skript emas (source: script kerak)", name)
				}
			}
			var items []tengo.Object
			switch x := args[1].(type) {
			case *tengo.Array:
				items = x.Value
			case *tengo.ImmutableArray:
				items = x.Value
			default:
				return nil, fmt.Errorf("dataset.put: qatorlar massiv bo'lishi kerak")
			}
			if len(items) > datasetMaxRows {
				return nil, fmt.Errorf("dataset.put: %d qatordan ko'p", datasetMaxRows)
			}
			rows := make([]map[string]any, 0, len(items))
			for i, it := range items {
				v, err := tengoToJSON(it)
				if err != nil {
					return nil, fmt.Errorf("dataset.put: %d-qator: %w", i+1, err)
				}
				m, ok := v.(map[string]any)
				if !ok {
					return nil, fmt.Errorf("dataset.put: %d-qator xarita {ustun: qiymat} bo'lishi kerak", i+1)
				}
				rows = append(rows, m)
			}
			for j := range *list {
				if (*list)[j].Name == name {
					(*list)[j].Rows = rows // oxirgi chaqiriq ustun
					return tengo.UndefinedValue, nil
				}
			}
			*list = append(*list, DatasetPut{Name: name, Rows: rows})
			return tengo.UndefinedValue, nil
		}},
	}}
}
