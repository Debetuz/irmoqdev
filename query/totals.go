package query

import (
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/storage"
)

// TOTALS (1C "ИТОГИ", so'rov tili 5-bosqich): tekis natija ustida ierarxik jamlanma. SQL'ga tegmaydi — natija olingandan keyin Go'da hisoblanadi
// (aniq decimal, shopspring): SUM/AVG/MIN/MAX/COUNT natija ustunlari bo'yicha, har jamlash darajasi (OVERALL, ustun, ustun, …) uchun.
//
//	SELECT s.item, s.warehouse, SUM(s.qty) AS qty FROM … GROUP BY … TOTALS SUM(qty) AS total, COUNT(*) AS n BY OVERALL, item, warehouse
//
// Agregat argumenti va BY elementlari — SELECT ro'yxatidagi natija ustunlarining NOMLARI.

func (r *resolver) resolveTotals(t *Totals, pq *storage.PlanQuery) (*storage.PlanTotals, error) {
	colIndex := func(name string, pos Pos) (int, error) {
		for i, c := range pq.Columns {
			if strings.EqualFold(c.Name, name) {
				return i, nil
			}
		}
		names := make([]string, len(pq.Columns))
		for i, c := range pq.Columns {
			names[i] = c.Name
		}
		return 0, errAt(pos, "TOTALS: natija ustuni %q topilmadi (ustunlar: %s)", name, strings.Join(names, ", "))
	}
	out := &storage.PlanTotals{}

	seenAgg := map[string]bool{}
	for _, it := range t.Aggs {
		call, ok := it.Expr.(*Call)
		if !ok || !aggNames[strings.ToUpper(call.Name)] {
			return nil, errAt(it.P, "TOTALS: agregat funksiya kutilgan edi (SUM, COUNT, MIN, MAX, AVG)")
		}
		fn := strings.ToUpper(call.Name)
		a := storage.PlanTotalsAgg{Func: fn, Distinct: call.Distinct, Star: call.Star}
		switch {
		case call.Star:
			if fn != "COUNT" {
				return nil, errAt(call.P, "TOTALS: %s(*) yozib bo'lmaydi — faqat COUNT(*)", fn)
			}
			a.Type = storage.ColType{Kind: storage.ValInt}
			a.Name = it.Alias
		case len(call.Args) == 1:
			p, ok := call.Args[0].(*Path)
			if !ok || len(p.Parts) != 1 {
				return nil, errAt(call.P, "TOTALS: agregat argumenti natija ustuni nomi bo'lishi kerak")
			}
			idx, err := colIndex(p.Parts[0], p.P)
			if err != nil {
				return nil, err
			}
			a.Column = idx
			ct := typ{ColType: pq.Columns[idx].Type}
			switch fn {
			case "COUNT":
				a.Type = storage.ColType{Kind: storage.ValInt}
			case "SUM":
				if !isNumeric(ct.Kind) {
					return nil, errAt(call.P, "TOTALS: SUM son ustuni uchun; %q ustuni %s", pq.Columns[idx].Name, ct)
				}
				a.Type = sumType(ct).ColType
			case "AVG":
				if !isNumeric(ct.Kind) {
					return nil, errAt(call.P, "TOTALS: AVG son ustuni uchun; %q ustuni %s", pq.Columns[idx].Name, ct)
				}
				_, s := decParams(ct)
				a.Type = decimalType(maxDecimalPrecision, maxInt(divScaleMin, s)).ColType
			default: // MIN, MAX
				if !orderable(ct.Kind) {
					return nil, errAt(call.P, "TOTALS: %s %s turida ishlamaydi", fn, ct)
				}
				a.Type = ct.ColType
			}
			a.Name = it.Alias
			if a.Name == "" {
				a.Name = pq.Columns[idx].Name
			}
		default:
			return nil, errAt(call.P, "TOTALS: %s bitta argument oladi", fn)
		}
		if call.Distinct && fn != "COUNT" {
			return nil, errAt(call.P, "TOTALS: DISTINCT faqat COUNT uchun")
		}
		if a.Name == "" {
			return nil, errAt(it.P, "TOTALS: COUNT(*) uchun AS bilan nom bering")
		}
		key := strings.ToLower(a.Name)
		if seenAgg[key] {
			return nil, errAt(it.P, "TOTALS: jamlanma nomi %q takrorlandi — AS bilan boshqa nom bering", a.Name)
		}
		seenAgg[key] = true
		out.Aggs = append(out.Aggs, a)
	}

	seenBy := map[int]bool{}
	overall := false
	for _, b := range t.By {
		if b.Overall {
			if overall {
				return nil, errAt(t.P, "TOTALS: OVERALL takrorlandi")
			}
			overall = true
			out.By = append(out.By, storage.PlanTotalsBy{Overall: true})
			continue
		}
		p, ok := b.Expr.(*Path)
		if !ok || len(p.Parts) != 1 {
			return nil, errAt(b.Expr.Position(), "TOTALS: BY elementi natija ustuni nomi yoki OVERALL bo'lishi kerak")
		}
		idx, err := colIndex(p.Parts[0], p.P)
		if err != nil {
			return nil, err
		}
		if seenBy[idx] {
			return nil, errAt(p.P, "TOTALS: %q darajasi takrorlandi", pq.Columns[idx].Name)
		}
		seenBy[idx] = true
		by := storage.PlanTotalsBy{Column: idx, Name: pq.Columns[idx].Name}
		if b.Hierarchy {
			ref := pq.Columns[idx].Ref
			if !r.hierarchical(ref) {
				return nil, errAt(p.P, "TOTALS: HIERARCHY faqat hisoblar rejasiga yoki guruhli (hierarchical) ma'lumotnomaga havola ustunida; %q ustuni %s", pq.Columns[idx].Name, map[bool]string{true: ref, false: "havola emas"}[ref != ""])
			}
			kind, name, _ := strings.Cut(ref, ".")
			src, col := "Chart", "parent_id"
			if kind == "Catalog" {
				src, col = "Catalog", "parent"
			}
			lk, err := Prepare(fmt.Sprintf("SELECT x.id AS id, x.%s AS parent FROM %s.%q AS x", col, src, name), r.idx.reg)
			if err != nil {
				return nil, errAt(p.P, "TOTALS HIERARCHY: %v", err)
			}
			by.Hierarchy, by.Ref, by.Lookup = true, ref, lk
		}
		out.By = append(out.By, by)
	}
	return out, nil
}

// hierarchical — havola nishoni ota elementli obyektmi (hisoblar rejasi yoki `hierarchical: true` ma'lumotnoma).
func (r *resolver) hierarchical(ref string) bool {
	kind, name, ok := strings.Cut(ref, ".")
	if !ok {
		return false
	}
	switch kind {
	case "ChartOfAccounts":
		return r.idx.reg.ChartsOfAccounts[name] != nil
	case "Catalog":
		c := r.idx.reg.Catalogs[name]
		return c != nil && c.Hierarchical
	}
	return false
}

// TotalsNode — jamlanma daraxti tuguni. OVERALL tuguni — ildiz (Level "OVERALL"); guruh tuguni — Level = ustun nomi, Key = guruh qiymati (NULL — nil).
// Totals — agregat qiymatlari (PlanTotals.Aggs tartibida, reja turida: decimal — aniq matn). Children — keyingi daraja; eng oxirgi darajada — Rows
// (shu guruhning batafsil qatorlari, natija ustunlari tartibida).
type TotalsNode struct {
	Level    string        `json:"level"`
	Key      any           `json:"key"`
	Group    bool          `json:"group,omitempty"`   // HIERARCHY: ota element (hisob/ma'lumotnoma guruhi)
	First    int           `json:"first"`             // tugunning birinçi qatori natijada qaysi örinda (UI tartibi uçun)
	RowIdx   []int         `json:"row_idx,omitempty"` // Rows qatorlarining natijadagi örni
	Totals   []any         `json:"totals,omitempty"`
	Children []*TotalsNode `json:"children,omitempty"`
	Rows     [][]any       `json:"rows,omitempty"`
}

// TotalsResult — TOTALS bilan natija: ustunlar, jamlanma ustunlari, ildiz. OVERALL so'ralmagan bo'lsa ildiz konteyner (Level "", Totals yo'q).
type TotalsResult struct {
	Columns []storage.PlanColumn `json:"columns"`
	Totals  []storage.PlanColumn `json:"totals_columns"`
	// Source — har jamlanma qaysi natija ustunidan hisoblangan (COUNT(*) - -1): UI jamlanmani shu ustun tagida chizadi.
	Source []int `json:"totals_source"`
	// Levels - BY darajalari (natija ustunlari nomi), OVERALL'siz.
	Levels []string    `json:"totals_levels"`
	Root   *TotalsNode `json:"root"`
}

// BuildTotals — tekis natijadan jamlanma daraxtini quradi (guruhlar — birinchi uchrash tartibida; ORDER BY tartibi saqlanadi).
func BuildTotals(plan *storage.PlanQuery, res *storage.QueryResult) (*TotalsResult, error) {
	return BuildTotalsTree(plan, res, nil)
}

// Ancestors — HIERARCHY darajasi uchun: ustun indeksi -> element id -> ota id (yo'q bo'lsa kalit yo'q).
type Ancestors map[int]map[string]string

// BuildTotalsTree — BuildTotals, HIERARCHY darajalari bilan: har qator uchun ota elementlar zanjiri (eng yuqorisidan)
// alohida guruh tugunlari bo'ladi (Group: true). Daraja oxirgisi bo'lsa elementning o'zi tugun bo'lmaydi - qatorlari
// eng yaqin ota guruh ostida turadi (1C OSV: "2900 Товары" guruhi, uning ostida "2910" qatori).
func BuildTotalsTree(plan *storage.PlanQuery, res *storage.QueryResult, anc Ancestors) (*TotalsResult, error) {
	pt := plan.Totals
	if pt == nil {
		return nil, fmt.Errorf("query: so'rovda TOTALS yo'q")
	}
	out := &TotalsResult{Columns: plan.Columns, Levels: []string{}, Root: &TotalsNode{}}
	for _, a := range pt.Aggs {
		out.Totals = append(out.Totals, storage.PlanColumn{Name: a.Name, Type: a.Type})
		src := a.Column
		if a.Star {
			src = -1
		}
		out.Source = append(out.Source, src)
	}
	var levels []storage.PlanTotalsBy // OVERALL'siz darajalar
	overall := false
	for _, b := range pt.By {
		if b.Overall {
			overall = true
		} else {
			levels = append(levels, b)
			out.Levels = append(out.Levels, b.Name)
		}
	}
	if overall {
		out.Root.Level = "OVERALL"
	}

	// index: node -> bola kalit -> bola (birinchi uchrash tartibi children'da).
	index := map[*TotalsNode]map[string]*TotalsNode{}
	members := map[*TotalsNode][][]any{} // tugun uchun barcha batafsil qatorlar (agregat hisoblash uchun)
	for ri, row := range res.Rows {
		node := out.Root
		members[node] = append(members[node], row)
		step := func(lv storage.PlanTotalsBy, key any, group bool) {
			k := groupKey(key)
			if index[node] == nil {
				index[node] = map[string]*TotalsNode{}
			}
			child := index[node][k]
			if child == nil {
				child = &TotalsNode{Level: lv.Name, Key: key, Group: group, First: ri}
				index[node][k] = child
				node.Children = append(node.Children, child)
			}
			node = child
			members[node] = append(members[node], row)
		}
		for li, lv := range levels {
			key := row[lv.Column]
			if lv.Hierarchy && anc != nil {
				if id, ok := key.(string); ok {
					for _, a := range ancestorChain(anc[lv.Column], id) {
						step(lv, a, true)
					}
				}
				if li == len(levels)-1 {
					continue // oxirgi daraja: element o'zi tugun emas, qatori ota guruh ostida
				}
			}
			step(lv, key, false)
		}
		node.Rows = append(node.Rows, row)
		node.RowIdx = append(node.RowIdx, ri)
	}
	var fill func(n *TotalsNode) error
	fill = func(n *TotalsNode) error {
		if n != out.Root || overall {
			for _, a := range pt.Aggs {
				v, err := aggregate(a, members[n])
				if err != nil {
					return err
				}
				n.Totals = append(n.Totals, v)
			}
		}
		for _, c := range n.Children {
			if err := fill(c); err != nil {
				return err
			}
		}
		return nil
	}
	if err := fill(out.Root); err != nil {
		return nil, err
	}
	return out, nil
}

// ancestorChain — elementning ota zanjiri, eng yuqorisidan boshlab (o'zi kirmaydi); halqadan himoya - 64 daraja.
func ancestorChain(parents map[string]string, id string) []string {
	var chain []string
	seen := map[string]bool{id: true}
	for cur := id; len(chain) < 64; {
		p, ok := parents[cur]
		if !ok || p == "" || seen[p] {
			break
		}
		seen[p] = true
		chain = append(chain, p)
		cur = p
	}
	for i, j := 0, len(chain)-1; i < j; i, j = i+1, j-1 {
		chain[i], chain[j] = chain[j], chain[i]
	}
	return chain
}

func groupKey(v any) string {
	switch x := v.(type) {
	case nil:
		return "\x00NULL"
	case time.Time:
		return x.UTC().Format(time.RFC3339Nano)
	}
	return fmt.Sprintf("%T:%v", v, v)
}

// aggregate — bitta agregatni qatorlar to'plami bo'yicha aniq hisoblaydi (NULL'lar e'tiborga olinmaydi; bo'sh/NULL to'plam — NULL, COUNT — 0).
func aggregate(a storage.PlanTotalsAgg, rows [][]any) (any, error) {
	if a.Func == "COUNT" {
		if a.Star {
			return int64(len(rows)), nil
		}
		seen := map[string]bool{}
		n := int64(0)
		for _, r := range rows {
			v := r[a.Column]
			if v == nil {
				continue
			}
			if a.Distinct {
				k := groupKey(v)
				if seen[k] {
					continue
				}
				seen[k] = true
			}
			n++
		}
		return n, nil
	}
	var vals []any
	for _, r := range rows {
		if v := r[a.Column]; v != nil {
			vals = append(vals, v)
		}
	}
	if len(vals) == 0 {
		return nil, nil
	}
	switch a.Func {
	case "SUM", "AVG":
		if a.Type.Kind == storage.ValInt { // SUM(int)
			var sum int64
			for _, v := range vals {
				n, ok := v.(int64)
				if !ok {
					return nil, fmt.Errorf("query: TOTALS SUM: butun son kutilgan, %T", v)
				}
				next := sum + n
				if (n > 0 && next < sum) || (n < 0 && next > sum) {
					return nil, fmt.Errorf("query: TOTALS SUM: butun son to'lib ketdi")
				}
				sum = next
			}
			return sum, nil
		}
		sum := decimal.Zero
		for _, v := range vals {
			d, err := toDecimal(v)
			if err != nil {
				return nil, err
			}
			sum = sum.Add(d)
		}
		if a.Func == "SUM" {
			return sum.StringFixed(int32(a.Type.Scale)), nil
		}
		return sum.DivRound(decimal.NewFromInt(int64(len(vals))), int32(a.Type.Scale)).StringFixed(int32(a.Type.Scale)), nil
	case "MIN", "MAX":
		best := vals[0]
		for _, v := range vals[1:] {
			c, err := compareValues(v, best)
			if err != nil {
				return nil, err
			}
			if (a.Func == "MIN" && c < 0) || (a.Func == "MAX" && c > 0) {
				best = v
			}
		}
		return best, nil
	}
	return nil, fmt.Errorf("query: TOTALS: noma'lum agregat %s", a.Func)
}

func toDecimal(v any) (decimal.Decimal, error) {
	switch x := v.(type) {
	case string:
		return decimal.NewFromString(x)
	case int64:
		return decimal.NewFromInt(x), nil
	}
	return decimal.Zero, fmt.Errorf("query: TOTALS: son kutilgan, %T", v)
}

func compareValues(a, b any) (int, error) {
	switch x := a.(type) {
	case int64:
		if y, ok := b.(int64); ok {
			switch {
			case x < y:
				return -1, nil
			case x > y:
				return 1, nil
			}
			return 0, nil
		}
	case time.Time:
		if y, ok := b.(time.Time); ok {
			return x.Compare(y), nil
		}
	case string:
		if y, ok := b.(string); ok {
			// decimal matn ("10.50") sonli, qolgani ikkilik tartibda.
			if dx, e1 := decimal.NewFromString(x); e1 == nil {
				if dy, e2 := decimal.NewFromString(y); e2 == nil {
					return dx.Cmp(dy), nil
				}
			}
			return strings.Compare(x, y), nil
		}
	}
	return 0, fmt.Errorf("query: TOTALS: %T va %T ni solishtirib bo'lmaydi", a, b)
}
