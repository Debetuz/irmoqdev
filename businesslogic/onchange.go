package businesslogic

import (
	"context"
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
//
// Tabel qismlari (2026-12-07, P2): `section_rows("rows")` — formadagi joriy qatorlar
// (xom qiymatlar), `set_rows("rows", [...])` — qism qatorlarini almashtiradi,
// `add_row("rows", {...})` — qator qo'shadi, `clear_rows("rows")` — tozalaydi.
// Shu muhit forma buyruqlarida (`form_commands:`) ham ishlatiladi.

// OnChangeContext — bitta chaqiruv konteksti.
type OnChangeContext struct {
	Target    *metadata.DocumentDef
	Section   string // "" — sarlavha maydoni
	Header    map[string]interface{}
	Row       map[string]interface{}
	Query     QueryRunner
	Constants map[string]interface{}
	// Timer - `every` li forma buyruği: stop_timer() faqat şunda işlaydi.
	Timer bool
	// Sections — formadagi joriy tabel qism qatorlari (xom; section_rows(...) shularni beradi).
	Sections map[string][]map[string]interface{}

	// QueryPrivileged - query.privileged: foydalanuvçining qator çeklovisiz (2026-12-27). nil - skriptda aniq xato.
	QueryPrivileged QueryRunner

	// Open - `on_open` (forma oçildi): `row`/`set_row` örniga `is_new`, `id` va `user`. ID böş - yangi hujjat; saqlangan
	// hujjatda formani özgartiruvçi funksiyalar xato beradi.
	Open     bool
	ID, User string

	// Ctx va Debug - faqat veb-otladchikda (HookContext'dagidek).
	Ctx   context.Context
	Debug Debugger
}

// SectionChange — tabel qismiga qo'llanadigan o'zgarish: Replace bo'lsa formadagi qatorlar
// Rows bilan almashtiriladi (bo'sh Rows — tozalash), aks holda Rows oxiriga qo'shiladi.
type SectionChange struct {
	Replace bool                     `json:"replace"`
	Rows    []map[string]interface{} `json:"rows"`
}

// OnChangeResult — formaga qo'llanadigan qiymatlar (kanonik: decimal — matn).
type OnChangeResult struct {
	Header map[string]interface{} `json:"header"`
	Row    map[string]interface{} `json:"row,omitempty"`
	// Sections — set_rows/add_row/clear_rows natijasi (faqat o'zgargan qismlar).
	Sections map[string]*SectionChange `json:"sections,omitempty"`
	// Messages — user_message(...) (2026-12-07).
	Messages []string `json:"messages,omitempty"`
	// StopTimer - stop_timer(): forma taymeri qayta oçilgunça töxtaydi.
	StopTimer bool `json:"stop_timer,omitempty"`
}

// RunOnChange — on_change, forma buyruği va on_open (ctx.Open; 1C ПриОткрытии) skriptini bajaradi. on_open yangi hujjat
// formasini töldiradi, saqlanganida faqat xabar beradi:
//
//	on_open: |
//	  if is_new { set_header({author: user}) }
//	  if !is_new && header.urgent { user_message("Şoşilinç buyurtma") }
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
	names := []string{"header", "constants"}
	if ctx.Open {
		names = append(names, "is_new", "id", "user")
	} else {
		names = append(names, "row")
	}
	s, limit := prepareDebug(reg, "", script, names, ctx.Debug)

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
	sectionArg := func(fn string, o tengo.Object) (string, error) {
		name, ok := tengo.ToString(o)
		if _, isStr := o.(*tengo.String); !isStr || !ok {
			return "", fmt.Errorf("%s: birinchi argument tabel qism nomi (matn) bo'lishi kerak", fn)
		}
		if _, exists := ctx.Target.TabularSections[name]; !exists {
			return "", fmt.Errorf("%s: Document.%s'da %q tabel qismi yo'q", fn, ctx.Target.Name, name)
		}
		return name, nil
	}
	change := func(name string) *SectionChange {
		if res.Sections == nil {
			res.Sections = map[string]*SectionChange{}
		}
		c := res.Sections[name]
		if c == nil {
			c = &SectionChange{Rows: []map[string]interface{}{}}
			res.Sections[name] = c
		}
		return c
	}
	rowOf := func(fn, name string, o tengo.Object) (map[string]interface{}, error) {
		raw, err := mapArgToGo(o)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", fn, err)
		}
		return validateFillRow(ctx.Target, name, raw)
	}
	sectionRows := &tengo.UserFunction{Name: "section_rows", Value: func(args ...tengo.Object) (tengo.Object, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("section_rows(section) 1 ta argument talab qiladi")
		}
		name, err := sectionArg("section_rows", args[0])
		if err != nil {
			return nil, err
		}
		arr := &tengo.Array{}
		for _, r := range ctx.Sections[name] {
			o, err := tengo.FromInterface(r)
			if err != nil {
				return nil, fmt.Errorf("section_rows: %w", err)
			}
			arr.Value = append(arr.Value, o)
		}
		return arr, nil
	}}
	setRows := &tengo.UserFunction{Name: "set_rows", Value: func(args ...tengo.Object) (tengo.Object, error) {
		if len(args) != 2 {
			return nil, fmt.Errorf("set_rows(section, rows) 2 ta argument talab qiladi")
		}
		name, err := sectionArg("set_rows", args[0])
		if err != nil {
			return nil, err
		}
		elems, err := iterElems(args[1], "set_rows")
		if err != nil {
			return nil, err
		}
		rows := make([]map[string]interface{}, 0, len(elems))
		for _, e := range elems {
			r, err := rowOf("set_rows", name, e)
			if err != nil {
				return nil, err
			}
			rows = append(rows, r)
		}
		c := change(name)
		c.Replace, c.Rows = true, rows
		return tengo.UndefinedValue, nil
	}}
	addRow := &tengo.UserFunction{Name: "add_row", Value: func(args ...tengo.Object) (tengo.Object, error) {
		if len(args) != 2 {
			return nil, fmt.Errorf("add_row(section, fields) 2 ta argument talab qiladi")
		}
		name, err := sectionArg("add_row", args[0])
		if err != nil {
			return nil, err
		}
		r, err := rowOf("add_row", name, args[1])
		if err != nil {
			return nil, err
		}
		c := change(name)
		c.Rows = append(c.Rows, r)
		return tengo.UndefinedValue, nil
	}}
	stopTimer := &tengo.UserFunction{Name: "stop_timer", Value: func(args ...tengo.Object) (tengo.Object, error) {
		if len(args) != 0 {
			return nil, fmt.Errorf("stop_timer() argumentsiz çaqiriladi")
		}
		if !ctx.Timer {
			return nil, fmt.Errorf("stop_timer: faqat `every` li forma buyruğida (form_commands)")
		}
		res.StopTimer = true
		return tengo.UndefinedValue, nil
	}}
	clearRows := &tengo.UserFunction{Name: "clear_rows", Value: func(args ...tengo.Object) (tengo.Object, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("clear_rows(section) 1 ta argument talab qiladi")
		}
		name, err := sectionArg("clear_rows", args[0])
		if err != nil {
			return nil, err
		}
		c := change(name)
		c.Replace, c.Rows = true, []map[string]interface{}{}
		return tengo.UndefinedValue, nil
	}}
	type global struct {
		name string
		v    interface{}
	}
	globals := []global{
		{"set_header", setHeader},
		{"section_rows", sectionRows},
		{"user_message", newUserMessageFunction(ctx.Ctx, &res.Messages)},
		{"set_rows", setRows},
		{"add_row", addRow},
		{"clear_rows", clearRows},
		{"stop_timer", stopTimer},
		{"decimal", NewDecimalConstructor()},
		{"reject", newRejectFunction()},
		{"query", newQueryGlobal(ctx.Query, ctx.QueryPrivileged, reg)},
	}
	if ctx.Open {
		globals = append(globals, global{"is_new", ctx.ID == ""}, global{"id", ctx.ID}, global{"user", ctx.User})
		if ctx.ID != "" { // oçişning özi saqlangan hujjatni özgartirmaydi: forma "saqlanmagan" bölib qolardi
			for _, f := range []*tengo.UserFunction{setHeader, setRows, addRow, clearRows} {
				f.Value = func(...tengo.Object) (tengo.Object, error) {
					return nil, fmt.Errorf("%s: on_open saqlangan hujjatni özgartirmaydi - `if is_new { ... }` içida işlating", f.Name)
				}
			}
		}
	} else {
		globals = append(globals, global{"row", row}, global{"set_row", setRow})
	}
	for _, a := range globals {
		if err := s.Add(a.name, a.v); err != nil {
			return nil, fmt.Errorf("businesslogic: RunOnChange: %s: %w", a.name, err)
		}
	}
	if err := addConstantsGlobal(s, ctx.Constants); err != nil {
		return nil, err
	}
	if _, err := runScript(ctx.Ctx, s, limit); err != nil {
		return nil, fmt.Errorf("businesslogic: RunOnChange: %s: %w", ctx.Target.Name, err)
	}
	return res, nil
}
