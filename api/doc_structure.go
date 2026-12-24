package api

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Hujjatlar bog'lanişi (2026-12-25, 1C "Структура подчиненности"): buyurtma -> sotuv -> tölov zanjiri.
//
//	GET /api/v1/documents/{name}/{id}/structure
//	-> {"roots": [{document, id, number, date, posted, deleted, current, repeated, children: [...]}], "truncated": false}
//
// Bog'laniş ikki manbadan: (1) sxemadagi `ref: Document.X` maydonlari (sarlavha va tabel qismi); (2) "asosida
// kiritiş" izi - irmoq_doc_links (storage/doclinks.go). Avval joriy hujjatdan yuqoriga - otalari, keyin eng
// yuqoridagilardan pastga - barça bolalari. Foydalanuvçi öqiy olmaydigan tur, RLS doirasidan taşqari hujjat va
// yaşirin maydon orqali bog'laniş körinmaydi va u orqali davom etilmaydi.

// docStructureLimit — bitta javobdagi hujjatlar çegarasi; undan köp bölsa "truncated".
const docStructureLimit = 300

type docNode struct {
	key      storage.DocKey
	rec      storage.Record
	parents  map[storage.DocKey]bool
	children map[storage.DocKey]bool
}

// docRefField — boşqa hujjatga havola maydoni (section böş - sarlavha).
type docRefField struct{ section, field, target string }

type docGraph struct {
	s         *Server
	ctx       context.Context
	docs      map[string]*metadata.DocumentDef // öqişga ruxsat bor turlar
	scopes    map[string]rowScope
	refs      map[string][]docRefField // hujjat turi -> havolalari
	nodes     map[storage.DocKey]*docNode
	truncated bool
}

func (s *Server) newDocGraph(r *http.Request) *docGraph {
	p := principalOf(r)
	g := &docGraph{s: s, ctx: r.Context(), docs: map[string]*metadata.DocumentDef{}, scopes: map[string]rowScope{},
		refs: map[string][]docRefField{}, nodes: map[storage.DocKey]*docNode{}}
	for n, d := range s.reg().Documents {
		if p.can(metadata.PermDocuments, n, metadata.ActionRead) {
			g.docs[n] = d
			g.scopes[n] = p.scope(metadata.PermDocuments, n, metadata.ActionRead)
		}
	}
	for n, d := range g.docs {
		hidden := p.hiddenSet(metadata.PermDocuments, n)
		add := func(sec string, fields []metadata.FieldDef) {
			for _, f := range fields {
				if t, ok := f.RefDocument(); ok && g.docs[t.Name] != nil && !(sec == "" && hidden[f.Name]) {
					g.refs[n] = append(g.refs[n], docRefField{sec, f.Name, t.Name})
				}
			}
		}
		add("", d.HeaderFields)
		for _, sec := range d.TabularOrder {
			add(sec, d.TabularSections[sec])
		}
	}
	return g
}

func (g *docGraph) find(table, column string, ids []string) ([]storage.Record, error) {
	order := []string{"id"}
	if column == "doc_id" {
		order = []string{"doc_id", "line_no"}
	}
	return g.s.Store.Find(g.ctx, storage.Query{Table: table, OrderBy: order,
		Where: []storage.Condition{{Column: column, Op: storage.OpIn, Value: ids}}})
}

// put — hujjatni grafga qöşadi; ruxsat doirasidan taşqari yoki çegaradan oşsa nil.
func (g *docGraph) put(doc string, rec storage.Record) (n *docNode, fresh bool) {
	k := storage.DocKey{Doc: doc, ID: rec.ID}
	if n := g.nodes[k]; n != nil {
		return n, false
	}
	if !g.scopes[doc].matches(rec.Fields) {
		return nil, false
	}
	if len(g.nodes) >= docStructureLimit {
		g.truncated = true
		return nil, false
	}
	n = &docNode{key: k, rec: rec, parents: map[storage.DocKey]bool{}, children: map[storage.DocKey]bool{}}
	g.nodes[k] = n
	return n, true
}

// load — identifikatorlar böyiça hujjatlarni öqiydi; yangi qöşilganlarini qaytaradi.
func (g *docGraph) load(keys map[storage.DocKey]bool) ([]*docNode, error) {
	byDoc := map[string][]string{}
	for k := range keys {
		if g.nodes[k] == nil && g.docs[k.Doc] != nil {
			byDoc[k.Doc] = append(byDoc[k.Doc], k.ID)
		}
	}
	var fresh []*docNode
	for _, doc := range sortedKeys(byDoc) {
		recs, err := g.find(postgres.DocumentTable(doc), "id", byDoc[doc])
		if err != nil {
			return nil, err
		}
		for _, rec := range recs {
			if n, isNew := g.put(doc, rec); isNew {
				fresh = append(fresh, n)
			}
		}
	}
	return fresh, nil
}

func (g *docGraph) link(edges []storage.DocLink) {
	for _, e := range edges {
		c, p := g.nodes[e.Child], g.nodes[e.Parent]
		if c != nil && p != nil && c != p {
			c.parents[p.key], p.children[c.key] = true, true
		}
	}
}

func groupIDs(nodes []*docNode) (map[string][]string, []string) {
	byDoc, all := map[string][]string{}, make([]string, 0, len(nodes))
	for _, n := range nodes {
		byDoc[n.key.Doc] = append(byDoc[n.key.Doc], n.key.ID)
		all = append(all, n.key.ID)
	}
	return byDoc, all
}

func (g *docGraph) stored(ids []string) ([]storage.DocLink, error) {
	ls, ok := g.s.Store.(storage.DocLinkStore)
	if !ok {
		return nil, nil
	}
	return ls.DocLinks(g.ctx, ids)
}

// up — bir daraja yuqoriga: nodes'ning otalari.
func (g *docGraph) up(nodes []*docNode) ([]*docNode, error) {
	byDoc, ids := groupIDs(nodes)
	var edges []storage.DocLink
	add := func(child storage.DocKey, target string, v any) {
		if id, ok := v.(string); ok && id != "" {
			edges = append(edges, storage.DocLink{Child: child, Parent: storage.DocKey{Doc: target, ID: id}})
		}
	}
	for doc, docIDs := range byDoc {
		sections := map[string][]storage.Record{}
		for _, f := range g.refs[doc] {
			if f.section == "" {
				continue
			}
			if _, done := sections[f.section]; !done {
				rows, err := g.find(postgres.DocumentSectionTable(doc, f.section), "doc_id", docIDs)
				if err != nil {
					return nil, err
				}
				sections[f.section] = rows
			}
			for _, row := range sections[f.section] {
				add(storage.DocKey{Doc: doc, ID: fmt.Sprint(row.Fields["doc_id"])}, f.target, row.Fields[f.field])
			}
		}
	}
	for _, n := range nodes {
		for _, f := range g.refs[n.key.Doc] {
			if f.section == "" {
				add(n.key, f.target, n.rec.Fields[f.field])
			}
		}
	}
	stored, err := g.stored(ids)
	if err != nil {
		return nil, err
	}
	in := map[storage.DocKey]bool{}
	for _, n := range nodes {
		in[n.key] = true
	}
	for _, l := range stored {
		if in[l.Child] {
			edges = append(edges, l)
		}
	}
	want := map[storage.DocKey]bool{}
	for _, e := range edges {
		want[e.Parent] = true
	}
	fresh, err := g.load(want)
	if err != nil {
		return nil, err
	}
	g.link(edges)
	return fresh, nil
}

// down — bir daraja pastga: nodes'ning bolalari.
func (g *docGraph) down(nodes []*docNode) ([]*docNode, error) {
	byDoc, ids := groupIDs(nodes)
	var fresh []*docNode
	var edges []storage.DocLink
	want := map[storage.DocKey]bool{}
	for _, doc := range sortedKeys(g.refs) {
		for _, f := range g.refs[doc] {
			targets := byDoc[f.target]
			if len(targets) == 0 {
				continue
			}
			table := postgres.DocumentTable(doc)
			if f.section != "" {
				table = postgres.DocumentSectionTable(doc, f.section)
			}
			order := "id"
			if f.section != "" {
				order = "doc_id"
			}
			recs, err := g.s.Store.Find(g.ctx, storage.Query{Table: table, OrderBy: []string{order},
				Where: []storage.Condition{{Column: f.field, Op: storage.OpIn, Value: targets}}})
			if err != nil {
				return nil, err
			}
			for _, rec := range recs {
				parent, _ := rec.Fields[f.field].(string)
				child := storage.DocKey{Doc: doc, ID: rec.ID}
				if f.section != "" {
					child.ID = fmt.Sprint(rec.Fields["doc_id"])
					want[child] = true
				} else if n, isNew := g.put(doc, rec); isNew {
					fresh = append(fresh, n)
				}
				edges = append(edges, storage.DocLink{Child: child, Parent: storage.DocKey{Doc: f.target, ID: parent}})
			}
		}
	}
	stored, err := g.stored(ids)
	if err != nil {
		return nil, err
	}
	for _, l := range stored {
		if g.nodes[l.Parent] != nil {
			want[l.Child] = true
			edges = append(edges, l)
		}
	}
	more, err := g.load(want)
	if err != nil {
		return nil, err
	}
	g.link(edges)
	return append(fresh, more...), nil
}

// walk — step'ni yangi hujjat topilmay qolguniça takrorlaydi (grafdagi har hujjat bir marta, halqa xavfsiz).
func (g *docGraph) walk(from []*docNode, step func([]*docNode) ([]*docNode, error)) error {
	for len(from) > 0 {
		next, err := step(from)
		if err != nil {
			return err
		}
		from = next
	}
	return nil
}

func (g *docGraph) sorted(keys map[storage.DocKey]bool) []*docNode {
	out := make([]*docNode, 0, len(keys))
	for k := range keys {
		out = append(out, g.nodes[k])
	}
	at := func(n *docNode) time.Time { d, _ := n.rec.Fields["date"].(time.Time); return d }
	sort.Slice(out, func(i, j int) bool {
		if a, b := at(out[i]), at(out[j]); !a.Equal(b) {
			return a.Before(b)
		}
		return out[i].key.ID < out[j].key.ID
	})
	return out
}

func (g *docGraph) tree(n *docNode, current storage.DocKey, seen map[storage.DocKey]bool) map[string]any {
	out := map[string]any{"document": n.key.Doc, "id": n.key.ID, "number": n.rec.Fields["number"], "date": n.rec.Fields["date"],
		"posted": n.rec.Fields["posted"], "deleted": n.rec.Fields["deleted"], "current": n.key == current, "repeated": seen[n.key]}
	if g.docs[n.key.Doc].Numbering == nil {
		out["number"] = nil // raqamsiz hujjatda `number` oddiy maydon bölişi mumkin
	}
	kids := []map[string]any{}
	if !seen[n.key] {
		seen[n.key] = true
		for _, c := range g.sorted(n.children) {
			kids = append(kids, g.tree(c, current, seen))
		}
	}
	out["children"] = kids
	return out
}

func (s *Server) handleDocumentStructure(w http.ResponseWriter, r *http.Request) {
	doc, err := s.lookupDocument(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	g := s.newDocGraph(r)
	current := storage.DocKey{Doc: doc.Name, ID: r.PathValue("id")}
	start, err := g.load(map[storage.DocKey]bool{current: true})
	if err != nil {
		writeError(w, err)
		return
	}
	if len(start) == 0 {
		writeError(w, fmt.Errorf("%w: document %q, id=%s", storage.ErrNotFound, doc.Name, current.ID))
		return
	}
	if err := g.walk(start, g.up); err != nil {
		writeError(w, err)
		return
	}
	rootKeys := map[storage.DocKey]bool{}
	for k, n := range g.nodes {
		if len(n.parents) == 0 {
			rootKeys[k] = true
		}
	}
	if len(rootKeys) == 0 { // havolalar halqasi
		rootKeys[current] = true
	}
	roots := g.sorted(rootKeys)
	// Yuqoridan pastga: har daraja barça bolalarni qaytadan qidiradi - yuqoriga yurişda topilganlar ham kiradi.
	visited := map[storage.DocKey]bool{}
	level := roots
	for len(level) > 0 {
		for _, n := range level {
			visited[n.key] = true
		}
		if _, err := g.down(level); err != nil {
			writeError(w, err)
			return
		}
		next := map[storage.DocKey]bool{}
		for _, n := range level {
			for c := range n.children {
				if !visited[c] {
					next[c] = true
				}
			}
		}
		level = g.sorted(next)
	}
	seen := map[storage.DocKey]bool{}
	out := make([]map[string]any, 0, len(roots))
	for _, n := range roots {
		out = append(out, g.tree(n, current, seen))
	}
	writeJSON(w, http.StatusOK, map[string]any{"roots": out, "truncated": g.truncated})
}

// docLinkParent — yaratiş tanasidagi asos belgisi (based_on) bog'laniş uçun: sxemada e'lon qilingan, mavjud va
// foydalanuvçi öqiy oladigan manba. Aks holda nil - avvalgidek jim ötkaziladi (qatʼiy tekşiruv kerak bölgan
// hujjatda uni checkCreateFromBase bajaradi).
func (s *Server) docLinkParent(r *http.Request, doc *metadata.DocumentDef, ref *docBasedOnRef) (*storage.DocKey, error) {
	ls, ok := s.Store.(storage.DocLinkStore)
	if !ok || ref == nil || ref.Source == "" || ref.SourceID == "" {
		return nil, nil
	}
	for _, b := range doc.BasedOn {
		src, ok := b.Source()
		if !ok || !strings.EqualFold(src.Name, ref.Source) {
			continue
		}
		p := principalOf(r)
		if !p.can(metadata.PermDocuments, src.Name, metadata.ActionRead) {
			return nil, nil
		}
		header, _, err := s.fetchDocument(r.Context(), src, ref.SourceID)
		if err != nil || !p.scope(metadata.PermDocuments, src.Name, metadata.ActionRead).matches(header.Fields) {
			return nil, nil
		}
		if err := ls.EnsureDocLinks(r.Context()); err != nil {
			return nil, err
		}
		return &storage.DocKey{Doc: src.Name, ID: header.ID}, nil
	}
	return nil, nil
}
