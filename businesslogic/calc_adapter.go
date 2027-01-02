package businesslogic

import (
	"context"
	"fmt"

	"github.com/d5/tengo/v2"
	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
)

// `calculations` global'i (2026-10-02): calculations.<Reg>.add({...}) va calculations.<Reg>.evaluate(type, input).

type calculationsNamespace struct {
	tengo.ObjectImpl
	ctx       context.Context
	reg       *metadata.SchemaRegistry
	collector *[]CalcEntry
}

func (m *calculationsNamespace) TypeName() string   { return "calculations" }
func (m *calculationsNamespace) String() string     { return "<calculations>" }
func (m *calculationsNamespace) IsFalsy() bool      { return false }
func (m *calculationsNamespace) Copy() tengo.Object { return m }

func (m *calculationsNamespace) IndexGet(index tengo.Object) (tengo.Object, error) {
	key, ok := index.(*tengo.String)
	if !ok {
		return nil, tengo.ErrInvalidIndexType
	}
	cr, ok := m.reg.CalculationRegister(key.Value)
	if !ok {
		return nil, fmt.Errorf("businesslogic: calculations.%s: noma'lum CalculationRegister", key.Value)
	}
	if cr.Chart() == nil {
		return nil, fmt.Errorf("businesslogic: calculations.%s: hisob-kitob turlari rejasi bog'lanmagan", key.Value)
	}
	return &calcHandle{ctx: m.ctx, reg: m.reg, cr: cr, collector: m.collector}, nil
}

type calcHandle struct {
	tengo.ObjectImpl
	ctx       context.Context
	reg       *metadata.SchemaRegistry
	cr        *metadata.CalculationRegisterDef
	collector *[]CalcEntry
}

func (h *calcHandle) TypeName() string   { return "calculations-handle" }
func (h *calcHandle) String() string     { return fmt.Sprintf("<calculations.%s>", h.cr.Name) }
func (h *calcHandle) IsFalsy() bool      { return false }
func (h *calcHandle) Copy() tengo.Object { return h }

func (h *calcHandle) IndexGet(index tengo.Object) (tengo.Object, error) {
	key, ok := index.(*tengo.String)
	if !ok {
		return nil, tengo.ErrInvalidIndexType
	}
	switch key.Value {
	case "add":
		return &tengo.UserFunction{Name: "add", Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("businesslogic: calculations.%s.add(fieldsMap) 1 ta argument talab qiladi, %d ta berildi", h.cr.Name, len(args))
			}
			raw, err := mapArgToGo(args[0])
			if err != nil {
				return nil, fmt.Errorf("businesslogic: calculations.%s.add: %w", h.cr.Name, err)
			}
			e, err := validateCalcEntry(h.cr, raw)
			if err != nil {
				return nil, err
			}
			*h.collector = append(*h.collector, e)
			return tengo.UndefinedValue, nil
		}}, nil
	case "evaluate":
		return &tengo.UserFunction{Name: "evaluate", Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 2 {
				return nil, fmt.Errorf("businesslogic: calculations.%s.evaluate(type, input) 2 ta argument talab qiladi, %d ta berildi", h.cr.Name, len(args))
			}
			typ, ok := args[0].(*tengo.String)
			if !ok {
				return nil, fmt.Errorf("businesslogic: calculations.%s.evaluate: birinchi argument — hisob-kitob turi nomi (matn)", h.cr.Name)
			}
			input, err := mapArgToGo(args[1])
			if err != nil {
				return nil, fmt.Errorf("businesslogic: calculations.%s.evaluate: %w", h.cr.Name, err)
			}
			res, err := evaluateCalculation(h.ctx, h.reg, h.cr, typ.Value, input)
			if err != nil {
				return nil, err
			}
			out := &tengo.Map{Value: make(map[string]tengo.Object, len(res))}
			for k, v := range res {
				d, derr := decimal.NewFromString(fmt.Sprint(v))
				if derr != nil {
					return nil, fmt.Errorf("businesslogic: calculations.%s.evaluate: natija %q son emas: %w", h.cr.Name, k, derr)
				}
				out.Value[k] = &Decimal{Value: d}
			}
			return out, nil
		}}, nil
	}
	return nil, fmt.Errorf("businesslogic: calculations.%s: noma'lum metod %q (add, evaluate)", h.cr.Name, key.Value)
}

func newCalculationsGlobal(ctx context.Context, reg *metadata.SchemaRegistry, collector *[]CalcEntry) *calculationsNamespace {
	return &calculationsNamespace{ctx: ctx, reg: reg, collector: collector}
}

// EvaluateCalculation — hisob-kitob turining formulasini (CalculationTypeDef.TengoScript) bajaradi: skriptga
// `input` (xarita; decimal — MATN yoki Decimal), `decimal`, `reject` beriladi; skript `result` xaritasiga resurs
// qiymatlarini yozadi (faqat registr resurslari). Natija — kanonik qiymatlar (decimal — MATN). Bazaga tegmaydi.
func EvaluateCalculation(cr *metadata.CalculationRegisterDef, typeName string, input map[string]interface{}) (map[string]interface{}, error) {
	return EvaluateCalculationWith(nil, cr, typeName, input)
}

// EvaluateCalculationWith — reg berilsa formula sxemaning umumiy modullarini (`import("nom")`) ko'radi (2026-12-01, O5).
func EvaluateCalculationWith(reg *metadata.SchemaRegistry, cr *metadata.CalculationRegisterDef, typeName string, input map[string]interface{}) (map[string]interface{}, error) {
	return evaluateCalculation(nil, reg, cr, typeName, input)
}

func evaluateCalculation(ctx context.Context, reg *metadata.SchemaRegistry, cr *metadata.CalculationRegisterDef, typeName string, input map[string]interface{}) (map[string]interface{}, error) {
	ct, ok := cr.Chart().Type(typeName)
	if !ok {
		return nil, fmt.Errorf("businesslogic: ChartOfCalculations.%s'da %q hisob-kitob turi yo'q", cr.Chart().Name, typeName)
	}
	if ct.TengoScript == "" {
		return nil, fmt.Errorf("businesslogic: hisob-kitob turi %q formulasi (script) e'lon qilinmagan", typeName)
	}
	if input == nil {
		input = map[string]interface{}{}
	}
	s := newScript(reg, ct.TengoScript)
	for name, v := range map[string]interface{}{
		"input": input, "decimal": NewDecimalConstructor(), "reject": newRejectFunction(),
		"result": map[string]interface{}{},
	} {
		if err := s.Add(name, v); err != nil {
			return nil, fmt.Errorf("businesslogic: formula: %s global'i qo'shilmadi: %w", name, err)
		}
	}
	compiled, err := runScript(ctx, s, ScriptTimeout)
	if err != nil {
		return nil, fmt.Errorf("businesslogic: formula %q: skript ijrosida xato: %w", typeName, err)
	}
	result := compiled.Get("result").Object()
	if err := noSelfRef("result", result); err != nil {
		return nil, fmt.Errorf("businesslogic: formula %q: %w", typeName, err)
	}
	rawResult, err := mapArgToGo(result)
	if err != nil {
		return nil, fmt.Errorf("businesslogic: formula %q: result xarita bo'lishi kerak: %w", typeName, err)
	}
	out := make(map[string]interface{}, len(rawResult))
	for name, v := range rawResult {
		f, ok := cr.Res(name)
		if !ok {
			return nil, fmt.Errorf("businesslogic: formula %q: result.%s — CalculationRegister.%s'da bunday resurs yo'q", typeName, name, cr.Name)
		}
		cv, err := convertFieldValue(f, v)
		if err != nil {
			return nil, fmt.Errorf("businesslogic: formula %q: result.%s: %w", typeName, name, err)
		}
		out[name] = cv
	}
	return out, nil
}
