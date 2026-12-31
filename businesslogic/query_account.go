package businesslogic

// query.account (0.44, 1C BP "Счета учета номенклатуры" ning umumiy shakli): provodka hisobini
// ma'lumotnoma elementidan aniqlaydi.
//
//	acc := query.account("Catalog.ExpenseItems", row.expense_item, "account", "acc_9431")
//
// Tartib: element o'zining `account` rekviziti -> (guruhli ma'lumotnomada) ota guruhlar zanjiri bo'yicha
// birinchi to'ldirilgani -> standart (4-argument: hisob nomi, kodi yoki ID; undefined - natija undefined).
// Natija - hisob ID'si (entries.<L>.add uni qabul qiladi). Rekvizitda `choice_filter: [{in_hierarchy: ...}]`
// bo'lsa, topilgan hisob (standart ham) shu guruh(lar) ichida ekani tekshiriladi - aks holda aniq xato
// (UI tanlovni toraytiradi, lekin import/API orqali boshqa hisob yozilgan bo'lishi mumkin).
// Hisoblar ro'yxati bir ijro ichida bir marta o'qiladi (kesh).

import (
	"fmt"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/d5/tengo/v2"
)

type chartRow struct {
	id, parent, name, code string
}

type chartCache struct {
	rows []chartRow
	byID map[string]chartRow
}

func (q *queryNamespace) account(args ...tengo.Object) (tengo.Object, error) {
	const fn = "account"
	if len(args) != 4 {
		return nil, fmt.Errorf("businesslogic: query.account(\"Catalog.X\", id, \"rekvizit\", standart) 4 ta argument talab qiladi, %d ta berildi", len(args))
	}
	src, err := sourceArg(args[0], fn)
	if err != nil {
		return nil, err
	}
	catName, ok := strings.CutPrefix(src, "Catalog.")
	if !ok || strings.Contains(catName, ".") {
		return nil, fmt.Errorf("businesslogic: query.account: manba ma'lumotnoma bo'lishi kerak (\"Catalog.X\"), %q berildi", src)
	}
	field, err := strArg(args[2], "query.account", "rekvizit")
	if err != nil {
		return nil, err
	}
	if !identRe.MatchString(field) {
		return nil, fmt.Errorf("businesslogic: query.account: rekvizit nomi %q noto'g'ri", field)
	}
	if q.reg == nil {
		return nil, fmt.Errorf("businesslogic: query.account: bu ijroda sxema yo'q")
	}
	cat, ok := q.reg.Catalog(catName)
	if !ok {
		return nil, fmt.Errorf("businesslogic: query.account: Catalog.%s topilmadi", catName)
	}
	var fd *metadata.FieldDef
	for i := range cat.Attributes {
		if strings.EqualFold(cat.Attributes[i].Name, field) {
			fd = &cat.Attributes[i]
			break
		}
	}
	if fd == nil {
		return nil, fmt.Errorf("businesslogic: query.account: Catalog.%s'da %q rekviziti yo'q", catName, field)
	}
	chart, ok := fd.RefChartOfAccounts()
	if !ok {
		return nil, fmt.Errorf("businesslogic: query.account: Catalog.%s.%s hisoblar rejasiga havola emas", catName, fd.Name)
	}
	def := ""
	if _, isUndef := args[3].(*tengo.Undefined); !isUndef {
		if def, err = strArg(args[3], "query.account", "standart hisob"); err != nil {
			return nil, err
		}
	}
	id, hasID, err := idArg(args[1], fn)
	if err != nil {
		return nil, err
	}

	found, from := "", ""
	if hasID {
		found, from, err = q.accountFromElement(cat, fd.Name, id)
		if err != nil {
			return nil, err
		}
	}
	cc, err := q.chartRows(chart.Name)
	if err != nil {
		return nil, err
	}
	var acc chartRow
	switch {
	case found != "":
		r, ok := cc.byID[strings.ToLower(found)]
		if !ok {
			return nil, fmt.Errorf("businesslogic: query.account: Catalog.%s %s: hisob %s ChartOfAccounts.%s'da topilmadi", catName, from, found, chart.Name)
		}
		acc = r
	case def != "":
		r, ok := cc.find(def)
		if !ok {
			return nil, fmt.Errorf("businesslogic: query.account: standart hisob %q ChartOfAccounts.%s'da topilmadi", def, chart.Name)
		}
		acc, from = r, "standart"
	default:
		return tengo.UndefinedValue, nil
	}
	for _, c := range fd.ChoiceFilter {
		if len(c.InHierarchy) == 0 {
			continue
		}
		if !cc.within(acc, c.InHierarchy) {
			return nil, fmt.Errorf("businesslogic: query.account: Catalog.%s.%s (%s): hisob %s ruxsat etilgan guruhga kirmaydi (%s)",
				catName, fd.Name, from, acc.label(), strings.Join(c.InHierarchy, ", "))
		}
		if len(c.Except) > 0 && cc.within(acc, c.Except) {
			return nil, fmt.Errorf("businesslogic: query.account: Catalog.%s.%s (%s): hisob %s bu maydonda ruxsat etilmagan (except: %s)",
				catName, fd.Name, from, acc.label(), strings.Join(c.Except, ", "))
		}
	}
	return &tengo.String{Value: acc.id}, nil
}

// accountFromElement — element va (guruhli ma'lumotnomada) ota guruhlar bo'yicha birinchi to'ldirilgan hisob.
func (q *queryNamespace) accountFromElement(cat *metadata.CatalogDef, field, id string) (string, string, error) {
	// Element va guruhlari qator çeklovisiz öqiladi (2026-12-27): guruh foydalanuvçiga yaşirin bölsa standart hisob jim
	// qaytib, ötkaziş yozadigan hisobdan farq qilardi. Taşqariga faqat hisob ID'si çiqadi.
	run := q.runner
	if q.privileged != nil && q.privileged.runner != nil {
		run = q.privileged.runner
	}
	if run == nil {
		return "", "", fmt.Errorf("businesslogic: query.account: bu ijroda so'rov bajarish imkoni yo'q")
	}
	cols := "t." + field + " AS v"
	if cat.Hierarchical {
		cols += ", t." + metadata.HierarchyParent + " AS p"
	}
	src := "SELECT " + cols + " FROM Catalog." + cat.Name + " AS t WHERE t.id = &id"
	seen := map[string]bool{}
	for cur, depth := id, 0; cur != "" && depth < 100; depth++ {
		if seen[cur] {
			break
		}
		seen[cur] = true
		rows, err := run(src, map[string]interface{}{"id": cur})
		if err != nil {
			return "", "", fmt.Errorf("businesslogic: query.account: %w", err)
		}
		if len(rows) == 0 {
			break
		}
		if v := strValue(rows[0]["v"]); v != "" {
			where := "elementda"
			if depth > 0 {
				where = "guruhda"
			}
			return v, where, nil
		}
		if !cat.Hierarchical {
			break
		}
		cur = strValue(rows[0]["p"])
	}
	return "", "", nil
}

func (q *queryNamespace) chartRows(chart string) (*chartCache, error) {
	if c, ok := q.charts[chart]; ok {
		return c, nil
	}
	if q.runner == nil {
		return nil, fmt.Errorf("businesslogic: query.account: bu ijroda so'rov bajarish imkoni yo'q")
	}
	rows, err := q.runner("SELECT a.id AS id, a.parent_id AS p, a.name AS n, a.code AS c FROM Chart."+chart+" AS a", nil)
	if err != nil {
		return nil, fmt.Errorf("businesslogic: query.account: ChartOfAccounts.%s: %w", chart, err)
	}
	c := &chartCache{byID: make(map[string]chartRow, len(rows))}
	for _, r := range rows {
		cr := chartRow{id: strings.ToLower(strValue(r["id"])), parent: strings.ToLower(strValue(r["p"])), name: strValue(r["n"]), code: strValue(r["c"])}
		c.rows = append(c.rows, cr)
		c.byID[cr.id] = cr
	}
	if q.charts == nil {
		q.charts = map[string]*chartCache{}
	}
	q.charts[chart] = c
	return c, nil
}

// find — nom, kod yoki ID bo'yicha (entries.<L>.add bilan bir xil tartib).
func (c *chartCache) find(ref string) (chartRow, bool) {
	for _, r := range c.rows {
		if r.name != "" && r.name == ref {
			return r, true
		}
	}
	for _, r := range c.rows {
		if r.code == ref {
			return r, true
		}
	}
	r, ok := c.byID[strings.ToLower(ref)]
	return r, ok
}

// within — hisob o'zi yoki ota zanjiridagi biri nomlar ro'yxatida.
func (c *chartCache) within(acc chartRow, names []string) bool {
	want := map[string]bool{}
	for _, n := range names {
		want[n] = true
	}
	for x, ok, depth := acc, true, 0; ok && depth < 100; depth++ {
		if x.name != "" && want[x.name] {
			return true
		}
		if x.parent == "" {
			return false
		}
		x, ok = c.byID[x.parent]
	}
	return false
}

func (r chartRow) label() string {
	if r.name != "" {
		return r.code + " (" + r.name + ")"
	}
	return r.code
}

func strValue(v interface{}) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}
