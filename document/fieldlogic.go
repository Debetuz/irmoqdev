package document

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/formula"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Hisoblanadigan maydonlar va shartli majburiylik (2026-12-07, qarang metadata/fieldlogic.go). Qiymatni SERVER
// hisoblaydi: mijoz yuborgan qiymat e'tiborsiz, har yozuvda (yaratish, tahrir - shu jumladan faqat tabel qismi
// o'zgarganda sarlavha jamisi) qayta hisoblanadi. Tartib: avval tabel qatorlari (ustun formulalari e'lon
// tartibida), keyin sarlavha.

// ErrRequiredWhen — shartli majburiy maydon bo'sh.
var ErrRequiredWhen = errors.New("maydon to'ldirilishi shart")

// HasFormulas — hujjatda hisoblanadigan maydon bormi.
func HasFormulas(doc *metadata.DocumentDef) bool {
	for _, f := range doc.HeaderFields {
		if f.Formula != nil {
			return true
		}
	}
	for _, cols := range doc.TabularSections {
		for _, f := range cols {
			if f.Formula != nil {
				return true
			}
		}
	}
	return false
}

func toDecimal(name string, v any) (decimal.Decimal, error) {
	switch x := v.(type) {
	case nil:
		return decimal.Zero, nil
	case string:
		if x == "" {
			return decimal.Zero, nil
		}
		if err := metadata.DecimalTextOK(x); err != nil { // "1e-30000000" - yaxlitlaşda 30 million raqam
			return decimal.Zero, fmt.Errorf("maydon %q: %w", name, err)
		}
		d, err := decimal.NewFromString(x)
		if err != nil {
			return decimal.Zero, fmt.Errorf("maydon %q: son emas (%q)", name, x)
		}
		return d, nil
	case int64:
		return decimal.NewFromInt(x), nil
	case int:
		return decimal.NewFromInt(int64(x)), nil
	case json.Number:
		return toDecimal(name, x.String())
	case decimal.Decimal:
		return x, nil
	}
	return decimal.Zero, fmt.Errorf("maydon %q: son kutilgan, %T", name, v)
}

// roundInputs - kiritilgan decimal qiymatlarni bazada SAQLANADIGAN kasr xonasiga keltiradi (joyida; ortiqça kasri yöq
// qiymat özgarmaydi). Formula ham, şartli majburiylik ham şu qiymatni köradi: decimal(10,2) dagi "0.004" - bu 0, unga
// böliş - nolga böliş (2026-12-28, Codex topilmasi: 1 / 0.004 = 250 hisoblanib, bazada böluvçi 0.00 bölib qolardi).
func roundInputs(fields []metadata.FieldDef, values map[string]any) {
	for _, f := range fields {
		if f.Type != metadata.TypeDecimal || f.Formula != nil || values[f.Name] == nil {
			continue
		}
		d, err := toDecimal(f.Name, values[f.Name])
		if err == nil && -d.Exponent() > int32(f.Scale) { // son bölmasa - tekşiruv rad etadi
			values[f.Name] = d.StringFixed(int32(f.Scale))
		}
	}
}

// formulaValue — natija maydon turida: decimal - shkala bilan matn, int - butun son. false - butun son int64'ga
// sig'maydi (IntPart uni jim boşqa songa aylantirardi; decimal sig'imini baza tekşiradi).
func formulaValue(f metadata.FieldDef, v decimal.Decimal) (any, bool) {
	if f.Type == metadata.TypeInt64 {
		v = v.Round(0)
		return v.IntPart(), v.BigInt().IsInt64()
	}
	return v.StringFixed(int32(f.Scale)), true
}

// evalFormula - formula natijasi. Nolga böliş (böluvçi maydon hali böş yoki nol): ixtiyoriy maydon böş qoladi (keyingi
// formulada va sum() da nol), majburiysi - *FieldError. Butun songa sig'magan natija har doim *FieldError. preview - forma hisobi (/compute): hammasi böş qoladi, saqlaşda
// aytiladi.
func evalFormula(f metadata.FieldDef, env formula.Env, preview bool) (any, error) {
	v, err := f.Formula.Eval(env)
	if errors.Is(err, formula.ErrDivByZero) {
		if f.Optional || preview {
			return nil, nil
		}
		return nil, &FieldError{Field: f.Name, Reason: ReasonDivByZero, Err: fmt.Errorf("maydon %q hisoblanmadi (%s): böluvçi nol yoki kiritilmagan: %w", f.Name, f.Formula.Source(), err)}
	}
	if err != nil {
		return nil, err
	}
	val, ok := formulaValue(f, v)
	if !ok {
		if preview {
			return nil, nil
		}
		return nil, &FieldError{Field: f.Name, Reason: ReasonInvalid, Err: fmt.Errorf("maydon %q: hisoblangan son juda katta, butun son maydoniga sig'maydi (%s = %s)", f.Name, f.Formula.Source(), v.Round(0))}
	}
	return val, nil
}

type rowEnv map[string]any

func (r rowEnv) Value(name string) (decimal.Decimal, error) { return toDecimal(name, r[name]) }
func (r rowEnv) Sum(string, string) (decimal.Decimal, error) {
	return decimal.Zero, errors.New("sum() faqat sarlavhada")
}

type headerEnv struct {
	header   map[string]any
	sections func(sec string) ([]map[string]any, error)
}

func (h headerEnv) Value(name string) (decimal.Decimal, error) {
	return toDecimal(name, h.header[name])
}
func (h headerEnv) Sum(sec, col string) (decimal.Decimal, error) {
	rows, err := h.sections(sec)
	if err != nil {
		return decimal.Zero, err
	}
	total := decimal.Zero
	for _, r := range rows {
		v, err := toDecimal(sec+"."+col, r[col])
		if err != nil {
			return decimal.Zero, err
		}
		total = total.Add(v)
	}
	return total, nil
}

// ApplyFormulas — hisoblanadigan maydonlarni joyida to'ldiradi: avval berilgan tabel qismlari qatorlari, keyin
// sarlavha. values — sarlavha formulasi o'qiydigan qiymatlar (nil - header'ning o'zi; tahrirda joriy qator +
// o'zgarishlar); loadSection — berilmagan tabel qismi qatorlari (tahrirda bazadan; nil - bo'sh).
func ApplyFormulas(doc *metadata.DocumentDef, header map[string]any, values map[string]any, sections map[string][]map[string]any,
	loadSection func(sec string) ([]map[string]any, error)) error {
	if err := applyRowFormulas(doc, sections, false); err != nil {
		return err
	}
	roundInputs(doc.HeaderFields, header)
	return applyHeaderFormulas(doc, header, values, sections, loadSection, false)
}

// PreviewFormulas - ApplyFormulas forma uçun, heç narsa saqlanmaydi: nolga bölingan maydon böş qoladi, qolganlari hisoblanadi.
func PreviewFormulas(doc *metadata.DocumentDef, header map[string]any, sections map[string][]map[string]any) error {
	if err := applyRowFormulas(doc, sections, true); err != nil {
		return err
	}
	roundInputs(doc.HeaderFields, header)
	return applyHeaderFormulas(doc, header, nil, sections, nil, true)
}

func applyRowFormulas(doc *metadata.DocumentDef, sections map[string][]map[string]any, preview bool) error {
	for sec, rows := range sections {
		cols := doc.TabularSections[sec]
		for i, row := range rows {
			roundInputs(cols, row)
			for _, f := range cols {
				if f.Formula == nil {
					continue
				}
				v, err := evalFormula(f, rowEnv(row), preview)
				if err != nil {
					return AtObject(AtRow(fmt.Errorf("%s[%d].%s = %s: %w", sec, i, f.Name, f.Formula.Source(), err), sec, i), metadata.PermDocuments, doc.Name)
				}
				row[f.Name] = v
			}
		}
	}
	return nil
}

func applyHeaderFormulas(doc *metadata.DocumentDef, header, values map[string]any, sections map[string][]map[string]any,
	loadSection func(sec string) ([]map[string]any, error), preview bool) error {
	if values == nil {
		values = header
	}
	env := headerEnv{header: values, sections: func(sec string) ([]map[string]any, error) {
		if rows, ok := sections[sec]; ok {
			return rows, nil
		}
		if loadSection == nil {
			return nil, nil
		}
		return loadSection(sec)
	}}
	for _, f := range doc.HeaderFields {
		if f.Formula == nil {
			continue
		}
		val, err := evalFormula(f, env, preview)
		if err != nil {
			return AtObject(fmt.Errorf("header.%s = %s: %w", f.Name, f.Formula.Source(), err), metadata.PermDocuments, doc.Name)
		}
		header[f.Name] = val
		values[f.Name] = val // keyingi formulalar shu qiymatni ko'radi
	}
	return nil
}

// checkRequiredWhen — shartli majburiy maydonlar (values - hujjatning to'liq sarlavhasi).
func checkRequiredWhen(doc *metadata.DocumentDef, values map[string]any) error {
	for _, f := range doc.HeaderFields {
		if len(f.RequiredWhen) == 0 || !metadata.ConditionsMet(f.RequiredWhen, values, doc.HeaderFields) {
			continue
		}
		if metadata.BlankValue(values[f.Name]) {
			return &FieldError{Group: metadata.PermDocuments, Object: doc.Name, Field: f.Name, Reason: ReasonRequired, Err: fmt.Errorf("%w: %q", ErrRequiredWhen, f.Name)}
		}
	}
	return nil
}

// prepareCreate — yaratishdan oldin: formulalar, tekshiruv, shartli majburiylik.
func prepareCreate(doc *metadata.DocumentDef, header map[string]any, sections map[string][]map[string]any) error {
	if err := ApplyFormulas(doc, header, nil, sections, nil); err != nil {
		return err
	}
	if err := validateHeader(doc, header, true); err != nil {
		return AtObject(err, metadata.PermDocuments, doc.Name)
	}
	if err := validateSections(doc, sections); err != nil {
		return err
	}
	return checkRequiredWhen(doc, header)
}

// prepareUpdate — tahrirda, joriy qator (cur) o'qilgach: sarlavha formulalari va shartli majburiylik joriy holat bilan
// birlashtirilgan qiymatlar ustida (qator formulalari - tekshiruvdan OLDIN, Update boshida). Natija header'ga
// qo'shiladi: faqat tabel qismi o'zgarganda ham jami yangilanadi.
func prepareUpdate(ctx context.Context, store storage.Engine, doc *metadata.DocumentDef, id string, cur storage.Record,
	header map[string]any, sections map[string][]map[string]any) error {
	needRW := false
	for _, f := range doc.HeaderFields {
		if len(f.RequiredWhen) > 0 {
			needRW = true
		}
	}
	if !HasFormulas(doc) && !needRW {
		return nil
	}
	roundInputs(doc.HeaderFields, header)
	merged := make(map[string]any, len(cur.Fields)+len(header))
	for k, v := range cur.Fields {
		merged[k] = v
	}
	for k, v := range header {
		merged[k] = v
	}
	load := func(sec string) ([]map[string]any, error) {
		recs, err := store.Find(ctx, storage.Query{Table: postgres.DocumentSectionTable(doc.Name, sec),
			Where: []storage.Condition{{Column: "doc_id", Op: storage.OpEq, Value: id}}, OrderBy: []string{"line_no"}})
		if err != nil {
			return nil, err
		}
		rows := make([]map[string]any, len(recs))
		for i, r := range recs {
			rows[i] = r.Fields
		}
		return rows, nil
	}
	if err := applyHeaderFormulas(doc, header, merged, sections, load, false); err != nil {
		return err
	}
	return checkRequiredWhen(doc, merged)
}
