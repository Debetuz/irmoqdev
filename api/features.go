package api

// Funksional opsiyalar (2026-12-12; "Еще больше возможностей", metadata/features.go): öçiq opsiya yaşirgan
// obyektlar /metadata röyxatlaridan (xuddi ruxsatsiz obyektlar kabi) va maydonlar formalardan olib taşlanadi.
// Bu faqat interfeys: API obyektni rad etmaydi, maʼlumot öçirilmaydi. Opsiya qiymati - oddiy konstanta
// (PUT /api/v1/constants), shuning uçun yangi endpoint kerak emas.

import (
	"context"
	"fmt"
	"slices"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/posting"
)

// featureState - joriy qiymatlar bo'yicha yaşiriladiganlar va UI uçun opsiyalar röyxati.
type featureState struct {
	objects  map[string]bool            // "Catalog.Items"
	fields   map[string]map[string]bool // "Catalog.Items" / "Document.Sale" / "Document.Sale.rows" -> maydonlar
	features []map[string]any
}

func (s *Server) featureState(ctx context.Context) featureState {
	st := featureState{objects: map[string]bool{}, fields: map[string]map[string]bool{}, features: []map[string]any{}}
	feats := s.reg().Features()
	if len(feats) == 0 || s.Store == nil {
		return st
	}
	vals, err := posting.LoadConstants(ctx, s.reg(), s.Store)
	if err != nil {
		vals = map[string]any{} // qiymat öqilmasa: standart (default) bo'yicha
		for _, c := range feats {
			vals[c.Field.Name] = c.Default == "true"
		}
	}
	for _, c := range feats {
		on, _ := vals[c.Field.Name].(bool)
		fd := c.Feature
		st.features = append(st.features, map[string]any{"name": c.Field.Name, "synonyms": synJSON(c.Field.Synonyms), "value": on,
			"section": fd.Section, "group": synJSON(fd.Group), "help": synJSON(fd.Help)})
		if on {
			continue
		}
		for _, h := range fd.Hides {
			key := h.Kind + "." + h.Object
			if h.Field == "" {
				st.objects[key] = true
				continue
			}
			if h.Section != "" {
				key += "." + h.Section
			}
			if st.fields[key] == nil {
				st.fields[key] = map[string]bool{}
			}
			st.fields[key][h.Field] = true
		}
	}
	return st
}

// dropObjects - röyxatdan yaşirilgan obyektlarni olib taşlaydi.
func (st featureState) dropObjects(kind string, list []map[string]any) []map[string]any {
	if len(st.objects) == 0 {
		return list
	}
	out := list[:0:0]
	for _, it := range list {
		if name, _ := it["name"].(string); !st.objects[kind+"."+name] {
			out = append(out, it)
		}
	}
	return out
}

// hiddenRefsJSON - dropObjects olib taşlaydigan obyektlarning qisqa tavsifi (keys). list huquq böyiça saralangan böladi,
// yaşirin maydonlar (opsiya va hidden_fields) bu yerda ham çiqarilmaydi.
func (s *Server) hiddenRefsJSON(p *principal, st featureState, kind, group string, list []map[string]any, keys ...string) []map[string]any {
	out := []map[string]any{}
	for _, it := range list {
		name, _ := it["name"].(string)
		if !st.objects[kind+"."+name] {
			continue
		}
		m := map[string]any{}
		for _, k := range keys {
			m[k] = it[k]
		}
		out = append(out, m)
	}
	st.hideFields(kind, out, "fields")
	s.maskMetadata(p, group, out, "fields")
	return out
}

// hideFields - katalog (fields) va hujjat (header, sections) maydonlarini va forma guruhlaridagi nomlarini yaşiradi.
func (st featureState) hideFields(kind string, list []map[string]any, fieldsKey string) {
	if len(st.fields) == 0 {
		return
	}
	for _, it := range list {
		name, _ := it["name"].(string)
		key := kind + "." + name
		if hidden := st.fields[key]; len(hidden) > 0 {
			if fs, ok := it[fieldsKey].([]fieldJSON); ok {
				it[fieldsKey] = filterFieldJSON(fs, hidden)
			}
			if form, ok := it["form"].(map[string]any); ok {
				if groups, ok := form["groups"].([]map[string]any); ok {
					for _, g := range groups {
						if names, ok := g["fields"].([]string); ok {
							g["fields"] = dropNames(names, hidden)
						}
					}
				}
			}
		}
		secs, _ := it["sections"].([]map[string]any)
		for _, sec := range secs {
			sname, _ := sec["name"].(string)
			hidden := st.fields[key+"."+sname]
			if len(hidden) == 0 {
				continue
			}
			if fs, ok := sec["fields"].([]fieldJSON); ok {
				sec["fields"] = filterFieldJSON(fs, hidden)
			}
			if form, ok := it["form"].(map[string]any); ok {
				if fsecs, ok := form["sections"].(map[string]any); ok {
					if fsec, ok := fsecs[sname].(map[string]any); ok {
						if cols, ok := fsec["columns"].([]string); ok {
							fsec["columns"] = dropNames(cols, hidden)
						}
					}
				}
			}
		}
	}
}

// reportHidden - hisobotda yaşiriladigan maydonlar: Report.X ustunlari va manba obyektining yaşirilgan maydonlari.
func (st featureState) reportHidden(rep *metadata.ReportDef) map[string]bool {
	if len(st.fields) == 0 {
		return nil
	}
	out := map[string]bool{}
	src := map[string]string{"register": "Register.", "register_turnover": "Register.", "information_register": "InformationRegister.", "catalog": "Catalog.", "document": "Document."}[rep.SourceKind]
	for _, key := range []string{"Report." + rep.Name, src + rep.SourceName} {
		for f := range st.fields[key] {
			out[f] = true
		}
	}
	return out
}

// hideReportColumns - tayyor hisobot javobidan öçiq opsiya ustunlarini olib taşlaydi (Excel eksporti ham şu javobdan).
// Ustunda ikki xil qiymat bölsa (opsiya işlatilib, keyin öçirilgan) u qoladi: aks holda bir xil körinadigan
// qatorlarning qaysi biri nimaga tegişli ekani bilinmaydi. Qaytgani - yaşirilgan ustunlar.
func (s *Server) hideReportColumns(ctx context.Context, rep *metadata.ReportDef, res map[string]any) map[string]bool {
	hidden := s.featureState(ctx).reportHidden(rep)
	if rows, ok := res["rows"].([]reportRow); ok {
		for name := range hidden {
			if len(rows) > 0 && slices.ContainsFunc(rows, func(r reportRow) bool { return fmt.Sprint(r.Cells[name]) != fmt.Sprint(rows[0].Cells[name]) }) {
				delete(hidden, name)
			}
		}
	}
	if cols, ok := res["columns"].([]fieldJSON); ok && len(hidden) > 0 {
		res["columns"] = filterFieldJSON(cols, hidden)
	}
	return hidden
}

func dropNames(names []string, hidden map[string]bool) []string {
	keep := make([]string, 0, len(names))
	for _, n := range names {
		if !hidden[n] {
			keep = append(keep, n)
		}
	}
	return keep
}

// featureSectionsJSON - opsiyalar sahifasi uçun bölim nomlari (ruxsatdan qatʼi nazar: bu faqat sarlavha).
func (s *Server) featureSectionsJSON() map[string]any {
	out := map[string]any{}
	for _, c := range s.reg().Features() {
		if sec := c.Feature.Section; sec != "" {
			if sub := s.reg().Subsystems[sec]; sub != nil {
				out[sec] = synJSON(sub.Synonyms)
			}
		}
	}
	return out
}
