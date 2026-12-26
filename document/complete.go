package document

import (
	"fmt"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
)

// IncompleteError - ötkaziladigan hujjatda töldirilmagan majburiy maydonlar (`incomplete_drafts`, 0.59): hammasi birdan,
// foydalanuvçi bittalab topib yurmaydi.
type IncompleteError struct {
	Fields []*FieldError // böş emas; sarlavha, keyin tabel qismlari tartibida
}

// incompleteShown - matnda nomi aytiladigan maydonlar soni.
const incompleteShown = 10

func (e *IncompleteError) Error() string {
	var names []string
	for i, f := range e.Fields {
		if i == incompleteShown {
			names = append(names, fmt.Sprintf("... (jami %d)", len(e.Fields)))
			break
		}
		if f.Section != "" {
			names = append(names, fmt.Sprintf("%s[%d].%s", f.Section, f.Row, f.Field))
		} else {
			names = append(names, f.Field)
		}
	}
	return "majburiy maydonlar töldirilmagan: " + strings.Join(names, ", ")
}

func (e *IncompleteError) Unwrap() error { return e.Fields[0] }

// CheckComplete - hujjatni ötkazişdan oldin: hamma majburiy (şu jumladan şartli majburiy) maydon töldirilganmi. Faqat
// `incomplete_drafts` hujjatda tekşiradi - qolganlarida böş maydon saqlaşdayoq rad etiladi. Xato - *IncompleteError.
//
// wasPosted - hujjat ilgari ötkazilgan edi (qayta ötkaziş navbati, eski holatni tiklaş, almaşuv): qat'iy saqlaş böş matnga
// yöl qöygan va şartli majburiylik keyin eʼlon qilingan bölişi mumkin, bular uni ötkazilmagan holda qoldirmaydi. NULL esa
// faqat yarimta qoralamadan keladi va hamişa rad etiladi.
func CheckComplete(doc *metadata.DocumentDef, header map[string]any, sections map[string][]map[string]any, wasPosted bool) error {
	if !doc.IncompleteDrafts {
		return nil
	}
	var missing []*FieldError
	check := func(section string, row int, fields []metadata.FieldDef, values map[string]any) {
		for _, f := range fields {
			need := f.CanBeBlank() && !f.Optional
			if !wasPosted && len(f.RequiredWhen) > 0 && metadata.ConditionsMet(f.RequiredWhen, values, fields) {
				need = true
			}
			if v := values[f.Name]; need && (v == nil || v == "" && !wasPosted) {
				missing = append(missing, &FieldError{Group: metadata.PermDocuments, Object: doc.Name, Section: section, Row: row, Field: f.Name,
					Reason: ReasonRequired, Err: fmt.Errorf("%w: %q", ErrRequiredWhen, f.Name)})
			}
		}
	}
	check("", 0, doc.HeaderFields, header)
	for _, sec := range doc.TabularOrder {
		for i, row := range sections[sec] {
			check(sec, i+1, doc.TabularSections[sec], row)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return &IncompleteError{Fields: missing}
}
