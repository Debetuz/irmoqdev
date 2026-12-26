package api

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Guruh böyiça qayta ötkaziş (`sequence_by`, 0.59): belgi qaysi guruhlar (masalan ombor) buzilganini bilsa, navbatga faqat
// şu guruhlarga boğliq hujjatlar kiradi.
//
// Navbat hujjatlar sana tartibida yuriladi: hujjat buzilgan guruhga tegsa navbatga kiradi va tegadigan HAMMA guruhi öşa
// paytdan buzilgan hisoblanadi (A dan B ga köçiriş B ombordagi keyingi hujjatlarni ham olib kiradi). Şunda navbatdagi
// guruhlarning keyingi hujjatlari ham bekor qilingan böladi va skript öqigan qoldiq töliq qayta ötkazişdagi bilan bir
// xil çiqadi. Butun registrni yoki hamma narsani öqiydigan hujjat (metadata.SequenceScope) ularning hammasini boğlaydi.

// scopeSet - buzilgan guruhlar töplami: guruh kaliti -> eng erta sana.
type scopeSet struct {
	keys map[string]storage.SequenceKey
	regs map[string]time.Time // registr -> uning istalgan guruhidagi eng erta sana
	any  time.Time
}

func newScopeSet(keys []storage.SequenceKey) *scopeSet {
	s := &scopeSet{keys: map[string]storage.SequenceKey{}, regs: map[string]time.Time{}}
	for _, k := range keys {
		s.add(k)
	}
	return s
}

func (s *scopeSet) add(k storage.SequenceKey) (changed bool) {
	id := k.ID()
	if old, ok := s.keys[id]; ok && !k.From.Before(old.From) {
		return false
	}
	s.keys[id] = k
	if t, ok := s.regs[k.Register]; !ok || k.From.Before(t) {
		s.regs[k.Register] = k.From
	}
	if s.any.IsZero() || k.From.Before(s.any) {
		s.any = k.From
	}
	return true
}

func (s *scopeSet) list() []storage.SequenceKey {
	out := make([]storage.SequenceKey, 0, len(s.keys))
	for _, k := range s.keys {
		out = append(out, k)
	}
	slices.SortFunc(out, func(a, b storage.SequenceKey) int {
		if c := a.From.Compare(b.From); c != 0 {
			return c
		}
		if a.ID() < b.ID() {
			return -1
		}
		return 1
	})
	return out
}

func (s *scopeSet) since(k storage.SequenceKey, at time.Time) bool {
	have, ok := s.keys[k.ID()]
	return ok && !have.From.After(at)
}

// covers - k guruhi k.From paytida (yoki undan oldin) buzilgan, yaʼni hujjatlari navbatda.
func (s *scopeSet) covers(k storage.SequenceKey) bool {
	return s.since(storage.SequenceKey{}, k.From) || s.since(storage.SequenceKey{Register: k.Register}, k.From) || s.since(k, k.From)
}

// touches - k ga (guruh, butun registr yoki hamma narsa) boğliq hujjat at paytida buzilgan guruhga tegadimi.
func (s *scopeSet) touches(k storage.SequenceKey, at time.Time) bool {
	k.From = at
	switch {
	case s.covers(k):
		return true
	case k.Register == "":
		return !s.any.IsZero() && !s.any.After(at)
	case k.Dims == nil:
		t, ok := s.regs[k.Register]
		return ok && !t.After(at)
	}
	return false
}

// repostScope - navbat va u boğlagan guruhlar.
type repostScope struct {
	items   []repostItem
	keys    []storage.SequenceKey // boşlanğiç guruhlar va navbat hujjatlari teggan hammasi
	touched map[[2]string]map[string]storage.SequenceKey
}

// scopedKeys - belgidagi guruhlar joriy sxemaga mos kelsa ularni qaytaradi; nil - butun baza qayta ötkaziladi.
func (s *Server) scopedKeys(m storage.SequenceMark) []storage.SequenceKey {
	reg := s.reg()
	grouped := false
	for _, r := range reg.Registers {
		grouped = grouped || len(r.SequenceBy) > 0
	}
	if len(m.Keys) == 0 || !grouped {
		return nil
	}
	for _, k := range m.Keys {
		if k.Register == "" || k.From.Before(m.From) {
			return nil
		}
		if k.Dims == nil {
			continue // registr butunligiça: endi yöq yoki oddiy bölib qolgan bölsa ham ortiqça narsa kirmaydi
		}
		r, ok := reg.Registers[k.Register]
		if !ok || len(r.SequenceBy) != len(k.Dims) {
			return nil
		}
		for _, n := range r.SequenceBy {
			if _, ok := k.Dims[n]; !ok {
				return nil
			}
		}
	}
	return m.Keys
}

// collectScope - keys guruhlariga boğliq hujjatlar (from dan boşlab, to gaça).
func (s *Server) collectScope(ctx context.Context, keys []storage.SequenceKey, from time.Time, to *time.Time) (repostScope, error) {
	reg := s.reg()
	touched := map[[2]string]map[string]storage.SequenceKey{}
	tables := map[string]*metadata.RegisterDef{}
	for _, r := range reg.Registers {
		if on, _ := r.SequenceRule(); on {
			tables[postgres.RegisterTable(r.Name)] = r
		}
	}
	items, err := s.collectRows(ctx, from, to, false, func(table string, doc [2]string, f map[string]any) {
		r := tables[table]
		if r == nil {
			return
		}
		k := storage.SequenceKey{Register: r.Name, Dims: r.SequenceDims(f)}
		if touched[doc] == nil {
			touched[doc] = map[string]storage.SequenceKey{}
		}
		touched[doc][k.ID()] = k
	})
	if err != nil {
		return repostScope{}, err
	}
	for name, sc := range reg.SequenceScopes() {
		if !sc.All && len(sc.Regs) == 0 {
			continue
		}
		whole := []storage.SequenceKey{}
		if sc.All {
			whole = append(whole, storage.SequenceKey{})
		}
		for r := range sc.Regs {
			whole = append(whole, storage.SequenceKey{Register: r})
		}
		for _, it := range items {
			if it.Doc != name {
				continue
			}
			doc := [2]string{it.Doc, it.ID}
			if touched[doc] == nil {
				touched[doc] = map[string]storage.SequenceKey{}
			}
			for _, k := range whole {
				touched[doc][k.ID()] = k
			}
		}
	}

	set, in := newScopeSet(keys), make([]bool, len(items))
	for again := true; again; { // odatda bir marta: ikkinçisi faqat sanasi teng hujjatlar uçun kerak
		again = false
		for i, it := range items {
			doc := touched[[2]string{it.Doc, it.ID}]
			if !in[i] {
				for _, k := range doc {
					if set.touches(k, it.Period) {
						in[i], again = true, true
						break
					}
				}
			}
			if in[i] {
				for _, k := range doc {
					k.From = it.Period
					if set.add(k) {
						again = true
					}
				}
			}
		}
	}
	out := repostScope{keys: set.list(), touched: touched}
	for i, it := range items {
		if in[i] {
			out.items = append(out.items, it)
		}
	}
	return out, nil
}

// first - keys guruhlari, har biri unga tegadigan birinçi hujjat sanasi bilan; tegadigani yöq guruh çiqmaydi.
func (sc repostScope) first(keys []storage.SequenceKey) []storage.SequenceKey {
	want, found := map[string]storage.SequenceKey{}, map[string]storage.SequenceKey{}
	for _, k := range keys {
		want[k.ID()] = k
	}
	whole := map[string]bool{} // butunligiça öqilgan registr ("" - hammasi): guruhlari bir marta körib çiqilgan
	for _, it := range sc.items {
		hit := func(k storage.SequenceKey) {
			if _, ok := found[k.ID()]; !ok {
				k.From = it.Period
				found[k.ID()] = k
			}
		}
		for _, t := range sc.touched[[2]string{it.Doc, it.ID}] {
			for _, id := range []string{t.ID(), t.Register, ""} { // guruhning özi, butun registr, hamma narsa
				if k, ok := want[id]; ok {
					hit(k)
				}
			}
			if t.Dims == nil && !whole[t.Register] {
				whole[t.Register] = true
				for _, k := range keys {
					if t.Register == "" || k.Register == t.Register {
						hit(k)
					}
				}
			}
		}
	}
	return slices.Collect(maps.Values(found))
}

// startScope - yangi navbat guruh böyiça tuzilişi mumkinmi: belgi guruhlarni biladi va qayta ötkaziş aynan belgidan
// boşlanadi (sahifa sekund ulişini yubormaydi). Foydalanuvçi boşqa sana yoki "hamma hujjat" tanlasa - butun baza.
func (s *Server) startScope(m storage.SequenceMark, from time.Time, all bool) []storage.SequenceKey {
	if all || m.From.IsZero() || from.After(m.From) || m.From.Sub(from) >= time.Second {
		return nil
	}
	return s.scopedKeys(m)
}

// refreshScope - töxtagan navbatni davom ettiriş: navbat guruhlari, töxtaş paytida belgilanganlari va ötkazilmay
// qolganlarning sanasi. Ötkazilmagan hujjatning harakati yöq, uning guruhlari navbatda (q.Keys) saqlangan.
func (s *Server) refreshScope(q *repostQueue, m storage.SequenceMark, left []repostItem) []storage.SequenceKey {
	if len(q.Keys) == 0 || !m.From.IsZero() && s.scopedKeys(m) == nil {
		return nil
	}
	keys := storage.MergeSequenceKeys(storage.MergeSequenceKeys(q.Keys, q.Stray), m.Keys)
	for _, it := range left {
		for i := range keys {
			if it.Period.Before(keys[i].From) {
				keys[i].From = it.Period
			}
		}
	}
	return keys
}

// scopeMark - guruhlardan belgi; böş - ketma-ketlik tiklangan.
func scopeMark(keys []storage.SequenceKey) storage.SequenceMark {
	set := newScopeSet(keys)
	return storage.SequenceMark{From: set.any, Keys: set.list()}
}

// describeKeys - holat javobi uçun: guruhlar ölçov nomi, qiymati va yozuv nomi bilan.
func (s *Server) describeKeys(ctx context.Context, keys []storage.SequenceKey) ([]map[string]any, error) {
	const limit = 50 // sahifada köp guruh öqilmaydi; qolgani soni bilan
	out := []map[string]any{}
	for _, k := range keys[:min(len(keys), limit)] {
		dims := []map[string]any{}
		if r := s.reg().Registers[k.Register]; r != nil && k.Dims != nil {
			for _, n := range r.SequenceBy {
				d := map[string]any{"name": n, "value": k.Dims[n], "title": k.Dims[n]}
				f, _ := r.Dim(n)
				table, label := "", "number"
				if c, ok := f.RefCatalog(); ok {
					table, label = postgres.CatalogTable(c.Name), metadata.CatalogLabelField(c.Attributes)
				} else if dd, ok := f.RefDocument(); ok {
					table = postgres.DocumentTable(dd.Name)
				}
				if table != "" && k.Dims[n] != nil {
					recs, err := s.Store.Find(ctx, storage.Query{Table: table, Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: k.Dims[n]}}, Limit: 1})
					if err != nil {
						return nil, err
					}
					if len(recs) > 0 {
						d["title"] = fmt.Sprint(nz(recs[0].Fields[label]))
					}
				}
				dims = append(dims, d)
			}
		}
		out = append(out, map[string]any{"register": k.Register, "dims": dims, "from": k.From})
	}
	return out, nil
}
