package businesslogic

import (
	"fmt"

	"github.com/d5/tengo/v2"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Maydon o'zgarganda formada bajariladigan skript (2026-12-01; 1C ПриИзменении,
// OneBase formadagi hodisalar). Hujjat YAML'ida:
//
//	on_change:
//	  rows.item: |
//	    if row.item != "" {
//	      p := query.run("SELECT ...", {Item: row.item})
//	      if len(p) > 0 { set_row({price: p[0].price}) }
//	    }
//
// Global'lar: `header` (formadagi joriy sarlavha qiymatlari, xom), `row` (tabel
// qism maydoni bo'lsa — shu qator, aks holda undefined), `constants`, `query`,
// `decimal`, `reject`, `set_header({...})`, `set_row({...})`. Natija — formaga
// qo'llanadigan o'zgarishlar; BAZAGA HECH NARSA YOZILMAYDI (asosida kiritish kabi).

// OnChangeContext — bitta chaqiruv konteksti.
type OnChangeContext struct {
	Target    *metadata.DocumentDef
	Section   string // "" — sarlavha maydoni
	Header    map[string]interface{}
	Row       map[string]interface{}
	Query     QueryRunner
	Constants map[string]interface{}
}

// OnChangeResult — formaga qo'llanadigan qiymatlar (kanonik: decimal — matn).
type OnChangeResult struct {
	Header map[string]interface{} `json:"header"`
	Row    map[string]interface{} `json:"row,omitempty"`
}

// RunOnChange — on_change skriptini bajaradi.
func RunOnChange(reg *metadata.SchemaRegistry, script string, ctx OnChangeContext) (*OnChangeResult, error) {
	if reg == nil || ctx.Target == nil {
		return nil, fmt.Errorf("businesslogic: RunOnChange: reg yoki hujjat berilmagan")
	}
	if ctx.Section != "" {
		if _, ok := ctx.Target.TabularSections[ctx.Section]; !ok {
			return nil, fmt.Errorf("businesslogic: RunOnChange: Document.%s'da %q tabel qismi yo'q", ctx.Target.Name, ctx.Section)
		}
	}
	res := &OnChangeResult{Header: map[string]interface{}{}}
	s := newScript(reg, script)

	header := ctx.Header
	if header == nil {
		header = map[string]interface{}{}
	}
	if err := s.Add("header", header); err != nil {
		return nil, fmt.Errorf("businesslogic: RunOnChange: header: %w", err)
	}
	var row interface{} = tengo.UndefinedValue
	if ctx.Section != "" {
		res.Row = map[string]interface{}{}
		r := ctx.Row
		if r == nil {
			r = map[string]interface{}{}
		}
		row = r
	}
	if err := s.Add("row", row); err != nil {
		return nil, fmt.Errorf("businesslogic: RunOnChange: row: %w", err)
	}

	setHeader := &tengo.UserFunction{Name: "set_header", Value: func(args ...tengo.Object) (tengo.Object, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("set_header(fields) 1 ta argument talab qiladi")
		}
		raw, err := mapArgToGo(args[0])
		if err != nil {
			return nil, fmt.Errorf("set_header: %w", err)
		}
		vals, err := validateFillHeader(ctx.Target, raw)
		if err != nil {
			return nil, err
		}
		for k, v := range vals {
			res.Header[k] = v
		}
		return tengo.UndefinedValue, nil
	}}
	setRow := &tengo.UserFunction{Name: "set_row", Value: func(args ...tengo.Object) (tengo.Object, error) {
		if ctx.Section == "" {
			return nil, fmt.Errorf("set_row: bu sarlavha maydoni skripti (qator yo'q)")
		}
		if len(args) != 1 {
			return nil, fmt.Errorf("set_row(fields) 1 ta argument talab qiladi")
		}
		raw, err := mapArgToGo(args[0])
		if err != nil {
			return nil, fmt.Errorf("set_row: %w", err)
		}
		vals, err := validateFillRow(ctx.Target, ctx.Section, raw)
		if err != nil {
			return nil, err
		}
		for k, v := range vals {
			res.Row[k] = v
		}
		return tengo.UndefinedValue, nil
	}}
	for _, a := range []struct {
		name string
		v    tengo.Object
	}{
		{"set_header", setHeader},
		{"set_row", setRow},
		{"decimal", NewDecimalConstructor()},
		{"reject", newRejectFunction()},
		{"query", newQueryGlobal(ctx.Query)},
	} {
		if err := s.Add(a.name, a.v); err != nil {
			return nil, fmt.Errorf("businesslogic: RunOnChange: %s: %w", a.name, err)
		}
	}
	if err := addConstantsGlobal(s, ctx.Constants); err != nil {
		return nil, err
	}
	if _, err := runScript(nil, s, ScriptTimeout); err != nil {
		return nil, fmt.Errorf("businesslogic: RunOnChange: %s: %w", ctx.Target.Name, err)
	}
	return res, nil
}
