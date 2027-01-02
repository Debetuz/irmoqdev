package api

import (
	"context"
	"fmt"
	"hash/fnv"
	"maps"
	"slices"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// breakGroupCycles - almaşuvdan keyin aylana bölib qolgan guruhlarni oçadi (O138). Har bazada alohida töğri köçiriş
// (birida A -> B içiga, boşqasida B -> A içiga) birga aylana beradi: ikkala guruh ham daraxtdan yöqoladi va içiga hech narsa
// qöşib bölmaydi. Aylanadagi eng kiçik id li guruh eng yuqori darajaga çiqadi: tanlov faqat aylananing öziga bog'liq, şuning
// uçun uni bir vaqtda sezgan ikki baza ham bir xil holatga keladi. Özgariş yuborgan bazaga ham qaytadi va "uçraşgan
// tahrir" bölib röyxatga tuşadi.
//
// Xabar qismlarga bölingan bölsa (More) tekşiruv oxirgisida: oraliqda aylana vaqtinça bölişi mumkin. Oxirgi qismda obyekt bölmasligi
// mumkin (jurnal sahifasi aynan tölgan yoki qolgani yuborilmaydi), şuning uçun uni node.Partial eslatib turadi. Daraxtlar qulfi
// (lockTrees) olingan bölişi kerak.
func (s *Server) breakGroupCycles(ctx context.Context, tx storage.Tx, reg *metadata.SchemaRegistry, plan *metadata.ExchangePlanDef, self exSelf, node *exNode, msg *exMessage, changed []exObject) ([]exMet, error) {
	if msg.More || len(msg.Objects) == 0 && !node.Partial {
		return nil, nil
	}
	rd, err := storage.ReaderOf(tx)
	if err != nil {
		return nil, err
	}
	var mets []exMet
	for _, name := range planTrees(reg, plan) {
		table := postgres.CatalogTable(name)
		groups, err := rd.Find(ctx, storage.Query{Table: table, Where: []storage.Condition{{Column: metadata.HierarchyIsGroup, Op: storage.OpEq, Value: true}}})
		if err != nil {
			return nil, err
		}
		byID, parent := map[string]storage.Record{}, map[string]string{}
		for _, g := range groups {
			byID[g.ID] = g
			parent[g.ID], _ = g.Fields[metadata.HierarchyParent].(string)
		}
		for _, id := range groupCycles(parent) {
			g := byID[id]
			was, err := s.exchangeObject(ctx, reg, "catalog", name, g)
			if err != nil {
				return nil, err
			}
			now := was
			now.Fields = map[string]any{}
			for k, v := range was.Fields {
				now.Fields[k] = v
			}
			now.Fields[metadata.HierarchyParent] = nil
			// Manba belgisi yöq: özgariş hamma bazaga, jumladan xabar yuborganiga ham ketadi.
			if err := tx.Update(storage.WithChangeEcho(ctx, map[string]bool{id: true}), table, id, map[string]any{metadata.HierarchyParent: nil}, recordVersion(g)); err != nil {
				return nil, fmt.Errorf("Catalog.%s %s: %w", name, id, err)
			}
			mark, err := cycleMark(ctx, rd, node, msg, parent, id)
			if err != nil {
				return nil, err
			}
			_, paged, err := cycleEdit(ctx, rd, node, msg, id)
			if err != nil {
				return nil, err
			}
			m, err := s.newMet(node, now, was, 0, mark)
			if err != nil {
				return nil, err
			}
			m.Kept, m.Lost = node.Code, self.Code
			if paged || slices.ContainsFunc(changed, func(o exObject) bool { return o.ID == id }) { // köçirişni xabar olib kelgan
				m.Kept, m.Lost = self.Code, node.Code
			}
			mets = append(mets, *m)
		}
	}
	return mets, nil
}

// page - qabul qilingan sahifadan keyingi holat. Guruhlarning raqamlari oxirgi sahifagaça saqlanadi: aylana öşanda yeçiladi.
func (n *exNode) page(msg *exMessage) {
	if n.Partial = msg.More; !msg.More {
		n.PartialSeqs = nil
		return
	}
	for _, o := range msg.Objects {
		if parent, _ := o.Fields[metadata.HierarchyParent].(string); parent != "" && o.Kind == "catalog" && o.Fields[metadata.HierarchyIsGroup] == true && o.Seq != nil && *o.Seq > 0 {
			if n.PartialSeqs == nil {
				n.PartialSeqs = map[string]int64{}
			}
			n.PartialSeqs[o.ID] = *o.Seq
		} else {
			delete(n.PartialSeqs, o.ID) // keyingi sahifada daraxtning yuqorisiga çiqqan
		}
	}
}

// cycleMark - ikkala bazada bir xil çiqadigan aylana raqami: undagi har guruhning oxirgi tahriri qaysi bazada bölsa, öşa yerdagi
// raqami (xabarda yoki uning oldingi sahifalarida kelgani - yuboruvçiniki, qolgani - şu bazaniki). Aylanani ikkala baza alohida yeçişi mumkin,
// yozuv versiyasi esa ularda har xil (bir bazada guruh ikki marta tahrirlangan): u bilan bitta uçraşuv ikki yozuv bölib çiqardi (O239).
func cycleMark(ctx context.Context, rd storage.TxReader, node *exNode, msg *exMessage, parent map[string]string, id string) (int64, error) {
	sum := fnv.New64a()
	for at := id; ; {
		seq, _, err := cycleEdit(ctx, rd, node, msg, at)
		if err != nil {
			return 0, err
		}
		fmt.Fprintln(sum, at, seq)
		if at = parent[at]; at == id {
			return int64(sum.Sum64()), nil
		}
	}
}

// cycleEdit - guruhning oxirgi tahriri raqami. paged - uni xabarning oldingi sahifasi olib kelgan: undan keyin guruh şu bazada ham
// tahrirlangan bölsa, raqam bizniki.
func cycleEdit(ctx context.Context, rd storage.TxReader, node *exNode, msg *exMessage, id string) (seq int64, paged bool, err error) {
	for _, o := range msg.Objects {
		if o.ID == id && o.Seq != nil && *o.Seq > 0 { // 0 - yuboruvçining öz tahriri yöq, mazmunni undan oldin şu baza bergan
			return *o.Seq, false, nil
		}
	}
	last := func(more ...storage.Condition) (*storage.Record, error) {
		recs, err := rd.Find(ctx, storage.Query{Table: storage.ChangesTable, OrderBy: []string{"seq"}, OrderDesc: true, Limit: 1,
			Where: append([]storage.Condition{{Column: "object_id", Op: storage.OpEq, Value: id}}, more...)})
		if err != nil || len(recs) == 0 {
			return nil, err
		}
		return &recs[0], nil
	}
	if came := node.PartialSeqs[id]; came > 0 {
		rec, err := last()
		if err != nil {
			return 0, false, err
		}
		if rec == nil || rec.Fields["origin"] == node.Code {
			return came, true, nil
		}
	}
	rec, err := last(storage.Condition{Column: "origin", Op: storage.OpNeq, Value: node.Code})
	if err != nil || rec == nil {
		return 0, false, err
	}
	seq, _ = rec.Fields["seq"].(int64)
	return seq, false, nil
}

// planTrees - rejadagi guruhli maʼlumotnomalar.
func planTrees(reg *metadata.SchemaRegistry, plan *metadata.ExchangePlanDef) (names []string) {
	for _, name := range slices.Sorted(maps.Keys(reg.Catalogs)) {
		if reg.Catalogs[name].Hierarchical && plan.Has("catalog", name) {
			names = append(names, name)
		}
	}
	return names
}

// groupCycles - har bir aylanadan bittadan (eng kiçik) id, tartibli. parent: guruh -> uning guruhi ("" - yuqori daraja).
func groupCycles(parent map[string]string) []string {
	var out []string
	seen := map[string]int{} // qaysi yuriş körgani
	walk := 0
	for start := range parent {
		walk++
		id := start
		for id != "" && seen[id] == 0 {
			seen[id] = walk
			id = parent[id]
		}
		if id == "" || seen[id] != walk {
			continue
		}
		least := id
		for next := parent[id]; next != id; next = parent[next] {
			least = min(least, next)
		}
		out = append(out, least)
	}
	slices.Sort(out)
	return out
}

// lateRefs - xabardagi hali yozilmagan elementga havola: FK darrov tekşiriladi, şuning uçun aylana (A -> B -> A) hech qaysi
// tartibda bir yurişda yozilmaydi (O205). Ixtiyoriy havola avval böş yoziladi, hamma element yozilgaç töldiriladi. Majburiysi
// qoladi: uni baza xatosi aytadi.
type lateRefs struct {
	missing map[string]bool // xabarda bor, bazada hali yöq
	writes  []lateRef
}

type lateRef struct {
	catalog, table, id string
	fields             map[string]any
	version            int64
}

func newLateRefs(catalogs []exObject, local map[string]*exObject) *lateRefs {
	l := &lateRefs{missing: map[string]bool{}}
	for _, o := range catalogs {
		if local[o.ID] == nil {
			l.missing[o.ID] = true
		}
	}
	return l
}

// hold - fields dagi kutadigan havolalarni böşatadi; version - şu yozişdan keyingi versiya.
func (l *lateRefs) hold(c *metadata.CatalogDef, table, id string, fields map[string]any, version int64) {
	delete(l.missing, id) // şu yozişda paydo böladi: öziga havolasi kutmaydi
	refs := map[string]any{}
	for _, f := range c.Attributes {
		if _, ok := f.RefCatalog(); !ok || !f.Optional && !f.GroupOptional {
			continue
		}
		if to, _ := fields[f.Name].(string); l.missing[to] {
			refs[f.Name], fields[f.Name] = to, nil
		}
	}
	if len(refs) > 0 {
		l.writes = append(l.writes, lateRef{c.Name, table, id, refs, version})
	}
}

func (l *lateRefs) write(ctx context.Context, tx storage.Tx) error {
	for _, w := range l.writes {
		if err := tx.Update(ctx, w.table, w.id, w.fields, w.version); err != nil {
			return fmt.Errorf("Catalog.%s %s: %w", w.catalog, w.id, err)
		}
	}
	return nil
}
