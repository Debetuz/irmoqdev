package schemacheck

import (
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/query"
)

// Skriptdagi maydon nomlari (businesslogic.CheckFields): bu yerda har joyga beriladigan maʼlumot şakli sxemadan olinadi.
// Kalitlar bajaruvçilar beradigani bilan aynan bir xil: posting (scriptContext), api/basedon.go, api/hooks.go,
// api/constants.go (on_change), api/print_layout.go, api/processors.go; mosligini TestFieldsMatchRunners (api) saqlaydi.

// fieldChecks - bitta tekşiruv davomida umumiy: sxema va modullar yozadigan kalitlar.
type fieldChecks struct {
	reg     *metadata.SchemaRegistry // nil - sxema xatoli, tekşirilmaydi
	known   map[string]bool
	writers bool
}

func newFieldChecks(reg *metadata.SchemaRegistry, modules map[string]string) *fieldChecks {
	fc := &fieldChecks{reg: reg, known: map[string]bool{}}
	if reg != nil {
		for _, src := range modules {
			if businesslogic.AssignedKeys(src, fc.known) {
				fc.writers = true
			}
		}
	}
	return fc
}

// check - nomlar (constants, rollar, dataset), maydonlar va sörov matnlari. at - skript işlatiladigan hamma joylar: maydon
// ularning hammasida yöq bölsagina aytiladi (umumiy fayl bor-yöqligini özi tekşirişi mumkin). Böş - faqat sörovlar.
func (fc *fieldChecks) check(src string, at ...Where) []businesslogic.ScriptProblem {
	if fc.reg == nil {
		return nil
	}
	out := businesslogic.CheckNames(fc.reg, src)
	if len(at) == 0 {
		at = []Where{{}}
	}
	for _, w := range at {
		if w.Kind == "processor" && w.Parent == "" {
			out = append(out, businesslogic.CheckAITool(fc.reg, fc.reg.Processors[w.Name], src)...)
		}
	}
	var common, leaks []businesslogic.ScriptProblem
	for i, w := range at {
		pl := fc.place(w)
		pl.Known, pl.Writers, pl.Query, pl.QueryColumns = fc.known, fc.writers, fc.query, fc.queryColumns
		ps := businesslogic.CheckFields(src, pl)
		leaks = append(leaks, businesslogic.CheckHidden(src, pl)...) // bitta joyda çiqsa ham yetarli
		if i == 0 {
			common = ps
			continue
		}
		common = slices.DeleteFunc(common, func(p businesslogic.ScriptProblem) bool {
			return !slices.ContainsFunc(ps, func(q businesslogic.ScriptProblem) bool { return p.Line == q.Line && p.Column == q.Column })
		})
	}
	return slices.Concat(out, common, leaks)
}

func (fc *fieldChecks) queryColumns(text string) []string {
	pq, err := query.Prepare(text, fc.reg)
	if err != nil || len(pq.Columns) == 0 {
		return nil
	}
	cols := make([]string, len(pq.Columns))
	for i, c := range pq.Columns {
		cols[i] = c.Name
	}
	return cols
}

func (fc *fieldChecks) query(text string) *businesslogic.QueryTextError {
	_, err := query.Prepare(text, fc.reg)
	if err == nil {
		return nil
	}
	var se *query.SyntaxError
	var re *query.ResolveError
	switch {
	case errors.As(err, &se):
		return &businesslogic.QueryTextError{Line: se.Pos.Line, Column: se.Pos.Col, Message: se.Msg}
	case errors.As(err, &re):
		return &businesslogic.QueryTextError{Line: re.Pos.Line, Column: re.Pos.Col, Message: re.Msg}
	}
	return &businesslogic.QueryTextError{Line: 1, Column: 1, Message: err.Error()}
}

// FieldsAt - w dagi skriptga beriladigan maʼlumot şakli (haqiqiy bajarilişga mosligini api testi soliştiradi).
func FieldsAt(reg *metadata.SchemaRegistry, w Where) businesslogic.FieldPlace {
	return (&fieldChecks{reg: reg}).place(w)
}

// place - w dagi skriptga beriladigan maʼlumot şakli; nomaʼlum joyda böş.
func (fc *fieldChecks) place(w Where) businesslogic.FieldPlace {
	var pl businesslogic.FieldPlace
	vars := func(name string, s *businesslogic.FieldSet) {
		pl.Vars = map[string]*businesslogic.FieldSet{name: s}
	}
	name := w.Name
	var target *metadata.DocumentDef
	if w.Kind == "document" && w.Parent == "based_on" {
		target, _ = fc.reg.Document(w.Name)
		name = w.Source // böş - `onec:`, manba şaklini 1C belgilaydi
	}
	doc, _ := fc.reg.Document(name)
	switch w.Kind {
	case "document", "document_extension":
		if doc == nil {
			return pl
		}
		switch {
		case w.Parent == "layout":
			vars("header", storedHeader(doc, true))
			pl.Rows = sectionRows(doc)
		case w.Parent == "" && (w.Key == "script" || w.Key == "script_inline"):
			vars("header", storedHeader(doc, false))
			pl.Rows = sectionRows(doc)
		case w.Kind == "document_extension":
		case w.Parent == "based_on":
			vars("source", storedHeader(doc, true))
			pl.Rows = sectionRows(doc)
		case w.Parent == "" && (w.Key == "before_write" || w.Key == "post_question"), w.Parent == "post_external":
			vars("object", formFields("Document."+doc.Name, doc.HeaderFields, "", documentColumns))
			pl.Rows = sectionRows(doc)
			if w.Parent == "post_external" && w.Key == "finish" {
				pl.Vars["response"] = &businesslogic.FieldSet{Object: "response", Names: []string{"status", "body", "json"}}
			}
		case w.Parent == "" && (w.Key == "before_delete" || w.Key == "before_unpost"):
			vars("object", deletedObject(doc))
			pl.Rows = sectionRows(doc)
		case w.Parent == "on_change", w.Parent == "form_commands", w.Parent == "" && w.Key == "on_open":
			vars("header", formFields("Document."+doc.Name, doc.HeaderFields, metadata.DocumentDateColumn, documentColumns))
			pl.Sections = sectionRows(doc)
			if sec, _, ok := strings.Cut(w.Key, "."); ok && w.Parent == "on_change" && pl.Sections[sec] != nil {
				pl.Vars["row"] = pl.Sections[sec]
			}
		}
	case "catalog":
		system := []string{"id", "version", "deleted", "created_at", "updated_at"}
		if cat, ok := fc.reg.Catalog(w.Name); ok && w.Parent == "" && (w.Key == "before_write" || w.Key == "before_delete") {
			vars("object", formFields("Catalog."+cat.Name, cat.Attributes, "", system))
		} else if ok && w.Parent == "layout" { // bosma şakl: saqlangan yozuvning hamma ustuni
			head := formFields("Catalog."+cat.Name, cat.Attributes, "", nil)
			head.Names = append(head.Names, system...)
			vars("header", head)
		}
	case "processor":
		if p, ok := fc.reg.Processor(w.Name); ok {
			vars("params", formFields("Processor."+p.Name+" params", p.Params, "", nil))
		}
	case "http_service":
		vars("request", &businesslogic.FieldSet{Object: "request", Names: []string{"method", "path", "params", "query", "body", "user"}})
	case "chart_of_accounts_mapping":
		if m := fc.reg.ChartsOfAccountsMappings[w.Name]; m != nil {
			vars("entry", mappingEntry(fc.reg, m))
		}
	}
	fc.hide(&pl, w, doc, target)
	return pl
}

// documentColumns - hujjat jadvalining tizim ustunlari.
var documentColumns = []string{"id", "number", metadata.DocumentDateColumn, "posted", "deleted", "version", "created_at", "updated_at", "state"}

// mappingEntry - mapping skriptidagi `entry`: provodka maydonlari va manba rejadagi registrlarning resurslari (qaysi registr tarjima
// qilinişi sörovda tanlanadi, şuning uçun hammasiniki).
func mappingEntry(reg *metadata.SchemaRegistry, m *metadata.ChartOfAccountsMappingDef) *businesslogic.FieldSet {
	s := &businesslogic.FieldSet{Object: "entry",
		Names: []string{"period", "recorder_id", "recorder_type", "debit", "credit", "debit_target", "credit_target", "subconto_dt", "subconto_ct"}}
	for _, name := range slices.Sorted(maps.Keys(reg.AccountingRegisters)) {
		if ar := reg.AccountingRegisters[name]; ar.ChartName == m.SourceChartName {
			for _, f := range ar.Resources {
				if !slices.Contains(s.Names, f.Name) {
					s.Names = append(s.Names, f.Name)
				}
			}
		}
	}
	return s
}

// storedHeader - bazadan öqilgan sarlavha. withID - `id` ham beriladi (posting'da u alohida: document_id).
func storedHeader(doc *metadata.DocumentDef, withID bool) *businesslogic.FieldSet {
	s := formFields("Document."+doc.Name, doc.HeaderFields, "", nil)
	for _, c := range documentColumns {
		switch {
		case c == "id" && !withID:
			s.Absent = map[string]string{"id": "document_id işlating"}
		case c == "number" && doc.Numbering == nil, c == "state" && len(doc.States) == 0:
		default:
			s.Names = append(s.Names, c)
		}
	}
	return s
}

// deletedObject - before_delete va before_unpost dagi `object`: sarlavha va api.storedDocFields qöşadigan ustunlar.
func deletedObject(doc *metadata.DocumentDef) *businesslogic.FieldSet {
	s := formFields("Document."+doc.Name, doc.HeaderFields, "", []string{"id", "deleted", "version", "created_at", "updated_at"})
	s.Names = append(s.Names, metadata.DocumentDateColumn, "posted")
	if doc.Numbering != nil {
		s.Names = append(s.Names, "number")
	}
	if len(doc.States) > 0 {
		s.Names = append(s.Names, "state")
	}
	return s
}

// formFields - faqat sxemada yozilgan maydonlar (va extra); columns - jadvalda bor, lekin bu yerda berilmaydigan ustunlar.
func formFields(object string, fields []metadata.FieldDef, extra string, columns []string) *businesslogic.FieldSet {
	s := &businesslogic.FieldSet{Object: object, Absent: map[string]string{}}
	for _, f := range fields {
		s.Names = append(s.Names, f.Name)
	}
	if extra != "" {
		s.Names = append(s.Names, extra)
	}
	for _, c := range columns {
		s.Absent[c] = ""
		if c == "id" && extra == "" {
			s.Absent[c] = "`id` işlating"
		}
	}
	return s
}

func sectionRows(doc *metadata.DocumentDef) map[string]*businesslogic.FieldSet {
	out := make(map[string]*businesslogic.FieldSet, len(doc.TabularSections))
	for name, fields := range doc.TabularSections {
		s := formFields("Document."+doc.Name+"."+name, fields, "", nil)
		s.Absent = map[string]string{"line_no": "", "doc_id": "", "id": ""}
		out[name] = s
	}
	return out
}
