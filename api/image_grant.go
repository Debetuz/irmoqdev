package api

import (
	"encoding/json"
	"maps"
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

// imageGrant - who: ruxsat berilgandagi huquqlar. Rol yoki atribut almaşsa ruxsat ham tugaydi.
type imageGrant struct {
	till time.Time
	who  *principal
}

type imageGrants struct {
	mu sync.Mutex
	m  map[imageGrantKey]imageGrant
}

func (g *imageGrants) add(p *principal, ids map[string]bool, now time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.m == nil {
		g.m = map[imageGrantKey]imageGrant{}
	}
	fresh := 0
	for id := range ids {
		if _, ok := g.m[imageGrantKey{p.accountKey(), id}]; !ok {
			fresh++
		}
	}
	if len(g.m)+fresh > imageGrantMax {
		maps.DeleteFunc(g.m, func(_ imageGrantKey, x imageGrant) bool { return !x.till.After(now) })
		if len(g.m)+fresh > imageGrantMax {
			clear(g.m) // xotira çegarasi: eng yomoni - kimdir sahifani qayta oçadi
		}
	}
	for id := range ids {
		k := imageGrantKey{p.accountKey(), id}
		if _, ok := g.m[k]; !ok && len(g.m) >= imageGrantMax {
			continue // joy yöq; bor ruxsat esa uzayadi
		}
		g.m[k] = imageGrant{now.Add(imageGrantTTL), p}
	}
}

func (g *imageGrants) has(p *principal, id string, now time.Time) bool {
	g.mu.Lock()
	x, ok := g.m[imageGrantKey{p.accountKey(), id}]
	g.mu.Unlock()
	return ok && x.till.After(now) && sameRights(x.who, p)
}

// imageNames - rasm turişi mumkin bölgan maydonlar. Kalit - maydon nomi, tabel qismida "qism.maydon"; qiymat - xususiyatlar
// rejasining rasm turidagi xususiyatlari, nil - maydonning özi rasm.
type imageNames struct {
	fields map[string][]string
}

func (n *imageNames) add(prefix string, fields []metadata.FieldDef) {
	for _, f := range fields {
		if f.Format == metadata.FormatImage {
			n.fields[prefix+f.Name] = nil
		}
		ch, ok := f.RefChartOfCharacteristics()
		if !ok || f.Type != metadata.TypeRef {
			continue
		}
		for _, c := range ch.Characteristics {
			if c.Format == metadata.FormatImage {
				n.fields[prefix+f.Name] = append(n.fields[prefix+f.Name], c.Name)
			}
		}
	}
}

func imageNamesOf(fields []metadata.FieldDef) imageNames {
	n := imageNames{fields: map[string][]string{}}
	n.add("", fields)
	return n
}

func docImageNames(d *metadata.DocumentDef) imageNames {
	n := imageNamesOf(d.HeaderFields)
	for _, sec := range d.TabularOrder {
		n.add(sec+".", d.TabularSections[sec])
	}
	return n
}

// ids - v içida rasm maydonlarida turgan idʼlar. section - v ning özi şu tabel qismi qatori bölsa.
func (n imageNames) ids(v any, section string) map[string]bool {
	out := map[string]bool{}
	take := func(x any) {
		if id, ok := x.(string); ok && uuidRe.MatchString(id) {
			out[strings.ToLower(id)] = true
		}
	}
	var walk func(v any, prefix string)
	walk = func(v any, prefix string) {
		switch x := v.(type) {
		case map[string]any:
			for k, c := range x {
				chars, image := n.fields[prefix+k]
				switch {
				case !image:
					walk(c, prefix)
				case chars == nil:
					take(c)
				default:
					props, ok := c.(map[string]any)
					if raw, isText := c.(string); !ok && isText { // xususiyatlar bazadan JSON matn bölib kelgan
						_ = json.Unmarshal([]byte(raw), &props)
					}
					for _, name := range chars {
						take(props[name])
					}
				}
			}
		case []any:
			for _, c := range x {
				walk(c, prefix)
			}
		}
	}
	if section != "" {
		section += "."
	}
	walk(jsonTree(v), section)
	return out
}

// recordIDs - v ning eng yuqori kalitlari maydon emas, javob tuzilişi bölsa: {header yoki fields, sections: {qism: qatorlar}}.
// Maydon ham `fields` yoki `header` deb nomlanişi mumkin. Röyxat - qatorlar.
func (n imageNames) recordIDs(v any) map[string]bool {
	m, ok := jsonTree(v).(map[string]any)
	if !ok {
		return n.ids(v, "")
	}
	out := map[string]bool{}
	for k, c := range m {
		secs, ok := c.(map[string]any)
		if k != "sections" || !ok {
			maps.Copy(out, n.ids(c, ""))
			continue
		}
		for sec, rows := range secs {
			if change, ok := rows.(map[string]any); ok { // on_change javobi: {replace, rows}
				rows = change["rows"]
			}
			maps.Copy(out, n.ids(rows, sec))
		}
	}
	return out
}

func jsonTree(v any) (tree any) {
	if raw, err := json.Marshal(v); err == nil {
		_ = json.Unmarshal(raw, &tree)
	}
	return tree
}

// allIDs - v içidagi hamma UUID, qaysi maydonda bölişidan qatʼi nazar.
func allIDs(v any) map[string]bool {
	out := map[string]bool{}
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for _, c := range x {
				walk(c)
			}
		case []any:
			for _, c := range x {
				walk(c)
			}
		case string:
			var inner map[string]any
			if uuidRe.MatchString(x) {
				out[strings.ToLower(x)] = true
			} else if strings.HasPrefix(x, "{") && json.Unmarshal([]byte(x), &inner) == nil {
				walk(inner)
			}
		}
	}
	walk(jsonTree(v))
	return out
}

// grantImages - javobdagi rasmlarni şu hisobga vaqtinça oçadi. sent - sörovda foydalanuvçining özi yuborgani: undagi id
// qaytib kelgani huquq bermaydi.
func (s *Server) grantImages(r *http.Request, names imageNames, v any, sent ...any) {
	s.grantRowImages(r, names, v, "", nil, sent...)
}

// grantRowImages - grantImages, qöşimça: row - section tabel qismining qatori (on_change javobidagi joriy qator).
func (s *Server) grantRowImages(r *http.Request, names imageNames, v any, section string, row any, sent ...any) {
	p := principalOf(r)
	if p == nil || p.Admin || len(names.fields) == 0 {
		return
	}
	ids := names.recordIDs(v)
	if section != "" {
		maps.Copy(ids, names.ids(row, section))
	}
	for _, x := range sent {
		for id := range allIDs(x) {
			delete(ids, id)
		}
	}
	if len(ids) > 0 {
		s.imageGrants.add(p, ids, time.Now())
	}
}
