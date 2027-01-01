package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Vaqtinça rasm huquqi (O113). Rasm maydonining qiymati har doim ham bazadagi yozuvda turmaydi: işlov natijasi, skript
// töldirgan saqlanmagan forma, tarixdagi eski versiya, BI jadvali. Ularda idʼni server ÖZI beradi, demak öşa javobni olgan
// hisob rasmni ham körişi kerak. Huquq şu hisobga, xotirada va qisqa muddatga; server qayta işga tuşsa sahifa qayta oçiladi.

const (
	imageGrantTTL = 10 * time.Minute
	imageGrantMax = 20000
)

type imageGrantKey struct{ account, id string }

type imageGrants struct {
	mu sync.Mutex
	m  map[imageGrantKey]time.Time // -> tugaş vaqti
}

func (g *imageGrants) add(account string, ids map[string]bool, now time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.m == nil {
		g.m = map[imageGrantKey]time.Time{}
	}
	if len(g.m)+len(ids) > imageGrantMax {
		for k, till := range g.m {
			if !till.After(now) {
				delete(g.m, k)
			}
		}
		if len(g.m)+len(ids) > imageGrantMax {
			clear(g.m) // xotira çegarasi: eng yomoni - kimdir sahifani qayta oçadi
		}
	}
	for id := range ids {
		g.m[imageGrantKey{account, id}] = now.Add(imageGrantTTL)
	}
}

func (g *imageGrants) has(account, id string, now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.m[imageGrantKey{account, id}].After(now)
}

// imageFieldNames - rasm turişi mumkin bölgan maydonlar (xususiyatlar rejasi ham, içida rasm xususiyati bölsa).
func imageFieldNames(groups ...[]metadata.FieldDef) map[string]bool {
	names := map[string]bool{}
	for _, fields := range groups {
		for _, f := range fields {
			if f.Format == metadata.FormatImage {
				names[f.Name] = true
			}
			if ch, ok := f.RefChartOfCharacteristics(); ok && f.Type == metadata.TypeRef && len(imageFieldNames(ch.Characteristics)) > 0 {
				names[f.Name] = true
			}
		}
	}
	return names
}

func docImageFields(d *metadata.DocumentDef) map[string]bool {
	groups := [][]metadata.FieldDef{d.HeaderFields}
	for _, sec := range d.TabularOrder {
		groups = append(groups, d.TabularSections[sec])
	}
	return imageFieldNames(groups...)
}

// imageIDs - v içida names maydonlarida turgan rasm idʼlari; all - hamma joydagi UUID.
func imageIDs(names map[string]bool, v any, all bool) map[string]bool {
	out := map[string]bool{}
	raw, err := json.Marshal(v)
	if err != nil {
		return out
	}
	var tree any
	if json.Unmarshal(raw, &tree) != nil {
		return out
	}
	var walk func(v any, in bool)
	walk = func(v any, in bool) {
		switch x := v.(type) {
		case map[string]any:
			for k, c := range x {
				walk(c, in || names[k])
			}
		case []any:
			for _, c := range x {
				walk(c, in)
			}
		case string:
			if !in {
				return
			}
			if uuidRe.MatchString(x) {
				out[strings.ToLower(x)] = true
			} else if strings.HasPrefix(x, "{") { // xususiyatlar bazadan JSON matn bölib kelgan
				var inner map[string]any
				if json.Unmarshal([]byte(x), &inner) == nil {
					walk(inner, true)
				}
			}
		}
	}
	walk(tree, all)
	return out
}

// grantImages - javobdagi rasmlarni şu hisobga vaqtinça oçadi. sent - sörovda foydalanuvçining özi yuborgani: undagi id
// qaytib kelgani huquq bermaydi.
func (s *Server) grantImages(r *http.Request, names map[string]bool, v any, sent ...any) {
	p := principalOf(r)
	if p == nil || p.Admin || len(names) == 0 {
		return
	}
	ids := imageIDs(names, v, false)
	for _, x := range sent {
		for id := range imageIDs(nil, x, true) {
			delete(ids, id)
		}
	}
	if len(ids) > 0 {
		s.imageGrants.add(p.accountKey(), ids, time.Now())
	}
}
