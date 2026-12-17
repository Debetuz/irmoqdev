package api

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Ro'yxat qidiruvi `search_fields:` (2026-12-17, metadata/searchfields.go): e'lon qilingan bo'lsa `?q=` aynan şu
// maydonlar böyiça - sarlavha (rekvizit) qism-satri YOKI tabel qismi qatorlaridan birida qism-satr (hujjat bir
// marta, storage.OpChildContains). Qolgan filtrlar, sahifalaş, sanaş va qator ruxsati (RLS) özgarmaydi.

// applyListFiltersSearch — set false bo'lsa applyListFilters'ning özi (standart qidiruv).
func applyListFiltersSearch(q *storage.Query, r *http.Request, known map[string]metadata.FieldDef, set bool,
	paths []metadata.SearchPath, sectionTable func(string) string) error {
	if !set {
		return applyListFilters(q, r, known)
	}
	qs := r.URL.Query()
	needle := strings.TrimSpace(qs.Get("q"))
	if qs.Has("q") {
		qs.Del("q")
		r = r.Clone(r.Context())
		r.URL.RawQuery = qs.Encode()
	}
	if err := applyListFilters(q, r, known); err != nil {
		return err
	}
	if needle == "" {
		return nil
	}
	if len(paths) == 0 {
		return fmt.Errorf("query parametri \"q\": bu ro'yxatda qidiruv öçirilgan (search_fields: [])")
	}
	alts := make([]storage.Condition, 0, len(paths))
	for _, p := range paths {
		if p.Section == "" {
			alts = append(alts, storage.Condition{Column: p.Field, Op: storage.OpContains, Value: needle})
			continue
		}
		alts = append(alts, storage.Condition{Op: storage.OpChildContains, Value: storage.ChildContains{
			Table: sectionTable(p.Section), Key: "doc_id", Column: strings.ToLower(p.Field), Needle: needle}})
	}
	q.Where = append(q.Where, storage.Condition{Op: storage.OpAnyOf, Value: alts})
	return nil
}

// documentSearchPaths — hujjat qidiruvi maydonlari: raqamlanadigan hujjatda `number` doim qöşiladi
// (search_fields: [] - qidiruv öçiq bo'lsa bundan mustasno).
func documentSearchPaths(doc *metadata.DocumentDef) []metadata.SearchPath {
	paths := doc.SearchFields
	if doc.Numbering == nil || len(paths) == 0 {
		return paths
	}
	for _, p := range paths {
		if p.Section == "" && p.Field == "number" {
			return paths
		}
	}
	return append([]metadata.SearchPath{{Field: "number"}}, paths...)
}

// searchFieldsJSON — /metadata uçun ("maydon" yoki "qism.maydon"); e'lon qilinmagan bo'lsa nil.
func searchFieldsJSON(set bool, paths []metadata.SearchPath) []string {
	if !set {
		return nil
	}
	out := make([]string, len(paths))
	for i, p := range paths {
		out[i] = p.String()
	}
	return out
}

// sectionTableOf — hujjat tabel qismi jadvali.
func sectionTableOf(doc *metadata.DocumentDef) func(string) string {
	return func(sec string) string { return postgres.DocumentSectionTable(doc.Name, sec) }
}
