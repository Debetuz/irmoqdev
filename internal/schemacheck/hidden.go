package schemacheck

import (
	"path"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/query"
	"github.com/Debetuz/irmoqdev/storage"
)

// Yaşirin maydon skript va dataset orqali körinişi (O119, 2027-01-01): platforma tösiq qöymaydi, `irmoq check` ogohlantiradi.

// hiddenRoles - obyektning yaşirin maydonlari: maydon -> uni yaşirgan rollar. Faqat actions dan birini qila oladigan rollar:
// qolganlariga bu skript natijasi bormaydi.
func (fc *fieldChecks) hiddenRoles(group, object string, actions ...string) map[string][]string {
	var out map[string][]string
	for _, name := range sortedNames(fc.reg.Roles) {
		r := fc.reg.Roles[name]
		if !slices.ContainsFunc(actions, func(a string) bool { return r.Can(group, object, a) }) {
			continue
		}
		for _, f := range r.HiddenFields(group, object) {
			if out == nil {
				out = map[string][]string{}
			}
			out[f] = append(out[f], name)
		}
	}
	return out
}

func sortedNames[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for n := range m {
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}

// hide - w dagi skript qiymatlarining yaşirinlari. Forma skriptlari (on_open, on_change, form_commands) yöq: ularga qiymatni formaning özi
// beradi, unda yaşirin maydon bölmaydi. Maketga esa yaşirin maydon olib taşlangan holda beriladi.
func (fc *fieldChecks) hide(pl *businesslogic.FieldPlace, w Where, doc, target *metadata.DocumentDef) {
	object := func(name, group, obj string, action string) map[string][]string {
		h := fc.hiddenRoles(group, obj, action)
		if s := pl.Vars[name]; s != nil {
			s.Hidden = h
		}
		return h
	}
	const docs, cats = metadata.PermDocuments, metadata.PermCatalogs
	switch {
	case w.Parent == "based_on":
		if doc == nil || target == nil {
			return
		}
		h := object("source", docs, doc.Name, metadata.ActionRead)
		for f, roles := range h { // yangi hujjatni yarata olmaydigan rolga bu skript işlamaydi
			if h[f] = slices.DeleteFunc(roles, func(r string) bool { return !fc.reg.Roles[r].Can(docs, target.Name, metadata.ActionWrite) }); len(h[f]) == 0 {
				delete(h, f)
			}
		}
		pl.Fill = &businesslogic.FieldSet{Object: "Document." + target.Name, Hidden: fc.hiddenRoles(docs, target.Name, metadata.ActionWrite)}
	case w.Kind == "catalog" && w.Parent == "" && w.Key == "before_write":
		if cat, ok := fc.reg.Catalog(w.Name); ok {
			pl.Set = &businesslogic.FieldSet{Object: "Catalog." + cat.Name, Hidden: object("object", cats, cat.Name, metadata.ActionWrite)}
		}
	case w.Kind == "catalog" && w.Parent == "" && w.Key == "before_delete":
		if cat, ok := fc.reg.Catalog(w.Name); ok {
			object("object", cats, cat.Name, metadata.ActionWrite)
		}
	case doc == nil || w.Parent != "" && w.Parent != "post_external":
	case w.Key == "script" || w.Key == "script_inline":
		object("header", docs, doc.Name, metadata.ActionPost)
	case w.Key == "post_question" || w.Parent == "post_external":
		object("object", docs, doc.Name, metadata.ActionPost)
	case w.Key == "before_write":
		pl.Set = &businesslogic.FieldSet{Object: "Document." + doc.Name, Hidden: object("object", docs, doc.Name, metadata.ActionWrite)}
	case w.Key == "before_unpost":
		object("object", docs, doc.Name, metadata.ActionUnpost)
	case w.Key == "before_delete":
		object("object", docs, doc.Name, metadata.ActionWrite)
	}
}

// datasetWarnings - `row_access.datasets` qoidasi bor rolga oçiladigan dataset ustuni yaşirin maydondan olingan. Qoidasiz rolga
// dataset umuman berilmaydi (datasetScope).
func (fc *fieldChecks) datasetWarnings(tree func(string) *yaml.Node, files []string) []Problem {
	var out []Problem
	if fc.reg == nil {
		return out
	}
	for _, rel := range files {
		if ext := strings.ToLower(path.Ext(rel)); ext != ".yaml" && ext != ".yml" {
			continue
		}
		root := tree(rel)
		if scalar(root, "kind") != "dataset" {
			continue
		}
		ds := fc.reg.Datasets[scalar(root, "name")]
		if ds == nil || ds.Snapshot() {
			continue
		}
		var roles []*metadata.RoleDef
		for _, n := range sortedNames(fc.reg.Roles) {
			if r := fc.reg.Roles[n]; r.Can(metadata.PermDatasets, ds.Name, metadata.ActionRead) && len(r.RowRules(metadata.PermDatasets, ds.Name)) > 0 {
				roles = append(roles, r)
			}
		}
		if len(roles) == 0 {
			continue
		}
		plan, err := query.Prepare(ds.Query, fc.reg)
		if err != nil {
			continue // sxema xatosi sifatida aytiladi
		}
		line, col := Locate(root, "query")
		for i, c := range plan.Columns {
			for _, src := range storage.ColumnSources(plan, i) {
				group := map[string]string{"catalog": metadata.PermCatalogs, "document": metadata.PermDocuments, "info_register": metadata.PermInfoRegisters}[src.Kind]
				var names []string
				for _, r := range roles {
					if slices.ContainsFunc(r.HiddenFields(group, src.Name), func(f string) bool { return strings.EqualFold(f, src.Column) }) {
						names = append(names, r.Name)
					}
				}
				if len(names) > 0 {
					out = append(out, Problem{Path: rel, Line: line, Column: col, Severity: "warning", Message: "Dataset." + ds.Name + ": " + c.Name +
						" ustuni yaşirin maydondan olingan (" + src.Name + "." + src.Column + ", hidden_fields: Role." + strings.Join(names, ", Role.") + "), dataset esa bu rolga oçiq"})
				}
			}
		}
	}
	return out
}
