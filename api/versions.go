package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"sort"
	"strconv"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// O'zgarishlar tarixi - to'liq versiyalar (2026-12-07, qarang storage/history.go). `history: true`
// obyektlarda har yozuvdan keyin to'liq holat saqlanadi; bu yerda versiyalar oldingisidan farqi bilan
// beriladi (sarlavha maydonlari, tabel qismi qatorlari: qo'shildi / o'chirildi / o'zgardi - qator raqami bo'yicha).
// Ruxsat - obyektni o'qish (authz "history"), qator cheklovi (withAuth, id bo'yicha), yashirin maydonlar
// versiyalardan ham olib tashlanadi. Qator cheklovi har versiyaga O'ZINING maydonlari bo'yicha ham qo'llanadi
// (2026-12-27): yozuv ilgari begona doirada bo'lgan bo'lsa, o'sha versiyalar ko'rinmaydi va farqqa ham kirmaydi.
//
//	GET /api/v1/history/{kind}/{name}/{id}/versions       {"enabled", "versions": [eng yangisi birinchi]}
//	GET /api/v1/history/{kind}/{name}/{id}/versions/{n}   bitta versiyaning to'liq holati

type fieldChange struct {
	Name string `json:"name"`
	Old  any    `json:"old"`
	New  any    `json:"new"`
}

type rowChange struct {
	Line   any           `json:"line_no"`
	Fields []fieldChange `json:"fields"`
}

type sectionDiff struct {
	Name    string           `json:"name"`
	Added   []map[string]any `json:"added"`
	Removed []map[string]any `json:"removed"`
	Changed []rowChange      `json:"changed"`
}

type versionOut struct {
	Version  int64         `json:"version"`
	At       time.Time     `json:"at"`
	User     string        `json:"user"`
	Created  bool          `json:"created"`
	Fields   []fieldChange `json:"fields"`
	Sections []sectionDiff `json:"sections"`
}

type versionData struct {
	Fields   map[string]any              `json:"fields"`
	Sections map[string][]map[string]any `json:"sections"`
}

// versionTarget — so'rovdagi obyekt: tarix yoqilganmi, maydonlar tartibi, yashirin maydonlar.
type versionTarget struct {
	kind, object string
	enabled      bool
	order        []string // sarlavha maydonlari e'lon tartibida
	sections     []string
	hidden       map[string]bool
	scope        rowScope
}

func (s *Server) versionTarget(r *http.Request) (versionTarget, error) {
	kind, name := r.PathValue("kind"), r.PathValue("name")
	vt := versionTarget{kind: kind}
	switch kind {
	case "catalog":
		c, ok := s.reg().Catalog(name)
		if !ok {
			return vt, fmt.Errorf("%w: ma'lumotnoma %q sxemada yo'q", storage.ErrNotFound, name)
		}
		vt.object, vt.enabled = c.Name, c.History
		for _, f := range c.Attributes {
			vt.order = append(vt.order, f.Name)
		}
		vt.hidden = s.hiddenFor(r, metadata.PermCatalogs, c.Name)
		vt.scope = principalOf(r).scope(metadata.PermCatalogs, c.Name, metadata.ActionRead)
	case "document":
		d, ok := s.reg().Document(name)
		if !ok {
			return vt, fmt.Errorf("%w: hujjat %q sxemada yo'q", storage.ErrNotFound, name)
		}
		vt.object, vt.enabled = d.Name, d.History
		vt.order = append(vt.order, metadata.DocumentDateColumn, "number")
		for _, f := range d.HeaderFields {
			vt.order = append(vt.order, f.Name)
		}
		vt.order = append(vt.order, "posted", "state")
		vt.sections = d.TabularOrder
		vt.hidden = s.hiddenFor(r, metadata.PermDocuments, d.Name)
		vt.scope = principalOf(r).scope(metadata.PermDocuments, d.Name, metadata.ActionRead)
	default:
		return vt, errBadKind(kind)
	}
	vt.order = append(vt.order, "deleted")
	return vt, nil
}

func (s *Server) handleVersions(w http.ResponseWriter, r *http.Request) {
	vt, err := s.versionTarget(r)
	if err != nil {
		writeError(w, err)
		return
	}
	out := []versionOut{}
	vr, ok := s.Store.(storage.VersionReader)
	if !ok || !vt.enabled {
		writeJSON(w, http.StatusOK, map[string]any{"enabled": vt.enabled && ok, "versions": out})
		return
	}
	vs, err := vr.ListVersions(r.Context(), vt.kind, vt.object, r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	var prev *versionData // nil - oldingisi yöq yoki yopiq: holat töliq beriladi, "eski qiymat" boş
	for i, v := range vs {
		cur, err := vt.decode(v.Data)
		if err != nil {
			writeError(w, err)
			return
		}
		if cur == nil {
			prev = nil
			continue
		}
		vo := versionOut{Version: v.Version, At: v.At, User: v.User, Created: i == 0, Fields: []fieldChange{}, Sections: []sectionDiff{}}
		base := prev
		if base == nil {
			base = &versionData{}
		}
		vo.Fields = diffFields(vt.order, base.Fields, cur.Fields, prev == nil)
		for _, sec := range vt.sections {
			if sd, changed := diffSection(sec, base.Sections[sec], cur.Sections[sec]); changed {
				vo.Sections = append(vo.Sections, sd)
			}
		}
		out = append(out, vo)
		prev = cur
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 { // eng yangisi birinchi
		out[i], out[j] = out[j], out[i]
	}
	writeJSON(w, http.StatusOK, map[string]any{"enabled": true, "versions": out})
}

func (s *Server) handleVersion(w http.ResponseWriter, r *http.Request) {
	vt, err := s.versionTarget(r)
	if err != nil {
		writeError(w, err)
		return
	}
	n, err := strconv.ParseInt(r.PathValue("n"), 10, 64)
	if err != nil || n < 1 {
		writeError(w, fmt.Errorf("versiya raqami musbat butun son bo'lishi kerak: %q", r.PathValue("n")))
		return
	}
	vr, ok := s.Store.(storage.VersionReader)
	if ok && vt.enabled {
		vs, err := vr.ListVersions(r.Context(), vt.kind, vt.object, r.PathValue("id"))
		if err != nil {
			writeError(w, err)
			return
		}
		for _, v := range vs {
			if v.Version == n {
				data, err := vt.decode(v.Data)
				if err != nil {
					writeError(w, err)
					return
				}
				if data == nil {
					break // begona doiradagi holat - yöqdek
				}
				writeJSON(w, http.StatusOK, map[string]any{"version": v.Version, "at": v.At, "user": v.User, "fields": data.Fields, "sections": data.Sections})
				return
			}
		}
	}
	writeError(w, fmt.Errorf("%w: versiya %d", storage.ErrNotFound, n))
}

// decode - versiya holati, yaşirin maydonlarsiz; nil - şu holat foydalanuvçi doirasidan taşqarida (row_access). Doira
// yaşirişdan OLDIN tekşiriladi: qoida maydonining özi yaşirin bölişi mumkin. Qoida maydoni hali bölmagan eski versiya - yopiq.
func (vt versionTarget) decode(raw json.RawMessage) (*versionData, error) {
	var d versionData
	if err := json.Unmarshal(raw, &d); err != nil {
		return nil, fmt.Errorf("versiya o'qilmadi: %w", err)
	}
	if d.Fields == nil {
		d.Fields = map[string]any{}
	}
	if !vt.scope.matches(d.Fields) {
		return nil, nil
	}
	maskMap(d.Fields, vt.hidden)
	delete(d.Fields, "created_at")
	return &d, nil
}

// diffFields — o'zgargan maydonlar (e'lon tartibida, qolganlari alifbo bo'yicha). created: soliştiradigan
// oldingi versiya yöq - faqat qiymati bor maydonlar.
func diffFields(order []string, old, cur map[string]any, created bool) []fieldChange {
	out := []fieldChange{}
	seen := map[string]bool{}
	add := func(k string) {
		if seen[k] {
			return
		}
		seen[k] = true
		ov, nv := old[k], cur[k]
		if created && versionEmpty(nv) {
			return
		}
		if !created && reflect.DeepEqual(ov, nv) {
			return
		}
		out = append(out, fieldChange{Name: k, Old: ov, New: nv})
	}
	for _, k := range order {
		add(k)
	}
	rest := make([]string, 0)
	for k := range cur {
		if !seen[k] {
			rest = append(rest, k)
		}
	}
	for k := range old {
		if !seen[k] {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	for _, k := range rest {
		add(k)
	}
	return out
}

func versionEmpty(v any) bool {
	return v == nil || v == "" || v == false
}

// diffSection — tabel qismi qatorlari qator raqami (line_no) bo'yicha solishtiriladi.
func diffSection(name string, old, cur []map[string]any) (sectionDiff, bool) {
	sd := sectionDiff{Name: name, Added: []map[string]any{}, Removed: []map[string]any{}, Changed: []rowChange{}}
	key := func(m map[string]any) string { return fmt.Sprint(m["line_no"]) }
	oldBy := map[string]map[string]any{}
	for _, r := range old {
		oldBy[key(r)] = r
	}
	curKeys := map[string]bool{}
	for _, r := range cur {
		k := key(r)
		curKeys[k] = true
		o, ok := oldBy[k]
		if !ok {
			sd.Added = append(sd.Added, r)
			continue
		}
		var fields []fieldChange
		names := make([]string, 0, len(r))
		for f := range r {
			names = append(names, f)
		}
		for f := range o {
			if _, ok := r[f]; !ok {
				names = append(names, f)
			}
		}
		sort.Strings(names)
		for _, f := range names {
			if f == "line_no" || reflect.DeepEqual(o[f], r[f]) {
				continue
			}
			fields = append(fields, fieldChange{Name: f, Old: o[f], New: r[f]})
		}
		if len(fields) > 0 {
			sd.Changed = append(sd.Changed, rowChange{Line: r["line_no"], Fields: fields})
		}
	}
	for _, r := range old {
		if !curKeys[key(r)] {
			sd.Removed = append(sd.Removed, r)
		}
	}
	return sd, len(sd.Added)+len(sd.Removed)+len(sd.Changed) > 0
}
