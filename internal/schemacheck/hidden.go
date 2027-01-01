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

// access - rol huquqi: guruh, obyekt, amal.
type access struct{ group, object, action string }

// leaksTo - src maydonini yaşirgan, lekin qiymatini boşqa yöldan köradigan rollar. ways - natijani oliş yöllari (har birida hamma huquq
// kerak); target - qiymat yozilgan maydon, nomi böş bölsa qiymatni yaşirib bölmaydi.
//
// Foydalanuvçi huquqi hamma rolidan yiğiladi (api/mask.go, api/authz.go), şuning uçun rol yolg'iz emas, yana ikkita rol bilan birga
// qaraladi: yöl köpi bilan ikki huquq yoki huquq va nişonni öqişni söraydi.
func (fc *fieldChecks) leaksTo(src access, field string, ways [][]access, target access, targetField string) []string {
	var out []string
	var near []*metadata.RoleDef // src maydonini oçib yubormaydigan rollar
	for _, n := range sortedNames(fc.reg.Roles) {
		if r := fc.reg.Roles[n]; !r.Can(src.group, src.object, metadata.ActionRead) || hides(r, src, field) {
			near = append(near, r)
		}
	}
	leaks := func(user ...*metadata.RoleDef) bool {
		return slices.ContainsFunc(ways, func(way []access) bool {
			for _, need := range way {
				if !slices.ContainsFunc(user, func(r *metadata.RoleDef) bool { return allowed(r, need) }) {
					return false
				}
			}
			return targetField == "" || !hiddenFrom(user, target, targetField)
		})
	}
	for _, r := range near {
		if hides(r, src, field) && slices.ContainsFunc(near, func(a *metadata.RoleDef) bool {
			return slices.ContainsFunc(near, func(b *metadata.RoleDef) bool { return leaks(r, a, b) })
		}) {
			out = append(out, r.Name)
		}
	}
	return out
}

func hides(r *metadata.RoleDef, at access, field string) bool {
	return slices.ContainsFunc(r.HiddenFields(at.group, at.object), func(f string) bool { return strings.EqualFold(f, field) })
}

// allowed - datasetni faqat qator qoidasi bor rol oçadi: yaşirin maydoni bor foydalanuvçiga qoidasiz berilmaydi (api datasetScope).
func allowed(r *metadata.RoleDef, a access) bool {
	return r.Can(a.group, a.object, a.action) && (a.group != metadata.PermDatasets || len(r.RowRules(a.group, a.object)) > 0)
}

// hiddenFrom - şu rollarga ega foydalanuvçi maydonni körmaydi (api hiddenSet qoidasi).
func hiddenFrom(user []*metadata.RoleDef, at access, field string) bool {
	any, all, reads := false, true, false
	for _, r := range user {
		h := hides(r, at, field)
		any = any || h
		if r.Can(at.group, at.object, metadata.ActionRead) {
			reads, all = true, all && h
		}
	}
	if reads {
		return all
	}
	return any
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
	const docs, cats = metadata.PermDocuments, metadata.PermCatalogs
	from := func(name string, src, dst access, ways ...[]access) {
		s := pl.Vars[name]
		if s == nil {
			return
		}
		s.Hidden = map[string]bool{}
		for _, r := range fc.reg.Roles {
			for _, f := range r.HiddenFields(src.group, src.object) {
				s.Hidden[f] = true
			}
		}
		pl.LeaksTo = func(field, target string) []string { return fc.leaksTo(src, field, ways, dst, target) }
	}
	if w.Kind == "catalog" && w.Parent == "" && (w.Key == "before_write" || w.Key == "before_delete") {
		if cat, ok := fc.reg.Catalog(w.Name); ok {
			at := access{cats, cat.Name, metadata.ActionWrite}
			from("object", at, at, []access{at})
			if w.Key == "before_write" {
				pl.Set = "Catalog." + cat.Name
			}
		}
		return
	}
	if doc == nil {
		return
	}
	can := func(action string) access { return access{docs, doc.Name, action} }
	own, edit := can(metadata.ActionWrite), []access{can(metadata.ActionWrite), can(metadata.ActionEditPosted)} // edit - /repost
	switch {
	case w.Parent == "based_on":
		if target != nil {
			to := access{docs, target.Name, metadata.ActionWrite}
			from("source", own, to, []access{can(metadata.ActionRead), to})
			pl.Fill = "Document." + target.Name
		}
	case w.Parent == "post_external":
		from("object", own, own, []access{can(metadata.ActionPostOnly)})
	case w.Parent != "":
	case w.Key == "script" || w.Key == "script_inline":
		from("header", own, own, []access{can(metadata.ActionPostOnly)}, edit)
	case w.Key == "post_question":
		from("object", own, own, []access{can(metadata.ActionPostOnly)}, edit)
	case w.Key == "before_write":
		from("object", own, own, []access{own})
		pl.Set = "Document." + doc.Name
	case w.Key == "before_unpost":
		from("object", own, own, []access{can(metadata.ActionUnpost)})
	case w.Key == "before_delete":
		from("object", own, own, []access{own})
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
		if KindOf(root, rel) != "dataset" {
			continue
		}
		ds := fc.reg.Datasets[scalar(root, "name")]
		if ds == nil || ds.Snapshot() {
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
				if group == "" {
					continue
				}
				names := fc.leaksTo(access{group, src.Name, metadata.ActionRead}, src.Column, [][]access{{{metadata.PermDatasets, ds.Name, metadata.ActionRead}}}, access{}, "")
				if len(names) > 0 {
					out = append(out, Problem{Path: rel, Line: line, Column: col, Severity: "warning", Message: "Dataset." + ds.Name + ": " + c.Name +
						" ustuni yaşirin maydondan olingan (" + src.Name + "." + src.Column + ", hidden_fields: Role." + strings.Join(names, ", Role.") + "), dataset esa bu rolga oçiq"})
				}
			}
		}
	}
	return out
}
