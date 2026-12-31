package query

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// ResolveError — sxema bilan tekshiruv xatosi (nom, tur, agregat qoidalari), aniq joy bilan.
type ResolveError struct {
	Pos Pos
	Msg string
}

func (e *ResolveError) Error() string { return fmt.Sprintf("so'rov %s: %s", e.Pos, e.Msg) }

func errAt(p Pos, format string, args ...any) error {
	return &ResolveError{Pos: p, Msg: fmt.Sprintf(format, args...)}
}

// Prepare — so'rov matnini o'qiydi va sxema bilan tekshirib, storage'ga beriladigan neytral rejani qaytaradi.
func Prepare(src string, reg *metadata.SchemaRegistry) (*storage.PlanQuery, error) {
	q, err := Parse(src)
	if err != nil {
		return nil, err
	}
	return Resolve(q, reg)
}

// Resolve — AST'ni sxema bilan tekshiradi: manbalar, ustunlar, havola bo'ylab o'tish (yashirin LEFT JOIN), turlar (decimal aniq),
// agregat qoidalari, UNION mosligi, parametr turlari. Xatolar — *ResolveError (qator:ustun bilan).
func Resolve(q *Query, reg *metadata.SchemaRegistry) (*storage.PlanQuery, error) {
	return resolveWithParams(q, reg, nil, nil)
}

// resolveWithParams — Resolve, lekin ba'zi parametrlar turi oldindan ma'lum (DML: `SET maydon = &P` - &P maydon turida).
// widened - turi qiymati böyiça kengaytirilgan decimal parametrlar (query.RunPlan), xato matni uçun.
func resolveWithParams(q *Query, reg *metadata.SchemaRegistry, known map[string]storage.ColType, widened []string) (*storage.PlanQuery, error) {
	r := &resolver{idx: newSchemaIndex(reg), params: map[string]*paramInfo{}, widened: widened}
	names := make([]string, 0, len(known))
	for name := range known {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		r.params[name] = &paramInfo{t: known[name], known: true, pos: q.P}
		r.paramOrder = append(r.paramOrder, name)
	}
	pq, err := r.resolveQuery(q, nil, true)
	if err != nil {
		return nil, err
	}
	for _, name := range r.paramOrder {
		info := r.params[name]
		if !info.known {
			return nil, errAt(info.pos, "&%s parametri turi aniqlanmadi — uni turi ma'lum ustun/ifoda bilan solishtiring", name)
		}
		ref := info.ref
		if info.refConflict {
			ref = ""
		}
		pq.Params = append(pq.Params, storage.PlanParam{Name: name, Type: info.t, Ref: ref, Rows: info.rows})
	}
	pq.WithParamTypes = func(types map[string]storage.ColType) (*storage.PlanQuery, error) {
		all := make(map[string]storage.ColType, len(known)+len(types))
		for n, t := range known {
			all[n] = t
		}
		wide := make([]string, 0, len(types))
		for n, t := range types {
			all[n] = t
			wide = append(wide, n)
		}
		sort.Strings(wide)
		return resolveWithParams(q, reg, all, wide)
	}
	return pq, nil
}

type paramInfo struct {
	t storage.ColType
	// ref — parametr bog'langan havola nishoni (refTargetOf); refConflict — turli nishonli havolalar bilan solishtirilgan.
	ref         string
	refConflict bool
	known       bool
	pos         Pos
	nodes       []*storage.PParam
	rows        []storage.PlanColumn // jadval parametri (rows.go); nil - bitta qiymat yoki röyxat
}

type resolver struct {
	idx        *schemaIndex
	navSeq     int
	params     map[string]*paramInfo
	paramOrder []string
	dsDepth    int // jonli Dataset.X içma-iç çuqurligi (halqadan himoya)
	widened    []string
}

// srcEntry — SELECT doirasidagi bitta manba (FROM/JOIN): taxallus va ustunlar.
type srcEntry struct {
	alias  string
	label  string
	cols   []column
	byName map[string]int
}

func newEntry(alias, label string, cols []column) *srcEntry {
	e := &srcEntry{alias: alias, label: label, cols: cols, byName: make(map[string]int, len(cols))}
	for i, c := range cols {
		e.byName[strings.ToLower(c.name)] = i
	}
	return e
}

// scope — bitta SELECT'ning nomlar doirasi; parent — tashqi so'rov (bog'langan ichki so'rovlar uchun).
type scope struct {
	parent  *scope
	sel     *storage.PlanSelect
	entries []*srcEntry
	nav     map[string]string // "alias.ustun[.ustun]" -> yoyilgan JOIN taxallusi
	own     map[string]bool   // shu SELECT'ning taxalluslari (yoyilgan JOIN'lar ham) — guruhlash tekshiruvi uchun
	noNav   bool              // JOIN … ON ichida havola bo'ylab o'tish taqiqlangan
	sealed  bool              // içki sörovlar bu doirani körmaydi (virtual jadval şarti, vtCond)

	grouped   bool
	groupKeys map[string]bool
}

// outer - şu doiradagi ifodaning içki sörovi uçun taşqi doira.
func (sc *scope) outer() *scope {
	if sc != nil && sc.sealed {
		return nil
	}
	return sc
}

func (sc *scope) findAlias(name string) *srcEntry {
	for s := sc; s != nil; s = s.parent {
		for _, e := range s.entries {
			if strings.EqualFold(e.alias, name) {
				return e
			}
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// So'rov, SELECT
// ---------------------------------------------------------------------------

func (r *resolver) resolveQuery(q *Query, outer *scope, top bool) (*storage.PlanQuery, error) {
	pq := &storage.PlanQuery{UnionAll: q.UnionAll, Limit: q.Limit, Offset: q.Offset}
	var scopes []*scope
	for i, s := range q.Selects {
		ps, sc, err := r.resolveSelect(s, outer)
		if err != nil {
			return nil, err
		}
		cols := make([]storage.PlanColumn, len(ps.Items))
		for j, it := range ps.Items {
			cols[j] = storage.PlanColumn{Name: it.Name, Type: it.Expr.Type(), Ref: it.Ref}
		}
		if i == 0 {
			pq.Columns = cols
		} else {
			merged, err := unifyColumns(pq.Columns, cols)
			if err != nil {
				return nil, errAt(s.P, "%v", err)
			}
			pq.Columns = merged
		}
		pq.Selects = append(pq.Selects, ps)
		scopes = append(scopes, sc)
	}

	for _, o := range q.OrderBy {
		po, err := r.resolveOrder(o, pq, scopes)
		if err != nil {
			return nil, err
		}
		pq.OrderBy = append(pq.OrderBy, po)
	}

	if q.Totals != nil {
		t, err := r.resolveTotals(q.Totals, pq)
		if err != nil {
			return nil, err
		}
		pq.Totals = t
	}
	return pq, nil
}

func (r *resolver) resolveOrder(o OrderItem, pq *storage.PlanQuery, scopes []*scope) (storage.PlanOrder, error) {
	pos := o.Expr.Position()
	switch e := o.Expr.(type) {
	case *Literal:
		if e.Kind == LitInt {
			n, err := strconv.Atoi(e.Text)
			if err != nil || n < 1 || n > len(pq.Columns) {
				return storage.PlanOrder{}, errAt(pos, "ORDER BY tartib raqami 1..%d oralig'ida bo'lishi kerak", len(pq.Columns))
			}
			c := pq.Columns[n-1]
			return storage.PlanOrder{Expr: &storage.PResultColumn{Index: n - 1, Name: c.Name, T: c.Type}, Desc: o.Desc}, nil
		}
	case *Path:
		if len(e.Parts) == 1 {
			for i, c := range pq.Columns {
				if strings.EqualFold(c.Name, e.Parts[0]) {
					return storage.PlanOrder{Expr: &storage.PResultColumn{Index: i, Name: c.Name, T: c.Type}, Desc: o.Desc}, nil
				}
			}
		}
	}
	if isConst(o.Expr) {
		return storage.PlanOrder{}, errAt(pos, "ORDER BY'da özgarmas qiymat yozilmaydi - ustun, ifoda yoki natija ustunining tartib raqamini (1..%d) yozing", len(pq.Columns))
	}
	if len(pq.Selects) != 1 {
		return storage.PlanOrder{}, errAt(pos, "UNION'da ORDER BY faqat natija ustuni nomi yoki tartib raqami bilan ishlaydi")
	}
	sc := scopes[0]
	if containsWindow(o.Expr) {
		return storage.PlanOrder{}, errAt(pos, "ORDER BY'da oyna funksiyasini to'g'ridan-to'g'ri yozib bo'lmaydi — uni SELECT'da AS bilan nomlang va shu nom bilan tartiblang")
	}
	if !sc.grouped && containsAgg(o.Expr) {
		return storage.PlanOrder{}, errAt(pos, "ORDER BY: agregat funksiya guruhlanmagan sörovda ishlatilmaydi - GROUP BY yozing yoki agregatni SELECT'da hisoblang")
	}
	ex, _, err := r.resolveExpr(sc, o.Expr)
	if err != nil {
		return storage.PlanOrder{}, err
	}
	if sc.grouped {
		if err := checkGrouped(ex, sc.own, sc.groupKeys, false); err != nil {
			return storage.PlanOrder{}, errAt(pos, "ORDER BY: %v", err)
		}
	}
	// SELECT DISTINCT: faqat natijada bor ifoda. Boşqasida bitta natija qatoriga bir neçta tartib qiymati töğri keladi -
	// PostgreSQL rad etadi, SQLite tasodifiysini oladi.
	if ps := pq.Selects[0]; ps.Distinct {
		key := storage.DumpExpr(ex)
		for i, it := range ps.Items {
			if storage.DumpExpr(it.Expr) == key {
				c := pq.Columns[i]
				return storage.PlanOrder{Expr: &storage.PResultColumn{Index: i, Name: c.Name, T: c.Type}, Desc: o.Desc}, nil
			}
		}
		return storage.PlanOrder{}, errAt(pos, "SELECT DISTINCT bilan ORDER BY'da faqat natijadagi ustun yoki ifoda yoziladi - uni SELECT'ga qöşing yoki DISTINCT örniga GROUP BY va agregat işlating")
	}
	return storage.PlanOrder{Expr: ex, Desc: o.Desc}, nil
}

func (r *resolver) resolveSelect(s *Select, outer *scope) (*storage.PlanSelect, *scope, error) {
	ps := &storage.PlanSelect{Distinct: s.Distinct}
	sc := &scope{parent: outer, sel: ps, nav: map[string]string{}, own: map[string]bool{}}

	src, err := r.addSource(sc, s.From, outer)
	if err != nil {
		return nil, nil, err
	}
	ps.From = src

	for _, j := range s.Joins {
		js, err := r.addSource(sc, j.Source, outer)
		if err != nil {
			return nil, nil, err
		}
		sc.noNav = true
		on, _, err := r.resolveExpr(sc, j.On)
		sc.noNav = false
		if err != nil {
			return nil, nil, err
		}
		if containsAgg(j.On) {
			return nil, nil, errAt(j.On.Position(), "agregat funksiya JOIN … ON ichida ishlatilmaydi")
		}
		if containsWindow(j.On) {
			return nil, nil, errAt(j.On.Position(), "oyna funksiyasi (OVER) JOIN … ON ichida ishlatilmaydi")
		}
		if err := r.requireBool(on, j.On.Position(), "JOIN … ON sharti"); err != nil {
			return nil, nil, err
		}
		ps.Joins = append(ps.Joins, storage.PlanJoin{Kind: storage.PlanJoinKind(j.Kind), Source: js, On: on})
	}

	// Tanlanadigan elementlar.
	hasAgg := false
	names := map[string]bool{}
	var itemPos []Pos
	for i, it := range s.Items {
		var items []storage.PlanItem
		if it.Star {
			items, err = r.expandStar(sc, it)
			if err != nil {
				return nil, nil, err
			}
		} else {
			ex, et, err := r.resolveExpr(sc, it.Expr)
			if err != nil {
				return nil, nil, err
			}
			if pp, ok := ex.(*storage.PParam); ok && !r.params[pp.Name].known {
				return nil, nil, errAt(it.P, "&%s parametri turi aniqlanmadi — uni tanlab bo'lmaydi", pp.Name)
			}
			if containsAgg(it.Expr) {
				hasAgg = true
			}
			items = []storage.PlanItem{{Name: itemName(it, ex, i), Expr: ex, Ref: refTargetOf(et)}}
		}
		for _, pi := range items {
			key := strings.ToLower(pi.Name)
			if names[key] {
				return nil, nil, errAt(it.P, "natija ustun nomi %q takrorlandi — AS bilan boshqa nom bering", pi.Name)
			}
			names[key] = true
			ps.Items = append(ps.Items, pi)
			itemPos = append(itemPos, it.P)
		}
	}

	if s.Where != nil {
		if containsAgg(s.Where) {
			return nil, nil, errAt(s.Where.Position(), "agregat funksiya WHERE ichida ishlatilmaydi (HAVING'dan foydalaning)")
		}
		if containsWindow(s.Where) {
			return nil, nil, errAt(s.Where.Position(), "oyna funksiyasi (OVER) WHERE ichida ishlatilmaydi — uni ichki so'rovda hisoblab, tashqi so'rovda filtrlang")
		}
		w, _, err := r.resolveExpr(sc, s.Where)
		if err != nil {
			return nil, nil, err
		}
		if err := r.requireBool(w, s.Where.Position(), "WHERE sharti"); err != nil {
			return nil, nil, err
		}
		ps.Where = w
	}
	for _, g := range s.GroupBy {
		if containsAgg(g) {
			return nil, nil, errAt(g.Position(), "agregat funksiya GROUP BY ichida ishlatilmaydi")
		}
		if containsWindow(g) {
			return nil, nil, errAt(g.Position(), "oyna funksiyasi (OVER) GROUP BY ichida ishlatilmaydi")
		}
		if isConst(g) {
			return nil, nil, errAt(g.Position(), "GROUP BY'da özgarmas qiymat yozilmaydi (ustun tartib raqami ham) - ustun yoki ifoda yozing; umumiy jami uçun GROUP BY'siz agregat yoki TOTALS ... BY OVERALL")
		}
		ge, _, err := r.resolveExpr(sc, g)
		if err != nil {
			return nil, nil, err
		}
		ps.GroupBy = append(ps.GroupBy, ge)
	}
	if s.Having != nil {
		if containsWindow(s.Having) {
			return nil, nil, errAt(s.Having.Position(), "oyna funksiyasi (OVER) HAVING ichida ishlatilmaydi — uni ichki so'rovda hisoblab, tashqi so'rovda filtrlang")
		}
		h, _, err := r.resolveExpr(sc, s.Having)
		if err != nil {
			return nil, nil, err
		}
		if err := r.requireBool(h, s.Having.Position(), "HAVING sharti"); err != nil {
			return nil, nil, err
		}
		ps.Having = h
		if containsAgg(s.Having) {
			hasAgg = true
		}
	}

	sc.grouped = hasAgg || len(ps.GroupBy) > 0 || s.Having != nil
	if sc.grouped {
		sc.groupKeys = map[string]bool{}
		for _, g := range ps.GroupBy {
			sc.groupKeys[storage.DumpExpr(g)] = true
		}
		for i, it := range ps.Items {
			if err := checkGrouped(it.Expr, sc.own, sc.groupKeys, false); err != nil {
				return nil, nil, errAt(itemPos[i], "%v", err)
			}
		}
		if ps.Having != nil {
			if err := checkGrouped(ps.Having, sc.own, sc.groupKeys, false); err != nil {
				return nil, nil, errAt(s.Having.Position(), "HAVING: %v", err)
			}
		}
	}
	return ps, sc, nil
}

// itemName — natija ustuni nomi: taxallus, aks holda ustun bo'lsa uning ASL nomi (sxemadagi yozuv), aks holda colN.
func itemName(it SelectItem, ex storage.PlanExpr, idx int) string {
	if it.Alias != "" {
		return it.Alias
	}
	if c, ok := ex.(*storage.PColumn); ok {
		return c.Column
	}
	return fmt.Sprintf("col%d", idx+1)
}

// addSource — manbani doiraga qo'shadi (taxallus va ustunlar) va reja manbasini qaytaradi.
func (r *resolver) addSource(sc *scope, src Source, outer *scope) (storage.PlanSource, error) {
	var alias string
	var entry *srcEntry
	var plan storage.PlanSource
	pos := src.Position()

	switch x := src.(type) {
	case *TableSource:
		if dsName, dsQuery, ok := r.idx.liveDataset(x.Path); ok && !x.HasArgs {
			// Jonli dataset - uning so'rovi içki so'rov sifatida (BI-1).
			if r.dsDepth >= 4 {
				return nil, errAt(pos, "Dataset.%s: dataset'lar içma-iç juda çuqur (halqa bo'lishi mumkin)", dsName)
			}
			q, err := Parse(dsQuery)
			if err != nil {
				return nil, errAt(pos, "Dataset.%s: %v", dsName, err)
			}
			al := x.Alias
			if al == "" {
				al = x.Path[len(x.Path)-1]
			}
			r.dsDepth++
			pl, err := r.addSource(sc, &SubquerySource{node: x.node, Query: q, Alias: al}, outer)
			r.dsDepth--
			if sq, ok := pl.(*storage.PlanSubquery); ok {
				sq.Dataset = dsName // qator çeklovi (scope.go) dataset ustunlariga ham qöyiladi
			}
			return pl, err
		}
		if kind, vt, ok := virtualKind(x.Path); ok {
			v, ent, err := r.addVirtual(sc, x, kind, vt)
			if err != nil {
				return nil, err
			}
			plan, entry, alias = v, ent, ent.alias
			break
		}
		rel, err := r.idx.relationFor(x.Path)
		if err != nil {
			return nil, errAt(pos, "%v", err)
		}
		if x.HasArgs {
			return nil, errAt(pos, "%s: argumentlar faqat virtual jadvalda (Balance, Turnover, SliceLast) bo'ladi", rel.label)
		}
		alias = x.Alias
		if alias == "" {
			alias = x.Path[len(x.Path)-1]
		}
		entry = newEntry(alias, rel.label, rel.cols)
		t := rel.plan
		t.Alias = alias
		plan = &t
	case *SubquerySource:
		// Ichki so'rov (FROM'da) qo'shni manbalarni ko'rmaydi (LATERAL yo'q); faqat tashqi so'rov doirasini.
		sub, err := r.resolveQuery(x.Query, outer, false)
		if err != nil {
			return nil, err
		}
		alias = x.Alias
		cols := make([]column, len(sub.Columns))
		for i, c := range sub.Columns {
			cols[i] = column{name: c.Name, t: typ{ColType: c.Type}}
		}
		entry = newEntry(alias, "ichki so'rov", cols)
		plan = &storage.PlanSubquery{Alias: alias, Query: sub}
	case *RowsSource:
		pl, ent, err := r.addRows(x)
		if err != nil {
			return nil, err
		}
		plan, entry, alias = pl, ent, ent.alias
	}

	if strings.HasPrefix(alias, "_") {
		return nil, errAt(pos, "taxallus %q '_' bilan boshlanmasin (ichki nomlar uchun ajratilgan)", alias)
	}
	for _, e := range sc.entries {
		if strings.EqualFold(e.alias, alias) {
			return nil, errAt(pos, "taxallus %q takrorlandi — manbalarga turli taxallus bering (AS nom)", alias)
		}
	}
	sc.entries = append(sc.entries, entry)
	sc.own[alias] = true
	return plan, nil
}

func (r *resolver) expandStar(sc *scope, it SelectItem) ([]storage.PlanItem, error) {
	var entries []*srcEntry
	if it.Qualifier == "" {
		entries = sc.entries
	} else {
		e := sc.findAlias(it.Qualifier)
		if e == nil {
			return nil, errAt(it.P, "taxallus %q topilmadi", it.Qualifier)
		}
		entries = []*srcEntry{e}
	}
	var out []storage.PlanItem
	for _, e := range entries {
		for _, c := range e.cols {
			out = append(out, storage.PlanItem{Name: c.name, Expr: &storage.PColumn{Alias: e.alias, Column: c.name, T: c.t.ColType, JSON: c.t.json}})
		}
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Ustun yo'li va havola bo'ylab o'tish
// ---------------------------------------------------------------------------

func (r *resolver) resolvePath(sc *scope, p *Path) (storage.PlanExpr, typ, error) {
	parts := p.Parts
	var entry *srcEntry
	var colName string
	var rest []string

	if len(parts) >= 2 {
		if e := sc.findAlias(parts[0]); e != nil {
			entry, colName, rest = e, parts[1], parts[2:]
		}
	}
	if entry == nil {
		e, err := r.lookupBare(sc, parts[0], p.P)
		if err != nil {
			return nil, typ{}, err
		}
		entry, colName, rest = e, parts[0], parts[1:]
	}
	i, ok := entry.byName[strings.ToLower(colName)]
	if !ok {
		names := make([]string, len(entry.cols))
		for k, c := range entry.cols {
			names[k] = c.name
		}
		return nil, typ{}, errAt(p.P, "%s.%s topilmadi (%s ustunlari: %s)", entry.alias, colName, entry.label, strings.Join(names, ", "))
	}
	cur := entry.cols[i]
	curAlias := entry.alias

	for _, part := range rest {
		if sc.noNav {
			return nil, typ{}, errAt(p.P, "havola bo'ylab o'tish JOIN … ON ichida qo'llanmaydi — aniq JOIN yozing")
		}
		if cur.t.refKind == "" {
			return nil, typ{}, errAt(p.P, "%s.%s havola emas, .%s bilan o'tib bo'lmaydi", curAlias, cur.name, part)
		}
		rel, err := r.idx.relationForRef(cur.t.refKind, cur.t.refName)
		if err != nil {
			return nil, typ{}, errAt(p.P, "%v", err)
		}
		target, ok := rel.col(part)
		if !ok {
			return nil, typ{}, errAt(p.P, "%s.%s ko'rsatgan %s da %q ustuni yo'q (ustunlar: %s)", curAlias, cur.name, rel.label, part, rel.colNames())
		}
		key := strings.ToLower(curAlias + "." + cur.name)
		navAlias, done := sc.nav[key]
		if !done {
			r.navSeq++
			navAlias = fmt.Sprintf("_n%d", r.navSeq)
			t := rel.plan
			t.Alias = navAlias
			sc.sel.Joins = append(sc.sel.Joins, storage.PlanJoin{
				Kind:   storage.PlanLeft,
				Source: &t,
				On: &storage.PBinary{Op: "=",
					L: &storage.PColumn{Alias: curAlias, Column: cur.name, T: cur.t.ColType},
					R: &storage.PColumn{Alias: navAlias, Column: "id", T: storage.ColType{Kind: storage.ValUUID}},
					T: storage.ColType{Kind: storage.ValBool}},
			})
			sc.nav[key] = navAlias
			sc.own[navAlias] = true
		}
		curAlias, cur = navAlias, target
	}
	return &storage.PColumn{Alias: curAlias, Column: cur.name, T: cur.t.ColType, JSON: cur.t.json}, cur.t, nil
}

// lookupBare — taxallussiz ustun nomi: eng yaqin doiradagi yagona manba (bir nechta bo'lsa — noaniqlik xatosi).
func (r *resolver) lookupBare(sc *scope, name string, pos Pos) (*srcEntry, error) {
	lname := strings.ToLower(name)
	for s := sc; s != nil; s = s.parent {
		var found []*srcEntry
		for _, e := range s.entries {
			if _, ok := e.byName[lname]; ok {
				found = append(found, e)
			}
		}
		switch len(found) {
		case 1:
			return found[0], nil
		case 0:
			continue
		}
		aliases := make([]string, len(found))
		for i, e := range found {
			aliases[i] = e.alias
		}
		return nil, errAt(pos, "ustun %q bir nechta manbada bor (%s) — taxallus bilan yozing (masalan %s.%s)", name, strings.Join(aliases, ", "), aliases[0], name)
	}
	var aliases []string
	for _, e := range sc.entries {
		aliases = append(aliases, e.alias)
	}
	return nil, errAt(pos, "ustun yoki taxallus %q topilmadi (manbalar: %s)", name, strings.Join(aliases, ", "))
}

// ---------------------------------------------------------------------------
// Ifodalar
// ---------------------------------------------------------------------------

var boolT = storage.ColType{Kind: storage.ValBool}

func (r *resolver) resolveExpr(sc *scope, e Expr) (storage.PlanExpr, typ, error) {
	switch x := e.(type) {
	case *Literal:
		return r.resolveLiteral(x)
	case *Param:
		info := r.params[x.Name]
		if info == nil {
			info = &paramInfo{pos: x.P}
			r.params[x.Name] = info
			r.paramOrder = append(r.paramOrder, x.Name)
		}
		if info.rows != nil {
			return nil, typ{}, errAt(x.P, "&%s - qatorlar jadvali: u faqat FROM yoki JOIN da işlatiladi (ustunini şu yerdagi taxallus bilan oling)", x.Name)
		}
		node := &storage.PParam{Name: x.Name, T: info.t}
		if !info.known {
			info.nodes = append(info.nodes, node)
		}
		return node, typ{ColType: info.t}, nil
	case *Path:
		return r.resolvePath(sc, x)

	case *Unary:
		xe, xt, err := r.resolveExpr(sc, x.X)
		if err != nil {
			return nil, typ{}, err
		}
		if x.Op == "NOT" {
			if err := r.requireBool(xe, x.P, "NOT operandi"); err != nil {
				return nil, typ{}, err
			}
			return &storage.PUnary{Op: "NOT", X: xe, T: boolT}, plain(storage.ValBool), nil
		}
		if !isNumeric(xt.Kind) {
			return nil, typ{}, errAt(x.P, "unar %q faqat sonlar uchun; %s topildi", x.Op, xt)
		}
		return &storage.PUnary{Op: x.Op, X: xe, T: xt.ColType}, xt, nil

	case *Binary:
		return r.resolveBinary(sc, x)

	case *IsNull:
		xe, _, err := r.resolveExpr(sc, x.X)
		if err != nil {
			return nil, typ{}, err
		}
		return &storage.PIsNull{X: xe, Not: x.Not}, plain(storage.ValBool), nil

	case *In:
		xe, xt, err := r.resolveExpr(sc, x.X)
		if err != nil {
			return nil, typ{}, err
		}
		out := &storage.PIn{X: xe, Not: x.Not}
		if x.Sub != nil {
			sub, err := r.resolveQuery(x.Sub, sc.outer(), false)
			if err != nil {
				return nil, typ{}, err
			}
			if len(sub.Columns) != 1 {
				return nil, typ{}, errAt(x.P, "IN (so'rov) bitta ustun qaytarishi kerak, %d ustun topildi", len(sub.Columns))
			}
			if err := r.bind(xe, typ{ColType: sub.Columns[0].Type}, x.P); err != nil {
				return nil, typ{}, err
			}
			if err := checkComparable(xt, typ{ColType: sub.Columns[0].Type}, false); err != nil {
				return nil, typ{}, errAt(x.P, "IN: %v", err)
			}
			out.Sub = sub
			return out, plain(storage.ValBool), nil
		}
		for _, le := range x.List {
			ex, et, err := r.resolveExpr(sc, le)
			if err != nil {
				return nil, typ{}, err
			}
			if err := r.bind(ex, xt, le.Position()); err != nil {
				return nil, typ{}, err
			}
			if err := r.bind(xe, et, x.P); err != nil {
				return nil, typ{}, err
			}
			if err := checkComparable(xt, et, false); err != nil {
				return nil, typ{}, errAt(le.Position(), "IN: %v", err)
			}
			out.List = append(out.List, ex)
		}
		if err := r.needBound(xe, x.P); err != nil {
			return nil, typ{}, err
		}
		return out, plain(storage.ValBool), nil

	case *Between:
		xe, xt, err := r.resolveExpr(sc, x.X)
		if err != nil {
			return nil, typ{}, err
		}
		lo, lt, err := r.resolveExpr(sc, x.Lo)
		if err != nil {
			return nil, typ{}, err
		}
		hi, ht, err := r.resolveExpr(sc, x.Hi)
		if err != nil {
			return nil, typ{}, err
		}
		for _, pair := range []struct {
			e storage.PlanExpr
			t typ
		}{{xe, xt}, {lo, lt}, {hi, ht}} {
			for _, other := range []typ{xt, lt, ht} {
				if err := r.bind(pair.e, other, x.P); err != nil {
					return nil, typ{}, err
				}
			}
		}
		for _, pe := range []storage.PlanExpr{xe, lo, hi} {
			if err := r.needBound(pe, x.P); err != nil {
				return nil, typ{}, err
			}
		}
		if err := checkComparable(xt, lt, true); err != nil {
			return nil, typ{}, errAt(x.P, "BETWEEN: %v", err)
		}
		if err := checkComparable(xt, ht, true); err != nil {
			return nil, typ{}, errAt(x.P, "BETWEEN: %v", err)
		}
		return &storage.PBetween{X: xe, Not: x.Not, Lo: lo, Hi: hi}, plain(storage.ValBool), nil

	case *Like:
		xe, xt, err := r.resolveExpr(sc, x.X)
		if err != nil {
			return nil, typ{}, err
		}
		pe, pt, err := r.resolveExpr(sc, x.Pattern)
		if err != nil {
			return nil, typ{}, err
		}
		str := plain(storage.ValString)
		if err := r.bind(xe, str, x.P); err != nil {
			return nil, typ{}, err
		}
		if err := r.bind(pe, str, x.P); err != nil {
			return nil, typ{}, err
		}
		for _, t := range []typ{xt, pt} {
			if t.Kind != storage.ValString && t.Kind != storage.ValNull {
				return nil, typ{}, errAt(x.P, "LIKE faqat satrlar uchun; %s topildi", t)
			}
		}
		return &storage.PLike{X: xe, Not: x.Not, Pattern: pe}, plain(storage.ValBool), nil

	case *Case:
		return r.resolveCase(sc, x)

	case *Exists:
		sub, err := r.resolveQuery(x.Sub, sc.outer(), false)
		if err != nil {
			return nil, typ{}, err
		}
		return &storage.PExists{Sub: sub}, plain(storage.ValBool), nil

	case *Subquery:
		sub, err := r.resolveQuery(x.Sub, sc.outer(), false)
		if err != nil {
			return nil, typ{}, err
		}
		if len(sub.Columns) != 1 {
			return nil, typ{}, errAt(x.P, "skalyar ichki so'rov bitta ustun qaytarishi kerak, %d ustun topildi", len(sub.Columns))
		}
		t := typ{ColType: sub.Columns[0].Type}
		return &storage.PScalar{Sub: sub, T: t.ColType}, t, nil

	case *Call:
		return r.resolveCall(sc, x)

	case *Cast:
		return r.resolveCast(sc, x)
	}
	return nil, typ{}, errAt(e.Position(), "qo'llab-quvvatlanmaydigan ifoda")
}

func (r *resolver) resolveLiteral(x *Literal) (storage.PlanExpr, typ, error) {
	switch x.Kind {
	case LitInt:
		if _, err := strconv.ParseInt(x.Text, 10, 64); err != nil {
			return nil, typ{}, errAt(x.P, "butun son juda katta: %s", x.Text)
		}
		t := plain(storage.ValInt)
		return &storage.PLiteral{T: t.ColType, Text: x.Text}, t, nil
	case LitDecimal:
		dot := strings.IndexByte(x.Text, '.')
		t := decimalType(len(x.Text)-1, len(x.Text)-dot-1) // nuqtasiz raqamlar soni, kasr xonalari
		return &storage.PLiteral{T: t.ColType, Text: x.Text}, t, nil
	case LitString:
		t := plain(storage.ValString)
		return &storage.PLiteral{T: t.ColType, Text: x.Text}, t, nil
	case LitBool:
		t := plain(storage.ValBool)
		return &storage.PLiteral{T: t.ColType, Text: x.Text}, t, nil
	}
	t := plain(storage.ValNull)
	return &storage.PLiteral{T: t.ColType, Text: "NULL"}, t, nil
}

func (r *resolver) resolveBinary(sc *scope, x *Binary) (storage.PlanExpr, typ, error) {
	l, lt, err := r.resolveExpr(sc, x.L)
	if err != nil {
		return nil, typ{}, err
	}
	rr, rt, err := r.resolveExpr(sc, x.R)
	if err != nil {
		return nil, typ{}, err
	}

	switch x.Op {
	case "OR", "AND":
		if err := r.requireBool(l, x.L.Position(), x.Op+" operandi"); err != nil {
			return nil, typ{}, err
		}
		if err := r.requireBool(rr, x.R.Position(), x.Op+" operandi"); err != nil {
			return nil, typ{}, err
		}
		return &storage.PBinary{Op: x.Op, L: l, R: rr, T: boolT}, plain(storage.ValBool), nil

	case "=", "<>", "<", "<=", ">", ">=":
		if err := r.bind(l, rt, x.P); err != nil {
			return nil, typ{}, err
		}
		if err := r.bind(rr, lt, x.P); err != nil {
			return nil, typ{}, err
		}
		if err := r.needBound(l, x.P); err != nil {
			return nil, typ{}, err
		}
		if err := r.needBound(rr, x.P); err != nil {
			return nil, typ{}, err
		}
		if err := checkComparable(lt, rt, x.Op != "=" && x.Op != "<>"); err != nil {
			return nil, typ{}, errAt(x.P, "%q: %v", x.Op, err)
		}
		return &storage.PBinary{Op: x.Op, L: l, R: rr, T: boolT}, plain(storage.ValBool), nil
	}

	// Arifmetika.
	if err := r.bind(l, rt, x.P); err != nil {
		return nil, typ{}, err
	}
	if err := r.bind(rr, lt, x.P); err != nil {
		return nil, typ{}, err
	}
	if err := r.needBound(l, x.P); err != nil {
		return nil, typ{}, err
	}
	if err := r.needBound(rr, x.P); err != nil {
		return nil, typ{}, err
	}
	t, err := arithType(x.Op, lt, rt)
	if err != nil {
		return nil, typ{}, errAt(x.P, "%v", err)
	}
	if x.Op == "*" && len(r.widened) > 0 && t.Kind == storage.ValDecimal {
		// Köpaytma şkalasi 38 bilan çeklanadi: undan ortiği jim yaxlitlanar edi.
		_, ls := decParams(lt)
		_, rs := decParams(rt)
		if ls+rs > t.Scale {
			n := r.widened[0]
			return nil, typ{}, errAt(x.P, "&%s qiymati bilan köpaytma şkalasi %d - ruxsat etilgan %d dan ortiq; aniqlikni özingiz belgilang, masalan CAST(&%s AS decimal(18,6))",
				n, ls+rs, maxDecimalPrecision, n)
		}
	}
	return &storage.PBinary{Op: x.Op, L: l, R: rr, T: t.ColType}, t, nil
}

func (r *resolver) resolveCase(sc *scope, x *Case) (storage.PlanExpr, typ, error) {
	out := &storage.PCase{}
	var operand typ
	if x.Operand != nil {
		oe, ot, err := r.resolveExpr(sc, x.Operand)
		if err != nil {
			return nil, typ{}, err
		}
		if err := r.needBound(oe, x.P); err != nil {
			return nil, typ{}, err
		}
		out.Operand, operand = oe, ot
	}
	result := plain(storage.ValNull)
	var thens []storage.PlanExpr
	fold := func(e storage.PlanExpr, t typ, pos Pos) error {
		c, ok := commonType(result, t)
		if !ok {
			return errAt(pos, "CASE natijalari turlari mos emas (%s va %s)", result, t)
		}
		result = c
		thens = append(thens, e)
		return nil
	}
	for _, w := range x.Whens {
		ce, ct, err := r.resolveExpr(sc, w.Cond)
		if err != nil {
			return nil, typ{}, err
		}
		if x.Operand != nil {
			if err := r.bind(ce, operand, w.Cond.Position()); err != nil {
				return nil, typ{}, err
			}
			if err := checkComparable(operand, ct, false); err != nil {
				return nil, typ{}, errAt(w.Cond.Position(), "CASE WHEN: %v", err)
			}
		} else if err := r.requireBool(ce, w.Cond.Position(), "CASE WHEN sharti"); err != nil {
			return nil, typ{}, err
		}
		te, tt, err := r.resolveExpr(sc, w.Then)
		if err != nil {
			return nil, typ{}, err
		}
		if err := fold(te, tt, w.Then.Position()); err != nil {
			return nil, typ{}, err
		}
		out.Whens = append(out.Whens, storage.PlanWhen{Cond: ce, Then: te})
	}
	if x.Else != nil {
		ee, et, err := r.resolveExpr(sc, x.Else)
		if err != nil {
			return nil, typ{}, err
		}
		if err := fold(ee, et, x.Else.Position()); err != nil {
			return nil, typ{}, err
		}
		out.Else = ee
	}
	for _, te := range thens {
		if err := r.bind(te, result, x.P); err != nil {
			return nil, typ{}, err
		}
		if err := r.needBound(te, x.P); err != nil {
			return nil, typ{}, err
		}
	}
	out.T = result.ColType
	return out, result, nil
}

// ---------------------------------------------------------------------------
// Funksiyalar
// ---------------------------------------------------------------------------

func (r *resolver) resolveCall(sc *scope, c *Call) (storage.PlanExpr, typ, error) {
	name := strings.ToUpper(c.Name)
	kind, ok := funcs[name]
	if !ok {
		return nil, typ{}, errAt(c.P, "noma'lum funksiya %q (ruxsat etilgan: %s)", c.Name, funcList)
	}
	if c.Over != nil {
		return r.resolveWindow(sc, c, name, kind)
	}
	if kind == fnWindow {
		return nil, typ{}, errAt(c.P, "%s faqat OVER (...) bilan ishlatiladi, masalan %s() OVER (ORDER BY ...)", name, name)
	}
	if kind == fnAgg {
		for _, a := range c.Args {
			if containsWindow(a) {
				return nil, typ{}, errAt(c.P, "%s ichida oyna funksiyasi (OVER) ishlatib bo'lmaydi", name)
			}
		}
	}
	if c.Star && name != "COUNT" {
		return nil, typ{}, errAt(c.P, "%s(*) yozib bo'lmaydi — faqat COUNT(*)", name)
	}
	if c.Distinct && kind != fnAgg {
		return nil, typ{}, errAt(c.P, "DISTINCT faqat agregat funksiyada (%s da emas)", name)
	}

	var args []storage.PlanExpr
	var types []typ
	for _, a := range c.Args {
		ae, at, err := r.resolveExpr(sc, a)
		if err != nil {
			return nil, typ{}, err
		}
		args = append(args, ae)
		types = append(types, at)
	}
	count := func(min, max int) error {
		if len(args) < min || len(args) > max {
			if min == max {
				return errAt(c.P, "%s %d ta argument oladi, %d berilgan", name, min, len(args))
			}
			return errAt(c.P, "%s %d..%d ta argument oladi, %d berilgan", name, min, max, len(args))
		}
		return nil
	}
	want := func(i int, ok func(typ) bool, bindTo storage.ValueKind, descr string) error {
		if err := r.bind(args[i], plain(bindTo), c.P); err != nil {
			return err
		}
		if err := r.needBound(args[i], c.P); err != nil {
			return err
		}
		t := args[i].Type()
		if pt, isParam := args[i].(*storage.PParam); isParam {
			t = pt.T
		}
		if !ok(typ{ColType: t, refKind: types[i].refKind, refName: types[i].refName}) && types[i].Kind != storage.ValNull {
			return errAt(c.P, "%s %d-argumenti %s bo'lishi kerak; %s topildi", name, i+1, descr, types[i])
		}
		if _, isParam := args[i].(*storage.PParam); isParam && types[i].Kind == storage.ValNull {
			types[i] = typ{ColType: t} // turi şu yerda bog'landi - natija turi şundan hisoblanadi
		}
		return nil
	}
	numeric := func(t typ) bool { return isNumeric(t.Kind) }
	str := func(t typ) bool { return t.Kind == storage.ValString }
	integer := func(t typ) bool { return t.Kind == storage.ValInt }
	stamp := func(t typ) bool { return t.Kind == storage.ValTimestamp }

	var res typ
	switch name {
	case "COUNT":
		if c.Star {
			if len(args) != 0 {
				return nil, typ{}, errAt(c.P, "COUNT(*) argumentsiz")
			}
		} else if err := count(1, 1); err != nil {
			return nil, typ{}, err
		} else if err := r.needBound(args[0], c.P); err != nil {
			return nil, typ{}, err
		}
		res = plain(storage.ValInt)
	case "SUM":
		if err := count(1, 1); err != nil {
			return nil, typ{}, err
		}
		if err := want(0, numeric, storage.ValDecimal, "son"); err != nil {
			return nil, typ{}, err
		}
		if types[0].Kind == storage.ValInt {
			res = plain(storage.ValInt)
		} else {
			p, s := decParams(types[0])
			res = decimalType(p+10, s)
		}
	case "AVG":
		if err := count(1, 1); err != nil {
			return nil, typ{}, err
		}
		if err := want(0, numeric, storage.ValDecimal, "son"); err != nil {
			return nil, typ{}, err
		}
		_, s := decParams(types[0])
		res = decimalType(maxDecimalPrecision, maxInt(divScaleMin, s))
	case "MIN", "MAX":
		if err := count(1, 1); err != nil {
			return nil, typ{}, err
		}
		if err := r.needBound(args[0], c.P); err != nil {
			return nil, typ{}, err
		}
		if !orderable(types[0].Kind) {
			return nil, typ{}, errAt(c.P, "%s %s turida ishlamaydi (son, satr yoki vaqt kerak)", name, types[0])
		}
		res = types[0]
	case "COALESCE":
		if err := count(2, 1<<10); err != nil {
			return nil, typ{}, err
		}
		res = plain(storage.ValNull)
		for i, t := range types {
			if _, isParam := args[i].(*storage.PParam); isParam && t.Kind == storage.ValNull {
				continue
			}
			cm, ok := commonType(res, t)
			if !ok {
				return nil, typ{}, errAt(c.P, "COALESCE argumentlari turlari mos emas (%s va %s)", res, t)
			}
			res = cm
		}
		for i := range args {
			if err := r.bind(args[i], res, c.P); err != nil {
				return nil, typ{}, err
			}
			if err := r.needBound(args[i], c.P); err != nil {
				return nil, typ{}, err
			}
		}
	case "ROUND":
		if err := count(1, 2); err != nil {
			return nil, typ{}, err
		}
		if err := want(0, numeric, storage.ValDecimal, "son"); err != nil {
			return nil, typ{}, err
		}
		digits := 0
		if len(args) == 2 {
			lit, ok := args[1].(*storage.PLiteral)
			if !ok || lit.T.Kind != storage.ValInt {
				return nil, typ{}, errAt(c.P, "ROUND'ning 2-argumenti butun son literal bo'lishi kerak (0, 1, 2, …)")
			}
			digits, _ = strconv.Atoi(lit.Text)
		}
		if types[0].Kind == storage.ValInt {
			res = plain(storage.ValInt)
		} else {
			p, s := decParams(types[0])
			if digits > s {
				digits = s
			}
			res = decimalType(p-s+digits+1, digits)
		}
	case "ABS":
		if err := count(1, 1); err != nil {
			return nil, typ{}, err
		}
		if err := want(0, numeric, storage.ValDecimal, "son"); err != nil {
			return nil, typ{}, err
		}
		res = types[0]
	case "LOWER", "UPPER", "TRIM":
		if err := count(1, 1); err != nil {
			return nil, typ{}, err
		}
		if err := want(0, str, storage.ValString, "satr"); err != nil {
			return nil, typ{}, err
		}
		res = plain(storage.ValString)
	case "LENGTH":
		if err := count(1, 1); err != nil {
			return nil, typ{}, err
		}
		if err := want(0, str, storage.ValString, "satr"); err != nil {
			return nil, typ{}, err
		}
		res = plain(storage.ValInt)
	case "SUBSTRING":
		if err := count(2, 3); err != nil {
			return nil, typ{}, err
		}
		if err := want(0, str, storage.ValString, "satr"); err != nil {
			return nil, typ{}, err
		}
		for i := 1; i < len(args); i++ {
			if err := want(i, integer, storage.ValInt, "butun son"); err != nil {
				return nil, typ{}, err
			}
		}
		res = plain(storage.ValString)
	case "YEAR", "MONTH", "DAY":
		if err := count(1, 1); err != nil {
			return nil, typ{}, err
		}
		if err := want(0, stamp, storage.ValTimestamp, "vaqt"); err != nil {
			return nil, typ{}, err
		}
		res = plain(storage.ValInt)
	case "BEGINOFPERIOD", "ENDOFPERIOD":
		if err := count(2, 2); err != nil {
			return nil, typ{}, err
		}
		if err := want(0, stamp, storage.ValTimestamp, "vaqt"); err != nil {
			return nil, typ{}, err
		}
		if err := unitArg(c, name, args, 1, storage.PeriodUnits); err != nil {
			return nil, typ{}, err
		}
		res = plain(storage.ValTimestamp)
	case "DATEADD":
		if err := count(3, 3); err != nil {
			return nil, typ{}, err
		}
		if err := want(0, stamp, storage.ValTimestamp, "vaqt"); err != nil {
			return nil, typ{}, err
		}
		if err := unitArg(c, name, args, 1, storage.AddUnits); err != nil {
			return nil, typ{}, err
		}
		if err := want(2, integer, storage.ValInt, "butun son"); err != nil {
			return nil, typ{}, err
		}
		res = plain(storage.ValTimestamp)
	case "DATEDIFF":
		if err := count(3, 3); err != nil {
			return nil, typ{}, err
		}
		for i := 0; i < 2; i++ {
			if err := want(i, stamp, storage.ValTimestamp, "vaqt"); err != nil {
				return nil, typ{}, err
			}
		}
		if err := unitArg(c, name, args, 2, storage.DiffUnits); err != nil {
			return nil, typ{}, err
		}
		res = plain(storage.ValInt)
	case "REPLACE":
		if err := count(3, 3); err != nil {
			return nil, typ{}, err
		}
		for i := 0; i < 3; i++ {
			if err := want(i, str, storage.ValString, "satr"); err != nil {
				return nil, typ{}, err
			}
		}
		res = plain(storage.ValString)
	case "STRPOS":
		if err := count(2, 2); err != nil {
			return nil, typ{}, err
		}
		for i := 0; i < 2; i++ {
			if err := want(i, str, storage.ValString, "satr"); err != nil {
				return nil, typ{}, err
			}
		}
		res = plain(storage.ValInt)
	}

	return &storage.PCall{Func: name, Args: args, Star: c.Star, Distinct: c.Distinct, Agg: kind == fnAgg, T: res.ColType}, res, nil
}

// ---------------------------------------------------------------------------
// Parametr turlari, mantiqiy ifodalar, guruhlash qoidalari
// ---------------------------------------------------------------------------

// bind — e parametr bo'lsa va turi hali noma'lum bo'lsa, uni `to` turiga bog'laydi; ma'lum bo'lsa mosligini tekshiradi.
func (r *resolver) bind(e storage.PlanExpr, to typ, pos Pos) error {
	p, ok := e.(*storage.PParam)
	if !ok || to.Kind == storage.ValNull {
		return nil
	}
	info := r.params[p.Name]
	if ref := refTargetOf(to); ref != "" {
		if info.ref == "" {
			info.ref = ref
		} else if info.ref != ref {
			info.refConflict = true
		}
	}
	if !info.known {
		if to.Kind == storage.ValDecimal && to.Precision == 0 {
			to.ColType = decimalType(maxDecimalPrecision, 0).ColType // `SUM(&P)`: qöşni ustun yöq; şkalani qiymat beradi (widerParamTypes)
		}
		info.known, info.t = true, to.ColType
		for _, n := range info.nodes {
			n.T = to.ColType
		}
		p.T = to.ColType
		return nil
	}
	if err := checkComparable(typ{ColType: info.t}, to, false); err != nil {
		return errAt(pos, "&%s parametri turi ziddiyatli: %v", p.Name, err)
	}
	return nil
}

func (r *resolver) needBound(e storage.PlanExpr, pos Pos) error {
	if p, ok := e.(*storage.PParam); ok && !r.params[p.Name].known {
		return errAt(pos, "&%s parametri turi aniqlanmadi — uni turi ma'lum ustun/ifoda bilan solishtiring", p.Name)
	}
	return nil
}

// requireBool — ifoda mantiqiy bo'lishi shart (parametr bo'lsa bool'ga bog'lanadi).
func (r *resolver) requireBool(e storage.PlanExpr, pos Pos, what string) error {
	if err := r.bind(e, plain(storage.ValBool), pos); err != nil {
		return err
	}
	if t := e.Type(); t.Kind != storage.ValBool && t.Kind != storage.ValNull {
		return errAt(pos, "%s mantiqiy ifoda bo'lishi kerak; %s topildi", what, t)
	}
	return nil
}

var aggNames = map[string]bool{"SUM": true, "COUNT": true, "MIN": true, "MAX": true, "AVG": true}

// resolveWindow — `f(...) OVER (PARTITION BY ... ORDER BY ...)` (0.30). Yopiq ro'yxat: agregatlar (SUM, COUNT,
// MIN, MAX, AVG) va ROW_NUMBER, RANK, DENSE_RANK, LAG, LEAD. Oddiy funksiya OVER bilan, DISTINCT, ichma-ich oyna
// rad etiladi. Tartiblovchi funksiyalarga ORDER BY majburiy: usiz natija backend'ga bog'liq bo'lib qolardi.
func (r *resolver) resolveWindow(sc *scope, c *Call, name string, kind funcKind) (storage.PlanExpr, typ, error) {
	if kind == fnScalar {
		return nil, typ{}, errAt(c.P, "%s OVER bilan ishlamaydi (oyna funksiyalari: SUM, COUNT, MIN, MAX, AVG, ROW_NUMBER, RANK, DENSE_RANK, LAG, LEAD)", name)
	}
	if c.Distinct {
		return nil, typ{}, errAt(c.P, "oyna funksiyasida DISTINCT ishlatilmaydi")
	}
	nested := func(e Expr) error {
		if containsWindow(e) {
			return errAt(c.P, "oyna funksiyasi ichida oyna funksiyasi ishlatib bo'lmaydi (natijani ichki so'rovda hisoblang)")
		}
		return nil
	}
	for _, a := range c.Args {
		if err := nested(a); err != nil {
			return nil, typ{}, err
		}
	}
	for _, p := range c.Over.Partition {
		if err := nested(p); err != nil {
			return nil, typ{}, err
		}
	}
	for _, o := range c.Over.OrderBy {
		if err := nested(o.Expr); err != nil {
			return nil, typ{}, err
		}
	}

	var pc *storage.PCall
	var res typ
	switch kind {
	case fnAgg:
		inner := *c
		inner.Over = nil
		pe, t, err := r.resolveCall(sc, &inner)
		if err != nil {
			return nil, typ{}, err
		}
		pc = pe.(*storage.PCall)
		pc.Agg = false
		res = t
	default:
		if len(c.Over.OrderBy) == 0 {
			return nil, typ{}, errAt(c.P, "%s uchun OVER ichida ORDER BY majburiy", name)
		}
		switch name {
		case "ROW_NUMBER", "RANK", "DENSE_RANK":
			if c.Star || len(c.Args) != 0 {
				return nil, typ{}, errAt(c.P, "%s argumentsiz yoziladi: %s() OVER (...)", name, name)
			}
			res = plain(storage.ValInt)
			pc = &storage.PCall{Func: name, T: res.ColType}
		case "LAG", "LEAD":
			if c.Star || len(c.Args) < 1 || len(c.Args) > 3 {
				return nil, typ{}, errAt(c.P, "%s(ifoda[, siljish[, standart]]) — 1..3 argument", name)
			}
			var args []storage.PlanExpr
			var types []typ
			for _, a := range c.Args {
				ae, at, err := r.resolveExpr(sc, a)
				if err != nil {
					return nil, typ{}, err
				}
				args = append(args, ae)
				types = append(types, at)
			}
			if err := r.needBound(args[0], c.P); err != nil {
				return nil, typ{}, err
			}
			res = types[0]
			if len(args) >= 2 {
				lit, ok := args[1].(*storage.PLiteral)
				if !ok || lit.T.Kind != storage.ValInt {
					return nil, typ{}, errAt(c.P, "%s'ning 2-argumenti (siljish) butun son literal bo'lishi kerak (1, 2, …)", name)
				}
			}
			if len(args) == 3 {
				if _, isParam := args[2].(*storage.PParam); !isParam || types[2].Kind != storage.ValNull {
					cm, ok := commonType(res, types[2])
					if !ok {
						return nil, typ{}, errAt(c.P, "%s: standart qiymat turi (%s) ifoda turiga (%s) mos emas", name, types[2], res)
					}
					res = cm
				}
				if err := r.bind(args[2], res, c.P); err != nil {
					return nil, typ{}, err
				}
				if err := r.needBound(args[2], c.P); err != nil {
					return nil, typ{}, err
				}
			}
			pc = &storage.PCall{Func: name, Args: args, T: res.ColType}
		}
	}

	w := &storage.PWindow{}
	for _, p := range c.Over.Partition {
		pe, _, err := r.resolveExpr(sc, p)
		if err != nil {
			return nil, typ{}, err
		}
		if err := r.needBound(pe, p.Position()); err != nil {
			return nil, typ{}, err
		}
		w.Partition = append(w.Partition, pe)
	}
	for _, o := range c.Over.OrderBy {
		oe, _, err := r.resolveExpr(sc, o.Expr)
		if err != nil {
			return nil, typ{}, err
		}
		if err := r.needBound(oe, o.Expr.Position()); err != nil {
			return nil, typ{}, err
		}
		w.Order = append(w.Order, storage.PlanOrder{Expr: oe, Desc: o.Desc})
	}
	pc.Over = w
	return pc, res, nil
}

// resolveCast — `CAST(x AS decimal(p,s))` (1C `ВЫРАЗИТЬ`, 2026-09-24): FAQAT son
// ustida va FAQAT decimal nishon turi. Matn/sana/butun songa o'tkazish ATAYLAB
// yo'q: matnга o'girish formati backend'lar orasida farq qilishi mumkin, matndan
// songa esa — bazada "yomon ma'lumot" xatosini keltirib chiqaradi.
func (r *resolver) resolveCast(sc *scope, x *Cast) (storage.PlanExpr, typ, error) {
	if x.Type != "decimal" {
		return nil, typ{}, errAt(x.Position(), "CAST: nishon tur faqat decimal(p,s) bo'lishi mumkin (berilgani: %s)", x.Type)
	}
	if !x.HasPrec {
		return nil, typ{}, errAt(x.Position(), "CAST: tur aniqligi kerak — decimal(p,s)")
	}
	if err := checkPrec(x.Position(), "CAST", x.P, x.S); err != nil {
		return nil, typ{}, err
	}
	out := typ{ColType: storage.ColType{Kind: storage.ValDecimal, Precision: x.P, Scale: x.S}}
	op, t, err := r.resolveExpr(sc, x.X)
	if err != nil {
		return nil, typ{}, err
	}
	// `CAST(&P AS decimal(p,s))` — parametr turi shu yerdan ma'lum bo'ladi
	// (aks holda "turi aniqlanmadi" xatosi chiqardi).
	if err := r.bind(op, out, x.Position()); err != nil {
		return nil, typ{}, err
	}
	if t = typExprType(op, t); t.Kind != storage.ValInt && t.Kind != storage.ValDecimal && t.Kind != storage.ValNull {
		return nil, typ{}, errAt(x.Position(), "CAST: faqat son ustida ishlaydi (turi: %s)", t.ColType)
	}
	return &storage.PCast{X: op, T: out.ColType}, out, nil
}

// checkPrec - sörov matnidagi decimal(p,s) çegaralari.
func checkPrec(pos Pos, what string, p, s int) error {
	if p < 1 || p > maxDecimalPrecision {
		return errAt(pos, "%s: decimal aniqligi 1..%d oralig'ida bo'lishi kerak (berilgani: %d)", what, maxDecimalPrecision, p)
	}
	if s < 0 || s > p {
		return errAt(pos, "%s: decimal shkalasi 0..%d oralig'ida bo'lishi kerak (berilgani: %d)", what, p, s)
	}
	return nil
}

// typExprType — bog'langandan keyingi haqiqiy tur (parametr endi turlangan bo'lishi mumkin).
func typExprType(e storage.PlanExpr, fallback typ) typ {
	if p, ok := e.(*storage.PParam); ok && p.T.Kind != storage.ValNull {
		return typ{ColType: p.T}
	}
	return fallback
}

// isConst - ifoda yalang'oç literal (yoki işorali literal). GROUP BY/ORDER BY'da backend'lar uni turliça tuşunadi: butun son -
// ustun tartib raqami, boşqasi PostgreSQL'da xato, SQLite'da özgarmas (TRUE esa "1" bölib birinçi ustunga aylanadi).
func isConst(e Expr) bool {
	switch x := e.(type) {
	case *Literal:
		return true
	case *Unary:
		return x.Op != "NOT" && isConst(x.X)
	}
	return false
}

// containsAgg — AST'da agregat chaqiruvi bormi (ichki so'rovga kirilmaydi: u o'z doirasiga ega).
// Oyna funksiyasidagi agregat (`SUM(x) OVER (...)`) guruhlovchi agregat EMAS; uning argumentlaridagi agregat
// (`SUM(SUM(x)) OVER ()`) esa — guruhlovchi.
func containsAgg(e Expr) bool {
	return anyCall(e, func(c *Call) bool { return c.Over == nil && aggNames[strings.ToUpper(c.Name)] })
}

// containsWindow — AST'da oyna funksiyasi (`... OVER (...)`) bormi (ichki so'rovga kirilmaydi).
func containsWindow(e Expr) bool {
	return anyCall(e, func(c *Call) bool { return c.Over != nil })
}

// anyCall — ifodadagi biror chaqiruv pred'ni qanoatlantiradimi (ichki so'rovga kirilmaydi: u o'z doirasiga ega).
func anyCall(e Expr, pred func(*Call) bool) bool {
	rec := func(e Expr) bool { return e != nil && anyCall(e, pred) }
	switch x := e.(type) {
	case *Call:
		if pred(x) {
			return true
		}
		for _, a := range x.Args {
			if rec(a) {
				return true
			}
		}
		if x.Over != nil {
			for _, p := range x.Over.Partition {
				if rec(p) {
					return true
				}
			}
			for _, o := range x.Over.OrderBy {
				if rec(o.Expr) {
					return true
				}
			}
		}
	case *Cast:
		return rec(x.X)
	case *Unary:
		return rec(x.X)
	case *Binary:
		return rec(x.L) || rec(x.R)
	case *IsNull:
		return rec(x.X)
	case *In:
		if rec(x.X) {
			return true
		}
		for _, a := range x.List {
			if rec(a) {
				return true
			}
		}
	case *Between:
		return rec(x.X) || rec(x.Lo) || rec(x.Hi)
	case *Like:
		return rec(x.X) || rec(x.Pattern)
	case *Case:
		if rec(x.Operand) {
			return true
		}
		for _, w := range x.Whens {
			if rec(w.Cond) || rec(w.Then) {
				return true
			}
		}
		return rec(x.Else)
	}
	return false
}

// checkGrouped — guruhlangan so'rovda (GROUP BY yoki agregat bor) har ustun GROUP BY'dagi ifoda yoki agregat ichida bo'lishi shart.
// Tashqi so'rov taxalluslari (bog'langan ichki so'rov) va parametrlar/literallar cheklanmaydi.
func checkGrouped(e storage.PlanExpr, own map[string]bool, keys map[string]bool, inAgg bool) error {
	if !inAgg && keys[storage.DumpExpr(e)] {
		return nil
	}
	switch x := e.(type) {
	case *storage.PColumn:
		if !inAgg && own[x.Alias] {
			return fmt.Errorf("%s.%s ustuni GROUP BY'da ham, agregat funksiya ichida ham emas", x.Alias, x.Column)
		}
	case *storage.PCall:
		if x.Agg && inAgg {
			return fmt.Errorf("agregat funksiya ichida agregat (%s) ishlatib bo'lmaydi", x.Func)
		}
		for _, a := range x.Args {
			if err := checkGrouped(a, own, keys, inAgg || x.Agg); err != nil {
				return err
			}
		}
		if w := x.Over; w != nil {
			// Oyna guruhlashdan KEYIN hisoblanadi: bo'lak va tartib ifodalari ham guruh kaliti yoki agregat bo'lishi kerak.
			for _, p := range w.Partition {
				if err := checkGrouped(p, own, keys, inAgg); err != nil {
					return err
				}
			}
			for _, o := range w.Order {
				if err := checkGrouped(o.Expr, own, keys, inAgg); err != nil {
					return err
				}
			}
		}
	case *storage.PUnary:
		return checkGrouped(x.X, own, keys, inAgg)
	case *storage.PBinary:
		if err := checkGrouped(x.L, own, keys, inAgg); err != nil {
			return err
		}
		return checkGrouped(x.R, own, keys, inAgg)
	case *storage.PIsNull:
		return checkGrouped(x.X, own, keys, inAgg)
	case *storage.PIn:
		if err := checkGrouped(x.X, own, keys, inAgg); err != nil {
			return err
		}
		for _, a := range x.List {
			if err := checkGrouped(a, own, keys, inAgg); err != nil {
				return err
			}
		}
	case *storage.PBetween:
		for _, a := range []storage.PlanExpr{x.X, x.Lo, x.Hi} {
			if err := checkGrouped(a, own, keys, inAgg); err != nil {
				return err
			}
		}
	case *storage.PLike:
		if err := checkGrouped(x.X, own, keys, inAgg); err != nil {
			return err
		}
		return checkGrouped(x.Pattern, own, keys, inAgg)
	case *storage.PCase:
		if x.Operand != nil {
			if err := checkGrouped(x.Operand, own, keys, inAgg); err != nil {
				return err
			}
		}
		for _, w := range x.Whens {
			if err := checkGrouped(w.Cond, own, keys, inAgg); err != nil {
				return err
			}
			if err := checkGrouped(w.Then, own, keys, inAgg); err != nil {
				return err
			}
		}
		if x.Else != nil {
			return checkGrouped(x.Else, own, keys, inAgg)
		}
	}
	return nil
}

// refTargetOf — havola turini metadata ko'rinishiga ("Catalog.Items") aylantiradi (2026-12-01).
func refTargetOf(t typ) string {
	kinds := map[string]string{"catalog": "Catalog", "document": "Document", "chart": "ChartOfAccounts"}
	if k, ok := kinds[t.refKind]; ok {
		return k + "." + t.refName
	}
	return ""
}

// unitArg — sana funksiyasining birlik argumenti: faqat matn literal ('month' ...), ruxsat etilganlardan.
func unitArg(c *Call, name string, args []storage.PlanExpr, i int, allowed []string) error {
	lit, ok := args[i].(*storage.PLiteral)
	if !ok || lit.T.Kind != storage.ValString {
		return errAt(c.P, "%s %d-argumenti birlik matn literali bo'lishi kerak ('%s')", name, i+1, strings.Join(allowed, "', '"))
	}
	for _, u := range allowed {
		if strings.EqualFold(lit.Text, u) {
			lit.Text = u
			return nil
		}
	}
	return errAt(c.P, "%s: birlik %q noma'lum ('%s')", name, lit.Text, strings.Join(allowed, "', '"))
}
