package query

import (
	"fmt"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// `query:` manbali hisobot uchun ko'prik (2026-09-23). metadata paketi `query`ni
// import qila olmaydi (aylanma bog'liqlik), shuning uchun sxema yuklovchisi
// hook orqali shu yerga murojaat qiladi: so'rov matni tahlil qilinadi va
// natija ustunlari/parametrlari hisobot maydonlariga aylantiriladi.
//
// Buni ishlatadigan dastur `query` paketini import qilishi shart (`api` qiladi);
// aks holda `query:` manbali hisobot sxema yuklashda aniq xato bilan rad etiladi.
func init() { metadata.ReportQueryFields = reportQuerySchema }

func reportQuerySchema(src string, reg *metadata.SchemaRegistry) (*metadata.ReportQuerySchema, error) {
	plan, err := Prepare(src, reg)
	if err != nil {
		return nil, err
	}
	out := &metadata.ReportQuerySchema{}
	seen := map[string]bool{}
	for _, c := range plan.Columns {
		if seen[c.Name] {
			return nil, fmt.Errorf("natija ustuni %q takrorlandi — AS bilan boshqa nom bering", c.Name)
		}
		seen[c.Name] = true
		f := reportField(c.Name, c.Type)
		if c.Ref != "" {
			if rf, ok := reg.RefField(c.Name, c.Ref); ok {
				f = rf // havola: UI nom bilan ko'rsatadi (2026-12-01)
			}
		}
		out.Fields = append(out.Fields, f)
	}
	for _, p := range plan.Params {
		if p.Rows != nil {
			return nil, fmt.Errorf("&%s - qatorlar jadvali: hisobot va dataset parametri bitta qiymat böladi, jadvalni faqat skript (query.run) va API beradi", p.Name)
		}
		f := reportField(p.Name, p.Type)
		if p.Ref != "" {
			if rf, ok := reg.RefField(p.Name, p.Ref); ok {
				f = rf // havola bilan solishtirilgan parametr: formada ro'yxatdan tanlanadi (2026-12-15)
			}
		}
		out.Params = append(out.Params, f)
	}
	return out, nil
}

// reportField — so'rov ustuni/parametrini oddiy hisobot maydoniga aylantiradi. Havola
// nishoni ma'lum bo'lsa (ustunda PlanColumn.Ref, parametrda PlanParam.Ref) chaqiruvchi
// uni reg.RefField bilan almashtiradi — UI nom bilan ko'rsatadi va ro'yxatdan tanlatadi.
func reportField(name string, t storage.ColType) metadata.FieldDef {
	f := metadata.FieldDef{Name: name}
	switch t.Kind {
	case storage.ValInt:
		f.Type = metadata.TypeInt64
	case storage.ValDecimal:
		f.Type, f.Precision, f.Scale = metadata.TypeDecimal, t.Precision, t.Scale
	case storage.ValBool:
		f.Type = metadata.TypeBool
	case storage.ValTimestamp:
		f.Type = metadata.TypeTimestamp
	case storage.ValUUID:
		f.Type = metadata.TypeUUID
	default: // ValString, ValNull
		f.Type = metadata.TypeString
	}
	return f
}
