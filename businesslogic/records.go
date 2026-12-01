package businesslogic

import (
	"fmt"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Ushbu fayl — hujjatga bo'ysunuvchi ma'lumot registri (InformationRegisterDef.
// Recorder, 2026-09-14) uchun "core" qatlam: movement.go/ledger.go
// tengdoshi, Tengo'ni import qilmaydi. Tengo qismi — `records.<Nom>.add`
// adapteri — adapter.go'da.

// InfoRecord — skript `records.<Nom>.add(...)` bilan yozgan, hali BAZAGA
// YOZILMAGAN ma'lumot registri qatori (Movement/Entry bilan bir xil "bufer"
// tamoyili).
//
// Fields — BARCHA o'lchovlar va BARCHA maydonlar (jadvalda NOT NULL),
// convertFieldValue orqali tekshirilgan Go-native qiymatlar.
// recorder_id/recorder_type/line_no/period — skript BERMAYDI, PostDocument
// to'ldiradi (period — hujjatning Input.Period'i).
type InfoRecord struct {
	Register string
	Fields   map[string]interface{}
}

// implicitInfoRecordFields — skript bera olmaydigan (engine to'ldiradigan
// yoki jadvalning xizmat) ustunlari.
var implicitInfoRecordFields = map[string]bool{
	"id":            true,
	"recorder_id":   true,
	"recorder_type": true,
	"line_no":       true,
	"period":        true,
	"created_at":    true,
	"updated_at":    true,
}

// validateInfoRecordFields — `records.<Nom>.add(fieldsMap)`ning xom
// fieldsMap'ini InformationRegisterDef bo'yicha tekshiradi: faqat e'lon
// qilingan o'lchov/maydonlar, hammasi majburiy, turlar convertFieldValue
// qoidasiga ko'ra (decimal — faqat Decimal/matn, float emas). Registr mavjudligi
// va recorder: true ekani adapter'da (recordsNamespace.IndexGet) tekshiriladi.
func validateInfoRecordFields(ir *metadata.InformationRegisterDef, raw map[string]interface{}) (InfoRecord, error) {
	out := make(map[string]interface{}, len(raw))
	for name, v := range raw {
		if implicitInfoRecordFields[name] {
			return InfoRecord{}, fmt.Errorf("businesslogic: records.%s.add: %q maydonini skript bera olmaydi — buni PostDocument avtomatik to'ldiradi", ir.Name, name)
		}
		kind := "Dimension"
		f, ok := ir.Dim(name)
		if !ok {
			kind = "Field"
			f, ok = ir.Field(name)
		}
		if !ok {
			return InfoRecord{}, fmt.Errorf("businesslogic: records.%s.add: InformationRegister.%s'da %q nomli o'lchov yoki maydon yo'q", ir.Name, ir.Name, name)
		}
		converted, err := convertFieldValue(f, v)
		if err != nil {
			return InfoRecord{}, fmt.Errorf("businesslogic: records.%s.add: %s.%s: %w", ir.Name, kind, name, err)
		}
		out[name] = converted
	}
	for _, group := range [][]metadata.FieldDef{ir.Dimensions, ir.Fields} {
		for _, f := range group {
			if _, ok := out[f.Name]; !ok {
				return InfoRecord{}, fmt.Errorf("businesslogic: records.%s.add: %q berilmagan (barcha o'lchov va maydonlar majburiy)", ir.Name, f.Name)
			}
		}
	}
	return InfoRecord{Register: ir.Name, Fields: out}, nil
}
