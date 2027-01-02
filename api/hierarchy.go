package api

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Guruhlar daraxti (`hierarchical: true`, parent maydoni). Aylana bölib qolgan guruhlar daraxtdan yöqoladi, şuning uçun u ikki marta
// tekşiriladi: yozişdan oldin (checkHierarchyParent - foydalanuvçi sababini skriptlardan oldin köradi) va yozilgaç, tranzaksiya
// içida (treeMoves): orada boşqa tranzaksiya teskari köçirişni yozgan bölişi mumkin (O225).

const treeDepthLimit = 64

// treeLock - maʼlumotnoma daraxtining qulfi: parent yozadigan tranzaksiyalar navbat bilan işlaydi. Qatorlar va boşqa qulflardan
// oldin olinadi.
func treeLock(catalog string) storage.LockKey { return storage.LockKey{Register: "tree:" + catalog} }

// groupTree - bitta maʼlumotnoma daraxti; öqilgan element qayta öqilmaydi.
type groupTree struct {
	rd interface {
		Find(ctx context.Context, q storage.Query) ([]storage.Record, error)
	}
	table string
	rows  map[string]map[string]any
}

// row - element maydonlari; nil - bunday element yöq.
func (t *groupTree) row(ctx context.Context, id string) (map[string]any, error) {
	if row, ok := t.rows[id]; ok {
		return row, nil
	}
	recs, err := t.rd.Find(ctx, storage.Query{Table: t.table, Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: id}}, Limit: 1})
	if err != nil {
		return nil, err
	}
	if t.rows == nil {
		t.rows = map[string]map[string]any{}
	}
	t.rows[id] = nil
	if len(recs) > 0 {
		t.rows[id] = recs[0].Fields
	}
	return t.rows[id], nil
}

// climb - parent dan yuqoriga çiqib, id uçramasligini tekşiradi.
func (t *groupTree) climb(ctx context.Context, id, parent string) error {
	for cur, depth := parent, 0; cur != ""; depth++ {
		if strings.EqualFold(cur, id) {
			return fmt.Errorf("guruh o'ziga yoki o'z ichidagi guruhga joylashtirilmaydi (aylana)")
		}
		if depth > treeDepthLimit {
			return fmt.Errorf("guruhlar ierarxiyasi juda chuqur yoki aylana")
		}
		row, err := t.row(ctx, cur)
		if err != nil {
			return err
		}
		if row == nil {
			return fmt.Errorf("%w: guruh %s topilmadi", storage.ErrNotFound, cur)
		}
		cur, _ = row[metadata.HierarchyParent].(string)
	}
	return nil
}

// place - fields dagi parent guruh va aylana bermaydi.
func (t *groupTree) place(ctx context.Context, id string, fields map[string]any) error {
	parent, _ := fields[metadata.HierarchyParent].(string)
	if parent == "" {
		return nil
	}
	if !strings.EqualFold(parent, id) {
		row, err := t.row(ctx, parent)
		if err != nil {
			return err
		}
		if g, _ := row[metadata.HierarchyIsGroup].(bool); row != nil && !g {
			return fmt.Errorf("\"%s\" - guruh emas: element faqat guruh ichiga joylashtiriladi", metadata.HierarchyParent)
		}
	}
	return t.climb(ctx, id, parent)
}

// checkHierarchyParent - ierarxik ma'lumotnomada `parent` (2026-12-01): faqat guruh (is_group) bo'lishi, o'ziga
// va o'z avlodiga ishora qilmasligi shart (aylana bo'lmasin).
func (s *Server) checkHierarchyParent(r *http.Request, cat *metadata.CatalogDef, selfID string, fields map[string]any) error {
	if !cat.Hierarchical {
		return nil
	}
	return (&groupTree{rd: s.Store, table: postgres.CatalogTable(cat.Name)}).place(r.Context(), selfID, fields)
}

// checkUpdatedTree - bitta sörovdagi hamma özgariş birga: qatorlar eski daraxtga emas, sörovdan keyingisiga qarab tekşiriladi.
func (s *Server) checkUpdatedTree(ctx context.Context, cat *metadata.CatalogDef, ops []dmlOp) error {
	if !cat.Hierarchical {
		return nil
	}
	tree := &groupTree{rd: s.Store, table: postgres.CatalogTable(cat.Name)}
	for _, op := range ops {
		_, moved := op.fields[metadata.HierarchyParent]
		if _, group := op.fields[metadata.HierarchyIsGroup]; !moved && !group {
			continue
		}
		row, err := tree.row(ctx, op.id)
		if err != nil {
			return err
		}
		tree.rows[op.id] = mergeFields(row, op.fields)
	}
	for _, op := range ops {
		if err := tree.place(ctx, op.id, op.fields); err != nil {
			return fmt.Errorf("%s: %w", op.id, err)
		}
	}
	return nil
}

// treeMoves - tranzaksiya köçiradigan elementlar: maʼlumotnoma -> id -> yangi guruhi.
type treeMoves map[string]map[string]string

// add - fields dagi parent; yuqori darajaga çiqiş aylana bermaydi va hisobga olinmaydi.
func (m treeMoves) add(cat *metadata.CatalogDef, id string, fields map[string]any) {
	parent, _ := fields[metadata.HierarchyParent].(string)
	if !cat.Hierarchical || parent == "" {
		return
	}
	if m[cat.Name] == nil {
		m[cat.Name] = map[string]string{}
	}
	m[cat.Name][id] = parent
}

// write - fn daraxt qulfi ostida yozadi, aylana esa yozilganidan keyin qidiriladi.
func (m treeMoves) write(ctx context.Context, tx storage.Tx, fn func() error) error {
	if len(m) == 0 {
		return fn()
	}
	names := slices.Sorted(maps.Keys(m))
	if err := lockTrees(ctx, tx, names); err != nil {
		return err
	}
	if err := fn(); err != nil {
		return err
	}
	rd, err := storage.ReaderOf(tx)
	if err != nil {
		return err
	}
	for _, name := range names {
		tree := &groupTree{rd: rd, table: postgres.CatalogTable(name)}
		for _, id := range slices.Sorted(maps.Keys(m[name])) {
			if err := tree.climb(ctx, id, m[name][id]); err != nil {
				return fmt.Errorf("Catalog.%s %s: %w", name, id, err)
			}
		}
	}
	return nil
}

func lockTrees(ctx context.Context, tx storage.Tx, catalogs []string) error {
	keys := make([]storage.LockKey, len(catalogs))
	for i, name := range catalogs {
		keys[i] = treeLock(name)
	}
	return tx.Lock(ctx, keys)
}
