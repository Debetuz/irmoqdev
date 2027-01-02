package api

import (
	"context"
	"fmt"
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
// Xabar qismlarga bölingan bölsa (More) tekşiruv oxirgisida: oraliqda aylana vaqtinça bölişi mumkin.
func (s *Server) breakGroupCycles(ctx context.Context, tx storage.Tx, reg *metadata.SchemaRegistry, plan *metadata.ExchangePlanDef, self exSelf, node *exNode, msg *exMessage, changed []exObject) ([]exMet, error) {
	if msg.More || len(msg.Objects) == 0 {
		return nil, nil
	}
	rd, err := storage.ReaderOf(tx)
	if err != nil {
		return nil, err
	}
	var mets []exMet
	for _, name := range slices.Sorted(maps.Keys(reg.Catalogs)) {
		if !reg.Catalogs[name].Hierarchical || !plan.Has("catalog", name) {
			continue
		}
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
			m, err := s.newMet(node, now, was, 0, recordVersion(g))
			if err != nil {
				return nil, err
			}
			m.Kept, m.Lost = node.Code, self.Code
			if slices.ContainsFunc(changed, func(o exObject) bool { return o.ID == id }) { // köçirişni xabar olib kelgan
				m.Kept, m.Lost = self.Code, node.Code
			}
			mets = append(mets, *m)
		}
	}
	return mets, nil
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
